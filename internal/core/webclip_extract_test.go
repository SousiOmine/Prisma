package core

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	xhtml "golang.org/x/net/html"
)

func extractTestPage(t *testing.T, doc, pageURL string) *clipPage {
	t.Helper()
	root, err := xhtml.Parse(strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	return extractClipPage(root, pageURL)
}

func clipBlockTexts(page *clipPage) []string {
	out := make([]string, 0, len(page.blocks))
	for _, b := range page.blocks {
		out = append(out, b.text)
	}
	return out
}

// A tweet page is one <article> wrapped in page chrome. Only the post, its
// author and time belong in the body: not the headings of the surrounding
// app, not replies, not engagement counters and not avatars.
func TestClipExtractSocialPost(t *testing.T) {
	const doc = `<!doctype html><html><head>
<title>山田 on X: "今日のメモ" / X</title>
<meta property="og:title" content="山田 (@yamada) on X">
<meta property="og:description" content="今日のメモ">
<meta property="og:image" content="https://pbs.twimg.com/profile_images/1/a_400x400.jpg">
<meta property="og:image:alt" content="山田 profile picture">
</head><body><div id="app"><main>
  <div data-top-chrome><h2>Post</h2><h2>Conversation</h2><a href="/login">ログイン</a></div>
  <div role="article"><article role="none">
    <div><a href="/other"><img alt="@other" src="https://pbs.twimg.com/profile_images/2/b_normal.jpg"></a></div>
    <div><a href="/other"><div>他の人</div></a><span><a href="/other"><span>@other</span></a></span></div>
    <div lang="ja"><span>前のツイート</span></div>
    <button aria-label="More">…</button>
  </article></div>
  <article>
    <div><a href="/yamada"><div><img alt="@yamada" src="https://pbs.twimg.com/profile_images/1/a_normal.jpg"></div></a>
      <div><span><a href="/yamada"><div>山田</div></a></span>
        <span aria-label="認証済み" role="button"><svg></svg></span>
        <span><a href="/yamada"><span>@yamada</span></a></span></div></div>
    <div lang="ja"><span>今日のメモ</span></div>
    <div><span><a href="/yamada/status/1">8:50 PM · Mar 21, 2006</a></span><span aria-hidden="true">·</span>
      <a href="/yamada/status/1"><div>469K</div><div>Views</div></a></div>
    <div aria-label="12 replies, 3 likes" role="group"><button aria-label="Like"><span>3</span></button></div>
    <a href="/yamada/status/1/photo/1"><span class="sr-only">View media</span></a>
    <img alt="Image" width="1080" height="786" src="https://pbs.twimg.com/media/abc.jpg">
    <div role="button"><span>Translate post</span></div>
    <span hidden>隠れた文字</span>
    <div style="display: none">非表示</div>
    <div class="hidden md:sr-only">隠しクラス</div>
    <p aria-hidden="true">読み上げない文字</p>
  </article>
  <div role="article"><article role="none">
    <div><a href="/reply"><div>返信の人</div></a></div>
    <div lang="ja"><span>返信の本文</span></div>
  </article></div>
</main>
<aside><h2>おすすめ</h2><ul><li>広告のトレンド</li></ul></aside>
</div></body></html>`

	page := extractTestPage(t, doc, "https://x.com/yamada/status/1")
	want := []string{"山田", "@yamada", "今日のメモ", "8:50 PM · Mar 21, 2006"}
	got := clipBlockTexts(page)
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("blocks = %q, want %q", got, want)
	}
	if len(page.images) != 1 || page.images[0].src != "https://pbs.twimg.com/media/abc.jpg" {
		t.Fatalf("images = %+v", page.images)
	}

	// og:description repeats the post text; it must not be written twice.
	body := clipBodyHTML(nil, "", "https://x.com/yamada/status/1", page)
	if n := strings.Count(body, "今日のメモ"); n != 1 {
		t.Errorf("post text appears %d times in %s", n, body)
	}
	for _, banned := range []string{"Post", "Conversation", "ログイン", "おすすめ", "広告", "他の人", "前のツイート", "返信", "469K", "Views", "View media", "Translate post", "隠れた文字", "非表示", "隠しクラス", "読み上げない文字"} {
		if strings.Contains(body, banned) {
			t.Errorf("body contains %q: %s", banned, body)
		}
	}
}

func TestClipExtractHeaderRules(t *testing.T) {
	// A <header> inside <main> is the site's top bar.
	page := extractTestPage(t, `<html><body><main>
<header><div>サイトのヘッダー</div></header>
<h1>見出し</h1><p>本文です。</p>
</main></body></html>`, "https://example.com/a")
	got := strings.Join(clipBlockTexts(page), "|")
	if got != "見出し|本文です。" {
		t.Errorf("main header leaked: %q", got)
	}

	// A <header> inside <article> holds the headline and byline.
	page = extractTestPage(t, `<html><body><article>
<header><h1>記事の見出し</h1><p>山田</p></header>
<p>本文です。</p>
</article></body></html>`, "https://example.com/a")
	got = strings.Join(clipBlockTexts(page), "|")
	if got != "記事の見出し|山田|本文です。" {
		t.Errorf("article header = %q", got)
	}
}

// Text that sits in plain divs, as on sites built with a component
// framework, becomes paragraphs of its own.
func TestClipExtractDivText(t *testing.T) {
	page := extractTestPage(t, `<html><body><div class="page"><div class="row">
<div>一文目の段落です。</div><div>二文目の段落です。</div>
</div></div></body></html>`, "https://example.com/a")
	got := strings.Join(clipBlockTexts(page), "|")
	if got != "一文目の段落です。|二文目の段落です。" {
		t.Errorf("blocks = %q", got)
	}
}

func TestClipExtractImageFilter(t *testing.T) {
	page := extractTestPage(t, `<html><body><article>
<p>本文です。</p>
<img alt="@yamada" src="/avatars/a.jpg">
<img alt="avatar" src="/u/b.jpg">
<img width="24" height="24" src="/icons/c.png">
<img width="1200" height="60" src="/banner/d.jpg">
<a href="/full" aria-label="拡大"><img alt="写真を拡大" src="/photos/e.jpg"></a>
<img alt="写真" src="https://example.com/photos/f.jpg">
<img alt="記事の図" src="https://example.com/avatar-art.jpg">
</article></body></html>`, "https://example.com/a")
	want := []string{
		"https://example.com/banner/d.jpg",
		"https://example.com/photos/e.jpg",
		"https://example.com/photos/f.jpg",
		"https://example.com/avatar-art.jpg",
	}
	got := map[string]bool{}
	for _, im := range page.images {
		got[im.src] = true
	}
	if len(got) != len(want) || len(page.images) != len(want) {
		t.Fatalf("images = %+v", page.images)
	}
	for _, src := range want {
		if !got[src] {
			t.Errorf("image %s is missing: %+v", src, page.images)
		}
	}
}

// A page that lists articles (news home, search results) keeps every one
// of them: the root becomes the element that contains them all.
func TestClipExtractArticleList(t *testing.T) {
	page := extractTestPage(t, `<html><body><main>
<article><h2>記事1</h2><p>要約1</p></article>
<article><h2>記事2</h2><p>要約2</p></article>
</main></body></html>`, "https://example.com/")
	got := strings.Join(clipBlockTexts(page), "|")
	if got != "記事1|要約1|記事2|要約2" {
		t.Errorf("blocks = %q", got)
	}
}

// A number on its own is text. It is dropped only when a counter word
// follows ("469K" "Views").
func TestClipExtractNumberBlocks(t *testing.T) {
	page := extractTestPage(t, `<html><body><article>
<p>2024</p><p>年頭の挨拶</p><p>1</p><p>最初の項目</p>
<p>469K</p><p>Views</p><p>1.5</p><p>次の段落です。</p>
</article></body></html>`, "https://example.com/a")
	got := strings.Join(clipBlockTexts(page), "|")
	want := "2024|年頭の挨拶|1|最初の項目|1.5|次の段落です。"
	if got != want {
		t.Errorf("blocks = %q, want %q", got, want)
	}
}

// An image wrapped in an inline element (usually a link) must not be lost.
func TestClipExtractInlineImage(t *testing.T) {
	page := extractTestPage(t, `<html><body><article><p>本文です。</p><a href="/b"><img src="/p.jpg" alt="写真"></a></article></body></html>`, "https://example.com/a")
	if len(page.images) != 1 || page.images[0].src != "https://example.com/p.jpg" {
		t.Fatalf("images = %+v", page.images)
	}
}

// An element chosen as the content root but holding no text falls back to
// the whole body.
func TestClipExtractEmptyArticleFallback(t *testing.T) {
	page := extractTestPage(t, `<html><body><main><article class="promo"></article><div>本当の本文</div></main></body></html>`, "https://example.com/a")
	got := strings.Join(clipBlockTexts(page), "|")
	if got != "本当の本文" {
		t.Errorf("blocks = %q", got)
	}
}

func TestClipDescriptionNotDuplicated(t *testing.T) {
	const doc = `<html><head>
<meta property="og:description" content="同じ文が説明にも本文にもある。">
</head><body><p>同じ文が説明にも本文にもある。</p></body></html>`
	page := extractTestPage(t, doc, "https://example.com/a")
	body := clipBodyHTML(nil, "", "https://example.com/a", page)
	if n := strings.Count(body, "同じ文が説明にも本文にもある。"); n != 1 {
		t.Errorf("description appears %d times: %s", n, body)
	}

	// A description that is not among the blocks stays.
	page = extractTestPage(t, `<html><head><meta name="description" content="ページの説明"></head><body><p>本文その1</p></body></html>`, "https://example.com/a")
	body = clipBodyHTML(nil, "", "https://example.com/a", page)
	if !strings.Contains(body, "<p>ページの説明</p>") {
		t.Errorf("description was dropped: %s", body)
	}
}

// X's oEmbed reply is turned into the post text, its author and the date.
func TestFetchXPost(t *testing.T) {
	old := clipOEmbedURL
	defer func() { clipOEmbedURL = old }()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("url") != "https://x.com/jack/status/20" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"author_name":"jack","author_url":"https://x.com/jack","html":"<blockquote class=\"twitter-tweet\"><p lang=\"en\" dir=\"ltr\">just setting up my twttr</p>&mdash; jack (@jack) <a href=\"https://x.com/jack/status/20\">March 21, 2006</a></blockquote>"}`)
	}))
	defer ts.Close()
	clipOEmbedURL = ts.URL

	page, err := fetchXPost("https://x.com/jack/status/20")
	if err != nil {
		t.Fatal(err)
	}
	if page.title != "jack (@jack) on X" {
		t.Errorf("title = %q", page.title)
	}
	want := "just setting up my twttr|jack (@jack)|March 21, 2006"
	if got := strings.Join(clipBlockTexts(page), "|"); got != want {
		t.Errorf("blocks = %q, want %q", got, want)
	}

	// A link inside the post text is not mistaken for the date.
	page = xPostPage("山田", "https://x.com/yamada", `<blockquote><p>写真 <a href="https://t.co/x">pic.twitter.com/x</a></p>&mdash; 山田 (@yamada) <a href="https://x.com/yamada/status/1">2026年12月23日</a></blockquote>`)
	if got := strings.Join(clipBlockTexts(page), "|"); got != "写真 pic.twitter.com/x|山田 (@yamada)|2026年12月23日" {
		t.Errorf("blocks = %q", got)
	}
}

func TestClipXStatusURL(t *testing.T) {
	for _, u := range []string{"https://x.com/jack/status/20", "https://twitter.com/jack/status/20", "https://mobile.x.com/jack/status/20?s=20"} {
		if !clipXStatusURL(u) {
			t.Errorf("clipXStatusURL(%q) = false", u)
		}
	}
	for _, u := range []string{"https://x.com/jack", "https://example.com/a/status/1", "https://notx.com/jack/status/20"} {
		if clipXStatusURL(u) {
			t.Errorf("clipXStatusURL(%q) = true", u)
		}
	}
}
