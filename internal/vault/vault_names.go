package vault

import (
	"fmt"
	"os"
	"path"
	"strings"
	"time"

	"github.com/SousiOmine/Prisma/internal/memo"
	"github.com/SousiOmine/Prisma/internal/uuidv7"
)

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
