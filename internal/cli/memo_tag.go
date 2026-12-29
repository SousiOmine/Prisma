package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/SousiOmine/Prisma/internal/memocheck"
)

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
	tags := applyTagEdits(cur.Tags, adds, removes, clear)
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

// applyTagEdits returns current with adds appended, removes dropped and, when
// clear is set, the previous tags discarded.
func applyTagEdits(current, adds, removes []string, clear bool) []string {
	tags := append([]string(nil), current...)
	if clear {
		tags = nil
	}
	tags = append(tags, adds...)
	if len(removes) == 0 {
		return tags
	}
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
	return kept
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
