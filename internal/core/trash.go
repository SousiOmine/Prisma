package core

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/SousiOmine/Prisma/internal/memo"
	"github.com/SousiOmine/Prisma/internal/store"
	"github.com/SousiOmine/Prisma/internal/vault"
)

// TrashEntry is one deleted memo waiting in the library's trash folder.
type TrashEntry struct {
	Name      string `json:"name"`
	MemoID    string `json:"memoId"`
	Title     string `json:"title"`
	Snippet   string `json:"snippet"`
	From      string `json:"from"`
	Origin    string `json:"origin"`
	DeletedAt string `json:"deletedAt"`
}

// TrashDetail is a trashed memo opened for preview.
type TrashDetail struct {
	Name      string `json:"name"`
	MemoID    string `json:"memoId"`
	Title     string `json:"title"`
	Snippet   string `json:"snippet"`
	From      string `json:"from"`
	Origin    string `json:"origin"`
	DeletedAt string `json:"deletedAt"`
	BodyHTML  string `json:"bodyHtml"`
}

func trashDirRel() string {
	return path.Join(vault.PrismaDirName, vault.TrashDirName)
}

func trashRel(name string) string {
	return path.Join(trashDirRel(), name)
}

// validTrashName reports whether name is a plain memo file name inside the
// trash folder. It rejects path separators and anything that is not an HTML
// file.
func validTrashName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.ContainsAny(name, "/\\:") || filepath.Base(name) != name {
		return false
	}
	return strings.EqualFold(path.Ext(name), vault.MemoExt)
}

// trashOrigin returns the notebook path part of the original memo path.
func trashOrigin(from string) string {
	from = strings.TrimSpace(strings.ReplaceAll(from, "\\", "/"))
	if from == "" {
		return ""
	}
	dir := path.Dir(from)
	if dir == "." || dir == "/" || dir == "" {
		return ""
	}
	dir = strings.Trim(dir, "/")
	if dir == "" || strings.HasPrefix(dir, "..") {
		return ""
	}
	return dir
}

// restoreRelPath picks the destination for a memo restored from trash. When
// the recorded original path is a clean HTML path inside the library it is
// reused; otherwise the memo returns to the library root under its ID.
func restoreRelPath(from, id string) (string, error) {
	from = strings.TrimSpace(strings.ReplaceAll(from, "\\", "/"))
	if from != "" && !strings.HasPrefix(from, "/") && path.Clean(from) == from &&
		from != "." && from != ".." && !strings.HasPrefix(from, "../") &&
		strings.EqualFold(path.Ext(from), vault.MemoExt) {
		ok := true
		parts := strings.Split(from, "/")
		for i, part := range parts {
			if part == "" || part == "." || part == ".." {
				ok = false
				break
			}
			if i < len(parts)-1 && vault.ValidateName(part) != nil {
				ok = false
				break
			}
		}
		if ok && vault.ValidateName(parts[len(parts)-1]) == nil {
			return from, nil
		}
	}
	id = strings.TrimSpace(id)
	if vault.ValidateName(id) != nil {
		return "", errors.New("メモのIDが不正なため元に戻せません")
	}
	return vault.MemoRelPath("", id), nil
}

func trashEntryOf(name string, info os.FileInfo, doc *memo.Document) TrashEntry {
	entry := TrashEntry{
		Name:      name,
		DeletedAt: memo.FormatTime(info.ModTime()),
	}
	if doc != nil {
		entry.MemoID = doc.ID
		entry.Title = doc.Title
		entry.Snippet = memo.Snippet(memo.PlainText(doc.BodyHTML), 140)
		entry.From = doc.TrashedFrom
		entry.Origin = trashOrigin(doc.TrashedFrom)
	} else {
		entry.Title = strings.TrimSuffix(name, path.Ext(name))
	}
	return entry
}

// ListTrash returns the memos in a library's trash folder, newest deletion
// first. The folder is read every time so external changes appear when the
// view is reloaded.
func (c *Core) ListTrash(libraryID string) ([]TrashEntry, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return nil, err
	}
	dirAbs := op.lib.Abs(trashDirRel())
	entries, err := os.ReadDir(dirAbs)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []TrashEntry{}, nil
		}
		return nil, err
	}
	type trashItem struct {
		entry TrashEntry
		when  time.Time
	}
	items := make([]trashItem, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !validTrashName(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		doc, derr := op.lib.ReadMemo(trashRel(e.Name()))
		if derr != nil {
			doc = nil
		}
		entry := trashEntryOf(e.Name(), info, doc)
		entry.DeletedAt = memo.FormatTime(info.ModTime())
		items = append(items, trashItem{entry: entry, when: info.ModTime()})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if !items[i].when.Equal(items[j].when) {
			return items[i].when.After(items[j].when)
		}
		return items[i].entry.Name < items[j].entry.Name
	})
	out := make([]TrashEntry, len(items))
	for i := range items {
		out[i] = items[i].entry
	}
	return out, nil
}

// GetTrash reads one trashed memo for preview.
func (c *Core) GetTrash(libraryID, name string) (*TrashDetail, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return nil, err
	}
	if !validTrashName(name) {
		return nil, notFoundError("ゴミ箱のメモが見つかりません")
	}
	info, err := os.Stat(op.lib.Abs(trashRel(name)))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, notFoundError("ゴミ箱のメモが見つかりません")
		}
		return nil, err
	}
	doc, err := op.lib.ReadMemo(trashRel(name))
	if err != nil {
		return nil, errors.New("ゴミ箱のメモを読み込めません")
	}
	entry := trashEntryOf(name, info, doc)
	return &TrashDetail{
		Name: entry.Name, MemoID: entry.MemoID, Title: entry.Title, Snippet: entry.Snippet,
		From: entry.From, Origin: entry.Origin, DeletedAt: entry.DeletedAt, BodyHTML: doc.BodyHTML,
	}, nil
}

// RestoreTrash moves a trashed memo back to the notebook it came from. Missing
// notebook folders are recreated; a memo without a valid original path goes
// back to the library root.
func (c *Core) RestoreTrash(libraryID, name string) (*MemoDetail, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return nil, err
	}
	if !validTrashName(name) {
		return nil, notFoundError("ゴミ箱のメモが見つかりません")
	}
	trashPath := op.lib.Abs(trashRel(name))
	if _, err := os.Stat(trashPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, notFoundError("ゴミ箱のメモが見つかりません")
		}
		return nil, err
	}
	doc, err := op.lib.ReadMemo(trashRel(name))
	if err != nil {
		return nil, errors.New("ゴミ箱のメモを読み込めません")
	}
	destRel, err := restoreRelPath(doc.TrashedFrom, doc.ID)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(op.lib.Abs(destRel)); err == nil {
		return nil, errors.New("元の場所に同じ名前のファイルがあります: " + destRel)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("元の場所を準備できません: %w", err)
	}
	if existing, err := op.store.GetMemo(doc.ID); err == nil {
		if existing.RelPath != destRel {
			return nil, errors.New("同じIDのメモがすでにあります")
		}
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	if dir := path.Dir(destRel); dir != "." && dir != "/" && dir != "" {
		if err := op.lib.EnsureNotebookPath(dir); err != nil {
			return nil, fmt.Errorf("元の場所を準備できませんでした: %w", err)
		}
	}
	doc.TrashedFrom = ""
	if _, err := op.lib.WriteMemo(destRel, doc); err != nil {
		return nil, err
	}
	if err := os.Remove(trashPath); err != nil {
		_, _ = c.refreshLocked(op)
		return nil, fmt.Errorf("メモは元に戻りましたが、ゴミ箱のファイルを消せませんでした: %w", err)
	}
	if _, err := c.refreshLocked(op); err != nil {
		return nil, err
	}
	row, err := op.store.GetMemo(doc.ID)
	if err != nil {
		return nil, errors.New("メモは元に戻りましたが、索引を更新できませんでした")
	}
	d := detailFrom(row, libraryID, doc)
	return &d, nil
}

// DeleteTrashEntry permanently removes one memo from the trash folder.
func (c *Core) DeleteTrashEntry(libraryID, name string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return err
	}
	if !validTrashName(name) {
		return notFoundError("ゴミ箱のメモが見つかりません")
	}
	err = os.Remove(op.lib.Abs(trashRel(name)))
	if errors.Is(err, os.ErrNotExist) {
		return notFoundError("ゴミ箱のメモが見つかりません")
	}
	return err
}

// EmptyTrash permanently removes everything in the trash folder and returns
// the number of entries removed.
func (c *Core) EmptyTrash(libraryID string) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return 0, err
	}
	dirAbs := op.lib.Abs(trashDirRel())
	entries, err := os.ReadDir(dirAbs)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, nil
		}
		return 0, err
	}
	removed := 0
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(dirAbs, e.Name())); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}

// NotebookDeleteInfo is what deleting a notebook would do: how many memo
// files move to the trash, and which other entries would be removed.
type NotebookDeleteInfo struct {
	Memos  int      `json:"memos"`
	Others []string `json:"others"`
}

// GetNotebookDeleteInfo reports how many memos move to the trash and which
// non-memo entries deleting a notebook would remove.
func (c *Core) GetNotebookDeleteInfo(libraryID, notebookID string) (*NotebookDeleteInfo, error) {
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
	contents, err := op.lib.InspectNotebook(targetRel)
	if err != nil {
		return nil, err
	}
	return &NotebookDeleteInfo{Memos: contents.Memos, Others: contents.Others}, nil
}

// DeleteNotebook deletes a notebook and its subnotebooks. Memos inside move
// to the trash so they can be restored later; the returned count is the
// number of memos moved there. Entries that are not Prisma memos cause an
// error unless allowedOthers lists exactly those entries as confirmed by the
// user; a snapshot that no longer matches the folder is rejected.
func (c *Core) DeleteNotebook(libraryID, notebookID string, allowedOthers []string) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return 0, err
	}
	targetRel, err := notebookRelFor(op, notebookID)
	if err != nil {
		return 0, err
	}
	count, derr := op.lib.DeleteNotebook(targetRel, allowedOthers)
	if _, rerr := c.refreshLocked(op); rerr != nil && derr == nil {
		derr = rerr
	}
	if derr != nil {
		return count, derr
	}
	return count, nil
}
