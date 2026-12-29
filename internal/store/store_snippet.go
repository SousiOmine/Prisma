package store

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/SousiOmine/Prisma/internal/memo"
)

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
	runeCount := utf8.RuneCountInString(body)
	matchStart, matchEnd, ok := matchRuneRange(lower, spans, terms, runeCount)
	if !ok {
		return memo.Snippet(body, 140)
	}
	start, end := snippetWindow(matchStart, matchEnd, runeCount)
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

// matchRuneRange returns the rune range of body that the earliest term in the
// normalized text covers. ok is false when no term occurs or the span table
// does not line up with the normalized text.
func matchRuneRange(lower string, spans []normSpan, terms []string, runeCount int) (start, end int, ok bool) {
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
		return 0, 0, false
	}
	normStart := utf8.RuneCountInString(lower[:pos])
	normEnd := normStart + utf8.RuneCountInString(lower[pos:pos+termLen])
	if normStart >= len(spans) || len(spans) != utf8.RuneCountInString(lower) {
		return 0, 0, false
	}
	if normEnd > len(spans) {
		normEnd = len(spans)
	}
	start = clampRune(int(spans[normStart].start), 0, runeCount)
	end = clampRune(int(spans[normEnd-1].end), 0, runeCount)
	if end < start {
		end = start
	}
	return start, end, true
}

func clampRune(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// snippetWindow picks the rune window [start, end) shown around a match.
func snippetWindow(matchStart, matchEnd, runeCount int) (start, end int) {
	if matchEnd-matchStart >= snippetWidth {
		// A match longer than the window gets the window to itself so it is
		// never cut in the middle, up to snippetMaxRunes: a huge match is
		// shortened like any other snippet.
		end = matchStart + snippetMaxRunes
		if end > matchEnd {
			end = matchEnd
		}
		return matchStart, clampRune(end, 0, runeCount)
	}
	start = clampRune(matchStart-snippetBefore, 0, runeCount)
	end = start + snippetWidth
	if end < matchEnd {
		end = matchEnd
		start = clampRune(end-snippetWidth, 0, runeCount)
	}
	if end > runeCount {
		end = runeCount
		start = clampRune(end-snippetWidth, 0, runeCount)
	}
	return start, end
}
