package core

import (
	"time"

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
	row, err := getMemoRowLocked(op, memoID)
	if err != nil {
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
	applyDocToRow(row, doc, stat)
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
	row, err := getMemoRowLocked(op, memoID)
	if err != nil {
		return nil, err
	}
	name, err := op.lib.SaveAttachment(data, ext)
	if err != nil {
		return nil, err
	}
	src := attachmentSrcFor(vault.NotebookRelOf(row.RelPath), name)
	return &Attachment{Name: name, Src: src, Path: op.lib.AttachmentPath(name)}, nil
}
