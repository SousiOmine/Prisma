package core

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/SousiOmine/Prisma/internal/memo"
	"github.com/SousiOmine/Prisma/internal/vault"
)

func TestTrashListRestoreDelete(t *testing.T) {
	c := newTestCore(t)
	lib, err := c.CreateLibrary("メモ")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	nb, err := c.CreateNotebook(lib.ID, "", "仕事")
	if err != nil {
		t.Fatal(err)
	}
	m, err := c.CreateMemo(lib.ID, nb.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.SaveMemo(lib.ID, m.ID, "消すメモ", "<p>本文です</p>"); err != nil {
		t.Fatal(err)
	}
	trashName, err := c.TrashMemo(lib.ID, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(trashName, ".html") {
		t.Fatalf("trash name = %q", trashName)
	}

	list, err := c.ListTrash(lib.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("ListTrash = %+v", list)
	}
	e := list[0]
	if e.Name != trashName {
		t.Fatalf("entry name = %q, want %q", e.Name, trashName)
	}
	if e.MemoID != m.ID || e.Title != "消すメモ" || !strings.Contains(e.Snippet, "本文です") {
		t.Fatalf("entry = %+v", e)
	}
	if e.Origin != "仕事" || e.From != "仕事/"+m.ID+".html" {
		t.Fatalf("entry origin = %+v", e)
	}
	if e.DeletedAt == "" || !strings.HasSuffix(e.Name, ".html") {
		t.Fatalf("entry meta = %+v", e)
	}

	detail, err := c.GetTrash(lib.ID, e.Name)
	if err != nil {
		t.Fatal(err)
	}
	if detail.BodyHTML != "<p>本文です</p>" || detail.Title != "消すメモ" || detail.Origin != "仕事" {
		t.Fatalf("detail = %+v", detail)
	}

	restored, err := c.RestoreTrash(lib.ID, e.Name)
	if err != nil {
		t.Fatal(err)
	}
	if restored.ID != m.ID || restored.NotebookID != nb.ID || restored.Title != "消すメモ" {
		t.Fatalf("restored = %+v", restored)
	}
	if _, err := os.Stat(filepath.Join(lib.Path, "仕事", m.ID+".html")); err != nil {
		t.Fatalf("restored file missing: %v", err)
	}
	data, _ := os.ReadFile(filepath.Join(lib.Path, "仕事", m.ID+".html"))
	if strings.Contains(string(data), "prisma:trashed-from") {
		t.Fatal("trashed-from meta was not cleared on restore")
	}
	if list, _ := c.ListTrash(lib.ID); len(list) != 0 {
		t.Fatalf("trash after restore = %+v", list)
	}
	if all, _ := c.ListMemos(lib.ID, ListFilter{}); len(all) != 1 || all[0].ID != m.ID {
		t.Fatalf("memos after restore = %+v", all)
	}

	if _, err := c.TrashMemo(lib.ID, m.ID); err != nil {
		t.Fatal(err)
	}
	list, _ = c.ListTrash(lib.ID)
	if len(list) != 1 {
		t.Fatalf("trash after second delete = %+v", list)
	}
	if err := c.DeleteTrashEntry(lib.ID, list[0].Name); err != nil {
		t.Fatal(err)
	}
	if list, _ := c.ListTrash(lib.ID); len(list) != 0 {
		t.Fatalf("trash after permanent delete = %+v", list)
	}
	if err := c.DeleteTrashEntry(lib.ID, list[0].Name); err == nil {
		t.Fatal("deleting a missing trash entry should fail")
	}
}

func TestEmptyTrash(t *testing.T) {
	c := newTestCore(t)
	lib, _ := c.CreateLibrary("メモ")
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	nb, _ := c.CreateNotebook(lib.ID, "", "仕事")
	for i := 0; i < 2; i++ {
		m, err := c.CreateMemo(lib.ID, nb.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.TrashMemo(lib.ID, m.ID); err != nil {
			t.Fatal(err)
		}
	}
	if list, _ := c.ListTrash(lib.ID); len(list) != 2 {
		t.Fatalf("ListTrash = %+v", list)
	}
	removed, err := c.EmptyTrash(lib.ID)
	if err != nil {
		t.Fatal(err)
	}
	if removed != 2 {
		t.Fatalf("removed = %d, want 2", removed)
	}
	if list, _ := c.ListTrash(lib.ID); len(list) != 0 {
		t.Fatalf("trash after empty = %+v", list)
	}
	removed, err = c.EmptyTrash(lib.ID)
	if err != nil || removed != 0 {
		t.Fatalf("empty trash again = %d, %v", removed, err)
	}
}

func TestDeleteNotebookMovesSubtreeToTrash(t *testing.T) {
	c := newTestCore(t)
	lib, _ := c.CreateLibrary("メモ")
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	parent, err := c.CreateNotebook(lib.ID, "", "仕事")
	if err != nil {
		t.Fatal(err)
	}
	child, err := c.CreateNotebook(lib.ID, parent.ID, "打ち合わせ")
	if err != nil {
		t.Fatal(err)
	}
	other, err := c.CreateNotebook(lib.ID, "", "暮らし")
	if err != nil {
		t.Fatal(err)
	}
	mp, _ := c.CreateMemo(lib.ID, parent.ID)
	if _, err := c.SaveMemo(lib.ID, mp.ID, "親メモ", "<p>親</p>"); err != nil {
		t.Fatal(err)
	}
	mc, _ := c.CreateMemo(lib.ID, child.ID)
	if _, err := c.SaveMemo(lib.ID, mc.ID, "子メモ", "<p>子</p>"); err != nil {
		t.Fatal(err)
	}
	mo, _ := c.CreateMemo(lib.ID, other.ID)
	if _, err := c.SaveMemo(lib.ID, mo.ID, "別メモ", "<p>別</p>"); err != nil {
		t.Fatal(err)
	}

	count, err := c.DeleteNotebook(lib.ID, parent.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("trashed count = %d, want 2", count)
	}
	if _, err := os.Stat(filepath.Join(lib.Path, "仕事")); !os.IsNotExist(err) {
		t.Fatalf("notebook folder still exists: %v", err)
	}
	nbs, err := c.ListNotebooks(lib.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(nbs) != 1 || nbs[0].ID != other.ID {
		t.Fatalf("notebooks after delete = %+v", nbs)
	}
	all, _ := c.ListMemos(lib.ID, ListFilter{})
	if len(all) != 1 || all[0].ID != mo.ID {
		t.Fatalf("memos after delete = %+v", all)
	}
	trash, err := c.ListTrash(lib.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(trash) != 2 {
		t.Fatalf("trash = %+v", trash)
	}
	origins := map[string]string{}
	for _, e := range trash {
		origins[e.Title] = e.Origin
	}
	if origins["親メモ"] != "仕事" || origins["子メモ"] != "仕事/打ち合わせ" {
		t.Fatalf("trash origins = %+v", origins)
	}
}

func TestRestoreRecreatesDeletedNotebook(t *testing.T) {
	c := newTestCore(t)
	lib, _ := c.CreateLibrary("メモ")
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	parent, _ := c.CreateNotebook(lib.ID, "", "仕事")
	child, err := c.CreateNotebook(lib.ID, parent.ID, "打ち合わせ")
	if err != nil {
		t.Fatal(err)
	}
	m, _ := c.CreateMemo(lib.ID, child.ID)
	if _, err := c.SaveMemo(lib.ID, m.ID, "戻すメモ", "<p>戻す</p>"); err != nil {
		t.Fatal(err)
	}
	count, err := c.DeleteNotebook(lib.ID, child.ID, nil)
	if err != nil || count != 1 {
		t.Fatalf("DeleteNotebook = %d, %v", count, err)
	}
	trash, _ := c.ListTrash(lib.ID)
	if len(trash) != 1 || trash[0].Origin != "仕事/打ち合わせ" {
		t.Fatalf("trash = %+v", trash)
	}
	restored, err := c.RestoreTrash(lib.ID, trash[0].Name)
	if err != nil {
		t.Fatal(err)
	}
	if restored.ID != m.ID || restored.Title != "戻すメモ" {
		t.Fatalf("restored = %+v", restored)
	}
	nbs, _ := c.ListNotebooks(lib.ID)
	var recreated *NotebookInfo
	for i := range nbs {
		if nbs[i].RelPath == "仕事/打ち合わせ" {
			recreated = &nbs[i]
		}
	}
	if recreated == nil {
		t.Fatalf("notebook was not recreated: %+v", nbs)
	}
	if recreated.ParentID != parent.ID {
		t.Fatalf("recreated parent = %+v", recreated)
	}
	if restored.NotebookID != recreated.ID {
		t.Fatalf("restored notebook = %s, want %s", restored.NotebookID, recreated.ID)
	}
	if _, ok := mustReadNotebookMeta(t, lib.Path, "仕事/打ち合わせ"); !ok {
		t.Fatal("recreated notebook has no .notebook.json")
	}
	all, _ := c.ListMemos(lib.ID, ListFilter{})
	if len(all) != 1 || all[0].ID != m.ID {
		t.Fatalf("memos after restore = %+v", all)
	}
}

func mustReadNotebookMeta(t *testing.T, root, rel string) (string, bool) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel), ".notebook.json"))
	if err != nil {
		return "", false
	}
	return string(data), len(data) > 0
}

func TestDeleteNotebookRefusesForeignFiles(t *testing.T) {
	c := newTestCore(t)
	lib, _ := c.CreateLibrary("メモ")
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	nb, _ := c.CreateNotebook(lib.ID, "", "仕事")
	m, _ := c.CreateMemo(lib.ID, nb.ID)
	if _, err := c.SaveMemo(lib.ID, m.ID, "残すメモ", "<p>残す</p>"); err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(lib.Path, "仕事", "メモ以外.txt")
	if err := os.WriteFile(foreign, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := c.DeleteNotebook(lib.ID, nb.ID, nil); err == nil {
		t.Fatal("DeleteNotebook should refuse a notebook with a foreign file")
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Fatalf("foreign file was removed: %v", err)
	}
	if all, _ := c.ListMemos(lib.ID, ListFilter{}); len(all) != 1 || all[0].ID != m.ID {
		t.Fatalf("memo was affected: %+v", all)
	}
	if trash, _ := c.ListTrash(lib.ID); len(trash) != 0 {
		t.Fatalf("trash should stay empty: %+v", trash)
	}
}

func TestRestoreTrashIntoExistingFileFails(t *testing.T) {
	c := newTestCore(t)
	lib, _ := c.CreateLibrary("メモ")
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	nb, _ := c.CreateNotebook(lib.ID, "", "仕事")
	m, _ := c.CreateMemo(lib.ID, nb.ID)
	if _, err := c.SaveMemo(lib.ID, m.ID, "元のメモ", "<p>元</p>"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.TrashMemo(lib.ID, m.ID); err != nil {
		t.Fatal(err)
	}
	trash, _ := c.ListTrash(lib.ID)
	if len(trash) != 1 {
		t.Fatalf("trash = %+v", trash)
	}
	if err := os.WriteFile(filepath.Join(lib.Path, "仕事", m.ID+".html"), []byte("existing"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := c.RestoreTrash(lib.ID, trash[0].Name); err == nil {
		t.Fatal("RestoreTrash should not overwrite an existing file")
	}
	if list, _ := c.ListTrash(lib.ID); len(list) != 1 {
		t.Fatalf("trash entry should stay after failed restore: %+v", list)
	}
}

func TestDeleteNotebookRefusesNonMemoHTMLAndIgnoredDir(t *testing.T) {
	c := newTestCore(t)
	lib, _ := c.CreateLibrary("メモ")
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	nb, _ := c.CreateNotebook(lib.ID, "", "仕事")
	if err := os.WriteFile(filepath.Join(lib.Path, "仕事", "page.html"), []byte("<html><body>not prisma</body></html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := c.DeleteNotebook(lib.ID, nb.ID, nil); err == nil {
		t.Fatal("DeleteNotebook should refuse a non-Prisma HTML file")
	}
	if _, err := os.Stat(filepath.Join(lib.Path, "仕事", "page.html")); err != nil {
		t.Fatalf("non-memo HTML was removed: %v", err)
	}
	if trash, _ := c.ListTrash(lib.ID); len(trash) != 0 {
		t.Fatalf("trash should stay empty: %+v", trash)
	}

	if err := os.Remove(filepath.Join(lib.Path, "仕事", "page.html")); err != nil {
		t.Fatal(err)
	}
	hidden := filepath.Join(lib.Path, "仕事", ".hidden")
	if err := os.MkdirAll(hidden, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hidden, "data.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := c.DeleteNotebook(lib.ID, nb.ID, nil); err == nil {
		t.Fatal("DeleteNotebook should refuse a notebook with an ignored folder")
	}
	if _, err := os.Stat(filepath.Join(hidden, "data.txt")); err != nil {
		t.Fatalf("ignored folder contents were removed: %v", err)
	}
}

func TestDeleteNotebookIncludeOthers(t *testing.T) {
	c := newTestCore(t)
	lib, _ := c.CreateLibrary("メモ")
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	nb, _ := c.CreateNotebook(lib.ID, "", "Rubbish")
	m, _ := c.CreateMemo(lib.ID, nb.ID)
	if _, err := c.SaveMemo(lib.ID, m.ID, "残すメモ", "<p>残す</p>"); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(lib.Path, "Rubbish")
	write := func(rel string, data string) string {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	lock := write("tmp/lock", "x")
	write("page.html", "<html><body>not prisma</body></html>")
	write(".hidden/data.txt", "x")

	info, err := c.GetNotebookDeleteInfo(lib.ID, nb.ID)
	if err != nil {
		t.Fatal(err)
	}
	if info.Memos != 1 {
		t.Fatalf("info.Memos = %d, want 1", info.Memos)
	}
	want := []string{"Rubbish/.hidden", "Rubbish/page.html", "Rubbish/tmp/lock"}
	got := append([]string(nil), info.Others...)
	sort.Strings(got)
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("info.Others = %v, want %v", got, want)
	}

	// No confirmation: refuse and leave everything in place.
	if _, err := c.DeleteNotebook(lib.ID, nb.ID, nil); err == nil {
		t.Fatal("DeleteNotebook without confirmation should refuse")
	}
	// A snapshot that does not match the folder is refused too.
	if _, err := c.DeleteNotebook(lib.ID, nb.ID, []string{"Rubbish/tmp/lock"}); err == nil {
		t.Fatal("DeleteNotebook with a stale snapshot should refuse")
	}
	// A file that appeared after the inspection makes the snapshot stale.
	extra := write("new.txt", "new")
	if _, err := c.DeleteNotebook(lib.ID, nb.ID, info.Others); err == nil {
		t.Fatal("DeleteNotebook should refuse when the contents changed after inspection")
	}
	if err := os.Remove(extra); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(lock); err != nil {
		t.Fatalf("refused delete removed files: %v", err)
	}
	if trash, _ := c.ListTrash(lib.ID); len(trash) != 0 {
		t.Fatalf("trash after refused delete = %+v", trash)
	}

	count, err := c.DeleteNotebook(lib.ID, nb.ID, info.Others)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("count = %d, want 1", count)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("notebook folder still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "page.html")); !os.IsNotExist(err) {
		t.Fatalf("confirmed non-memo HTML was not removed: %v", err)
	}
	trash, _ := c.ListTrash(lib.ID)
	if len(trash) != 1 || trash[0].MemoID != m.ID {
		t.Fatalf("trash = %+v, want only the memo", trash)
	}
	if nbs, _ := c.ListNotebooks(lib.ID); len(nbs) != 0 {
		t.Fatalf("notebooks = %+v", nbs)
	}
}

func TestRestoreTrashFallbackAndBlockedParent(t *testing.T) {
	c := newTestCore(t)
	lib, _ := c.CreateLibrary("メモ")
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	op, err := c.ensureOpenLocked(lib.ID)
	if err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	id1 := "019b0000-0000-7000-8000-0000000000f1"
	doc1 := memo.New(id1, time.Now())
	doc1.Title = "フォールバック"
	doc1.BodyHTML = "<p>本文</p>"
	doc1.TrashedFrom = "../outside.html"
	if _, err := op.lib.WriteMemo(vault.PrismaDirName+"/"+vault.TrashDirName+"/fallback.html", doc1); err != nil {
		c.mu.Unlock()
		t.Fatal(err)
	}
	id2 := "019b0000-0000-7000-8000-0000000000f2"
	doc2 := memo.New(id2, time.Now())
	doc2.Title = "ブロック"
	doc2.BodyHTML = "<p>本文</p>"
	doc2.TrashedFrom = "ブロック/" + id2 + ".html"
	if _, err := op.lib.WriteMemo(vault.PrismaDirName+"/"+vault.TrashDirName+"/blocked.html", doc2); err != nil {
		c.mu.Unlock()
		t.Fatal(err)
	}
	c.mu.Unlock()

	if err := os.WriteFile(filepath.Join(lib.Path, "ブロック"), []byte("file"), 0o644); err != nil {
		t.Fatal(err)
	}

	restored, err := c.RestoreTrash(lib.ID, "fallback.html")
	if err != nil {
		t.Fatal(err)
	}
	if restored.ID != id1 || restored.NotebookID != "" {
		t.Fatalf("restored = %+v", restored)
	}
	if _, err := os.Stat(filepath.Join(lib.Path, id1+".html")); err != nil {
		t.Fatalf("fallback memo was not restored to the library root: %v", err)
	}
	if _, err := os.Stat(filepath.Join(lib.Path, "..")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(lib.Path), "outside.html")); !os.IsNotExist(err) {
		t.Fatalf("memo escaped the library root: %v", err)
	}

	if _, err := c.RestoreTrash(lib.ID, "blocked.html"); err == nil {
		t.Fatal("RestoreTrash should fail when the destination folder is a file")
	}
	if data, err := os.ReadFile(filepath.Join(lib.Path, "ブロック")); err != nil || string(data) != "file" {
		t.Fatalf("blocking file changed: %q, %v", data, err)
	}
	if list, _ := c.ListTrash(lib.ID); len(list) != 1 || list[0].Name != "blocked.html" {
		t.Fatalf("blocked entry should stay in trash: %+v", list)
	}
}
