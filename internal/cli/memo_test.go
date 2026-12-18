package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMemoFlow(t *testing.T) {
	setupEnv(t)
	lib := createLibrary(t, "メモ")
	mustOK(t, runCLI(t, "notebook", "create", "--name", "仕事", "--json"))

	e := mustOK(t, runCLI(t, "memo", "create", "--title", "定例", "--notebook", "仕事", "--json"))
	var created memoData
	if err := json.Unmarshal(e.Data, &created); err != nil {
		t.Fatal(err)
	}
	wantPath := filepath.Join(lib.Path, "仕事", created.ID+".html")
	if created.Title != "定例" || created.NotebookPath != "仕事" || created.Path != wantPath {
		t.Fatalf("created = %+v", created)
	}
	if created.Tags == nil {
		t.Fatal("tags must be an empty array, not null")
	}
	raw, err := os.ReadFile(created.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "<title>定例</title>") || !strings.Contains(string(raw), "<body></body>") {
		t.Fatalf("new memo file = %s", raw)
	}

	// The assumed workflow: edit the body HTML directly in the file.
	body := "<h2>決定事項</h2><ul><li><p>やること</p></li></ul><p>連絡は<strong>今日</strong>まで</p>"
	edited := strings.Replace(string(raw), "<body></body>", "<body>"+body+"</body>", 1)
	if edited == string(raw) {
		t.Fatal("body placeholder not found")
	}
	if err := os.WriteFile(created.Path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	r := runCLI(t, "memo", "list", "--json")
	e = mustOK(t, r)
	var list []memoData
	if err := json.Unmarshal(e.Data, &list); err != nil || len(list) != 1 || list[0].ID != created.ID || list[0].Title != "定例" || list[0].Path != created.Path {
		t.Fatalf("list after direct edit = %+v, %v", list, err)
	}
	r = runCLI(t, "memo", "list")
	if r.code != 0 || !strings.Contains(r.out, "ID") || !strings.Contains(r.out, "定例") || !strings.Contains(r.out, "仕事") {
		t.Fatalf("list text: code=%d out=%q", r.code, r.out)
	}

	// Reading returns Markdown by default.
	e = mustOK(t, runCLI(t, "memo", "get", created.ID, "--json"))
	var got struct {
		ID         string   `json:"id"`
		Title      string   `json:"title"`
		Tags       []string `json:"tags"`
		Path       string   `json:"path"`
		BodyFormat string   `json:"bodyFormat"`
		Body       string   `json:"body"`
	}
	if err := json.Unmarshal(e.Data, &got); err != nil {
		t.Fatal(err)
	}
	if got.BodyFormat != "markdown" || !strings.Contains(got.Body, "## 決定事項") ||
		!strings.Contains(got.Body, "- やること") || !strings.Contains(got.Body, "**今日**") || got.Path != created.Path {
		t.Fatalf("memo get json = %+v", got)
	}
	r = runCLI(t, "memo", "get", "定例")
	if r.code != 0 || !strings.Contains(r.out, "定例") || !strings.Contains(r.out, "## 決定事項") || !strings.Contains(r.out, "---") {
		t.Fatalf("memo get text by title: code=%d out=%q err=%q", r.code, r.out, r.errOut)
	}
	e = mustOK(t, runCLI(t, "memo", "get", created.ID[:8], "--json"))
	if err := json.Unmarshal(e.Data, &got); err != nil || got.ID != created.ID {
		t.Fatalf("id prefix lookup = %+v, %v", got, err)
	}
	e = mustOK(t, runCLI(t, "memo", "get", created.ID, "--html", "--json"))
	if err := json.Unmarshal(e.Data, &got); err != nil || got.BodyFormat != "html" || !strings.Contains(got.Body, "<h2>決定事項</h2>") {
		t.Fatalf("memo get html = %+v, %v", got, err)
	}
	r = runCLI(t, "memo", "get", created.ID, "--raw")
	if r.code != 0 || r.out != edited {
		t.Fatalf("memo get raw: code=%d len out=%d len file=%d", r.code, len(r.out), len(edited))
	}
	if r = runCLI(t, "memo", "get", created.ID, "--raw", "--html"); r.code != 1 {
		t.Fatalf("--raw --html code = %d", r.code)
	}
	r = runCLI(t, "memo", "path", created.ID)
	if r.code != 0 || r.out != created.Path+"\n" {
		t.Fatalf("memo path = %q", r.out)
	}

	e = mustOK(t, runCLI(t, "memo", "search", "決定", "--json"))
	var hits []memoData
	if err := json.Unmarshal(e.Data, &hits); err != nil || len(hits) != 1 || hits[0].ID != created.ID {
		t.Fatalf("search = %+v, %v", hits, err)
	}
	r = runCLI(t, "memo", "search", "決定")
	if r.code != 0 || !strings.Contains(r.out, "SNIPPET") || !strings.Contains(r.out, "定例") {
		t.Fatalf("search text: code=%d out=%q", r.code, r.out)
	}

	// A newer mtime than prisma:updated is a warning, not a failure.
	future := time.Now().Add(30 * time.Second)
	if err := os.Chtimes(created.Path, future, future); err != nil {
		t.Fatal(err)
	}
	r = runCLI(t, "memo", "check", created.ID, "--json")
	e = mustOK(t, r)
	var report struct {
		Valid    bool `json:"valid"`
		Warnings []struct {
			Code string `json:"code"`
		} `json:"warnings"`
	}
	if err := json.Unmarshal(e.Data, &report); err != nil || !report.Valid || len(report.Warnings) != 1 || report.Warnings[0].Code != "stale_updated" {
		t.Fatalf("check report = %+v, %v", report, err)
	}
	r = runCLI(t, "memo", "check", created.ID)
	if r.code != 0 || !strings.Contains(r.out, "OK") || !strings.Contains(r.out, "warning:") {
		t.Fatalf("check text: code=%d out=%q err=%q", r.code, r.out, r.errOut)
	}

	now := time.Now()
	if err := os.Chtimes(created.Path, now, now); err != nil {
		t.Fatal(err)
	}
	e = mustOK(t, runCLI(t, "memo", "touch", created.ID, "--json"))
	var touched struct {
		ID        string `json:"id"`
		UpdatedAt string `json:"updatedAt"`
	}
	if err := json.Unmarshal(e.Data, &touched); err != nil || touched.ID != created.ID || touched.UpdatedAt == "" {
		t.Fatalf("touch = %+v, %v", touched, err)
	}
	e = mustOK(t, runCLI(t, "memo", "check", created.ID, "--json"))
	var afterReport = report
	afterReport.Warnings = nil
	if err := json.Unmarshal(e.Data, &afterReport); err != nil || !afterReport.Valid || len(afterReport.Warnings) != 0 {
		t.Fatalf("check after touch = %+v, %v", afterReport, err)
	}

	// Move and move back to the library root.
	mustOK(t, runCLI(t, "notebook", "create", "--name", "資料", "--json"))
	e = mustOK(t, runCLI(t, "memo", "move", created.ID, "--to", "資料", "--json"))
	var moved memoData
	if err := json.Unmarshal(e.Data, &moved); err != nil || moved.NotebookPath != "資料" || moved.Path != filepath.Join(lib.Path, "資料", created.ID+".html") {
		t.Fatalf("move = %+v, %v", moved, err)
	}
	if _, err := os.Stat(moved.Path); err != nil {
		t.Fatalf("moved file missing: %v", err)
	}
	e = mustOK(t, runCLI(t, "memo", "move", created.ID, "--unfiled", "--json"))
	var unfiled memoData
	if err := json.Unmarshal(e.Data, &unfiled); err != nil || unfiled.NotebookPath != "" || unfiled.Path != filepath.Join(lib.Path, created.ID+".html") {
		t.Fatalf("move unfiled = %+v, %v", unfiled, err)
	}
	if r = runCLI(t, "memo", "move", created.ID); r.code != 1 {
		t.Fatalf("move without target code = %d", r.code)
	}

	// Duplicate and trash.
	e = mustOK(t, runCLI(t, "memo", "duplicate", created.ID, "--json"))
	var dup memoData
	if err := json.Unmarshal(e.Data, &dup); err != nil || dup.ID == created.ID || dup.Title != "定例 のコピー" {
		t.Fatalf("duplicate = %+v, %v", dup, err)
	}
	if _, err := os.Stat(dup.Path); err != nil {
		t.Fatalf("duplicate file: %v", err)
	}
	e = mustOK(t, runCLI(t, "memo", "trash", dup.ID, "--json"))
	var trashed struct {
		ID      string `json:"id"`
		Trashed bool   `json:"trashed"`
	}
	if err := json.Unmarshal(e.Data, &trashed); err != nil || trashed.ID != dup.ID || !trashed.Trashed {
		t.Fatalf("trash = %+v, %v", trashed, err)
	}
	e = mustOK(t, runCLI(t, "memo", "list", "--json"))
	var after []memoData
	if err := json.Unmarshal(e.Data, &after); err != nil || len(after) != 1 || after[0].ID != created.ID {
		t.Fatalf("list after trash = %+v, %v", after, err)
	}

	// Ambiguous titles and missing selectors.
	mustOK(t, runCLI(t, "memo", "create", "--title", "重複", "--json"))
	mustOK(t, runCLI(t, "memo", "create", "--title", "重複", "--json"))
	r = runCLI(t, "memo", "get", "重複", "--json")
	if r.code != 2 {
		t.Fatalf("ambiguous memo code = %d out=%q", r.code, r.out)
	}
	e = decodeEnvelope(t, r.out)
	if e.Error.Code != "ambiguous" || len(e.Error.Candidates) != 2 {
		t.Fatalf("ambiguous memo envelope = %s", r.out)
	}
	r = runCLI(t, "memo", "get", "ないメモ", "--json")
	if r.code != 2 || decodeEnvelope(t, r.out).Error.Code != "not_found" {
		t.Fatalf("missing memo: code=%d out=%q", r.code, r.out)
	}
}

func TestMemoCheckReportsUnsupportedTag(t *testing.T) {
	setupEnv(t)
	createLibrary(t, "メモ")
	e := mustOK(t, runCLI(t, "memo", "create", "--title", "壊れたメモ", "--json"))
	var m memoData
	if err := json.Unmarshal(e.Data, &m); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(m.Path)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(raw), "<body></body>", "<body><script>alert(1)</script><p>本文</p></body>", 1)
	if err := os.WriteFile(m.Path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	r := runCLI(t, "memo", "check", m.ID, "--json")
	if r.code != 1 {
		t.Fatalf("check invalid code = %d out=%q", r.code, r.out)
	}
	e = decodeEnvelope(t, r.out)
	if e.OK || e.Error.Code != "invalid_memo" || len(e.Error.Issues) == 0 {
		t.Fatalf("check invalid envelope = %s", r.out)
	}
	found := false
	for _, is := range e.Error.Issues {
		if is.Code == "unsupported_tag" && is.Severity == "error" && strings.Contains(is.Message, "script") {
			found = true
		}
	}
	if !found {
		t.Fatalf("issues = %+v", e.Error.Issues)
	}
	r = runCLI(t, "memo", "check", m.ID)
	if r.code != 1 || !strings.Contains(r.errOut, "error:") {
		t.Fatalf("check invalid text: code=%d out=%q err=%q", r.code, r.out, r.errOut)
	}
}

func TestAttachAdd(t *testing.T) {
	setupEnv(t)
	lib := createLibrary(t, "メモ")
	mustOK(t, runCLI(t, "notebook", "create", "--name", "仕事", "--json"))
	e := mustOK(t, runCLI(t, "memo", "create", "--title", "画像つき", "--notebook", "仕事", "--json"))
	var m memoData
	if err := json.Unmarshal(e.Data, &m); err != nil {
		t.Fatal(err)
	}
	data := []byte("image bytes for attach test")
	sum := sha256.Sum256(data)
	wantName := hex.EncodeToString(sum[:]) + ".png"
	file := filepath.Join(t.TempDir(), "図.png")
	if err := os.WriteFile(file, data, 0o644); err != nil {
		t.Fatal(err)
	}
	r := runCLI(t, "attach", "add", m.ID, file, "--json")
	if r.code != 0 {
		t.Fatalf("attach code=%d out=%q err=%q", r.code, r.out, r.errOut)
	}
	e = decodeEnvelope(t, r.out)
	var att struct {
		Name string `json:"name"`
		Src  string `json:"src"`
		Path string `json:"path"`
	}
	if err := json.Unmarshal(e.Data, &att); err != nil || att.Name != wantName {
		t.Fatalf("attach = %+v, %v", att, err)
	}
	if att.Src != "../.prisma/attachments/"+wantName {
		t.Fatalf("attach src = %q", att.Src)
	}
	wantPath := filepath.Join(lib.Path, ".prisma", "attachments", wantName)
	if att.Path != wantPath {
		t.Fatalf("attach path = %q, want %q", att.Path, wantPath)
	}
	if b, err := os.ReadFile(att.Path); err != nil || string(b) != string(data) {
		t.Fatalf("stored attachment = %q, %v", b, err)
	}
	r = runCLI(t, "attach", "add", m.ID, file)
	if r.code != 0 || !strings.Contains(r.out, "Src") || !strings.Contains(r.out, "../.prisma/attachments/"+wantName) {
		t.Fatalf("attach text: code=%d out=%q", r.code, r.out)
	}
	e = mustOK(t, runCLI(t, "memo", "create", "--title", "直下", "--json"))
	var rootMemo memoData
	if err := json.Unmarshal(e.Data, &rootMemo); err != nil {
		t.Fatal(err)
	}
	e = mustOK(t, runCLI(t, "attach", "add", rootMemo.ID, file, "--json"))
	if err := json.Unmarshal(e.Data, &att); err != nil || att.Src != ".prisma/attachments/"+wantName {
		t.Fatalf("root memo attach = %+v, %v", att, err)
	}
}
