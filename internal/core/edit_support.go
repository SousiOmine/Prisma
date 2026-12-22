package core

import (
	"errors"
	"net/http"
	"strings"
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

// MaxMemoImageBytes is the largest image the editor accepts when an image is
// pasted, dropped or picked from a file. The frontend checks the same limit
// before sending the file.
const MaxMemoImageBytes = 20 << 20

// AddMemoImage stores an image in the library's attachment folder and returns
// the relative src to write into an img element in the memo. The content must
// be a PNG, JPEG, GIF, WebP or BMP image; the extension follows the detected
// type, not the caller's file name.
func (c *Core) AddMemoImage(libraryID, memoID string, data []byte) (*Attachment, error) {
	if len(data) == 0 {
		return nil, errors.New("画像が空です")
	}
	if len(data) > MaxMemoImageBytes {
		return nil, errors.New("画像が大きすぎます（20MBまで）")
	}
	ext, ok := memoImageExt(http.DetectContentType(data))
	if !ok {
		return nil, errors.New("画像ファイルではありません")
	}
	return c.AddMemoAttachment(libraryID, memoID, data, ext)
}

// memoImageExt maps the media type detected from the image bytes to the
// attachment file extension. Formats that the editor cannot show are refused.
func memoImageExt(contentType string) (string, bool) {
	switch strings.Split(contentType, ";")[0] {
	case "image/png":
		return "png", true
	case "image/jpeg":
		return "jpg", true
	case "image/gif":
		return "gif", true
	case "image/webp":
		return "webp", true
	case "image/bmp":
		return "bmp", true
	}
	return "", false
}
