package cli

import (
	"io"
	"strings"
)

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
