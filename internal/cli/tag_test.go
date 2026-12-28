package cli

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestMemoTag(t *testing.T) {
	setupEnv(t)
	createLibrary(t, "メモ")
	e := mustOK(t, runCLI(t, "memo", "create", "--title", "タグ用", "--json"))
	var m memoData
	if err := json.Unmarshal(e.Data, &m); err != nil {
		t.Fatal(err)
	}

	// Repeated --add flags add every tag; a leading # is dropped.
	e = mustOK(t, runCLI(t, "memo", "tag", m.ID, "--add", "仕事", "--add", "#重要", "--json"))
	var got memoData
	if err := json.Unmarshal(e.Data, &got); err != nil {
		t.Fatal(err)
	}
	if want := []string{"仕事", "重要"}; !reflect.DeepEqual(got.Tags, want) {
		t.Fatalf("tags after add = %v, want %v", got.Tags, want)
	}
	// Reading the memo returns the same tags.
	e = mustOK(t, runCLI(t, "memo", "get", m.ID, "--json"))
	var view struct {
		Tags []string `json:"tags"`
	}
	if err := json.Unmarshal(e.Data, &view); err != nil {
		t.Fatal(err)
	}
	if want := []string{"仕事", "重要"}; !reflect.DeepEqual(view.Tags, want) {
		t.Fatalf("memo get tags = %v, want %v", view.Tags, want)
	}

	// --remove drops a tag and ignores tags that are not present.
	e = mustOK(t, runCLI(t, "memo", "tag", m.ID, "--remove", "仕事", "--remove", "無いタグ", "--json"))
	if err := json.Unmarshal(e.Data, &got); err != nil {
		t.Fatal(err)
	}
	if want := []string{"重要"}; !reflect.DeepEqual(got.Tags, want) {
		t.Fatalf("tags after remove = %v, want %v", got.Tags, want)
	}

	// Text output shows the remaining tags.
	r := runCLI(t, "memo", "tag", m.ID, "--add", "あとで")
	if r.code != 0 || !strings.Contains(r.out, "重要") || !strings.Contains(r.out, "あとで") {
		t.Fatalf("text output: code=%d out=%q err=%q", r.code, r.out, r.errOut)
	}

	// --clear removes every tag.
	e = mustOK(t, runCLI(t, "memo", "tag", m.ID, "--clear", "--json"))
	if err := json.Unmarshal(e.Data, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Tags) != 0 || got.Tags == nil {
		t.Fatalf("tags after clear = %#v, want empty array", got.Tags)
	}

	// Missing action or conflicting actions are usage errors.
	if r := runCLI(t, "memo", "tag", m.ID); r.code != 1 {
		t.Fatalf("no action code = %d", r.code)
	}
	if r := runCLI(t, "memo", "tag", m.ID, "--clear", "--add", "仕事"); r.code != 1 {
		t.Fatalf("clear+add code = %d", r.code)
	}
}

func TestMemoSearchByTag(t *testing.T) {
	setupEnv(t)
	createLibrary(t, "メモ")
	create := func(title string) string {
		t.Helper()
		e := mustOK(t, runCLI(t, "memo", "create", "--title", title, "--json"))
		var m memoData
		if err := json.Unmarshal(e.Data, &m); err != nil {
			t.Fatal(err)
		}
		return m.ID
	}
	appleWork := create("りんご 仕事")
	appleHome := create("りんご 私用")
	orangeWork := create("みかん 仕事")
	mustOK(t, runCLI(t, "memo", "tag", appleWork, "--add", "仕事", "--json"))
	mustOK(t, runCLI(t, "memo", "tag", orangeWork, "--add", "#仕事", "--json"))

	listIDs := func(args ...string) []string {
		t.Helper()
		e := mustOK(t, runCLI(t, args...))
		var items []memoData
		if err := json.Unmarshal(e.Data, &items); err != nil {
			t.Fatal(err)
		}
		ids := make([]string, 0, len(items))
		for _, it := range items {
			ids = append(ids, it.ID)
		}
		return ids
	}

	// memo list --tag keeps only tagged memos.
	got := listIDs("memo", "list", "--tag", "仕事", "--json")
	if len(got) != 2 || !containsID(got, appleWork) || !containsID(got, orangeWork) {
		t.Fatalf("list --tag 仕事 = %v", got)
	}
	if got := listIDs("memo", "list", "--tag", "#仕事", "--json"); len(got) != 2 {
		t.Fatalf("list --tag #仕事 = %v", got)
	}

	// memo search --tag restricts text search to the tag.
	got = listIDs("memo", "search", "りんご", "--tag", "仕事", "--json")
	if len(got) != 1 || got[0] != appleWork {
		t.Fatalf("search りんご --tag 仕事 = %v", got)
	}
	if got := listIDs("memo", "search", "りんご", "--json"); len(got) != 2 {
		t.Fatalf("search りんご = %v", got)
	}
	if got := listIDs("memo", "search", "りんご", "--tag", "無いタグ", "--json"); len(got) != 0 {
		t.Fatalf("search with missing tag = %v", got)
	}
	if got := listIDs("memo", "search", "みかん", "--tag", "仕事", "--json"); len(got) != 1 || got[0] != orangeWork {
		t.Fatalf("search みかん --tag 仕事 = %v", got)
	}
	if got := listIDs("memo", "search", "みかん", "--tag", "仕事", "--json"); containsID(got, appleHome) {
		t.Fatal("untagged memo leaked into tag search")
	}
	for _, args := range [][]string{
		{"memo", "list", "--tag", "", "--json"},
		{"memo", "search", "りんご", "--tag", "  ", "--json"},
	} {
		if r := runCLI(t, args...); r.code == 0 {
			t.Errorf("%v succeeded with an empty tag", args)
		}
	}
}

func containsID(ids []string, id string) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}
