package cli

import (
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/SousiOmine/Prisma/internal/core"
	"github.com/SousiOmine/Prisma/internal/vault"
)

func expectArgs(in *input, n int) *cliError {
	if len(in.args) != n {
		return usageErr("引数の数が違います。使い方: %s", in.usage)
	}
	return nil
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func displayTitle(title string) string {
	if strings.TrimSpace(title) == "" {
		return "無題"
	}
	return oneLine(title)
}

func displayNotebook(rel string) string {
	if strings.TrimSpace(rel) == "" {
		return "未分類"
	}
	return rel
}

func tagsOrEmpty(tags []string) []string {
	if tags == nil {
		return []string{}
	}
	return tags
}

func writeFields(w io.Writer, fields [][2]string) error {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	for _, f := range fields {
		if _, err := fmt.Fprintf(tw, "%s\t%s\n", f[0], f[1]); err != nil {
			return err
		}
	}
	return tw.Flush()
}

func writeTable(w io.Writer, headers []string, rows [][]string) error {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	if _, err := fmt.Fprintln(tw, strings.Join(headers, "\t")); err != nil {
		return err
	}
	for _, r := range rows {
		if _, err := fmt.Fprintln(tw, strings.Join(r, "\t")); err != nil {
			return err
		}
	}
	return tw.Flush()
}

func libraryCandidates(libs []core.LibraryInfo) []candidate {
	out := make([]candidate, 0, len(libs))
	for _, l := range libs {
		out = append(out, candidate{ID: l.ID, Name: l.Name, Path: l.Path})
	}
	return out
}

// resolveLibrary picks a library by ID, name or path. An empty selector is
// allowed only when exactly one library is registered.
func (a *app) resolveLibrary(sel string) (core.LibraryInfo, *cliError) {
	libs := a.c.State().Libraries
	if len(libs) == 0 {
		return core.LibraryInfo{}, notFoundErr("no_library", "ライブラリが登録されていません")
	}
	sel = strings.TrimSpace(sel)
	if sel == "" {
		if len(libs) == 1 {
			return libs[0], nil
		}
		return core.LibraryInfo{}, ambiguousErr("複数のライブラリがあります。--library で指定してください", libraryCandidates(libs))
	}
	var matches []core.LibraryInfo
	for _, l := range libs {
		if l.ID == sel || l.Name == sel || samePath(l.Path, sel) {
			matches = append(matches, l)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return core.LibraryInfo{}, &cliError{
			Code: "not_found", Message: "ライブラリが見つかりません: " + sel,
			Exit: 2, Candidates: libraryCandidates(libs),
		}
	default:
		return core.LibraryInfo{}, ambiguousErr("ライブラリが複数一致しました: "+sel, libraryCandidates(matches))
	}
}

func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if a == b {
		return true
	}
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	return errA == nil && errB == nil && filepath.Clean(absA) == filepath.Clean(absB)
}

// openLibrary resolves the library and rescans it so file edits made outside
// Prisma are visible to the command.
func (a *app) openLibrary(sel string) (core.LibraryInfo, error) {
	lib, err := a.resolveLibrary(sel)
	if err != nil {
		return core.LibraryInfo{}, err
	}
	if lib.Missing {
		return core.LibraryInfo{}, notFoundErr("not_found", "ライブラリのフォルダが見つかりません: "+lib.Path)
	}
	if _, err := a.c.RefreshLibrary(lib.ID); err != nil {
		return core.LibraryInfo{}, opError(err)
	}
	return lib, nil
}

func notebookCandidates(nbs []core.NotebookInfo) []candidate {
	out := make([]candidate, 0, len(nbs))
	for _, nb := range nbs {
		out = append(out, candidate{ID: nb.ID, Name: nb.Name, Path: nb.RelPath})
	}
	return out
}

func (a *app) resolveNotebook(libID, sel string) (core.NotebookInfo, *cliError) {
	nbs, err := a.c.ListNotebooks(libID)
	if err != nil {
		return core.NotebookInfo{}, opError(err).(*cliError)
	}
	sel = strings.TrimSpace(sel)
	if sel == "" {
		return core.NotebookInfo{}, invalidErr("ノートブックを指定してください")
	}
	clean := strings.Trim(strings.ReplaceAll(sel, "\\", "/"), "/")
	matched := make([]bool, len(nbs))
	for i, nb := range nbs {
		if nb.ID == sel || nb.Name == sel || nb.RelPath == clean {
			matched[i] = true
		}
	}
	var hits []core.NotebookInfo
	for i, ok := range matched {
		if ok {
			hits = append(hits, nbs[i])
		}
	}
	switch len(hits) {
	case 1:
		return hits[0], nil
	case 0:
		return core.NotebookInfo{}, &cliError{
			Code: "not_found", Message: "ノートブックが見つかりません: " + sel,
			Exit: 2, Candidates: notebookCandidates(nbs),
		}
	default:
		return core.NotebookInfo{}, ambiguousErr("ノートブックが複数一致しました: "+sel, notebookCandidates(hits))
	}
}

func notebookPaths(nbs []core.NotebookInfo) map[string]string {
	m := make(map[string]string, len(nbs))
	for _, nb := range nbs {
		m[nb.ID] = nb.RelPath
	}
	return m
}

func memoAbsPath(lib core.LibraryInfo, notebookRel, memoID string) string {
	return filepath.Join(lib.Path, filepath.FromSlash(vault.MemoRelPath(notebookRel, memoID)))
}

type memoRef struct {
	ID           string
	LibraryID    string
	NotebookID   string
	NotebookPath string
	Title        string
	Snippet      string
	Tags         []string
	CreatedAt    string
	UpdatedAt    string
	Path         string
}

type memoItem struct {
	ID           string   `json:"id"`
	LibraryID    string   `json:"libraryId"`
	NotebookID   string   `json:"notebookId"`
	NotebookPath string   `json:"notebookPath"`
	Title        string   `json:"title"`
	Snippet      string   `json:"snippet,omitempty"`
	Tags         []string `json:"tags"`
	CreatedAt    string   `json:"createdAt"`
	UpdatedAt    string   `json:"updatedAt"`
	Path         string   `json:"path"`
}

func (r memoRef) item() memoItem {
	return memoItem{
		ID: r.ID, LibraryID: r.LibraryID, NotebookID: r.NotebookID,
		NotebookPath: r.NotebookPath, Title: r.Title, Snippet: r.Snippet,
		Tags: tagsOrEmpty(r.Tags), CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, Path: r.Path,
	}
}

func (a *app) refsFromSummaries(lib core.LibraryInfo, sums []core.MemoSummary) ([]memoRef, error) {
	nbs, err := a.c.ListNotebooks(lib.ID)
	if err != nil {
		return nil, opError(err)
	}
	paths := notebookPaths(nbs)
	refs := make([]memoRef, 0, len(sums))
	for _, s := range sums {
		nbRel := paths[s.NotebookID]
		refs = append(refs, memoRef{
			ID: s.ID, LibraryID: lib.ID, NotebookID: s.NotebookID, NotebookPath: nbRel,
			Title: s.Title, Snippet: s.Snippet, Tags: tagsOrEmpty(s.Tags),
			CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
			Path: memoAbsPath(lib, nbRel, s.ID),
		})
	}
	return refs, nil
}

func (a *app) listMemoRefs(lib core.LibraryInfo, filter core.ListFilter) ([]memoRef, error) {
	sums, err := a.c.ListMemos(lib.ID, filter)
	if err != nil {
		return nil, opError(err)
	}
	return a.refsFromSummaries(lib, sums)
}

func memoCandidates(refs []memoRef) []candidate {
	out := make([]candidate, 0, len(refs))
	for _, r := range refs {
		out = append(out, candidate{ID: r.ID, Title: displayTitle(r.Title), Path: r.Path})
	}
	return out
}

// resolveMemo accepts an exact memo ID, a unique ID prefix of at least 8
// characters, or an exact title. Ambiguous matches return candidates.
func (a *app) resolveMemo(lib core.LibraryInfo, sel string) (memoRef, error) {
	sel = strings.TrimSpace(sel)
	if sel == "" {
		return memoRef{}, invalidErr("メモを指定してください")
	}
	refs, err := a.listMemoRefs(lib, core.ListFilter{})
	if err != nil {
		return memoRef{}, err
	}
	for _, r := range refs {
		if r.ID == sel {
			return r, nil
		}
	}
	var byTitle []memoRef
	for _, r := range refs {
		if r.Title == sel {
			byTitle = append(byTitle, r)
		}
	}
	if len(byTitle) == 1 {
		return byTitle[0], nil
	}
	if len(byTitle) > 1 {
		return memoRef{}, ambiguousErr("同じタイトルのメモが複数あります: "+sel, memoCandidates(byTitle))
	}
	if len(sel) >= 8 {
		lower := strings.ToLower(sel)
		var byPrefix []memoRef
		for _, r := range refs {
			if strings.HasPrefix(strings.ToLower(r.ID), lower) {
				byPrefix = append(byPrefix, r)
			}
		}
		if len(byPrefix) == 1 {
			return byPrefix[0], nil
		}
		if len(byPrefix) > 1 {
			return memoRef{}, ambiguousErr("IDの先頭が複数一致しました: "+sel, memoCandidates(byPrefix))
		}
	}
	return memoRef{}, notFoundErr("not_found", "メモが見つかりません: "+sel)
}

func (a *app) detailRef(lib core.LibraryInfo, d *core.MemoDetail) (memoRef, error) {
	nbs, err := a.c.ListNotebooks(lib.ID)
	if err != nil {
		return memoRef{}, opError(err)
	}
	nbRel := notebookPaths(nbs)[d.NotebookID]
	return memoRef{
		ID: d.ID, LibraryID: lib.ID, NotebookID: d.NotebookID, NotebookPath: nbRel,
		Title: d.Title, Snippet: d.Snippet, Tags: tagsOrEmpty(d.Tags),
		CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
		Path: memoAbsPath(lib, nbRel, d.ID),
	}, nil
}

func parseLimit(raw string, def int) (int, *cliError) {
	if strings.TrimSpace(raw) == "" {
		return def, nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n <= 0 {
		return 0, invalidErr("--limit は1以上の整数で指定してください: %s", raw)
	}
	return n, nil
}

func readFileError(path string, err error) error {
	return &cliError{Code: "io_error", Message: "ファイルを読めません: " + path + ": " + err.Error(), Exit: 3}
}
