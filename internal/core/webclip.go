package core

import (
	"bytes"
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
	page, err := fetchWebPage(target)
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
	if page.description != "" {
		b.WriteString("<p>" + stdhtml.EscapeString(page.description) + "</p>")
	}
	writeClipBlocks(&b, page.blocks)
	for _, im := range images {
		src := attachmentSrcFor(notebookRel, im.name)
		b.WriteString("<img src=\"" + stdhtml.EscapeString(src) + "\" alt=\"" + stdhtml.EscapeString(im.alt) + "\">")
	}
	return b.String()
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

func extractClipPage(root *html.Node, pageURL string) *clipPage {
	page := &clipPage{}
	baseURL := pageURL
	var titleTag, ogTitle string
	var description, ogDescription, ogImage string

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
				case "og:image", "twitter:image":
					if ogImage == "" {
						ogImage = content
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			metaWalk(c)
		}
	}
	metaWalk(root)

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
	if ogImage != "" {
		addImage(ogImage, "")
	}

	body := findHTMLNode(root, "body")
	if body == nil {
		body = root
	}

	skipTags := map[string]bool{
		"script": true, "style": true, "noscript": true, "template": true,
		"svg": true, "canvas": true, "iframe": true, "nav": true, "header": true,
		"footer": true, "aside": true, "form": true, "button": true, "select": true,
		"textarea": true, "video": true, "audio": true, "object": true, "embed": true,
	}
	blockKinds := map[string]string{
		"p": "p", "h1": "h2", "h2": "h2", "h3": "h3", "h4": "h3", "h5": "h3", "h6": "h3",
		"li": "li", "blockquote": "quote", "pre": "pre", "td": "p", "th": "p",
		"dd": "p", "dt": "p", "figcaption": "p", "caption": "p",
	}
	totalRunes := 0

	var walkBody func(*html.Node)
	walkBody = func(n *html.Node) {
		if n.Type == html.ElementNode {
			tag := n.Data
			if skipTags[tag] {
				return
			}
			if tag == "img" {
				src := firstNonEmpty(
					clipAttr(n, "src"), clipAttr(n, "data-src"),
					clipAttr(n, "data-original"), clipAttr(n, "data-lazy-src"),
					firstSrcset(clipAttr(n, "srcset")), firstSrcset(clipAttr(n, "data-srcset")),
				)
				addImage(src, clipAttr(n, "alt"))
				return
			}
			if kind, ok := blockKinds[tag]; ok {
				text := cleanClipText(clipNodeText(n))
				if text != "" && len(page.blocks) < clipMaxBlocks && totalRunes < clipMaxTextRunes {
					runes := []rune(text)
					if totalRunes+len(runes) > clipMaxTextRunes {
						runes = runes[:clipMaxTextRunes-totalRunes]
						text = string(runes) + "…"
					}
					totalRunes += len(runes)
					page.blocks = append(page.blocks, clipBlock{kind: kind, text: text})
				}
				collectClipImages(n, walkBody, addImage, skipTags)
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walkBody(c)
		}
	}
	walkBody(body)
	return page
}

// collectClipImages finds <img> elements inside a block that walkBody did not
// descend into.
func collectClipImages(n *html.Node, walk func(*html.Node), add func(src, alt string), skip map[string]bool) {
	if n.Type == html.ElementNode {
		if skip[n.Data] {
			return
		}
		if n.Data == "img" {
			src := firstNonEmpty(
				clipAttr(n, "src"), clipAttr(n, "data-src"),
				clipAttr(n, "data-original"), clipAttr(n, "data-lazy-src"),
				firstSrcset(clipAttr(n, "srcset")), firstSrcset(clipAttr(n, "data-srcset")),
			)
			add(src, clipAttr(n, "alt"))
			return
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		collectClipImages(c, walk, add, skip)
	}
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
