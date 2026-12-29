package vault

import (
	"errors"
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

func TestRenameWithRetry(t *testing.T) {
	busy := errors.New("busy")
	calls := 0
	var sleeps []time.Duration
	rename := func(src, dst string) error {
		calls++
		if calls < 3 {
			return busy
		}
		return nil
	}
	sleep := func(d time.Duration) { sleeps = append(sleeps, d) }
	if err := renameWithRetry(rename, sleep, "tmp", "dst"); err != nil {
		t.Fatalf("renameWithRetry = %v", err)
	}
	if calls != 3 {
		t.Fatalf("rename called %d times, want 3", calls)
	}
	if len(sleeps) != 2 || sleeps[0] != 25*time.Millisecond || sleeps[1] != 50*time.Millisecond {
		t.Fatalf("sleeps = %v", sleeps)
	}

	calls = 0
	sleeps = nil
	always := func(src, dst string) error { calls++; return busy }
	if err := renameWithRetry(always, sleep, "tmp", "dst"); !errors.Is(err, busy) {
		t.Fatalf("renameWithRetry = %v, want busy", err)
	}
	if calls != 6 {
		t.Fatalf("rename called %d times, want 6", calls)
	}
	if len(sleeps) != 5 {
		t.Fatalf("sleeps = %d, want 5", len(sleeps))
	}
}

func TestReplaceFileFallsBackToInPlaceWrite(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "memo.html")
	if err := os.WriteFile(dst, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	tmp := filepath.Join(dir, ".prisma-tmp-test")
	if err := os.WriteFile(tmp, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Write new content to tmp the way writeFileAtomic does.
	if err := os.WriteFile(tmp, []byte("<html>new content</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	busy := errors.New("Access is denied")
	always := func(src, dst string) error { return busy }
	sleep := func(time.Duration) {}
	if err := replaceFile(tmp, dst, []byte("<html>new content</html>"), fileOps{rename: always, sleep: sleep}); err != nil {
		t.Fatalf("replaceFile = %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "<html>new content</html>" {
		t.Fatalf("dst = %q", got)
	}
}

func TestReplaceFileKeepsErrorWhenDstMissing(t *testing.T) {
	dir := t.TempDir()
	tmp := filepath.Join(dir, ".prisma-tmp-test")
	if err := os.WriteFile(tmp, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	busy := errors.New("Access is denied")
	always := func(src, dst string) error { return busy }
	sleep := func(time.Duration) {}
	err := replaceFile(tmp, filepath.Join(dir, "missing.html"), []byte("x"), fileOps{rename: always, sleep: sleep})
	if !errors.Is(err, busy) {
		t.Fatalf("replaceFile = %v, want busy", err)
	}
	if _, serr := os.Stat(filepath.Join(dir, "missing.html")); !os.IsNotExist(serr) {
		t.Fatal("missing dst was created by the fallback")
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

func TestTrashMemoNameCollisions(t *testing.T) {
	lib, _ := Create(t.TempDir(), "L")
	id := "019b0000-0000-7000-8000-00000000000c"
	var names []string
	for _, dir := range []string{"a", "b", "c", "d"} {
		rel := dir + "/" + id + ".html"
		doc := memo.New(id, time.Now())
		doc.Title = "消す " + dir
		if _, err := lib.WriteMemo(rel, doc); err != nil {
			t.Fatal(err)
		}
		name, err := lib.TrashMemo(rel)
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	seen := map[string]bool{}
	for _, n := range names {
		if seen[n] {
			t.Fatalf("duplicate trash name: %v", names)
		}
		seen[n] = true
		if _, err := os.Stat(filepath.Join(lib.Root, PrismaDirName, TrashDirName, n)); err != nil {
			t.Fatalf("trash file missing for %s: %v", n, err)
		}
	}
}

func TestDeleteNotebookRejectsPathsOutsideLibrary(t *testing.T) {
	parent := t.TempDir()
	lib, err := Create(filepath.Join(parent, "lib"), "L")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := lib.CreateNotebook("", "仕事"); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(parent, "out")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(out, "keep.txt")
	if err := os.WriteFile(file, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "/", ".", "..", "../out", "仕事/../..", "a/../../out", "..\\out", "仕事\\..\\..\\out", "仕事//x"} {
		if _, err := lib.InspectNotebook(bad); err == nil {
			t.Fatalf("InspectNotebook(%q) accepted an invalid path", bad)
		}
		if _, err := lib.DeleteNotebook(bad, []string{"../out/keep.txt"}); err == nil {
			t.Fatalf("DeleteNotebook(%q) accepted an invalid path", bad)
		}
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("file outside the library was removed: %v", err)
	}
}

func TestDeleteNotebookSymlinks(t *testing.T) {
	parent := t.TempDir()
	lib, err := Create(filepath.Join(parent, "lib"), "L")
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(parent, "outside")
	if err := os.MkdirAll(filepath.Join(outside, "tmp"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "tmp", "lock"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "target.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(outside, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "sub", "keep.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(lib.Root, "link")); err != nil {
		t.Skipf("symlink not available: %v", err)
	}
	for _, rel := range []string{"link", "link/sub"} {
		if _, err := lib.InspectNotebook(rel); err == nil {
			t.Fatalf("InspectNotebook followed a symlinked notebook: %s", rel)
		}
		if _, err := lib.DeleteNotebook(rel, nil); err == nil {
			t.Fatalf("DeleteNotebook followed a symlinked notebook: %s", rel)
		}
	}
	if _, err := os.Stat(filepath.Join(outside, "sub", "keep.txt")); err != nil {
		t.Fatalf("target behind a symlinked notebook was affected: %v", err)
	}

	if _, _, err := lib.CreateNotebook("", "仕事"); err != nil {
		t.Fatal(err)
	}
	linkFile := filepath.Join(lib.Root, "仕事", "target-link.txt")
	if err := os.Symlink(filepath.Join(outside, "target.txt"), linkFile); err != nil {
		t.Fatal(err)
	}
	info, err := lib.InspectNotebook("仕事")
	if err != nil {
		t.Fatal(err)
	}
	if len(info.Others) != 1 || info.Others[0] != "仕事/target-link.txt" {
		t.Fatalf("info.Others = %v", info.Others)
	}
	if _, err := lib.DeleteNotebook("仕事", info.Others); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(outside, "target.txt")); err != nil {
		t.Fatalf("symlink target outside the library was removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "tmp", "lock")); err != nil {
		t.Fatalf("target of a symlinked notebook was affected: %v", err)
	}
}
