package main

import (
	"errors"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/SousiOmine/Prisma/internal/core"
)

// AppService is the single Wails service object. Its exported methods become
// the frontend's TypeScript bindings (frontend/bindings/…/AppService).
type AppService struct {
	core *core.Core
	app  *application.App

	updateMu     sync.Mutex
	updateStatus UpdateStatus
	updateFlow   sync.Mutex
}

// NewAppService wraps the core for Wails.
func NewAppService(c *core.Core) *AppService {
	return &AppService{core: c}
}

func (s *AppService) attach(app *application.App) {
	s.app = app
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
// a library. It returns nil when the user cancels.
func (s *AppService) AddLibraryFromDialog() (*core.LibraryInfo, error) {
	if s.app == nil {
		return nil, errors.New("アプリがまだ起動していません")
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

// CreateLibrary creates a library under Documents/Prisma and registers it.
func (s *AppService) CreateLibrary(name string) (*core.LibraryInfo, error) {
	return s.core.CreateLibrary(name)
}

// RemoveLibrary forgets a library on this device without deleting its files.
func (s *AppService) RemoveLibrary(libraryID string) error {
	return s.core.RemoveLibrary(libraryID)
}

// RefreshLibrary rescans the library folder and updates the index.
func (s *AppService) RefreshLibrary(libraryID string) (core.RefreshResult, error) {
	return s.core.RefreshLibrary(libraryID)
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

// ClipShared creates a memo from text shared into Prisma. When the text
// contains a URL, the page's title, text and images are fetched and saved.
func (s *AppService) ClipShared(libraryID, notebookID, text, subject string) (*core.MemoDetail, error) {
	return s.core.ClipShared(libraryID, notebookID, text, subject)
}

// TrashMemo moves a memo to the library's trash folder.
func (s *AppService) TrashMemo(libraryID, memoID string) error {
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
