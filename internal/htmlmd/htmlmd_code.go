package htmlmd

import (
	"strings"

	"golang.org/x/net/html"
)

func renderCodeBlock(n *html.Node) string {
	lang := codeLanguage(n)
	content := strings.ReplaceAll(rawText(n), "\r\n", "\n")
	content = strings.ReplaceAll(content, "\r", "\n")
	fenceLen := longestBacktickRun(content) + 1
	if fenceLen < 3 {
		fenceLen = 3
	}
	fence := strings.Repeat("`", fenceLen)
	var b strings.Builder
	b.WriteString(fence)
	b.WriteString(lang)
	b.WriteByte('\n')
	b.WriteString(content)
	if content != "" && !strings.HasSuffix(content, "\n") {
		b.WriteByte('\n')
	}
	b.WriteString(fence)
	return b.String()
}

func codeLanguage(n *html.Node) string {
	if lang := languageFromClass(n); lang != "" {
		return lang
	}
	var found string
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		if found != "" || x.Type != html.ElementNode {
			return
		}
		if x.Data == "code" {
			if lang := languageFromClass(x); lang != "" {
				found = lang
				return
			}
		}
		for ch := x.FirstChild; ch != nil; ch = ch.NextSibling {
			walk(ch)
		}
	}
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		walk(ch)
	}
	return found
}

func languageFromClass(n *html.Node) string {
	class, ok := getAttr(n, "class")
	if !ok {
		return ""
	}
	for _, field := range strings.Fields(class) {
		if strings.HasPrefix(field, "language-") {
			return strings.TrimSpace(strings.TrimPrefix(field, "language-"))
		}
	}
	return ""
}

func rawText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		switch x.Type {
		case html.TextNode:
			b.WriteString(x.Data)
		case html.ElementNode:
			if x.Data == "br" {
				b.WriteByte('\n')
				return
			}
			if x.Data == "script" || x.Data == "style" {
				return
			}
			for ch := x.FirstChild; ch != nil; ch = ch.NextSibling {
				walk(ch)
			}
		}
	}
	walk(n)
	return b.String()
}
