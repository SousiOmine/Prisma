// Package vault owns Prisma's on-disk library format: the library folder,
// notebook folders and memo HTML files. Files are the source of truth; nothing
// here touches the SQLite index.
package vault

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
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
type NotebookContents struct {
	Memos  int      `json:"memos"`
	Others []string `json:"others"`
}

// notebookFiles is the result of walking one notebook folder. Paths in memos
// and others are relative to the library root; the rest are absolute.
type notebookFiles struct {
	memos     []string
	others    []string
	metaFiles []string
	junkFiles []string
	dirs      []string
}

// checkNotebookToDelete rejects the library root and paths that leave it.
func (l *Library) checkNotebookToDelete(relDir string) (string, error) {
	relDir = strings.Trim(relDir, "/")
	if relDir == "" || relDir == "." {
		return "", errors.New("vault: ライブラリのルートは削除できません")
	}
	if strings.ContainsRune(relDir, '\\') {
		return "", errors.New("vault: ノートブックのパスが不正です")
	}
	cur := l.Root
	for _, part := range strings.Split(relDir, "/") {
		if part == "" || part == "." || part == ".." {
			return "", errors.New("vault: ノートブックのパスが不正です")
		}
		cur = filepath.Join(cur, part)
		st, err := os.Lstat(cur)
		if err != nil {
			return "", err
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("vault: シンボリックリンクのノートブックは削除できません")
		}
	}
	rel, err := filepath.Rel(l.Root, l.Abs(relDir))
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("vault: ノートブックのパスが不正です")
	}
	return relDir, nil
}

// collectNotebook walks relDir and classifies its entries. Memo HTML files
// that fail to decode count as others, so they are never silently dropped.
func (l *Library) collectNotebook(relDir string) (*notebookFiles, error) {
	root := l.Abs(relDir)
	st, err := os.Lstat(root)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("vault: %s はフォルダではありません", relDir)
	}
	files := &notebookFiles{}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if p != root && isIgnoredDir(d.Name()) {
				files.others = append(files.others, path.Join(relDir, rel))
				return filepath.SkipDir
			}
			files.dirs = append(files.dirs, p)
			return nil
		}
		name := d.Name()
		switch {
		case strings.EqualFold(path.Ext(name), MemoExt):
			relPath := path.Join(relDir, rel)
			if _, derr := l.ReadMemo(relPath); derr != nil {
				files.others = append(files.others, relPath)
			} else {
				files.memos = append(files.memos, relPath)
			}
		case name == NotebookMetaName:
			files.metaFiles = append(files.metaFiles, p)
		case name == ".DS_Store" || name == "Thumbs.db" || name == "desktop.ini":
			files.junkFiles = append(files.junkFiles, p)
		default:
			files.others = append(files.others, path.Join(relDir, rel))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

// InspectNotebook reports how many memo files deleting relDir would move to
// the trash, and which other entries it would remove.
func (l *Library) InspectNotebook(relDir string) (NotebookContents, error) {
	relDir, err := l.checkNotebookToDelete(relDir)
	if err != nil {
		return NotebookContents{}, err
	}
	files, err := l.collectNotebook(relDir)
	if err != nil {
		return NotebookContents{}, err
	}
	return NotebookContents{Memos: len(files.memos), Others: files.others}, nil
}

// DeleteNotebook moves every memo HTML file under relDir into the library
// trash and removes the folder with its subfolders and notebook metadata.
// When the folder contains entries that are not memos, it refuses to delete
// unless allowedOthers lists exactly those entries as confirmed by the user;
// confirmed entries are removed too.
func (l *Library) DeleteNotebook(relDir string, allowedOthers []string) (int, error) {
	relDir, err := l.checkNotebookToDelete(relDir)
	if err != nil {
		return 0, err
	}
	files, err := l.collectNotebook(relDir)
	if err != nil {
		return 0, err
	}
	confirmed := false
	if len(files.others) > 0 {
		if allowedOthers == nil {
			return 0, fmt.Errorf("vault: メモ以外のファイルが含まれています: %s", files.others[0])
		}
		if !samePaths(files.others, allowedOthers) {
			return 0, errors.New("vault: 確認したあとにノートブックの内容が変わりました。もう一度削除をやり直してください")
		}
		confirmed = true
	}
	count := 0
	for _, m := range files.memos {
		if _, err := l.TrashMemo(m); err != nil {
			return count, err
		}
		count++
	}
	for _, p := range files.junkFiles {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return count, err
		}
	}
	if confirmed {
		for _, rel := range files.others {
			if err := os.RemoveAll(l.Abs(rel)); err != nil {
				return count, err
			}
		}
	}
	// Remove each folder's metadata just before removing the folder, deepest
	// first, so the notebook still resolves by ID if a later step fails.
	metaByDir := make(map[string][]string, len(files.dirs))
	for _, p := range files.metaFiles {
		dir := filepath.Dir(p)
		metaByDir[dir] = append(metaByDir[dir], p)
	}
	sort.Slice(files.dirs, func(i, j int) bool { return len(files.dirs[i]) > len(files.dirs[j]) })
	for _, d := range files.dirs {
		for _, p := range metaByDir[d] {
			if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
				return count, err
			}
		}
		if err := os.Remove(d); err != nil {
			return count, err
		}
	}
	return count, nil
}

// samePaths reports whether a and b list the same paths in any order.
func samePaths(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	as := append([]string(nil), a...)
	bs := append([]string(nil), b...)
	sort.Strings(as)
	sort.Strings(bs)
	for i := range as {
		if as[i] != bs[i] {
			return false
		}
	}
	return true
}

// AttachmentNamePattern matches the "<sha256>.<ext>" names stored under
// .prisma/attachments.
var AttachmentNamePattern = regexp.MustCompile(`^[0-9a-f]{64}\.[a-z0-9]{1,8}$`)

// AttachmentPath returns the absolute path of an attachment in this library.
func (l *Library) AttachmentPath(name string) string {
	return filepath.Join(l.Root, PrismaDirName, AttachmentsDirName, name)
}

// SaveAttachment writes data under .prisma/attachments/<sha256>.<ext> and
// returns the attachment name. The same content is stored only once.
func (l *Library) SaveAttachment(data []byte, ext string) (string, error) {
	ext = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ext), "."))
	if ext == "" {
		ext = "bin"
	}
	sum := sha256.Sum256(data)
	name := hex.EncodeToString(sum[:]) + "." + ext
	dst := l.AttachmentPath(name)
	if _, err := os.Stat(dst); err == nil {
		return name, nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	if _, err := writeFileAtomic(dst, data); err != nil {
		return "", err
	}
	return name, nil
}

// ValidateName checks a user-supplied notebook or library name.
func ValidateName(name string) error {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return errors.New("名前を入力してください")
	case name == "." || name == "..":
		return errors.New("この名前は使えません")
	case strings.ContainsAny(name, "/\\:*?\"<>|"):
		return errors.New("名前に使えない文字が含まれています")
	case strings.HasPrefix(name, "."):
		return errors.New("名前の先頭に . は使えません")
	case len([]rune(name)) > 100:
		return errors.New("名前が長すぎます")
	}
	return nil
}

// CreateNotebook makes a folder and its .notebook.json sidecar.
func (l *Library) CreateNotebook(parentRel, name string) (string, NotebookMeta, error) {
	name = strings.TrimSpace(name)
	if err := ValidateName(name); err != nil {
		return "", NotebookMeta{}, err
	}
	parentRel = strings.Trim(parentRel, "/")
	rel := path.Join(parentRel, name)
	abs := l.Abs(rel)
	if _, err := os.Stat(abs); err == nil {
		return "", NotebookMeta{}, fmt.Errorf("vault: folder already exists: %s", rel)
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return "", NotebookMeta{}, err
	}
	meta := NotebookMeta{ID: uuidv7.New(), Sort: l.nextNotebookSort(parentRel), CreatedAt: memo.FormatTime(time.Now())}
	if err := l.WriteNotebookMeta(rel, meta); err != nil {
		return "", NotebookMeta{}, err
	}
	return rel, meta, nil
}

// RenameNotebook renames the folder of a notebook.
func (l *Library) RenameNotebook(relDir, newName string) (string, error) {
	newName = strings.TrimSpace(newName)
	if err := ValidateName(newName); err != nil {
		return "", err
	}
	parent := path.Dir(relDir)
	if parent == "." {
		parent = ""
	}
	newRel := path.Join(parent, newName)
	if newRel == relDir {
		return relDir, nil
	}
	if _, err := os.Stat(l.Abs(newRel)); err == nil {
		return "", fmt.Errorf("vault: folder already exists: %s", newRel)
	}
	if err := os.Rename(l.Abs(relDir), l.Abs(newRel)); err != nil {
		return "", err
	}
	return newRel, nil
}

func (l *Library) nextNotebookSort(parentRel string) int {
	max := -1
	entries, err := os.ReadDir(l.Abs(parentRel))
	if err != nil {
		return 0
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		rel := path.Join(parentRel, e.Name())
		if m, ok := l.ReadNotebookMeta(rel); ok && m.Sort > max {
			max = m.Sort
		}
	}
	return max + 1
}

// MemoRelPath returns the file path of a memo with the given ID inside a
// notebook (or the library root when notebookRel is empty).
func MemoRelPath(notebookRel, id string) string {
	return path.Join(strings.Trim(notebookRel, "/"), id+MemoExt)
}

// NotebookRelOf returns the folder that directly contains relPath.
func NotebookRelOf(relPath string) string {
	dir := path.Dir(relPath)
	if dir == "." {
		return ""
	}
	return dir
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, err = writeFileAtomic(path, data)
	return err
}

func writeFileAtomic(dst string, data []byte) (FileStat, error) {
	dir := filepath.Dir(dst)
	f, err := os.CreateTemp(dir, ".prisma-tmp-*")
	if err != nil {
		return FileStat{}, err
	}
	tmp := f.Name()
	cleanup := func() {
		f.Close()
		os.Remove(tmp)
	}
	if _, err := f.Write(data); err != nil {
		cleanup()
		return FileStat{}, err
	}
	if err := f.Sync(); err != nil {
		cleanup()
		return FileStat{}, err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return FileStat{}, err
	}
	_ = os.Chmod(tmp, 0o644)
	if err := replaceFile(tmp, dst, data, os.Rename, time.Sleep); err != nil {
		os.Remove(tmp)
		return FileStat{}, err
	}
	st, err := os.Stat(dst)
	if err != nil {
		return FileStat{}, err
	}
	return FileStat{Size: st.Size(), ModTime: st.ModTime().UnixNano()}, nil
}

// replaceFile makes dst hold the content that was written to tmp. The normal
// path is a rename, which replaces dst atomically. On Windows, sync tools,
// antivirus scanners and the search indexer briefly open a memo, and the
// rename then fails with "Access is denied"; so the rename is retried and,
// when it still fails, the content is written into the existing file in place.
func replaceFile(tmp, dst string, data []byte, rename func(string, string) error, sleep func(time.Duration)) error {
	err := renameWithRetry(rename, sleep, tmp, dst)
	if err == nil {
		return nil
	}
	if st, serr := os.Stat(dst); serr != nil || st.IsDir() {
		return err
	}
	f, ferr := os.OpenFile(dst, os.O_WRONLY|os.O_TRUNC, 0)
	if ferr != nil {
		return err
	}
	if _, werr := f.Write(data); werr != nil {
		f.Close()
		return err
	}
	if serr := f.Sync(); serr != nil {
		f.Close()
		return err
	}
	if cerr := f.Close(); cerr != nil {
		return err
	}
	return nil
}

// renameWithRetry calls rename up to six times with doubling delays (25 ms to
// 400 ms), for a total wait of under a second.
func renameWithRetry(rename func(string, string) error, sleep func(time.Duration), src, dst string) error {
	const attempts = 6
	delay := 25 * time.Millisecond
	var err error
	for i := 0; i < attempts; i++ {
		if err = rename(src, dst); err == nil {
			return nil
		}
		if i == attempts-1 {
			break
		}
		sleep(delay)
		delay *= 2
	}
	return err
}
