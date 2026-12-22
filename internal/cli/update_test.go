package cli

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SousiOmine/Prisma/internal/release"
	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

func runCLIAs(t *testing.T, version string, args ...string) runResult {
	t.Helper()
	var out, errOut strings.Builder
	code := Run(args, &out, &errOut, version)
	return runResult{code: code, out: out.String(), errOut: errOut.String()}
}

type releaseAsset struct {
	name string
	data []byte
}

type fakeUpdateServer struct {
	srv      *httptest.Server
	requests atomic.Int32
	fail     atomic.Bool

	tag   string
	body  string
	blobs map[string][]byte
	order []string
}

func newFakeUpdateServer(t *testing.T, tag, body string, assets []releaseAsset) *fakeUpdateServer {
	t.Helper()
	f := &fakeUpdateServer{tag: tag, body: body, blobs: map[string][]byte{}}
	var sums strings.Builder
	for _, a := range assets {
		sum := sha256.Sum256(a.data)
		fmt.Fprintf(&sums, "%x  %s\n", sum[:], a.name)
		f.blobs[a.name] = a.data
		f.order = append(f.order, a.name)
	}
	f.blobs[release.ChecksumAsset] = []byte(sums.String())
	f.order = append(f.order, release.ChecksumAsset)
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeUpdateServer) serve(w http.ResponseWriter, r *http.Request) {
	f.requests.Add(1)
	if f.fail.Load() {
		http.Error(w, "boom", http.StatusInternalServerError)
		return
	}
	switch {
	case r.URL.Path == "/repos/"+release.Repository+"/releases/latest":
		assets := make([]map[string]any, 0, len(f.order))
		for i, name := range f.order {
			assets = append(assets, map[string]any{
				"id": i + 1, "name": name, "size": len(f.blobs[name]),
				"content_type": "application/octet-stream",
				"url":          f.srv.URL + "/assets/" + name,
			})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": f.tag, "name": "Prisma " + f.tag, "body": f.body,
			"prerelease": false, "draft": false,
			"published_at": "2026-12-20T00:00:00Z",
			"html_url":     "https://example.invalid/release",
			"assets":       assets,
		})
	case strings.HasPrefix(r.URL.Path, "/assets/"):
		name := strings.TrimPrefix(r.URL.Path, "/assets/")
		data, ok := f.blobs[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(data)
	default:
		http.NotFound(w, r)
	}
}

func tarGzArchive(t *testing.T, name string, binary []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(binary))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(binary); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func zipArchive(t *testing.T, name string, binary []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(binary); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// platformAsset returns the CLI archive a release would carry for the test
// platform.
func platformAsset(t *testing.T, binary []byte) releaseAsset {
	t.Helper()
	name := cliAssetName(runtime.GOOS, runtime.GOARCH)
	if name == "" {
		t.Skip("このプラットフォーム向けの CLI 配布物はない")
	}
	if strings.HasSuffix(name, ".zip") {
		return releaseAsset{name: name, data: zipArchive(t, "prisma.exe", binary)}
	}
	return releaseAsset{name: name, data: tarGzArchive(t, "prisma", binary)}
}

type noticeJSON struct {
	Current string
	Latest  string
	Command string
}

type noticeEnvelope struct {
	OK     bool
	Data   json.RawMessage
	Update *noticeJSON
}

func decodeNoticeEnvelope(t *testing.T, out string) noticeEnvelope {
	t.Helper()
	var env noticeEnvelope
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("JSON を解釈できません: %v\n%s", err, out)
	}
	return env
}

func TestUpdateCheckReportsNewRelease(t *testing.T) {
	dir := setupEnv(t)
	binary := []byte("new prisma binary")
	asset := platformAsset(t, binary)
	srv := newFakeUpdateServer(t, "v0.2.0", "更新内容のテスト", []releaseAsset{asset})
	t.Setenv("PRISMA_UPDATE_API_BASE", srv.srv.URL)

	r := runCLIAs(t, "0.1.6", "update", "--check")
	if r.code != 0 {
		t.Fatalf("exit %d out=%q err=%q", r.code, r.out, r.errOut)
	}
	for _, want := range []string{"0.1.6", "0.2.0", "更新内容のテスト", asset.name, "prisma update で更新できます。"} {
		if !strings.Contains(r.out, want) {
			t.Fatalf("text missing %q: %q", want, r.out)
		}
	}

	r = runCLIAs(t, "0.1.6", "update", "--check", "--json")
	if r.code != 0 {
		t.Fatalf("json exit %d: %q", r.code, r.out)
	}
	var env struct {
		OK   bool
		Data struct {
			Current     string
			Available   bool
			Latest      string
			Notes       string
			PublishedAt string
			Asset       string
			Size        int64
		}
		Update json.RawMessage
	}
	if err := json.Unmarshal([]byte(r.out), &env); err != nil {
		t.Fatal(err)
	}
	if !env.OK || !env.Data.Available || env.Data.Current != "0.1.6" || env.Data.Latest != "0.2.0" ||
		env.Data.Notes != "更新内容のテスト" || env.Data.Asset != asset.name || env.Data.Size != int64(len(asset.data)) ||
		env.Data.PublishedAt != "2026-12-20T00:00:00Z" {
		t.Fatalf("check view = %+v", env.Data)
	}
	if env.Update != nil {
		t.Fatalf("update --check must not add a notice: %s", r.out)
	}

	// The explicit check warms the cache so the following commands show it.
	st := readUpdateState(filepath.Join(dir, "data"))
	if st.Latest != "0.2.0" || st.CheckedAt.IsZero() {
		t.Fatalf("cache after check = %+v", st)
	}
}

func TestUpdateCheckUpToDate(t *testing.T) {
	setupEnv(t)
	asset := platformAsset(t, []byte("same"))
	srv := newFakeUpdateServer(t, "v0.1.6", "なし", []releaseAsset{asset})
	t.Setenv("PRISMA_UPDATE_API_BASE", srv.srv.URL)

	r := runCLIAs(t, "0.1.6", "update", "--check")
	if r.code != 0 || !strings.Contains(r.out, "最新です。") || strings.Contains(r.out, "prisma update で更新できます") {
		t.Fatalf("up to date text: code=%d out=%q err=%q", r.code, r.out, r.errOut)
	}
	r = runCLIAs(t, "0.1.6", "update", "--check", "--json")
	if r.code != 0 || !strings.Contains(r.out, "\"available\":false") {
		t.Fatalf("up to date json: code=%d out=%q", r.code, r.out)
	}

	r = runCLIAs(t, "0.1.6", "update")
	if r.code != 0 || !strings.Contains(r.out, "0.1.6 が最新です。") {
		t.Fatalf("update up to date: code=%d out=%q err=%q", r.code, r.out, r.errOut)
	}
}

func TestUpdateInstallsNewBinary(t *testing.T) {
	setupEnv(t)
	binary := []byte("#!/bin/sh\necho new\n")
	asset := platformAsset(t, binary)
	srv := newFakeUpdateServer(t, "v0.2.0", "更新内容", []releaseAsset{asset})
	t.Setenv("PRISMA_UPDATE_API_BASE", srv.srv.URL)

	exe := filepath.Join(t.TempDir(), "prisma")
	if err := os.WriteFile(exe, []byte("old binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	oldExec := selfExecutable
	selfExecutable = func() (string, error) { return exe, nil }
	t.Cleanup(func() { selfExecutable = oldExec })

	r := runCLIAs(t, "0.1.6", "update")
	if r.code != 0 || !strings.Contains(r.out, "0.1.6 から 0.2.0 に更新しました。") {
		t.Fatalf("update text: code=%d out=%q err=%q", r.code, r.out, r.errOut)
	}
	got, err := os.ReadFile(exe)
	if err != nil || !bytes.Equal(got, binary) {
		t.Fatalf("binary not replaced: %q %v", got, err)
	}
	if fi, err := os.Stat(exe); err != nil || fi.Mode().Perm()&0o111 == 0 {
		t.Fatalf("replaced binary is not executable: %v %v", fi, err)
	}
	if st := readUpdateState(os.Getenv("PRISMA_DATA_DIR")); st.Latest != "0.2.0" {
		t.Fatalf("cache after install = %+v", st)
	}
	// The new version is current, so its own notice is not shown.
	if r := runCLIAs(t, "0.2.0", "library", "list"); strings.Contains(r.errOut, "新しいバージョン") {
		t.Fatalf("notice shown for updated version: %q", r.errOut)
	}
}

func TestUpdateInstallJSON(t *testing.T) {
	setupEnv(t)
	binary := []byte("new binary")
	asset := platformAsset(t, binary)
	srv := newFakeUpdateServer(t, "v0.2.0", "", []releaseAsset{asset})
	t.Setenv("PRISMA_UPDATE_API_BASE", srv.srv.URL)

	exe := filepath.Join(t.TempDir(), "prisma")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	oldExec := selfExecutable
	selfExecutable = func() (string, error) { return exe, nil }
	t.Cleanup(func() { selfExecutable = oldExec })

	r := runCLIAs(t, "0.1.6", "update", "--json")
	if r.code != 0 {
		t.Fatalf("exit %d out=%q err=%q", r.code, r.out, r.errOut)
	}
	var env struct {
		OK   bool
		Data struct {
			Current string
			Updated bool
			Version string
			Path    string
		}
	}
	if err := json.Unmarshal([]byte(r.out), &env); err != nil {
		t.Fatal(err)
	}
	if !env.OK || !env.Data.Updated || env.Data.Current != "0.1.6" || env.Data.Version != "0.2.0" || env.Data.Path != exe {
		t.Fatalf("install view = %+v (%s)", env.Data, r.out)
	}
}

func TestUpdateRejectsBadChecksum(t *testing.T) {
	setupEnv(t)
	binary := []byte("new binary")
	asset := platformAsset(t, binary)
	srv := newFakeUpdateServer(t, "v0.2.0", "", []releaseAsset{asset})
	t.Setenv("PRISMA_UPDATE_API_BASE", srv.srv.URL)
	// Corrupt the published digest.
	srv.blobs[release.ChecksumAsset] = []byte(strings.Repeat("0", 64) + "  " + asset.name + "\n")

	exe := filepath.Join(t.TempDir(), "prisma")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	oldExec := selfExecutable
	selfExecutable = func() (string, error) { return exe, nil }
	t.Cleanup(func() { selfExecutable = oldExec })

	r := runCLIAs(t, "0.1.6", "update", "--json")
	if r.code != 3 {
		t.Fatalf("bad checksum exit = %d out=%q", r.code, r.out)
	}
	e := decodeEnvelope(t, r.out)
	if e.OK || e.Error.Code != "update_failed" || !strings.Contains(e.Error.Message, "チェックサムが一致しません") {
		t.Fatalf("bad checksum error = %s", r.out)
	}
	if got, _ := os.ReadFile(exe); string(got) != "old" {
		t.Fatalf("failed update must leave the binary alone: %q", got)
	}
}

func TestUpdateNoticeFromCache(t *testing.T) {
	dir := setupEnv(t)
	dataDir := filepath.Join(dir, "data")
	if err := writeUpdateState(dataDir, updateState{CheckedAt: time.Now(), Latest: "0.2.0"}); err != nil {
		t.Fatal(err)
	}
	// No server: the fresh cache must be used without any network access.
	t.Setenv("PRISMA_UPDATE_API_BASE", "http://127.0.0.1:1")

	r := runCLIAs(t, "0.1.6", "status")
	if r.code != 0 {
		t.Fatalf("status exit %d: %q", r.code, r.errOut)
	}
	want := "prisma CLI の新しいバージョン 0.2.0 があります。prisma update で更新できます。"
	if !strings.Contains(r.errOut, want) {
		t.Fatalf("notice missing on stderr: out=%q err=%q", r.out, r.errOut)
	}
	if strings.Contains(r.out, "新しいバージョン") {
		t.Fatalf("notice must stay off stdout: %q", r.out)
	}

	r = runCLIAs(t, "0.1.6", "status", "--json")
	u := decodeNoticeEnvelope(t, r.out).Update
	if u == nil || u.Current != "0.1.6" || u.Latest != "0.2.0" || u.Command != "prisma update" {
		t.Fatalf("update notice in JSON = %+v (%s)", u, r.out)
	}
	if strings.Contains(r.errOut, "新しいバージョン") {
		t.Fatalf("json mode must not print the notice to stderr: %q", r.errOut)
	}

	// The same notice rides on other commands and on errors.
	r = runCLIAs(t, "0.1.6", "library", "list")
	if r.code != 0 || !strings.Contains(r.errOut, want) {
		t.Fatalf("library list notice: %q %q", r.out, r.errOut)
	}
	r = runCLIAs(t, "0.1.6", "memo", "get", "存在しない", "--json")
	if r.code != 2 {
		t.Fatalf("missing memo exit = %d out=%q err=%q", r.code, r.out, r.errOut)
	}
	if u := decodeNoticeEnvelope(t, r.out).Update; u == nil || u.Latest != "0.2.0" {
		t.Fatalf("notice missing on error envelope: %s", r.out)
	}

	// A version that already equals the cached latest has nothing to show.
	r = runCLIAs(t, "0.2.0", "status")
	if strings.Contains(r.errOut, "新しいバージョン") || strings.Contains(r.out, "新しいバージョン") {
		t.Fatalf("no notice expected for current version: %q %q", r.out, r.errOut)
	}
}

func TestUpdateNoticeRefreshesStaleCache(t *testing.T) {
	dir := setupEnv(t)
	dataDir := filepath.Join(dir, "data")
	if err := writeUpdateState(dataDir, updateState{CheckedAt: time.Now().Add(-25 * time.Hour), Latest: "0.1.7"}); err != nil {
		t.Fatal(err)
	}
	asset := platformAsset(t, []byte("x"))
	srv := newFakeUpdateServer(t, "v0.3.0", "", []releaseAsset{asset})
	t.Setenv("PRISMA_UPDATE_API_BASE", srv.srv.URL)

	r := runCLIAs(t, "0.1.6", "library", "list")
	if r.code != 0 {
		t.Fatalf("exit %d: %q", r.code, r.errOut)
	}
	if !strings.Contains(r.errOut, "0.3.0") {
		t.Fatalf("stale cache was not refreshed: %q", r.errOut)
	}
	if srv.requests.Load() == 0 {
		t.Fatal("stale cache should trigger a lookup")
	}
	st := readUpdateState(dataDir)
	if st.Latest != "0.3.0" || time.Since(st.CheckedAt) > time.Minute {
		t.Fatalf("cache after refresh = %+v", st)
	}
	// A fresh cache is trusted: the next command makes no request.
	before := srv.requests.Load()
	r = runCLIAs(t, "0.1.6", "library", "list")
	if r.code != 0 || srv.requests.Load() != before || !strings.Contains(r.errOut, "0.3.0") {
		t.Fatalf("fresh cache used wrongly: requests %d -> %d, err=%q", before, srv.requests.Load(), r.errOut)
	}
}

func TestUpdateNoticeCheckFailureIsSilent(t *testing.T) {
	dir := setupEnv(t)
	asset := platformAsset(t, []byte("x"))
	srv := newFakeUpdateServer(t, "v0.2.0", "", []releaseAsset{asset})
	srv.fail.Store(true)
	t.Setenv("PRISMA_UPDATE_API_BASE", srv.srv.URL)

	r := runCLIAs(t, "0.1.6", "library", "list")
	if r.code != 0 {
		t.Fatalf("exit %d: %q", r.code, r.errOut)
	}
	if r.errOut != "" {
		t.Fatalf("failed check must be silent: %q", r.errOut)
	}
	st := readUpdateState(filepath.Join(dir, "data"))
	if st.CheckedAt.IsZero() || st.Latest != "" {
		t.Fatalf("failed check should still record the time: %+v", st)
	}
	before := srv.requests.Load()
	_ = runCLIAs(t, "0.1.6", "library", "list")
	if srv.requests.Load() != before {
		t.Fatalf("failed check retried right away: %d -> %d", before, srv.requests.Load())
	}
}

func TestDevBuildSkipsUpdateCheck(t *testing.T) {
	setupEnv(t)
	asset := platformAsset(t, []byte("x"))
	srv := newFakeUpdateServer(t, "v0.2.0", "", []releaseAsset{asset})
	t.Setenv("PRISMA_UPDATE_API_BASE", srv.srv.URL)

	r := runCLI(t, "status") // version "test"
	if r.code != 0 || srv.requests.Load() != 0 || strings.Contains(r.errOut, "新しいバージョン") {
		t.Fatalf("dev build must not check: requests=%d err=%q", srv.requests.Load(), r.errOut)
	}
	r = runCLI(t, "update", "--check")
	if r.code != 1 || !strings.Contains(r.errOut, "開発版") {
		t.Fatalf("dev build update: code=%d err=%q", r.code, r.errOut)
	}
	if srv.requests.Load() != 0 {
		t.Fatalf("dev build update should not hit the network: %d", srv.requests.Load())
	}
}

func TestMatchCLIAssetAndNames(t *testing.T) {
	if got := cliAssetName("linux", "amd64"); got != "prisma_cli_linux_amd64.tar.gz" {
		t.Fatalf("linux asset = %q", got)
	}
	if got := cliAssetName("windows", "amd64"); got != "prisma_cli_windows_amd64.zip" {
		t.Fatalf("windows asset = %q", got)
	}
	if got := cliAssetName("darwin", "arm64"); got != "prisma_cli_darwin_arm64.tar.gz" {
		t.Fatalf("darwin asset = %q", got)
	}
	if got := cliAssetName("plan9", "mips"); got != "" {
		t.Fatalf("unknown asset = %q", got)
	}
	assets := []github.ReleaseAsset{
		{Name: "prisma_linux_amd64.tar.gz"}, {Name: "prisma_cli_linux_amd64.tar.gz"},
	}
	req := updater.CheckRequest{Platform: "linux", Arch: "amd64"}
	if idx := matchCLIAsset(req, assets); idx != 1 {
		t.Fatalf("matcher picked %d, want 1", idx)
	}
	if idx := matchCLIAsset(updater.CheckRequest{Platform: "windows", Arch: "amd64"}, assets); idx != -1 {
		t.Fatalf("matcher picked %d for a missing asset", idx)
	}
}

func TestExtractCLIBinary(t *testing.T) {
	body := []byte("binary-body")
	tarData := tarGzArchive(t, "prisma", body)
	got, err := extractCLIBinary("prisma_cli_linux_amd64.tar.gz", tarData)
	if err != nil || !bytes.Equal(got, body) {
		t.Fatalf("tar.gz extract = %q, %v", got, err)
	}
	zipData := zipArchive(t, "prisma.exe", body)
	got, err = extractCLIBinary("prisma_cli_windows_amd64.zip", zipData)
	if err != nil || !bytes.Equal(got, body) {
		t.Fatalf("zip extract = %q, %v", got, err)
	}
	if _, err := extractCLIBinary("prisma_cli_linux_amd64.tar.gz", tarGzArchive(t, "readme.txt", body)); err == nil {
		t.Fatal("archive without prisma must fail")
	}
	if _, err := extractCLIBinary("prisma_cli_linux_amd64.tar.xz", tarData); err == nil {
		t.Fatal("unknown archive must fail")
	}
}

func TestIsReleaseVersion(t *testing.T) {
	for _, v := range []string{"0.1.6", "v0.1.6", "1.0.0-rc.1"} {
		if !isReleaseVersion(v) {
			t.Fatalf("%q should be a release version", v)
		}
	}
	for _, v := range []string{"", "dev", "test", "abc", "v"} {
		if isReleaseVersion(v) {
			t.Fatalf("%q should not be a release version", v)
		}
	}
	if !isNewerVersion("0.2.0", "0.1.6") || isNewerVersion("0.1.6", "0.1.6") || isNewerVersion("0.1.5", "0.1.6") {
		t.Fatal("isNewerVersion is wrong")
	}
}

func TestInstallExecutableWindowsRename(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "prisma.exe")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := installExecutableFor("windows", exe, []byte("new")); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(exe)
	if string(got) != "new" {
		t.Fatalf("content = %q", got)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != "prisma.exe" {
		t.Fatalf("leftover files: %v", entries)
	}
}

func TestInstallExecutableLeavesTempFilesOut(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "prisma")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := installExecutable(exe, []byte("new")); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(exe)
	if string(got) != "new" {
		t.Fatalf("content = %q", got)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != "prisma" {
		t.Fatalf("leftover files: %v", entries)
	}
}
