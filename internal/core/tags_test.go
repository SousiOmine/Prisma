package core

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSetMemoTags(t *testing.T) {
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
	if _, err := c.SaveMemo(lib.ID, m.ID, "タグのテスト", "<p>本文</p>"); err != nil {
		t.Fatal(err)
	}

	got, err := c.SetMemoTags(lib.ID, m.ID, []string{" #仕事 ", "仕事", "急ぎ", "", "##"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"仕事", "急ぎ"}
	if !reflect.DeepEqual(got.Tags, want) {
		t.Fatalf("tags = %#v, want %#v", got.Tags, want)
	}
	if got.Title != "タグのテスト" || !strings.Contains(got.BodyHTML, "本文") {
		t.Fatalf("title or body changed: %+v", got)
	}

	// The file on disk keeps the tags as meta elements in the head.
	matches, err := filepath.Glob(filepath.Join(lib.Path, "*.html"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("memo files = %v, %v", matches, err)
	}
	memoPath := matches[0]
	raw, err := os.ReadFile(memoPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, tag := range want {
		if !strings.Contains(text, `<meta name="prisma:tag" content="`+tag+`">`) {
			t.Fatalf("missing meta for %q in:\n%s", tag, text)
		}
	}
	if strings.Count(text, "prisma:tag") != 2 {
		t.Fatalf("want 2 tag metas, got %d:\n%s", strings.Count(text, "prisma:tag"), text)
	}

	// The list view can filter by tag and the sidebar counts follow.
	list, err := c.ListMemos(lib.ID, ListFilter{Tag: "仕事"})
	if err != nil || len(list) != 1 || list[0].ID != m.ID {
		t.Fatalf("ListMemos tag 仕事 = %+v, %v", list, err)
	}
	if list, err := c.ListMemos(lib.ID, ListFilter{Tag: "ない"}); err != nil || len(list) != 0 {
		t.Fatalf("ListMemos tag ない = %+v, %v", list, err)
	}
	tags, err := c.ListTags(lib.ID)
	if err != nil || len(tags) != 2 || tags[0].Name != "仕事" || tags[0].Count != 1 || tags[1].Name != "急ぎ" || tags[1].Count != 1 {
		t.Fatalf("ListTags = %+v, %v", tags, err)
	}

	// Saving the same set does not rewrite the file.
	before, _ := os.Stat(memoPath)
	again, err := c.SetMemoTags(lib.ID, m.ID, []string{"急ぎ", "#仕事"})
	if err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(memoPath)
	if again.UpdatedAt != got.UpdatedAt || !before.ModTime().Equal(after.ModTime()) {
		t.Fatalf("same tags rewrote the memo: updated %s -> %s, mtime %v -> %v", got.UpdatedAt, again.UpdatedAt, before.ModTime(), after.ModTime())
	}

	// Removing a tag drops it from the index and the tag list.
	if _, err := c.SetMemoTags(lib.ID, m.ID, []string{"急ぎ"}); err != nil {
		t.Fatal(err)
	}
	tags, err = c.ListTags(lib.ID)
	if err != nil || len(tags) != 1 || tags[0].Name != "急ぎ" || tags[0].Count != 1 {
		t.Fatalf("ListTags after removal = %+v, %v", tags, err)
	}
	d, err := c.GetMemo(lib.ID, m.ID)
	if err != nil || !reflect.DeepEqual(d.Tags, []string{"急ぎ"}) {
		t.Fatalf("GetMemo tags = %+v, %v", d, err)
	}
}

func TestSetMemoTagsValidation(t *testing.T) {
	c := newTestCore(t)
	lib, err := c.CreateLibrary("メモ")
	if err != nil {
		t.Fatal(err)
	}
	c.RefreshLibrary(lib.ID)
	m, err := c.CreateMemo(lib.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("あ", MaxTagLength+1)
	many := make([]string, MaxMemoTags+1)
	for i := range many {
		many[i] = strings.Repeat("t", 4) + string(rune('a'+i/26)) + string(rune('a'+i%26))
	}
	cases := []struct {
		name string
		tags []string
		want string
	}{
		{"too long", []string{long}, "タグが長すぎます"},
		{"control char", []string{"仕事\n急ぎ"}, "タグに使えない文字が含まれています"},
		{"too many", many, "タグが多すぎます"},
	}
	for _, tc := range cases {
		if _, err := c.SetMemoTags(lib.ID, m.ID, tc.tags); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
	if d, _ := c.GetMemo(lib.ID, m.ID); len(d.Tags) != 0 {
		t.Fatalf("invalid tags were stored: %+v", d.Tags)
	}
}

func TestListTagsSkipsTrashedMemos(t *testing.T) {
	c := newTestCore(t)
	lib, err := c.CreateLibrary("メモ")
	if err != nil {
		t.Fatal(err)
	}
	c.RefreshLibrary(lib.ID)
	a, _ := c.CreateMemo(lib.ID, "")
	b, _ := c.CreateMemo(lib.ID, "")
	if _, err := c.SetMemoTags(lib.ID, a.ID, []string{"仕事"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SetMemoTags(lib.ID, b.ID, []string{"仕事"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.TrashMemo(lib.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	tags, err := c.ListTags(lib.ID)
	if err != nil || len(tags) != 1 || tags[0].Count != 1 {
		t.Fatalf("ListTags after trash = %+v, %v", tags, err)
	}
}

func TestDecodeDeduplicatesTags(t *testing.T) {
	c := newTestCore(t)
	lib, err := c.CreateLibrary("メモ")
	if err != nil {
		t.Fatal(err)
	}
	c.RefreshLibrary(lib.ID)
	m, err := c.CreateMemo(lib.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	matches, err := filepath.Glob(filepath.Join(lib.Path, "*.html"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("memo files = %v, %v", matches, err)
	}
	raw, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	dup := strings.Replace(string(raw), "</head>", `<meta name="prisma:tag" content="仕事">
<meta name="prisma:tag" content="仕事">
</head>`, 1)
	if err := os.WriteFile(matches[0], []byte(dup), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	tags, err := c.ListTags(lib.ID)
	if err != nil || len(tags) != 1 || tags[0].Name != "仕事" || tags[0].Count != 1 {
		t.Fatalf("ListTags with duplicate metas = %+v, %v", tags, err)
	}
	d, err := c.GetMemo(lib.ID, m.ID)
	if err != nil || !reflect.DeepEqual(d.Tags, []string{"仕事"}) {
		t.Fatalf("GetMemo tags = %+v, %v", d, err)
	}
}
