package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupEnv(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PRISMA_CONFIG_DIR", filepath.Join(dir, "config"))
	t.Setenv("PRISMA_DATA_DIR", filepath.Join(dir, "data"))
	t.Setenv("PRISMA_LIBRARY_DIR", filepath.Join(dir, "Documents", "Prisma"))
	return dir
}

type runResult struct {
	code   int
	out    string
	errOut string
}

func runCLI(t *testing.T, args ...string) runResult {
	t.Helper()
	var out, errOut strings.Builder
	code := Run(args, &out, &errOut, "test")
	return runResult{code: code, out: out.String(), errOut: errOut.String()}
}

type envelope struct {
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data"`
	Error struct {
		Code       string           `json:"code"`
		Message    string           `json:"message"`
		Candidates []map[string]any `json:"candidates"`
		Issues     []struct {
			Severity string `json:"severity"`
			Code     string `json:"code"`
			Message  string `json:"message"`
		} `json:"issues"`
	} `json:"error"`
}

func decodeEnvelope(t *testing.T, out string) envelope {
	t.Helper()
	var e envelope
	if err := json.Unmarshal([]byte(out), &e); err != nil {
		t.Fatalf("JSON を解釈できません: %v\n%s", err, out)
	}
	return e
}

func mustOK(t *testing.T, r runResult) envelope {
	t.Helper()
	if r.code != 0 {
		t.Fatalf("exit %d, out=%q err=%q", r.code, r.out, r.errOut)
	}
	e := decodeEnvelope(t, r.out)
	if !e.OK {
		t.Fatalf("ok=false: %s", r.out)
	}
	return e
}

type libraryData struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	Missing bool   `json:"missing"`
}

type notebookData struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	RelPath   string `json:"relPath"`
	ParentID  string `json:"parentId"`
	Implicit  bool   `json:"implicit"`
	MemoCount int    `json:"memoCount"`
}

type memoData struct {
	ID           string   `json:"id"`
	LibraryID    string   `json:"libraryId"`
	NotebookID   string   `json:"notebookId"`
	NotebookPath string   `json:"notebookPath"`
	Title        string   `json:"title"`
	Snippet      string   `json:"snippet"`
	Tags         []string `json:"tags"`
	CreatedAt    string   `json:"createdAt"`
	UpdatedAt    string   `json:"updatedAt"`
	Path         string   `json:"path"`
}

func createLibrary(t *testing.T, name string) libraryData {
	t.Helper()
	e := mustOK(t, runCLI(t, "library", "create", name, "--json"))
	var lib libraryData
	if err := json.Unmarshal(e.Data, &lib); err != nil {
		t.Fatal(err)
	}
	if lib.ID == "" || lib.Name != name {
		t.Fatalf("library = %+v", lib)
	}
	return lib
}

func TestHelpVersionAndUsageErrors(t *testing.T) {
	r := runCLI(t, "--help")
	if r.code != 0 || !strings.Contains(r.out, "Prisma CLI") || !strings.Contains(r.out, "prisma memo get") {
		t.Fatalf("root help: code=%d out=%q", r.code, r.out)
	}
	r = runCLI(t, "memo", "get", "--help")
	if r.code != 0 || !strings.Contains(r.out, "prisma memo get <memo>") || !strings.Contains(r.out, "--html") {
		t.Fatalf("memo get help: code=%d out=%q", r.code, r.out)
	}
	r = runCLI(t, "library", "--help")
	if r.code != 0 || !strings.Contains(r.out, "prisma library list") {
		t.Fatalf("library help: code=%d out=%q", r.code, r.out)
	}
	r = runCLI(t, "version", "--json")
	e := mustOK(t, r)
	var v struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(e.Data, &v); err != nil || v.Version != "test" {
		t.Fatalf("version = %+v, %v", v, err)
	}

	r = runCLI(t, "frobnicate", "--json")
	if r.code != 1 {
		t.Fatalf("unknown command code = %d", r.code)
	}
	e = decodeEnvelope(t, r.out)
	if e.OK || e.Error.Code != "usage" {
		t.Fatalf("unknown command envelope = %+v", e)
	}
	r = runCLI(t, "frobnicate")
	if r.code != 1 || r.out != "" || !strings.Contains(r.errOut, "prisma:") {
		t.Fatalf("text error: code=%d out=%q err=%q", r.code, r.out, r.errOut)
	}
	r = runCLI(t, "memo", "get", "--bogus")
	if r.code != 1 || !strings.Contains(r.errOut, "不明なオプション") {
		t.Fatalf("unknown option: code=%d err=%q", r.code, r.errOut)
	}
}

func TestLibraryAndNotebookFlow(t *testing.T) {
	dir := setupEnv(t)
	lib := createLibrary(t, "メモ")
	wantPath := filepath.Join(dir, "Documents", "Prisma", "メモ")
	if filepath.Clean(lib.Path) != wantPath {
		t.Fatalf("library path = %q, want %q", lib.Path, wantPath)
	}

	e := mustOK(t, runCLI(t, "status", "--json"))
	var st struct {
		Version   string        `json:"version"`
		Libraries []libraryData `json:"libraries"`
	}
	if err := json.Unmarshal(e.Data, &st); err != nil || st.Version != "test" || len(st.Libraries) != 1 {
		t.Fatalf("status = %+v, %v", st, err)
	}
	r := runCLI(t, "status")
	if r.code != 0 || !strings.Contains(r.out, "Libraries") || !strings.Contains(r.out, lib.ID) {
		t.Fatalf("status text: %q", r.out)
	}

	r = runCLI(t, "library", "list")
	if r.code != 0 || !strings.Contains(r.out, "NAME") || !strings.Contains(r.out, lib.ID) || !strings.Contains(r.out, "メモ") {
		t.Fatalf("library list text: code=%d out=%q", r.code, r.out)
	}
	e = mustOK(t, runCLI(t, "library", "list", "--json"))
	var libs []libraryData
	if err := json.Unmarshal(e.Data, &libs); err != nil || len(libs) != 1 || libs[0].ID != lib.ID {
		t.Fatalf("library list json = %+v, %v", libs, err)
	}

	e = mustOK(t, runCLI(t, "notebook", "create", "--name", "仕事", "--json"))
	var work notebookData
	if err := json.Unmarshal(e.Data, &work); err != nil || work.RelPath != "仕事" || work.Name != "仕事" {
		t.Fatalf("notebook create = %+v, %v", work, err)
	}
	e = mustOK(t, runCLI(t, "notebook", "create", "--name", "議事録", "--parent", "仕事", "--json"))
	var meeting notebookData
	if err := json.Unmarshal(e.Data, &meeting); err != nil || meeting.RelPath != "仕事/議事録" || meeting.ParentID != work.ID {
		t.Fatalf("child notebook = %+v, %v", meeting, err)
	}
	e = mustOK(t, runCLI(t, "notebook", "list", "--json"))
	var nbs []notebookData
	if err := json.Unmarshal(e.Data, &nbs); err != nil || len(nbs) != 2 {
		t.Fatalf("notebook list = %+v, %v", nbs, err)
	}
	r = runCLI(t, "notebook", "list", "--library", "メモ")
	if r.code != 0 || !strings.Contains(r.out, "仕事/議事録") {
		t.Fatalf("notebook list text: code=%d out=%q", r.code, r.out)
	}
	e = mustOK(t, runCLI(t, "notebook", "rename", "議事録", "--name", "会議", "--json"))
	var renamed notebookData
	if err := json.Unmarshal(e.Data, &renamed); err != nil || renamed.RelPath != "仕事/会議" || renamed.Name != "会議" {
		t.Fatalf("notebook rename = %+v, %v", renamed, err)
	}

	// With two libraries a missing --library is an error with candidates.
	other := createLibrary(t, "別")
	r = runCLI(t, "memo", "list", "--json")
	if r.code != 2 {
		t.Fatalf("ambiguous library code = %d out=%q", r.code, r.out)
	}
	e = decodeEnvelope(t, r.out)
	if e.OK || e.Error.Code != "ambiguous" || len(e.Error.Candidates) != 2 {
		t.Fatalf("ambiguous library envelope = %s", r.out)
	}
	e = mustOK(t, runCLI(t, "memo", "list", "--library", "メモ", "--json"))
	var empty []memoData
	if err := json.Unmarshal(e.Data, &empty); err != nil || len(empty) != 0 {
		t.Fatalf("empty list = %q, %v", e.Data, err)
	}
	e = mustOK(t, runCLI(t, "library", "remove", other.ID, "--json"))
	var removed struct {
		Removed bool `json:"removed"`
	}
	if err := json.Unmarshal(e.Data, &removed); err != nil || !removed.Removed {
		t.Fatalf("library remove = %+v, %v", removed, err)
	}
	if _, err := os.Stat(other.Path); err != nil {
		t.Fatalf("removing a library must keep its folder: %v", err)
	}
	r = runCLI(t, "library", "remove", "存在しない", "--json")
	if r.code != 2 || decodeEnvelope(t, r.out).Error.Code != "not_found" {
		t.Fatalf("remove missing library: code=%d out=%q", r.code, r.out)
	}
}
