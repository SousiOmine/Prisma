package core

import (
	"strings"

	"golang.org/x/net/html"
)

func extractClipPage(root *html.Node, pageURL string) *clipPage {
	page := &clipPage{}
	meta := clipMetaCollector{pageURL: pageURL, baseURL: pageURL}
	meta.walk(root)
	if meta.ogImageFromTwitter {
		meta.ogImageAlt = meta.twitterImageAlt
	}
	baseURL := meta.baseURL
	ogImage, ogImageAlt := meta.ogImage, meta.ogImageAlt
	page.title = meta.title
	if page.title == "" {
		page.title = meta.titleTag
	}
	page.description = meta.ogDescription
	if page.description == "" {
		page.description = meta.description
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
