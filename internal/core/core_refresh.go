package core

import (
	"errors"
	"fmt"
	"path"
	"time"

	"github.com/SousiOmine/Prisma/internal/memo"
	"github.com/SousiOmine/Prisma/internal/store"
	"github.com/SousiOmine/Prisma/internal/vault"
)

// RefreshLibrary rescans a library folder and reconciles the index with it.
func (c *Core) RefreshLibrary(id string) (RefreshResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(id)
	if err != nil {
		return RefreshResult{}, err
	}
	return c.refreshLocked(op)
}

// refreshLocked rebuilds notebooks and brings memo rows in line with files.
// Files are the source of truth: new and modified files are re-read,
// disappearances delete their rows.
func (c *Core) refreshLocked(op *openedLibrary) (RefreshResult, error) {
	res := RefreshResult{Errors: []string{}}
	tree, err := op.lib.Scan()
	if err != nil {
		return res, err
	}

	byRel, changed, err := syncNotebooksLocked(op, tree.Dirs)
	if err != nil {
		return res, err
	}
	res.NotebooksChanged = changed

	states, removed, err := removeMissingFilesLocked(op, tree.Files)
	if err != nil {
		return res, err
	}
	res.Removed = removed

	run := refreshRun{op: op, states: states, byRel: byRel, res: &res}
	for _, f := range tree.Files {
		run.refreshFile(f)
	}
	return res, nil
}

// refreshRun carries the shared inputs of one file-by-file refresh pass.
type refreshRun struct {
	op     *openedLibrary
	states map[string]store.FileState
	byRel  map[string]store.NotebookRow
	res    *RefreshResult
}

// syncNotebooksLocked builds the notebook rows for dirs and replaces the
// stored table when it differs. It returns the rows by relative path and
// whether the table changed.
func syncNotebooksLocked(op *openedLibrary, dirs []vault.Dir) (map[string]store.NotebookRow, bool, error) {
	oldNotebooks, err := op.store.Notebooks()
	if err != nil {
		return nil, false, err
	}
	rows, byRel := buildNotebookRows(op, dirs)
	if sameNotebooks(oldNotebooks, rows) {
		return byRel, false, nil
	}
	if err := op.store.ReplaceNotebooks(rows); err != nil {
		return nil, false, err
	}
	return byRel, true, nil
}

func buildNotebookRows(op *openedLibrary, dirs []vault.Dir) ([]store.NotebookRow, map[string]store.NotebookRow) {
	rows := make([]store.NotebookRow, 0, len(dirs))
	byRel := make(map[string]store.NotebookRow, len(dirs))
	seenIDs := make(map[string]bool, len(dirs))
	for _, d := range dirs {
		parentRel := path.Dir(d.RelPath)
		if parentRel == "." {
			parentRel = ""
		}
		row := store.NotebookRow{RelPath: d.RelPath, Name: d.Name}
		if p, ok := byRel[parentRel]; ok {
			row.ParentID = p.ID
		}
		row.ID, row.Sort, row.Implicit = notebookIdentity(op, d.RelPath, seenIDs)
		seenIDs[row.ID] = true
		rows = append(rows, row)
		byRel[d.RelPath] = row
	}
	return rows, byRel
}

// notebookIdentity returns the metadata identity of a notebook folder, or an
// implicit ID derived from its path when there is no usable metadata.
func notebookIdentity(op *openedLibrary, relPath string, seenIDs map[string]bool) (string, int, bool) {
	if meta, ok := op.lib.ReadNotebookMeta(relPath); ok && meta.ID != "" && !seenIDs[meta.ID] {
		return meta.ID, meta.Sort, false
	}
	return "path:" + relPath, 0, true
}

// removeMissingFilesLocked loads the stored file states and deletes rows whose
// files disappeared from the tree. It returns the remaining states and the
// number of deleted rows.
func removeMissingFilesLocked(op *openedLibrary, files []vault.File) (map[string]store.FileState, int, error) {
	states, err := op.store.FileStates()
	if err != nil {
		return nil, 0, err
	}
	inTree := make(map[string]struct{}, len(files))
	for _, f := range files {
		inTree[f.RelPath] = struct{}{}
	}
	removed := 0
	for rel := range states {
		if _, ok := inTree[rel]; ok {
			continue
		}
		if _, err := op.store.DeleteMemoByRel(rel); err == nil {
			removed++
		}
	}
	return states, removed, nil
}

// refreshFile updates the index row for one scanned file and adds its
// outcome to the run result.
func (r refreshRun) refreshFile(f vault.File) {
	state, had := r.states[f.RelPath]
	wantNotebook := notebookIDForFile(r.byRel, f.RelPath)
	if had && state.Mtime == f.ModTime && state.Size == f.Size {
		r.refreshUnchangedFile(f.RelPath, state, wantNotebook)
		return
	}
	doc, err := r.op.lib.ReadMemo(f.RelPath)
	if err != nil {
		r.dropUnreadableFile(f.RelPath, err, had)
		return
	}
	// The same memo ID at another path means a conflicted copy. Keep the
	// indexed one and report the other instead of overwriting anything.
	if isConflictingMemo(r.op, doc.ID, f.RelPath) {
		r.res.Errors = append(r.res.Errors, fmt.Sprintf("同じIDのメモが複数あります: %s", f.RelPath))
		return
	}
	row := refreshedMemoRow(doc, f, wantNotebook)
	if err := r.op.store.UpsertMemo(row); err != nil {
		r.addError(f.RelPath, err.Error())
		return
	}
	if had {
		r.res.Updated++
	} else {
		r.res.Added++
	}
}

// addError records a per-file error in the same path-and-detail form as the
// messages built before.
func (r refreshRun) addError(relPath, detail string) {
	r.res.Errors = append(r.res.Errors, fmt.Sprintf("%s: %s", relPath, detail))
}

func notebookIDForFile(byRel map[string]store.NotebookRow, relPath string) string {
	if nb, ok := byRel[vault.NotebookRelOf(relPath)]; ok {
		return nb.ID
	}
	return ""
}

func (r refreshRun) refreshUnchangedFile(relPath string, state store.FileState, wantNotebook string) {
	if state.NotebookID != wantNotebook {
		if err := r.op.store.SetNotebook(state.ID, wantNotebook); err != nil {
			r.addError(relPath, err.Error())
		}
	}
	r.res.Unchanged++
}

// dropUnreadableFile records a read error. A file that stopped being a
// Prisma memo drops its old row when there was one.
func (r refreshRun) dropUnreadableFile(relPath string, err error, had bool) {
	if !errors.Is(err, memo.ErrNotMemo) {
		r.addError(relPath, err.Error())
		return
	}
	// Not a Prisma memo (any more). Drop an old row if there was one.
	if !had {
		return
	}
	if _, derr := r.op.store.DeleteMemoByRel(relPath); derr != nil {
		r.addError(relPath, derr.Error())
		return
	}
	r.res.Removed++
}

// isConflictingMemo reports whether another indexed memo already carries id
// at a different path.
func isConflictingMemo(op *openedLibrary, id, relPath string) bool {
	existing, err := op.store.GetMemo(id)
	return err == nil && existing.RelPath != relPath
}

func refreshedMemoRow(doc *memo.Document, f vault.File, notebookID string) store.MemoRow {
	updated := doc.UpdatedAt
	if updated.IsZero() {
		updated = time.Unix(0, f.ModTime).UTC()
	}
	created := doc.CreatedAt
	if created.IsZero() {
		created = updated
	}
	row := store.MemoRow{
		ID:         doc.ID,
		RelPath:    f.RelPath,
		NotebookID: notebookID,
		Title:      doc.Title,
		BodyText:   memo.PlainText(doc.BodyHTML),
		Tags:       doc.Tags,
		CreatedAt:  memo.FormatTime(created),
		UpdatedAt:  memo.FormatTime(updated),
		FileMtime:  f.ModTime,
		FileSize:   f.Size,
	}
	if row.Tags == nil {
		row.Tags = []string{}
	}
	return row
}

// sameNotebooks compares two notebook tables, which are both ordered by
// relative path.
func sameNotebooks(a, b []store.NotebookRow) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].RelPath != b[i].RelPath || a[i].Name != b[i].Name ||
			a[i].ParentID != b[i].ParentID || a[i].Sort != b[i].Sort || a[i].Implicit != b[i].Implicit {
			return false
		}
	}
	return true
}
