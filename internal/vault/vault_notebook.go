package vault

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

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
	confirmed, err := confirmOthers(files.others, allowedOthers)
	if err != nil {
		return 0, err
	}
	count, err := l.trashNotebookMemos(files.memos)
	if err != nil {
		return count, err
	}
	if err := removePaths(files.junkFiles); err != nil {
		return count, err
	}
	if confirmed {
		for _, rel := range files.others {
			if err := os.RemoveAll(l.Abs(rel)); err != nil {
				return count, err
			}
		}
	}
	if err := removeNotebookDirs(files.dirs, files.metaFiles); err != nil {
		return count, err
	}
	return count, nil
}

// confirmOthers reports whether the non-memo entries may be removed. When
// there are none it returns false and no error.
func confirmOthers(others, allowedOthers []string) (bool, error) {
	if len(others) == 0 {
		return false, nil
	}
	if allowedOthers == nil {
		return false, fmt.Errorf("vault: メモ以外のファイルが含まれています: %s", others[0])
	}
	if !samePaths(others, allowedOthers) {
		return false, errors.New("vault: 確認したあとにノートブックの内容が変わりました。もう一度削除をやり直してください")
	}
	return true, nil
}

func (l *Library) trashNotebookMemos(memos []string) (int, error) {
	count := 0
	for _, m := range memos {
		if _, err := l.TrashMemo(m); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

func removePaths(paths []string) error {
	for _, p := range paths {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// removeNotebookDirs removes each folder's metadata just before removing the
// folder, deepest first, so the notebook still resolves by ID if a later step
// fails.
func removeNotebookDirs(dirs, metaFiles []string) error {
	metaByDir := make(map[string][]string, len(dirs))
	for _, p := range metaFiles {
		dir := filepath.Dir(p)
		metaByDir[dir] = append(metaByDir[dir], p)
	}
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
	for _, d := range dirs {
		if err := removePaths(metaByDir[d]); err != nil {
			return err
		}
		if err := os.Remove(d); err != nil {
			return err
		}
	}
	return nil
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
