package core

import (
	stdhtml "html"
	"net/url"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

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
