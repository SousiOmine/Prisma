package core

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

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
