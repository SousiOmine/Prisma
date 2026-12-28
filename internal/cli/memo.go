package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/SousiOmine/Prisma/internal/core"
	"github.com/SousiOmine/Prisma/internal/htmlmd"
	"github.com/SousiOmine/Prisma/internal/memocheck"
)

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
		data, rerr := os.ReadFile(ref.Path)
		if rerr != nil {
			return readFileError(ref.Path, rerr)
		}
		view := memoRawView{ID: ref.ID, Path: ref.Path, Content: string(data)}
		return a.emit(view, func(w io.Writer) error {
			_, werr := w.Write(data)
			return werr
		})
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
		fields := [][2]string{
			{"ID", d.ID},
			{"Title", displayTitle(d.Title)},
			{"Notebook", displayNotebook(ref.NotebookPath)},
		}
		if len(view.Tags) > 0 {
			fields = append(fields, [2]string{"Tags", strings.Join(view.Tags, ", ")})
		}
		fields = append(fields,
			[2]string{"Created", d.CreatedAt},
			[2]string{"Updated", d.UpdatedAt},
			[2]string{"Path", ref.Path},
		)
		if err := writeFields(w, fields); err != nil {
			return err
		}
		if body != "" {
			fmt.Fprintln(w)
			fmt.Fprintln(w, "---")
			fmt.Fprintln(w, body)
		}
		return nil
	})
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

func (a *app) runMemoCreate(in *input) error {
	if err := expectArgs(in, 0); err != nil {
		return err
	}
	libSel, _ := in.flag("library")
	lib, err := a.openLibrary(libSel)
	if err != nil {
		return err
	}
	notebookID := ""
	if v, ok := in.flag("notebook"); ok && strings.TrimSpace(v) != "" {
		nb, cerr := a.resolveNotebook(lib.ID, v)
		if cerr != nil {
			return cerr
		}
		notebookID = nb.ID
	}
	d, err := a.c.CreateMemo(lib.ID, notebookID)
	if err != nil {
		return opError(err)
	}
	if title, ok := in.flag("title"); ok {
		d, err = a.c.SaveMemo(lib.ID, d.ID, title, d.BodyHTML)
		if err != nil {
			return opError(err)
		}
	}
	ref, err := a.detailRef(lib, d)
	if err != nil {
		return err
	}
	item := ref.item()
	return a.emit(item, func(w io.Writer) error { return writeFields(w, memoSummaryFields(item)) })
}

func (a *app) runMemoDuplicate(in *input) error {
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
	d, err := a.c.DuplicateMemo(lib.ID, ref.ID)
	if err != nil {
		return opError(err)
	}
	out, err := a.detailRef(lib, d)
	if err != nil {
		return err
	}
	item := out.item()
	return a.emit(item, func(w io.Writer) error { return writeFields(w, memoSummaryFields(item)) })
}

func (a *app) runMemoMove(in *input) error {
	if err := expectArgs(in, 1); err != nil {
		return err
	}
	to, hasTo := in.flag("to")
	unfiled := in.boolFlag("unfiled")
	if hasTo && unfiled {
		return usageErr("--to と --unfiled は同時に指定できません。使い方: %s", in.usage)
	}
	if !hasTo && !unfiled {
		return usageErr("移動先を --to <notebook> または --unfiled で指定してください。使い方: %s", in.usage)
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
	targetID := ""
	if !unfiled {
		if strings.TrimSpace(to) == "" {
			return usageErr("--to にはノートブックを指定してください。使い方: %s", in.usage)
		}
		nb, cerr := a.resolveNotebook(lib.ID, to)
		if cerr != nil {
			return cerr
		}
		targetID = nb.ID
	}
	d, err := a.c.MoveMemo(lib.ID, ref.ID, targetID)
	if err != nil {
		return opError(err)
	}
	out, err := a.detailRef(lib, d)
	if err != nil {
		return err
	}
	item := out.item()
	return a.emit(item, func(w io.Writer) error { return writeFields(w, memoSummaryFields(item)) })
}

func (a *app) runMemoTrash(in *input) error {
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
	if _, err := a.c.TrashMemo(lib.ID, ref.ID); err != nil {
		return opError(err)
	}
	view := memoTrashedView{ID: ref.ID, Trashed: true}
	return a.emit(view, func(w io.Writer) error {
		return writeFields(w, [][2]string{{"ID", ref.ID}, {"Trashed", "true"}})
	})
}

func (a *app) runMemoTouch(in *input) error {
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
	d, err := a.c.TouchMemo(lib.ID, ref.ID)
	if err != nil {
		return opError(err)
	}
	view := memoUpdatedView{ID: d.ID, UpdatedAt: d.UpdatedAt}
	return a.emit(view, func(w io.Writer) error {
		return writeFields(w, [][2]string{{"ID", d.ID}, {"Updated", d.UpdatedAt}})
	})
}

// normalizeTagArg trims a tag given on the command line the same way the
// core trims tags typed in the editor.
func normalizeTagArg(t string) string {
	t = strings.TrimSpace(t)
	return strings.TrimSpace(strings.TrimLeft(t, "#"))
}

func (a *app) runMemoTag(in *input) error {
	if err := expectArgs(in, 1); err != nil {
		return err
	}
	adds := in.all("add")
	removes := in.all("remove")
	clear := in.boolFlag("clear")
	if len(adds) == 0 && len(removes) == 0 && !clear {
		return usageErr("--add、--remove、--clear のどれかを指定してください。使い方: %s", in.usage)
	}
	if clear && len(adds) > 0 {
		return usageErr("--clear と --add は同時に指定できません。使い方: %s", in.usage)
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
	cur, err := a.c.GetMemo(lib.ID, ref.ID)
	if err != nil {
		return opError(err)
	}
	tags := append([]string(nil), cur.Tags...)
	if clear {
		tags = nil
	}
	tags = append(tags, adds...)
	if len(removes) > 0 {
		drop := make(map[string]bool, len(removes))
		for _, r := range removes {
			if t := normalizeTagArg(r); t != "" {
				drop[t] = true
			}
		}
		kept := tags[:0]
		for _, t := range tags {
			if !drop[normalizeTagArg(t)] {
				kept = append(kept, t)
			}
		}
		tags = kept
	}
	d, err := a.c.SetMemoTags(lib.ID, ref.ID, tags)
	if err != nil {
		return opError(err)
	}
	out, err := a.detailRef(lib, d)
	if err != nil {
		return err
	}
	item := out.item()
	return a.emit(item, func(w io.Writer) error {
		tagText := "なし"
		if len(item.Tags) > 0 {
			tagText = strings.Join(item.Tags, ", ")
		}
		return writeFields(w, [][2]string{
			{"ID", item.ID},
			{"Title", displayTitle(item.Title)},
			{"Tags", tagText},
		})
	})
}

func (a *app) runMemoCheck(in *input) error {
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
	report := memocheck.File(ref.Path)
	if !report.Valid {
		issues := make([]memocheck.Issue, 0, len(report.Errors)+len(report.Warnings))
		issues = append(issues, report.Errors...)
		issues = append(issues, report.Warnings...)
		return &cliError{
			Code: "invalid_memo", Message: "メモに問題があります: " + ref.ID,
			Exit: 1, Issues: issues,
		}
	}
	data := memocheck.Report{Valid: true, Warnings: report.Warnings}
	return a.emit(data, func(w io.Writer) error {
		if err := writeFields(w, [][2]string{
			{"ID", ref.ID},
			{"Status", "OK"},
			{"Path", ref.Path},
		}); err != nil {
			return err
		}
		for _, is := range report.Warnings {
			fmt.Fprintf(w, "warning: %s\n", is.Message)
		}
		return nil
	})
}

func (a *app) runAttachAdd(in *input) error {
	if err := expectArgs(in, 2); err != nil {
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
	file := in.args[1]
	data, rerr := os.ReadFile(file)
	if rerr != nil {
		return readFileError(file, rerr)
	}
	att, err := a.c.AddMemoAttachment(lib.ID, ref.ID, data, filepath.Ext(file))
	if err != nil {
		return opError(err)
	}
	return a.emit(att, func(w io.Writer) error {
		return writeFields(w, [][2]string{
			{"Name", att.Name},
			{"Src", att.Src},
			{"Path", att.Path},
		})
	})
}
