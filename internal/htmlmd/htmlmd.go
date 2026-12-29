// Package htmlmd converts the HTML stored in a Prisma memo body to Markdown
// for reading.
//
// The input is the inner HTML of a memo's <body>, as emitted by Tiptap with
// StarterKit, TaskList/TaskItem, TableKit and Image. The output separates
// blocks with one blank line, trims surrounding whitespace and has no trailing
// newline.
package htmlmd

import (
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// FromHTML converts a memo body HTML fragment to Markdown.
func FromHTML(fragment string) string {
	if isBlank(fragment) {
		return ""
	}
	nodes, err := html.ParseFragment(strings.NewReader(fragment), &html.Node{
		Type:     html.ElementNode,
		Data:     "body",
		DataAtom: atom.Body,
	})
	if err != nil {
		return ""
	}
	c := &converter{}
	blocks := c.flow(nodes)
	parts := make([]string, 0, len(blocks))
	for _, b := range blocks {
		text := trimHTMLSpace(b.text)
		if text != "" {
			parts = append(parts, text)
		}
	}
	return trimHTMLSpace(strings.Join(parts, "\n\n"))
}

type blockKind int

const (
	kindParagraph blockKind = iota
	kindHeading
	kindList
	kindQuote
	kindCode
	kindTable
	kindRule
)

type block struct {
	text string
	kind blockKind
}

type converter struct{}

// inlineTags are the elements that stay part of an inline run at block level.
// Any other element is treated as a block container whose children are
// rendered as blocks.
var inlineTags = map[string]bool{
	"a": true, "abbr": true, "b": true, "bdi": true, "bdo": true,
	"big": true, "br": true, "button": true, "cite": true, "code": true,
	"data": true, "del": true, "dfn": true, "em": true, "font": true,
	"i": true, "img": true, "input": true, "ins": true, "kbd": true,
	"label": true, "mark": true, "q": true, "s": true, "samp": true,
	"small": true, "span": true, "strike": true, "strong": true,
	"sub": true, "sup": true, "time": true, "tt": true, "u": true,
	"var": true, "wbr": true,
}

func isInlineTag(tag string) bool {
	return inlineTags[tag]
}

// flow renders a sequence of nodes in block context. Consecutive inline nodes
// and text are collected into a paragraph block.
func (c *converter) flow(nodes []*html.Node) []block {
	var blocks []block
	var inlineNodes []*html.Node

	flush := func() {
		if len(inlineNodes) == 0 {
			return
		}
		tokens := c.inlineTokens(inlineNodes)
		inlineNodes = nil
		text := trimHTMLSpace(joinInline(tokens))
		if text == "" {
			return
		}
		blocks = append(blocks, block{text: text, kind: kindParagraph})
	}

	for _, n := range nodes {
		switch n.Type {
		case html.TextNode:
			if isBlank(n.Data) {
				if len(inlineNodes) > 0 {
					inlineNodes = append(inlineNodes, n)
				}
				continue
			}
			inlineNodes = append(inlineNodes, n)
		case html.ElementNode:
			if n.Data == "script" || n.Data == "style" {
				continue
			}
			if isInlineTag(n.Data) {
				inlineNodes = append(inlineNodes, n)
				continue
			}
			flush()
			blocks = append(blocks, c.block(n)...)
		}
	}
	flush()
	return blocks
}

func (c *converter) block(n *html.Node) []block {
	switch n.Data {
	case "p":
		text := trimHTMLSpace(joinInline(c.inlineTokens(childNodes(n))))
		if text == "" {
			return nil
		}
		return []block{{text: text, kind: kindParagraph}}
	case "h1", "h2", "h3", "h4", "h5", "h6":
		text := joinInline(c.inlineTokens(childNodes(n)))
		text = strings.ReplaceAll(text, "  \n", " ")
		text = trimHTMLSpace(text)
		if text == "" {
			return nil
		}
		level := int(n.Data[1] - '0')
		return []block{{text: strings.Repeat("#", level) + " " + text, kind: kindHeading}}
	case "hr":
		return []block{{text: "---", kind: kindRule}}
	case "pre":
		return []block{{text: renderCodeBlock(n), kind: kindCode}}
	case "blockquote":
		return c.blockquote(n)
	case "ul", "ol":
		return c.list(n)
	case "table":
		return c.table(n)
	default:
		// Div wrappers, container elements and unknown tags render their
		// children in the current flow.
		return c.flow(childNodes(n))
	}
}

func (c *converter) blockquote(n *html.Node) []block {
	children := c.flow(childNodes(n))
	if len(children) == 0 {
		return nil
	}
	parts := make([]string, len(children))
	for i, b := range children {
		parts[i] = b.text
	}
	lines := strings.Split(strings.Join(parts, "\n\n"), "\n")
	for i, line := range lines {
		if line == "" {
			lines[i] = ">"
		} else {
			lines[i] = "> " + line
		}
	}
	return []block{{text: strings.Join(lines, "\n"), kind: kindQuote}}
}

func (c *converter) list(n *html.Node) []block {
	ordered := n.Data == "ol"
	start := 1
	if ordered {
		if v, ok := getAttr(n, "start"); ok {
			if parsed, err := strconv.Atoi(trimHTMLSpace(v)); err == nil {
				start = parsed
			}
		}
	}
	taskList := false
	if v, ok := getAttr(n, "data-type"); ok && v == "taskList" {
		taskList = true
	}

	var items []string
	num := start
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode || child.Data != "li" {
			continue
		}
		task := taskList || isTaskItem(child)
		marker := "- "
		switch {
		case task:
			if taskChecked(child) {
				marker = "- [x] "
			} else {
				marker = "- [ ] "
			}
		case ordered:
			marker = strconv.Itoa(num) + ". "
			num++
		}
		blocks := c.flow(childNodes(child))
		items = append(items, formatListItem(marker, blocks))
	}
	if len(items) == 0 {
		return nil
	}
	return []block{{text: strings.Join(items, "\n"), kind: kindList}}
}

func isTaskItem(n *html.Node) bool {
	v, ok := getAttr(n, "data-type")
	return ok && v == "taskItem"
}

func taskChecked(li *html.Node) bool {
	if v, ok := getAttr(li, "data-checked"); ok {
		return attrTruthy(v)
	}
	if v, ok := getAttr(li, "checked"); ok {
		return attrTruthy(v)
	}
	if input := findCheckbox(li); input != nil {
		if v, ok := getAttr(input, "checked"); ok {
			return attrTruthy(v)
		}
	}
	return false
}

func attrTruthy(v string) bool {
	switch strings.ToLower(trimHTMLSpace(v)) {
	case "false", "0", "no", "off":
		return false
	default:
		return true
	}
}

// findCheckbox looks for the checkbox input of a task item without descending
// into nested lists.
func findCheckbox(n *html.Node) *html.Node {
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode {
			continue
		}
		switch child.Data {
		case "ul", "ol", "li":
			continue
		case "input":
			typ, _ := getAttr(child, "type")
			if typ == "" || strings.EqualFold(typ, "checkbox") {
				return child
			}
		}
		if found := findCheckbox(child); found != nil {
			return found
		}
	}
	return nil
}

func formatListItem(marker string, blocks []block) string {
	if len(blocks) == 0 {
		return trimRightHTMLSpace(marker)
	}
	content := joinItemBlocks(blocks)
	lines := strings.Split(content, "\n")
	var b strings.Builder
	if blocks[0].kind == kindParagraph {
		b.WriteString(marker)
		b.WriteString(lines[0])
		for _, line := range lines[1:] {
			b.WriteByte('\n')
			if line != "" {
				b.WriteString("  ")
				b.WriteString(line)
			}
		}
		return b.String()
	}
	b.WriteString(trimRightHTMLSpace(marker))
	for _, line := range lines {
		b.WriteByte('\n')
		if line != "" {
			b.WriteString("  ")
			b.WriteString(line)
		}
	}
	return b.String()
}

func joinItemBlocks(blocks []block) string {
	var b strings.Builder
	for i, blk := range blocks {
		if i > 0 {
			if blk.kind == kindList {
				b.WriteByte('\n')
			} else {
				b.WriteString("\n\n")
			}
		}
		b.WriteString(blk.text)
	}
	return b.String()
}
