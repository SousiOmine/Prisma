package core

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

// clipMetaCollector gathers the title, description, base URL and lead image
// hints from the head of a page.
type clipMetaCollector struct {
	pageURL            string
	baseURL            string
	titleTag           string
	title              string
	description        string
	ogDescription      string
	ogImage            string
	ogImageAlt         string
	twitterImageAlt    string
	ogImageFromTwitter bool
}

func (m *clipMetaCollector) walk(n *html.Node) {
	if n.Type == html.ElementNode && m.visit(n) {
		return
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		m.walk(c)
	}
}

// visit handles one element and reports whether its children are skipped.
func (m *clipMetaCollector) visit(n *html.Node) bool {
	switch n.Data {
	case "title":
		if m.titleTag == "" {
			m.titleTag = cleanClipText(clipNodeText(n))
		}
		return true
	case "base":
		m.applyBase(n)
		return true
	case "meta":
		m.applyMeta(n)
	}
	return false
}

func (m *clipMetaCollector) applyBase(n *html.Node) {
	href := clipAttr(n, "href")
	if href == "" {
		return
	}
	u, err := url.Parse(href)
	if err != nil {
		return
	}
	bu, err := url.Parse(m.pageURL)
	if err != nil {
		return
	}
	m.baseURL = bu.ResolveReference(u).String()
}

func clipMetaKey(n *html.Node) string {
	key := strings.ToLower(clipAttr(n, "property"))
	if key == "" {
		key = strings.ToLower(clipAttr(n, "name"))
	}
	if key == "" {
		key = strings.ToLower(clipAttr(n, "itemprop"))
	}
	return key
}

func (m *clipMetaCollector) applyMeta(n *html.Node) {
	content := cleanClipText(clipAttr(n, "content"))
	if content == "" {
		return
	}
	m.setMeta(clipMetaKey(n), content)
}

func (m *clipMetaCollector) setMeta(key, content string) {
	switch key {
	case "og:title", "twitter:title":
		if m.title == "" {
			m.title = content
		}
	case "og:description":
		if m.ogDescription == "" {
			m.ogDescription = content
		}
	case "description":
		if m.description == "" {
			m.description = content
		}
	case "og:image":
		if m.ogImage == "" {
			m.ogImage = content
		}
	case "twitter:image":
		if m.ogImage == "" {
			m.ogImage = content
			m.ogImageFromTwitter = true
		}
	case "og:image:alt":
		if m.ogImageAlt == "" {
			m.ogImageAlt = content
		}
	case "twitter:image:alt":
		if m.twitterImageAlt == "" {
			m.twitterImageAlt = content
		}
	}
}
