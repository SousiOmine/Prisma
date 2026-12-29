package htmlmd

import (
	"strings"

	"golang.org/x/net/html"
)

type inlineToken struct {
	text string
}

func spaceToken() inlineToken {
	return inlineToken{text: " "}
}

func joinInline(tokens []inlineToken) string {
	var b strings.Builder
	var last byte
	pending := false
	for _, t := range tokens {
		if t.text == "" {
			continue
		}
		if t.text == " " {
			if b.Len() > 0 {
				pending = true
			}
			continue
		}
		if pending {
			isBreak := strings.HasSuffix(t.text, "\n")
			if last != ' ' && last != '\n' && last != '\t' && !isBreak {
				b.WriteByte(' ')
				last = ' '
			}
			pending = false
		}
		b.WriteString(t.text)
		last = t.text[len(t.text)-1]
	}
	return b.String()
}

func (c *converter) inlineTokens(nodes []*html.Node) []inlineToken {
	var out []inlineToken
	for _, n := range nodes {
		out = append(out, c.inlineNode(n)...)
	}
	return out
}

func (c *converter) inlineNode(n *html.Node) []inlineToken {
	switch n.Type {
	case html.TextNode:
		return tokenizeText(n.Data)
	case html.ElementNode:
		return c.inlineElement(n)
	default:
		return nil
	}
}

func (c *converter) inlineElement(n *html.Node) []inlineToken {
	switch n.Data {
	case "script", "style":
		return nil
	case "strong", "b":
		return wrapTokens(c.inlineTokens(childNodes(n)), "**", "**")
	case "em", "i":
		return wrapTokens(c.inlineTokens(childNodes(n)), "*", "*")
	case "s", "strike", "del":
		return wrapTokens(c.inlineTokens(childNodes(n)), "~~", "~~")
	case "u":
		return wrapTokens(c.inlineTokens(childNodes(n)), "<u>", "</u>")
	case "code":
		return codeToken(rawText(n))
	case "br":
		return []inlineToken{{text: "  \n"}}
	case "input":
		return nil
	case "img":
		return imageToken(n)
	case "a":
		return c.linkTokens(n)
	default:
		return c.inlineTokens(childNodes(n))
	}
}

func tokenizeText(s string) []inlineToken {
	var out []inlineToken
	start := -1
	for i := 0; i < len(s); i++ {
		if isHTMLSpaceByte(s[i]) {
			if start >= 0 {
				out = append(out, inlineToken{text: s[start:i]})
				start = -1
			}
			if len(out) == 0 || out[len(out)-1].text != " " {
				out = append(out, spaceToken())
			}
		} else if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		out = append(out, inlineToken{text: s[start:]})
	}
	return out
}

func wrapTokens(inner []inlineToken, open, close string) []inlineToken {
	lead, trail, core := trimSpaceTokens(inner)
	if len(core) == 0 {
		if lead || trail {
			return []inlineToken{spaceToken()}
		}
		return nil
	}
	out := make([]inlineToken, 0, len(core)+3)
	if lead {
		out = append(out, spaceToken())
	}
	out = append(out, inlineToken{text: open})
	out = append(out, core...)
	out = append(out, inlineToken{text: close})
	if trail {
		out = append(out, spaceToken())
	}
	return out
}

func trimSpaceTokens(tokens []inlineToken) (lead, trail bool, core []inlineToken) {
	i, j := 0, len(tokens)
	for i < j && tokens[i].text == " " {
		i++
		lead = true
	}
	for j > i && tokens[j-1].text == " " {
		j--
		trail = true
	}
	return lead, trail, tokens[i:j]
}

func codeToken(raw string) []inlineToken {
	content := collapseHTMLSpace(raw)
	if content == "" {
		return nil
	}
	fence := strings.Repeat("`", longestBacktickRun(content)+1)
	pad := strings.HasPrefix(content, "`") || strings.HasSuffix(content, "`") ||
		(strings.HasPrefix(content, " ") && strings.HasSuffix(content, " ") && !isAllSpaces(content))
	var b strings.Builder
	b.WriteString(fence)
	if pad {
		b.WriteByte(' ')
	}
	b.WriteString(content)
	if pad {
		b.WriteByte(' ')
	}
	b.WriteString(fence)
	return []inlineToken{{text: b.String()}}
}

func (c *converter) linkTokens(n *html.Node) []inlineToken {
	inner := c.inlineTokens(childNodes(n))
	href, ok := getAttr(n, "href")
	if !ok || href == "" {
		return inner
	}
	lead, trail, core := trimSpaceTokens(inner)
	text := strings.ReplaceAll(joinInline(core), "  \n", " ")
	dest := href
	if title, ok := getAttr(n, "title"); ok && title != "" {
		dest += ` "` + strings.ReplaceAll(title, `"`, `\"`) + `"`
	}
	link := "[" + text + "](" + dest + ")"
	out := make([]inlineToken, 0, 3)
	if lead {
		out = append(out, spaceToken())
	}
	out = append(out, inlineToken{text: link})
	if trail {
		out = append(out, spaceToken())
	}
	return out
}

func imageToken(n *html.Node) []inlineToken {
	src, _ := getAttr(n, "src")
	alt, _ := getAttr(n, "alt")
	if src == "" {
		if alt != "" {
			return tokenizeText(alt)
		}
		return nil
	}
	alt = strings.ReplaceAll(alt, "\n", " ")
	return []inlineToken{{text: "![" + alt + "](" + src + ")"}}
}
