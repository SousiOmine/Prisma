//go:build windows

package vault

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestScanSkipsWindowsHiddenDir(t *testing.T) {
	lib, err := Create(t.TempDir(), "L")
	if err != nil {
		t.Fatal(err)
	}
	tmp := filepath.Join(lib.Root, "Rubbish", "tmp")
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "lock"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	dirPtr, err := syscall.UTF16PtrFromString(filepath.Join(lib.Root, "Rubbish"))
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.SetFileAttributes(dirPtr, syscall.FILE_ATTRIBUTE_HIDDEN); err != nil {
		t.Fatal(err)
	}
	tree, err := lib.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(tree.Dirs) != 0 || len(tree.Files) != 0 {
		t.Fatalf("hidden dir leaked: dirs=%+v files=%+v", tree.Dirs, tree.Files)
	}
}
