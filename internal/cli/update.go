package cli

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
	"golang.org/x/mod/semver"
)

const (
	updateRepository    = "SousiOmine/Prisma"
	updateChecksumAsset = "SHA256SUMS"
	// updateCheckInterval is how long a recorded check is trusted before a
	// command looks for a new release again. It matches the app's 6-hour
	// update check interval.
	updateCheckInterval = 6 * time.Hour
	// updateAutoTimeout bounds the lookup a normal command makes when the
	// recorded check is stale. A failure stays silent.
	updateAutoTimeout = 3 * time.Second
	// updateCheckTimeout bounds an explicit "prisma update --check".
	updateCheckTimeout = 20 * time.Second
	// updateApplyTimeout bounds "prisma update" including the download.
	updateApplyTimeout = 3 * time.Minute
	updateMaxArchive   = 256 << 20
	updateMaxBinary    = 512 << 20
)

// selfExecutable is the running binary's path. Tests replace it so that an
// update does not really overwrite the test binary.
var selfExecutable = os.Executable

// updateNotice tells the caller that a newer CLI release exists. It is
// attached to JSON replies as "update" and printed to stderr in text mode.
type updateNotice struct {
	Current string `json:"current"`
	Latest  string `json:"latest"`
	Command string `json:"command"`
}

func (n *updateNotice) line() string {
	return fmt.Sprintf("prisma CLI の新しいバージョン %s があります。%s で更新できます。", n.Latest, n.Command)
}

// updateState is the cached result of the last update check. It lives in
// DataDir/update-check.json so the other commands can show a notice without
// going to the network every time.
type updateState struct {
	CheckedAt time.Time `json:"checkedAt"`
	Latest    string    `json:"latest,omitempty"`
}

func updateStatePath(dataDir string) string {
	return filepath.Join(dataDir, "update-check.json")
}

func readUpdateState(dataDir string) updateState {
	raw, err := os.ReadFile(updateStatePath(dataDir))
	if err != nil {
		return updateState{}
	}
	var st updateState
	if err := json.Unmarshal(raw, &st); err != nil {
		return updateState{}
	}
	return st
}

func writeUpdateState(dataDir string, st updateState) error {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(dataDir, ".update-check-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, updateStatePath(dataDir)); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

func canonicalVersion(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if strings.HasPrefix(v, "v") || strings.HasPrefix(v, "V") {
		v = v[1:]
	}
	return "v" + v
}

// isReleaseVersion reports whether v is a version number a release can be
// compared with. Local builds pass "dev", and the tests pass "test".
func isReleaseVersion(v string) bool {
	return semver.IsValid(canonicalVersion(v))
}

func isNewerVersion(latest, current string) bool {
	return semver.Compare(canonicalVersion(latest), canonicalVersion(current)) > 0
}

// cliAssetName is the CLI archive a release publishes for a platform. The
// names are the exact asset names release.yml builds.
func cliAssetName(goos, arch string) string {
	switch goos {
	case "linux":
		return "prisma_cli_linux_" + arch + ".tar.gz"
	case "windows":
		return "prisma_cli_windows_" + arch + ".zip"
	case "darwin":
		return "prisma_cli_darwin_" + arch + ".tar.gz"
	}
	return ""
}

// matchCLIAsset picks the CLI archive of this platform out of a release's
// assets. The desktop archives also carry the platform and arch, so the
// matcher compares the whole name.
func matchCLIAsset(req updater.CheckRequest, assets []github.ReleaseAsset) int {
	want := cliAssetName(req.Platform, req.Arch)
	if want == "" {
		return -1
	}
	for i, a := range assets {
		if a.Name == want {
			return i
		}
	}
	return -1
}

func newUpdateProvider() (*github.Provider, error) {
	cfg := github.Config{
		Repository:    updateRepository,
		ChecksumAsset: updateChecksumAsset,
		AssetMatcher:  matchCLIAsset,
	}
	if base := strings.TrimSpace(os.Getenv("PRISMA_UPDATE_API_BASE")); base != "" {
		cfg.BaseURL = base
	}
	return github.New(cfg)
}

// prepareUpdateNotice refreshes the cached check when it is missing or older
// than updateCheckInterval and sets a.notice when a newer release is known.
// The refresh has a short timeout and its failure is ignored: a normal
// command must not fail or stall because GitHub is unreachable.
func (a *app) prepareUpdateNotice() {
	if !isReleaseVersion(a.version) {
		return
	}
	dataDir := a.c.State().DataDir
	st := readUpdateState(dataDir)
	now := time.Now()
	if st.CheckedAt.IsZero() || now.Sub(st.CheckedAt) >= updateCheckInterval {
		ctx, cancel := context.WithTimeout(context.Background(), updateAutoTimeout)
		rel, err := a.checkCLIRelease(ctx)
		cancel()
		next := updateState{CheckedAt: now, Latest: st.Latest}
		if err == nil {
			next.Latest = ""
			if rel != nil {
				next.Latest = rel.Version
			}
		}
		st = next
		// A failed lookup still records the time so that every following
		// command does not wait for the same timeout again.
		_ = writeUpdateState(dataDir, st)
	}
	if st.Latest != "" && isNewerVersion(st.Latest, a.version) {
		a.notice = &updateNotice{Current: a.version, Latest: st.Latest, Command: "prisma update"}
	}
}

func (a *app) checkCLIRelease(ctx context.Context) (*updater.Release, error) {
	p, err := newUpdateProvider()
	if err != nil {
		return nil, err
	}
	return p.Check(ctx, updater.CheckRequest{
		CurrentVersion: a.version, Platform: runtime.GOOS, Arch: runtime.GOARCH,
	})
}

func (a *app) printUpdateNotice() {
	if a.notice == nil || a.json {
		return
	}
	fmt.Fprintln(a.errOut, a.notice.line())
}

type updateCheckView struct {
	Current     string `json:"current"`
	Available   bool   `json:"available"`
	Latest      string `json:"latest,omitempty"`
	PublishedAt string `json:"publishedAt,omitempty"`
	Notes       string `json:"notes,omitempty"`
	Asset       string `json:"asset,omitempty"`
	Size        int64  `json:"size,omitempty"`
}

type updateInstallView struct {
	Current string `json:"current"`
	Updated bool   `json:"updated"`
	Version string `json:"version,omitempty"`
	Path    string `json:"path,omitempty"`
}

func makeUpdateCheckView(current string, rel *updater.Release) updateCheckView {
	v := updateCheckView{Current: current}
	if rel == nil {
		return v
	}
	v.Available = true
	v.Latest = rel.Version
	v.Notes = rel.Notes
	v.Asset = rel.Artifact.Filename
	v.Size = rel.Artifact.Size
	if !rel.PublishedAt.IsZero() {
		v.PublishedAt = rel.PublishedAt.UTC().Format(time.RFC3339)
	}
	return v
}

func writeUpdateCheckText(w io.Writer, v updateCheckView) error {
	fields := [][2]string{{"Current", v.Current}}
	if v.Available {
		fields = append(fields,
			[2]string{"Latest", v.Latest},
			[2]string{"PublishedAt", v.PublishedAt},
			[2]string{"Asset", v.Asset},
			[2]string{"Size", strconv.FormatInt(v.Size, 10)},
		)
	}
	if err := writeFields(w, fields); err != nil {
		return err
	}
	if !v.Available {
		_, err := fmt.Fprintln(w, "最新です。")
		return err
	}
	if notes := strings.TrimSpace(v.Notes); notes != "" {
		fmt.Fprintln(w)
		fmt.Fprintln(w, notes)
	}
	fmt.Fprintln(w)
	_, err := fmt.Fprintln(w, "prisma update で更新できます。")
	return err
}

func updateFailed(message string) *cliError {
	return &cliError{Code: "update_failed", Message: message, Exit: 3}
}

// recordUpdateState saves the result of an explicit check so the following
// commands can show the notice from the cache.
func (a *app) recordUpdateState(rel *updater.Release) {
	st := updateState{CheckedAt: time.Now()}
	if rel != nil {
		st.Latest = rel.Version
	}
	_ = writeUpdateState(a.c.State().DataDir, st)
}

func (a *app) runUpdate(in *input) error {
	if err := expectArgs(in, 0); err != nil {
		return err
	}
	if !isReleaseVersion(a.version) {
		return invalidErr("このビルドは開発版のため更新できません: %s", a.version)
	}
	if cliAssetName(runtime.GOOS, runtime.GOARCH) == "" {
		return updateFailed(fmt.Sprintf("このプラットフォーム向けの CLI 配布物はありません: %s/%s", runtime.GOOS, runtime.GOARCH))
	}
	checkOnly := in.boolFlag("check")
	timeout := updateApplyTimeout
	if checkOnly {
		timeout = updateCheckTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	p, err := newUpdateProvider()
	if err != nil {
		return updateFailed("更新を確認できませんでした: " + err.Error())
	}
	rel, cerr := p.Check(ctx, updater.CheckRequest{
		CurrentVersion: a.version, Platform: runtime.GOOS, Arch: runtime.GOARCH,
	})
	if cerr != nil {
		return updateFailed("更新を確認できませんでした: " + cerr.Error())
	}
	a.recordUpdateState(rel)
	view := makeUpdateCheckView(a.version, rel)
	if checkOnly {
		return a.emit(view, func(w io.Writer) error { return writeUpdateCheckText(w, view) })
	}
	if rel == nil {
		installed := updateInstallView{Current: a.version, Updated: false}
		return a.emit(installed, func(w io.Writer) error {
			_, werr := fmt.Fprintf(w, "%s が最新です。\n", a.version)
			return werr
		})
	}

	archive, derr := downloadUpdate(ctx, p, rel)
	if derr != nil {
		return updateFailed(derr.Error())
	}
	bin, xerr := extractCLIBinary(rel.Artifact.Filename, archive)
	if xerr != nil {
		return updateFailed("更新ファイルを展開できませんでした: " + xerr.Error())
	}
	exe, eerr := selfExecutable()
	if eerr != nil {
		return updateFailed("実行ファイルの場所を特定できませんでした: " + eerr.Error())
	}
	if real, rerr := filepath.EvalSymlinks(exe); rerr == nil {
		exe = real
	}
	if ierr := installExecutable(exe, bin); ierr != nil {
		return updateFailed("更新を適用できませんでした: " + ierr.Error())
	}
	installed := updateInstallView{Current: a.version, Updated: true, Version: rel.Version, Path: exe}
	return a.emit(installed, func(w io.Writer) error {
		_, werr := fmt.Fprintf(w, "%s から %s に更新しました。次回の実行から有効になります。\n", a.version, rel.Version)
		return werr
	})
}

// downloadUpdate fetches the release archive and checks its SHA-256 against
// the digest taken from the release's SHA256SUMS.
func downloadUpdate(ctx context.Context, p *github.Provider, rel *updater.Release) ([]byte, error) {
	if rel.Verification == nil || rel.Verification.DigestAlgo != "sha256" || len(rel.Verification.Digest) != sha256.Size {
		return nil, errors.New("更新ファイルのチェックサムを取得できませんでした")
	}
	if rel.Artifact.Size > updateMaxArchive {
		return nil, fmt.Errorf("更新ファイルが大きすぎます: %d バイト", rel.Artifact.Size)
	}
	var buf bytes.Buffer
	lw := &limitWriter{w: &buf, max: updateMaxArchive}
	if err := p.Download(ctx, rel, lw, nil); err != nil {
		return nil, fmt.Errorf("更新ファイルをダウンロードできませんでした: %w", err)
	}
	sum := sha256.Sum256(buf.Bytes())
	if !bytes.Equal(sum[:], rel.Verification.Digest) {
		return nil, errors.New("更新ファイルのチェックサムが一致しません")
	}
	return buf.Bytes(), nil
}

type limitWriter struct {
	w   io.Writer
	n   int64
	max int64
}

func (l *limitWriter) Write(p []byte) (int, error) {
	if l.n+int64(len(p)) > l.max {
		return 0, fmt.Errorf("更新ファイルが %d バイトを超えました", l.max)
	}
	n, err := l.w.Write(p)
	l.n += int64(n)
	return n, err
}

func isCLIBinaryName(name string) bool {
	base := path.Base(strings.ReplaceAll(name, "\\", "/"))
	return base == "prisma" || base == "prisma.exe"
}

func extractCLIBinary(filename string, data []byte) ([]byte, error) {
	name := strings.ToLower(filename)
	switch {
	case strings.HasSuffix(name, ".tar.gz"):
		return extractCLIFromTarGz(data)
	case strings.HasSuffix(name, ".zip"):
		return extractCLIFromZip(data)
	}
	return nil, fmt.Errorf("対応していないアーカイブ形式です: %s", filename)
}

func extractCLIFromTarGz(data []byte) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	tr := tar.NewReader(zr)
	for {
		hdr, terr := tr.Next()
		if errors.Is(terr, io.EOF) {
			break
		}
		if terr != nil {
			return nil, terr
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
			continue
		}
		if !isCLIBinaryName(hdr.Name) {
			continue
		}
		return readLimitedBinary(tr)
	}
	return nil, errors.New("アーカイブに prisma の実行ファイルがありません")
}

func extractCLIFromZip(data []byte) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || !isCLIBinaryName(f.Name) {
			continue
		}
		rc, oerr := f.Open()
		if oerr != nil {
			return nil, oerr
		}
		b, rerr := readLimitedBinary(rc)
		rc.Close()
		return b, rerr
	}
	return nil, errors.New("アーカイブに prisma の実行ファイルがありません")
}

func readLimitedBinary(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, updateMaxBinary+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > updateMaxBinary {
		return nil, errors.New("実行ファイルが大きすぎます")
	}
	return b, nil
}

// installExecutable replaces the file at exe with data. A new file is
// written beside the old one first so the replacement is a rename. On
// Windows the running executable cannot be overwritten, so it is renamed
// aside and removed once the process has ended.
func installExecutable(exe string, data []byte) error {
	return installExecutableFor(runtime.GOOS, exe, data)
}

func installExecutableFor(goos, exe string, data []byte) error {
	dir := filepath.Dir(exe)
	mode := os.FileMode(0o755)
	if fi, err := os.Stat(exe); err == nil {
		mode = fi.Mode().Perm() | 0o100
	}
	tmp, err := os.CreateTemp(dir, ".prisma-update-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Chmod(mode); err != nil && goos != "windows" {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if goos == "windows" {
		old := exe + ".old"
		_ = os.Remove(old)
		if err := os.Rename(exe, old); err != nil {
			os.Remove(tmpName)
			return err
		}
		if err := os.Rename(tmpName, exe); err != nil {
			_ = os.Rename(old, exe)
			os.Remove(tmpName)
			return err
		}
		_ = os.Remove(old)
		return nil
	}
	if err := os.Rename(tmpName, exe); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}
