package htmlmd

import (
	"strings"

	"golang.org/x/net/html"
)

func getAttr(n *html.Node, name string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val, true
		}
	}
	return "", false
}

func isHTMLSpaceByte(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
}

func isBlank(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isHTMLSpaceByte(s[i]) {
			return false
		}
	}
	return true
}

func trimHTMLSpace(s string) string {
	return strings.Trim(s, " \t\n\r\f")
}

func trimRightHTMLSpace(s string) string {
	return strings.TrimRight(s, " \t\n\r\f")
}

func collapseHTMLSpace(s string) string {
	var b strings.Builder
	inSpace := false
	for i := 0; i < len(s); i++ {
		if isHTMLSpaceByte(s[i]) {
			if !inSpace {
				b.WriteByte(' ')
				inSpace = true
			}
			continue
		}
		inSpace = false
		b.WriteByte(s[i])
	}
	return b.String()
}

func isAllSpaces(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != ' ' {
			return false
		}
	}
	return true
}

func longestBacktickRun(s string) int {
	longest, run := 0, 0
	for i := 0; i < len(s); i++ {
		if s[i] == '`' {
			run++
			if run > longest {
				longest = run
			}
		} else {
			run = 0
		}
	}
	return longest
}

func childNodes(n *html.Node) []*html.Node {
	var out []*html.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		out = append(out, c)
	}
	return out
}
