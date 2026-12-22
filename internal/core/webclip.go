package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	stdhtml "html"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"

	"github.com/SousiOmine/Prisma/internal/memo"
	"github.com/SousiOmine/Prisma/internal/uuidv7"
	"github.com/SousiOmine/Prisma/internal/vault"
)

const (
	clipMaxPageBytes  = 4 << 20
	clipMaxBlocks     = 240
	clipMaxTextRunes  = 40000
	clipMaxImages     = 12
	clipMaxImageBytes = 5 << 20
	clipMaxImageTotal = 16 << 20
	clipUserAgent     = "Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Mobile Safari/537.36 Prisma/0.1"
)

// clipOEmbedURL is X's public oEmbed endpoint. It is a variable so tests
// can point it at a local server.
var clipOEmbedURL = "https://publish.twitter.com/oembed"

var (
	clipClient     = &http.Client{Timeout: 25 * time.Second}
	clipURLPattern = regexp.MustCompile(`https?://[^\s<>"']+`)
)

// AttachmentPath finds an attachment by its content-addressed file name in
// any registered library. The asset handler uses it to serve
// /.prisma/attachments/<name> to the WebView.
func (c *Core) AttachmentPath(name string) (string, error) {
	if !vault.AttachmentNamePattern.MatchString(name) {
		return "", errors.New("添付ファイル名が不正です")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.checkOpenLocked(); err != nil {
		return "", err
	}
	found := ""
	c.forEachLibraryLocked(func(_ string, lib *vault.Library) bool {
		if lib == nil {
			return true
		}
		p := lib.AttachmentPath(name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			found = p
			return false
		}
		return true
	})
	if found != "" {
		return found, nil
	}
	return "", notFoundError("添付ファイルが見つかりません")
}

// ClipShared turns text shared into Prisma into a new memo. When the text
// contains a URL the page's title, readable text and images are fetched;
// images are saved as content-addressed attachments. A page that cannot be
// fetched still yields a memo with the link.
//
// The library and the notebook the caller named are checked twice: once
// before the network work and once after it, under the lock that writes the
// memo. When the named notebook disappears while the page is being
// downloaded, ClipShared reports an ErrNotFound error instead of saving the
// memo into another notebook, because the caller explicitly chose that
// destination. Callers that want the clip to follow the current destination
// use ClipWeb, which re-resolves it.
func (c *Core) ClipShared(libraryID, notebookID, text, subject string) (*MemoDetail, error) {
	// Check the library and notebook before doing any network work, but do
	// not hold c.mu while fetching the page or downloading its images.
	c.mu.Lock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		c.mu.Unlock()
		return nil, err
	}
	if _, err := notebookRelFor(op, notebookID); err != nil {
		c.mu.Unlock()
		return nil, err
	}
	c.mu.Unlock()

	text = strings.TrimSpace(text)
	subject = strings.TrimSpace(subject)
	if text == "" {
		text = subject
	}
	if text == "" {
		return nil, errors.New("共有されたテキストがありません")
	}

	var title, body string
	targetURL := firstURL(text)
	var page *clipPage
	var images []clipImageData
	if targetURL != "" {
		title, page = clipWebPageFor(targetURL, subject)
		if page != nil {
			images = downloadClipImages(page.images)
		}
	} else {
		title = subject
		if title == "" {
			title = firstLine(text)
		}
		body = textClipHTML(text)
	}
	title = clipTitle(title, "共有メモ")

	c.mu.Lock()
	defer c.mu.Unlock()
	op, err = c.ensureOpenLocked(libraryID)
	if err != nil {
		return nil, err
	}
	notebookRel, err := notebookRelFor(op, notebookID)
	if err != nil {
		return nil, err
	}
	if targetURL != "" {
		if page != nil {
			body = clipBodyHTML(saveClipImages(op, images), notebookRel, targetURL, page)
		} else {
			body = linkOnlyHTML(targetURL)
		}
	}

	now := time.Now()
	id := uuidv7.NewAt(now)
	doc := memo.New(id, now)
	doc.Title = title
	doc.BodyHTML = body
	rel := vault.MemoRelPath(notebookRel, id)
	_, d, err := createMemoLocked(op, libraryID, notebookID, rel, doc)
	if err != nil {
		return nil, err
	}
	return d, nil
}

// notebookRelFor resolves a notebook ID to its folder relative to the
// library root. An empty ID means the library root.
func notebookRelFor(op *openedLibrary, notebookID string) (string, error) {
	return notebookRelForMsg(op, notebookID, "ノートブックが見つかりません")
}

// notebookRelForMsg is notebookRelFor with a custom message for a missing
// notebook.
func notebookRelForMsg(op *openedLibrary, notebookID, missing string) (string, error) {
	if notebookID == "" {
		return "", nil
	}
	rows, err := op.store.Notebooks()
	if err != nil {
		return "", err
	}
	for _, n := range rows {
		if n.ID == notebookID {
			return n.RelPath, nil
		}
	}
	return "", notFoundError(missing)
}

func firstURL(text string) string {
	m := clipURLPattern.FindString(text)
	if m == "" {
		return ""
	}
	return strings.TrimRightFunc(m, func(r rune) bool {
		return strings.ContainsRune(".,;:!?)]}>、。，．）］｝」』】", r)
	})
}

func firstLine(text string) string {
	if i := strings.IndexAny(text, "\r\n"); i >= 0 {
		text = text[:i]
	}
	return strings.TrimSpace(text)
}

func clipTitle(title, fallback string) string {
	title = strings.Join(strings.Fields(title), " ")
	if title == "" {
		title = fallback
	}
	if utf8.RuneCountInString(title) > 120 {
		r := []rune(title)
		title = string(r[:120]) + "…"
	}
	return title
}

func hostLabel(rawURL string) string {
	if u, err := url.Parse(rawURL); err == nil && u.Hostname() != "" {
		return u.Hostname()
	}
	return rawURL
}

func linkOnlyHTML(target string) string {
	esc := stdhtml.EscapeString(target)
	return "<p><a href=\"" + esc + "\">" + esc + "</a></p>"
}

func textClipHTML(text string) string {
	var b strings.Builder
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		b.WriteString("<p>" + stdhtml.EscapeString(line) + "</p>")
	}
	if b.Len() == 0 {
		return "<p>" + stdhtml.EscapeString(strings.TrimSpace(text)) + "</p>"
	}
	return b.String()
}

type clipBlock struct {
	kind string
	text string
}

type clipImage struct {
	src string
	alt string
}

type clipPage struct {
	title       string
	description string
	blocks      []clipBlock
	images      []clipImage
}

// clipWebPageFor fetches target and returns the title to use and the parsed
// page. The page is nil when the page could not be fetched or has no readable
// content; the caller then saves a link-only memo.
func clipWebPageFor(target, subject string) (string, *clipPage) {
	var page *clipPage
	var err error
	if clipXStatusURL(target) {
		page, err = fetchXPost(target)
	} else {
		page, err = fetchWebPage(target)
	}
	if err != nil || page == nil || (page.title == "" && len(page.blocks) == 0) {
		title := subject
		if title == "" {
			title = hostLabel(target)
		}
		return title, nil
	}
	title := page.title
	if title == "" {
		title = subject
	}
	if title == "" {
		title = hostLabel(target)
	}
	return title, page
}

// clipBodyHTML builds the memo body of a clipped page: the source link, the
// description, readable text blocks and downloaded images. The browser
// extension bridge calls this with HTML captured from the page.
func clipBodyHTML(images []clipImageResult, notebookRel, target string, page *clipPage) string {
	var b strings.Builder
	b.WriteString(linkOnlyHTML(target))
	if page.description != "" && !clipDescriptionInBlocks(page.description, page.blocks) {
		b.WriteString("<p>" + stdhtml.EscapeString(page.description) + "</p>")
	}
	writeClipBlocks(&b, page.blocks)
	for _, im := range images {
		src := attachmentSrcFor(notebookRel, im.name)
		b.WriteString("<img src=\"" + stdhtml.EscapeString(src) + "\" alt=\"" + stdhtml.EscapeString(im.alt) + "\">")
	}
	return b.String()
}

// clipDescriptionInBlocks reports that the page description already appears
// among the body blocks. Social sites set og:description to the post text,
// which would otherwise be written twice.
func clipDescriptionInBlocks(desc string, blocks []clipBlock) bool {
	desc = cleanClipText(desc)
	if desc == "" {
		return true
	}
	long := utf8.RuneCountInString(desc) >= 20
	var joined strings.Builder
	for _, b := range blocks {
		if b.text == desc {
			return true
		}
		if long && strings.Contains(b.text, desc) {
			return true
		}
		if joined.Len() > 0 {
			joined.WriteByte(' ')
		}
		joined.WriteString(b.text)
	}
	return long && strings.Contains(joined.String(), desc)
}

func writeClipBlocks(b *strings.Builder, blocks []clipBlock) {
	inList := false
	for _, blk := range blocks {
		if blk.kind == "li" {
			if !inList {
				b.WriteString("<ul>")
				inList = true
			}
			b.WriteString("<li>" + stdhtml.EscapeString(blk.text) + "</li>")
			continue
		}
		if inList {
			b.WriteString("</ul>")
			inList = false
		}
		esc := stdhtml.EscapeString(blk.text)
		switch blk.kind {
		case "h2":
			b.WriteString("<h2>" + esc + "</h2>")
		case "h3":
			b.WriteString("<h3>" + esc + "</h3>")
		case "quote":
			b.WriteString("<blockquote><p>" + esc + "</p></blockquote>")
		case "pre":
			b.WriteString("<pre><code>" + esc + "</code></pre>")
		default:
			b.WriteString("<p>" + esc + "</p>")
		}
	}
	if inList {
		b.WriteString("</ul>")
	}
}

func fetchWebPage(rawURL string) (*clipPage, error) {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", clipUserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5")
	resp, err := clipClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	ct := resp.Header.Get("Content-Type")
	if ct != "" {
		if mt, _, err := mime.ParseMediaType(ct); err == nil && mt != "" &&
			mt != "text/html" && mt != "application/xhtml+xml" && !strings.HasSuffix(mt, "+xml") {
			return nil, fmt.Errorf("HTML ではないページです: %s", mt)
		}
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, clipMaxPageBytes))
	if err != nil {
		return nil, err
	}
	var r io.Reader = bytes.NewReader(raw)
	if decoded, derr := charset.NewReader(bytes.NewReader(raw), ct); derr == nil {
		r = decoded
	}
	root, err := html.Parse(r)
	if err != nil {
		return nil, err
	}
	pageURL := resp.Request.URL.String()
	return extractClipPage(root, pageURL), nil
}

// clipXStatusURL reports a post URL on X or the old Twitter domain.
func clipXStatusURL(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "x.com", "www.x.com", "mobile.x.com", "twitter.com", "www.twitter.com", "mobile.twitter.com":
	default:
		return false
	}
	return strings.Contains(u.Path, "/status/")
}

// fetchXPost reads a post through X's oEmbed endpoint, the public interface
// X documents for embedding posts. An ordinary request to x.com only gets a
// JavaScript shell, so this is the supported way to get the post text.
func fetchXPost(rawURL string) (*clipPage, error) {
	q := url.Values{}
	q.Set("url", rawURL)
	q.Set("omit_script", "1")
	req, err := http.NewRequest(http.MethodGet, clipOEmbedURL+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := clipClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var data struct {
		AuthorName string `json:"author_name"`
		AuthorURL  string `json:"author_url"`
		HTML       string `json:"html"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&data); err != nil {
		return nil, err
	}
	return xPostPage(data.AuthorName, data.AuthorURL, data.HTML), nil
}

// xPostPage turns the blockquote X's oEmbed reply carries into the same
// clipPage the HTML extractor builds: the post text, then the author and
// the date.
func xPostPage(authorName, authorURL, embedHTML string) *clipPage {
	page := &clipPage{}
	authorName = cleanClipText(authorName)
	handle := ""
	if u, err := url.Parse(authorURL); err == nil {
		handle = strings.Trim(u.Path, "/")
		if i := strings.Index(handle, "/"); i >= 0 {
			handle = handle[:i]
		}
		if strings.HasPrefix(handle, "@") {
			handle = handle[1:]
		}
	}
	switch {
	case authorName != "" && handle != "":
		page.title = authorName + " (@" + handle + ") on X"
	case authorName != "":
		page.title = authorName + " on X"
	}
	root, err := html.Parse(strings.NewReader(embedHTML))
	if err != nil {
		return page
	}
	var postText string
	var anchors []string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if n.Data == "p" && postText == "" {
				postText = cleanClipText(clipNodeText(n))
			}
			if n.Data == "a" {
				anchors = append(anchors, cleanClipText(clipNodeText(n)))
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	// The last link of the blockquote is the post date; earlier links, if
	// any, are part of the post text.
	dateText := ""
	if len(anchors) > 0 {
		dateText = anchors[len(anchors)-1]
	}
	if postText != "" {
		page.blocks = append(page.blocks, clipBlock{kind: "p", text: postText})
	}
	author := authorName
	if handle != "" {
		if author != "" {
			author += " (@" + handle + ")"
		} else {
			author = "@" + handle
		}
	}
	if author != "" {
		page.blocks = append(page.blocks, clipBlock{kind: "p", text: author})
	}
	if dateText != "" {
		page.blocks = append(page.blocks, clipBlock{kind: "p", text: dateText})
	}
	return page
}

func extractClipPage(root *html.Node, pageURL string) *clipPage {
	page := &clipPage{}
	baseURL := pageURL
	var titleTag, ogTitle string
	var description, ogDescription, ogImage, ogImageAlt, twitterImageAlt string
	var ogImageFromTwitter bool

	var metaWalk func(*html.Node)
	metaWalk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "title":
				if titleTag == "" {
					titleTag = cleanClipText(clipNodeText(n))
				}
				return
			case "base":
				if href := clipAttr(n, "href"); href != "" {
					if u, err := url.Parse(href); err == nil {
						if bu, err2 := url.Parse(pageURL); err2 == nil {
							baseURL = bu.ResolveReference(u).String()
						}
					}
				}
				return
			case "meta":
				key := strings.ToLower(clipAttr(n, "property"))
				if key == "" {
					key = strings.ToLower(clipAttr(n, "name"))
				}
				if key == "" {
					key = strings.ToLower(clipAttr(n, "itemprop"))
				}
				content := cleanClipText(clipAttr(n, "content"))
				if content == "" {
					return
				}
				switch key {
				case "og:title", "twitter:title":
					if ogTitle == "" {
						ogTitle = content
					}
				case "og:description":
					if ogDescription == "" {
						ogDescription = content
					}
				case "description":
					if description == "" {
						description = content
					}
				case "og:image":
					if ogImage == "" {
						ogImage = content
					}
				case "twitter:image":
					if ogImage == "" {
						ogImage = content
						ogImageFromTwitter = true
					}
				case "og:image:alt":
					if ogImageAlt == "" {
						ogImageAlt = content
					}
				case "twitter:image:alt":
					if twitterImageAlt == "" {
						twitterImageAlt = content
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			metaWalk(c)
		}
	}
	metaWalk(root)

	if ogImageFromTwitter {
		ogImageAlt = twitterImageAlt
	}
	page.title = ogTitle
	if page.title == "" {
		page.title = titleTag
	}
	page.description = ogDescription
	if page.description == "" {
		page.description = description
	}

	addImage := func(src, alt string) {
		if src == "" || len(page.images) >= clipMaxImages {
			return
		}
		src = resolveClipURL(baseURL, src)
		if src == "" {
			return
		}
		for _, im := range page.images {
			if im.src == src {
				return
			}
		}
		page.images = append(page.images, clipImage{src: src, alt: cleanClipText(alt)})
	}
	body := findHTMLNode(root, "body")
	if body == nil {
		body = root
	}
	content := clipContentRoot(body)
	if ogImage != "" && !clipAvatarLikeImage(ogImage, ogImageAlt) {
		addImage(ogImage, ogImageAlt)
	}

	// A <header> inside the article holds its headline and byline. A <header>
	// anywhere else, including inside <main>, is the site's own top bar.
	ex := &clipExtractor{page: page, addImage: addImage, skipHeader: !clipIsArticle(content)}
	ex.walk(content)
	ex.flushCount()
	if len(page.blocks) == 0 && content != body {
		// The chosen element held no text (an empty card, a placeholder).
		// Read the whole body instead.
		ex = &clipExtractor{page: page, addImage: addImage, skipHeader: true}
		ex.walk(body)
		ex.flushCount()
	}
	return page
}

func clipIsArticle(n *html.Node) bool {
	if n.Type != html.ElementNode {
		return false
	}
	if n.Data == "article" {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(clipAttr(n, "role")), "article")
}

// clipContentRoot narrows the page to the element that holds its main
// content. A post or story in <article> wins, then role="article", then
// <main> or role="main". Page chrome such as navigation and asides never
// takes part. When none of these exist the whole body is used.
func clipContentRoot(body *html.Node) *html.Node {
	// A bare <article> is the post or story the page is about. Social sites
	// wrap surrounding posts in role="article" or a presentational
	// role="none" article, so those are only used when nothing else fits.
	articles := findClipElements(body, func(x *html.Node) bool {
		if x.Data != "article" {
			return false
		}
		role := strings.ToLower(strings.TrimSpace(clipAttr(x, "role")))
		return role == "" || role == "article"
	})
	if root, ok := clipRootsFor(articles); ok {
		return root
	}
	roles := findClipElements(body, func(x *html.Node) bool {
		return strings.EqualFold(strings.TrimSpace(clipAttr(x, "role")), "article")
	})
	if root, ok := clipRootsFor(roles); ok {
		return root
	}
	if mains := findClipElements(body, func(x *html.Node) bool {
		return x.Data == "main" || strings.EqualFold(strings.TrimSpace(clipAttr(x, "role")), "main")
	}); len(mains) > 0 {
		return mains[0]
	}
	return body
}

// clipRootsFor turns matching elements into one root: the element itself
// when there is one, or the innermost element that contains them all when a
// page lists several articles (a news home, search results).
func clipRootsFor(nodes []*html.Node) (*html.Node, bool) {
	if len(nodes) == 0 {
		return nil, false
	}
	if len(nodes) == 1 {
		return nodes[0], true
	}
	common := clipCommonAncestor(nodes)
	if common == nil {
		return nodes[0], true
	}
	return common, true
}

// clipCommonAncestor returns the innermost element that contains every node.
func clipCommonAncestor(nodes []*html.Node) *html.Node {
	ancestors := map[*html.Node]bool{}
	for p := nodes[0]; p != nil; p = p.Parent {
		ancestors[p] = true
	}
	var best *html.Node
	for _, n := range nodes[1:] {
		p := n
		for p != nil && !ancestors[p] {
			p = p.Parent
		}
		if p == nil {
			return nil
		}
		best = p
		ancestors = map[*html.Node]bool{}
		for q := p; q != nil; q = q.Parent {
			ancestors[q] = true
		}
	}
	return best
}

// findClipElements returns the elements below root that match, without
// looking inside page chrome.
func findClipElements(root *html.Node, match func(*html.Node) bool) []*html.Node {
	var found []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n != root {
			if clipNoise(n) {
				return
			}
			if match(n) {
				found = append(found, n)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return found
}

var clipNoiseTags = map[string]bool{
	"script": true, "style": true, "noscript": true, "template": true,
	"svg": true, "canvas": true, "iframe": true, "nav": true, "footer": true,
	"aside": true, "form": true, "button": true, "select": true, "option": true,
	"textarea": true, "dialog": true, "menu": true, "video": true, "audio": true,
	"object": true, "embed": true, "input": true, "link": true, "meta": true,
}

var clipNoiseRoles = map[string]bool{
	"navigation": true, "banner": true, "contentinfo": true, "complementary": true,
	"search": true, "dialog": true, "alertdialog": true, "menu": true, "menubar": true,
	"toolbar": true, "tablist": true, "tooltip": true, "progressbar": true,
	"button": true, "tab": true, "menuitem": true, "menuitemcheckbox": true,
	"menuitemradio": true, "option": true, "switch": true, "checkbox": true,
	"radio": true, "slider": true, "spinbutton": true, "combobox": true, "listbox": true,
}

// clipInlineTags are elements that stay part of the running text around
// them. Every other element starts its own block.
var clipInlineTags = map[string]bool{
	"a": true, "abbr": true, "b": true, "bdi": true, "bdo": true, "br": true,
	"cite": true, "code": true, "del": true, "dfn": true, "em": true, "font": true,
	"i": true, "img": true, "ins": true, "kbd": true, "label": true, "mark": true,
	"q": true, "rp": true, "rt": true, "ruby": true, "s": true, "samp": true,
	"small": true, "span": true, "strike": true, "strong": true, "sub": true,
	"sup": true, "time": true, "tt": true, "u": true, "var": true, "wbr": true,
}

var clipBlockKinds = map[string]string{
	"p": "p", "h1": "h2", "h2": "h2", "h3": "h3", "h4": "h3", "h5": "h3", "h6": "h3",
	"li": "li", "blockquote": "quote", "pre": "pre", "td": "p", "th": "p",
	"dd": "p", "dt": "p", "figcaption": "p", "caption": "p",
}

// clipNoise reports whether n is page chrome rather than content.
func clipNoise(n *html.Node) bool {
	if n.Type != html.ElementNode {
		return false
	}
	if clipNoiseTags[n.Data] {
		return true
	}
	if clipHasAttr(n, "hidden") {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(clipAttr(n, "aria-hidden")), "true") {
		return true
	}
	if clipNoiseRoles[strings.ToLower(strings.TrimSpace(clipAttr(n, "role")))] {
		return true
	}
	if clipHiddenClass(clipAttr(n, "class")) {
		return true
	}
	style := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' {
			return -1
		}
		return r
	}, strings.ToLower(clipAttr(n, "style")))
	return strings.Contains(style, "display:none") || strings.Contains(style, "visibility:hidden")
}

// clipHiddenClasses are utility-class names that hide an element from sight
// while leaving it in the markup for screen readers. A utility prefix such
// as "md:" is ignored.
var clipHiddenClasses = map[string]bool{
	"sr-only": true, "visually-hidden": true, "visuallyhidden": true,
	"screen-reader-text": true, "screen-reader-only": true, "a11y-hidden": true,
	"hidden": true, "d-none": true, "is-hidden": true, "u-hidden": true,
}

func clipHiddenClass(class string) bool {
	for _, token := range strings.Fields(class) {
		token = strings.ToLower(token)
		if i := strings.LastIndex(token, ":"); i >= 0 {
			token = token[i+1:]
		}
		if clipHiddenClasses[token] {
			return true
		}
	}
	return false
}

func clipHasAttr(n *html.Node, name string) bool {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, name) {
			return true
		}
	}
	return false
}

type clipExtractor struct {
	page        *clipPage
	addImage    func(src, alt string)
	skipHeader  bool
	totalRunes  int
	pendingText string
}

var (
	clipCountNumber = regexp.MustCompile(`^[0-9０-９][0-9０-９.,]*[\s　]*[KMBkmb万億兆]?$`)
	clipCountUnit   = regexp.MustCompile(`(?i)^(views?|likes?|repl(?:y|ies)|reposts?|retweets?|bookmarks?|shares?|comments?|表示|回表示|いいね|返信|リポスト|ブックマーク|コメント)$`)
)

func (ex *clipExtractor) noise(n *html.Node) bool {
	if clipNoise(n) {
		return true
	}
	return ex.skipHeader && n.Type == html.ElementNode && n.Data == "header"
}

// hasBlockDescendant reports whether n holds elements that the walk visits
// as blocks of their own. Inline markup only (links, spans, emphasis) does
// not count, even when a span wraps a div as social sites often do.
func (ex *clipExtractor) hasBlockDescendant(n *html.Node) bool {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode || ex.noise(c) {
			continue
		}
		if clipInlineTags[c.Data] {
			if ex.hasBlockDescendant(c) {
				return true
			}
			continue
		}
		return true
	}
	return false
}

// text returns the visible text of n without page chrome and without the
// text of buttons and other controls.
func (ex *clipExtractor) text(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		switch x.Type {
		case html.TextNode:
			b.WriteString(x.Data)
			return
		case html.ElementNode:
			if ex.noise(x) {
				b.WriteString(" ")
				return
			}
			switch x.Data {
			case "script", "style", "noscript", "template", "svg", "canvas", "iframe", "img":
				return
			case "br":
				b.WriteString(" ")
				return
			}
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func (ex *clipExtractor) emit(kind, text string) {
	text = cleanClipText(text)
	if text == "" || len(ex.page.blocks) >= clipMaxBlocks || ex.totalRunes >= clipMaxTextRunes {
		return
	}
	// A number such as "469K" followed by "Views" is an engagement counter,
	// not text of the page. Standalone numbers are kept.
	if kind == "p" && clipCountNumber.MatchString(text) {
		ex.flushCount()
		ex.pendingText = text
		return
	}
	if ex.pendingText != "" {
		if kind == "p" && clipCountUnit.MatchString(text) {
			ex.pendingText = ""
			return
		}
		ex.flushCount()
	}
	ex.pushBlock(kind, text)
}

// flushCount writes a held-back number that did not turn out to be a
// counter.
func (ex *clipExtractor) flushCount() {
	if ex.pendingText == "" {
		return
	}
	text := ex.pendingText
	ex.pendingText = ""
	ex.pushBlock("p", text)
}

func (ex *clipExtractor) pushBlock(kind, text string) {
	if len(ex.page.blocks) >= clipMaxBlocks || ex.totalRunes >= clipMaxTextRunes {
		return
	}
	runes := []rune(text)
	if ex.totalRunes+len(runes) > clipMaxTextRunes {
		runes = runes[:clipMaxTextRunes-ex.totalRunes]
		text = string(runes) + "…"
	}
	ex.totalRunes += len(runes)
	ex.page.blocks = append(ex.page.blocks, clipBlock{kind: kind, text: text})
}

// walk turns the content root into text blocks. A container becomes a
// paragraph of its own once it holds nothing but inline content, so text
// that sits in plain divs and spans, as on social sites, is kept. Buttons,
// menus and other controls are skipped with the rest of the page chrome.
func (ex *clipExtractor) walk(n *html.Node) {
	var run []*html.Node
	flush := func() {
		if len(run) == 0 {
			return
		}
		var b strings.Builder
		for _, r := range run {
			b.WriteString(ex.text(r))
			ex.collectImages(r)
		}
		run = nil
		ex.emit("p", b.String())
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch c.Type {
		case html.TextNode:
			run = append(run, c)
		case html.ElementNode:
			if ex.noise(c) {
				continue
			}
			if c.Data == "img" {
				ex.image(c)
				run = append(run, c)
				continue
			}
			if kind, ok := clipBlockKinds[c.Data]; ok {
				flush()
				ex.emit(kind, ex.text(c))
				ex.collectImages(c)
				continue
			}
			if clipInlineTags[c.Data] {
				if ex.hasBlockDescendant(c) {
					flush()
					ex.walk(c)
				} else {
					run = append(run, c)
				}
				continue
			}
			if ex.hasBlockDescendant(c) {
				flush()
				ex.walk(c)
				continue
			}
			flush()
			ex.emit("p", ex.text(c))
			ex.collectImages(c)
		}
	}
	flush()
}

func (ex *clipExtractor) collectImages(n *html.Node) {
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		if x.Type == html.ElementNode {
			if ex.noise(x) {
				return
			}
			if x.Data == "img" {
				ex.image(x)
				return
			}
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
}

func (ex *clipExtractor) image(n *html.Node) {
	src := firstNonEmpty(
		clipAttr(n, "src"), clipAttr(n, "data-src"),
		clipAttr(n, "data-original"), clipAttr(n, "data-lazy-src"),
		firstSrcset(clipAttr(n, "srcset")), firstSrcset(clipAttr(n, "data-srcset")),
	)
	if src == "" {
		return
	}
	alt := clipAttr(n, "alt")
	if clipJunkImage(src, alt, n) {
		return
	}
	ex.addImage(src, alt)
}

// clipAvatarLikeImage reports an image described as a profile picture.
// Social sites put the poster's avatar into og:image when a post has no
// picture of its own.
func clipAvatarLikeImage(src, alt string) bool {
	lowAlt := strings.ToLower(strings.TrimSpace(alt))
	if strings.HasPrefix(lowAlt, "@") {
		return true
	}
	switch lowAlt {
	case "avatar", "profile picture", "profile photo", "profile image", "user avatar":
		return true
	}
	if strings.Contains(lowAlt, "profile picture") || strings.Contains(lowAlt, "profile photo") {
		return true
	}
	lowSrc := strings.ToLower(src)
	for _, marker := range []string{"profile_images/", "gravatar.com", "/avatar/", "/avatars/"} {
		if strings.Contains(lowSrc, marker) {
			return true
		}
	}
	return false
}

// clipJunkImage reports whether an image is interface chrome such as a
// small icon or a spacer. The captured HTML has no rendered size, so these
// are the hints left in the markup.
func clipJunkImage(src, alt string, n *html.Node) bool {
	if clipAvatarLikeImage(src, alt) {
		return true
	}
	w, werr := clipPixelSize(clipAttr(n, "width"))
	h, herr := clipPixelSize(clipAttr(n, "height"))
	if werr == nil && herr == nil && w > 0 && h > 0 && w < 64 && h < 64 {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(alt)) {
	case "icon", "logo", "spacer", "pixel", "blank", "transparent":
		return true
	}
	return false
}

// clipPixelSize reads a width or height attribute given in pixels. "100%"
// and other relative sizes do not count as a known size.
func clipPixelSize(v string) (int, error) {
	v = strings.TrimSpace(strings.ToLower(v))
	v = strings.TrimSuffix(v, "px")
	return strconv.Atoi(v)
}

func findHTMLNode(root *html.Node, tag string) *html.Node {
	var found *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if found != nil {
			return
		}
		if n.Type == html.ElementNode && n.Data == tag {
			found = n
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return found
}

func clipAttr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, name) {
			return a.Val
		}
	}
	return ""
}

func clipNodeText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		switch x.Type {
		case html.TextNode:
			b.WriteString(x.Data)
			return
		case html.ElementNode:
			switch x.Data {
			case "script", "style", "noscript", "template", "svg", "img", "canvas", "iframe":
				return
			case "br":
				b.WriteString(" ")
				return
			}
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func cleanClipText(s string) string {
	s = strings.ReplaceAll(s, "\u00a0", " ")
	return strings.Join(strings.Fields(s), " ")
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func firstSrcset(srcset string) string {
	for _, part := range strings.Split(srcset, ",") {
		if fields := strings.Fields(strings.TrimSpace(part)); len(fields) > 0 {
			return fields[0]
		}
	}
	return ""
}

func resolveClipURL(base, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	bu, err := url.Parse(base)
	if err != nil {
		return ""
	}
	ru, err := url.Parse(ref)
	if err != nil {
		return ""
	}
	u := bu.ResolveReference(ru)
	if u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	return u.String()
}

type clipImageResult struct {
	name string
	alt  string
}

// clipImageData is a downloaded image waiting to be stored in the library.
type clipImageData struct {
	data []byte
	ext  string
	alt  string
}

// downloadClipImages performs only network I/O so callers can run it without
// holding c.mu.
func downloadClipImages(images []clipImage) []clipImageData {
	var out []clipImageData
	var total int64
	for _, im := range images {
		if len(out) >= clipMaxImages {
			break
		}
		data, ext, err := downloadClipImage(im.src)
		if err != nil {
			continue
		}
		if total+int64(len(data)) > clipMaxImageTotal {
			break
		}
		total += int64(len(data))
		out = append(out, clipImageData{data: data, ext: ext, alt: im.alt})
	}
	return out
}

// saveClipImages stores downloaded images as content-addressed attachments.
// It must be called with c.mu held.
func saveClipImages(op *openedLibrary, images []clipImageData) []clipImageResult {
	var out []clipImageResult
	for _, im := range images {
		name, err := op.lib.SaveAttachment(im.data, im.ext)
		if err != nil {
			continue
		}
		out = append(out, clipImageResult{name: name, alt: im.alt})
	}
	return out
}

func downloadClipImage(src string) ([]byte, string, error) {
	req, err := http.NewRequest(http.MethodGet, src, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", clipUserAgent)
	req.Header.Set("Accept", "image/avif,image/webp,image/png,image/jpeg,image/*;q=0.8,*/*;q=0.5")
	resp, err := clipClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, clipMaxImageBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) < 512 || len(data) > clipMaxImageBytes {
		return nil, "", errors.New("画像が空か大きすぎます")
	}
	mt := http.DetectContentType(data)
	if !strings.HasPrefix(mt, "image/") {
		return nil, "", errors.New("画像ではありません")
	}
	return data, clipImageExt(mt, src), nil
}

func clipImageExt(mt, src string) string {
	switch strings.Split(mt, ";")[0] {
	case "image/jpeg":
		return "jpg"
	case "image/png":
		return "png"
	case "image/gif":
		return "gif"
	case "image/webp":
		return "webp"
	case "image/bmp":
		return "bmp"
	case "image/avif":
		return "avif"
	}
	if u, err := url.Parse(src); err == nil {
		switch strings.ToLower(path.Ext(u.Path)) {
		case ".jpg", ".jpeg":
			return "jpg"
		case ".png":
			return "png"
		case ".gif":
			return "gif"
		case ".webp":
			return "webp"
		}
	}
	return "img"
}
