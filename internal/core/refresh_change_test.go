package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRefreshReportsNotebookChanges(t *testing.T) {
	c := newTestCore(t)
	lib, err := c.CreateLibrary("メモ")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	res, err := c.RefreshLibrary(lib.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.NotebooksChanged || res.Changed() {
		t.Fatalf("steady refresh = %+v", res)
	}

	// A notebook folder that appeared outside Prisma must be reported.
	dir := filepath.Join(lib.Path, "同期")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".notebook.json"), []byte(`{"id":"019b0000-0000-7000-8000-0000000000b1"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = c.RefreshLibrary(lib.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !res.NotebooksChanged || !res.Changed() {
		t.Fatalf("refresh after new notebook = %+v", res)
	}
	res, err = c.RefreshLibrary(lib.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.NotebooksChanged || res.Changed() {
		t.Fatalf("refresh after notebook was seen = %+v", res)
	}
	// Removing the folder is a notebook change as well.
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	res, err = c.RefreshLibrary(lib.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !res.NotebooksChanged {
		t.Fatalf("refresh after removing a notebook = %+v", res)
	}
}
