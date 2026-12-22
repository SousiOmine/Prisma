package memocheck

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const (
	testID      = "019b0000-0000-7000-8000-000000000001"
	testCreated = "2026-12-18T00:00:00Z"
	testUpdated = "2026-12-18T00:00:00Z"
)

var testTime = time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)

const memoFormat = `<!doctype html><html lang="ja"><head><meta charset="utf-8"><title>テスト</title><meta name="prisma:id" content="` + testID + `"><meta name="prisma:created" content="` + testCreated + `"><meta name="prisma:updated" content="` + testUpdated + `"></head><body>%s</body></html>`

func memoHTML(body string) string {
	return fmt.Sprintf(memoFormat, body)
}

// writeMemo writes html to name under dir and sets its mtime.
func writeMemo(t *testing.T, dir, name, html string, mtime time.Time) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	return p
}

// checkHTML writes html as a memo whose mtime matches prisma:updated and
// checks it.
func checkHTML(t *testing.T, html string) Report {
	t.Helper()
	p := writeMemo(t, t.TempDir(), testID+".html", html, testTime)
	return File(p)
}

func issueCodes(issues []Issue) []string {
	out := make([]string, len(issues))
	for i, is := range issues {
		out[i] = is.Code
	}
	return out
}

func mustIssue(t *testing.T, issues []Issue, code string) Issue {
	t.Helper()
	for _, is := range issues {
		if is.Code == code {
			return is
		}
	}
	t.Fatalf("issue with code %q not found in %+v", code, issues)
	return Issue{}
}

// checkReport asserts the invariants every Report must satisfy.
func checkReport(t *testing.T, r Report) {
	t.Helper()
	if r.Valid != (len(r.Errors) == 0) {
		t.Errorf("Valid = %v but len(Errors) = %d", r.Valid, len(r.Errors))
	}
	for _, is := range r.Errors {
		if is.Severity != "error" {
			t.Errorf("error issue has severity %q: %+v", is.Severity, is)
		}
		if is.Code == "" || is.Message == "" {
			t.Errorf("error issue missing code or message: %+v", is)
		}
	}
	for _, is := range r.Warnings {
		if is.Severity != "warning" {
			t.Errorf("warning issue has severity %q: %+v", is.Severity, is)
		}
		if is.Code == "" || is.Message == "" {
			t.Errorf("warning issue missing code or message: %+v", is)
		}
	}
}

func TestFileIndentedParagraphIsValid(t *testing.T) {
	r := checkHTML(t, memoHTML("<p data-indent=\"2\">字下げ</p><h2 data-indent=\"1\">見出し</h2>"))
	checkReport(t, r)
	if !r.Valid {
		t.Fatalf("Valid = false, errors = %+v", r.Errors)
	}
}

func TestFileValidMemo(t *testing.T) {
	r := checkHTML(t, memoHTML("<p>本文</p>"))
	checkReport(t, r)
	if !r.Valid {
		t.Fatalf("Valid = false, errors = %+v", r.Errors)
	}
	if r.Errors != nil || r.Warnings != nil {
		t.Fatalf("Errors/Warnings = %+v / %+v, want nil", r.Errors, r.Warnings)
	}
}

func TestFileReadFailed(t *testing.T) {
	r := File(filepath.Join(t.TempDir(), "does-not-exist.html"))
	checkReport(t, r)
	if r.Valid {
		t.Fatal("Valid = true for an unreadable file")
	}
	if got := issueCodes(r.Errors); !reflect.DeepEqual(got, []string{"read_failed"}) {
		t.Fatalf("error codes = %v, want [read_failed]", got)
	}
}

func TestFileMetaErrors(t *testing.T) {
	valid := memoHTML("<p>本文</p>")
	tests := []struct {
		name     string
		html     string
		wantCode []string
	}{
		{
			name:     "missing id",
			html:     strings.Replace(valid, `<meta name="prisma:id" content="`+testID+`">`, "", 1),
			wantCode: []string{"not_memo"},
		},
		{
			name:     "empty id",
			html:     strings.Replace(valid, `<meta name="prisma:id" content="`+testID+`">`, `<meta name="prisma:id" content="">`, 1),
			wantCode: []string{"not_memo"},
		},
		{
			name:     "invalid id",
			html:     strings.Replace(valid, `content="`+testID+`"`, `content="not-a-uuid"`, 1),
			wantCode: []string{"invalid_id"},
		},
		{
			name:     "missing created",
			html:     strings.Replace(valid, `<meta name="prisma:created" content="`+testCreated+`">`, "", 1),
			wantCode: []string{"missing_created"},
		},
		{
			name:     "invalid created",
			html:     strings.Replace(valid, `<meta name="prisma:created" content="`+testCreated+`">`, `<meta name="prisma:created" content="2026-12-18">`, 1),
			wantCode: []string{"invalid_created"},
		},
		{
			name:     "missing updated",
			html:     strings.Replace(valid, `<meta name="prisma:updated" content="`+testUpdated+`">`, "", 1),
			wantCode: []string{"missing_updated"},
		},
		{
			name:     "invalid updated",
			html:     strings.Replace(valid, `<meta name="prisma:updated" content="`+testUpdated+`">`, `<meta name="prisma:updated" content="yesterday">`, 1),
			wantCode: []string{"invalid_updated"},
		},
		{
			name: "missing created and updated",
			html: strings.Replace(
				strings.Replace(valid, `<meta name="prisma:created" content="`+testCreated+`">`, "", 1),
				`<meta name="prisma:updated" content="`+testUpdated+`">`, "", 1),
			wantCode: []string{"missing_created", "missing_updated"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := checkHTML(t, tt.html)
			checkReport(t, r)
			if r.Valid {
				t.Fatalf("Valid = true, errors = %+v", r.Errors)
			}
			if got := issueCodes(r.Errors); !reflect.DeepEqual(got, tt.wantCode) {
				t.Fatalf("error codes = %v, want %v", got, tt.wantCode)
			}
			if r.Warnings != nil {
				t.Fatalf("warnings = %+v, want nil", r.Warnings)
			}
		})
	}
}

func TestFileNonMemoHTML(t *testing.T) {
	r := checkHTML(t, `<!doctype html><html><head><title>普通のページ</title></head><body><p>hi</p></body></html>`)
	checkReport(t, r)
	if r.Valid {
		t.Fatal("Valid = true for plain HTML")
	}
	want := []string{"not_memo", "missing_created", "missing_updated"}
	if got := issueCodes(r.Errors); !reflect.DeepEqual(got, want) {
		t.Fatalf("error codes = %v, want %v", got, want)
	}
}

func TestFileEmptyTitle(t *testing.T) {
	tests := []struct {
		name string
		html string
	}{
		{name: "empty title", html: strings.Replace(memoHTML("<p>本文</p>"), "<title>テスト</title>", "<title></title>", 1)},
		{name: "whitespace title", html: strings.Replace(memoHTML("<p>本文</p>"), "<title>テスト</title>", "<title>  \n </title>", 1)},
		{name: "missing title", html: strings.Replace(memoHTML("<p>本文</p>"), "<title>テスト</title>", "", 1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := checkHTML(t, tt.html)
			checkReport(t, r)
			if !r.Valid {
				t.Fatalf("Valid = false, errors = %+v", r.Errors)
			}
			if r.Errors != nil {
				t.Fatalf("Errors = %+v, want nil", r.Errors)
			}
			is := mustIssue(t, r.Warnings, "empty_title")
			if is.Message != "タイトルが空です" {
				t.Fatalf("message = %q", is.Message)
			}
			if len(r.Warnings) != 1 {
				t.Fatalf("warnings = %+v, want 1", r.Warnings)
			}
		})
	}
}

func TestFileUnsupportedTags(t *testing.T) {
	body := `<p>本文</p><script>alert(1)</script><h4>見出し</h4><mark>印</mark><script>alert(2)</script>`
	r := checkHTML(t, memoHTML(body))
	checkReport(t, r)
	if r.Valid {
		t.Fatal("Valid = true with unsupported tags")
	}
	want := []string{"unsupported_tag", "unsupported_tag", "unsupported_tag"}
	if got := issueCodes(r.Errors); !reflect.DeepEqual(got, want) {
		t.Fatalf("error codes = %v, want %v", got, want)
	}
	// Each unsupported tag name is reported once, in document order, with the
	// tag name in the message.
	for i, tag := range []string{"script", "h4", "mark"} {
		if !strings.Contains(r.Errors[i].Message, tag) {
			t.Errorf("error %d message %q does not mention %q", i, r.Errors[i].Message, tag)
		}
	}
}

func TestFileUnsafeMarkup(t *testing.T) {
	body := `<p onclick="steal()">本文</p>` +
		`<a href="javascript:alert(1)">リンク</a>` +
		`<a href="  JaVaScRiPt:alert(2)">リンク</a>` +
		`<img src="vbscript:msgbox(1)" alt="x">`
	r := checkHTML(t, memoHTML(body))
	checkReport(t, r)
	if r.Valid {
		t.Fatal("Valid = true with unsafe markup")
	}
	want := []string{"unsafe_attribute", "unsafe_url", "unsafe_url", "unsafe_url"}
	if got := issueCodes(r.Errors); !reflect.DeepEqual(got, want) {
		t.Fatalf("error codes = %v, want %v", got, want)
	}
}

func TestFileImageSrc(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		wantCode []string
	}{
		{
			name:     "empty src",
			body:     `<p><img src="" alt="a"></p>`,
			wantCode: []string{"missing_image_src"},
		},
		{
			name:     "missing src",
			body:     `<p><img alt="a"></p>`,
			wantCode: []string{"missing_image_src"},
		},
		{
			name:     "missing attachment",
			body:     `<p><img src="../.prisma/attachments/nope.png" alt="a"></p>`,
			wantCode: []string{"missing_attachment"},
		},
		{
			name: "external images",
			body: `<p><img src="https://example.com/a.png" alt="a"></p>` +
				`<p><img src="http://example.com/b.png" alt="b"></p>` +
				`<p><img src="data:image/png;base64,AAAA" alt="c"></p>` +
				`<p><img src="//example.com/d.png" alt="d"></p>`,
			wantCode: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var p string
			if tt.name == "missing attachment" {
				// Put the memo in a notebook so the relative path climbs out
				// of it, like a memo inside a notebook.
				dir := t.TempDir()
				p = writeMemo(t, filepath.Join(dir, "Notebook"), testID+".html", memoHTML(tt.body), testTime)
			} else {
				p = writeMemo(t, t.TempDir(), testID+".html", memoHTML(tt.body), testTime)
			}
			r := File(p)
			checkReport(t, r)
			want := tt.wantCode
			if want == nil {
				want = []string{}
			}
			if got := issueCodes(r.Errors); !reflect.DeepEqual(got, want) {
				t.Fatalf("error codes = %v, want %v", got, want)
			}
			if len(tt.wantCode) == 0 && (r.Errors != nil || r.Warnings != nil) {
				t.Fatalf("Errors/Warnings = %+v / %+v, want nil", r.Errors, r.Warnings)
			}
			if tt.name == "missing attachment" {
				is := mustIssue(t, r.Errors, "missing_attachment")
				if !strings.Contains(is.Message, "../.prisma/attachments/nope.png") {
					t.Fatalf("message %q does not contain src", is.Message)
				}
			}
		})
	}
}

func TestFileAttachmentExists(t *testing.T) {
	dir := t.TempDir()
	attDir := filepath.Join(dir, ".prisma", "attachments")
	if err := os.MkdirAll(attDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"abc.png", "my photo.png"} {
		if err := os.WriteFile(filepath.Join(attDir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	body := `<p><img src="../.prisma/attachments/abc.png" alt="a"></p>` +
		`<p><img src="../.prisma/attachments/my%20photo.png?size=large#top" alt="b"></p>`
	p := writeMemo(t, filepath.Join(dir, "Notebook"), testID+".html", memoHTML(body), testTime)
	r := File(p)
	checkReport(t, r)
	if !r.Valid || r.Errors != nil || r.Warnings != nil {
		t.Fatalf("Report = %+v, want clean", r)
	}
}

func TestFileAllowedEditorMarkup(t *testing.T) {
	body := `<h1>見出し1</h1><h2>見出し2</h2><h3>見出し3</h3>` +
		`<p><strong>太字</strong><b>太字</b><em>斜体</em><i>斜体</i>` +
		`<s>取消</s><strike>取消</strike><del>削除</del><u>下線</u>` +
		`<code>コード</code><a href="https://example.com">リンク</a></p>` +
		`<blockquote><p>引用</p></blockquote>` +
		`<pre><code>pre</code></pre><hr><br>` +
		`<ol><li><p>一</p></li><li><p>二</p></li></ol>` +
		`<ul data-type="taskList">` +
		`<li data-type="taskItem" data-checked="true"><label><input type="checkbox" checked="checked"><span></span></label><div><p>済み</p></div></li>` +
		`<li data-type="taskItem" data-checked="false"><label><input type="checkbox"><span></span></label><div><p>未完了</p></div></li>` +
		`</ul>` +
		`<table><colgroup><col><col></colgroup><tbody>` +
		`<tr><th colspan="1" rowspan="1"><p>見出し</p></th><th colspan="1" rowspan="1"><p>値</p></th></tr>` +
		`<tr><td colspan="1" rowspan="1"><p>一</p></td><td colspan="1" rowspan="1"><p>二</p></td></tr>` +
		`</tbody></table>` +
		`<div><span>ブロック</span></div>`
	r := checkHTML(t, memoHTML(body))
	checkReport(t, r)
	if !r.Valid || r.Errors != nil || r.Warnings != nil {
		t.Fatalf("Report = %+v, want clean", r)
	}
}

func TestFileStaleUpdated(t *testing.T) {
	dir := t.TempDir()
	p := writeMemo(t, dir, testID+".html", memoHTML("<p>本文</p>"), testTime.Add(10*time.Second))
	r := File(p)
	checkReport(t, r)
	if !r.Valid {
		t.Fatalf("Valid = false, errors = %+v", r.Errors)
	}
	if r.Errors != nil {
		t.Fatalf("Errors = %+v, want nil", r.Errors)
	}
	want := "ファイルの最終更新が prisma:updated より新しいです。HTML を直接編集したあとは prisma memo touch を実行してください"
	is := mustIssue(t, r.Warnings, "stale_updated")
	if is.Message != want {
		t.Fatalf("message = %q, want %q", is.Message, want)
	}
	if len(r.Warnings) != 1 {
		t.Fatalf("warnings = %+v, want 1", r.Warnings)
	}
}

func TestFileStaleUpdatedTolerance(t *testing.T) {
	fresh := []time.Duration{-time.Minute, 0, time.Second, 1500 * time.Millisecond}
	for _, offset := range fresh {
		dir := t.TempDir()
		p := writeMemo(t, dir, testID+".html", memoHTML("<p>本文</p>"), testTime.Add(offset))
		r := File(p)
		checkReport(t, r)
		if len(r.Warnings) != 0 {
			t.Errorf("offset %v: warnings = %+v, want none", offset, r.Warnings)
		}
	}

	dir := t.TempDir()
	p := writeMemo(t, dir, testID+".html", memoHTML("<p>本文</p>"), testTime.Add(2*time.Second))
	r := File(p)
	checkReport(t, r)
	mustIssue(t, r.Warnings, "stale_updated")
}

func TestFileStaleSkippedWhenUpdatedInvalid(t *testing.T) {
	html := strings.Replace(memoHTML("<p>本文</p>"), `<meta name="prisma:updated" content="`+testUpdated+`">`, `<meta name="prisma:updated" content="bad">`, 1)
	dir := t.TempDir()
	p := writeMemo(t, dir, testID+".html", html, testTime.Add(time.Hour))
	r := File(p)
	checkReport(t, r)
	if got := issueCodes(r.Errors); !reflect.DeepEqual(got, []string{"invalid_updated"}) {
		t.Fatalf("error codes = %v, want [invalid_updated]", got)
	}
	if r.Warnings != nil {
		t.Fatalf("warnings = %+v, want nil", r.Warnings)
	}
}

func TestFileIssueOrder(t *testing.T) {
	body := `<h4>見出し</h4>` +
		`<p onclick="x()">本文</p>` +
		`<img src=".prisma/attachments/none.png" alt="a">` +
		`<script>1</script>` +
		`<h4>二つ目</h4>`
	r := checkHTML(t, memoHTML(body))
	checkReport(t, r)
	want := []string{"unsupported_tag", "unsafe_attribute", "missing_attachment", "unsupported_tag"}
	if got := issueCodes(r.Errors); !reflect.DeepEqual(got, want) {
		t.Fatalf("error codes = %v, want %v", got, want)
	}
	if !strings.Contains(r.Errors[0].Message, "h4") {
		t.Fatalf("first message = %q, want h4", r.Errors[0].Message)
	}
	if !strings.Contains(r.Errors[3].Message, "script") {
		t.Fatalf("fourth message = %q, want script", r.Errors[3].Message)
	}
}

func TestReportJSON(t *testing.T) {
	clean := checkHTML(t, memoHTML("<p>本文</p>"))
	data, err := json.Marshal(clean)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"valid":true}` {
		t.Fatalf("clean report JSON = %s", data)
	}

	broken := checkHTML(t, memoHTML(`<p onclick="x()">本文</p>`))
	data, err = json.Marshal(broken)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["valid"] != false {
		t.Fatalf("valid = %v, want false", decoded["valid"])
	}
	errs, ok := decoded["errors"].([]any)
	if !ok || len(errs) != 1 {
		t.Fatalf("errors = %#v", decoded["errors"])
	}
	first := errs[0].(map[string]any)
	if first["severity"] != "error" || first["code"] != "unsafe_attribute" || first["message"] == "" {
		t.Fatalf("error JSON = %#v", first)
	}
	if _, ok := decoded["warnings"]; ok {
		t.Fatalf("warnings should be omitted when empty: %s", data)
	}
}
