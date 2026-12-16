package vault

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SousiOmine/Prisma/internal/memo"
)

func TestCreateAndOpenLibrary(t *testing.T) {
	root := t.TempDir()
	lib, err := Create(root, "テスト")
	if err != nil {
		t.Fatal(err)
	}
	if !IsLibrary(root) {
		t.Fatal("IsLibrary = false after Create")
	}
	opened, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if opened.Meta.ID != lib.Meta.ID || opened.Meta.Name != "テスト" {
		t.Fatalf("meta = %+v", opened.Meta)
	}
}

func TestNotebookAndMemo(t *testing.T) {
	lib, err := Create(t.TempDir(), "L")
	if err != nil {
		t.Fatal(err)
	}
	rel, meta, err := lib.CreateNotebook("", "仕事")
	if err != nil {
		t.Fatal(err)
	}
	if rel != "仕事" || meta.ID == "" {
		t.Fatalf("CreateNotebook = %q %+v", rel, meta)
	}
	if _, ok := lib.ReadNotebookMeta(rel); !ok {
		t.Fatal("ReadNotebookMeta did not find the sidecar")
	}

	id := "019b0000-0000-7000-8000-00000000000a"
	mrel := MemoRelPath(rel, id)
	now := time.Now().UTC().Truncate(time.Second)
	doc := memo.New(id, now)
	doc.Title = "買い物"
	doc.BodyHTML = "<p>りんご</p>"
	stat, err := lib.WriteMemo(mrel, doc)
	if err != nil {
		t.Fatal(err)
	}
	if stat.Size == 0 || stat.ModTime == 0 {
		t.Fatalf("stat = %+v", stat)
	}
	got, err := lib.ReadMemo(mrel)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "買い物" || got.BodyHTML != "<p>りんご</p>" {
		t.Fatalf("read = %+v", got)
	}

	tree, err := lib.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(tree.Dirs) != 1 || tree.Dirs[0].RelPath != rel {
		t.Fatalf("dirs = %+v", tree.Dirs)
	}
	if len(tree.Files) != 1 || tree.Files[0].RelPath != mrel {
		t.Fatalf("files = %+v", tree.Files)
	}
	// Temp files created during atomic writes must not be reported.
	entries, _ := os.ReadDir(lib.Abs(rel))
	for _, e := range entries {
		if strings.Contains(e.Name(), "prisma-tmp") {
			t.Fatalf("temp file left behind: %s", e.Name())
		}
	}
}

func TestTrashMemo(t *testing.T) {
	lib, _ := Create(t.TempDir(), "L")
	id := "019b0000-0000-7000-8000-00000000000b"
	mrel := MemoRelPath("", id)
	doc := memo.New(id, time.Now())
	doc.Title = "消す"
	if _, err := lib.WriteMemo(mrel, doc); err != nil {
		t.Fatal(err)
	}
	name, err := lib.TrashMemo(mrel)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(lib.Abs(mrel)); !os.IsNotExist(err) {
		t.Fatal("memo still exists in the tree after TrashMemo")
	}
	data, err := os.ReadFile(filepath.Join(lib.Root, PrismaDirName, TrashDirName, name))
	if err != nil {
		t.Fatal(err)
	}
	trashed, err := memo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if trashed.TrashedFrom != mrel || trashed.Title != "消す" {
		t.Fatalf("trashed = %+v", trashed)
	}
}

func TestRenameNotebook(t *testing.T) {
	lib, _ := Create(t.TempDir(), "L")
	rel, _, err := lib.CreateNotebook("", "旧名")
	if err != nil {
		t.Fatal(err)
	}
	newRel, err := lib.RenameNotebook(rel, "新名")
	if err != nil {
		t.Fatal(err)
	}
	if newRel != "新名" {
		t.Fatalf("newRel = %q", newRel)
	}
	if _, err := os.Stat(lib.Abs(rel)); !os.IsNotExist(err) {
		t.Fatal("old notebook folder still exists")
	}
	if _, ok := lib.ReadNotebookMeta(newRel); !ok {
		t.Fatal("sidecar lost after rename")
	}
}

func TestValidateName(t *testing.T) {
	for _, bad := range []string{"", " ", ".", "..", ".hidden", "a/b", "a:b", "a?b"} {
		if err := ValidateName(bad); err == nil {
			t.Errorf("ValidateName(%q) = nil", bad)
		}
	}
	for _, ok := range []string{"仕事", "Reading list", "2026-12-16"} {
		if err := ValidateName(ok); err != nil {
			t.Errorf("ValidateName(%q) = %v", ok, err)
		}
	}
}
