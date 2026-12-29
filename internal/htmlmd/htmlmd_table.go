package htmlmd

import (
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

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
