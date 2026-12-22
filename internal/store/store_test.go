package store

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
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

func TestNormalizeWithSpans(t *testing.T) {
	cases := []string{
		"",
		"ＡＢＣ abc 123",
		"ｶﾞｷﾞﾊﾟﾝ ガギパン",
		"e\u0301 A\u030a か\u3099",
		"㍿㌔①",
		"\u1100\u1161\u11a8",
		"👨‍👩‍👧 家族 🐛",
		"  \t全角　空白\n",
		// Combining marks: stacked marks, a leading mark and a mark that
		// composes with the preceding rune.
		"\u3099 か\u3099\u3099 e\u0301\u0301 a\u0308\u0304",
		// Half-width kana with a voiced mark and ligatures that expand.
		"ﾊﾟﾋﾟﾌﾟ ㌢㍍ ㌍㌫",
		// Invalid UTF-8: a stray byte, a truncated sequence, and a bad byte
		// inside otherwise valid text.
		"a\xffb",
		"\xe3\x81",
		"か\u3099\xffねこ\xf0\x9f",
	}
	for _, in := range cases {
		got, spans := normalizeWithSpans(in)
		if want := Normalize(in); got != want {
			t.Errorf("normalizeWithSpans(%q) text = %q, want %q", in, got, want)
		}
		if n := utf8.RuneCountInString(got); len(spans) != n {
			t.Errorf("normalizeWithSpans(%q) spans = %d, want %d", in, len(spans), n)
			continue
		}
		origLen := int32(utf8.RuneCountInString(in))
		prev := int32(0)
		for i, sp := range spans {
			if sp.start < prev || sp.start >= sp.end || sp.end > origLen {
				t.Errorf("normalizeWithSpans(%q) span[%d] = %+v (prev=%d, orig=%d)", in, i, sp, prev, origLen)
				break
			}
			prev = sp.start
		}
	}
}

func TestContextSnippetMapping(t *testing.T) {
	t.Run("halfwidth kana before match", func(t *testing.T) {
		body := strings.Repeat("ｶﾞ", 150) + " 大事なリンゴとみかん " + strings.Repeat("あ", 200)
		snip := contextSnippet(body, []string{Normalize("リンゴ")})
		if !strings.Contains(snip, "大事なリンゴとみかん") {
			t.Fatalf("snippet = %q", snip)
		}
		if !strings.HasPrefix(snip, "…") || !strings.HasSuffix(snip, "…") {
			t.Fatalf("ellipses missing: %q", snip)
		}
	})

	t.Run("ligature before match", func(t *testing.T) {
		body := strings.Repeat("㌔", 100) + "大事なリンゴとみかん" + strings.Repeat("あ", 100)
		snip := contextSnippet(body, []string{Normalize("リンゴ")})
		if !strings.Contains(snip, "大事なリンゴとみかん") {
			t.Fatalf("snippet = %q", snip)
		}
	})

	t.Run("combining mark kept with its base", func(t *testing.T) {
		body := strings.Repeat("㌔", 40) + "cafe\u0301 のメモ" + strings.Repeat("あ", 150)
		snip := contextSnippet(body, []string{Normalize("café")})
		if !strings.Contains(snip, "cafe\u0301 のメモ") {
			t.Fatalf("snippet = %q", snip)
		}
		if strings.Contains(snip, "café") {
			t.Fatalf("snippet should keep the original decomposed text: %q", snip)
		}
	})

	t.Run("emoji before match", func(t *testing.T) {
		body := strings.Repeat("👨‍👩‍👧", 30) + " 絵文字のテスト ねこ " + strings.Repeat("🐛", 100)
		snip := contextSnippet(body, []string{Normalize("ねこ")})
		if !utf8.ValidString(snip) {
			t.Fatalf("snippet is not valid UTF-8: %q", snip)
		}
		if !strings.Contains(snip, "絵文字のテスト ねこ") {
			t.Fatalf("snippet = %q", snip)
		}
	})

	t.Run("case and width preserved in snippet", func(t *testing.T) {
		body := strings.Repeat("あ", 50) + " ＡＢＣ大文字 " + strings.Repeat("い", 100)
		snip := contextSnippet(body, []string{Normalize("ABC")})
		if !strings.Contains(snip, "ＡＢＣ大文字") {
			t.Fatalf("snippet = %q", snip)
		}
		small := strings.Repeat("あ", 50) + " Hello World " + strings.Repeat("い", 100)
		snip = contextSnippet(small, []string{Normalize("hello")})
		if !strings.Contains(snip, "Hello World") {
			t.Fatalf("snippet = %q", snip)
		}
	})

	t.Run("multiple terms pick earliest match", func(t *testing.T) {
		body := strings.Repeat("あ", 50) + " りんご " + strings.Repeat("う", 150) + " みかん " + strings.Repeat("え", 50)
		snip := contextSnippet(body, []string{"みかん", "りんご"})
		if !strings.Contains(snip, "りんご") {
			t.Fatalf("snippet = %q", snip)
		}
		if strings.Contains(snip, "みかん") {
			t.Fatalf("snippet should center on the earliest match: %q", snip)
		}
	})

	t.Run("multiple occurrences pick first", func(t *testing.T) {
		body := strings.Repeat("あ", 40) + " 最初のりんご " + strings.Repeat("う", 100) + " 二つ目のりんご " + strings.Repeat("え", 100)
		snip := contextSnippet(body, []string{"りんご"})
		if !strings.Contains(snip, "最初のりんご") {
			t.Fatalf("snippet = %q", snip)
		}
		if strings.Contains(snip, "二つ目のりんご") {
			t.Fatalf("snippet = %q", snip)
		}
	})

	t.Run("whitespace around body and inside context", func(t *testing.T) {
		body := "  \n\t " + strings.Repeat("あ", 10) + "\t改行\nを含む テスト　全角空白 " + strings.Repeat("い", 200) + "  \n "
		snip := contextSnippet(body, []string{Normalize("テスト")})
		if !strings.Contains(snip, "\t改行\nを含む テスト　全角空白") {
			t.Fatalf("snippet = %q", snip)
		}
		if strings.HasPrefix(snip, " ") || strings.HasPrefix(snip, "\n") || strings.HasPrefix(snip, "\t") {
			t.Fatalf("snippet has leading whitespace: %q", snip)
		}
	})

	t.Run("window does not split combining clusters", func(t *testing.T) {
		body := strings.Repeat("あ", 5) + "か\u3099" + strings.Repeat("い", 29) +
			"ねこ" + strings.Repeat("う", 107) + "き\u3099" + "さる" + strings.Repeat("え", 20)
		snip := contextSnippet(body, []string{Normalize("ねこ")})
		if !strings.Contains(snip, "か\u3099") || !strings.Contains(snip, "き\u3099") || !strings.Contains(snip, "ねこ") {
			t.Fatalf("snippet = %q", snip)
		}
	})

	t.Run("match longer than window stays whole up to the cap", func(t *testing.T) {
		// A match between the window width and the cap is shown in full.
		medium := strings.Repeat("x", 150)
		body := strings.Repeat("あ", 20) + medium + strings.Repeat("い", 20)
		snip := contextSnippet(body, []string{medium})
		if !strings.Contains(snip, medium) {
			t.Fatalf("snippet = %q", snip)
		}
		// Exactly the cap fits as well.
		exact := strings.Repeat("y", snippetMaxRunes)
		body = strings.Repeat("あ", 20) + exact + strings.Repeat("い", 20)
		if snip = contextSnippet(body, []string{exact}); !strings.Contains(snip, exact) {
			t.Fatalf("snippet = %q", snip)
		}
	})

	t.Run("long match is capped", func(t *testing.T) {
		long := strings.Repeat("x", 500)
		body := strings.Repeat("あ", 20) + long + strings.Repeat("い", 20)
		snip := contextSnippet(body, []string{long})
		if !strings.HasPrefix(snip, "…") || !strings.HasSuffix(snip, "…") {
			t.Fatalf("ellipses missing: %q", snip)
		}
		core := strings.Trim(snip, "…")
		if n := utf8.RuneCountInString(core); n > snippetMaxRunes {
			t.Fatalf("snippet has %d runes, want at most %d: %q", n, snippetMaxRunes, snip)
		}
		if want := strings.Repeat("x", snippetMaxRunes); core != want {
			t.Fatalf("snippet body = %q, want the first %d runes of the match", core, snippetMaxRunes)
		}
		if strings.Contains(snip, "あ") || strings.Contains(snip, "い") {
			t.Fatalf("snippet shows surrounding text instead of the match: %q", snip)
		}
	})

	t.Run("long match snaps to a cluster boundary", func(t *testing.T) {
		// The cap lands between a base kana and its combining voiced mark, so
		// the window is widened to keep the cluster whole.
		long := strings.Repeat("x", snippetMaxRunes-1) + strings.Repeat("か\u3099", 10)
		body := long + strings.Repeat("い", 30)
		snip := contextSnippet(body, []string{Normalize(long)})
		if !utf8.ValidString(snip) || !strings.Contains(snip, "か\u3099") {
			t.Fatalf("snippet split a combining cluster: %q", snip)
		}
		core := strings.Trim(snip, "…")
		if n := utf8.RuneCountInString(core); n > snippetMaxRunes+2 {
			t.Fatalf("snippet has %d runes, want at most %d plus one cluster: %q", n, snippetMaxRunes, snip)
		}
	})

	t.Run("invalid UTF-8 body", func(t *testing.T) {
		body := strings.Repeat("あ", 40) + "\xff\xfe" + "大事なねこ" + strings.Repeat("い", 100) + "\xe3\x81"
		snip := contextSnippet(body, []string{Normalize("ねこ")})
		if !utf8.ValidString(snip) {
			t.Fatalf("snippet is not valid UTF-8: %q", snip)
		}
		if !strings.Contains(snip, "大事なねこ") {
			t.Fatalf("snippet = %q", snip)
		}
		// A body of only invalid bytes keeps the fallback valid UTF-8 too.
		snip = contextSnippet("\xff\xfe\xfdねこ\xff", []string{Normalize("ねこ")})
		if !utf8.ValidString(snip) || !strings.Contains(snip, "ねこ") {
			t.Fatalf("snippet = %q", snip)
		}
		// The term missing from the body falls back to the beginning.
		if got := contextSnippet(body, []string{"見つからない語"}); !utf8.ValidString(got) {
			t.Fatalf("fallback snippet is not valid UTF-8: %q", got)
		}
	})

	t.Run("stacked combining marks stay with their base", func(t *testing.T) {
		body := strings.Repeat("あ", 20) + "e\u0301\u0301のメモ" + strings.Repeat("い", 150)
		snip := contextSnippet(body, []string{Normalize("é")})
		if !strings.Contains(snip, "e\u0301\u0301のメモ") {
			t.Fatalf("snippet = %q", snip)
		}
	})

	t.Run("fallback when no term matches body", func(t *testing.T) {
		body := "短いメモ"
		if got := contextSnippet(body, []string{"みつからない"}); got != "短いメモ" {
			t.Fatalf("snippet = %q", got)
		}
		if got := contextSnippet("   ", []string{"x"}); got != "" {
			t.Fatalf("empty snippet = %q", got)
		}
	})
}

func TestSearchSnippetWithMixedWidth(t *testing.T) {
	s := openTestStore(t)
	_ = s.UpsertMemo(sampleMemo("a", "", "メモ", strings.Repeat("ｶﾞ", 150)+" 大事なりんごとみかん"))
	_ = s.UpsertMemo(sampleMemo("b", "", "りんごのメモ", "本文"))
	_ = s.UpsertMemo(sampleMemo("c", "", "半角", "abcのメモ"))

	hits, err := s.Search("りんご", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 2 {
		t.Fatalf("hits = %+v", hits)
	}
	// Title matches still rank first.
	if hits[0].ID != "b" {
		t.Fatalf("first hit = %+v", hits[0])
	}
	if !strings.Contains(hits[1].Snippet, "大事なりんごとみかん") {
		t.Fatalf("snippet = %q", hits[1].Snippet)
	}
	// A full-width query finds half-width text and keeps it in the snippet.
	hits, err = s.Search("ＡＢＣ", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].ID != "c" || !strings.Contains(hits[0].Snippet, "abcのメモ") {
		t.Fatalf("hits = %+v", hits)
	}
}

// TestNormalizeWithSpansSizedByRunes checks that the span table is sized by
// rune count rather than by the byte length of the input: a Japanese body is
// three times longer in bytes than in runes, and the table holds one int32
// pair per normalized rune.
func TestNormalizeWithSpansSizedByRunes(t *testing.T) {
	body := strings.Repeat("あいうえお", 4000) // 20000 runes, 60000 bytes
	got, spans := normalizeWithSpans(body)
	if want := utf8.RuneCountInString(got); len(spans) != want {
		t.Fatalf("spans = %d, want %d", len(spans), want)
	}
	if cap(spans) > utf8.RuneCountInString(body) {
		t.Fatalf("spans capacity = %d for %d runes (%d bytes); the table must be sized by runes",
			cap(spans), utf8.RuneCountInString(body), len(body))
	}
}

// TestContextSnippetLargeBodyCost guards the memory and CPU cost of building
// a snippet for a long body. The per-hit boundary map is gone (only the
// multi-rune spans are collected, and searched with binary search) and the
// body is never converted to []rune as a whole, so one snippet stays within a
// small multiple of the body size.
func TestContextSnippetLargeBodyCost(t *testing.T) {
	body := strings.Repeat("ｶﾞか\u3099abc ", 8000) + "ねこ" + strings.Repeat("あいうえお", 8000)
	terms := []string{Normalize("ねこ")}
	if snip := contextSnippet(body, terms); !strings.Contains(snip, "ねこ") {
		t.Fatalf("snippet = %q", snip)
	}
	res := testing.Benchmark(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			contextSnippet(body, terms)
		}
	})
	if res.N == 0 {
		t.Fatal("benchmark did not run")
	}
	// The old per-byte span table (16 bytes per input byte) plus the bounds
	// map allocated well over 50x the body size; this bound leaves room for
	// the normalized text and the span table but catches that regression.
	limit := 10*len(body) + 1<<16
	if got := res.AllocedBytesPerOp(); got > int64(limit) {
		t.Fatalf("contextSnippet allocated %d bytes per call for a %d byte body, want <= %d", got, len(body), limit)
	}
	if perCall := res.T / time.Duration(res.N); perCall > 2*time.Second {
		t.Fatalf("contextSnippet took %v per call", perCall)
	}
}

// BenchmarkContextSnippetLargeBody reports the cost of one snippet on a long
// body mixing half-width kana, combining marks and plain kana.
func BenchmarkContextSnippetLargeBody(b *testing.B) {
	body := strings.Repeat("ｶﾞか\u3099abc ", 8000) + "ねこ" + strings.Repeat("あいうえお", 8000)
	terms := []string{Normalize("ねこ")}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		contextSnippet(body, terms)
	}
}

// TestSearchCapsLongMatchSnippet checks the cap through Search, not only
// contextSnippet: a long search term yields a snippet of bounded length.
func TestSearchCapsLongMatchSnippet(t *testing.T) {
	s := openTestStore(t)
	long := strings.Repeat("x", 500)
	_ = s.UpsertMemo(sampleMemo("a", "", "長い一致", strings.Repeat("あ", 10)+long+strings.Repeat("い", 10)))
	hits, err := s.Search(long, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 {
		t.Fatalf("hits = %+v", hits)
	}
	snip := hits[0].Snippet
	if n := utf8.RuneCountInString(strings.Trim(snip, "…")); n > snippetMaxRunes {
		t.Fatalf("snippet has %d runes, want at most %d: %q", n, snippetMaxRunes, snip)
	}
	if !strings.Contains(snip, strings.Repeat("x", snippetMaxRunes)) {
		t.Fatalf("snippet = %q", snip)
	}
	if strings.Contains(snip, "あ") || strings.Contains(snip, "い") {
		t.Fatalf("snippet shows context instead of the match: %q", snip)
	}
}
