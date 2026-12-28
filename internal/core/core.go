// Package core holds Prisma's application logic: registered libraries, the
// reconciliation between files and the SQLite index, and memo operations.
// It has no dependency on Wails so it can be exercised by plain Go tests.
package core

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/SousiOmine/Prisma/internal/device"
	"github.com/SousiOmine/Prisma/internal/memo"
	"github.com/SousiOmine/Prisma/internal/store"
	"github.com/SousiOmine/Prisma/internal/uuidv7"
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

// getMemoRowLocked returns the index row for memoID and reports a missing
// memo with the user-facing message while matching ErrNotFound.
func getMemoRowLocked(op *openedLibrary, memoID string) (*store.MemoRow, error) {
	row, err := op.store.GetMemo(memoID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, notFoundError("メモが見つかりません")
		}
		return nil, err
	}
	return row, nil
}

// rowFromDoc builds the index row of a newly written memo file.
func rowFromDoc(doc *memo.Document, relPath, notebookID string, stat vault.FileStat) store.MemoRow {
	tags := doc.Tags
	if tags == nil {
		tags = []string{}
	}
	return store.MemoRow{
		ID:         doc.ID,
		RelPath:    relPath,
		NotebookID: notebookID,
		Title:      doc.Title,
		BodyText:   memo.PlainText(doc.BodyHTML),
		Tags:       tags,
		CreatedAt:  memo.FormatTime(doc.CreatedAt),
		UpdatedAt:  memo.FormatTime(doc.UpdatedAt),
		FileMtime:  stat.ModTime,
		FileSize:   stat.Size,
	}
}

// applyDocToRow updates an existing index row with a document written to its
// file. The row keeps its identity, path, notebook and creation time.
func applyDocToRow(row *store.MemoRow, doc *memo.Document, stat vault.FileStat) {
	row.Title = doc.Title
	row.BodyText = memo.PlainText(doc.BodyHTML)
	row.Tags = doc.Tags
	if row.Tags == nil {
		row.Tags = []string{}
	}
	row.UpdatedAt = memo.FormatTime(doc.UpdatedAt)
	row.FileMtime = stat.ModTime
	row.FileSize = stat.Size
}

// createMemoLocked writes doc as a new memo file, updates the index and
// returns the row and detail. It must be called with c.mu held.
func createMemoLocked(op *openedLibrary, libraryID, notebookID, relPath string, doc *memo.Document) (*store.MemoRow, *MemoDetail, error) {
	stat, err := op.lib.WriteMemo(relPath, doc)
	if err != nil {
		return nil, nil, err
	}
	row := rowFromDoc(doc, relPath, notebookID, stat)
	if err := op.store.UpsertMemo(row); err != nil {
		return nil, nil, err
	}
	d := detailFrom(&row, libraryID, doc)
	return &row, &d, nil
}

// attachmentSrcFor returns the relative path from a memo folder (notebookRel,
// "" for the library root) to an attachment stored under .prisma/attachments.
func attachmentSrcFor(notebookRel, name string) string {
	depth := 0
	if notebookRel != "" {
		depth = strings.Count(notebookRel, "/") + 1
	}
	return strings.Repeat("../", depth) + vault.PrismaDirName + "/" + vault.AttachmentsDirName + "/" + name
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

// DefaultLibraryParent is the folder that receives new libraries created from
// the welcome screen (…/Documents/Prisma).
func DefaultLibraryParent() string {
	if v := os.Getenv("PRISMA_LIBRARY_DIR"); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "Prisma"
	}
	return filepath.Join(home, "Documents", "Prisma")
}

// State lists registered libraries and device folders.
func (c *Core) State() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return State{Libraries: []LibraryInfo{}}
	}
	return c.stateLocked()
}

// forEachLibraryLocked opens each registered library in order and calls fn
// with its folder and the opened library. lib is nil when the folder cannot
// be opened, so callers can handle missing libraries. Returning false from fn
// stops the iteration. It must be called with c.mu held.
func (c *Core) forEachLibraryLocked(fn func(folder string, lib *vault.Library) bool) {
	for _, ref := range c.dev.Settings.Libraries {
		lib, err := vault.Open(ref.Path)
		if err != nil {
			lib = nil
		}
		if !fn(ref.Path, lib) {
			return
		}
	}
}

func (c *Core) stateLocked() State {
	st := State{
		Libraries:            make([]LibraryInfo, 0, len(c.dev.Settings.Libraries)),
		ConfigDir:            c.dev.ConfigDir,
		DataDir:              c.dev.DataDir,
		DefaultLibraryParent: DefaultLibraryParent(),
		Appearance:           appearanceFrom(c.dev.Settings.Appearance),
		Editor:               editorSettingsFrom(c.dev.Settings.Editor),
	}
	c.forEachLibraryLocked(func(folder string, lib *vault.Library) bool {
		info := LibraryInfo{Path: folder}
		if lib != nil {
			info.ID = lib.Meta.ID
			info.Name = lib.Meta.Name
		} else {
			info.ID = missingID(folder)
			info.Name = filepath.Base(folder)
			info.Missing = true
		}
		st.Libraries = append(st.Libraries, info)
		return true
	})
	return st
}

func missingID(path string) string {
	return "missing:" + path
}

// AddLibrary registers an existing folder as a library, initialising Prisma's
// metadata in it when the folder is not a library yet.
func (c *Core) AddLibrary(folder string) (*LibraryInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.addLibraryLocked(folder)
}

func (c *Core) addLibraryLocked(folder string) (*LibraryInfo, error) {
	if err := c.checkOpenLocked(); err != nil {
		return nil, err
	}
	folder = strings.TrimSpace(folder)
	if folder == "" {
		return nil, errors.New("フォルダが指定されていません")
	}
	abs, err := filepath.Abs(folder)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(abs)
	if err != nil || !st.IsDir() {
		return nil, notFoundError(fmt.Sprintf("フォルダが見つかりません: %s", abs))
	}

	var lib *vault.Library
	if vault.IsLibrary(abs) {
		lib, err = vault.Open(abs)
		if err != nil {
			return nil, err
		}
	} else {
		lib, err = vault.Create(abs, filepath.Base(abs))
		if err != nil {
			return nil, err
		}
	}

	// Already registered? Adding by path is idempotent.
	for _, ref := range c.dev.Settings.Libraries {
		if samePath(ref.Path, abs) {
			info := libraryInfo(lib)
			return &info, nil
		}
	}
	// Same library reached through another path.
	for _, ref := range c.dev.Settings.Libraries {
		if other, err := vault.Open(ref.Path); err == nil && other.Meta.ID == lib.Meta.ID {
			info := libraryInfo(lib)
			return &info, nil
		}
	}

	c.dev.Settings.Libraries = append(c.dev.Settings.Libraries, device.LibraryRef{
		Path:    abs,
		AddedAt: memo.FormatTime(time.Now()),
	})
	if err := c.dev.Save(); err != nil {
		return nil, err
	}
	info := libraryInfo(lib)
	return &info, nil
}

func libraryInfo(lib *vault.Library) LibraryInfo {
	return LibraryInfo{ID: lib.Meta.ID, Name: lib.Meta.Name, Path: lib.Root}
}

func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// CreateLibrary makes a new library folder under DefaultLibraryParent and
// registers it.
func (c *Core) CreateLibrary(name string) (*LibraryInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.checkOpenLocked(); err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	if err := vault.ValidateName(name); err != nil {
		return nil, err
	}
	parent := DefaultLibraryParent()
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return nil, err
	}
	dir := filepath.Join(parent, name)
	if entries, err := os.ReadDir(dir); err == nil {
		if len(entries) > 0 {
			return nil, fmt.Errorf("同名のフォルダが既にあります: %s", dir)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return c.addLibraryLocked(dir)
}

// RemoveLibrary forgets a library on this device. Its folder and files stay.
func (c *Core) RemoveLibrary(id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.checkOpenLocked(); err != nil {
		return err
	}
	for i, ref := range c.dev.Settings.Libraries {
		lib, err := vault.Open(ref.Path)
		if id != missingID(ref.Path) && (err != nil || lib.Meta.ID != id) {
			continue
		}
		for key, op := range c.open {
			if (lib != nil && key == lib.Meta.ID) || samePath(op.lib.Root, ref.Path) {
				op.store.Close()
				delete(c.open, key)
			}
		}
		c.dev.Settings.Libraries = append(c.dev.Settings.Libraries[:i], c.dev.Settings.Libraries[i+1:]...)
		return c.dev.Save()
	}
	return notFoundError("ライブラリが見つかりません")
}

func (c *Core) ensureOpenLocked(id string) (*openedLibrary, error) {
	if err := c.checkOpenLocked(); err != nil {
		return nil, err
	}
	if op, ok := c.open[id]; ok {
		return op, nil
	}
	var found *vault.Library
	c.forEachLibraryLocked(func(_ string, lib *vault.Library) bool {
		if lib == nil || lib.Meta.ID != id {
			return true
		}
		found = lib
		return false
	})
	if found == nil {
		return nil, notFoundError("ライブラリが見つかりません")
	}
	dbPath := filepath.Join(c.dev.DataDir, "index", id+".sqlite")
	st, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	op := &openedLibrary{lib: found, store: st}
	c.open[id] = op
	return op, nil
}

// SetAppearance stores the device-local theme and accent colour.
func (c *Core) SetAppearance(theme, accent string) (Appearance, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.checkOpenLocked(); err != nil {
		return Appearance{}, err
	}
	a, err := normalizeAppearance(device.Appearance{Theme: theme, Accent: accent})
	if err != nil {
		return Appearance{}, err
	}
	c.dev.Settings.Appearance = a
	if err := c.dev.Save(); err != nil {
		return Appearance{}, err
	}
	return appearanceFrom(a), nil
}

// SetImageQuality stores whether images attached in the editor are compressed
// or kept as they are.
func (c *Core) SetImageQuality(quality string) (EditorSettings, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.checkOpenLocked(); err != nil {
		return EditorSettings{}, err
	}
	e, err := normalizeEditor(device.Editor{ImageQuality: quality})
	if err != nil {
		return EditorSettings{}, err
	}
	c.dev.Settings.Editor = e
	if err := c.dev.Save(); err != nil {
		return EditorSettings{}, err
	}
	return editorSettingsFrom(e), nil
}

// OpenLibrary makes sure a library's index is open and returns its info.
func (c *Core) OpenLibrary(id string) (*LibraryInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(id)
	if err != nil {
		return nil, err
	}
	info := libraryInfo(op.lib)
	return &info, nil
}

// RefreshLibrary rescans a library folder and reconciles the index with it.
func (c *Core) RefreshLibrary(id string) (RefreshResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(id)
	if err != nil {
		return RefreshResult{}, err
	}
	return c.refreshLocked(op)
}

// refreshLocked rebuilds notebooks and brings memo rows in line with files.
// Files are the source of truth: new and modified files are re-read,
// disappearances delete their rows.
func (c *Core) refreshLocked(op *openedLibrary) (RefreshResult, error) {
	res := RefreshResult{Errors: []string{}}
	tree, err := op.lib.Scan()
	if err != nil {
		return res, err
	}

	oldNotebooks, err := op.store.Notebooks()
	if err != nil {
		return res, err
	}
	rows := make([]store.NotebookRow, 0, len(tree.Dirs))
	byRel := make(map[string]store.NotebookRow, len(tree.Dirs))
	seenIDs := make(map[string]bool, len(tree.Dirs))
	for _, d := range tree.Dirs {
		parentRel := path.Dir(d.RelPath)
		if parentRel == "." {
			parentRel = ""
		}
		row := store.NotebookRow{RelPath: d.RelPath, Name: d.Name}
		if p, ok := byRel[parentRel]; ok {
			row.ParentID = p.ID
		}
		if meta, ok := op.lib.ReadNotebookMeta(d.RelPath); ok && meta.ID != "" && !seenIDs[meta.ID] {
			row.ID = meta.ID
			row.Sort = meta.Sort
		} else {
			row.ID = "path:" + d.RelPath
			row.Implicit = true
		}
		seenIDs[row.ID] = true
		rows = append(rows, row)
		byRel[d.RelPath] = row
	}
	if !sameNotebooks(oldNotebooks, rows) {
		if err := op.store.ReplaceNotebooks(rows); err != nil {
			return res, err
		}
		res.NotebooksChanged = true
	}

	states, err := op.store.FileStates()
	if err != nil {
		return res, err
	}
	inTree := make(map[string]struct{}, len(tree.Files))
	for _, f := range tree.Files {
		inTree[f.RelPath] = struct{}{}
	}
	for rel := range states {
		if _, ok := inTree[rel]; !ok {
			if _, err := op.store.DeleteMemoByRel(rel); err == nil {
				res.Removed++
			}
		}
	}

	for _, f := range tree.Files {
		state, had := states[f.RelPath]
		wantNotebook := ""
		if nb, ok := byRel[vault.NotebookRelOf(f.RelPath)]; ok {
			wantNotebook = nb.ID
		}
		if had && state.Mtime == f.ModTime && state.Size == f.Size {
			if state.NotebookID != wantNotebook {
				if err := op.store.SetNotebook(state.ID, wantNotebook); err != nil {
					res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", f.RelPath, err))
				}
			}
			res.Unchanged++
			continue
		}
		doc, err := op.lib.ReadMemo(f.RelPath)
		if err != nil {
			if errors.Is(err, memo.ErrNotMemo) {
				// Not a Prisma memo (any more). Drop an old row if there was one.
				if had {
					if _, derr := op.store.DeleteMemoByRel(f.RelPath); derr != nil {
						res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", f.RelPath, derr))
					} else {
						res.Removed++
					}
				}
				continue
			}
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", f.RelPath, err))
			continue
		}
		// The same memo ID at another path means a conflicted copy. Keep the
		// indexed one and report the other instead of overwriting anything.
		if existing, err := op.store.GetMemo(doc.ID); err == nil && existing.RelPath != f.RelPath {
			res.Errors = append(res.Errors, fmt.Sprintf("同じIDのメモが複数あります: %s", f.RelPath))
			continue
		}
		updated := doc.UpdatedAt
		if updated.IsZero() {
			updated = time.Unix(0, f.ModTime).UTC()
		}
		created := doc.CreatedAt
		if created.IsZero() {
			created = updated
		}
		row := store.MemoRow{
			ID:         doc.ID,
			RelPath:    f.RelPath,
			NotebookID: wantNotebook,
			Title:      doc.Title,
			BodyText:   memo.PlainText(doc.BodyHTML),
			Tags:       doc.Tags,
			CreatedAt:  memo.FormatTime(created),
			UpdatedAt:  memo.FormatTime(updated),
			FileMtime:  f.ModTime,
			FileSize:   f.Size,
		}
		if row.Tags == nil {
			row.Tags = []string{}
		}
		if err := op.store.UpsertMemo(row); err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", f.RelPath, err))
			continue
		}
		if had {
			res.Updated++
		} else {
			res.Added++
		}
	}
	return res, nil
}

// sameNotebooks compares two notebook tables, which are both ordered by
// relative path.
func sameNotebooks(a, b []store.NotebookRow) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].RelPath != b[i].RelPath || a[i].Name != b[i].Name ||
			a[i].ParentID != b[i].ParentID || a[i].Sort != b[i].Sort || a[i].Implicit != b[i].Implicit {
			return false
		}
	}
	return true
}

// ListNotebooks returns every notebook folder in the library with its memo
// count.
func (c *Core) ListNotebooks(libraryID string) ([]NotebookInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return nil, err
	}
	rows, err := op.store.Notebooks()
	if err != nil {
		return nil, err
	}
	counts, err := op.store.MemoCounts()
	if err != nil {
		return nil, err
	}
	out := make([]NotebookInfo, 0, len(rows))
	for _, r := range rows {
		out = append(out, NotebookInfo{
			ID: r.ID, Name: r.Name, RelPath: r.RelPath, ParentID: r.ParentID,
			Sort: r.Sort, Implicit: r.Implicit, MemoCount: counts[r.ID],
		})
	}
	return out, nil
}

// ListMemos returns memo summaries for a view.
func (c *Core) ListMemos(libraryID string, f ListFilter) ([]MemoSummary, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return nil, err
	}
	ids, unfiled, err := resolveFilterLocked(op, f)
	if err != nil {
		return nil, err
	}
	if ids == nil && !unfiled && f.NotebookID != "" {
		return []MemoSummary{}, nil // the notebook does not exist (anymore)
	}
	rows, err := op.store.Summaries(ids, unfiled)
	if err != nil {
		return nil, err
	}
	out := make([]MemoSummary, 0, len(rows))
	for _, r := range rows {
		if f.Tag != "" && !hasTag(r.Tags, f.Tag) {
			continue
		}
		out = append(out, summaryFromStore(libraryID, r))
	}
	return out, nil
}

func hasTag(tags []string, tag string) bool {
	for _, t := range tags {
		if t == tag {
			return true
		}
	}
	return false
}

func resolveFilterLocked(op *openedLibrary, f ListFilter) (ids []string, unfiled bool, err error) {
	if f.NotebookID == "" {
		return nil, f.Unfiled, nil
	}
	all, err := op.store.Notebooks()
	if err != nil {
		return nil, false, err
	}
	found := false
	for _, n := range all {
		if n.ID == f.NotebookID {
			found = true
			break
		}
	}
	if !found {
		return nil, false, nil
	}
	ids = []string{f.NotebookID}
	if f.IncludeSub {
		children := make(map[string][]string)
		for _, n := range all {
			children[n.ParentID] = append(children[n.ParentID], n.ID)
		}
		stack := []string{f.NotebookID}
		for len(stack) > 0 {
			cur := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, child := range children[cur] {
				ids = append(ids, child)
				stack = append(stack, child)
			}
		}
	}
	return ids, f.Unfiled, nil
}

func summaryFromStore(libraryID string, r store.MemoSummary) MemoSummary {
	tags := r.Tags
	if tags == nil {
		tags = []string{}
	}
	return MemoSummary{
		ID: r.ID, LibraryID: libraryID, NotebookID: r.NotebookID, Title: r.Title,
		Snippet: r.Snippet, Tags: tags, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

// GetMemo reads a memo's full content from its file.
func (c *Core) GetMemo(libraryID, memoID string) (*MemoDetail, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return nil, err
	}
	row, err := getMemoRowLocked(op, memoID)
	if err != nil {
		return nil, err
	}
	doc, err := op.lib.ReadMemo(row.RelPath)
	if err != nil {
		return nil, err
	}
	d := detailFrom(row, libraryID, doc)
	return &d, nil
}

func detailFrom(row *store.MemoRow, libraryID string, doc *memo.Document) MemoDetail {
	tags := doc.Tags
	if tags == nil {
		tags = []string{}
	}
	return MemoDetail{
		ID: row.ID, LibraryID: libraryID, NotebookID: row.NotebookID,
		Title: doc.Title, Snippet: memo.Snippet(row.BodyText, 140), Tags: tags,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, BodyHTML: doc.BodyHTML,
	}
}

// CreateMemo writes a new empty memo into a notebook ("" means unfiled).
func (c *Core) CreateMemo(libraryID, notebookID string) (*MemoDetail, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return nil, err
	}
	notebookRel, err := notebookRelFor(op, notebookID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	id := uuidv7.NewAt(now)
	doc := memo.New(id, now)
	rel := vault.MemoRelPath(notebookRel, id)
	_, d, err := createMemoLocked(op, libraryID, notebookID, rel, doc)
	if err != nil {
		return nil, err
	}
	return d, nil
}

// DuplicateMemo writes a copy of a memo next to the original. The copy gets a
// fresh ID and timestamps so syncing never confuses it with the source memo.
func (c *Core) DuplicateMemo(libraryID, memoID string) (*MemoDetail, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return nil, err
	}
	row, err := getMemoRowLocked(op, memoID)
	if err != nil {
		return nil, err
	}
	doc, err := op.lib.ReadMemo(row.RelPath)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC().Truncate(time.Second)
	copyDoc := *doc
	copyDoc.ID = uuidv7.NewAt(now)
	copyDoc.Title = duplicatedTitle(doc.Title)
	copyDoc.Tags = append([]string(nil), doc.Tags...)
	copyDoc.CreatedAt = now
	copyDoc.UpdatedAt = now
	copyDoc.TrashedFrom = ""

	rel := vault.MemoRelPath(vault.NotebookRelOf(row.RelPath), copyDoc.ID)
	_, d, err := createMemoLocked(op, libraryID, row.NotebookID, rel, &copyDoc)
	if err != nil {
		return nil, err
	}
	return d, nil
}

func duplicatedTitle(title string) string {
	if title == "" {
		return ""
	}
	return title + " のコピー"
}

// MoveMemo moves a memo to another notebook ("" means unfiled) and updates
// the index. The memo's ID, content, and timestamps do not change.
func (c *Core) MoveMemo(libraryID, memoID, targetNotebookID string) (*MemoDetail, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return nil, err
	}
	row, err := getMemoRowLocked(op, memoID)
	if err != nil {
		return nil, err
	}
	targetRel, err := notebookRelFor(op, targetNotebookID)
	if err != nil {
		return nil, err
	}
	doc, err := op.lib.ReadMemo(row.RelPath)
	if err != nil {
		return nil, err
	}
	newRel, err := op.lib.MoveMemo(row.RelPath, targetRel)
	if err != nil {
		return nil, err
	}
	row.RelPath = newRel
	row.NotebookID = targetNotebookID
	if err := op.store.UpsertMemo(*row); err != nil {
		return nil, err
	}
	d := detailFrom(row, libraryID, doc)
	return &d, nil
}

// SaveMemo writes the title and body HTML to the memo file and updates the
// index. It returns the saved memo so the list can show the new title and
// timestamp without another round trip.
func (c *Core) SaveMemo(libraryID, memoID, title, bodyHTML string) (*MemoDetail, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return nil, err
	}
	row, err := getMemoRowLocked(op, memoID)
	if err != nil {
		return nil, err
	}
	doc, err := op.lib.ReadMemo(row.RelPath)
	if err != nil {
		return nil, err
	}
	doc.Title = strings.TrimSpace(title)
	doc.BodyHTML = strings.TrimSpace(bodyHTML)
	now := time.Now().UTC().Truncate(time.Second)
	if now.Before(doc.UpdatedAt) {
		now = doc.UpdatedAt
	}
	doc.UpdatedAt = now
	stat, err := op.lib.WriteMemo(row.RelPath, doc)
	if err != nil {
		return nil, err
	}
	// 読み直したときの HTML に揃える。Decode は HTML を描き直すので、<img> が
	// <img/> になるなど、保存直後の値とファイルから読んだ値が食い違うと、
	// 編集画面が自分の保存を外部からの変更と取り違える。
	if normalized, nerr := memo.Decode(memo.Encode(doc)); nerr == nil {
		doc.BodyHTML = normalized.BodyHTML
	}
	applyDocToRow(row, doc, stat)
	if err := op.store.UpsertMemo(*row); err != nil {
		return nil, err
	}
	d := detailFrom(row, libraryID, doc)
	return &d, nil
}

// TrashMemo moves a memo into the library's .prisma/trash folder and drops it
// from the index. It returns the name of the file in the trash folder, which
// RestoreTrash takes.
func (c *Core) TrashMemo(libraryID, memoID string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return "", err
	}
	row, err := getMemoRowLocked(op, memoID)
	if err != nil {
		return "", err
	}
	name, err := op.lib.TrashMemo(row.RelPath)
	if err != nil {
		return "", err
	}
	if _, err := op.store.DeleteMemoByRel(row.RelPath); err != nil {
		return name, err
	}
	return name, nil
}

// Search returns memos matching every term of query, ranked with title
// matches first.
func (c *Core) Search(libraryID, query string, limit int) ([]MemoSummary, error) {
	return c.search(libraryID, query, "", limit)
}

// SearchTag finds memos matching all terms of query that carry tag. An empty
// tag is the same as Search.
func (c *Core) SearchTag(libraryID, query, tag string, limit int) ([]MemoSummary, error) {
	return c.search(libraryID, query, tag, limit)
}

func (c *Core) search(libraryID, query, tag string, limit int) ([]MemoSummary, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return nil, err
	}
	hits, err := op.store.SearchWithTag(query, tag, limit)
	if err != nil {
		return nil, err
	}
	out := make([]MemoSummary, 0, len(hits))
	for _, h := range hits {
		tags := h.Tags
		if tags == nil {
			tags = []string{}
		}
		out = append(out, MemoSummary{
			ID: h.ID, LibraryID: libraryID, NotebookID: h.NotebookID, Title: h.Title,
			Snippet: h.Snippet, Tags: tags, CreatedAt: h.CreatedAt, UpdatedAt: h.UpdatedAt,
		})
	}
	return out, nil
}

// ListTags returns every tag in a library with its memo count.
func (c *Core) ListTags(libraryID string) ([]TagInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return nil, err
	}
	tags, err := op.store.Tags()
	if err != nil {
		return nil, err
	}
	out := make([]TagInfo, 0, len(tags))
	for _, t := range tags {
		out = append(out, TagInfo{Name: t.Name, Count: t.Count})
	}
	return out, nil
}

// CreateNotebook adds a notebook folder below parentID ("" for the library
// root) and rescans.
func (c *Core) CreateNotebook(libraryID, parentID, name string) (*NotebookInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return nil, err
	}
	parentRel, err := notebookRelForMsg(op, parentID, "親のノートブックが見つかりません")
	if err != nil {
		return nil, err
	}
	rel, _, err := op.lib.CreateNotebook(parentRel, name)
	if err != nil {
		return nil, err
	}
	if _, err := c.refreshLocked(op); err != nil {
		return nil, err
	}
	return c.notebookInfoByRelLocked(op, rel)
}

// RenameNotebook renames the notebook folder and rescans.
func (c *Core) RenameNotebook(libraryID, notebookID, name string) (*NotebookInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return nil, err
	}
	targetRel, err := notebookRelFor(op, notebookID)
	if err != nil {
		return nil, err
	}
	newRel, err := op.lib.RenameNotebook(targetRel, name)
	if err != nil {
		return nil, err
	}
	if _, err := c.refreshLocked(op); err != nil {
		return nil, err
	}
	return c.notebookInfoByRelLocked(op, newRel)
}

func (c *Core) notebookInfoByRelLocked(op *openedLibrary, rel string) (*NotebookInfo, error) {
	rows, err := op.store.Notebooks()
	if err != nil {
		return nil, err
	}
	counts, _ := op.store.MemoCounts()
	for _, r := range rows {
		if r.RelPath == rel {
			return &NotebookInfo{ID: r.ID, Name: r.Name, RelPath: r.RelPath, ParentID: r.ParentID, Sort: r.Sort, Implicit: r.Implicit, MemoCount: counts[r.ID]}, nil
		}
	}
	return nil, notFoundError("ノートブックが見つかりません")
}
