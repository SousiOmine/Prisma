package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SousiOmine/Prisma/internal/memo"
	"github.com/SousiOmine/Prisma/internal/vault"
)

func newTestCore(t *testing.T) *Core {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PRISMA_CONFIG_DIR", filepath.Join(dir, "config"))
	t.Setenv("PRISMA_DATA_DIR", filepath.Join(dir, "data"))
	t.Setenv("PRISMA_LIBRARY_DIR", filepath.Join(dir, "Documents", "Prisma"))
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

func TestLibraryLifecycle(t *testing.T) {
	c := newTestCore(t)
	lib, err := c.CreateLibrary("メモ")
	if err != nil {
		t.Fatal(err)
	}
	if lib.Name != "メモ" || !vault.IsLibrary(lib.Path) {
		t.Fatalf("lib = %+v", lib)
	}
	if _, err := os.Stat(filepath.Join(lib.Path, ".prisma", "library.json")); err != nil {
		t.Fatal(err)
	}
	st := c.State()
	if len(st.Libraries) != 1 || st.Libraries[0].ID != lib.ID {
		t.Fatalf("state = %+v", st)
	}
	// Adding the same folder again is idempotent.
	again, err := c.AddLibrary(lib.Path)
	if err != nil || again.ID != lib.ID {
		t.Fatalf("AddLibrary again = %+v, %v", again, err)
	}
	if len(c.State().Libraries) != 1 {
		t.Fatal("library was registered twice")
	}
	if err := c.RemoveLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	if len(c.State().Libraries) != 0 {
		t.Fatal("library was not removed")
	}
	if !vault.IsLibrary(lib.Path) {
		t.Fatal("removing a library must not delete its files")
	}
}

func TestNotebookMemoFlow(t *testing.T) {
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
	if nb.Name != "仕事" || nb.RelPath != "仕事" {
		t.Fatalf("notebook = %+v", nb)
	}
	list, err := c.ListNotebooks(lib.ID)
	if err != nil || len(list) != 1 || list[0].ID != nb.ID {
		t.Fatalf("ListNotebooks = %+v, %v", list, err)
	}

	m, err := c.CreateMemo(lib.ID, nb.ID)
	if err != nil {
		t.Fatal(err)
	}
	if m.NotebookID != nb.ID || m.Title != "" {
		t.Fatalf("created = %+v", m)
	}
	if _, err := os.Stat(filepath.Join(lib.Path, "仕事", m.ID+".html")); err != nil {
		t.Fatalf("memo file not in notebook folder: %v", err)
	}

	saved, err := c.SaveMemo(lib.ID, m.ID, "買い物リスト", "<p>りんご と みかん</p>")
	if err != nil {
		t.Fatal(err)
	}
	if saved.Title != "買い物リスト" {
		t.Fatalf("saved = %+v", saved)
	}
	data, _ := os.ReadFile(filepath.Join(lib.Path, "仕事", m.ID+".html"))
	if !strings.Contains(string(data), "<title>買い物リスト</title>") {
		t.Fatalf("file does not contain the title: %s", data)
	}

	got, err := c.GetMemo(lib.ID, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.BodyHTML != "<p>りんご と みかん</p>" || got.Title != "買い物リスト" {
		t.Fatalf("got = %+v", got)
	}

	all, _ := c.ListMemos(lib.ID, ListFilter{})
	if len(all) != 1 || all[0].ID != m.ID {
		t.Fatalf("all = %+v", all)
	}
	inNB, _ := c.ListMemos(lib.ID, ListFilter{NotebookID: nb.ID})
	if len(inNB) != 1 {
		t.Fatalf("inNB = %+v", inNB)
	}
	unfiled, _ := c.ListMemos(lib.ID, ListFilter{Unfiled: true})
	if len(unfiled) != 0 {
		t.Fatalf("unfiled = %+v", unfiled)
	}

	hits, err := c.Search(lib.ID, "りんご", 10)
	if err != nil || len(hits) != 1 || hits[0].ID != m.ID {
		t.Fatalf("Search = %+v, %v", hits, err)
	}

	if _, err := c.TrashMemo(lib.ID, m.ID); err != nil {
		t.Fatal(err)
	}
	all, _ = c.ListMemos(lib.ID, ListFilter{})
	if len(all) != 0 {
		t.Fatalf("after trash = %+v", all)
	}
	entries, _ := os.ReadDir(filepath.Join(lib.Path, ".prisma", "trash"))
	if len(entries) != 1 {
		t.Fatalf("trash entries = %d", len(entries))
	}
}

func TestDuplicateMemo(t *testing.T) {
	c := newTestCore(t)
	lib, _ := c.CreateLibrary("メモ")
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	nb, _ := c.CreateNotebook(lib.ID, "", "仕事")
	m, _ := c.CreateMemo(lib.ID, nb.ID)
	if _, err := c.SaveMemo(lib.ID, m.ID, "買い物リスト", "<p>りんご</p>"); err != nil {
		t.Fatal(err)
	}

	dup, err := c.DuplicateMemo(lib.ID, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if dup.ID == m.ID {
		t.Fatal("duplicate reused the source memo ID")
	}
	if dup.Title != "買い物リスト のコピー" || dup.BodyHTML != "<p>りんご</p>" || dup.NotebookID != nb.ID {
		t.Fatalf("dup = %+v", dup)
	}
	if _, err := os.Stat(filepath.Join(lib.Path, "仕事", dup.ID+".html")); err != nil {
		t.Fatalf("duplicate file not written: %v", err)
	}
	gotDup, err := c.GetMemo(lib.ID, dup.ID)
	if err != nil || gotDup.Title != dup.Title || gotDup.BodyHTML != dup.BodyHTML {
		t.Fatalf("gotDup = %+v, %v", gotDup, err)
	}
	if _, err := c.GetMemo(lib.ID, m.ID); err != nil {
		t.Fatalf("source memo missing after duplicate: %v", err)
	}
	all, _ := c.ListMemos(lib.ID, ListFilter{NotebookID: nb.ID})
	if len(all) != 2 {
		t.Fatalf("notebook memos = %+v", all)
	}
}

func TestMoveMemo(t *testing.T) {
	c := newTestCore(t)
	lib, _ := c.CreateLibrary("メモ")
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	work, _ := c.CreateNotebook(lib.ID, "", "仕事")
	home, _ := c.CreateNotebook(lib.ID, "", "家事")
	m, _ := c.CreateMemo(lib.ID, work.ID)
	if _, err := c.SaveMemo(lib.ID, m.ID, "移動するメモ", "<p>本文</p>"); err != nil {
		t.Fatal(err)
	}

	moved, err := c.MoveMemo(lib.ID, m.ID, home.ID)
	if err != nil {
		t.Fatal(err)
	}
	if moved.NotebookID != home.ID || moved.Title != "移動するメモ" || moved.BodyHTML != "<p>本文</p>" {
		t.Fatalf("moved = %+v", moved)
	}
	if _, err := os.Stat(filepath.Join(lib.Path, "家事", m.ID+".html")); err != nil {
		t.Fatalf("memo file not in target notebook: %v", err)
	}
	if _, err := os.Stat(filepath.Join(lib.Path, "仕事", m.ID+".html")); !os.IsNotExist(err) {
		t.Fatal("memo file still exists in source notebook")
	}
	got, err := c.GetMemo(lib.ID, m.ID)
	if err != nil || got.NotebookID != home.ID || got.BodyHTML != "<p>本文</p>" {
		t.Fatalf("got after move = %+v, %v", got, err)
	}
	inWork, _ := c.ListMemos(lib.ID, ListFilter{NotebookID: work.ID})
	inHome, _ := c.ListMemos(lib.ID, ListFilter{NotebookID: home.ID})
	if len(inWork) != 0 || len(inHome) != 1 {
		t.Fatalf("work = %+v, home = %+v", inWork, inHome)
	}

	unfiled, err := c.MoveMemo(lib.ID, m.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if unfiled.NotebookID != "" {
		t.Fatalf("unfiled = %+v", unfiled)
	}
	if _, err := os.Stat(filepath.Join(lib.Path, m.ID+".html")); err != nil {
		t.Fatalf("memo file not in library root: %v", err)
	}
	if _, err := c.MoveMemo(lib.ID, m.ID, "missing"); err == nil {
		t.Fatal("moving to a missing notebook did not fail")
	}
}

func TestRefreshPicksUpExternalFiles(t *testing.T) {
	c := newTestCore(t)
	lib, _ := c.CreateLibrary("メモ")
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	// Write a memo the way another device (synced by an external tool) would.
	id := "019b0000-0000-7000-8000-0000000000aa"
	doc := memo.New(id, time.Now())
	doc.Title = "外から来たメモ"
	doc.BodyHTML = "<p>同期された本文</p>"
	path := filepath.Join(lib.Path, id+".html")
	if err := os.WriteFile(path, memo.Encode(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := c.RefreshLibrary(lib.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 1 {
		t.Fatalf("res = %+v", res)
	}
	got, err := c.GetMemo(lib.ID, id)
	if err != nil || got.Title != "外から来たメモ" {
		t.Fatalf("got = %+v, %v", got, err)
	}
	// A second refresh without changes parses nothing.
	res, _ = c.RefreshLibrary(lib.ID)
	if res.Added != 0 || res.Unchanged != 1 {
		t.Fatalf("second res = %+v", res)
	}
	// Removing the file removes the memo from the index.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	res, _ = c.RefreshLibrary(lib.ID)
	if res.Removed != 1 {
		t.Fatalf("after remove res = %+v", res)
	}
	if _, err := c.GetMemo(lib.ID, id); err == nil {
		t.Fatal("memo still readable after file deletion")
	}
}

func TestRefreshDropsMemoThatStoppedBeingOne(t *testing.T) {
	c := newTestCore(t)
	lib, err := c.CreateLibrary("メモ")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	id := "019b0000-0000-7000-8000-0000000000bb"
	doc := memo.New(id, time.Now())
	doc.Title = "メモとして書かれたファイル"
	doc.BodyHTML = "<p>本文</p>"
	path := filepath.Join(lib.Path, id+".html")
	if err := os.WriteFile(path, memo.Encode(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := c.RefreshLibrary(lib.ID)
	if err != nil || res.Added != 1 {
		t.Fatalf("res = %+v, %v", res, err)
	}
	// 外部で prisma:id のメタを消した。もう Prisma のメモではない。
	if err := os.WriteFile(path, []byte("<!doctype html><html><head><title>ただのHTML</title></head><body><p>本文</p></body></html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = c.RefreshLibrary(lib.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Removed != 1 || !res.Changed() {
		t.Fatalf("non-memo file was not reported as removed: %+v", res)
	}
	if _, err := c.GetMemo(lib.ID, id); err == nil {
		t.Fatal("memo stayed in the index after losing its metadata")
	}
}

func TestRemoveLibraryWithMissingFolder(t *testing.T) {
	c := newTestCore(t)
	lib, err := c.CreateLibrary("メモ")
	if err != nil {
		t.Fatal(err)
	}
	// 一度開いて索引のハンドルを持たせてから、フォルダごと消える。
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(lib.Path); err != nil {
		t.Fatal(err)
	}
	st := c.State()
	if len(st.Libraries) != 1 || !st.Libraries[0].Missing || st.Libraries[0].ID != missingID(lib.Path) {
		t.Fatalf("state after folder removal = %+v", st.Libraries)
	}
	if err := c.RemoveLibrary(st.Libraries[0].ID); err != nil {
		t.Fatalf("RemoveLibrary(missing): %v", err)
	}
	if got := c.State().Libraries; len(got) != 0 {
		t.Fatalf("libraries after removal = %+v", got)
	}
	if len(c.open) != 0 {
		t.Fatalf("open libraries after removal = %d", len(c.open))
	}
}

func TestRenameNotebookKeepsMemos(t *testing.T) {
	c := newTestCore(t)
	lib, _ := c.CreateLibrary("メモ")
	c.RefreshLibrary(lib.ID)
	nb, _ := c.CreateNotebook(lib.ID, "", "旧名")
	m, _ := c.CreateMemo(lib.ID, nb.ID)
	c.SaveMemo(lib.ID, m.ID, "残るメモ", "<p>本文</p>")

	renamed, err := c.RenameNotebook(lib.ID, nb.ID, "新名")
	if err != nil {
		t.Fatal(err)
	}
	if renamed.RelPath != "新名" || renamed.ID != nb.ID {
		t.Fatalf("renamed = %+v", renamed)
	}
	got, err := c.GetMemo(lib.ID, m.ID)
	if err != nil || got.Title != "残るメモ" || got.NotebookID != nb.ID {
		t.Fatalf("got = %+v, %v", got, err)
	}
}

func TestAppearanceSettings(t *testing.T) {
	c := newTestCore(t)
	if a := c.State().Appearance; a.Theme != DefaultTheme || a.Accent != DefaultAccent {
		t.Fatalf("default appearance = %+v", a)
	}
	got, err := c.SetAppearance("dark", "#3B6FD4")
	if err != nil {
		t.Fatal(err)
	}
	if got.Theme != "dark" || got.Accent != "#3b6fd4" {
		t.Fatalf("set appearance = %+v", got)
	}
	if a := c.State().Appearance; a != got {
		t.Fatalf("state appearance = %+v, want %+v", a, got)
	}
	if _, err := c.SetAppearance("neon", "#3b6fd4"); err == nil {
		t.Fatal("invalid theme was accepted")
	}
	if _, err := c.SetAppearance("dark", "blue"); err == nil {
		t.Fatal("invalid accent was accepted")
	}
	c.Close()
	again, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if a := again.State().Appearance; a != got {
		t.Fatalf("reopened appearance = %+v, want %+v", a, got)
	}
}

func TestImageQualitySetting(t *testing.T) {
	c := newTestCore(t)
	if e := c.State().Editor; e.ImageQuality != ImageQualityCompress {
		t.Fatalf("default editor settings = %+v", e)
	}
	got, err := c.SetImageQuality(ImageQualityOriginal)
	if err != nil {
		t.Fatal(err)
	}
	if got.ImageQuality != ImageQualityOriginal {
		t.Fatalf("set editor settings = %+v", got)
	}
	if e := c.State().Editor; e != got {
		t.Fatalf("state editor settings = %+v, want %+v", e, got)
	}
	if _, err := c.SetImageQuality("tiny"); err == nil {
		t.Fatal("invalid image quality was accepted")
	}
	c.Close()
	again, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if e := again.State().Editor; e != got {
		t.Fatalf("reopened editor settings = %+v, want %+v", e, got)
	}
}

func TestSaveMemoReturnsSameBodyAsGetMemo(t *testing.T) {
	c := newTestCore(t)
	lib, err := c.CreateLibrary("メモ")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	m, err := c.CreateMemo(lib.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	body := `<img src="../.prisma/attachments/x.png" alt="x"><p>本文</p>`
	saved, err := c.SaveMemo(lib.ID, m.ID, "題名", body)
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.GetMemo(lib.ID, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if saved.BodyHTML != got.BodyHTML {
		t.Fatalf("SaveMemo body = %q, GetMemo body = %q", saved.BodyHTML, got.BodyHTML)
	}
	if saved.UpdatedAt != got.UpdatedAt {
		t.Fatalf("SaveMemo updatedAt = %q, GetMemo updatedAt = %q", saved.UpdatedAt, got.UpdatedAt)
	}
}
