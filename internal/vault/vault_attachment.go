package vault

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var AttachmentNamePattern = regexp.MustCompile(`^[0-9a-f]{64}\.[a-z0-9]{1,8}$`)

// AttachmentPath returns the absolute path of an attachment in this library.
func (l *Library) AttachmentPath(name string) string {
	return filepath.Join(l.Root, PrismaDirName, AttachmentsDirName, name)
}

// SaveAttachment writes data under .prisma/attachments/<sha256>.<ext> and
// returns the attachment name. The same content is stored only once.
func (l *Library) SaveAttachment(data []byte, ext string) (string, error) {
	ext = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ext), "."))
	if ext == "" {
		ext = "bin"
	}
	sum := sha256.Sum256(data)
	name := hex.EncodeToString(sum[:]) + "." + ext
	dst := l.AttachmentPath(name)
	if _, err := os.Stat(dst); err == nil {
		return name, nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	if _, err := writeFileAtomic(dst, data); err != nil {
		return "", err
	}
	return name, nil
}

// ValidateName checks a user-supplied notebook or library name.
func ValidateName(name string) error {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return errors.New("名前を入力してください")
	case name == "." || name == "..":
		return errors.New("この名前は使えません")
	case strings.ContainsAny(name, "/\\:*?\"<>|"):
		return errors.New("名前に使えない文字が含まれています")
	case strings.HasPrefix(name, "."):
		return errors.New("名前の先頭に . は使えません")
	case len([]rune(name)) > 100:
		return errors.New("名前が長すぎます")
	}
	return nil
}

// CreateNotebook makes a folder and its .notebook.json sidecar.
