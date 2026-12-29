// Package core holds Prisma's application logic: registered libraries, the
// reconciliation between files and the SQLite index, and memo operations.
// It has no dependency on Wails so it can be exercised by plain Go tests.
package core

import (
	"errors"
	"regexp"
	"strings"
	"sync"

	"github.com/SousiOmine/Prisma/internal/device"
	"github.com/SousiOmine/Prisma/internal/store"
	"github.com/SousiOmine/Prisma/internal/vault"
)

// State is what the frontend needs to draw the library picker at startup.
type State struct {
	Libraries            []LibraryInfo  `json:"libraries"`
	ConfigDir            string         `json:"configDir"`
	DataDir              string         `json:"dataDir"`
	DefaultLibraryParent string         `json:"defaultLibraryParent"`
	Appearance           Appearance     `json:"appearance"`
	Editor               EditorSettings `json:"editor"`
}

// Appearance is the device-local look: theme (system, light or dark) and the
// accent colour as "#rrggbb".
type Appearance struct {
	Theme  string `json:"theme"`
	Accent string `json:"accent"`
}

// Defaults for the device appearance.
const (
	DefaultTheme  = "system"
	DefaultAccent = "#d64050"
)

// EditorSettings holds this device's editor behaviour. ImageQuality is
// ImageQualityCompress (the default) or ImageQualityOriginal.
type EditorSettings struct {
	ImageQuality string `json:"imageQuality"`
}

// Values for EditorSettings.ImageQuality.
const (
	ImageQualityCompress = "compress"
	ImageQualityOriginal = "original"
)

// normalizeEditor fills defaults and rejects unknown image quality choices.
func normalizeEditor(e device.Editor) (device.Editor, error) {
	switch e.ImageQuality {
	case "":
		e.ImageQuality = ImageQualityCompress
	case ImageQualityCompress, ImageQualityOriginal:
	default:
		return e, errors.New("画像の扱いが不正です")
	}
	return e, nil
}

func editorSettingsFrom(e device.Editor) EditorSettings {
	return EditorSettings{ImageQuality: e.ImageQuality}
}

var accentPattern = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// normalizeAppearance fills defaults and rejects values the screen cannot use.
func normalizeAppearance(a device.Appearance) (device.Appearance, error) {
	switch a.Theme {
	case "":
		a.Theme = DefaultTheme
	case "system", "light", "dark":
	default:
		return a, errors.New("テーマが不正です")
	}
	accent := strings.ToLower(strings.TrimSpace(a.Accent))
	if accent == "" {
		accent = DefaultAccent
	}
	if !accentPattern.MatchString(accent) {
		return a, errors.New("アクセント色の形式が不正です")
	}
	a.Accent = accent
	return a, nil
}

func appearanceFrom(a device.Appearance) Appearance {
	return Appearance{Theme: a.Theme, Accent: a.Accent}
}

// LibraryInfo describes one registered library.
type LibraryInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	Missing bool   `json:"missing"`
}

// NotebookInfo describes one real notebook folder.
type NotebookInfo struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	RelPath   string `json:"relPath"`
	ParentID  string `json:"parentId"`
	Sort      int    `json:"sort"`
	Implicit  bool   `json:"implicit"`
	MemoCount int    `json:"memoCount"`
}

// MemoSummary is one row of the memo list.
type MemoSummary struct {
	ID         string   `json:"id"`
	LibraryID  string   `json:"libraryId"`
	NotebookID string   `json:"notebookId"`
	Title      string   `json:"title"`
	Snippet    string   `json:"snippet"`
	Tags       []string `json:"tags"`
	CreatedAt  string   `json:"createdAt"`
	UpdatedAt  string   `json:"updatedAt"`
}

// MemoDetail is a memo opened in the editor.
type MemoDetail struct {
	ID         string   `json:"id"`
	LibraryID  string   `json:"libraryId"`
	NotebookID string   `json:"notebookId"`
	Title      string   `json:"title"`
	Snippet    string   `json:"snippet"`
	Tags       []string `json:"tags"`
	CreatedAt  string   `json:"createdAt"`
	UpdatedAt  string   `json:"updatedAt"`
	BodyHTML   string   `json:"bodyHtml"`
}

// ListFilter selects which memos a list view shows. The zero value means
// every memo in the library; unfiled selects memos outside notebooks; a
// NotebookID restricts to that notebook (and, with IncludeSub, its sub
// notebooks).
type ListFilter struct {
	NotebookID string `json:"notebookId"`
	Unfiled    bool   `json:"unfiled"`
	IncludeSub bool   `json:"includeSub"`
	// Tag restricts the list to memos that carry this tag. It combines
	// with the notebook fields as an AND condition.
	Tag string `json:"tag"`
}

// RefreshResult reports what a rescan changed.
type RefreshResult struct {
	Added     int `json:"added"`
	Updated   int `json:"updated"`
	Removed   int `json:"removed"`
	Unchanged int `json:"unchanged"`
	// NotebooksChanged reports that the notebook folders differ from before
	// the scan, for example after a folder was synced in or removed outside
	// Prisma.
	NotebooksChanged bool     `json:"notebooksChanged"`
	Errors           []string `json:"errors"`
}

// Changed reports whether the scan changed anything the screen shows.
func (r RefreshResult) Changed() bool {
	return r.Added > 0 || r.Updated > 0 || r.Removed > 0 || r.NotebooksChanged
}

// TagInfo is a tag and the number of memos that carry it.
type TagInfo struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// Core is the application state shared by all Wails service methods.
type Core struct {
	mu   sync.Mutex
	dev  *device.Device
	open map[string]*openedLibrary
	// closed is set by Close under mu. Every entry point that touches an
	// opened index checks it so background work (the file watcher, a web
	// clip downloading images) cannot use a store that Close already closed.
	closed bool
}

// errClosed rejects work on a Core after Close. Callers stop the app right
// after Close, so this only guards work that was already in flight.
var errClosed = errors.New("Prisma は終了しました")

// checkOpenLocked reports whether the core still accepts work. It must be
// called with c.mu held.
func (c *Core) checkOpenLocked() error {
	if c.closed {
		return errClosed
	}
	return nil
}

type openedLibrary struct {
	lib   *vault.Library
	store *store.Store
}

// New opens the device settings. No library is scanned until it is needed.
func New() (*Core, error) {
	dev, err := device.Open()
	if err != nil {
		return nil, err
	}
	if a, err := normalizeAppearance(dev.Settings.Appearance); err == nil {
		dev.Settings.Appearance = a
	} else {
		dev.Settings.Appearance = device.Appearance{Theme: DefaultTheme, Accent: DefaultAccent}
	}
	if e, err := normalizeEditor(dev.Settings.Editor); err == nil {
		dev.Settings.Editor = e
	} else {
		dev.Settings.Editor = device.Editor{ImageQuality: ImageQualityCompress}
	}
	return &Core{dev: dev, open: make(map[string]*openedLibrary)}, nil
}

// Close closes every open index. The core refuses further work afterwards.
func (c *Core) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	for _, op := range c.open {
		op.store.Close()
	}
	c.open = make(map[string]*openedLibrary)
}
