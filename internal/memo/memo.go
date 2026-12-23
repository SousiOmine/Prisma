// Package memo reads and writes Prisma's memo file format.
//
// A memo is one HTML file. The head carries the title and Prisma metadata;
// the body holds the rich text HTML produced by the editor.
//
//	<!doctype html>
//	<html lang="ja">
//	<head>
//	<meta charset="utf-8">
//	<title>メモのタイトル</title>
//	<meta name="prisma:id" content="019b…">
//	<meta name="prisma:created" content="2026-12-16T12:00:00Z">
//	<meta name="prisma:updated" content="2026-12-16T12:00:00Z">
//	<meta name="prisma:tag" content="仕事">
//	<meta name="prisma:source" content="https://example.com/page">
//	</head>
//	<body><p>本文</p></body>
//	</html>
//
// The body HTML is kept verbatim so editing and syncing does not rewrite it.
package memo

import (
	"bytes"
	"errors"
	"html"
	"slices"
	"strings"
	"time"

	xhtml "golang.org/x/net/html"
)

// Metadata keys stored in <meta name="…">.
const (
	MetaID          = "prisma:id"
	MetaCreated     = "prisma:created"
	MetaUpdated     = "prisma:updated"
	MetaTag         = "prisma:tag"
	MetaSource      = "prisma:source"
	MetaTrashedFrom = "prisma:trashed-from"
)

// ErrNotMemo is returned by Decode when the HTML has no prisma:id meta tag.
var ErrNotMemo = errors.New("memo: not a Prisma memo (missing prisma:id)")

// Document is the in-memory form of one memo file.
type Document struct {
	ID          string
	Title       string
	Tags        []string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	TrashedFrom string
	// SourceURL is the page a web clip was taken from. It stays with the
	// memo so later features can find clips of the same URL.
	SourceURL string

	// BodyHTML is the inner HTML of <body>, without leading or trailing
	// whitespace.
	BodyHTML string
}

// New returns an empty document with a fresh timestamp.
func New(id string, now time.Time) *Document {
	now = now.UTC().Truncate(time.Second)
	return &Document{ID: id, CreatedAt: now, UpdatedAt: now}
}

// Decode parses a memo file. It returns ErrNotMemo when the file is ordinary
// HTML that Prisma did not write.
func Decode(data []byte) (*Document, error) {
	root, err := xhtml.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	doc := &Document{}
	var body *xhtml.Node
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode {
			switch n.Data {
			case "title":
				if n.FirstChild != nil {
					doc.Title = nodeText(n)
				}
			case "meta":
				name := attr(n, "name")
				content := attr(n, "content")
				switch name {
				case MetaID:
					doc.ID = content
				case MetaCreated:
					doc.CreatedAt = parseTime(content)
				case MetaUpdated:
					doc.UpdatedAt = parseTime(content)
				case MetaTag:
					// 同じタグが並んでいても1つとして読む。ファイルを直接編集した
					// ときに、一覧や件数が二重にならないようにするため。
					if content != "" && !slices.Contains(doc.Tags, content) {
						doc.Tags = append(doc.Tags, content)
					}
				case MetaTrashedFrom:
					doc.TrashedFrom = content
				case MetaSource:
					doc.SourceURL = content
				}
			case "body":
				body = n
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	if doc.ID == "" {
		return nil, ErrNotMemo
	}
	if body != nil {
		var buf bytes.Buffer
		for c := body.FirstChild; c != nil; c = c.NextSibling {
			if err := xhtml.Render(&buf, c); err != nil {
				return nil, err
			}
		}
		doc.BodyHTML = strings.TrimSpace(buf.String())
	}
	return doc, nil
}

// Encode renders a memo as a complete HTML document.
func Encode(d *Document) []byte {
	var b bytes.Buffer
	b.WriteString("<!doctype html>\n<html lang=\"ja\">\n<head>\n<meta charset=\"utf-8\">\n")
	b.WriteString("<title>")
	b.WriteString(html.EscapeString(d.Title))
	b.WriteString("</title>\n")
	writeMeta(&b, MetaID, d.ID)
	if !d.CreatedAt.IsZero() {
		writeMeta(&b, MetaCreated, FormatTime(d.CreatedAt))
	}
	if !d.UpdatedAt.IsZero() {
		writeMeta(&b, MetaUpdated, FormatTime(d.UpdatedAt))
	}
	for _, tag := range d.Tags {
		writeMeta(&b, MetaTag, tag)
	}
	if d.TrashedFrom != "" {
		writeMeta(&b, MetaTrashedFrom, d.TrashedFrom)
	}
	if d.SourceURL != "" {
		writeMeta(&b, MetaSource, d.SourceURL)
	}
	b.WriteString("</head>\n<body>")
	b.WriteString(strings.TrimSpace(d.BodyHTML))
	b.WriteString("</body>\n</html>\n")
	return b.Bytes()
}

func writeMeta(b *bytes.Buffer, name, content string) {
	b.WriteString(`<meta name="`)
	b.WriteString(name)
	b.WriteString(`" content="`)
	b.WriteString(html.EscapeString(content))
	b.WriteString(`">`)
	b.WriteByte('\n')
}

// FormatTime renders a timestamp the way memo files store it.
func FormatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func parseTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}
	}
	return t.UTC()
}

func attr(n *xhtml.Node, name string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, name) {
			return a.Val
		}
	}
	return ""
}

func nodeText(n *xhtml.Node) string {
	var b strings.Builder
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.TextNode {
			b.WriteString(n.Data)
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

// blockTags are elements whose boundaries become spaces in plain text.
var blockTags = map[string]bool{
	"address": true, "article": true, "aside": true, "blockquote": true, "br": true,
	"dd": true, "div": true, "dl": true, "dt": true, "figcaption": true, "figure": true,
	"footer": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"header": true, "hr": true, "li": true, "main": true, "nav": true, "ol": true,
	"p": true, "pre": true, "section": true, "table": true, "td": true, "th": true,
	"tr": true, "ul": true,
}

// PlainText extracts the searchable text of an HTML fragment. Block boundaries
// become single spaces and runs of whitespace collapse, so Japanese text
// without spaces stays intact.
func PlainText(fragment string) string {
	z := xhtml.NewTokenizer(strings.NewReader(fragment))
	var b strings.Builder
	skip := 0
	for {
		switch tt := z.Next(); tt {
		case xhtml.ErrorToken:
			return strings.Join(strings.Fields(b.String()), " ")
		case xhtml.TextToken:
			if skip == 0 {
				b.Write(z.Text())
			}
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			name, _ := z.TagName()
			tag := string(name)
			if tag == "script" || tag == "style" {
				skip++
			}
			if blockTags[tag] {
				b.WriteByte(' ')
			}
		case xhtml.EndTagToken:
			name, _ := z.TagName()
			tag := string(name)
			if tag == "script" || tag == "style" {
				if skip > 0 {
					skip--
				}
			}
			if blockTags[tag] {
				b.WriteByte(' ')
			}
		}
	}
}

// Snippet shortens plain text for a list row, breaking on a rune boundary.
func Snippet(text string, max int) string {
	runes := []rune(text)
	if max <= 0 || len(runes) <= max {
		return text
	}
	return strings.TrimSpace(string(runes[:max])) + "…"
}
