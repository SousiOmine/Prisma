package memo

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestEncodeDecodeRoundTrip(t *testing.T) {
	created := time.Date(2026, 12, 16, 1, 2, 3, 0, time.UTC)
	updated := created.Add(time.Hour)
	doc := &Document{
		ID:        "019b0000-0000-7000-8000-000000000001",
		Title:     "\"引用\" と <タグ> & 記号",
		Tags:      []string{"仕事", "読書/技術"},
		CreatedAt: created,
		UpdatedAt: updated,
		BodyHTML:  "<h2>見出し</h2><p>本文 &amp; <strong>強調</strong></p>",
		SourceURL: "https://example.com/page?a=1&b=2",
	}
	got, err := Decode(Encode(doc))
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != doc.ID || got.Title != doc.Title {
		t.Fatalf("ID/Title mismatch: %+v", got)
	}
	if !got.CreatedAt.Equal(created) || !got.UpdatedAt.Equal(updated) {
		t.Fatalf("times mismatch: %v %v", got.CreatedAt, got.UpdatedAt)
	}
	if len(got.Tags) != 2 || got.Tags[0] != "仕事" || got.Tags[1] != "読書/技術" {
		t.Fatalf("tags = %v", got.Tags)
	}
	if got.BodyHTML != doc.BodyHTML {
		t.Fatalf("body = %q, want %q", got.BodyHTML, doc.BodyHTML)
	}
	if got.SourceURL != doc.SourceURL {
		t.Fatalf("source = %q, want %q", got.SourceURL, doc.SourceURL)
	}
	// Encoding the decoded document again is byte-for-byte stable.
	if a, b := string(Encode(doc)), string(Encode(got)); a != b {
		t.Fatalf("encode is not stable:\n%s\n---\n%s", a, b)
	}
}

func TestDecodeRejectsPlainHTML(t *testing.T) {
	if _, err := Decode([]byte("<!doctype html><html><body><p>hi</p></body></html>")); !errors.Is(err, ErrNotMemo) {
		t.Fatalf("err = %v, want ErrNotMemo", err)
	}
}

func TestPlainText(t *testing.T) {
	html := `<h2>見出し</h2><p>本文 &amp; <strong>強調</strong></p><ul><li>一</li><li>二</li></ul><p>終わり</p>`
	got := PlainText(html)
	want := "見出し 本文 & 強調 一 二 終わり"
	if got != want {
		t.Fatalf("PlainText = %q, want %q", got, want)
	}
}

func TestSnippet(t *testing.T) {
	if got := Snippet("あいうえお", 3); got != "あいう…" {
		t.Fatalf("Snippet = %q", got)
	}
	if got := Snippet("短い", 10); got != "短い" {
		t.Fatalf("Snippet = %q", got)
	}
}

func TestDecodeEmptyBody(t *testing.T) {
	doc, err := Decode(Encode(&Document{ID: "019b0000-0000-7000-8000-000000000002", Title: "空"}))
	if err != nil {
		t.Fatal(err)
	}
	if doc.BodyHTML != "" {
		t.Fatalf("BodyHTML = %q", doc.BodyHTML)
	}
	if !strings.Contains(string(Encode(doc)), "<body></body>") {
		t.Fatalf("empty body not encoded compactly: %s", Encode(doc))
	}
}
