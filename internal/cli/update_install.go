package cli

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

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
