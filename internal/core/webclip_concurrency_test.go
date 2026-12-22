package core

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// blockingImageServer serves a small page with one image. The image response
// is held until release is called, and started is closed when the image
// request arrives. Tests use it to change the library (rename or delete a
// notebook, close the core) while ClipWeb or ClipShared is downloading.
func blockingImageServer(t *testing.T) (ts *httptest.Server, started <-chan struct{}, release func()) {
	t.Helper()
	img := noisePNG(t, 48, 7)
	startCh := make(chan struct{})
	releaseCh := make(chan struct{})
	var startOnce, releaseOnce sync.Once
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<!doctype html><html><head><title>待機ページ</title></head>`+
			`<body><p>本文</p><img src="/img.png" alt="写真"></body></html>`)
	})
	mux.HandleFunc("/img.png", func(w http.ResponseWriter, r *http.Request) {
		startOnce.Do(func() { close(startCh) })
		<-releaseCh
		w.Header().Set("Content-Type", "image/png")
		w.Write(img)
	})
	ts = httptest.NewServer(mux)
	release = func() { releaseOnce.Do(func() { close(releaseCh) }) }
	t.Cleanup(func() {
		release()
		ts.Close()
	})
	return ts, startCh, release
}

// TestClipWebDestinationRenamedDuringDownload checks the second lock: the
// destination is resolved again after the images are downloaded, so a
// notebook renamed meanwhile receives the memo under its new folder, with
// attachment links and a result name that match.
func TestClipWebDestinationRenamedDuringDownload(t *testing.T) {
	ts, started, release := blockingImageServer(t)
	c := newTestCore(t)
	lib, err := c.CreateLibrary("メモ")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	work, err := c.CreateNotebook(lib.ID, "", "仕事")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.SetWebClipDestination(lib.ID, work.ID); err != nil {
		t.Fatal(err)
	}

	type outcome struct {
		res *WebClipResult
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		res, err := c.ClipWeb(WebClipInput{
			URL:   ts.URL + "/page",
			Title: "改名中のクリップ",
			HTML:  `<article><p>本文</p><img src="` + ts.URL + `/img.png" alt="写真"></article>`,
		})
		done <- outcome{res, err}
	}()
	<-started

	renamed, err := c.RenameNotebook(lib.ID, work.ID, "新しい名前")
	if err != nil {
		t.Fatal(err)
	}
	if renamed.ID != work.ID || renamed.RelPath != "新しい名前" {
		t.Fatalf("renamed = %+v", renamed)
	}
	release()

	out := <-done
	if out.err != nil {
		t.Fatal(out.err)
	}
	if out.res.NotebookID != work.ID || out.res.NotebookName != "新しい名前" {
		t.Fatalf("result = %+v, want the renamed notebook", out.res)
	}
	if _, err := os.Stat(filepath.Join(lib.Path, "新しい名前", out.res.ID+".html")); err != nil {
		t.Fatalf("memo not saved in the renamed folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(lib.Path, "仕事", out.res.ID+".html")); !os.IsNotExist(err) {
		t.Fatalf("memo saved in the old folder: %v", err)
	}
	d, err := c.GetMemo(lib.ID, out.res.ID)
	if err != nil {
		t.Fatal(err)
	}
	if d.NotebookID != work.ID {
		t.Fatalf("memo notebook = %q, want %q", d.NotebookID, work.ID)
	}
	if !strings.Contains(d.BodyHTML, `src="../.prisma/attachments/`) {
		t.Fatalf("attachment link does not match the renamed folder: %s", d.BodyHTML)
	}
}

// TestClipWebDestinationDeletedDuringDownload checks that a destination
// notebook deleted while the images download is not recreated from stale
// data: the clip falls back to the default "Webクリップ" notebook, matching
// what WebClipDestination reports after the deletion.
func TestClipWebDestinationDeletedDuringDownload(t *testing.T) {
	ts, started, release := blockingImageServer(t)
	c := newTestCore(t)
	lib, err := c.CreateLibrary("メモ")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	work, err := c.CreateNotebook(lib.ID, "", "仕事")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.SetWebClipDestination(lib.ID, work.ID); err != nil {
		t.Fatal(err)
	}

	type outcome struct {
		res *WebClipResult
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		res, err := c.ClipWeb(WebClipInput{
			URL:   ts.URL + "/page",
			Title: "削除中のクリップ",
			HTML:  `<p>本文</p><img src="` + ts.URL + `/img.png" alt="写真">`,
		})
		done <- outcome{res, err}
	}()
	<-started

	if _, err := c.DeleteNotebook(lib.ID, work.ID, nil); err != nil {
		t.Fatal(err)
	}
	release()

	out := <-done
	if out.err != nil {
		t.Fatal(out.err)
	}
	if out.res.NotebookName != DefaultWebClipNotebook || out.res.NotebookID == work.ID || out.res.NotebookID == "" {
		t.Fatalf("result = %+v, want the default notebook", out.res)
	}
	if _, err := os.Stat(filepath.Join(lib.Path, DefaultWebClipNotebook, out.res.ID+".html")); err != nil {
		t.Fatalf("memo not saved in the default notebook: %v", err)
	}
	if _, err := os.Stat(filepath.Join(lib.Path, "仕事")); !os.IsNotExist(err) {
		t.Fatalf("deleted notebook folder came back: %v", err)
	}
}

// TestClipSharedNotebookDeletedDuringDownload documents the ClipShared
// contract: the destination is explicit, so when the notebook disappears
// before the memo is written ClipShared reports ErrNotFound instead of
// silently saving the memo in another notebook.
func TestClipSharedNotebookDeletedDuringDownload(t *testing.T) {
	ts, started, release := blockingImageServer(t)
	c := newTestCore(t)
	lib, err := c.CreateLibrary("メモ")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	work, err := c.CreateNotebook(lib.ID, "", "仕事")
	if err != nil {
		t.Fatal(err)
	}

	errc := make(chan error, 1)
	go func() {
		_, err := c.ClipShared(lib.ID, work.ID, ts.URL+"/page", "")
		errc <- err
	}()
	<-started

	if _, err := c.DeleteNotebook(lib.ID, work.ID, nil); err != nil {
		t.Fatal(err)
	}
	release()

	err = <-errc
	if err == nil {
		t.Fatal("ClipShared succeeded although its notebook was deleted")
	}
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if err.Error() != "ノートブックが見つかりません" {
		t.Fatalf("message = %q", err.Error())
	}
	// Nothing was written: no memo row, no stray file in the library.
	all, err := c.ListMemos(lib.ID, ListFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 0 {
		t.Fatalf("memos = %+v, want none", all)
	}
}

// TestCloseWhileClipsDownload checks that Close wins over work that was in
// flight: a clip whose download ends after Close is refused instead of
// touching a closed index.
func TestCloseWhileClipsDownload(t *testing.T) {
	cases := []struct {
		name string
		clip func(c *Core, libID, libraryURL string) error
	}{
		{"ClipWeb", func(c *Core, libID, u string) error {
			_, err := c.ClipWeb(WebClipInput{
				URL: u + "/page", Title: "閉じる途中のクリップ",
				HTML: `<p>本文</p><img src="` + u + `/img.png" alt="写真">`,
			})
			return err
		}},
		{"ClipShared", func(c *Core, libID, u string) error {
			_, err := c.ClipShared(libID, "", u+"/page", "")
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ts, started, release := blockingImageServer(t)
			c := newTestCore(t)
			lib, err := c.CreateLibrary("メモ")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := c.RefreshLibrary(lib.ID); err != nil {
				t.Fatal(err)
			}

			errc := make(chan error, 1)
			go func() { errc <- tc.clip(c, lib.ID, ts.URL) }()
			<-started

			c.Close()
			release()

			if err := <-errc; err == nil {
				t.Fatal("clip succeeded after Close")
			} else if !errors.Is(err, errClosed) {
				t.Fatalf("err = %v, want errClosed", err)
			}
			// The index must not have been reopened or used after Close.
			all, err := c.ListMemos(lib.ID, ListFilter{})
			if err == nil || !errors.Is(err, errClosed) {
				t.Fatalf("ListMemos after Close = %+v, %v", all, err)
			}
		})
	}
}

// TestClosedCoreRejectsWork checks every entry point that does not go through
// ensureOpenLocked as well.
func TestClosedCoreRejectsWork(t *testing.T) {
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
	token := strings.Repeat("ab", 32)
	if err := c.AddWebClipToken(token, "拡張"); err != nil {
		t.Fatal(err)
	}
	c.Close()

	checks := []struct {
		name    string
		wantErr bool
		call    func() error
	}{
		{"State", false, func() error {
			if st := c.State(); len(st.Libraries) != 0 || st.ConfigDir != "" {
				return errors.New("State returned data")
			}
			return nil
		}},
		{"AddLibrary", true, func() error { _, err := c.AddLibrary(lib.Path); return err }},
		{"CreateLibrary", true, func() error { _, err := c.CreateLibrary("別"); return err }},
		{"RemoveLibrary", true, func() error { return c.RemoveLibrary(lib.ID) }},
		{"SetAppearance", true, func() error { _, err := c.SetAppearance("dark", "#123456"); return err }},
		{"OpenLibrary", true, func() error { _, err := c.OpenLibrary(lib.ID); return err }},
		{"GetMemo", true, func() error { _, err := c.GetMemo(lib.ID, m.ID); return err }},
		{"ClipWeb", true, func() error { _, err := c.ClipWeb(WebClipInput{URL: "https://example.com/"}); return err }},
		{"ClipShared", true, func() error { _, err := c.ClipShared(lib.ID, "", "テキスト", ""); return err }},
		{"AttachmentPath", true, func() error {
			_, err := c.AttachmentPath(strings.Repeat("c", 64) + ".png")
			return err
		}},
		{"WebClipSettings", true, func() error { _, err := c.WebClipSettings(); return err }},
		{"WebClipDestination", true, func() error { _, err := c.WebClipDestination(); return err }},
		{"SetWebClipDestination", true, func() error { _, err := c.SetWebClipDestination(lib.ID, ""); return err }},
		{"AddWebClipToken", true, func() error { return c.AddWebClipToken(strings.Repeat("cd", 32), "拡張") }},
		{"ClearWebClipTokens", true, func() error { return c.ClearWebClipTokens() }},
		{"HasWebClipToken", false, func() error {
			if c.HasWebClipToken(token) {
				return errors.New("token matched after Close")
			}
			return nil
		}},
	}
	for _, tc := range checks {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()
			if !tc.wantErr {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil {
				t.Fatal("call succeeded after Close")
			}
			if !errors.Is(err, errClosed) {
				t.Fatalf("err = %v, want errClosed", err)
			}
		})
	}
	// Closing twice stays safe.
	c.Close()
}

// TestCloseConcurrentWithClips exercises Close racing with many clips so the
// race detector sees the lock hand-over.
func TestCloseConcurrentWithClips(t *testing.T) {
	ts, _, _ := clipTestServer(t)
	c := newTestCore(t)
	lib, err := c.CreateLibrary("メモ")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	started := make(chan struct{})
	var startOnce sync.Once
	mark := func() { startOnce.Do(func() { close(started) }) }
	for i := 0; i < 6; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 4; j++ {
				mark()
				_, _ = c.ClipWeb(WebClipInput{URL: ts.URL + "/page", Title: "並行クリップ", HTML: clipTestHTML(ts.URL + "/img.png")})
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 4; j++ {
				mark()
				_, _ = c.ClipShared(lib.ID, "", ts.URL+"/page", "")
				_, _ = c.ListMemos(lib.ID, ListFilter{})
			}
		}()
	}
	// Close in the middle of the work: clips still running must either finish
	// cleanly or report errClosed, never panic or touch a closed index.
	closed := make(chan struct{})
	go func() {
		<-started
		c.Close()
		close(closed)
	}()
	wg.Wait()
	<-closed
}
