package reader

import (
	"strings"
	"unicode"
	"unicode/utf8"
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
	asciiNeedle := true
	needleASCII := make([]byte, len(needle))
	for i, r := range needle {
		if r >= utf8.RuneSelf {
			asciiNeedle = false
			break
		}
		needleASCII[i] = byte(r)
	}
	var matches []Match
	var fold foldScratch
	for ci := range content.Chapters {
		ch := &content.Chapters[ci]
		for li, line := range ch.Lines {
			if asciiNeedle && isASCII(line) {
				matches = appendMatchesASCII(matches, ci, li, line, needleASCII)
				continue
			}
			matches = appendMatchesFold(matches, ci, li, line, needle, &fold)
		}
	}
	return matches
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func appendMatchesASCII(matches []Match, chapter, line int, s string, needle []byte) []Match {
	if len(needle) == 0 || len(s) == 0 {
		return matches
	}
	for i := 0; i+len(needle) <= len(s); {
		matched := true
		for j, want := range needle {
			c := s[i+j]
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			if c != want {
				matched = false
				break
			}
		}
		if matched {
			matches = append(matches, Match{Chapter: chapter, Line: line, Start: i, End: i + len(needle)})
			i += len(needle)
			continue
		}
		i++
	}
	return matches
}

type foldScratch struct {
	folded  []rune
	offsets []int
}

// appendMatchesFold folds one line rune by rune into scratch buffers and appends
// its non-overlapping matches. Each rune is folded on its own, so a fold never
// moves the byte offsets of the line.
func appendMatchesFold(matches []Match, chapter, line int, s string, needle []rune, scratch *foldScratch) []Match {
	if len(needle) == 0 || len(s) == 0 {
		return matches
	}
	scratch.folded = scratch.folded[:0]
	scratch.offsets = scratch.offsets[:0]
	for i, r := range s {
		scratch.offsets = append(scratch.offsets, i)
		scratch.folded = append(scratch.folded, unicode.ToLower(r))
	}
	scratch.offsets = append(scratch.offsets, len(s))
	folded := scratch.folded
	offsets := scratch.offsets
	for i := 0; i+len(needle) <= len(folded); {
		matched := true
		for j, want := range needle {
			if folded[i+j] != want {
				matched = false
				break
			}
		}
		if matched {
			matches = append(matches, Match{Chapter: chapter, Line: line, Start: offsets[i], End: offsets[i+len(needle)]})
			i += len(needle)
			continue
		}
		i++
	}
	return matches
}
