package vault

import (
	"os"
	"testing"
)

func TestScanSkipsIgnoredDirs(t *testing.T) {
	lib, err := Create(t.TempDir(), "L")
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{".debris/tmp", "node_modules/pkg", ".prisma/attachments"} {
		if err := os.MkdirAll(lib.Abs(rel), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(lib.Abs(".debris/tmp/lock"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lib.Abs(".debris/old.html"), []byte("<html></html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	tree, err := lib.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(tree.Dirs) != 0 || len(tree.Files) != 0 {
		t.Fatalf("ignored dirs leaked: dirs=%+v files=%+v", tree.Dirs, tree.Files)
	}
}
