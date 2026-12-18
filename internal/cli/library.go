package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/SousiOmine/Prisma/internal/core"
)

type statusView struct {
	Version              string             `json:"version"`
	ConfigDir            string             `json:"configDir"`
	DataDir              string             `json:"dataDir"`
	DefaultLibraryParent string             `json:"defaultLibraryParent"`
	Libraries            []core.LibraryInfo `json:"libraries"`
}

func (a *app) runStatus(in *input) error {
	if err := expectArgs(in, 0); err != nil {
		return err
	}
	st := a.c.State()
	libs := st.Libraries
	if libs == nil {
		libs = []core.LibraryInfo{}
	}
	data := statusView{
		Version: a.version, ConfigDir: st.ConfigDir, DataDir: st.DataDir,
		DefaultLibraryParent: st.DefaultLibraryParent, Libraries: libs,
	}
	return a.emit(data, func(w io.Writer) error {
		fields := [][2]string{
			{"Version", a.version},
			{"Config", st.ConfigDir},
			{"Data", st.DataDir},
			{"DefaultLibraryParent", st.DefaultLibraryParent},
			{"Libraries", strconv.Itoa(len(libs))},
		}
		if err := writeFields(w, fields); err != nil {
			return err
		}
		if len(libs) == 0 {
			return nil
		}
		rows := make([][]string, 0, len(libs))
		for _, l := range libs {
			rows = append(rows, []string{l.ID, oneLine(l.Name), l.Path})
		}
		fmt.Fprintln(w)
		return writeTable(w, []string{"ID", "NAME", "PATH"}, rows)
	})
}

func (a *app) libraryText(w io.Writer, l core.LibraryInfo) error {
	return writeFields(w, [][2]string{
		{"ID", l.ID},
		{"Name", l.Name},
		{"Path", l.Path},
	})
}

func (a *app) runLibraryList(in *input) error {
	if err := expectArgs(in, 0); err != nil {
		return err
	}
	libs := a.c.State().Libraries
	if libs == nil {
		libs = []core.LibraryInfo{}
	}
	return a.emit(libs, func(w io.Writer) error {
		rows := make([][]string, 0, len(libs))
		for _, l := range libs {
			path := l.Path
			if l.Missing {
				path += " (missing)"
			}
			rows = append(rows, []string{l.ID, oneLine(l.Name), path})
		}
		return writeTable(w, []string{"ID", "NAME", "PATH"}, rows)
	})
}

func (a *app) runLibraryAdd(in *input) error {
	if err := expectArgs(in, 1); err != nil {
		return err
	}
	info, err := a.c.AddLibrary(in.args[0])
	if err != nil {
		return opError(err)
	}
	return a.emit(info, func(w io.Writer) error { return a.libraryText(w, *info) })
}

func (a *app) runLibraryCreate(in *input) error {
	if err := expectArgs(in, 1); err != nil {
		return err
	}
	info, err := a.c.CreateLibrary(in.args[0])
	if err != nil {
		return opError(err)
	}
	return a.emit(info, func(w io.Writer) error { return a.libraryText(w, *info) })
}

func (a *app) runLibraryRemove(in *input) error {
	if err := expectArgs(in, 1); err != nil {
		return err
	}
	lib, cerr := a.resolveLibrary(in.args[0])
	if cerr != nil {
		return cerr
	}
	if err := a.c.RemoveLibrary(lib.ID); err != nil {
		return opError(err)
	}
	data := struct {
		ID      string `json:"id"`
		Removed bool   `json:"removed"`
	}{ID: lib.ID, Removed: true}
	return a.emit(data, func(w io.Writer) error {
		return writeFields(w, [][2]string{{"ID", lib.ID}, {"Removed", "true"}})
	})
}

func (a *app) notebookText(w io.Writer, nb core.NotebookInfo) error {
	return writeFields(w, [][2]string{
		{"ID", nb.ID},
		{"Name", nb.Name},
		{"Path", nb.RelPath},
		{"Memos", strconv.Itoa(nb.MemoCount)},
	})
}

func (a *app) runNotebookList(in *input) error {
	if err := expectArgs(in, 0); err != nil {
		return err
	}
	libSel, _ := in.flag("library")
	lib, err := a.openLibrary(libSel)
	if err != nil {
		return err
	}
	nbs, err := a.c.ListNotebooks(lib.ID)
	if err != nil {
		return opError(err)
	}
	if nbs == nil {
		nbs = []core.NotebookInfo{}
	}
	return a.emit(nbs, func(w io.Writer) error {
		rows := make([][]string, 0, len(nbs))
		for _, nb := range nbs {
			rows = append(rows, []string{nb.ID, nb.RelPath, oneLine(nb.Name), strconv.Itoa(nb.MemoCount)})
		}
		return writeTable(w, []string{"ID", "PATH", "NAME", "MEMOS"}, rows)
	})
}

func (a *app) runNotebookCreate(in *input) error {
	if err := expectArgs(in, 0); err != nil {
		return err
	}
	libSel, _ := in.flag("library")
	lib, err := a.openLibrary(libSel)
	if err != nil {
		return err
	}
	name := strings.TrimSpace(in.flags["name"])
	if name == "" {
		return usageErr("--name を指定してください。使い方: %s", in.usage)
	}
	parentID := ""
	if p, ok := in.flag("parent"); ok && strings.TrimSpace(p) != "" {
		parent, cerr := a.resolveNotebook(lib.ID, p)
		if cerr != nil {
			return cerr
		}
		parentID = parent.ID
	}
	nb, err := a.c.CreateNotebook(lib.ID, parentID, name)
	if err != nil {
		return opError(err)
	}
	return a.emit(nb, func(w io.Writer) error { return a.notebookText(w, *nb) })
}

func (a *app) runNotebookRename(in *input) error {
	if err := expectArgs(in, 1); err != nil {
		return err
	}
	libSel, _ := in.flag("library")
	lib, err := a.openLibrary(libSel)
	if err != nil {
		return err
	}
	name := strings.TrimSpace(in.flags["name"])
	if name == "" {
		return usageErr("--name を指定してください。使い方: %s", in.usage)
	}
	target, cerr := a.resolveNotebook(lib.ID, in.args[0])
	if cerr != nil {
		return cerr
	}
	nb, err := a.c.RenameNotebook(lib.ID, target.ID, name)
	if err != nil {
		return opError(err)
	}
	return a.emit(nb, func(w io.Writer) error { return a.notebookText(w, *nb) })
}
