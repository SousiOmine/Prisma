package cli

type memoGetView struct {
	ID           string   `json:"id"`
	LibraryID    string   `json:"libraryId"`
	NotebookID   string   `json:"notebookId"`
	NotebookPath string   `json:"notebookPath"`
	Title        string   `json:"title"`
	Tags         []string `json:"tags"`
	CreatedAt    string   `json:"createdAt"`
	UpdatedAt    string   `json:"updatedAt"`
	Path         string   `json:"path"`
	BodyFormat   string   `json:"bodyFormat"`
	Body         string   `json:"body"`
}

type memoRawView struct {
	ID      string `json:"id"`
	Path    string `json:"path"`
	Content string `json:"content"`
}

type memoPathView struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Path  string `json:"path"`
}

type memoUpdatedView struct {
	ID        string `json:"id"`
	UpdatedAt string `json:"updatedAt"`
}

type memoTrashedView struct {
	ID      string `json:"id"`
	Trashed bool   `json:"trashed"`
}

func memoSummaryFields(item memoItem) [][2]string {
	return [][2]string{
		{"ID", item.ID},
		{"Title", displayTitle(item.Title)},
		{"Notebook", displayNotebook(item.NotebookPath)},
		{"Path", item.Path},
	}
}

func memoRows(items []memoItem, withSnippet bool) [][]string {
	rows := make([][]string, 0, len(items))
	for _, it := range items {
		if withSnippet {
			rows = append(rows, []string{
				it.ID, it.UpdatedAt, displayNotebook(it.NotebookPath),
				displayTitle(it.Title), oneLine(it.Snippet),
			})
		} else {
			rows = append(rows, []string{
				it.ID, it.UpdatedAt, displayNotebook(it.NotebookPath), displayTitle(it.Title),
			})
		}
	}
	return rows
}
