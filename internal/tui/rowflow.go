package tui

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/aliefe04/colophon/internal/reader"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
)

// visualRow retains a width-independent source anchor. Byte offsets are in the
// sanitized semantic line, never persisted or used as EPUB character offsets.
type visualRow struct {
	text                  string
	chapter, line, offset int
	part                  int
	title                 bool
	kind                  reader.LineKind
	spans                 []reader.Span // styled byte ranges within text
	match                 []reader.Span // search highlights within text
	photo                 bool
	imageIndex            int
	imageRow              int
	hyphen                bool // display-only trailing hyphen; text has no hyphen
	indent                int  // display-only leading spaces; offset stays exact
}

type flowOptions struct {
	lineGap, paragraphGap int
	justify               bool
	imageMode             string
	imageHeight           int
	cellW, cellH          int
	search                string // active search query, highlighted in rows
	hyphenation           bool
	firstLineIndent       bool
	pageRows              int // page capacity for chapter page breaks; 0 disables
}

type readerLayout struct {
	content   *reader.BookContent
	width     int
	options   flowOptions
	rows      []visualRow
	addresses []imageAddress
}

func cleanBookText(s string) string {
	if utf8.ValidString(s) {
		clean := true
		for _, r := range s {
			if r == '\t' || r < 32 || r == 127 || (r >= 128 && r < 160) {
				clean = false
				break
			}
		}
		if clean {
			return s
		}
	}
	return strings.Map(func(r rune) rune {
		if r == '\t' {
			return ' '
		}
		if r < 32 || r == 127 || (r >= 128 && r < 160) {
			return -1
		}
		return r
	}, ansi.Strip(s))
}

// wrapSource wraps by grapheme-cell width and returns each row's source byte
// offset. Whitespace is the only content dropped at a wrap boundary.
func wrapSource(s string, width int) []visualRow {
	return wrapSourceRows(s, wrapSpec{width: width})
}

type wrapSpec struct {
	width, firstWidth int
	firstIndent       int
	hyphenate         bool
}

type graphemeCluster struct {
	start, end, width int
	blank             bool
}

// wrapSourceRows wraps like wrapSource. firstWidth narrows the first row and
// firstIndent is recorded on it for a first-line indent. hyphenate splits an
// overflowing word with a display hyphen when the row already holds at least
// four cells. Source offsets stay exact in every case.
func wrapSourceRows(s string, spec wrapSpec) []visualRow {
	rows, _ := wrapSourceRowsBuf(s, spec, nil, nil)
	return rows
}

func wrapSourceRowsBuf(s string, spec wrapSpec, clusters []graphemeCluster, rows []visualRow) ([]visualRow, []graphemeCluster) {
	s = strings.TrimSpace(cleanBookText(s))
	rows = rows[:0]
	if s == "" {
		return append(rows, visualRow{}), clusters[:0]
	}
	width := max(spec.width, 1)
	firstWidth := width
	if spec.firstWidth > 0 {
		firstWidth = max(spec.firstWidth, 1)
	}
	clusters = clusters[:0]
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			ascii = false
			break
		}
		clusters = append(clusters, graphemeCluster{i, i + 1, 1, s[i] == ' '})
	}
	if !ascii {
		clusters = clusters[:0]
		g := uniseg.NewGraphemes(s)
		for g.Next() {
			a, b := g.Positions()
			clusters = append(clusters, graphemeCluster{a, b, g.Width(), strings.TrimSpace(s[a:b]) == ""})
		}
	}
	rowWidth := firstWidth
	firstRow := true
	appendRow := func(row visualRow) {
		if firstRow {
			row.indent = spec.firstIndent
			firstRow = false
		}
		rows = append(rows, row)
		rowWidth = width
	}
	for start := 0; start < len(clusters); {
		for start < len(clusters) && clusters[start].blank {
			start++
		}
		if start == len(clusters) {
			break
		}
		end, cells, lastBlank := start, 0, -1
		for end < len(clusters) {
			c := clusters[end]
			if cells+c.width > rowWidth && end > start {
				break
			}
			cells += c.width
			if c.blank {
				lastBlank = end
			}
			end++
			if cells >= rowWidth {
				break
			}
		}
		if spec.hyphenate && end < len(clusters) && !clusters[end].blank && lastBlank > start {
			wordStart := lastBlank
			for wordStart < len(clusters) && clusters[wordStart].blank {
				wordStart++
			}
			wordEnd := wordStart
			for wordEnd < len(clusters) && !clusters[wordEnd].blank {
				wordEnd++
			}
			used, spaced := 0, 0
			for k := start; k < lastBlank; k++ {
				used += clusters[k].width
			}
			for k := start; k < wordStart && k < len(clusters); k++ {
				spaced += clusters[k].width
			}
			if used >= 4 && wordStart < wordEnd {
				word := s[clusters[wordStart].start:clusters[wordEnd-1].end]
				if head, _, ok := reader.SplitHyphen(word, rowWidth-spaced-1); ok {
					headEnd := clusters[wordStart].start + len(head)
					next := wordStart
					for next < wordEnd && clusters[next].start < headEnd {
						next++
					}
					appendRow(visualRow{
						text:   strings.TrimRight(s[clusters[start].start:headEnd], " \t"),
						offset: clusters[start].start,
						hyphen: true,
					})
					start = next
					continue
				}
			}
		}
		cut := end
		if end < len(clusters) && !clusters[end].blank && lastBlank > start {
			cut = lastBlank
		}
		if cut <= start {
			cut = start + 1
		}
		text := strings.TrimRight(s[clusters[start].start:clusters[cut-1].end], " \t")
		appendRow(visualRow{text: text, offset: clusters[start].start})
		start = cut
	}
	return rows, clusters
}

func buildReaderLayout(content *reader.BookContent, width int, options flowOptions) *readerLayout {
	var searchMatches []reader.Match
	if options.search != "" {
		searchMatches = reader.FindMatches(content, options.search)
	}
	return buildReaderLayoutWithMatches(content, width, options, searchMatches)
}

func buildReaderLayoutWithMatches(content *reader.BookContent, width int, options flowOptions, searchMatches []reader.Match) *readerLayout {
	l := &readerLayout{content: content, width: max(width, 1), options: options}
	if content == nil {
		return l
	}
	capHint := 0
	for _, ch := range content.Chapters {
		capHint += ch.TitleHeight()
		for _, text := range ch.Lines {
			rows := utf8.RuneCountInString(text)/l.width + 2 + options.paragraphGap
			if rows < 2 {
				rows = 2
			}
			capHint += rows
		}
	}
	if capHint > 0 {
		l.rows = make([]visualRow, 0, capHint)
	}
	type lineKey struct{ chapter, line int }
	matches := map[lineKey][]reader.Span{}
	if options.search != "" {
		for _, match := range searchMatches {
			key := lineKey{match.Chapter, match.Line}
			matches[key] = append(matches[key], reader.Span{Start: match.Start, End: match.End})
		}
	}
	var clusterBuf []graphemeCluster
	var rowBuf []visualRow
	for ci, ch := range content.Chapters {
		for index := range ch.Images {
			l.addresses = append(l.addresses, imageAddress{ci, index})
		}
		if options.pageRows > 0 && ci > 0 {
			pad := (options.pageRows - len(l.rows)%options.pageRows) % options.pageRows
			if pad > 0 {
				filler := visualRow{chapter: ci - 1}
				if n := len(l.rows); n > 0 && l.rows[n-1].chapter == ci-1 {
					last := l.rows[n-1]
					filler.line, filler.offset, filler.part = last.line, last.offset, last.part
				}
				for range pad {
					filler.part++
					l.rows = append(l.rows, filler)
				}
			}
		}
		if ch.TitleHeight() > 0 {
			title := truncate(cleanBookText(strings.TrimSpace(ch.Title)), max(width-4, 1))
			l.rows = append(l.rows, visualRow{text: title, chapter: ci, line: 0, title: true},
				visualRow{text: strings.Repeat("═", min(ansi.StringWidth(title)+4, width)), chapter: ci, line: 1, title: true},
				visualRow{chapter: ci, line: 2, title: true})
		}
		hasImages := len(ch.Images) > 0
		for li, text := range ch.Lines {
			if hasImages {
				l.addImages(ch, ci, ch.TitleHeight()+li, false, 0)
			}
			kind := ch.KindAt(li)
			// A quotation is indented, so it wraps narrower. Wrapping here,
			// where the indent is known, keeps one terminal row per row.
			lineWidth, firstWidth, indent := width, width, 0
			switch {
			case indentsReaderLine(kind):
				lineWidth = max(width-2, 1)
				firstWidth = lineWidth
			case kind == reader.LinePullQuote:
				lineWidth = max(width-4, 1)
				firstWidth = lineWidth
			case kind == reader.LineBody && options.firstLineIndent:
				indent = 2
				firstWidth = max(width-2, 1)
			}
			lineSpans := ch.SpansAt(li)
			lineMatches := matches[lineKey{ci, li}]
			var wrapped []visualRow
			wrapped, clusterBuf = wrapSourceRowsBuf(text, wrapSpec{
				width:       lineWidth,
				firstWidth:  firstWidth,
				firstIndent: indent,
				hyphenate:   options.hyphenation && kind == reader.LineBody,
			}, clusterBuf, rowBuf)
			rowBuf = wrapped
			for wi, row := range wrapped {
				row.chapter, row.line, row.kind = ci, ch.TitleHeight()+li, kind
				row.spans = rowSpans(lineSpans, row.offset, len(row.text))
				row.match = rowSpans(lineMatches, row.offset, len(row.text))
				if options.justify && kind == reader.LineBody && wi < len(wrapped)-1 && !row.hyphen {
					plain := row.text
					target := width - row.indent
					row.text, row.spans = justifyStyled(plain, row.spans, target)
					_, row.match = justifyStyled(plain, row.match, target)
				}
				l.rows = append(l.rows, row)
				gap := options.lineGap
				if wi == len(wrapped)-1 {
					gap += options.paragraphGap
				}
				if row.text == "" {
					gap = options.paragraphGap
				}
				for part := 1; part <= gap; part++ {
					l.rows = append(l.rows, visualRow{chapter: ci, line: row.line, offset: row.offset, part: part})
				}
			}
			if hasImages {
				l.addImages(ch, ci, ch.TitleHeight()+li, true, len(strings.TrimSpace(cleanBookText(text))))
			}
		}
	}
	return l
}

// indentsReaderLine reports whether a kind is set in from the margin, as a
// printed book indents a quotation.
func indentsReaderLine(kind reader.LineKind) bool {
	return kind == reader.LineQuote || kind == reader.LineAttribution
}

func (l *readerLayout) addImages(ch reader.Chapter, chapter, line int, after bool, offset int) {
	for index, photo := range ch.Images {
		if photo.LineOffset != line || photo.After != after {
			continue
		}
		rows := photoPlaceholderRows(photo, l.width, l.options)
		base := -(len(ch.Images)+1)*100 + index*100
		if after {
			base = 1000 + index*100
		}
		for i, text := range rows {
			l.rows = append(l.rows, visualRow{text: text, chapter: chapter, line: line, offset: offset, part: base + i, photo: true, imageIndex: index, imageRow: i})
		}
	}
}

func (l *readerLayout) index(chapter, line, offset, part int) int {
	if l == nil || len(l.rows) == 0 {
		return 0
	}
	i := sort.Search(len(l.rows), func(i int) bool {
		r := l.rows[i]
		return r.chapter > chapter || (r.chapter == chapter && (r.line > line || (r.line == line && (r.offset > offset || (r.offset == offset && r.part > part)))))
	})
	if part < 0 && i < len(l.rows) && l.rows[i].chapter == chapter && l.rows[i].line == line && l.rows[i].offset == offset {
		if i == 0 || l.rows[i-1].chapter != chapter || l.rows[i-1].line != line {
			return i
		}
	}
	return max(i-1, 0)
}

func (l *readerLayout) chapterStart(chapter int) int {
	return sort.Search(len(l.rows), func(i int) bool { return l.rows[i].chapter >= chapter })
}

// lineStart returns the first row of a chapter at or after the given virtual
// line of that chapter.
func (l *readerLayout) lineStart(chapter, line int) int {
	if len(l.rows) == 0 {
		return 0
	}
	i := sort.Search(len(l.rows), func(i int) bool {
		r := l.rows[i]
		return r.chapter > chapter || (r.chapter == chapter && r.line >= line)
	})
	return min(i, len(l.rows)-1)
}

// rowSpans clips the line's styled ranges to the byte range of one displayed
// row and rebases them to the row's own text.
func rowSpans(spans []reader.Span, offset, length int) []reader.Span {
	if len(spans) == 0 || length == 0 {
		return nil
	}
	end := offset + length
	var out []reader.Span
	for _, span := range spans {
		if span.End <= offset || span.Start >= end {
			continue
		}
		span.Start, span.End = max(span.Start, offset)-offset, min(span.End, end)-offset
		out = append(out, span)
	}
	return out
}

// justifyStyled widens a row to width by spreading the extra cells over its
// word gaps, and moves its styled ranges to the widened text.
func justifyStyled(text string, spans []reader.Span, width int) (string, []reader.Span) {
	words := strings.Fields(text)
	if len(words) < 2 {
		return text, spans
	}
	extra := max(width-ansi.StringWidth(text), 0)
	if extra == 0 {
		return text, spans
	}
	// moved maps every byte position of the old text to its new position.
	moved := make([]int, len(text)+1)
	var b strings.Builder
	b.Grow(len(text) + extra)
	cursor := 0
	for i, word := range words {
		start := strings.Index(text[cursor:], word) + cursor
		if i > 0 {
			spaces := 1 + extra/(len(words)-1)
			if i <= extra%(len(words)-1) {
				spaces++
			}
			for k := cursor; k < start; k++ {
				moved[k] = b.Len()
			}
			b.WriteString(strings.Repeat(" ", spaces))
		}
		for k := range len(word) {
			moved[start+k] = b.Len() + k
		}
		b.WriteString(word)
		cursor = start + len(word)
	}
	for k := cursor; k <= len(text); k++ {
		moved[k] = b.Len()
	}
	var shifted []reader.Span
	for _, span := range spans {
		span.Start = moved[min(span.Start, len(text))]
		span.End = moved[min(span.End, len(text))]
		if span.Start < span.End {
			shifted = append(shifted, span)
		}
	}
	return b.String(), shifted
}
