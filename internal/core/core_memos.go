package core

import (
	"errors"
	"strings"
	"time"

	"github.com/SousiOmine/Prisma/internal/memo"
	"github.com/SousiOmine/Prisma/internal/store"
	"github.com/SousiOmine/Prisma/internal/uuidv7"
	"github.com/SousiOmine/Prisma/internal/vault"
)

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

// memoWrite locates a new memo: the library it belongs to, its notebook ID
// ("" for unfiled) and the relative path of its file.
type memoWrite struct {
	libraryID  string
	notebookID string
	relPath    string
}

// createMemoLocked writes doc as a new memo file, updates the index and
// returns the row and detail. It must be called with c.mu held.
func createMemoLocked(op *openedLibrary, at memoWrite, doc *memo.Document) (*store.MemoRow, *MemoDetail, error) {
	stat, err := op.lib.WriteMemo(at.relPath, doc)
	if err != nil {
		return nil, nil, err
	}
	row := rowFromDoc(doc, at.relPath, at.notebookID, stat)
	if err := op.store.UpsertMemo(row); err != nil {
		return nil, nil, err
	}
	d := detailFrom(&row, at.libraryID, doc)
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
	_, d, err := createMemoLocked(op, memoWrite{libraryID: libraryID, notebookID: notebookID, relPath: rel}, doc)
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
	_, d, err := createMemoLocked(op, memoWrite{libraryID: libraryID, notebookID: row.NotebookID, relPath: rel}, &copyDoc)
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
