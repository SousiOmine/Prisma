package core

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func clipTestHTML(imgURL string) string {
	return `<!doctype html><html><head><title>HTML内のタイトル</title>
<meta name="description" content="ページの説明">
</head><body>
<nav>ナビゲーション</nav>
<article><h1>見出し</h1><p>本文その1</p><p>本文その2</p>
<ul><li>項目A</li></ul>
<img src="` + imgURL + `" alt="写真"></article>
</body></html>`
}

func TestClipWebDefaultDestination(t *testing.T) {
	ts, imgA, _ := clipTestServer(t)
	c := newTestCore(t)
	lib, err := c.CreateLibrary("メモ")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}

	res, err := c.ClipWeb(WebClipInput{URL: ts.URL + "/page", Title: "ブラウザのタイトル", HTML: clipTestHTML(ts.URL + "/img.png")})
	if err != nil {
		t.Fatal(err)
	}
	if res.Title != "ブラウザのタイトル" {
		t.Fatalf("title = %q", res.Title)
	}
	if res.NotebookName != DefaultWebClipNotebook || res.NotebookID == "" {
		t.Fatalf("result = %+v", res)
	}
	nbs, err := c.ListNotebooks(lib.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(nbs) != 1 || nbs[0].Name != DefaultWebClipNotebook || nbs[0].ID != res.NotebookID {
		t.Fatalf("notebooks = %+v", nbs)
	}
	d, err := c.GetMemo(lib.ID, res.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"href=\"" + ts.URL + "/page\"",
		"<p>ページの説明</p>",
		"<h2>見出し</h2>",
		"<p>本文その1</p>",
		"<li>項目A</li>",
	} {
		if !strings.Contains(d.BodyHTML, want) {
			t.Errorf("body missing %q\n%s", want, d.BodyHTML)
		}
	}
	if strings.Contains(d.BodyHTML, "ナビゲーション") {
		t.Error("nav text leaked into the clip")
	}
	names := regexp.MustCompile(`<img src="\.\./\.prisma/attachments/([0-9a-f]{64}\.png)" alt="写真"`).FindAllStringSubmatch(d.BodyHTML, -1)
	if len(names) != 1 || names[0][1] != hashName(imgA) {
		t.Fatalf("images = %v\n%s", names, d.BodyHTML)
	}

	// The source URL is kept in the memo file for later duplicate handling.
	found := false
	err = filepath.WalkDir(lib.Path, func(p string, de os.DirEntry, err error) error {
		if err != nil || de.IsDir() || filepath.Ext(p) != ".html" {
			return err
		}
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		if strings.Contains(string(raw), `<meta name="prisma:source" content="`+ts.URL+`/page">`) {
			found = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Error("prisma:source meta was not written")
	}

	// A second clip reuses the same notebook instead of creating another.
	res2, err := c.ClipWeb(WebClipInput{URL: ts.URL + "/page2", Title: "2つ目", HTML: ""})
	if err != nil {
		t.Fatal(err)
	}
	if res2.NotebookID != res.NotebookID {
		t.Fatalf("second clip notebook = %q, want %q", res2.NotebookID, res.NotebookID)
	}
	nbs, _ = c.ListNotebooks(lib.ID)
	if len(nbs) != 1 {
		t.Fatalf("notebooks after second clip = %+v", nbs)
	}
	d2, err := c.GetMemo(lib.ID, res2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if d2.Title != "2つ目" || !strings.Contains(d2.BodyHTML, "href=\""+ts.URL+"/page2\"") {
		t.Fatalf("link-only clip = %+v", d2)
	}
}

func TestClipWebDestinationSetting(t *testing.T) {
	ts, _, _ := clipTestServer(t)
	c := newTestCore(t)
	lib, err := c.CreateLibrary("メモ")
	if err != nil {
		t.Fatal(err)
	}
	work, err := c.CreateNotebook(lib.ID, "", "仕事")
	if err != nil {
		t.Fatal(err)
	}

	settings, err := c.WebClipSettings()
	if err != nil {
		t.Fatal(err)
	}
	if !settings.Destination.IsDefault || settings.Destination.NotebookName != DefaultWebClipNotebook || settings.Destination.NotebookID != "" {
		t.Fatalf("default settings = %+v", settings)
	}
	if len(settings.Choices) != 2 ||
		settings.Choices[0].NotebookID != "" || settings.Choices[0].NotebookName != WebClipRootName || settings.Choices[0].RelPath != "" ||
		settings.Choices[1].NotebookID != work.ID {
		t.Fatalf("choices = %+v", settings.Choices)
	}

	settings, err = c.SetWebClipDestination(lib.ID, work.ID)
	if err != nil {
		t.Fatal(err)
	}
	if settings.Destination.IsDefault || settings.Destination.NotebookID != work.ID || settings.StoredNotebookID != work.ID {
		t.Fatalf("changed settings = %+v", settings)
	}
	res, err := c.ClipWeb(WebClipInput{URL: ts.URL + "/page", Title: "仕事のクリップ", HTML: clipTestHTML(ts.URL + "/img.png")})
	if err != nil {
		t.Fatal(err)
	}
	if res.NotebookID != work.ID || res.NotebookName != "仕事" {
		t.Fatalf("clip result = %+v", res)
	}
	d, err := c.GetMemo(lib.ID, res.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(d.BodyHTML, `src="../.prisma/attachments/`) {
		t.Fatalf("body = %s", d.BodyHTML)
	}

	if _, err := c.SetWebClipDestination(lib.ID, "missing"); err == nil {
		t.Error("unknown notebook was accepted")
	}
	if _, err := c.SetWebClipDestination("", work.ID); err == nil {
		t.Error("half-empty destination was accepted")
	}
	if _, err := c.SetWebClipDestination("missing", ""); err == nil {
		t.Error("unknown library root was accepted")
	}

	// A non-empty library with an empty notebook saves at the library root.
	settings, err = c.SetWebClipDestination(lib.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if settings.Destination.IsDefault || settings.Destination.LibraryID != lib.ID ||
		settings.Destination.NotebookID != "" || settings.Destination.NotebookName != WebClipRootName ||
		settings.StoredLibraryID != lib.ID || settings.StoredNotebookID != "" {
		t.Fatalf("root settings = %+v", settings)
	}
	res, err = c.ClipWeb(WebClipInput{URL: ts.URL + "/root", Title: "ルートのクリップ", HTML: clipTestHTML(ts.URL + "/img.png")})
	if err != nil {
		t.Fatal(err)
	}
	if res.LibraryID != lib.ID || res.NotebookID != "" || res.NotebookName != WebClipRootName {
		t.Fatalf("root clip result = %+v", res)
	}
	if _, err := os.Stat(filepath.Join(lib.Path, res.ID+".html")); err != nil {
		t.Fatalf("root clip file missing: %v", err)
	}
	d, err = c.GetMemo(lib.ID, res.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(d.BodyHTML, `src=".prisma/attachments/`) {
		t.Fatalf("root clip body = %s", d.BodyHTML)
	}
	unfiled, _ := c.ListMemos(lib.ID, ListFilter{Unfiled: true})
	foundRoot := false
	for _, m := range unfiled {
		if m.ID == res.ID {
			foundRoot = true
		}
	}
	if !foundRoot {
		t.Fatalf("root clip is not unfiled: %+v", unfiled)
	}
	if nbs, _ := c.ListNotebooks(lib.ID); len(nbs) != 1 {
		t.Fatalf("root destination created a notebook: %+v", nbs)
	}

	// Resetting returns to the default notebook, created on the next clip.
	settings, err = c.SetWebClipDestination("", "")
	if err != nil {
		t.Fatal(err)
	}
	if !settings.Destination.IsDefault || settings.StoredNotebookID != "" {
		t.Fatalf("reset settings = %+v", settings)
	}
	res, err = c.ClipWeb(WebClipInput{URL: ts.URL + "/page", Title: "既定へ", HTML: ""})
	if err != nil {
		t.Fatal(err)
	}
	if res.NotebookName != DefaultWebClipNotebook {
		t.Fatalf("default clip result = %+v", res)
	}

	// The chosen destination survives a restart of the app.
	if _, err := c.SetWebClipDestination(lib.ID, work.ID); err != nil {
		t.Fatal(err)
	}
	c.Close()
	again, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	got, err := again.WebClipSettings()
	if err != nil {
		t.Fatal(err)
	}
	if got.Destination.NotebookID != work.ID || got.Destination.IsDefault {
		t.Fatalf("reopened settings = %+v", got)
	}
}

func TestWebClipRootDestinationPersists(t *testing.T) {
	c := newTestCore(t)
	lib, err := c.CreateLibrary("メモ")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.SetWebClipDestination(lib.ID, ""); err != nil {
		t.Fatal(err)
	}
	c.Close()
	again, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	got, err := again.WebClipSettings()
	if err != nil {
		t.Fatal(err)
	}
	if got.Destination.IsDefault || got.Destination.LibraryID != lib.ID || got.Destination.NotebookID != "" ||
		got.Destination.NotebookName != WebClipRootName || got.StoredLibraryID != lib.ID || got.StoredNotebookID != "" {
		t.Fatalf("reopened root settings = %+v", got)
	}
}

func TestClipWebValidationAndFallbacks(t *testing.T) {
	c := newTestCore(t)
	if _, err := c.ClipWeb(WebClipInput{URL: "https://example.com/", Title: "x"}); err == nil {
		t.Fatal("clip without a library must fail")
	}
	lib, err := c.CreateLibrary("メモ")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []string{"", "file:///etc/passwd", "javascript:alert(1)", "not a url", "ftp://example.com/x"} {
		if _, err := c.ClipWeb(WebClipInput{URL: bad, Title: "x"}); err == nil {
			t.Errorf("URL %q was accepted", bad)
		}
	}
	if _, err := c.ClipWeb(WebClipInput{URL: "https://example.com/", HTML: strings.Repeat("a", clipMaxPageBytes+1)}); err == nil {
		t.Error("oversized HTML was accepted")
	}

	// No HTML and no title: the host name becomes the title.
	res, err := c.ClipWeb(WebClipInput{URL: "https://example.com/x"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Title != "example.com" {
		t.Fatalf("fallback title = %q", res.Title)
	}
	d, err := c.GetMemo(lib.ID, res.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(d.BodyHTML, "https://example.com/x") {
		t.Fatalf("fallback body = %s", d.BodyHTML)
	}

	// HTML without a title uses the document title.
	res, err = c.ClipWeb(WebClipInput{URL: "https://example.com/y", HTML: "<html><head><title>文書の題</title></head><body><p>段落</p></body></html>"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Title != "文書の題" {
		t.Fatalf("document title = %q", res.Title)
	}
}

func TestWebClipTokens(t *testing.T) {
	c := newTestCore(t)
	if c.HasWebClipToken("") {
		t.Error("empty token must not match")
	}
	if err := c.AddWebClipToken("short", "Chromeの拡張機能"); err == nil {
		t.Error("short token was accepted")
	}
	token := strings.Repeat("ab", 32)
	if err := c.AddWebClipToken(token, "Chromeの拡張機能"); err != nil {
		t.Fatal(err)
	}
	if err := c.AddWebClipToken(token, "Chromeの拡張機能"); err != nil {
		t.Fatal(err)
	}
	if !c.HasWebClipToken(token) || c.HasWebClipToken(strings.Repeat("cd", 32)) {
		t.Fatal("token lookup is wrong")
	}
	if s, _ := c.WebClipSettings(); s.PairedCount != 1 || len(s.Clients) != 1 || s.Clients[0] != "Chromeの拡張機能" {
		t.Fatalf("paired info = %d %v", s.PairedCount, s.Clients)
	}

	c.Close()
	again, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if !again.HasWebClipToken(token) {
		t.Fatal("token was not persisted")
	}
	if err := again.ClearWebClipTokens(); err != nil {
		t.Fatal(err)
	}
	if again.HasWebClipToken(token) {
		t.Fatal("cleared token still matches")
	}
	if s, _ := again.WebClipSettings(); s.PairedCount != 0 {
		t.Fatalf("paired count after clear = %d", s.PairedCount)
	}
}

func TestClipWebReusesExistingDefaultNotebookFolder(t *testing.T) {
	c := newTestCore(t)
	lib, err := c.CreateLibrary("メモ")
	if err != nil {
		t.Fatal(err)
	}
	// 同期されてきた Webクリップ フォルダがまだ索引に載っていない状態。
	if err := os.MkdirAll(filepath.Join(lib.Path, DefaultWebClipNotebook), 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := c.ClipWeb(WebClipInput{URL: "https://example.com/page", Title: "既存フォルダ", HTML: "<p>本文</p>"})
	if err != nil {
		t.Fatalf("ClipWeb with existing folder: %v", err)
	}
	if res.NotebookName != DefaultWebClipNotebook || res.NotebookID == "" {
		t.Fatalf("res = %+v", res)
	}
	if _, err := os.Stat(filepath.Join(lib.Path, DefaultWebClipNotebook, res.ID+".html")); err != nil {
		t.Fatalf("memo was not saved in the existing notebook: %v", err)
	}
}
