package core

import (
	"errors"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/SousiOmine/Prisma/internal/memo"
)

// Limits for tags typed in the editor.
const (
	MaxTagLength = 50
	MaxMemoTags  = 50
)

// cleanTags trims the tags the editor sends, drops empty ones and duplicates,
// rejects invalid names and returns the tags sorted by name.
func cleanTags(raw []string) ([]string, error) {
	out := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, t := range raw {
		t = strings.TrimSpace(t)
		t = strings.TrimSpace(strings.TrimLeft(t, "#"))
		if t == "" {
			continue
		}
		if utf8.RuneCountInString(t) > MaxTagLength {
			return nil, errors.New("タグが長すぎます（50文字まで）")
		}
		for _, r := range t {
			if unicode.IsControl(r) || r == utf8.RuneError {
				return nil, errors.New("タグに使えない文字が含まれています")
			}
		}
		if seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	if len(out) > MaxMemoTags {
		return nil, errors.New("タグが多すぎます（50個まで）")
	}
	sort.Strings(out)
	return out, nil
}

func sameTagSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := make(map[string]int, len(a))
	for _, t := range a {
		seen[t]++
	}
	for _, t := range b {
		seen[t]--
		if seen[t] < 0 {
			return false
		}
	}
	return true
}

// SetMemoTags replaces the tags stored in a memo's head and updates the
// index. The title and body are left as they are on disk. Tags are saved
// sorted; calling with the same set does not rewrite the file.
func (c *Core) SetMemoTags(libraryID, memoID string, tags []string) (*MemoDetail, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return nil, err
	}
	row, err := getMemoRowLocked(op, memoID)
	if err != nil {
		return nil, err
	}
	clean, err := cleanTags(tags)
	if err != nil {
		return nil, err
	}
	doc, err := op.lib.ReadMemo(row.RelPath)
	if err != nil {
		return nil, err
	}
	if sameTagSet(doc.Tags, clean) {
		d := detailFrom(row, libraryID, doc)
		return &d, nil
	}
	doc.Tags = clean
	now := time.Now().UTC().Truncate(time.Second)
	if now.Before(doc.UpdatedAt) {
		now = doc.UpdatedAt
	}
	doc.UpdatedAt = now
	stat, err := op.lib.WriteMemo(row.RelPath, doc)
	if err != nil {
		return nil, err
	}
	// SaveMemo と同じく、描き直した HTML から読み直した値に本文を揃える。
	if normalized, nerr := memo.Decode(memo.Encode(doc)); nerr == nil {
		doc.BodyHTML = normalized.BodyHTML
	}
	applyDocToRow(row, doc, stat)
	if err := op.store.UpsertMemo(*row); err != nil {
		return nil, err
	}
	d := detailFrom(row, libraryID, doc)
	return &d, nil
}
