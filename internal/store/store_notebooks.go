package store

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/SousiOmine/Prisma/internal/memo"
)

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
