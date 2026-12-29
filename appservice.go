package main

import (
	"errors"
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
