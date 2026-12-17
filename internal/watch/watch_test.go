package watch

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func waitFor(t *testing.T, ch <-chan struct{}, timeout time.Duration, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(timeout):
		t.Fatalf("timed out waiting for %s", what)
	}
}

func TestWatcherNotifiesOnFileChanges(t *testing.T) {
	root := t.TempDir()
	ch := make(chan struct{}, 4)
	w, err := New(root, 80*time.Millisecond, func() {
		select {
		case ch <- struct{}{}:
		default:
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	if err := os.WriteFile(filepath.Join(root, "memo.html"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ch, 3*time.Second, "the file change")

	// Changes inside a directory created after the watch started are seen too.
	sub := filepath.Join(root, "仕事")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ch, 3*time.Second, "the new directory")
	if err := os.WriteFile(filepath.Join(sub, "note.html"), []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ch, 3*time.Second, "a change in the new directory")
}

func TestWatcherIgnoresPrismaDir(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".prisma", "attachments"), 0o755); err != nil {
		t.Fatal(err)
	}
	ch := make(chan struct{}, 1)
	w, err := New(root, 60*time.Millisecond, func() {
		select {
		case ch <- struct{}{}:
		default:
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	if err := os.WriteFile(filepath.Join(root, ".prisma", "attachments", "a.png"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ch:
		t.Fatal("a change inside .prisma must not notify")
	case <-time.After(350 * time.Millisecond):
	}
}
