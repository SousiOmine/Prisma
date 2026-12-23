package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestErrNotFoundContract pins down which core calls report a missing thing
// through errors.Is(err, ErrNotFound). The CLI maps that sentinel to exit
// code 2 with code "not_found", so every "見つかりません" message has to match
// it while keeping its Japanese text.
func TestErrNotFoundContract(t *testing.T) {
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
	if _, err := c.SaveMemo(lib.ID, m.ID, "残るメモ", "<p>本文</p>"); err != nil {
		t.Fatal(err)
	}
	missingFolder := filepath.Join(t.TempDir(), "存在しないフォルダ")
	missingAttachment := strings.Repeat("a", 64) + ".png"

	cases := []struct {
		name    string
		call    func() error
		wantMsg string
	}{
		{"RemoveLibrary", func() error { return c.RemoveLibrary("missing-library") }, "ライブラリが見つかりません"},
		{"AddLibrary missing folder", func() error { _, err := c.AddLibrary(missingFolder); return err }, "フォルダが見つかりません: " + missingFolder},
		{"OpenLibrary", func() error { _, err := c.OpenLibrary("missing-library"); return err }, "ライブラリが見つかりません"},
		{"RefreshLibrary", func() error { _, err := c.RefreshLibrary("missing-library"); return err }, "ライブラリが見つかりません"},
		{"ListNotebooks", func() error { _, err := c.ListNotebooks("missing-library"); return err }, "ライブラリが見つかりません"},
		{"ListMemos", func() error { _, err := c.ListMemos("missing-library", ListFilter{}); return err }, "ライブラリが見つかりません"},
		{"ListTags", func() error { _, err := c.ListTags("missing-library"); return err }, "ライブラリが見つかりません"},
		{"SetMemoTags missing library", func() error { _, err := c.SetMemoTags("missing-library", m.ID, nil); return err }, "ライブラリが見つかりません"},
		{"Search", func() error { _, err := c.Search("missing-library", "x", 10); return err }, "ライブラリが見つかりません"},
		{"GetMemo missing memo", func() error { _, err := c.GetMemo(lib.ID, "missing-memo"); return err }, "メモが見つかりません"},
		{"GetMemo missing library", func() error { _, err := c.GetMemo("missing-library", m.ID); return err }, "ライブラリが見つかりません"},
		{"SaveMemo", func() error { _, err := c.SaveMemo(lib.ID, "missing-memo", "t", "<p>b</p>"); return err }, "メモが見つかりません"},
		{"SetMemoTags", func() error { _, err := c.SetMemoTags(lib.ID, "missing-memo", []string{"x"}); return err }, "メモが見つかりません"},
		{"DuplicateMemo", func() error { _, err := c.DuplicateMemo(lib.ID, "missing-memo"); return err }, "メモが見つかりません"},
		{"MoveMemo missing memo", func() error { _, err := c.MoveMemo(lib.ID, "missing-memo", nb.ID); return err }, "メモが見つかりません"},
		{"MoveMemo missing notebook", func() error { _, err := c.MoveMemo(lib.ID, m.ID, "missing-notebook"); return err }, "ノートブックが見つかりません"},
		{"TouchMemo", func() error { _, err := c.TouchMemo(lib.ID, "missing-memo"); return err }, "メモが見つかりません"},
		{"AddMemoAttachment", func() error {
			_, err := c.AddMemoAttachment(lib.ID, "missing-memo", []byte("data"), "txt")
			return err
		}, "メモが見つかりません"},
		{"TrashMemo", func() error { _, err := c.TrashMemo(lib.ID, "missing-memo"); return err }, "メモが見つかりません"},
		{"GetTrash", func() error { _, err := c.GetTrash(lib.ID, "missing.html"); return err }, "ゴミ箱のメモが見つかりません"},
		{"RestoreTrash", func() error { _, err := c.RestoreTrash(lib.ID, "missing.html"); return err }, "ゴミ箱のメモが見つかりません"},
		{"DeleteTrashEntry", func() error { return c.DeleteTrashEntry(lib.ID, "missing.html") }, "ゴミ箱のメモが見つかりません"},
		{"CreateNotebook missing parent", func() error { _, err := c.CreateNotebook(lib.ID, "missing-notebook", "子"); return err }, "親のノートブックが見つかりません"},
		{"RenameNotebook", func() error { _, err := c.RenameNotebook(lib.ID, "missing-notebook", "新名"); return err }, "ノートブックが見つかりません"},
		{"DeleteNotebook", func() error { _, err := c.DeleteNotebook(lib.ID, "missing-notebook", nil); return err }, "ノートブックが見つかりません"},
		{"GetNotebookDeleteInfo", func() error { _, err := c.GetNotebookDeleteInfo(lib.ID, "missing-notebook"); return err }, "ノートブックが見つかりません"},
		{"AttachmentPath", func() error { _, err := c.AttachmentPath(missingAttachment); return err }, "添付ファイルが見つかりません"},
		{"ClipShared missing notebook", func() error { _, err := c.ClipShared(lib.ID, "missing-notebook", "共有テキスト", ""); return err }, "ノートブックが見つかりません"},
		{"SetWebClipDestination missing library", func() error {
			_, err := c.SetWebClipDestination("missing-library", "")
			return err
		}, "保存先のライブラリが見つかりません"},
		{"SetWebClipDestination missing notebook", func() error {
			_, err := c.SetWebClipDestination(lib.ID, "missing-notebook")
			return err
		}, "保存先のノートブックが見つかりません"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()
			if err == nil {
				t.Fatal("call succeeded, want ErrNotFound")
			}
			if !errors.Is(err, ErrNotFound) {
				t.Fatalf("errors.Is(err, ErrNotFound) = false for %v", err)
			}
			if err.Error() != tc.wantMsg {
				t.Fatalf("message = %q, want %q", err.Error(), tc.wantMsg)
			}
		})
	}

	// The memo and notebook created above are still intact: none of the
	// failed calls above touched them.
	if _, err := c.GetMemo(lib.ID, m.ID); err != nil {
		t.Fatalf("existing memo disappeared: %v", err)
	}
}

// TestAttachmentPathNotFoundWithEmptyLibrary checks the message when there is
// no library to search at all.
func TestAttachmentPathNotFoundWithEmptyLibrary(t *testing.T) {
	c := newTestCore(t)
	_, err := c.AttachmentPath(strings.Repeat("b", 64) + ".png")
	if !errors.Is(err, ErrNotFound) || err.Error() != "添付ファイルが見つかりません" {
		t.Fatalf("err = %v", err)
	}
	// Invalid names stay a plain validation error, not a missing attachment.
	if _, err := c.AttachmentPath("../library.json"); err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("invalid name err = %v", err)
	}
}

// TestAddLibraryMissingFolderMessage checks that adding a folder that does not
// exist reports the folder in its message and still matches ErrNotFound.
func TestAddLibraryMissingFolderMessage(t *testing.T) {
	c := newTestCore(t)
	dir := t.TempDir()
	missing := filepath.Join(dir, "ない")
	if _, err := c.AddLibrary(missing); !errors.Is(err, ErrNotFound) || !strings.Contains(err.Error(), missing) {
		t.Fatalf("err = %v", err)
	}
	// A file is not a folder either.
	file := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := c.AddLibrary(file); !errors.Is(err, ErrNotFound) {
		t.Fatalf("file err = %v", err)
	}
	if _, err := c.AddLibrary("  "); err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("empty folder err = %v", err)
	}
}
