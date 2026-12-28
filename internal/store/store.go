// Package store is Prisma's local, rebuildable SQLite index.
//
// The index is per device and never synced. Every row can be rebuilt from the
// library folder, so a damaged or outdated database is simply discarded and
// scanned again. SQL is written by hand on top of database/sql and
// modernc.org/sqlite; there is no ORM and no external search engine. Search
// matching and ranking happen here in Go over the indexed text.
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
	_ "modernc.org/sqlite"

	"github.com/SousiOmine/Prisma/internal/memo"
)

// ErrNotFound is returned when a memo or notebook is not in the index.
var ErrNotFound = errors.New("store: not found")

// SchemaVersion is bumped whenever the schema below changes incompatibly. An
// index with a different version is dropped and rebuilt during the next scan.
const SchemaVersion = 1

const schemaSQL = `
CREATE TABLE IF NOT EXISTS meta (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS notebook (
  id        TEXT PRIMARY KEY,
  rel_path  TEXT NOT NULL UNIQUE,
  name      TEXT NOT NULL,
  parent_id TEXT NOT NULL DEFAULT '',
  sort      INTEGER NOT NULL DEFAULT 0,
  implicit  INTEGER NOT NULL DEFAULT 0
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS memo (
  id          TEXT PRIMARY KEY,
  rel_path    TEXT NOT NULL UNIQUE,
  notebook_id TEXT NOT NULL DEFAULT '',
  title       TEXT NOT NULL DEFAULT '',
  body_text   TEXT NOT NULL DEFAULT '',
  tags        TEXT NOT NULL DEFAULT '[]',
  created_at  TEXT NOT NULL DEFAULT '',
  updated_at  TEXT NOT NULL DEFAULT '',
  file_mtime  INTEGER NOT NULL DEFAULT 0,
  file_size   INTEGER NOT NULL DEFAULT 0
) WITHOUT ROWID;

CREATE INDEX IF NOT EXISTS memo_updated ON memo(updated_at DESC);
CREATE INDEX IF NOT EXISTS memo_notebook ON memo(notebook_id);
`

// Store is one open SQLite index file.
type Store struct {
	db *sql.DB
}

// MemoRow is one memo as the index stores it.
type MemoRow struct {
	ID         string
	RelPath    string
	NotebookID string
	Title      string
	BodyText   string
	Tags       []string
	CreatedAt  string
	UpdatedAt  string
	FileMtime  int64
	FileSize   int64
}

// NotebookRow is one notebook (folder) in the index.
type NotebookRow struct {
	ID       string
	RelPath  string
	Name     string
	ParentID string
	Sort     int
	Implicit bool
}

// FileState is what the index remembers about a memo file on disk, so that a
// rescan can skip unchanged files.
type FileState struct {
	RelPath    string
	Mtime      int64
	Size       int64
	ID         string
	NotebookID string
}

// MemoSummary is the list-row view of a memo.
type MemoSummary struct {
	ID         string
	NotebookID string
	Title      string
	Snippet    string
	Tags       []string
	CreatedAt  string
	UpdatedAt  string
}

// SearchHit is a memo that matched a search, with a context snippet.
type SearchHit struct {
	ID         string
	NotebookID string
	Title      string
	Snippet    string
	Tags       []string
	CreatedAt  string
	UpdatedAt  string
}

// Open opens or creates the index at path.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// modernc's driver is safe for concurrent use, but a single connection
	// keeps the single-writer behaviour of SQLite simple and predictable.
	db.SetMaxOpenConns(1)

	s := &Store{db: db}
	for _, pragma := range []string{
		"PRAGMA busy_timeout = 5000",
		"PRAGMA journal_mode = WAL",
		"PRAGMA synchronous = NORMAL",
	} {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, fmt.Errorf("store: %s: %w", pragma, err)
		}
	}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// migrate creates the schema, or drops every table when the stored schema
// version differs. Dropping is safe: everything here is rebuilt from files.
func (s *Store) migrate() error {
	if _, err := s.db.Exec(schemaSQL); err != nil {
		return fmt.Errorf("store: schema: %w", err)
	}
	var version string
	err := s.db.QueryRow(`SELECT value FROM meta WHERE key = 'schema'`).Scan(&version)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		_, err = s.db.Exec(`INSERT INTO meta (key, value) VALUES ('schema', ?)`, fmt.Sprint(SchemaVersion))
		return err
	case err != nil:
		return err
	case version != fmt.Sprint(SchemaVersion):
		for _, table := range []string{"memo", "notebook", "meta"} {
			if _, err := s.db.Exec("DROP TABLE IF EXISTS " + table); err != nil {
				return err
			}
		}
		if _, err := s.db.Exec(schemaSQL); err != nil {
			return err
		}
		_, err = s.db.Exec(`INSERT INTO meta (key, value) VALUES ('schema', ?)`, fmt.Sprint(SchemaVersion))
		return err
	}
	return nil
}

// Close closes the database.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// FileStates returns the remembered state of every memo file, keyed by
// relative path.
func (s *Store) FileStates() (map[string]FileState, error) {
	rows, err := s.db.Query(`SELECT rel_path, file_mtime, file_size, id, notebook_id FROM memo`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]FileState)
	for rows.Next() {
		var f FileState
		if err := rows.Scan(&f.RelPath, &f.Mtime, &f.Size, &f.ID, &f.NotebookID); err != nil {
			return nil, err
		}
		out[f.RelPath] = f
	}
	return out, rows.Err()
}

// UpsertMemo inserts or replaces a memo row.
func (s *Store) UpsertMemo(m MemoRow) error {
	if m.Tags == nil {
		m.Tags = []string{}
	}
	tags, err := json.Marshal(m.Tags)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
INSERT INTO memo (id, rel_path, notebook_id, title, body_text, tags, created_at, updated_at, file_mtime, file_size)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  rel_path = excluded.rel_path,
  notebook_id = excluded.notebook_id,
  title = excluded.title,
  body_text = excluded.body_text,
  tags = excluded.tags,
  created_at = excluded.created_at,
  updated_at = excluded.updated_at,
  file_mtime = excluded.file_mtime,
  file_size = excluded.file_size`,
		m.ID, m.RelPath, m.NotebookID, m.Title, m.BodyText, string(tags), m.CreatedAt, m.UpdatedAt, m.FileMtime, m.FileSize)
	return err
}

// DeleteMemoByRel removes the memo stored at relPath and reports whether a
// row was deleted.
func (s *Store) DeleteMemoByRel(relPath string) (bool, error) {
	res, err := s.db.Exec(`DELETE FROM memo WHERE rel_path = ?`, relPath)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// GetMemo returns one memo row by ID.
func (s *Store) GetMemo(id string) (*MemoRow, error) {
	row := s.db.QueryRow(`SELECT id, rel_path, notebook_id, title, body_text, tags, created_at, updated_at, file_mtime, file_size FROM memo WHERE id = ?`, id)
	return scanMemoRow(row)
}

func scanMemoRow(sc interface{ Scan(...any) error }) (*MemoRow, error) {
	var m MemoRow
	var tags string
	if err := sc.Scan(&m.ID, &m.RelPath, &m.NotebookID, &m.Title, &m.BodyText, &tags, &m.CreatedAt, &m.UpdatedAt, &m.FileMtime, &m.FileSize); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if err := json.Unmarshal([]byte(tags), &m.Tags); err != nil {
		m.Tags = nil
	}
	if m.Tags == nil {
		m.Tags = []string{}
	}
	return &m, nil
}

// SetNotebook updates only the notebook a memo belongs to (used after a
// notebook folder is renamed or a sidecar appears).
func (s *Store) SetNotebook(id, notebookID string) error {
	_, err := s.db.Exec(`UPDATE memo SET notebook_id = ? WHERE id = ?`, notebookID, id)
	return err
}

// Summaries lists memo summaries newest-first. A nil notebookIDs slice with
// unfiled=false means "every memo"; unfiled adds memos that belong to no
// notebook; notebookIDs restricts to the given notebook IDs.
func (s *Store) Summaries(notebookIDs []string, unfiled bool) ([]MemoSummary, error) {
	query := `SELECT id, notebook_id, title, body_text, tags, created_at, updated_at FROM memo`
	var where []string
	var args []any
	if unfiled {
		where = append(where, "notebook_id = ''")
	}
	if len(notebookIDs) > 0 {
		ph := strings.TrimSuffix(strings.Repeat("?,", len(notebookIDs)), ",")
		where = append(where, "notebook_id IN ("+ph+")")
		for _, id := range notebookIDs {
			args = append(args, id)
		}
	}
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " OR ")
	}
	query += " ORDER BY updated_at DESC, id DESC"
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MemoSummary
	for rows.Next() {
		var id, notebookID, title, body, tags, created, updated string
		if err := rows.Scan(&id, &notebookID, &title, &body, &tags, &created, &updated); err != nil {
			return nil, err
		}
		out = append(out, MemoSummary{
			ID:         id,
			NotebookID: notebookID,
			Title:      title,
			Snippet:    memo.Snippet(body, 140),
			Tags:       decodeTags(tags),
			CreatedAt:  created,
			UpdatedAt:  updated,
		})
	}
	return out, rows.Err()
}

func decodeTags(raw string) []string {
	var tags []string
	if err := json.Unmarshal([]byte(raw), &tags); err != nil || tags == nil {
		return []string{}
	}
	return tags
}

// ReplaceNotebooks swaps the whole notebook table for rows. Notebooks are
// cheap to recompute on every scan.
func (s *Store) ReplaceNotebooks(rows []NotebookRow) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM notebook`); err != nil {
		return err
	}
	stmt, err := tx.Prepare(`INSERT INTO notebook (id, rel_path, name, parent_id, sort, implicit) VALUES (?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, n := range rows {
		implicit := 0
		if n.Implicit {
			implicit = 1
		}
		if _, err := stmt.Exec(n.ID, n.RelPath, n.Name, n.ParentID, n.Sort, implicit); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Notebooks lists all notebooks ordered by folder path.
func (s *Store) Notebooks() ([]NotebookRow, error) {
	rows, err := s.db.Query(`SELECT id, rel_path, name, parent_id, sort, implicit FROM notebook ORDER BY rel_path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []NotebookRow
	for rows.Next() {
		var n NotebookRow
		var implicit int
		if err := rows.Scan(&n.ID, &n.RelPath, &n.Name, &n.ParentID, &n.Sort, &implicit); err != nil {
			return nil, err
		}
		n.Implicit = implicit != 0
		out = append(out, n)
	}
	return out, rows.Err()
}

// MemoCounts returns the number of memos per notebook ID. Unfiled memos are
// counted under the empty string.
func (s *Store) MemoCounts() (map[string]int, error) {
	rows, err := s.db.Query(`SELECT notebook_id, COUNT(*) FROM memo GROUP BY notebook_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]int)
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// TagCount pairs a tag with how many memos carry it.
type TagCount struct {
	Name  string
	Count int
}

// Tags lists every tag with its memo count, sorted by name.
func (s *Store) Tags() ([]TagCount, error) {
	rows, err := s.db.Query(`SELECT tags FROM memo`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := make(map[string]int)
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		for _, t := range decodeTags(raw) {
			counts[t]++
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]TagCount, 0, len(counts))
	for name, n := range counts {
		out = append(out, TagCount{Name: name, Count: n})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Normalize folds text for case- and width-insensitive matching.
func Normalize(s string) string {
	return strings.ToLower(norm.NFKC.String(s))
}

// normSpan is the half-open rune range of the original text that produced one
// normalized rune. The fields are int32 so that the table stays small for
// long bodies: one span per normalized rune rather than per input byte.
type normSpan struct {
	start int32
	end   int32
}

// normalizeWithSpans returns Normalize(s) together with, for every rune of the
// normalized result, the range of original runes it came from. NFKC can merge
// or split runes (half-width kana plus a voiced mark become one rune, a
// ligature becomes several), so matching positions in the normalized text
// cannot be used directly to slice the original text. Mapping whole
// normalization segments keeps combining sequences intact.
func normalizeWithSpans(s string) (string, []normSpan) {
	var out strings.Builder
	out.Grow(len(s))
	// The spans have one entry per rune of the normalized text, which is
	// close to the rune count of the input (NFKC may expand a few ligatures,
	// so append still grows the slice when needed). Sizing by bytes would
	// reserve three or four times too much for Japanese text.
	spans := make([]normSpan, 0, utf8.RuneCountInString(s))

	var it norm.Iter
	it.InitString(norm.NFKC, s)
	prevByte, origRune, pendingRunes := 0, 0, 0
	for !it.Done() {
		chunk := it.Next()
		out.Write(chunk)
		pendingRunes += utf8.RuneCount(chunk)
		endByte := it.Pos()
		if endByte == prevByte {
			// A multi-segment decomposition reports its pieces before it
			// consumes the source rune. Hold them until the source range is
			// known so every piece maps to that rune.
			continue
		}
		origEnd := origRune + utf8.RuneCountInString(s[prevByte:endByte])
		span := normSpan{start: int32(origRune), end: int32(origEnd)}
		for range pendingRunes {
			spans = append(spans, span)
		}
		prevByte, origRune, pendingRunes = endByte, origEnd, 0
	}
	// strings.ToLower maps runes one-to-one, so the spans stay aligned.
	return strings.ToLower(out.String()), spans
}

// Search finds memos containing every whitespace-separated term of query in
// the title or body. Title matches rank first. Matching happens in Go on
// NFKC-normalized text so that Japanese needs no tokenizer.
func (s *Store) Search(query string, limit int) ([]SearchHit, error) {
	return s.SearchWithTag(query, "", limit)
}

// SearchWithTag is Search restricted to memos that carry tag. An empty tag
// searches every memo.
func (s *Store) SearchWithTag(query, tag string, limit int) ([]SearchHit, error) {
	q := Normalize(strings.TrimSpace(query))
	terms := strings.Fields(q)
	if len(terms) == 0 {
		return []SearchHit{}, nil
	}
	rows, err := s.db.Query(`SELECT id, notebook_id, title, body_text, tags, created_at, updated_at FROM memo ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type scored struct {
		hit   SearchHit
		score int
	}
	var matches []scored
	for rows.Next() {
		var id, notebookID, title, body, tags, created, updated string
		if err := rows.Scan(&id, &notebookID, &title, &body, &tags, &created, &updated); err != nil {
			return nil, err
		}
		nt := Normalize(title)
		nb := Normalize(body)
		hay := nt + "\n" + nb
		ok := true
		score := 0
		for _, t := range terms {
			if !strings.Contains(hay, t) {
				ok = false
				break
			}
			if strings.Contains(nt, t) {
				score += 20
			}
			if n := strings.Count(nb, t); n > 0 {
				if n > 5 {
					n = 5
				}
				score += n
			}
		}
		if !ok {
			continue
		}
		hitTags := decodeTags(tags)
		if tag != "" && !containsTag(hitTags, tag) {
			continue
		}
		if strings.Contains(nt, q) {
			score += 100
		}
		matches = append(matches, scored{
			hit: SearchHit{
				ID:         id,
				NotebookID: notebookID,
				Title:      title,
				Snippet:    contextSnippet(body, terms),
				Tags:       hitTags,
				CreatedAt:  created,
				UpdatedAt:  updated,
			},
			score: score,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		return matches[i].hit.UpdatedAt > matches[j].hit.UpdatedAt
	})
	if limit <= 0 || limit > len(matches) {
		limit = len(matches)
	}
	out := make([]SearchHit, 0, limit)
	for _, m := range matches[:limit] {
		out = append(out, m.hit)
	}
	return out, nil
}

func containsTag(tags []string, tag string) bool {
	for _, t := range tags {
		if t == tag {
			return true
		}
	}
	return false
}

// Snippet window sizes. A snippet shows a little context before the match and
// never more than snippetMaxRunes runes of body text, so a very long search
// term cannot make a list row unbounded.
const (
	snippetBefore   = 30
	snippetWidth    = 140
	snippetMaxRunes = 200
)

// spanGroup is a rune range of the original text that one normalized segment
// produced. Only ranges spanning more than one original rune matter when a
// window boundary has to be snapped, so contextSnippet keeps just those.
type spanGroup struct {
	start int32
	end   int32
}

// multiRuneSpans collects the spans that cover more than one original rune, in
// order and deduplicated. Spans are produced in original-text order, so the
// result is sorted and small even for a long body, which lets callers test a
// rune boundary with a binary search instead of building a map of every span
// edge for each hit.
func multiRuneSpans(spans []normSpan) []spanGroup {
	var out []spanGroup
	for i, sp := range spans {
		if sp.end-sp.start <= 1 {
			continue
		}
		if i > 0 && sp == spans[i-1] {
			continue // several normalized runes came from the same range
		}
		out = append(out, spanGroup{start: sp.start, end: sp.end})
	}
	return out
}

// snapStartBack moves a window start back to the start of the multi-rune
// cluster that contains it, so a snippet never begins inside a base letter and
// its combining mark.
func snapStartBack(pos int, groups []spanGroup) int {
	i := sort.Search(len(groups), func(i int) bool { return int(groups[i].start) >= pos })
	if i > 0 && pos < int(groups[i-1].end) {
		return int(groups[i-1].start)
	}
	return pos
}

// snapEndForward moves a window end forward to the end of the multi-rune
// cluster that contains it.
func snapEndForward(pos int, groups []spanGroup) int {
	i := sort.Search(len(groups), func(i int) bool { return int(groups[i].end) > pos })
	if i < len(groups) && pos > int(groups[i].start) && pos < int(groups[i].end) {
		return int(groups[i].end)
	}
	return pos
}

// runeRange returns the runes [start, end) of s as a string. It walks the
// string instead of converting the whole body to []rune, so a snippet only
// allocates its own window. Invalid bytes inside the window become U+FFFD, as
// a []rune conversion would, so the snippet stays valid UTF-8.
func runeRange(s string, start, end int) string {
	if start < 0 {
		start = 0
	}
	if end <= start {
		return ""
	}
	byteStart, byteEnd := len(s), len(s)
	r := 0
	for i := range s {
		if r == start {
			byteStart = i
		}
		if r == end {
			byteEnd = i
			break
		}
		r++
	}
	if byteStart >= byteEnd {
		return ""
	}
	return string([]rune(s[byteStart:byteEnd]))
}

// contextSnippet returns a short piece of body text around the first matched
// term. When no term occurs in the body it falls back to the beginning.
func contextSnippet(body string, terms []string) string {
	body = strings.TrimSpace(body)
	if body == "" {
		return ""
	}
	lower, spans := normalizeWithSpans(body)
	pos, termLen := -1, 0
	for _, t := range terms {
		if t == "" {
			continue
		}
		if i := strings.Index(lower, t); i >= 0 && (pos < 0 || i < pos) {
			pos, termLen = i, len(t)
		}
	}
	if pos < 0 {
		return memo.Snippet(body, 140)
	}
	normStart := utf8.RuneCountInString(lower[:pos])
	normEnd := normStart + utf8.RuneCountInString(lower[pos:pos+termLen])
	if normStart >= len(spans) || len(spans) != utf8.RuneCountInString(lower) {
		return memo.Snippet(body, 140)
	}
	if normEnd > len(spans) {
		normEnd = len(spans)
	}
	runeCount := utf8.RuneCountInString(body)
	matchStart := int(spans[normStart].start)
	matchEnd := int(spans[normEnd-1].end)
	if matchStart < 0 {
		matchStart = 0
	}
	if matchStart > runeCount {
		matchStart = runeCount
	}
	if matchEnd > runeCount {
		matchEnd = runeCount
	}
	if matchEnd < matchStart {
		matchEnd = matchStart
	}

	var start, end int
	if matchEnd-matchStart >= snippetWidth {
		// A match longer than the window gets the window to itself so it is
		// never cut in the middle, up to snippetMaxRunes: a huge match is
		// shortened like any other snippet.
		start = matchStart
		end = matchStart + snippetMaxRunes
		if end > matchEnd {
			end = matchEnd
		}
		if end > runeCount {
			end = runeCount
		}
	} else {
		start = matchStart - snippetBefore
		if start < 0 {
			start = 0
		}
		end = start + snippetWidth
		if end < matchEnd {
			end = matchEnd
			start = end - snippetWidth
			if start < 0 {
				start = 0
			}
		}
		if end > runeCount {
			end = runeCount
			start = end - snippetWidth
			if start < 0 {
				start = 0
			}
		}
	}
	// Never start or end the window inside a rune cluster that normalization
	// treats as a unit (for example a base letter plus a combining mark).
	groups := multiRuneSpans(spans)
	start = snapStartBack(start, groups)
	end = snapEndForward(end, groups)
	snippet := strings.TrimSpace(runeRange(body, start, end))
	if start > 0 {
		snippet = "…" + snippet
	}
	if end < runeCount {
		snippet += "…"
	}
	return snippet
}
