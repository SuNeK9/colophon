package reader

import (
	"net/url"
	"path"
	"strings"
)

// Chapter represents a single chapter of a book.
type Chapter struct {
	Title string
	Lines []string
	Kinds []LineKind
	// Spans holds the styled byte ranges of each line, parallel to Lines. It
	// is nil for books without styled markup, such as TXT files.
	Spans  [][]Span
	Images []EmbeddedImage
	// anchors gives the EPUB source of each body line. It is nil for books
	// without an EPUB source, and for documents whose markup could not be
	// matched to their text exactly.
	anchors *anchorTable
	// source is the EPUB content path of the chapter, such as
	// "OEBPS/ch1.xhtml". It is empty for other book formats.
	source string
	// ids maps an id attribute of the chapter document to the body line the
	// element starts on.
	ids map[string]int
}

// Span marks a styled byte range inside one body line. Start and End are byte
// offsets into the line, End exclusive. Link is the href of the enclosing
// anchor, if any.
type Span struct {
	Start, End          int
	Italic, Bold, Under bool
	Link                string
}

// titleHeight is the number of virtual lines a chapter title occupies when
// rendered: title line, decorative rule, and a blank separator. Only present
// when the chapter has a non-empty title.
const titleHeight = 3

// TitleHeight returns the number of virtual lines the title chrome occupies
// (title + rule + blank) when the chapter has a non-empty title, else 0.
// This is constant — independent of terminal width — so lineOffset mapping
// stays stable across resizes. Titles are truncated to a single line in the
// reader view to keep this guarantee.
func (c Chapter) TitleHeight() int {
	if strings.TrimSpace(c.Title) == "" {
		return 0
	}
	return titleHeight
}

// RenderedLineCount returns the total number of virtual lines the chapter
// occupies in the reader's virtual flow: title chrome (if any) + body lines.
func (c Chapter) RenderedLineCount() int {
	return c.TitleHeight() + len(c.Lines)
}

// LineKind describes how one body line of a chapter is shown. Kinds never
// change the number of lines, so saved positions and pointers stay valid.
type LineKind uint8

const (
	LineBody        LineKind = iota // ordinary paragraph text
	LineHeading                     // an in-text heading
	LineQuote                       // a block quotation
	LineAttribution                 // the source line under a quotation
	LineCaption                     // a figure or table caption
	LineEpigraph                    // a short passage set entirely in italics
	LinePullQuote                   // a quotation pulled out of the text
)

// KindAt returns the kind of a body line. Lines without a recorded kind are
// ordinary body text, which is what plain-text books have.
func (c Chapter) KindAt(index int) LineKind {
	if index < 0 || index >= len(c.Kinds) {
		return LineBody
	}
	return c.Kinds[index]
}

// SpansAt returns the styled ranges of one body line. Lines without recorded
// spans have none.
func (c Chapter) SpansAt(index int) []Span {
	if index < 0 || index >= len(c.Spans) {
		return nil
	}
	return c.Spans[index]
}

// TOCEntry is one heading of the book's table of contents. Chapter is an index
// into BookContent.Chapters. Line is the body line inside that chapter, or -1
// when the entry names only the chapter.
type TOCEntry struct {
	Title   string
	Chapter int
	Line    int
	Depth   int
}

// BookContent holds all chapters of a parsed book.
type BookContent struct {
	Title    string
	Author   string
	Format   string
	Cover    *EmbeddedImage
	Chapters []Chapter
	TOC      []TOCEntry
}

// TotalLines returns the total number of virtual lines across all chapters,
// including title chrome.
func (bc *BookContent) TotalLines() int {
	total := 0
	for _, ch := range bc.Chapters {
		total += ch.RenderedLineCount()
	}
	return total
}

// ChapterStartLine returns the virtual line index where a chapter starts
// (i.e. its title line, or first body line if untitled).
func (bc *BookContent) ChapterStartLine(chapterIdx int) int {
	start := 0
	for i := 0; i < chapterIdx; i++ {
		start += bc.Chapters[i].RenderedLineCount()
	}
	return start
}

// PositionToChapter converts a global virtual line position to chapter index
// and line within that chapter.
func (bc *BookContent) PositionToChapter(globalLine int) (chapterIdx int, lineInChapter int) {
	current := 0
	for i, ch := range bc.Chapters {
		rendered := ch.RenderedLineCount()
		if globalLine < current+rendered {
			return i, globalLine - current
		}
		current += rendered
	}
	// Fallback to last position
	if len(bc.Chapters) > 0 {
		lastIdx := len(bc.Chapters) - 1
		return lastIdx, bc.Chapters[lastIdx].RenderedLineCount() - 1
	}
	return 0, 0
}

// LocateFraction returns the chapter and virtual line offset at a whole
// percentage of the book. It is the inverse of CalculatePercent, and it is used
// when a bookmark has only a percentage.
func (bc *BookContent) LocateFraction(percent int) (chapterIdx, lineOffset int) {
	total := bc.TotalLines()
	if total == 0 {
		return 0, 0
	}
	percent = min(max(percent, 0), 100)
	global := min(percent*total/100, total-1)
	return bc.PositionToChapter(global)
}

// ResolveLink maps a link href found in a chapter to the chapter and body line
// it names. href may be a same-chapter fragment, a relative path with an
// optional fragment, or a percent-encoded path. External links and links to
// documents that are not readable chapters report ok=false. A link without a
// fragment, or with a fragment the target document does not have, resolves to
// line -1, the start of the chapter.
func (bc *BookContent) ResolveLink(fromChapter int, href string) (chapter, line int, ok bool) {
	if bc == nil || fromChapter < 0 || fromChapter >= len(bc.Chapters) {
		return 0, 0, false
	}
	href = strings.TrimSpace(href)
	if href == "" || externalLink(href) {
		return 0, 0, false
	}
	source := bc.Chapters[fromChapter].source
	if source == "" {
		return 0, 0, false
	}
	pathPart, fragment, _ := strings.Cut(href, "#")
	if decoded, err := url.PathUnescape(pathPart); err == nil {
		pathPart = decoded
	}
	if decoded, err := url.PathUnescape(fragment); err == nil {
		fragment = decoded
	}
	target := fromChapter
	if pathPart != "" {
		want := path.Clean(path.Join(path.Dir(source), pathPart))
		target = -1
		for i, ch := range bc.Chapters {
			if ch.source != "" && path.Clean(ch.source) == want {
				target = i
				break
			}
		}
		if target < 0 {
			base := path.Base(want)
			matches := 0
			for i, ch := range bc.Chapters {
				if ch.source == "" || path.Base(path.Clean(ch.source)) != base {
					continue
				}
				target = i
				matches++
			}
			if matches != 1 {
				return 0, 0, false
			}
		}
	}
	if fragment == "" {
		return target, -1, true
	}
	if line, ok := bc.Chapters[target].ids[fragment]; ok {
		return target, line, true
	}
	return target, -1, true
}

// externalLink reports whether href names a resource outside the book, such
// as http:, https:, mailto: or tel:. A colon before any path, query or
// fragment character starts a scheme.
func externalLink(href string) bool {
	if strings.Contains(href, "://") {
		return true
	}
	for i := range len(href) {
		switch href[i] {
		case '/', '?', '#':
			return false
		case ':':
			if i == 0 || !isSchemeStart(href[0]) {
				return false
			}
			for j := 1; j < i; j++ {
				if !isSchemeChar(href[j]) {
					return false
				}
			}
			return true
		}
	}
	return false
}

func isSchemeStart(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isSchemeChar(c byte) bool {
	return isSchemeStart(c) || c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.'
}

// WrapLine breaks a long line into multiple lines of maxWidth (rune-based,
// Unicode-safe). Words are kept whole; breaks happen at the last space before
// maxWidth. If no space is found, the line is force-broken at maxWidth.
func WrapLine(line string, maxWidth int) []string {
	line = strings.TrimSpace(line)
	if line == "" {
		return []string{""}
	}
	if maxWidth <= 0 {
		return []string{line}
	}

	runes := []rune(line)
	if len(runes) <= maxWidth {
		return []string{string(runes)}
	}

	var lines []string
	for len(runes) > maxWidth {
		idx := maxWidth
		// Find last space at or before maxWidth
		for i := maxWidth; i > 0; i-- {
			if runes[i] == ' ' {
				idx = i
				break
			}
		}
		// No space found — force break at maxWidth
		if idx == 0 || (idx == maxWidth && runes[maxWidth] != ' ') {
			idx = maxWidth
		}
		lines = append(lines, string(runes[:idx]))
		runes = runes[idx:]
		// Trim leading spaces on the remainder
		for len(runes) > 0 && runes[0] == ' ' {
			runes = runes[1:]
		}
	}
	if len(runes) > 0 {
		lines = append(lines, string(runes))
	}
	return lines
}
