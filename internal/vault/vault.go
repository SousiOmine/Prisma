// Package vault owns Prisma's on-disk library format: the library folder,
// notebook folders and memo HTML files. Files are the source of truth; nothing
// here touches the SQLite index.
package vault

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/SousiOmine/Prisma/internal/fsattr"
	"github.com/SousiOmine/Prisma/internal/memo"
	"github.com/SousiOmine/Prisma/internal/uuidv7"
)

const (
	// PrismaDirName is the hidden folder at the root of every library that
	// holds Prisma's own files (library metadata, trash, …).
	PrismaDirName = ".prisma"
	// LibraryMetaName is the file that marks a folder as a Prisma library.
	LibraryMetaName = "library.json"
	// NotebookMetaName is the sidecar file of a notebook folder.
	NotebookMetaName = ".notebook.json"
	// TrashDirName is the folder under .prisma that receives deleted memos.
	TrashDirName = "trash"
	// AttachmentsDirName is the folder under .prisma that holds
	// content-addressed attachments such as images saved from web pages.
	AttachmentsDirName = "attachments"
	// MemoExt is the extension of memo files.
	MemoExt = ".html"
	// SchemaVersion is the version of the library format this build writes.
	SchemaVersion = 1
)

// Meta is the content of .prisma/library.json. It is shared by every device
// that opens the library.
type Meta struct {
	SchemaVersion int    `json:"schemaVersion"`
	ID            string `json:"id"`
	Name          string `json:"name"`
	CreatedAt     string `json:"createdAt,omitempty"`
}

// Library is an opened library folder.
type Library struct {
	Root string
	Meta Meta
}

// IsLibrary reports whether root contains Prisma's library metadata.
func IsLibrary(root string) bool {
	_, err := os.Stat(MetaPath(root))
	return err == nil
}

// MetaPath returns the path of library.json under root.
func MetaPath(root string) string {
	return filepath.Join(root, PrismaDirName, LibraryMetaName)
}

// Open reads an existing library.
func Open(root string) (*Library, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	data, err := readFileShared(MetaPath(abs))
	if err != nil {
		return nil, err
	}
	var meta Meta
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, fmt.Errorf("vault: %s: %w", LibraryMetaName, err)
	}
	if meta.ID == "" {
		return nil, fmt.Errorf("vault: %s has no id", LibraryMetaName)
	}
	if meta.SchemaVersion == 0 {
		meta.SchemaVersion = SchemaVersion
	}
	return &Library{Root: abs, Meta: meta}, nil
}

// Create initialises a new library in root. It fails if the folder already
// holds a library.
func Create(root, name string) (*Library, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if IsLibrary(abs) {
		return nil, fmt.Errorf("vault: %s is already a library", abs)
	}
	if err := os.MkdirAll(filepath.Join(abs, PrismaDirName), 0o755); err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = filepath.Base(abs)
	}
	meta := Meta{
		SchemaVersion: SchemaVersion,
		ID:            uuidv7.New(),
		Name:          name,
		CreatedAt:     memo.FormatTime(time.Now()),
	}
	if err := writeJSON(MetaPath(abs), meta); err != nil {
		return nil, err
	}
	return &Library{Root: abs, Meta: meta}, nil
}

// Abs resolves a slash-separated path relative to the library root.
func (l *Library) Abs(relPath string) string {
	return filepath.Join(l.Root, filepath.FromSlash(relPath))
}

// NotebookMeta is the content of a notebook's .notebook.json sidecar.
type NotebookMeta struct {
	ID        string `json:"id"`
	Sort      int    `json:"sort,omitempty"`
	CreatedAt string `json:"createdAt,omitempty"`
}

// ReadNotebookMeta reads a notebook's sidecar. The second result is false when
// the folder has no .notebook.json (an implicit notebook).
func (l *Library) ReadNotebookMeta(relDir string) (NotebookMeta, bool) {
	var m NotebookMeta
	data, err := readFileShared(filepath.Join(l.Abs(relDir), NotebookMetaName))
	if err != nil {
		return m, false
	}
	if err := json.Unmarshal(data, &m); err != nil || m.ID == "" {
		return NotebookMeta{}, false
	}
	return m, true
}

// WriteNotebookMeta writes a notebook's sidecar.
func (l *Library) WriteNotebookMeta(relDir string, m NotebookMeta) error {
	if m.ID == "" {
		m.ID = uuidv7.New()
	}
	return writeJSON(filepath.Join(l.Abs(relDir), NotebookMetaName), m)
}

// Dir is one directory under the library root.
type Dir struct {
	RelPath string // slash-separated, relative to the root
	Name    string
}

// File is one HTML file found under the library root.
type File struct {
	RelPath string
	Size    int64
	ModTime int64 // Unix nanoseconds
}

// Tree is the result of walking a library folder.
type Tree struct {
	Dirs  []Dir
	Files []File
}

// Scan walks the library and returns its folders and HTML files without
// parsing any memo. Hidden folders, including Windows hidden or system
// folders such as MEGAsync's Rubbish cache, and node_modules are skipped.
func (l *Library) Scan() (Tree, error) {
	var tree Tree
	err := filepath.WalkDir(l.Root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == l.Root {
			return nil
		}
		rel, err := filepath.Rel(l.Root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if isIgnoredDir(d.Name()) || fsattr.HiddenDir(p, d) {
				return filepath.SkipDir
			}
			tree.Dirs = append(tree.Dirs, Dir{RelPath: rel, Name: d.Name()})
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") || !strings.EqualFold(path.Ext(name), MemoExt) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		tree.Files = append(tree.Files, File{RelPath: rel, Size: info.Size(), ModTime: info.ModTime().UnixNano()})
		return nil
	})
	if err != nil {
		return tree, err
	}
	sort.Slice(tree.Dirs, func(i, j int) bool { return tree.Dirs[i].RelPath < tree.Dirs[j].RelPath })
	sort.Slice(tree.Files, func(i, j int) bool { return tree.Files[i].RelPath < tree.Files[j].RelPath })
	return tree, nil
}

func isIgnoredDir(name string) bool {
	return strings.HasPrefix(name, ".") || name == "node_modules"
}

// FileStat is what callers need to remember about a written file.
type FileStat struct {
	Size    int64
	ModTime int64
}

// ReadMemo reads and decodes one memo file.
func (l *Library) ReadMemo(relPath string) (*memo.Document, error) {
	data, err := readFileShared(l.Abs(relPath))
	if err != nil {
		return nil, err
	}
	return memo.Decode(data)
}

// WriteMemo encodes doc to relPath atomically (temp file and rename in the
// same folder) and returns the new file's size and modification time.
func (l *Library) WriteMemo(relPath string, doc *memo.Document) (FileStat, error) {
	p := l.Abs(relPath)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return FileStat{}, err
	}
	return writeFileAtomic(p, memo.Encode(doc))
}

// MoveMemo moves a memo file to another notebook folder, keeping its file
// name. targetNotebookRel is "" for the library root.
func (l *Library) MoveMemo(relPath, targetNotebookRel string) (string, error) {
	base := path.Base(relPath)
	targetRel := path.Join(strings.Trim(targetNotebookRel, "/"), base)
	if targetRel == relPath {
		return relPath, nil
	}
	if _, err := os.Stat(l.Abs(targetRel)); err == nil {
		return "", fmt.Errorf("vault: %s already exists", targetRel)
	}
	if err := os.MkdirAll(filepath.Dir(l.Abs(targetRel)), 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(l.Abs(relPath), l.Abs(targetRel)); err != nil {
		return "", err
	}
	return targetRel, nil
}

// TrashMemo moves a memo into .prisma/trash and records where it came from.
// The removed file is no longer part of the library tree.
func (l *Library) TrashMemo(relPath string) (string, error) {
	trashDir := filepath.Join(l.Root, PrismaDirName, TrashDirName)
	if err := os.MkdirAll(trashDir, 0o755); err != nil {
		return "", err
	}
	base := path.Base(relPath)
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	now := time.Now().UnixMilli()
	name := base
	for i := 0; ; i++ {
		_, err := os.Stat(filepath.Join(trashDir, name))
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		if err != nil {
			return "", err
		}
		suffix := strconv.FormatInt(now, 10)
		if i > 0 {
			suffix += "-" + strconv.Itoa(i)
		}
		name = stem + "-" + suffix + ext
	}
	dst := filepath.Join(trashDir, name)

	doc, err := l.ReadMemo(relPath)
	if err != nil {
		// Unknown content: move the file unchanged rather than lose it.
		if rerr := os.Rename(l.Abs(relPath), dst); rerr != nil {
			return "", rerr
		}
		return name, nil
	}
	doc.TrashedFrom = relPath
	if _, err := writeFileAtomic(dst, memo.Encode(doc)); err != nil {
		return "", err
	}
	if err := os.Remove(l.Abs(relPath)); err != nil {
		return "", err
	}
	return name, nil
}

// EnsureNotebookPath creates missing folders along relDir and writes a
// .notebook.json sidecar for each folder it creates. Existing folders are left
// as they are.
func (l *Library) EnsureNotebookPath(relDir string) error {
	relDir = strings.Trim(relDir, "/")
	if relDir == "" || relDir == "." {
		return nil
	}
	cur := ""
	for _, part := range strings.Split(relDir, "/") {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, "\\:") {
			return fmt.Errorf("vault: invalid notebook path: %s", relDir)
		}
		parent := cur
		cur = path.Join(cur, part)
		abs := l.Abs(cur)
		st, err := os.Stat(abs)
		if err == nil {
			if !st.IsDir() {
				return fmt.Errorf("vault: %s is not a folder", cur)
			}
			continue
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := os.Mkdir(abs, 0o755); err != nil {
			return err
		}
		meta := NotebookMeta{ID: uuidv7.New(), Sort: l.nextNotebookSort(parent), CreatedAt: memo.FormatTime(time.Now())}
		if err := l.WriteNotebookMeta(cur, meta); err != nil {
			return err
		}
	}
	return nil
}

// NotebookContents is what a notebook folder holds: memo files that move to
// the trash when the notebook is deleted, and other entries that deleting it
// would remove.
