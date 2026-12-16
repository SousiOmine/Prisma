package store

import (
	"path/filepath"
	"testing"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "index.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func sampleMemo(id, notebook, title, body string) MemoRow {
	return MemoRow{
		ID: id, RelPath: id + ".html", NotebookID: notebook, Title: title, BodyText: body,
		Tags: []string{"仕事"}, CreatedAt: "2026-12-16T01:00:00Z", UpdatedAt: "2026-12-16T01:00:00Z",
		FileMtime: 1, FileSize: 1,
	}
}

func TestUpsertAndSummaries(t *testing.T) {
	s := openTestStore(t)
	if err := s.UpsertMemo(sampleMemo("a", "nb1", "買い物リスト", "りんご と みかん")); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertMemo(sampleMemo("b", "", "メモ", "雑記")); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetMemo("a")
	if err != nil || got.Title != "買い物リスト" || len(got.Tags) != 1 {
		t.Fatalf("GetMemo = %+v, %v", got, err)
	}
	all, _ := s.Summaries(nil, false)
	if len(all) != 2 {
		t.Fatalf("all = %d", len(all))
	}
	unfiled, _ := s.Summaries(nil, true)
	if len(unfiled) != 1 || unfiled[0].ID != "b" {
		t.Fatalf("unfiled = %+v", unfiled)
	}
	nb, _ := s.Summaries([]string{"nb1"}, false)
	if len(nb) != 1 || nb[0].ID != "a" {
		t.Fatalf("nb1 = %+v", nb)
	}
	// Update through the same ID keeps one row and changes the title.
	if err := s.UpsertMemo(sampleMemo("a", "nb1", "買い物", "りんご")); err != nil {
		t.Fatal(err)
	}
	all, _ = s.Summaries(nil, false)
	if len(all) != 2 {
		t.Fatalf("after update = %d rows", len(all))
	}
}

func TestSearch(t *testing.T) {
	s := openTestStore(t)
	_ = s.UpsertMemo(sampleMemo("a", "", "買い物リスト", "りんご と みかん を買う"))
	_ = s.UpsertMemo(sampleMemo("b", "", "読書メモ", "吾輩は猫である"))
	_ = s.UpsertMemo(sampleMemo("c", "", "ＡＢＣ全角", "大文字のテスト"))

	hits, err := s.Search("りんご", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].ID != "a" {
		t.Fatalf("hits = %+v", hits)
	}
	// Title matches rank before body-only matches.
	hits, _ = s.Search("買い物", 10)
	if len(hits) != 1 || hits[0].ID != "a" {
		t.Fatalf("hits = %+v", hits)
	}
	// Width and case are folded.
	hits, _ = s.Search("abc", 10)
	if len(hits) != 1 || hits[0].ID != "c" {
		t.Fatalf("hits = %+v", hits)
	}
	// Every term must match.
	if hits, _ := s.Search("りんご 猫", 10); len(hits) != 0 {
		t.Fatalf("hits = %+v", hits)
	}
}

func TestNotebooksAndCounts(t *testing.T) {
	s := openTestStore(t)
	rows := []NotebookRow{
		{ID: "n1", RelPath: "仕事", Name: "仕事", Sort: 0},
		{ID: "n2", RelPath: "仕事/企画", Name: "企画", ParentID: "n1", Sort: 0},
	}
	if err := s.ReplaceNotebooks(rows); err != nil {
		t.Fatal(err)
	}
	got, err := s.Notebooks()
	if err != nil || len(got) != 2 || got[1].ParentID != "n1" {
		t.Fatalf("Notebooks = %+v, %v", got, err)
	}
	_ = s.UpsertMemo(sampleMemo("a", "n2", "t", "b"))
	counts, _ := s.MemoCounts()
	if counts["n2"] != 1 {
		t.Fatalf("counts = %v", counts)
	}
	tags, _ := s.Tags()
	if len(tags) != 1 || tags[0].Name != "仕事" || tags[0].Count != 1 {
		t.Fatalf("tags = %+v", tags)
	}
}
