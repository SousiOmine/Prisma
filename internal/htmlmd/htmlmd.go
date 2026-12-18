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

func (c *converter) table(n *html.Node) []block {
	rows := tableRows(n)
	if len(rows) == 0 {
		return nil
	}
	if tableHasSpan(n) {
		var b strings.Builder
		if err := html.Render(&b, n); err != nil {
			return nil
		}
		return []block{{text: trimHTMLSpace(b.String()), kind: kindTable}}
	}

	rendered := make([][]string, len(rows))
	cols := 0
	for i, row := range rows {
		rendered[i] = make([]string, len(row))
		for j, cell := range row {
			rendered[i][j] = c.tableCell(cell)
		}
		if len(row) > cols {
			cols = len(row)
		}
	}
	if cols == 0 {
		return nil
	}
	pad := func(row []string) []string {
		for len(row) < cols {
			row = append(row, "")
		}
		return row
	}

	lines := make([]string, 0, len(rendered)+1)
	lines = append(lines, formatTableRow(pad(rendered[0])))
	sep := make([]string, cols)
	for i := range sep {
		sep[i] = "---"
	}
	lines = append(lines, formatTableRow(sep))
	for i := 1; i < len(rendered); i++ {
		lines = append(lines, formatTableRow(pad(rendered[i])))
	}
	return []block{{text: strings.Join(lines, "\n"), kind: kindTable}}
}

func formatTableRow(cells []string) string {
	return "| " + strings.Join(cells, " | ") + " |"
}

func (c *converter) tableCell(cell *html.Node) string {
	blocks := c.flow(childNodes(cell))
	parts := make([]string, 0, len(blocks))
	for _, b := range blocks {
		lines := strings.Split(b.text, "\n")
		for i, line := range lines {
			lines[i] = trimHTMLSpace(line)
		}
		part := strings.Join(lines, "<br>")
		if part != "" {
			parts = append(parts, part)
		}
	}
	return strings.ReplaceAll(strings.Join(parts, "<br>"), "|", `\|`)
}

func tableRows(table *html.Node) [][]*html.Node {
	var rows [][]*html.Node
	addRow := func(tr *html.Node) {
		var cells []*html.Node
		for ch := tr.FirstChild; ch != nil; ch = ch.NextSibling {
			if ch.Type == html.ElementNode && (ch.Data == "td" || ch.Data == "th") {
				cells = append(cells, ch)
			}
		}
		if len(cells) > 0 {
			rows = append(rows, cells)
		}
	}
	for ch := table.FirstChild; ch != nil; ch = ch.NextSibling {
		if ch.Type != html.ElementNode {
			continue
		}
		switch ch.Data {
		case "tr":
			addRow(ch)
		case "thead", "tbody", "tfoot":
			for tr := ch.FirstChild; tr != nil; tr = tr.NextSibling {
				if tr.Type == html.ElementNode && tr.Data == "tr" {
					addRow(tr)
				}
			}
		}
	}
	return rows
}

func tableHasSpan(table *html.Node) bool {
	var walk func(*html.Node) bool
	walk = func(n *html.Node) bool {
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			if ch.Type != html.ElementNode {
				continue
			}
			switch ch.Data {
			case "td", "th":
				if spanAtLeastTwo(ch, "colspan") || spanAtLeastTwo(ch, "rowspan") {
					return true
				}
			case "tr", "thead", "tbody", "tfoot":
				if walk(ch) {
					return true
				}
			}
		}
		return false
	}
	return walk(table)
}

func spanAtLeastTwo(n *html.Node, name string) bool {
	v, ok := getAttr(n, name)
	if !ok {
		return false
	}
	parsed, err := strconv.Atoi(trimHTMLSpace(v))
	return err == nil && parsed >= 2
}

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
