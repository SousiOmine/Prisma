package main

import (
	"encoding/base64"
	"errors"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/SousiOmine/Prisma/internal/bridge"
	"github.com/SousiOmine/Prisma/internal/core"
)

const (
	// pairRequestEvent asks the frontend to show the browser connection dialog.
	pairRequestEvent = "prisma:pair-request"
	// quitRequestEvent tells the frontend to save open edits before quitting.
	quitRequestEvent = "prisma:quit-request"
)

// AppService is the single Wails service object. Its exported methods become
// the frontend's TypeScript bindings (frontend/bindings/…/AppService).
type AppService struct {
	core   *core.Core
	app    *application.App
	bridge *bridge.Server

	windows windowGroup
	focus   focusGroup
	updates updateGroup
	watch   watchGroup
	quit    quitGroup
}

// windowGroup holds the open windows and the one that was focused last.
type windowGroup struct {
	mu     sync.Mutex
	list   []*application.WebviewWindow
	active *application.WebviewWindow
}

// focusGroup rate-limits the Windows focus refresh after activation.
type focusGroup struct {
	mu   sync.Mutex
	last time.Time
}

// updateGroup holds the in-app updater's snapshot and the single flow lock.
type updateGroup struct {
	mu     sync.Mutex
	status UpdateStatus
	manual atomic.Bool
	flow   sync.Mutex
}

// watchGroup holds the file watcher following the active library.
type watchGroup struct {
	mu      sync.Mutex
	current *libraryWatcher
}

// quitGroup coordinates asking every window to save before the app exits.
type quitGroup struct {
	once    sync.Once
	mu      sync.Mutex
	started bool
	pending int
	seq     int
	seen    map[string]bool
}

// NewAppService wraps the core for Wails.
func NewAppService(c *core.Core) *AppService {
	return &AppService{core: c}
}

func (s *AppService) attach(app *application.App) {
	s.app = app
}

// attachWindow registers a window with the service. Every window, including
// the main window, hides instead of closing so unsaved edits get a chance to
// save and the window can be shown again later.
func (s *AppService) attachWindow(win *application.WebviewWindow) {
	if win == nil {
		return
	}
	s.windows.mu.Lock()
	s.windows.list = append(s.windows.list, win)
	s.windows.active = win
	s.windows.mu.Unlock()
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if quitRequested.Load() {
			return
		}
		win.Hide()
		e.Cancel()
	})
	win.OnWindowEvent(events.Common.WindowFocus, func(*application.WindowEvent) {
		s.setActiveWindow(win)
		s.scheduleWindowsFocusRefresh(win)
	})
}

func (s *AppService) setActiveWindow(win *application.WebviewWindow) {
	s.windows.mu.Lock()
	defer s.windows.mu.Unlock()
	for _, w := range s.windows.list {
		if w == win {
			s.windows.active = win
			return
		}
	}
}

func (s *AppService) windowList() []*application.WebviewWindow {
	s.windows.mu.Lock()
	defer s.windows.mu.Unlock()
	return append([]*application.WebviewWindow(nil), s.windows.list...)
}

func (s *AppService) currentWindow() *application.WebviewWindow {
	s.windows.mu.Lock()
	defer s.windows.mu.Unlock()
	if s.windows.active != nil {
		return s.windows.active
	}
	if len(s.windows.list) == 0 {
		return nil
	}
	return s.windows.list[len(s.windows.list)-1]
}

// showWindowOn brings one window back from the tray or the background.
func (s *AppService) showWindowOn(win *application.WebviewWindow) {
	if win == nil {
		return
	}
	win.Show()
	win.UnMinimise()
	win.Focus()
	s.setActiveWindow(win)
}

// showWindow brings the most recently focused window back.
func (s *AppService) showWindow() {
	s.showWindowOn(s.currentWindow())
}

// startBridge opens the loopback API that browser extensions talk to.
func (s *AppService) startBridge() error {
	srv, err := bridge.Start(s.core, appVersion(), func(req bridge.PairRequest) {
		s.showWindow()
		if win := s.currentWindow(); win != nil {
			win.DispatchWailsEvent(&application.CustomEvent{Name: pairRequestEvent, Data: req, Sender: win.Name()})
		}
	}, s.onClipSaved)
	if err != nil {
		return err
	}
	s.bridge = srv
	return nil
}

// GetWebClipSettings returns the destination that receives browser clips and
// the notebooks or library roots it can be changed to.
func (s *AppService) GetWebClipSettings() (core.WebClipSettings, error) {
	return s.core.WebClipSettings()
}

// SetWebClipDestination changes where browser clips are saved. A non-empty
// library with an empty notebook saves at the library root; empty strings
// restore the default "Webクリップ" notebook.
func (s *AppService) SetWebClipDestination(libraryID, notebookID string) (core.WebClipSettings, error) {
	return s.core.SetWebClipDestination(libraryID, notebookID)
}

// ClearWebClipTokens disconnects every paired browser extension.
func (s *AppService) ClearWebClipTokens() (core.WebClipSettings, error) {
	if err := s.core.ClearWebClipTokens(); err != nil {
		return core.WebClipSettings{}, err
	}
	return s.core.WebClipSettings()
}

// PendingPairRequests lists browser connection requests waiting for an answer.
func (s *AppService) PendingPairRequests() []bridge.PairRequest {
	if s.bridge == nil {
		return []bridge.PairRequest{}
	}
	return s.bridge.Pending()
}

// AnswerPairRequest allows or refuses a browser extension's connection
// request. Allowing stores the token the extension generated.
func (s *AppService) AnswerPairRequest(id string, allow bool) error {
	if s.bridge == nil {
		return errors.New("この端末ではブラウザ連携に対応していません")
	}
	if !s.bridge.Decide(id, allow) {
		return errors.New("接続要求の有効期限が切れました。ブラウザの拡張アイコンからもう一度接続してください")
	}
	return nil
}

// RequestQuit asks every window to save its open edits and then quits Prisma,
// including while it lives in the background. The timer makes sure a hidden or
// busy frontend cannot block quitting.
func (s *AppService) RequestQuit() {
	windows := s.windowList()
	s.quit.mu.Lock()
	if s.quit.started {
		s.quit.mu.Unlock()
		return
	}
	s.quit.started = true
	s.quit.pending = len(windows)
	s.quit.seq++
	s.quit.seen = make(map[string]bool, len(windows))
	tokens := make([]string, len(windows))
	for i := range windows {
		tokens[i] = strconv.Itoa(s.quit.seq) + ":" + strconv.Itoa(i)
		s.quit.seen[tokens[i]] = false
	}
	s.quit.mu.Unlock()
	if len(windows) == 0 {
		s.quitNow()
		return
	}
	for i, win := range windows {
		win.DispatchWailsEvent(&application.CustomEvent{
			Name:   quitRequestEvent,
			Data:   map[string]string{"token": tokens[i]},
			Sender: win.Name(),
		})
	}
	time.AfterFunc(3000*time.Millisecond, s.quitNow)
}

// QuitReady is called by a window after it has saved its open edits in
// response to prisma:quit-request. Prisma exits once every window has answered.
// The token identifies the request delivered to that window, so a repeated
// call from one window cannot count for another.
func (s *AppService) QuitReady(token string) {
	s.quit.mu.Lock()
	seen, ok := s.quit.seen[token]
	if !s.quit.started || !ok || seen {
		s.quit.mu.Unlock()
		return
	}
	s.quit.seen[token] = true
	s.quit.pending--
	done := s.quit.pending <= 0
	s.quit.mu.Unlock()
	if done {
		s.quitNow()
	}
}

func (s *AppService) isQuitting() bool {
	s.quit.mu.Lock()
	defer s.quit.mu.Unlock()
	return s.quit.started
}

func (s *AppService) quitNow() {
	s.quit.once.Do(func() {
		if s.app != nil {
			s.app.Quit()
		}
	})
}

// Platform returns the operating system name: windows, darwin, linux or android.
func (s *AppService) Platform() string {
	return runtime.GOOS
}

// GetState returns the registered libraries and device folders.
func (s *AppService) GetState() core.State {
	return s.core.State()
}

// Version returns the running application's version.
func (s *AppService) Version() string {
	return appVersion()
}

// SetAppearance stores this device's theme and accent colour.
func (s *AppService) SetAppearance(theme, accent string) (core.Appearance, error) {
	return s.core.SetAppearance(theme, accent)
}

// SetImageQuality stores whether images attached in the editor are compressed
// or kept as they are.
func (s *AppService) SetImageQuality(quality string) (core.EditorSettings, error) {
	return s.core.SetImageQuality(quality)
}

// SafeArea returns the system-bar insets of the web view as JSON in device
// pixels: {"top":..,"bottom":..,"left":..,"right":..}. It is empty on
// platforms without such insets.
func (s *AppService) SafeArea() string {
	return application.Mobile.SafeAreaJSON()
}

// SetSystemBars adapts the native status-bar icons to the app theme.
func (s *AppService) SetSystemBars(dark bool) {
	setSystemBars(dark)
}

// AddLibraryFromDialog shows the folder picker and adds the chosen folder as
// a library. It returns nil when the user cancels. Android has no folder
// picker in the Wails dialog API; the frontend opens the system picker there
// and passes the chosen path to AddLibrary.
func (s *AppService) AddLibraryFromDialog() (*core.LibraryInfo, error) {
	if s.app == nil {
		return nil, errors.New("アプリがまだ起動していません")
	}
	if isAndroid() {
		return nil, errors.New("Androidでは端末のフォルダ選択から追加します")
	}
	folder, err := s.app.Dialog.OpenFile().
		SetTitle("ライブラリのフォルダを選択").
		CanChooseDirectories(true).
		CanChooseFiles(false).
		SetButtonText("選択").
		PromptForSingleSelection()
	if err != nil {
		return nil, err
	}
	if folder == "" {
		return nil, nil
	}
	return s.core.AddLibrary(folder)
}

// AddLibrary registers an existing folder as a library. On Android the
// frontend calls this with the path that the system folder picker returned.
func (s *AppService) AddLibrary(folder string) (*core.LibraryInfo, error) {
	return s.core.AddLibrary(folder)
}

// CreateLibrary creates a library under Documents/Prisma and registers it.
func (s *AppService) CreateLibrary(name string) (*core.LibraryInfo, error) {
	return s.core.CreateLibrary(name)
}

// RemoveLibrary forgets a library on this device without deleting its files.
func (s *AppService) RemoveLibrary(libraryID string) error {
	err := s.core.RemoveLibrary(libraryID)
	if err == nil {
		s.stopLibraryWatch(libraryID)
	}
	return err
}

// RefreshLibrary rescans the library folder, updates the index and makes the
// file watcher follow this library.
func (s *AppService) RefreshLibrary(libraryID string) (core.RefreshResult, error) {
	res, err := s.core.RefreshLibrary(libraryID)
	if err == nil {
		s.ensureLibraryWatch(libraryID)
	}
	return res, err
}

// ListNotebooks returns the notebook folders of a library.
func (s *AppService) ListNotebooks(libraryID string) ([]core.NotebookInfo, error) {
	return s.core.ListNotebooks(libraryID)
}

// CreateNotebook adds a notebook folder below parentID ("" for the root).
func (s *AppService) CreateNotebook(libraryID, parentID, name string) (*core.NotebookInfo, error) {
	return s.core.CreateNotebook(libraryID, parentID, name)
}

// RenameNotebook renames a notebook folder.
func (s *AppService) RenameNotebook(libraryID, notebookID, name string) (*core.NotebookInfo, error) {
	return s.core.RenameNotebook(libraryID, notebookID, name)
}

// GetNotebookDeleteInfo reports how many memos move to the trash and which
// non-memo entries deleting a notebook would remove.
func (s *AppService) GetNotebookDeleteInfo(libraryID, notebookID string) (*core.NotebookDeleteInfo, error) {
	return s.core.GetNotebookDeleteInfo(libraryID, notebookID)
}

// DeleteNotebook deletes a notebook and its subnotebooks. Memos inside move
// to the trash. Entries that are not Prisma memos are removed only when
// allowedOthers lists exactly those entries as confirmed by the user.
func (s *AppService) DeleteNotebook(libraryID, notebookID string, allowedOthers []string) (int, error) {
	return s.core.DeleteNotebook(libraryID, notebookID, allowedOthers)
}

// ListTrash returns the memos in the library's trash folder.
func (s *AppService) ListTrash(libraryID string) ([]core.TrashEntry, error) {
	return s.core.ListTrash(libraryID)
}

// GetTrash reads one trashed memo for preview.
func (s *AppService) GetTrash(libraryID, name string) (*core.TrashDetail, error) {
	return s.core.GetTrash(libraryID, name)
}

// RestoreTrash moves a trashed memo back to its original notebook.
func (s *AppService) RestoreTrash(libraryID, name string) (*core.MemoDetail, error) {
	return s.core.RestoreTrash(libraryID, name)
}

// DeleteTrashEntry permanently removes one memo from the trash.
func (s *AppService) DeleteTrashEntry(libraryID, name string) error {
	return s.core.DeleteTrashEntry(libraryID, name)
}

// EmptyTrash permanently removes every memo from the trash.
func (s *AppService) EmptyTrash(libraryID string) (int, error) {
	return s.core.EmptyTrash(libraryID)
}

// ListMemos returns the memo list for a view.
func (s *AppService) ListMemos(libraryID string, filter core.ListFilter) ([]core.MemoSummary, error) {
	return s.core.ListMemos(libraryID, filter)
}

// GetMemo reads a memo from its file.
func (s *AppService) GetMemo(libraryID, memoID string) (*core.MemoDetail, error) {
	return s.core.GetMemo(libraryID, memoID)
}

// CreateMemo creates an empty memo in a notebook ("" for unfiled).
func (s *AppService) CreateMemo(libraryID, notebookID string) (*core.MemoDetail, error) {
	return s.core.CreateMemo(libraryID, notebookID)
}

// AddMemoImage stores an image pasted, dropped or picked in the editor in the
// library's attachment folder. base64Data is the file content in standard
// base64 without the "data:" prefix. It returns the relative src to insert
// into the memo.
func (s *AppService) AddMemoImage(libraryID, memoID, base64Data string) (*core.Attachment, error) {
	if base64.StdEncoding.DecodedLen(len(base64Data)) > core.MaxMemoImageBytes+3 {
		return nil, errors.New("画像が大きすぎます（20MBまで）")
	}
	data, err := base64.StdEncoding.DecodeString(base64Data)
	if err != nil {
		return nil, errors.New("画像データを読み取れませんでした")
	}
	return s.core.AddMemoImage(libraryID, memoID, data)
}

// DuplicateMemo creates a copy of a memo in the same notebook.
func (s *AppService) DuplicateMemo(libraryID, memoID string) (*core.MemoDetail, error) {
	return s.core.DuplicateMemo(libraryID, memoID)
}

// MoveMemo moves a memo to another notebook ("" for unfiled).
func (s *AppService) MoveMemo(libraryID, memoID, targetNotebookID string) (*core.MemoDetail, error) {
	return s.core.MoveMemo(libraryID, memoID, targetNotebookID)
}

// SaveMemo writes the title and body HTML of a memo to disk.
func (s *AppService) SaveMemo(libraryID, memoID, title, bodyHTML string) (*core.MemoDetail, error) {
	return s.core.SaveMemo(libraryID, memoID, title, bodyHTML)
}

// SetMemoTags replaces the tags of a memo and returns the updated memo.
func (s *AppService) SetMemoTags(libraryID, memoID string, tags []string) (*core.MemoDetail, error) {
	return s.core.SetMemoTags(libraryID, memoID, tags)
}

// ClipShared creates a memo from text shared into Prisma. When the text
// contains a URL, the page's title, text and images are fetched and saved.
func (s *AppService) ClipShared(libraryID, notebookID, text, subject string) (*core.MemoDetail, error) {
	return s.core.ClipShared(libraryID, notebookID, text, subject)
}

// ClipSharedToDestination creates a memo from text shared into Prisma in the
// destination chosen in the settings screen.
func (s *AppService) ClipSharedToDestination(text, subject string) (*core.MemoDetail, error) {
	return s.core.ClipSharedToDestination(text, subject)
}

// TrashMemo moves a memo to the library's trash folder and returns the name
// of the file in the trash.
func (s *AppService) TrashMemo(libraryID, memoID string) (string, error) {
	return s.core.TrashMemo(libraryID, memoID)
}

// Search finds memos matching all terms of query.
func (s *AppService) Search(libraryID, query string, limit int) ([]core.MemoSummary, error) {
	return s.core.Search(libraryID, query, limit)
}

// ListTags returns the tags of a library with their memo counts.
func (s *AppService) ListTags(libraryID string) ([]core.TagInfo, error) {
	return s.core.ListTags(libraryID)
}
