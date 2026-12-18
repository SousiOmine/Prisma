// Package memocheck inspects Prisma memo HTML files and reports problems that
// would keep the editor from rendering them safely or completely.
package memocheck

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	xhtml "golang.org/x/net/html"

	"github.com/SousiOmine/Prisma/internal/uuidv7"
)

const (
	severityError   = "error"
	severityWarning = "warning"
)

// staleTolerance is how much newer than prisma:updated a file's mtime may be
// before the file counts as directly edited.
const staleTolerance = 2 * time.Second

// Issue is one problem found in a memo file.
type Issue struct {
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Message  string `json:"message"`
}

// Report is the result of checking one memo file.
type Report struct {
	Valid    bool    `json:"valid"`
	Errors   []Issue `json:"errors,omitempty"`
	Warnings []Issue `json:"warnings,omitempty"`
}

// allowedTags are the elements the Tiptap editor understands: StarterKit,
// TaskList/TaskItem, TableKit and Image.
var allowedTags = map[string]bool{
	"html": true, "head": true, "meta": true, "title": true, "body": true,
	"p": true, "h1": true, "h2": true, "h3": true,
	"strong": true, "b": true, "em": true, "i": true,
	"s": true, "strike": true, "del": true, "u": true,
	"code": true, "pre": true, "blockquote": true,
	"ul": true, "ol": true, "li": true, "a": true, "img": true,
	"hr": true, "br": true,
	"table": true, "tbody": true, "thead": true, "tfoot": true,
	"tr": true, "th": true, "td": true, "colgroup": true, "col": true,
	"div": true, "span": true, "label": true, "input": true,
}

// File checks the memo file at absPath and returns the issues it finds.
func File(absPath string) Report {
	c := &checker{
		dir:          filepath.Dir(absPath),
		reportedTags: map[string]bool{},
	}
	data, err := os.ReadFile(absPath)
	if err != nil {
		c.errorf("read_failed", "メモファイルを読めません: %v", err)
		return c.report()
	}
	if info, err := os.Stat(absPath); err == nil {
		c.mtime = info.ModTime()
	}
	root, err := xhtml.Parse(bytes.NewReader(data))
	if err != nil {
		c.errorf("parse_failed", "HTML を解析できません: %v", err)
		return c.report()
	}
	c.walk(root)
	c.finish()
	return c.report()
}

type checker struct {
	dir   string
	mtime time.Time

	errors   []Issue
	warnings []Issue

	reportedTags map[string]bool

	idSeen      bool
	createdSeen bool
	updatedSeen bool
	titleSeen   bool

	updatedAt    time.Time
	updatedValid bool
}

func (c *checker) errorf(code, format string, args ...any) {
	c.errors = append(c.errors, Issue{
		Severity: severityError,
		Code:     code,
		Message:  fmt.Sprintf(format, args...),
	})
}

func (c *checker) warnf(code, format string, args ...any) {
	c.warnings = append(c.warnings, Issue{
		Severity: severityWarning,
		Code:     code,
		Message:  fmt.Sprintf(format, args...),
	})
}

func (c *checker) report() Report {
	return Report{
		Valid:    len(c.errors) == 0,
		Errors:   c.errors,
		Warnings: c.warnings,
	}
}

func (c *checker) walk(n *xhtml.Node) {
	if n.Type == xhtml.ElementNode {
		c.element(n)
	}
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		c.walk(child)
	}
}

func (c *checker) element(n *xhtml.Node) {
	tag := strings.ToLower(n.Data)
	if !allowedTags[tag] && !c.reportedTags[tag] {
		c.reportedTags[tag] = true
		c.errorf("unsupported_tag", "エディタが扱えないタグです: <%s>", tag)
	}
	for _, attr := range n.Attr {
		c.attribute(tag, attr)
	}
	switch tag {
	case "meta":
		c.meta(n)
	case "title":
		c.title(n)
	case "img":
		c.image(n)
	}
}

func (c *checker) attribute(tag string, attr xhtml.Attribute) {
	key := strings.ToLower(attr.Key)
	if strings.HasPrefix(key, "on") {
		c.errorf("unsafe_attribute", "<%s> に安全でない属性があります: %s", tag, key)
		return
	}
	if key == "href" || key == "src" {
		if unsafeURL(attr.Val) {
			c.errorf("unsafe_url", "<%s> の %s に安全でない URL が指定されています", tag, key)
		}
	}
}

func (c *checker) meta(n *xhtml.Node) {
	name, _ := attrValue(n, "name")
	switch strings.TrimSpace(name) {
	case "prisma:id":
		if c.idSeen {
			return
		}
		c.idSeen = true
		content, _ := attrValue(n, "content")
		content = strings.TrimSpace(content)
		switch {
		case content == "":
			c.errorf("not_memo", "prisma:id を持つ Prisma のメモではありません")
		case !uuidv7.Valid(content):
			c.errorf("invalid_id", "prisma:id が UUID として不正です: %s", content)
		}
	case "prisma:created":
		if c.createdSeen {
			return
		}
		c.createdSeen = true
		content, _ := attrValue(n, "content")
		content = strings.TrimSpace(content)
		if content == "" {
			c.errorf("missing_created", "prisma:created がありません")
			return
		}
		if _, err := time.Parse(time.RFC3339, content); err != nil {
			c.errorf("invalid_created", "prisma:created の日時を解釈できません: %s", content)
		}
	case "prisma:updated":
		if c.updatedSeen {
			return
		}
		c.updatedSeen = true
		content, _ := attrValue(n, "content")
		content = strings.TrimSpace(content)
		if content == "" {
			c.errorf("missing_updated", "prisma:updated がありません")
			return
		}
		t, err := time.Parse(time.RFC3339, content)
		if err != nil {
			c.errorf("invalid_updated", "prisma:updated の日時を解釈できません: %s", content)
			return
		}
		c.updatedAt = t
		c.updatedValid = true
	}
}

func (c *checker) title(n *xhtml.Node) {
	if c.titleSeen {
		return
	}
	c.titleSeen = true
	if strings.TrimSpace(nodeText(n)) == "" {
		c.warnf("empty_title", "タイトルが空です")
	}
}

func (c *checker) image(n *xhtml.Node) {
	src, ok := attrValue(n, "src")
	if !ok || strings.TrimSpace(src) == "" {
		c.errorf("missing_image_src", "画像の src が空です")
		return
	}
	// Unsafe schemes were already reported by the attribute check.
	if unsafeURL(src) || skipsExistenceCheck(src) {
		return
	}
	if !c.attachmentExists(src) {
		c.errorf("missing_attachment", "添付ファイルが見つかりません: %s", src)
	}
}

func (c *checker) attachmentExists(src string) bool {
	p := strings.TrimSpace(src)
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	if unescaped, err := url.PathUnescape(p); err == nil {
		p = unescaped
	}
	if p == "" {
		return false
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(c.dir, filepath.FromSlash(p))
	}
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func (c *checker) finish() {
	if !c.idSeen {
		c.errorf("not_memo", "prisma:id を持つ Prisma のメモではありません")
	}
	if !c.createdSeen {
		c.errorf("missing_created", "prisma:created がありません")
	}
	if !c.updatedSeen {
		c.errorf("missing_updated", "prisma:updated がありません")
	}
	if !c.titleSeen {
		c.warnf("empty_title", "タイトルが空です")
	}
	if c.updatedValid && !c.mtime.IsZero() && c.mtime.Sub(c.updatedAt) >= staleTolerance {
		c.warnf("stale_updated", "ファイルの最終更新が prisma:updated より新しいです。HTML を直接編集したあとは prisma memo touch を実行してください")
	}
}

// unsafeURL reports whether v uses a script URL scheme. Leading spaces and
// control characters are ignored, the way browsers treat them.
func unsafeURL(v string) bool {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(v)) {
		if r <= 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
	}
	s := b.String()
	return strings.HasPrefix(s, "javascript:") || strings.HasPrefix(s, "vbscript:")
}

// skipsExistenceCheck reports whether an image src points outside the local
// memo folder, so there is no attachment file to look for.
func skipsExistenceCheck(src string) bool {
	s := strings.ToLower(strings.TrimSpace(src))
	return strings.HasPrefix(s, "http://") ||
		strings.HasPrefix(s, "https://") ||
		strings.HasPrefix(s, "data:") ||
		strings.HasPrefix(s, "//")
}

func attrValue(n *xhtml.Node, name string) (string, bool) {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, name) {
			return a.Val, true
		}
	}
	return "", false
}

func nodeText(n *xhtml.Node) string {
	var b strings.Builder
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.TextNode {
			b.WriteString(n.Data)
			return
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(n)
	return b.String()
}
