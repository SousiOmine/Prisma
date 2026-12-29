package core

// ListNotebooks returns every notebook folder in the library with its memo
// count.
func (c *Core) ListNotebooks(libraryID string) ([]NotebookInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return nil, err
	}
	rows, err := op.store.Notebooks()
	if err != nil {
		return nil, err
	}
	counts, err := op.store.MemoCounts()
	if err != nil {
		return nil, err
	}
	out := make([]NotebookInfo, 0, len(rows))
	for _, r := range rows {
		out = append(out, NotebookInfo{
			ID: r.ID, Name: r.Name, RelPath: r.RelPath, ParentID: r.ParentID,
			Sort: r.Sort, Implicit: r.Implicit, MemoCount: counts[r.ID],
		})
	}
	return out, nil
}

// CreateNotebook adds a notebook folder below parentID ("" for the library
// root) and rescans.
func (c *Core) CreateNotebook(libraryID, parentID, name string) (*NotebookInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return nil, err
	}
	parentRel, err := notebookRelForMsg(op, parentID, "親のノートブックが見つかりません")
	if err != nil {
		return nil, err
	}
	rel, _, err := op.lib.CreateNotebook(parentRel, name)
	if err != nil {
		return nil, err
	}
	if _, err := c.refreshLocked(op); err != nil {
		return nil, err
	}
	return c.notebookInfoByRelLocked(op, rel)
}

// RenameNotebook renames the notebook folder and rescans.
func (c *Core) RenameNotebook(libraryID, notebookID, name string) (*NotebookInfo, error) {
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
	newRel, err := op.lib.RenameNotebook(targetRel, name)
	if err != nil {
		return nil, err
	}
	if _, err := c.refreshLocked(op); err != nil {
		return nil, err
	}
	return c.notebookInfoByRelLocked(op, newRel)
}

func (c *Core) notebookInfoByRelLocked(op *openedLibrary, rel string) (*NotebookInfo, error) {
	rows, err := op.store.Notebooks()
	if err != nil {
		return nil, err
	}
	counts, _ := op.store.MemoCounts()
	for _, r := range rows {
		if r.RelPath == rel {
			return &NotebookInfo{ID: r.ID, Name: r.Name, RelPath: r.RelPath, ParentID: r.ParentID, Sort: r.Sort, Implicit: r.Implicit, MemoCount: counts[r.ID]}, nil
		}
	}
	return nil, notFoundError("ノートブックが見つかりません")
}
