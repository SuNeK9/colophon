package tui

import (
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/aliefe04/colophon/internal/config"
	"github.com/aliefe04/colophon/internal/reader"
	"github.com/charmbracelet/x/ansi"
)

var numberedWord = regexp.MustCompile(`WORD\d{3}`)

func numberedReader() readerModel {
	var words []string
	for i := 1; i <= 360; i++ {
		words = append(words, fmt.Sprintf("WORD%03d", i))
	}
	return newReaderModel(&reader.BookContent{Chapters: []reader.Chapter{{Lines: []string{strings.Join(words, " ")}}, {Title: "Next chapter", Lines: []string{"CHAPTER_SEAM"}}}}, "numbered", "Numbered", nil, 44, 14)
}

func TestPageTurnsCoverLongParagraphExactlyOnce(t *testing.T) {
	m := numberedReader()
	var got []string
	seam := false
	for range 100 {
		view := m.render()
		assertFits(t, view, 44, 14)
		got = append(got, numberedWord.FindAllString(ansi.Strip(view), -1)...)
		seam = seam || strings.Contains(view, "CHAPTER_SEAM")
		before := m.rowIndex()
		m.pageDown()
		if before == m.rowIndex() {
			break
		}
	}
	var want []string
	for i := 1; i <= 360; i++ {
		want = append(want, fmt.Sprintf("WORD%03d", i))
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("page turns lost or repeated words: got %d ordered words, want360", len(got))
	}
	if !seam {
		t.Fatal("page turns did not expose the next chapter")
	}
}

func TestPageBackRestoresPassageAndLineMoveDoesNotSkipParagraph(t *testing.T) {
	m := numberedReader()
	first := numberedWord.FindAllString(m.render(), -1)
	m.pageDown()
	m.pageUp()
	if got := numberedWord.FindAllString(m.render(), -1); !reflect.DeepEqual(got, first) {
		t.Fatal("forward/back changed the visible passage")
	}
	m.scrollDown(1)
	got := numberedWord.FindAllString(m.render(), -1)
	if len(got) == 0 || got[0] != "WORD006" {
		t.Fatalf("line move skipped the wrapped paragraph: first words %v", got[:min(3, len(got))])
	}
}

func TestResizeKeepsTheSourcePassage(t *testing.T) {
	m := numberedReader()
	m.pageDown()
	word := numberedWord.FindString(m.render())
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 64, Height: 18})
	m = updated.(readerModel)
	assertContains(t, m.render(), word)
	assertFits(t, m.render(), 64, 18)
	updated, _ = m.Update(tea.WindowSizeMsg{Width: 20, Height: 8})
	m = updated.(readerModel)
	assertContains(t, m.render(), word)
	assertFits(t, m.render(), 20, 8)
}

func TestPageCoverageAccountsForCloudStatusRows(t *testing.T) {
	m := numberedReader()
	m.note = &cloudStatus{body: "Cloud timed out. C:retry", brief: "Cloud timed out", isErr: true}
	var got []string
	for range 100 {
		got = append(got, numberedWord.FindAllString(m.render(), -1)...)
		before := m.rowIndex()
		m.pageDown()
		if before == m.rowIndex() {
			break
		}
	}
	if len(got) != 360 {
		t.Fatalf("Cloud status caused lost/repeated text: got%d words", len(got))
	}
	for i, word := range got {
		if word != fmt.Sprintf("WORD%03d", i+1) {
			t.Fatalf("word%d=%s", i, word)
		}
	}
}

func TestGraphemeWrapPreservesWideAndCombiningText(t *testing.T) {
	input := strings.Repeat("界🙂e\u0301", 30)
	rows := wrapSource(input, 16)
	var rebuilt strings.Builder
	for _, row := range rows {
		if ansi.StringWidth(row.text) > 16 {
			t.Fatalf("row exceeds16cells: %q", row.text)
		}
		rebuilt.WriteString(row.text)
	}
	if rebuilt.String() != input {
		t.Fatal("wrapping lost or split the original grapheme text")
	}
	if got := cleanBookText("before\x1b[31mred\x1b[0mafter\x07"); got != "beforeredafter" {
		t.Fatalf("unsafe terminal controls retained: %q", got)
	}
}

func TestWrappedMovementIsNotAnUnchangedCloudBookmark(t *testing.T) {
	m := numberedReader()
	m.attach(nil, &resumePoint{source: sourceCloud})
	m.scrollDown(1)
	if m.unmoved() {
		t.Fatal("moving inside a paragraph was treated as an unchanged Cloud bookmark")
	}
	if m.position().LineOffset != 0 {
		t.Fatal("wrapped-row movement changed the persisted paragraph coordinate")
	}
}

// styledReader is one chapter whose lines carry the kinds that the device
// shows differently.
func styledReader() readerModel {
	return newReaderModel(&reader.BookContent{Chapters: []reader.Chapter{{
		Title: "Chapter Seven",
		Lines: []string{
			"A Bold Heading", "",
			"An epigraph line.", "— The Mirror",
			"Body text on the page.",
			"A quoted passage.", "— Someone Else",
			"A caption line.",
		},
		Kinds: []reader.LineKind{
			reader.LineHeading, reader.LineBody,
			reader.LineEpigraph, reader.LineAttribution,
			reader.LineBody,
			reader.LineQuote, reader.LineAttribution,
			reader.LineCaption,
		},
	}}}, "styled", "The Mirror", nil, 80, 24)
}

func TestReaderPlacesStyledLinesLikeTheDevice(t *testing.T) {
	m := styledReader()
	p := config.DefaultPreferences()
	p.ShowHeader = false
	m.applyPreferences(p)
	column := m.contentWidth()
	margin := max((80-column)/2, 0)
	centred := func(text string) int { return margin + max((column-lipgloss.Width(text))/2, 0) }
	rows := strings.Split(m.render(), "\n")
	row := func(marker string) string {
		for _, candidate := range rows {
			if line := ansi.Strip(candidate); strings.Contains(line, marker) {
				return line
			}
		}
		t.Fatalf("row %q is not on the page", marker)
		return ""
	}
	lead := func(line string) int { return len(line) - len(strings.TrimLeft(line, " ")) }

	// A heading and body text stay at the margin, a quotation is indented two
	// cells, and an epigraph, a source line and a caption are centred.
	if got, want := lead(row("A Bold Heading")), margin; got != want {
		t.Errorf("heading starts at %d, want the margin %d", got, want)
	}
	if got, want := lead(row("Body text on the page.")), margin; got != want {
		t.Errorf("body starts at %d, want the margin %d", got, want)
	}
	if got, want := lead(row("A quoted passage.")), margin+2; got != want {
		t.Errorf("quotation starts at %d, want %d", got, want)
	}
	for _, marker := range []string{"An epigraph line.", "— The Mirror", "— Someone Else", "A caption line."} {
		if got, want := lead(row(marker)), centred(marker); got != want {
			t.Errorf("%q starts at %d, want the centre %d", marker, got, want)
		}
	}
}

func TestInlineSpansFollowWrapAndJustify(t *testing.T) {
	phrase := "alpha beta gamma delta"
	line := "lead " + phrase + " end"
	start := strings.Index(line, phrase)
	content := &reader.BookContent{Chapters: []reader.Chapter{{
		Lines: []string{line},
		Spans: [][]reader.Span{{{Start: start, End: start + len(phrase), Italic: true}}},
	}}}
	phraseWords := strings.Fields(phrase)
	for _, justify := range []bool{false, true} {
		layout := buildReaderLayout(content, 14, flowOptions{justify: justify})
		nonEmpty := 0
		for _, row := range layout.rows {
			if row.text == "" {
				continue
			}
			for _, word := range strings.Fields(row.text) {
				index := strings.Index(row.text, word)
				covered := false
				for _, span := range row.spans {
					if span.Start <= index && index+len(word) <= span.End {
						if !span.Italic {
							t.Errorf("justify=%v: covered word %q has a non-italic span %+v", justify, word, span)
						}
						covered = true
					}
				}
				if want := slices.Contains(phraseWords, word); covered != want {
					t.Errorf("justify=%v: row %q word %q covered=%v, want %v", justify, row.text, word, covered, want)
				}
			}
			nonEmpty++
		}
		if nonEmpty != 3 {
			t.Fatalf("justify=%v: wrapped into %d rows, want 3", justify, nonEmpty)
		}
		if justify {
			for _, row := range layout.rows {
				if row.text == "" || row.text == "delta end" {
					continue
				}
				if got := ansi.StringWidth(row.text); got != 14 {
					t.Errorf("justified row %q is %d cells wide, want 14", row.text, got)
				}
			}
		}
	}
}

func tocReader() readerModel {
	return newReaderModel(&reader.BookContent{
		Chapters: []reader.Chapter{
			{Title: "One", Lines: []string{"Line one.", "Line two."}},
			{Title: "Two", Lines: []string{"Line A.", "Line B.", "Line C."}},
		},
		TOC: []reader.TOCEntry{
			{Title: "Chapter One", Chapter: 0, Line: -1, Depth: 0},
			{Title: "Section A", Chapter: 1, Line: 1, Depth: 1},
		},
	}, "toc", "TOC Book", nil, 60, 16)
}

func TestTOCListsEntriesAndJumpsToTheTargetLine(t *testing.T) {
	m := tocReader()
	updated, _ := m.Update(runeKey("t"))
	m = updated.(readerModel)
	if !m.showTOC {
		t.Fatal("t did not open the contents")
	}
	view := ansi.Strip(m.render())
	assertContains(t, view, "Contents")
	assertContains(t, view, "Chapter One")
	assertContains(t, view, "Section A")
	if m.tocCursor != 0 {
		t.Fatalf("cursor = %d, want the entry of the current chapter", m.tocCursor)
	}
	updated, _ = m.Update(runeKey("j"))
	m = updated.(readerModel)
	if m.tocCursor != 1 {
		t.Fatalf("j moved the cursor to %d, want 1", m.tocCursor)
	}
	updated, _ = m.Update(enterKey)
	m = updated.(readerModel)
	if m.showTOC {
		t.Fatal("enter did not close the contents")
	}
	if m.chapterIdx != 1 {
		t.Fatalf("jumped to chapter %d, want 1", m.chapterIdx)
	}
	page := ansi.Strip(m.render())
	assertContains(t, page, "Line B.")
	if strings.Contains(page, "Line A.") {
		t.Fatal("jump landed before the target line")
	}
}

func TestTOCClosesWithoutMoving(t *testing.T) {
	m := tocReader()
	updated, _ := m.Update(runeKey("t"))
	m = updated.(readerModel)
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	m = updated.(readerModel)
	if m.showTOC || m.chapterIdx != 0 {
		t.Fatalf("esc left the contents open=%v or moved to chapter %d", m.showTOC, m.chapterIdx)
	}
}

func TestEmptyTOCShowsMessage(t *testing.T) {
	m := newReaderModel(&reader.BookContent{Chapters: []reader.Chapter{{Title: "One", Lines: []string{"Text."}}}}, "empty-toc", "Book", nil, 60, 16)
	updated, _ := m.Update(runeKey("t"))
	m = updated.(readerModel)
	if !m.showTOC {
		t.Fatal("t did not open the contents view")
	}
	assertContains(t, ansi.Strip(m.render()), "no table of contents")
}

func searchReader() readerModel {
	return newReaderModel(&reader.BookContent{Chapters: []reader.Chapter{
		{Title: "One", Lines: []string{"Alpha beta gamma.", "Delta beta.", "Epsilon."}},
		{Title: "Two", Lines: []string{"Beta again.", "Zeta."}},
	}}, "search", "Search Book", nil, 60, 16)
}

// typeQuery presses "/" and then each rune of query.
func typeQuery(t *testing.T, m readerModel, query string) readerModel {
	t.Helper()
	updated, _ := m.Update(runeKey("/"))
	m = updated.(readerModel)
	if !m.searchMode {
		t.Fatal("/ did not open the search prompt")
	}
	for _, r := range query {
		updated, _ = m.Update(runeKey(string(r)))
		m = updated.(readerModel)
	}
	if m.searchInput != query {
		t.Fatalf("typed query = %q, want %q", m.searchInput, query)
	}
	return m
}

func TestSearchJumpsToFirstMatchAndHighlightsIt(t *testing.T) {
	m := typeQuery(t, searchReader(), "beta")
	if !strings.Contains(ansi.Strip(m.render()), "Find: beta") {
		t.Fatalf("the prompt does not show the typed query:\n%s", ansi.Strip(m.render()))
	}
	updated, _ := m.Update(enterKey)
	m = updated.(readerModel)
	if m.searchMode {
		t.Fatal("enter did not close the search prompt")
	}
	if m.searchQuery != "beta" || len(m.searchMatches) != 3 || m.searchIndex != 0 {
		t.Fatalf("search state query=%q matches=%d index=%d, want beta, 3, 0", m.searchQuery, len(m.searchMatches), m.searchIndex)
	}
	page := ansi.Strip(m.render())
	assertContains(t, page, "Alpha beta gamma.")
	found := false
	for _, row := range m.layout.rows {
		if row.line == m.content.Chapters[0].TitleHeight() && row.text == "Alpha beta gamma." {
			for _, span := range row.match {
				if row.text[span.Start:span.End] == "beta" {
					found = true
				}
			}
		}
	}
	if !found {
		t.Fatal("the page row does not carry a highlight over beta")
	}
}

func TestSearchStepsThroughMatchesAndWraps(t *testing.T) {
	m := typeQuery(t, searchReader(), "beta")
	updated, _ := m.Update(enterKey)
	m = updated.(readerModel)

	updated, _ = m.Update(runeKey("]"))
	m = updated.(readerModel)
	if m.searchIndex != 1 || m.chapterIdx != 0 {
		t.Fatalf("] went to match %d chapter %d, want match 1 in chapter 0", m.searchIndex, m.chapterIdx)
	}
	assertContains(t, ansi.Strip(m.render()), "2 of 3 matches")

	updated, _ = m.Update(runeKey("]"))
	m = updated.(readerModel)
	if m.searchIndex != 2 || m.chapterIdx != 1 {
		t.Fatalf("] went to match %d chapter %d, want match 2 in chapter 1", m.searchIndex, m.chapterIdx)
	}
	assertContains(t, ansi.Strip(m.render()), "Beta again.")

	updated, _ = m.Update(runeKey("]"))
	m = updated.(readerModel)
	if m.searchIndex != 0 || m.chapterIdx != 0 {
		t.Fatalf("] wrapped to match %d chapter %d, want match 0 in chapter 0", m.searchIndex, m.chapterIdx)
	}

	updated, _ = m.Update(runeKey("["))
	m = updated.(readerModel)
	if m.searchIndex != 2 || m.chapterIdx != 1 {
		t.Fatalf("[ wrapped to match %d chapter %d, want match 2 in chapter 1", m.searchIndex, m.chapterIdx)
	}
}

func TestSearchStartsAtOrAfterTheCurrentPassage(t *testing.T) {
	m := searchReader()
	m.ensureLayout()
	secondLine := m.content.Chapters[0].TitleHeight() + 1
	m.setRow(m.layout.lineStart(0, secondLine))
	m = typeQuery(t, m, "beta")
	updated, _ := m.Update(enterKey)
	m = updated.(readerModel)
	if m.searchIndex != 1 || m.chapterIdx != 0 {
		t.Fatalf("search from the second line chose match %d chapter %d, want match 1 in chapter 0", m.searchIndex, m.chapterIdx)
	}
}

func TestSearchReportsNoMatchesAndClearsWithEsc(t *testing.T) {
	m := typeQuery(t, searchReader(), "nothing")
	updated, _ := m.Update(enterKey)
	m = updated.(readerModel)
	if len(m.searchMatches) != 0 || m.searchIndex != -1 {
		t.Fatalf("missing query gave matches=%d index=%d", len(m.searchMatches), m.searchIndex)
	}
	assertContains(t, ansi.Strip(m.render()), "No matches")

	m = typeQuery(t, searchReader(), "beta")
	updated, _ = m.Update(enterKey)
	m = updated.(readerModel)
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	m = updated.(readerModel)
	if m.searchQuery != "" || len(m.searchMatches) != 0 || m.searchIndex != -1 {
		t.Fatalf("esc left search state query=%q matches=%d index=%d", m.searchQuery, len(m.searchMatches), m.searchIndex)
	}
	for _, row := range m.layout.rows {
		if len(row.match) != 0 {
			t.Fatalf("cleared search left a highlight on %q", row.text)
		}
	}
}

func TestEmptySearchQueryClearsHighlights(t *testing.T) {
	m := typeQuery(t, searchReader(), "beta")
	updated, _ := m.Update(enterKey)
	m = updated.(readerModel)
	updated, _ = m.Update(runeKey("/"))
	m = updated.(readerModel)
	if m.searchInput != "beta" {
		t.Fatalf("reopening the prompt gave %q, want the previous query", m.searchInput)
	}
	for range len("beta") {
		updated, _ = m.Update(backspaceKey)
		m = updated.(readerModel)
	}
	updated, _ = m.Update(enterKey)
	m = updated.(readerModel)
	if m.searchQuery != "" || len(m.searchMatches) != 0 {
		t.Fatalf("empty query left search state query=%q matches=%d", m.searchQuery, len(m.searchMatches))
	}
}
