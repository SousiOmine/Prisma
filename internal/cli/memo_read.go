package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/SousiOmine/Prisma/internal/core"
	"github.com/SousiOmine/Prisma/internal/htmlmd"
)

func (a *app) runMemoList(in *input) error {
	if err := expectArgs(in, 0); err != nil {
		return err
	}
	libSel, _ := in.flag("library")
	lib, err := a.openLibrary(libSel)
	if err != nil {
		return err
	}
	filter := core.ListFilter{}
	if v, ok := in.flag("notebook"); ok && strings.TrimSpace(v) != "" {
		nb, cerr := a.resolveNotebook(lib.ID, v)
		if cerr != nil {
			return cerr
		}
		filter.NotebookID = nb.ID
		filter.IncludeSub = in.boolFlag("include-sub")
	} else if in.boolFlag("include-sub") {
		return usageErr("--include-sub には --notebook が必要です。使い方: %s", in.usage)
	}
	if v, ok := in.flag("tag"); ok {
		filter.Tag = normalizeTagArg(v)
		if filter.Tag == "" {
			return invalidErr("--tag にタグを指定してください")
		}
	}
	limit, lerr := parseLimit(in.flags["limit"], 0)
	if lerr != nil {
		return lerr
	}
	refs, err := a.listMemoRefs(lib, filter)
	if err != nil {
		return err
	}
	if limit > 0 && len(refs) > limit {
		refs = refs[:limit]
	}
	items := make([]memoItem, 0, len(refs))
	for _, r := range refs {
		items = append(items, r.item())
	}
	return a.emit(items, func(w io.Writer) error {
		return writeTable(w, []string{"ID", "UPDATED", "NOTEBOOK", "TITLE"}, memoRows(items, false))
	})
}

func (a *app) runMemoSearch(in *input) error {
	if len(in.args) == 0 {
		return usageErr("検索語を指定してください。使い方: %s", in.usage)
	}
	query := strings.TrimSpace(strings.Join(in.args, " "))
	if query == "" {
		return invalidErr("検索語を指定してください")
	}
	limit, lerr := parseLimit(in.flags["limit"], 20)
	if lerr != nil {
		return lerr
	}
	libSel, _ := in.flag("library")
	lib, err := a.openLibrary(libSel)
	if err != nil {
		return err
	}
	var sums []core.MemoSummary
	if v, ok := in.flag("tag"); ok {
		tag := normalizeTagArg(v)
		if tag == "" {
			return invalidErr("--tag にタグを指定してください")
		}
		sums, err = a.c.SearchTag(lib.ID, query, tag, limit)
	} else {
		sums, err = a.c.Search(lib.ID, query, limit)
	}
	if err != nil {
		return opError(err)
	}
	refs, err := a.refsFromSummaries(lib, sums)
	if err != nil {
		return err
	}
	items := make([]memoItem, 0, len(refs))
	for _, r := range refs {
		items = append(items, r.item())
	}
	return a.emit(items, func(w io.Writer) error {
		return writeTable(w, []string{"ID", "UPDATED", "NOTEBOOK", "TITLE", "SNIPPET"}, memoRows(items, true))
	})
}

func (a *app) runMemoGet(in *input) error {
	if err := expectArgs(in, 1); err != nil {
		return err
	}
	if in.boolFlag("html") && in.boolFlag("raw") {
		return usageErr("--html と --raw は同時に指定できません。使い方: %s", in.usage)
	}
	libSel, _ := in.flag("library")
	lib, err := a.openLibrary(libSel)
	if err != nil {
		return err
	}
	ref, err := a.resolveMemo(lib, in.args[0])
	if err != nil {
		return err
	}
	if in.boolFlag("raw") {
		return a.emitMemoRaw(ref)
	}
	d, err := a.c.GetMemo(lib.ID, ref.ID)
	if err != nil {
		return opError(err)
	}
	body := d.BodyHTML
	format := "html"
	if !in.boolFlag("html") {
		body = htmlmd.FromHTML(d.BodyHTML)
		format = "markdown"
	}
	view := memoGetView{
		ID: d.ID, LibraryID: lib.ID, NotebookID: d.NotebookID, NotebookPath: ref.NotebookPath,
		Title: d.Title, Tags: tagsOrEmpty(d.Tags), CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
		Path: ref.Path, BodyFormat: format, Body: body,
	}
	return a.emit(view, func(w io.Writer) error {
		return writeMemoGetText(w, view, d.CreatedAt, d.UpdatedAt)
	})
}

// emitMemoRaw prints the memo file exactly as stored on disk.
func (a *app) emitMemoRaw(ref memoRef) error {
	data, err := os.ReadFile(ref.Path)
	if err != nil {
		return readFileError(ref.Path, err)
	}
	view := memoRawView{ID: ref.ID, Path: ref.Path, Content: string(data)}
	return a.emit(view, func(w io.Writer) error {
		_, werr := w.Write(data)
		return werr
	})
}

// writeMemoGetText writes the human-readable form of memo get: a field list
// followed by the body after a "---" line.
func writeMemoGetText(w io.Writer, view memoGetView, created, updated string) error {
	fields := [][2]string{
		{"ID", view.ID},
		{"Title", displayTitle(view.Title)},
		{"Notebook", displayNotebook(view.NotebookPath)},
	}
	if len(view.Tags) > 0 {
		fields = append(fields, [2]string{"Tags", strings.Join(view.Tags, ", ")})
	}
	fields = append(fields,
		[2]string{"Created", created},
		[2]string{"Updated", updated},
		[2]string{"Path", view.Path},
	)
	if err := writeFields(w, fields); err != nil {
		return err
	}
	if view.Body != "" {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "---")
		fmt.Fprintln(w, view.Body)
	}
	return nil
}

func (a *app) runMemoPath(in *input) error {
	if err := expectArgs(in, 1); err != nil {
		return err
	}
	libSel, _ := in.flag("library")
	lib, err := a.openLibrary(libSel)
	if err != nil {
		return err
	}
	ref, err := a.resolveMemo(lib, in.args[0])
	if err != nil {
		return err
	}
	view := memoPathView{ID: ref.ID, Title: ref.Title, Path: ref.Path}
	return a.emit(view, func(w io.Writer) error {
		_, werr := fmt.Fprintln(w, ref.Path)
		return werr
	})
}
