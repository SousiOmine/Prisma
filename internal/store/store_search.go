package store

import (
	"sort"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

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
