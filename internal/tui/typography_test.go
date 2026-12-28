package tui

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/aliefe04/colophon/internal/config"
	"github.com/aliefe04/colophon/internal/reader"
	"github.com/charmbracelet/x/ansi"
)

func rowTexts(rows []visualRow) []string {
	texts := make([]string, 0, len(rows))
	for _, row := range rows {
		texts = append(texts, row.text)
	}
	return texts
}

func snapshotPalette() func() {
	accent, text, muted, faint := colorAccent, colorText, colorMuted, colorFaint
	selection, background, success, errColor := colorSelection, colorBackground, colorSuccess, colorError
	readTextColor, readDimColor := colorReadText, colorReadDim
	return func() {
		colorAccent, colorText, colorMuted, colorFaint = accent, text, muted, faint
		colorSelection, colorBackground, colorSuccess, colorError = selection, background, success, errColor
		colorReadText, colorReadDim = readTextColor, readDimColor
		applyStyles()
	}
}

func TestTerminalThemeUsesTerminalPalette(t *testing.T) {
	defer snapshotPalette()()
	applyTheme(config.Preferences{Theme: "terminal"})

	if colorText != nil {
		t.Errorf("terminal colorText = %v, want nil for the terminal default foreground", colorText)
	}
	if colorReadText != nil {
		t.Errorf("terminal colorReadText = %v, want nil", colorReadText)
	}
	if colorBackground != nil {
		t.Errorf("terminal colorBackground = %v, want nil", colorBackground)
	}
	if colorAccent != lipgloss.Color("3") {
		t.Errorf("terminal colorAccent = %v, want ANSI 3", colorAccent)
	}
	if colorMuted != lipgloss.Color("8") {
		t.Errorf("terminal colorMuted = %v, want ANSI 8", colorMuted)
	}
	if colorFaint != lipgloss.Color("8") {
		t.Errorf("terminal colorFaint = %v, want ANSI 8", colorFaint)
	}
	if colorSelection != lipgloss.Color("8") {
		t.Errorf("terminal colorSelection = %v, want ANSI 8", colorSelection)
	}
	if colorSuccess != lipgloss.Color("2") {
		t.Errorf("terminal colorSuccess = %v, want ANSI 2", colorSuccess)
	}
	if colorError != lipgloss.Color("1") {
		t.Errorf("terminal colorError = %v, want ANSI 1", colorError)
	}
	if colorReadDim != lipgloss.Color("8") {
		t.Errorf("terminal colorReadDim = %v, want ANSI 8", colorReadDim)
	}
	if got := textStyle.GetForeground(); got != (lipgloss.NoColor{}) {
		t.Errorf("terminal textStyle foreground = %v, want unset", got)
	}
	if got := readText.GetForeground(); got != (lipgloss.NoColor{}) {
		t.Errorf("terminal readText foreground = %v, want unset", got)
	}
	if got := readPullQuote.GetForeground(); got != (lipgloss.NoColor{}) {
		t.Errorf("terminal readPullQuote foreground = %v, want unset", got)
	}
	if readDim.GetForeground() != lipgloss.Color("8") {
		t.Errorf("terminal readDim foreground = %v, want ANSI 8", readDim.GetForeground())
	}
	if readChapter.GetForeground() != lipgloss.Color("3") {
		t.Errorf("terminal readChapter foreground = %v, want ANSI 3", readChapter.GetForeground())
	}

	applyTheme(config.Preferences{Theme: "dark", Accent: "blue"})
	if colorText == nil || colorAccent == nil {
		t.Fatal("dark theme did not restore explicit colours")
	}
}

func TestPullQuoteRowsAreCentredBoldAndWrapNarrow(t *testing.T) {
	if !readPullQuote.GetBold() {
		t.Fatal("readPullQuote is not bold")
	}

	content := &reader.BookContent{Chapters: []reader.Chapter{{
		Lines: []string{"A short pull quote.", "Plain body line."},
		Kinds: []reader.LineKind{reader.LinePullQuote, reader.LineBody},
	}}}
	m := newReaderModel(content, "pull-quote", "Pull Quote", nil, 80, 24)
	p := config.DefaultPreferences()
	p.ShowHeader = false
	m.applyPreferences(p)
	column := m.contentWidth()
	margin := max((80-column)/2, 0)
	wantLead := margin + max((column-lipgloss.Width("A short pull quote."))/2, 0)
	found := false
	for _, row := range strings.Split(ansi.Strip(m.render()), "\n") {
		if !strings.Contains(row, "A short pull quote.") {
			continue
		}
		found = true
		if lead := len(row) - len(strings.TrimLeft(row, " ")); lead != wantLead {
			t.Errorf("pull quote starts at %d, want the centre %d", lead, wantLead)
		}
	}
	if !found {
		t.Fatal("pull quote row is not on the page")
	}
	plainContent := &reader.BookContent{Chapters: []reader.Chapter{{
		Lines: []string{"A short pull quote.", "Plain body line."},
	}}}
	if plainRows := buildReaderLayout(plainContent, column, flowOptions{}); len(plainRows.rows) != len(m.layout.rows) {
		t.Fatalf("pull quote class changed the row count from %d to %d", len(plainRows.rows), len(m.layout.rows))
	}

	long := "A pull quote that is long enough to wrap across several narrow rows in the reading column."
	wide := buildReaderLayout(&reader.BookContent{Chapters: []reader.Chapter{{
		Lines: []string{long},
		Kinds: []reader.LineKind{reader.LinePullQuote},
	}}}, 30, flowOptions{})
	want := wrapSource(long, 26)
	if len(wide.rows) != len(want) {
		t.Fatalf("pull quote wrapped into %d rows, want %d: %q", len(wide.rows), len(want), rowTexts(wide.rows))
	}
	for _, row := range wide.rows {
		if row.kind != reader.LinePullQuote {
			t.Fatalf("row kind = %v, want pull quote", row.kind)
		}
		if w := ansi.StringWidth(row.text); w > 26 {
			t.Errorf("pull quote row %q is %d cells, want at most 26", row.text, w)
		}
	}
}

func TestHyphenationSplitsOverflowingWordAndKeepsOffsets(t *testing.T) {
	line := "tiny photograph"
	content := &reader.BookContent{Chapters: []reader.Chapter{{Lines: []string{line}}}}

	plain := buildReaderLayout(content, 12, flowOptions{})
	if len(plain.rows) != 2 || plain.rows[0].text != "tiny" || plain.rows[1].text != "photograph" {
		t.Fatalf("default wrap rows = %q, want [tiny photograph] on two rows", rowTexts(plain.rows))
	}
	for _, row := range plain.rows {
		if row.hyphen {
			t.Fatal("default wrapping marked a row hyphenated")
		}
	}

	layout := buildReaderLayout(content, 12, flowOptions{hyphenation: true})
	if len(layout.rows) != 2 {
		t.Fatalf("hyphenated wrap has %d rows, want 2: %q", len(layout.rows), rowTexts(layout.rows))
	}
	if !layout.rows[0].hyphen || layout.rows[0].text != "tiny photog" {
		t.Fatalf("first row = %q hyphen=%v, want tiny photog", layout.rows[0].text, layout.rows[0].hyphen)
	}
	if layout.rows[1].hyphen || layout.rows[1].text != "raph" {
		t.Fatalf("second row = %q hyphen=%v, want raph", layout.rows[1].text, layout.rows[1].hyphen)
	}
	if layout.rows[0].offset != 0 || layout.rows[1].offset != 11 {
		t.Fatalf("offsets = %d,%d, want 0,11", layout.rows[0].offset, layout.rows[1].offset)
	}
	var rebuilt strings.Builder
	for _, row := range layout.rows {
		if row.offset < 0 || row.offset+len(row.text) > len(line) {
			t.Fatalf("row %q offset %d is outside the source line", row.text, row.offset)
		}
		if line[row.offset:row.offset+len(row.text)] != row.text {
			t.Fatalf("row %q does not match the source at offset %d", row.text, row.offset)
		}
		rebuilt.WriteString(line[row.offset : row.offset+len(row.text)])
	}
	if rebuilt.String() != line {
		t.Fatalf("hyphenated rows lost text: got %q, want %q", rebuilt.String(), line)
	}

	short := buildReaderLayout(&reader.BookContent{Chapters: []reader.Chapter{{
		Lines: []string{"one photograph"},
	}}}, 12, flowOptions{hyphenation: true})
	if len(short.rows) == 0 || short.rows[0].hyphen || short.rows[0].text != "one" {
		t.Fatalf("short row was hyphenated: %+v", short.rows[:min(1, len(short.rows))])
	}

	m := newReaderModel(content, "hyphen", "Hyphen", nil, 40, 14)
	p := config.DefaultPreferences()
	p.ReadingWidth = 12
	p.ShowHeader = false
	m.applyPreferences(p)
	assertNotContains(t, m.render(), "tiny photog-")
	p.Hyphenation = true
	m.applyPreferences(p)
	marked := false
	for _, row := range m.layout.rows {
		if row.hyphen {
			marked = true
		}
	}
	if !marked {
		t.Fatal("enabling hyphenation did not relayout the reader")
	}
	assertContains(t, ansi.Strip(m.render()), "tiny photog-")
}

func TestFirstLineIndentShiftsAndNarrowsFirstRow(t *testing.T) {
	line := "one two three four five six seven eight nine ten"
	content := &reader.BookContent{Chapters: []reader.Chapter{{Lines: []string{line}}}}
	plain := buildReaderLayout(content, 14, flowOptions{})
	indented := buildReaderLayout(content, 14, flowOptions{firstLineIndent: true})
	if len(plain.rows) == 0 || plain.rows[0].text != "one two three" {
		t.Fatalf("plain first row = %q, want one two three", plain.rows[0].text)
	}
	if len(indented.rows) == 0 || indented.rows[0].indent != 2 || indented.rows[0].text != "one two" {
		t.Fatalf("indented first row = %q indent=%d, want one two indent 2", indented.rows[0].text, indented.rows[0].indent)
	}
	if w := ansi.StringWidth(indented.rows[0].text); w > 12 {
		t.Fatalf("indented first row is %d cells wide, want at most 12", w)
	}
	var joined strings.Builder
	for i, row := range indented.rows {
		if row.text == "" {
			continue
		}
		if i > 0 && row.indent != 0 {
			t.Errorf("continuation row %q has indent %d, want 0", row.text, row.indent)
		}
		if row.offset < 0 || row.offset+len(row.text) > len(line) || line[row.offset:row.offset+len(row.text)] != row.text {
			t.Fatalf("row %q does not match the source at offset %d", row.text, row.offset)
		}
		joined.WriteString(strings.ReplaceAll(row.text, " ", ""))
	}
	if joined.String() != strings.ReplaceAll(line, " ", "") {
		t.Fatalf("indented rows lost text: got %q", joined.String())
	}

	justified := buildReaderLayout(&reader.BookContent{Chapters: []reader.Chapter{{
		Lines: []string{"aa bb cc dd ee ff gg hh"},
	}}}, 18, flowOptions{justify: true, firstLineIndent: true})
	if len(justified.rows) == 0 || justified.rows[0].indent != 2 {
		t.Fatalf("justified indented first row = %+v, want indent 2", justified.rows[:min(1, len(justified.rows))])
	}
	if got := ansi.StringWidth(justified.rows[0].text); got != 16 {
		t.Fatalf("justified indented first row is %d cells wide, want width-indent 16", got)
	}

	m := newReaderModel(&reader.BookContent{Chapters: []reader.Chapter{{
		Lines: []string{strings.Repeat("alpha ", 12)},
	}}}, "indent", "Indent", nil, 80, 24)
	p := config.DefaultPreferences()
	p.ShowHeader = false
	p.FirstLineIndent = true
	m.applyPreferences(p)
	column := m.contentWidth()
	margin := max((80-column)/2, 0)
	var leads []int
	for _, row := range strings.Split(ansi.Strip(m.render()), "\n") {
		if strings.Contains(row, "alpha") {
			leads = append(leads, len(row)-len(strings.TrimLeft(row, " ")))
		}
	}
	if len(leads) < 2 {
		t.Fatalf("expected at least two body rows, got leads %v", leads)
	}
	if leads[0] != margin+2 {
		t.Errorf("first line starts at %d, want margin+2=%d", leads[0], margin+2)
	}
	if leads[len(leads)-1] != margin {
		t.Errorf("continuation starts at %d, want margin %d", leads[len(leads)-1], margin)
	}
}

func pageBreakContent() *reader.BookContent {
	chapters := make([]reader.Chapter, 3)
	for i := range chapters {
		lines := make([]string, 5)
		for j := range lines {
			lines[j] = fmt.Sprintf("Chapter %d line %d.", i+1, j+1)
		}
		chapters[i] = reader.Chapter{Lines: lines}
	}
	return &reader.BookContent{Chapters: chapters}
}

func TestChapterPageBreaksPadToPageBoundaries(t *testing.T) {
	content := pageBreakContent()
	prefs := config.DefaultPreferences()
	prefs.ShowHeader = false
	prefs.ShowFooter = false
	prefs.ChapterPageBreak = true

	m := newReaderModel(content, "breaks", "Breaks", nil, 40, 14)
	m.applyPreferences(prefs)
	capacity := m.textCapacity()
	if capacity < 4 {
		t.Fatalf("test page capacity = %d, want a real page", capacity)
	}
	if len(m.layout.rows) <= 15 {
		t.Fatalf("page break layout has %d rows, want padding beyond 15", len(m.layout.rows))
	}
	for ci := range content.Chapters {
		start := m.layout.chapterStart(ci)
		if start%capacity != 0 {
			t.Errorf("chapter %d starts at row %d, not a multiple of page capacity %d", ci, start, capacity)
		}
		if index, ok := m.chapterRow(ci); !ok || index != start {
			t.Errorf("chapter %d first row = %d (ok=%v), want %d", ci, index, ok, start)
		}
		if start >= len(m.layout.rows) || m.layout.rows[start].chapter != ci {
			t.Fatalf("chapter %d start row %d does not hold that chapter", ci, start)
		}
	}
	firstEnd := m.layout.chapterStart(1)
	for i := 5; i < firstEnd; i++ {
		row := m.layout.rows[i]
		if row.chapter != 0 || row.text != "" || len(row.spans) != 0 || len(row.match) != 0 || row.photo {
			t.Errorf("filler row %d = %+v, want a blank previous-chapter row", i, row)
		}
	}
	if got := m.layout.lineStart(0, 4); got != 4 {
		t.Errorf("lineStart(0,4) = %d, want 4", got)
	}
	if got, want := m.layout.lineStart(1, 2), m.layout.chapterStart(1)+2; got != want {
		t.Errorf("lineStart(1,2) = %d, want %d", got, want)
	}
	if got := m.layout.index(0, 4, 0, 0); got != 4 {
		t.Errorf("index of chapter 0 last line = %d, want 4", got)
	}
	first := m.layout.chapterStart(1)
	if got := m.layout.index(1, 0, 0, 0); got != first {
		t.Errorf("index of chapter 1 first line = %d, want %d", got, first)
	}
	m.setRow(first)
	pos := m.position()
	if pos.ChapterIndex != 1 || pos.LineOffset != 0 {
		t.Fatalf("position at chapter 1 start = %+v, want chapter 1 line 0", pos)
	}
	if want := reader.CalculatePercent(content, 1, 0); pos.Percent != want {
		t.Errorf("percent = %d, want %d", pos.Percent, want)
	}

	m.pageDown()
	second := m.layout.chapterStart(2)
	if m.chapterIdx != 2 || m.rowIndex() != second {
		t.Fatalf("pageDown ended at chapter %d row %d, want chapter 2 row %d", m.chapterIdx, m.rowIndex(), second)
	}

	offPrefs := prefs
	offPrefs.ChapterPageBreak = false
	off := newReaderModel(content, "breaks-off", "Breaks", nil, 40, 14)
	off.applyPreferences(offPrefs)
	if len(off.layout.rows) != 15 {
		t.Fatalf("chapter breaks off layout has %d rows, want 15", len(off.layout.rows))
	}
	scrollPrefs := prefs
	scrollPrefs.ReadingMode = "scroll"
	scroll := newReaderModel(content, "breaks-scroll", "Breaks", nil, 40, 14)
	scroll.applyPreferences(scrollPrefs)
	if scroll.pageMode {
		t.Fatal("scroll preference left the reader in page mode")
	}
	for i, row := range scroll.layout.rows {
		if row.text == "" && !row.photo {
			t.Fatalf("scroll mode inserted a blank row at %d", i)
		}
	}
}

func TestBookContextStoresAuthorAndPath(t *testing.T) {
	m := newReaderModel(nil, "hash", "Title", nil, 80, 24)
	m.setBookContext("An Author", "/books/example.epub")
	if m.author != "An Author" || m.bookPath != "/books/example.epub" {
		t.Fatalf("book context = %q %q", m.author, m.bookPath)
	}
	msg := OpenBookMsg{BookAuthor: "An Author", BookPath: "/books/example.epub"}
	if msg.BookAuthor != "An Author" || msg.BookPath != "/books/example.epub" {
		t.Fatal("OpenBookMsg does not carry author and path")
	}
}
