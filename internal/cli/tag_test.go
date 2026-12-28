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
