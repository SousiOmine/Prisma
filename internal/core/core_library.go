package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/SousiOmine/Prisma/internal/device"
	"github.com/SousiOmine/Prisma/internal/memo"
	"github.com/SousiOmine/Prisma/internal/store"
	"github.com/SousiOmine/Prisma/internal/vault"
)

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
	abs, err := resolveLibraryFolder(folder)
	if err != nil {
		return nil, err
	}
	lib, err := openOrCreateLibrary(abs)
	if err != nil {
		return nil, err
	}
	// Already registered? Adding by path is idempotent.
	if c.libraryRegisteredLocked(lib, abs) {
		info := libraryInfo(lib)
		return &info, nil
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

// resolveLibraryFolder trims folder and returns its absolute path, rejecting
// an empty or missing folder with the user-facing message.
func resolveLibraryFolder(folder string) (string, error) {
	folder = strings.TrimSpace(folder)
	if folder == "" {
		return "", errors.New("フォルダが指定されていません")
	}
	abs, err := filepath.Abs(folder)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(abs)
	if err != nil || !st.IsDir() {
		return "", notFoundError(fmt.Sprintf("フォルダが見つかりません: %s", abs))
	}
	return abs, nil
}

func openOrCreateLibrary(abs string) (*vault.Library, error) {
	if vault.IsLibrary(abs) {
		return vault.Open(abs)
	}
	return vault.Create(abs, filepath.Base(abs))
}

// libraryRegisteredLocked reports whether the folder or a library with the
// same ID is already registered.
func (c *Core) libraryRegisteredLocked(lib *vault.Library, abs string) bool {
	for _, ref := range c.dev.Settings.Libraries {
		if samePath(ref.Path, abs) {
			return true
		}
	}
	// Same library reached through another path.
	for _, ref := range c.dev.Settings.Libraries {
		if other, err := vault.Open(ref.Path); err == nil && other.Meta.ID == lib.Meta.ID {
			return true
		}
	}
	return false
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
