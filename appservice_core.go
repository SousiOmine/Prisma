package main

import (
	"encoding/base64"
	"errors"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/SousiOmine/Prisma/internal/core"
)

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
