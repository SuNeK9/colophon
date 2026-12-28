package reader

import (
	"strings"
	"unicode"
)

// Match is one occurrence of a search query in a chapter line. Chapter is an
// index into BookContent.Chapters, Line a body line index into its Lines, and
// Start and End the byte range of the match inside that line.
type Match struct {
	Chapter, Line, Start, End int
}

// FindMatches returns every non-overlapping occurrence of query in the book
// text, in reading order. Matching ignores case.
func FindMatches(content *BookContent, query string) []Match {
	if content == nil {
		return nil
	}
	var needle []rune
	for _, r := range strings.TrimSpace(query) {
		needle = append(needle, unicode.ToLower(r))
	}
	if len(needle) == 0 {
		return nil
	}
	var matches []Match
	for ci := range content.Chapters {
		ch := &content.Chapters[ci]
		for li, line := range ch.Lines {
			for _, span := range lineMatchSpans(line, needle) {
				matches = append(matches, Match{Chapter: ci, Line: li, Start: span[0], End: span[1]})
			}
		}
	}
	return matches
}

// lineMatchSpans finds the byte ranges of needle in one line. Each rune is
// folded on its own, so a fold never moves the byte offsets of the line.
func lineMatchSpans(line string, needle []rune) [][2]int {
	if len(needle) == 0 || len(line) == 0 {
		return nil
	}
	folded := make([]rune, 0, len(line))
	offsets := make([]int, 0, len(line)+1)
	for i, r := range line {
		offsets = append(offsets, i)
		folded = append(folded, unicode.ToLower(r))
	}
	offsets = append(offsets, len(line))
	var spans [][2]int
	for i := 0; i+len(needle) <= len(folded); {
		matched := true
		for j, want := range needle {
			if folded[i+j] != want {
				matched = false
				break
			}
		}
		if matched {
			spans = append(spans, [2]int{offsets[i], offsets[i+len(needle)]})
			i += len(needle)
			continue
		}
		i++
	}
	return spans
}
