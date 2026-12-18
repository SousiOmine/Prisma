package core

import (
	"errors"
	"strings"
	"time"

	"github.com/SousiOmine/Prisma/internal/memo"
	"github.com/SousiOmine/Prisma/internal/store"
	"github.com/SousiOmine/Prisma/internal/vault"
)

// TouchMemo updates a memo's prisma:updated timestamp without changing its
// title or body HTML. The CLI uses it after a memo file was edited directly.
func (c *Core) TouchMemo(libraryID, memoID string) (*MemoDetail, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return nil, err
	}
	row, err := op.store.GetMemo(memoID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, errors.New("メモが見つかりません")
		}
		return nil, err
	}
	doc, err := op.lib.ReadMemo(row.RelPath)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC().Truncate(time.Second)
	if now.Before(doc.UpdatedAt) {
		now = doc.UpdatedAt
	}
	doc.UpdatedAt = now
	stat, err := op.lib.WriteMemo(row.RelPath, doc)
	if err != nil {
		return nil, err
	}
	row.Title = doc.Title
	row.BodyText = memo.PlainText(doc.BodyHTML)
	row.Tags = doc.Tags
	if row.Tags == nil {
		row.Tags = []string{}
	}
	row.UpdatedAt = memo.FormatTime(doc.UpdatedAt)
	row.FileMtime = stat.ModTime
	row.FileSize = stat.Size
	if err := op.store.UpsertMemo(*row); err != nil {
		return nil, err
	}
	d := detailFrom(row, libraryID, doc)
	return &d, nil
}

// Attachment is one file stored in the library's attachment folder for a
// memo. Src is the relative path to write into an img element in that memo.
type Attachment struct {
	Name string `json:"name"`
	Src  string `json:"src"`
	Path string `json:"path"`
}

// AddMemoAttachment stores data under .prisma/attachments and returns the
// relative src from the memo file to the stored attachment.
func (c *Core) AddMemoAttachment(libraryID, memoID string, data []byte, ext string) (*Attachment, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return nil, err
	}
	row, err := op.store.GetMemo(memoID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, errors.New("メモが見つかりません")
		}
		return nil, err
	}
	name, err := op.lib.SaveAttachment(data, ext)
	if err != nil {
		return nil, err
	}
	depth := 0
	if dir := dirOf(row.RelPath); dir != "" {
		depth = strings.Count(dir, "/") + 1
	}
	src := strings.Repeat("../", depth) + vault.PrismaDirName + "/" + vault.AttachmentsDirName + "/" + name
	return &Attachment{Name: name, Src: src, Path: op.lib.AttachmentPath(name)}, nil
}

// dirOf returns the slash-separated folder of a library-relative file path,
// or "" when the file sits at the library root.
func dirOf(rel string) string {
	i := strings.LastIndex(rel, "/")
	if i < 0 {
		return ""
	}
	return rel[:i]
}
