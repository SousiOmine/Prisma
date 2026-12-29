package core

import "github.com/SousiOmine/Prisma/internal/store"

// ListMemos returns memo summaries for a view.
func (c *Core) ListMemos(libraryID string, f ListFilter) ([]MemoSummary, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return nil, err
	}
	ids, unfiled, err := resolveFilterLocked(op, f)
	if err != nil {
		return nil, err
	}
	if ids == nil && !unfiled && f.NotebookID != "" {
		return []MemoSummary{}, nil // the notebook does not exist (anymore)
	}
	rows, err := op.store.Summaries(ids, unfiled)
	if err != nil {
		return nil, err
	}
	out := make([]MemoSummary, 0, len(rows))
	for _, r := range rows {
		if f.Tag != "" && !hasTag(r.Tags, f.Tag) {
			continue
		}
		out = append(out, summaryFromStore(libraryID, r))
	}
	return out, nil
}

func hasTag(tags []string, tag string) bool {
	for _, t := range tags {
		if t == tag {
			return true
		}
	}
	return false
}

func resolveFilterLocked(op *openedLibrary, f ListFilter) (ids []string, unfiled bool, err error) {
	if f.NotebookID == "" {
		return nil, f.Unfiled, nil
	}
	all, err := op.store.Notebooks()
	if err != nil {
		return nil, false, err
	}
	found := false
	for _, n := range all {
		if n.ID == f.NotebookID {
			found = true
			break
		}
	}
	if !found {
		return nil, false, nil
	}
	ids = []string{f.NotebookID}
	if f.IncludeSub {
		children := make(map[string][]string)
		for _, n := range all {
			children[n.ParentID] = append(children[n.ParentID], n.ID)
		}
		stack := []string{f.NotebookID}
		for len(stack) > 0 {
			cur := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, child := range children[cur] {
				ids = append(ids, child)
				stack = append(stack, child)
			}
		}
	}
	return ids, f.Unfiled, nil
}

func summaryFromStore(libraryID string, r store.MemoSummary) MemoSummary {
	tags := r.Tags
	if tags == nil {
		tags = []string{}
	}
	return MemoSummary{
		ID: r.ID, LibraryID: libraryID, NotebookID: r.NotebookID, Title: r.Title,
		Snippet: r.Snippet, Tags: tags, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

// Search returns memos matching every term of query, ranked with title
// matches first.
func (c *Core) Search(libraryID, query string, limit int) ([]MemoSummary, error) {
	return c.search(libraryID, query, "", limit)
}

// SearchTag finds memos matching all terms of query that carry tag. An empty
// tag is the same as Search.
func (c *Core) SearchTag(libraryID, query, tag string, limit int) ([]MemoSummary, error) {
	return c.search(libraryID, query, tag, limit)
}

func (c *Core) search(libraryID, query, tag string, limit int) ([]MemoSummary, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return nil, err
	}
	hits, err := op.store.SearchWithTag(query, tag, limit)
	if err != nil {
		return nil, err
	}
	out := make([]MemoSummary, 0, len(hits))
	for _, h := range hits {
		tags := h.Tags
		if tags == nil {
			tags = []string{}
		}
		out = append(out, MemoSummary{
			ID: h.ID, LibraryID: libraryID, NotebookID: h.NotebookID, Title: h.Title,
			Snippet: h.Snippet, Tags: tags, CreatedAt: h.CreatedAt, UpdatedAt: h.UpdatedAt,
		})
	}
	return out, nil
}

// ListTags returns every tag in a library with its memo count.
func (c *Core) ListTags(libraryID string) ([]TagInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return nil, err
	}
	tags, err := op.store.Tags()
	if err != nil {
		return nil, err
	}
	out := make([]TagInfo, 0, len(tags))
	for _, t := range tags {
		out = append(out, TagInfo{Name: t.Name, Count: t.Count})
	}
	return out, nil
}
