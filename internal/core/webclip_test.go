package core

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"image/png"
	"io"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func noisePNG(t *testing.T, size int, seed int64) []byte {
	t.Helper()
	rnd := rand.New(rand.NewSource(seed))
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(rnd.Intn(256)), uint8(rnd.Intn(256)), uint8(rnd.Intn(256)), 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func clipTestServer(t *testing.T) (*httptest.Server, []byte, []byte) {
	t.Helper()
	imgA := noisePNG(t, 48, 1)
	imgB := noisePNG(t, 48, 2)
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<!doctype html><html><head><title>テストページ</title>
<meta property="og:description" content="ページの説明">
<meta property="og:image" content="/og.png">
</head><body>
<nav>ナビゲーション</nav>
<h1>見出し</h1>
<p>本文その1</p>
<p>本文その2 <a href="/x">リンク</a></p>
<ul><li>項目A</li><li>項目B</li></ul>
<img src="/img.png" alt="写真">
<img src="/og.png" alt="OG">
<img src="data:image/png;base64,AAAA" alt="data">
</body></html>`)
	})
	mux.HandleFunc("/img.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(imgA)
	})
	mux.HandleFunc("/og.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(imgB)
	})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts, imgA, imgB
}

func TestClipSharedWebPage(t *testing.T) {
	ts, imgA, imgB := clipTestServer(t)
	c := newTestCore(t)
	lib, err := c.CreateLibrary("メモ")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}

	d, err := c.ClipShared(lib.ID, "", ts.URL+"/page", "")
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "テストページ" {
		t.Fatalf("title = %q", d.Title)
	}
	for _, want := range []string{
		"<p>本文その1</p>",
		"<p>本文その2 リンク</p>",
		"<li>項目A</li>", "<li>項目B</li>", "<h2>見出し</h2>",
		"<p>ページの説明</p>",
		"href=\"" + ts.URL + "/page\"",
	} {
		if !strings.Contains(d.BodyHTML, want) {
			t.Errorf("body missing %q\n%s", want, d.BodyHTML)
		}
	}
	if strings.Contains(d.BodyHTML, "ナビゲーション") {
		t.Error("nav text leaked into the clip")
	}

	names := regexp.MustCompile(`<img src="\.prisma/attachments/([0-9a-f]{64}\.png)" alt="[^"]*">`).FindAllStringSubmatch(d.BodyHTML, -1)
	if len(names) != 2 {
		t.Fatalf("images = %v\n%s", names, d.BodyHTML)
	}
	wantHashes := []string{hashName(imgB), hashName(imgA)}
	for i, m := range names {
		if m[1] != wantHashes[i] {
			t.Errorf("image %d name = %s, want %s", i, m[1], wantHashes[i])
		}
		p := filepath.Join(lib.Path, ".prisma", "attachments", m[1])
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("attachment not written: %v", err)
		}
		if i == 0 && !bytes.Equal(data, imgB) || i == 1 && !bytes.Equal(data, imgA) {
			t.Errorf("attachment %d content differs", i)
		}
		if got, err := c.AttachmentPath(m[1]); err != nil || got != p {
			t.Errorf("AttachmentPath(%s) = %q, %v", m[1], got, err)
		}
	}
	if _, err := c.AttachmentPath("../library.json"); err == nil {
		t.Error("AttachmentPath accepted an invalid name")
	}

	// A memo inside a notebook points one level up to the attachments folder;
	// saving the same images again keeps a single copy.
	nb, err := c.CreateNotebook(lib.ID, "", "仕事")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	d2, err := c.ClipShared(lib.ID, nb.ID, ts.URL+"/page", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(d2.BodyHTML, `src="../.prisma/attachments/`+wantHashes[0]) {
		t.Errorf("notebook clip body = %s", d2.BodyHTML)
	}
	entries, _ := os.ReadDir(filepath.Join(lib.Path, ".prisma", "attachments"))
	if len(entries) != 2 {
		t.Errorf("attachments dir has %d entries, want 2", len(entries))
	}
	if d2.NotebookID != nb.ID {
		t.Errorf("notebook = %q", d2.NotebookID)
	}
}

func TestClipSharedToDestination(t *testing.T) {
	ts, _, _ := clipTestServer(t)
	c := newTestCore(t)
	lib, err := c.CreateLibrary("メモ")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	nb, err := c.CreateNotebook(lib.ID, "", "保存先")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.SetWebClipDestination(lib.ID, nb.ID); err != nil {
		t.Fatal(err)
	}

	// The configured notebook receives shared text and pages.
	d, err := c.ClipSharedToDestination("買い物メモ\nりんご", "")
	if err != nil {
		t.Fatal(err)
	}
	if d.NotebookID != nb.ID || d.Title != "買い物メモ" {
		t.Fatalf("shared memo = %+v (notebook %q, want %q)", d, d.NotebookID, nb.ID)
	}
	d2, err := c.ClipSharedToDestination(ts.URL+"/page", "")
	if err != nil {
		t.Fatal(err)
	}
	if d2.NotebookID != nb.ID || d2.Title != "テストページ" {
		t.Fatalf("shared page = %+v (notebook %q, want %q)", d2, d2.NotebookID, nb.ID)
	}
	if !strings.Contains(d2.BodyHTML, `src="../.prisma/attachments/`) {
		t.Error("page shared into a notebook should reference attachments one level up")
	}

	// With no destination chosen, the default "Webクリップ" notebook is
	// created and used.
	if _, err := c.SetWebClipDestination("", ""); err != nil {
		t.Fatal(err)
	}
	d3, err := c.ClipSharedToDestination("既定の保存先", "")
	if err != nil {
		t.Fatal(err)
	}
	nbs, err := c.ListNotebooks(lib.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, n := range nbs {
		if n.Name == DefaultWebClipNotebook {
			found = true
			if d3.NotebookID != n.ID {
				t.Fatalf("default destination memo notebook = %q, want %q", d3.NotebookID, n.ID)
			}
		}
	}
	if !found {
		t.Fatalf("default notebook was not created: %+v", nbs)
	}
}

func TestClipSharedFallbacks(t *testing.T) {
	ts, _, _ := clipTestServer(t)
	c := newTestCore(t)
	lib, _ := c.CreateLibrary("メモ")
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}

	// A broken page still produces a memo with the link and the subject.
	d, err := c.ClipShared(lib.ID, "", ts.URL+"/missing", "失敗ページ")
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "失敗ページ" || !strings.Contains(d.BodyHTML, ts.URL+"/missing") {
		t.Fatalf("fallback = %+v", d)
	}

	// Plain text without a URL becomes paragraphs; the first line is the title.
	d, err = c.ClipShared(lib.ID, "", "買い物メモ\nりんごと牛乳", "")
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "買い物メモ" || !strings.Contains(d.BodyHTML, "<p>りんごと牛乳</p>") {
		t.Fatalf("text memo = %+v", d)
	}
	if _, err := c.ClipShared(lib.ID, "", "   ", ""); err == nil {
		t.Error("empty share did not fail")
	}
}

func hashName(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]) + ".png"
}
