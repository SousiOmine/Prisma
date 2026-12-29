package core

import (
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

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
