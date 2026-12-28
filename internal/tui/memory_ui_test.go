package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/aliefe04/colophon/internal/config"
	"github.com/aliefe04/colophon/internal/memory"
	"github.com/aliefe04/colophon/internal/reader"
	"github.com/aliefe04/colophon/internal/state"
)

func memoryTestContent() *reader.BookContent {
	return &reader.BookContent{Chapters: []reader.Chapter{
		{Title: "Opening",
			Lines: []string{"First paragraph line one.", "Second paragraph line two.", "Third paragraph."}},
		{Title: "Second", Lines: []string{"More text."}},
	}}
}

func sendKey(t *testing.T, m readerModel, s string) readerModel {
	t.Helper()
	updated, _ := m.Update(runeKey(s))
	return updated.(readerModel)
}

func sendKeyWithCmd(t *testing.T, m readerModel, s string) (readerModel, tea.Cmd) {
	t.Helper()
	updated, cmd := m.Update(runeKey(s))
	return updated.(readerModel), cmd
}

func sendSpecial(t *testing.T, m readerModel, code rune) readerModel {
	t.Helper()
	updated, _ := m.Update(tea.KeyPressMsg{Code: code})
	return updated.(readerModel)
}

func TestSelectionSaveMultiRowHighlight(t *testing.T) {
	isolateHome(t)
	long := "alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu"
	content := &reader.BookContent{Chapters: []reader.Chapter{{Title: "Chapter One", Lines: []string{long}}}}
	m := newReaderModel(content, "sel-save", "Sel Book", nil, 26, 14)
	m.ensureLayout()
	first, second := -1, -1
	for i, r := range m.layout.rows {
		if !isSelectableRow(r) {
			continue
		}
		if first < 0 {
			first = i
		} else {
			second = i
			break
		}
	}
	if second < 0 || m.layout.rows[second].line != m.layout.rows[first].line {
		t.Fatalf("paragraph did not wrap into two rows: first=%d second=%d", first, second)
	}
	m.setRow(first)
	m = sendKey(t, m, "v")
	if !m.selActive || m.selAnchorRow != first || m.selRow != first {
		t.Fatalf("selection anchor = %d row %d active=%v, want %d", m.selAnchorRow, m.selRow, m.selActive, first)
	}
	row0 := m.layout.rows[first]
	m = sendSpecial(t, m, tea.KeyRight)
	if want := graphemeBoundary(row0.text, 0, 1); m.selByte != want {
		t.Fatalf("right moved selection byte to %d, want %d", m.selByte, want)
	}
	m = sendSpecial(t, m, tea.KeyHome)
	m = sendSpecial(t, m, tea.KeyEnd)
	if m.selByte != len(row0.text) {
		t.Fatalf("end gave byte %d, want %d", m.selByte, len(row0.text))
	}
	m = sendSpecial(t, m, tea.KeyDown)
	if m.selRow != second {
		t.Fatalf("down moved to row %d, want %d", m.selRow, second)
	}
	m = sendSpecial(t, m, tea.KeyEnd)
	m = sendKey(t, m, "h")
	if m.statusMsg != "Highlight saved" {
		t.Fatalf("status = %q, want Highlight saved", m.statusMsg)
	}
	if len(m.mem.Highlights) != 1 {
		t.Fatalf("highlights = %d, want 1", len(m.mem.Highlights))
	}
	h := m.mem.Highlights[0]
	row1 := m.layout.rows[second]
	wantText := row0.text + " " + row1.text
	if h.Text != wantText {
		t.Errorf("highlight text = %q, want %q", h.Text, wantText)
	}
	if h.Chapter != 0 || h.StartLine != row0.line || h.StartLine != row1.line {
		t.Errorf("highlight lines = chapter %d start %d end %d, want chapter 0 line %d", h.Chapter, h.StartLine, h.EndLine, row0.line)
	}
	if h.StartOffset != row0.offset || h.EndOffset != row1.offset+len(row1.text) {
		t.Errorf("offsets = %d..%d, want %d..%d", h.StartOffset, h.EndOffset, row0.offset, row1.offset+len(row1.text))
	}
	if h.Color != "yellow" {
		t.Errorf("color = %q, want yellow", h.Color)
	}
	// A second save of the same range updates instead of duplicating.
	m = sendKey(t, m, "h")
	if len(m.mem.Highlights) != 1 {
		t.Fatalf("second save made %d highlights, want 1", len(m.mem.Highlights))
	}
}

func TestSelectionJoinsHyphenatedRowsWithoutSpace(t *testing.T) {
	isolateHome(t)
	content := &reader.BookContent{Chapters: []reader.Chapter{{Title: "One", Lines: []string{"some extraordinaryunbreakableword"}}}}
	m := newReaderModel(content, "sel-hyphen", "Hyphen Book", nil, 18, 12)
	m.prefs.Hyphenation = true
	m.ensureLayout()
	hyphenRow := -1
	for i, r := range m.layout.rows {
		if r.hyphen && isSelectableRow(r) && i+1 < len(m.layout.rows) && isSelectableRow(m.layout.rows[i+1]) {
			hyphenRow = i
			break
		}
	}
	if hyphenRow < 0 {
		t.Fatal("layout produced no hyphenated row followed by a text row")
	}
	first := m.layout.rows[hyphenRow]
	second := m.layout.rows[hyphenRow+1]
	m.setRow(hyphenRow)
	m = sendKey(t, m, "v")
	m = sendSpecial(t, m, tea.KeyEnd)
	m = sendSpecial(t, m, tea.KeyDown)
	m = sendSpecial(t, m, tea.KeyEnd)
	m = sendKey(t, m, "h")
	if len(m.mem.Highlights) != 1 {
		t.Fatalf("highlights = %d, want 1", len(m.mem.Highlights))
	}
	if got, want := m.mem.Highlights[0].Text, first.text+second.text; got != want {
		t.Errorf("hyphenated selection text = %q, want %q", got, want)
	}
}

func TestSelectionStartsPastTitleAndReportsEmpty(t *testing.T) {
	isolateHome(t)
	m := newReaderModel(memoryTestContent(), "sel-title", "Title Book", nil, 50, 16)
	m = sendKey(t, m, "v")
	if !m.selActive {
		t.Fatal("v did not start a selection")
	}
	row := m.layout.rows[m.selAnchorRow]
	if row.title || row.photo || row.text == "" {
		t.Fatalf("selection started on unusable row %+v", row)
	}
	if row.text != "First paragraph line one." {
		t.Errorf("selection started at %q, want the first body line", row.text)
	}

	empty := newReaderModel(&reader.BookContent{Chapters: []reader.Chapter{{Title: "Only"}}}, "sel-empty", "Empty Book", nil, 50, 16)
	empty = sendKey(t, empty, "v")
	if empty.selActive {
		t.Fatal("empty book started a selection")
	}
	if empty.statusMsg != "Nothing to select here" {
		t.Errorf("status = %q, want Nothing to select here", empty.statusMsg)
	}
}

func TestSelectionColourDuplicateUpdateAndCopy(t *testing.T) {
	isolateHome(t)
	content := &reader.BookContent{Chapters: []reader.Chapter{{Lines: []string{"Hello world."}}}}
	m := newReaderModel(content, "sel-color", "Color Book", nil, 50, 12)
	m = sendKey(t, m, "v")
	m = sendSpecial(t, m, tea.KeyEnd)
	m = sendKey(t, m, "h")
	if len(m.mem.Highlights) != 1 || m.mem.Highlights[0].Color != "yellow" {
		t.Fatalf("first highlight = %+v", m.mem.Highlights)
	}
	m = sendKey(t, m, "c")
	if m.selColor != "green" || m.mem.Highlights[0].Color != "green" {
		t.Fatalf("after c: selColor=%q saved=%q, want green", m.selColor, m.mem.Highlights[0].Color)
	}
	if m.statusMsg != "Highlight colour: green" {
		t.Errorf("status = %q", m.statusMsg)
	}
	m = sendKey(t, m, "c")
	if m.mem.Highlights[0].Color != "blue" {
		t.Fatalf("saved color = %q, want blue", m.mem.Highlights[0].Color)
	}
	m = sendKey(t, m, "h")
	if len(m.mem.Highlights) != 1 || m.mem.Highlights[0].Color != "blue" {
		t.Fatalf("duplicate save changed highlights = %+v", m.mem.Highlights)
	}
	m, cmd := sendKeyWithCmd(t, m, "y")
	if cmd == nil {
		t.Fatal("y did not return a clipboard command")
	}
	if m.statusMsg != "Quote copied" {
		t.Errorf("status = %q, want Quote copied", m.statusMsg)
	}
	m = sendSpecial(t, m, tea.KeyEsc)
	if m.selActive {
		t.Fatal("esc did not cancel the selection")
	}
}

func TestSelectionRendersHighlightWithoutBreakingSearch(t *testing.T) {
	isolateHome(t)
	content := &reader.BookContent{Chapters: []reader.Chapter{{Lines: []string{"Alpha beta gamma."}}}}
	m := newReaderModel(content, "sel-render", "Render Book", nil, 60, 16)
	m = typeQuery(t, m, "beta")
	m = sendSpecial(t, m, tea.KeyEnter)
	if m.searchMode || m.searchQuery != "beta" {
		t.Fatalf("search did not run: mode=%v query=%q", m.searchMode, m.searchQuery)
	}
	// Start a selection over "Alpha beta".
	m = sendKey(t, m, "v")
	for range 10 {
		m = sendSpecial(t, m, tea.KeyRight)
	}
	m = sendKey(t, m, "h")
	if len(m.mem.Highlights) != 1 {
		t.Fatalf("highlights = %d, want 1", len(m.mem.Highlights))
	}
	view := m.render()
	assertContains(t, view, "Alpha beta gamma.")
	if !strings.Contains(view, "\x1b[") {
		t.Fatal("highlight render has no styling")
	}
	foundMatch := false
	for _, row := range m.layout.rows {
		for _, span := range row.match {
			if row.text[span.Start:span.End] == "beta" {
				foundMatch = true
			}
		}
	}
	if !foundMatch {
		t.Fatal("search match was lost after highlighting")
	}
	for _, r := range m.layout.rows {
		if r.text == "Alpha beta gamma." {
			marks := m.rowMarks(m.rowIndex(), r)
			if len(marks) == 0 || marks[0].Bg == nil {
				t.Fatal("highlight did not produce a row mark")
			}
		}
	}
}

func TestSelectionNotePromptAndPaste(t *testing.T) {
	isolateHome(t)
	content := &reader.BookContent{Chapters: []reader.Chapter{{Lines: []string{"Hello world."}}}}
	m := newReaderModel(content, "sel-note", "Note Book", nil, 50, 12)
	m = sendKey(t, m, "v")
	m = sendSpecial(t, m, tea.KeyEnd)
	m = sendKey(t, m, "n")
	if !m.promptOpen || m.promptKind != promptNote {
		t.Fatalf("n opened prompt=%v kind=%q", m.promptOpen, m.promptKind)
	}
	updated, _ := m.Update(tea.PasteMsg{Content: "Pasted note"})
	m = updated.(readerModel)
	if m.promptInput.Value() != "Pasted note" {
		t.Fatalf("prompt value = %q after paste", m.promptInput.Value())
	}
	m = sendSpecial(t, m, tea.KeyEnter)
	if m.promptOpen {
		t.Fatal("enter did not close the note prompt")
	}
	if len(m.mem.Highlights) != 1 || m.mem.Highlights[0].Note != "Pasted note" {
		t.Fatalf("highlight = %+v, want note Pasted note", m.mem.Highlights)
	}
	if !m.selActive {
		t.Fatal("note prompt closed the selection")
	}
	m = sendKey(t, m, "n")
	if m.promptInput.Value() != "Pasted note" {
		t.Errorf("reopened note prompt = %q, want existing note", m.promptInput.Value())
	}
	m = sendSpecial(t, m, tea.KeyEsc)
	if m.promptOpen || !m.selActive {
		t.Fatalf("esc left prompt=%v selection=%v", m.promptOpen, m.selActive)
	}
}

func TestBookmarkAddsAndRejectsDuplicate(t *testing.T) {
	isolateHome(t)
	m := newReaderModel(memoryTestContent(), "bookmark-book", "Bookmark Book", nil, 60, 18)
	m = sendKey(t, m, "B")
	if m.statusMsg != "Bookmark added" {
		t.Fatalf("status = %q, want Bookmark added", m.statusMsg)
	}
	if len(m.mem.Bookmarks) != 1 {
		t.Fatalf("bookmarks = %d, want 1", len(m.mem.Bookmarks))
	}
	b := m.mem.Bookmarks[0]
	if b.Chapter != m.chapterIdx || b.Line != m.lineOffset || b.Offset != m.withinLineOffset || b.Preview == "" || b.Percent != m.percent() {
		t.Fatalf("bookmark = %+v, position = (%d,%d,%d) percent %d", b, m.chapterIdx, m.lineOffset, m.withinLineOffset, m.percent())
	}
	m = sendKey(t, m, "B")
	if m.statusMsg != "Bookmark already here" {
		t.Fatalf("duplicate status = %q", m.statusMsg)
	}
	if len(m.mem.Bookmarks) != 1 {
		t.Fatalf("duplicate made %d bookmarks, want 1", len(m.mem.Bookmarks))
	}
}

func TestNormalModeQuoteAndParagraphCopy(t *testing.T) {
	isolateHome(t)
	content := &reader.BookContent{Chapters: []reader.Chapter{{Lines: []string{"Line one.", "Line two."}}}}
	m := newReaderModel(content, "copy-book", "Copy Book", nil, 60, 16)
	m, cmd := sendKeyWithCmd(t, m, "y")
	if cmd == nil || m.statusMsg != "Quote copied" {
		t.Fatalf("y cmd=%v status=%q", cmd, m.statusMsg)
	}
	m, cmd = sendKeyWithCmd(t, m, "Q")
	if cmd == nil || m.statusMsg != "Paragraph copied" {
		t.Fatalf("Q cmd=%v status=%q", cmd, m.statusMsg)
	}
}

func TestMemoryPanelListsAndJumps(t *testing.T) {
	isolateHome(t)
	content := memoryTestContent()
	titleH := content.Chapters[0].TitleHeight()
	m := newReaderModel(content, "panel-jump", "Panel Book", nil, 80, 24)
	m.mem.AddHighlight(memory.Highlight{
		Chapter: 0, StartLine: titleH, StartOffset: 0, EndLine: titleH, EndOffset: 5,
		Text: "First", Color: "yellow", Note: "my note",
	})
	m.mem.AddBookmark(0, titleH+1, 0, "Second paragraph line two.", 40)
	m.mem.AddHistory(0, titleH+2, 0)
	m = sendKey(t, m, "m")
	if !m.showMemory {
		t.Fatal("m did not open the memory panel")
	}
	view := m.render()
	for _, want := range []string{"Memory", "yellow · First", "Note: my note", "Second paragraph line two.", "Third paragraph.", "Reading time:"} {
		assertContains(t, view, want)
	}
	items := m.memoryItems()
	if len(items) != 3 || items[0].kind != memHighlight || items[1].kind != memBookmark || items[2].kind != memHistory {
		t.Fatalf("panel items = %+v", items)
	}
	// Jump to the highlight.
	m = sendSpecial(t, m, tea.KeyEnter)
	if m.showMemory {
		t.Fatal("enter left the panel open")
	}
	if m.statusMsg != "Jumped" || m.chapterIdx != 0 || m.lineOffset != titleH || m.withinLineOffset != 0 {
		t.Fatalf("highlight jump = chapter %d line %d offset %d status %q", m.chapterIdx, m.lineOffset, m.withinLineOffset, m.statusMsg)
	}
	if len(m.mem.History) < 2 {
		t.Fatalf("jump did not push history: %+v", m.mem.History)
	}
	// Backspace returns to the previous position.
	m = sendSpecial(t, m, tea.KeyBackspace)
	if m.lineOffset != 0 || m.chapterIdx != 0 || m.statusMsg != "Back" {
		t.Fatalf("back position = chapter %d line %d status %q", m.chapterIdx, m.lineOffset, m.statusMsg)
	}
	// Jump to the bookmark.
	m = sendKey(t, m, "m")
	m = sendKey(t, m, "j")
	m = sendSpecial(t, m, tea.KeyEnter)
	if m.chapterIdx != 0 || m.lineOffset != titleH+1 || m.withinLineOffset != 0 {
		t.Fatalf("bookmark jump = chapter %d line %d offset %d", m.chapterIdx, m.lineOffset, m.withinLineOffset)
	}
	// Jump to a history entry (most recent first).
	m = sendKey(t, m, "m")
	m = sendKey(t, m, "G")
	panelItems := m.memoryItems()
	historyItem := panelItems[len(panelItems)-1]
	if historyItem.kind != memHistory {
		t.Fatalf("last panel item kind = %v, want history", historyItem.kind)
	}
	m = sendSpecial(t, m, tea.KeyEnter)
	if m.statusMsg != "Jumped" || m.showMemory {
		t.Fatalf("history jump status=%q panel=%v", m.statusMsg, m.showMemory)
	}
	if m.chapterIdx != historyItem.history.Chapter || m.lineOffset != historyItem.history.Line || m.withinLineOffset != historyItem.history.Offset {
		t.Fatalf("history jump = (%d,%d,%d), want (%d,%d,%d)", m.chapterIdx, m.lineOffset, m.withinLineOffset,
			historyItem.history.Chapter, historyItem.history.Line, historyItem.history.Offset)
	}
}

func TestMemoryPanelEditDeleteCycleAndExport(t *testing.T) {
	isolateHome(t)
	content := memoryTestContent()
	titleH := content.Chapters[0].TitleHeight()
	m := newReaderModel(content, "panel-edit", "Panel Book", nil, 80, 24)
	m.mem.AddHighlight(memory.Highlight{
		Chapter: 0, StartLine: titleH, StartOffset: 0, EndLine: titleH, EndOffset: 5,
		Text: "First", Color: "yellow", Note: "old note",
	})
	m.mem.AddBookmark(0, titleH+1, 0, "Second paragraph line two.", 40)
	m.mem.Bookmarks[len(m.mem.Bookmarks)-1].Name = "Mark"
	m.saveMemory()
	m = sendKey(t, m, "m")
	m = sendKey(t, m, "c")
	if m.mem.Highlights[0].Color != "green" || m.statusMsg != "Highlight colour: green" {
		t.Fatalf("color = %q status = %q", m.mem.Highlights[0].Color, m.statusMsg)
	}
	m = sendKey(t, m, "e")
	if !m.promptOpen || m.promptKind != promptEditNote || m.promptInput.Value() != "old note" {
		t.Fatalf("edit prompt open=%v kind=%q value=%q", m.promptOpen, m.promptKind, m.promptInput.Value())
	}
	m.promptInput.SetValue("new note")
	m = sendSpecial(t, m, tea.KeyEnter)
	if m.promptOpen || m.mem.Highlights[0].Note != "new note" || !m.showMemory {
		t.Fatalf("note edit: open=%v note=%q panel=%v", m.promptOpen, m.mem.Highlights[0].Note, m.showMemory)
	}
	m, cmd := sendKeyWithCmd(t, m, "y")
	if cmd == nil || m.statusMsg != "Copied" {
		t.Fatalf("copy highlight cmd=%v status=%q", cmd, m.statusMsg)
	}
	m, cmd = sendKeyWithCmd(t, m, "x")
	if cmd == nil || m.statusMsg != "Memory copied as Markdown" {
		t.Fatalf("markdown copy cmd=%v status=%q", cmd, m.statusMsg)
	}
	m = sendKey(t, m, "d")
	if len(m.mem.Highlights) != 0 {
		t.Fatalf("d left highlights %+v", m.mem.Highlights)
	}
	// The cursor stays valid and now selects the bookmark.
	m = sendKey(t, m, "e")
	if !m.promptOpen || m.promptKind != promptRename || m.promptInput.Value() != "Mark" {
		t.Fatalf("rename prompt open=%v kind=%q value=%q", m.promptOpen, m.promptKind, m.promptInput.Value())
	}
	m.promptInput.SetValue("Renamed")
	m = sendSpecial(t, m, tea.KeyEnter)
	if m.mem.Bookmarks[0].Name != "Renamed" {
		t.Fatalf("bookmark name = %q, want Renamed", m.mem.Bookmarks[0].Name)
	}
	m, cmd = sendKeyWithCmd(t, m, "y")
	if cmd == nil || m.statusMsg != "Copied" {
		t.Fatalf("copy bookmark cmd=%v status=%q", cmd, m.statusMsg)
	}
	m = sendKey(t, m, "d")
	if len(m.mem.Bookmarks) != 0 {
		t.Fatalf("d left bookmarks %+v", m.mem.Bookmarks)
	}
	assertContains(t, m.render(), "No bookmarks, highlights or history yet.")
}

func TestMemoryPanelHistoryDeleteAndEditMessage(t *testing.T) {
	isolateHome(t)
	content := memoryTestContent()
	m := newReaderModel(content, "panel-history", "Panel Book", nil, 80, 24)
	m.mem.AddHistory(0, content.Chapters[0].TitleHeight(), 0)
	m = sendKey(t, m, "m")
	m = sendKey(t, m, "e")
	if m.statusMsg != "Nothing to edit" {
		t.Fatalf("history edit status = %q", m.statusMsg)
	}
	m = sendKey(t, m, "d")
	if len(m.mem.History) != 0 {
		t.Fatalf("d left history %+v", m.mem.History)
	}
	assertContains(t, m.render(), "No bookmarks, highlights or history yet.")
}

func TestBackspaceReturnsThroughHistory(t *testing.T) {
	isolateHome(t)
	content := &reader.BookContent{Chapters: []reader.Chapter{
		{Title: "One", Lines: []string{"A line."}},
		{Title: "Two", Lines: []string{"B line."}},
	}}
	m := newReaderModel(content, "back-book", "Back Book", nil, 50, 14)
	m = sendSpecial(t, m, tea.KeyBackspace)
	if m.statusMsg != "No history" {
		t.Fatalf("empty backspace status = %q", m.statusMsg)
	}
	m = sendKey(t, m, "n")
	if m.chapterIdx != 1 {
		t.Fatalf("n moved to chapter %d, want 1", m.chapterIdx)
	}
	m = sendSpecial(t, m, tea.KeyBackspace)
	if m.chapterIdx != 0 || m.lineOffset != 0 || m.statusMsg != "Back" {
		t.Fatalf("back = chapter %d line %d status %q", m.chapterIdx, m.lineOffset, m.statusMsg)
	}
	m = sendSpecial(t, m, tea.KeyBackspace)
	if m.statusMsg != "No history" {
		t.Fatalf("second backspace status = %q", m.statusMsg)
	}
}

func TestSessionStatsSavedOnLeaveAndTick(t *testing.T) {
	isolateHome(t)
	m := newReaderModel(memoryTestContent(), "stats-leave", "Stats Book", nil, 60, 16)
	m.lastTick = time.Now().Add(-95 * time.Second)
	m.prefs.CloudSync = false
	updated, _ := m.Update(runeKey("q"))
	m = updated.(readerModel)
	if m.mem.Stats.Sessions != 1 {
		t.Fatalf("sessions = %d, want 1", m.mem.Stats.Sessions)
	}
	if m.mem.Stats.Seconds < 95 || m.mem.Stats.Seconds > 100 {
		t.Fatalf("seconds = %d, want about 95", m.mem.Stats.Seconds)
	}
	if m.mem.Stats.LastRead.IsZero() {
		t.Fatal("LastRead was not recorded")
	}
	if !m.sessionRecorded {
		t.Fatal("sessionRecorded is false after leave")
	}
	m.finishSession()
	if m.mem.Stats.Sessions != 1 {
		t.Fatalf("finishSession ran twice: sessions = %d", m.mem.Stats.Sessions)
	}
	stored, err := memory.Load("stats-leave")
	if err != nil {
		t.Fatalf("load memory: %v", err)
	}
	if stored.Stats.Sessions != 1 || stored.Stats.Seconds < 95 {
		t.Fatalf("stored stats = %+v", stored.Stats)
	}

	tick := newReaderModel(memoryTestContent(), "stats-tick", "Tick Book", nil, 60, 16)
	tick.lastTick = time.Now().Add(-35 * time.Second)
	updated, cmd := tick.Update(readerTickMsg{bookHash: "stats-tick"})
	tick = updated.(readerModel)
	if cmd == nil {
		t.Fatal("tick did not schedule the next tick")
	}
	if tick.mem.Stats.Seconds < 35 || tick.mem.Stats.LastRead.IsZero() || tick.lastTick.Before(time.Now().Add(-2*time.Second)) {
		t.Fatalf("tick stats = %+v lastTick=%v", tick.mem.Stats, tick.lastTick)
	}
	updated, _ = tick.Update(readerTickMsg{bookHash: "other-book"})
	other := updated.(readerModel)
	if other.mem.Stats.Seconds != tick.mem.Stats.Seconds {
		t.Fatalf("tick for another book changed seconds from %d to %d", tick.mem.Stats.Seconds, other.mem.Stats.Seconds)
	}
}

func TestTimeLeftAppearsInHeader(t *testing.T) {
	isolateHome(t)
	content := &reader.BookContent{Chapters: []reader.Chapter{{Title: "Long Chapter", Lines: []string{strings.Repeat("word ", 500)}}}}
	m := newReaderModel(content, "time-left", "Time Book", nil, 100, 24)
	if got := m.minutesLeftInChapter(); got != 3 {
		t.Fatalf("minutesLeftInChapter = %d, want 3", got)
	}
	assertContains(t, m.render(), "3m left")
}

func TestSaveLocalWritesLastBook(t *testing.T) {
	isolateHome(t)
	content := &reader.BookContent{Chapters: []reader.Chapter{{Title: "Chapter One", Lines: []string{"Hello world."}}}}
	m := newReaderModel(content, "last-book", "Last Book", nil, 80, 24)
	m.setBookContext("Ann Author", "/tmp/book.epub")
	if !m.saveLocal() {
		t.Fatalf("saveLocal failed: %s", m.statusMsg)
	}
	last, err := state.LoadLast()
	if err != nil {
		t.Fatalf("load last: %v", err)
	}
	if last.BookID != "last-book" || last.BookTitle != "Last Book" || last.Author != "Ann Author" || last.ChapterTitle != "Chapter One" || last.Percent != m.percent() {
		t.Fatalf("last book = %+v, want id/title/author/chapter/percent %d", last, m.percent())
	}

	multi := &reader.BookContent{Chapters: []reader.Chapter{{Title: "", Lines: []string{"A."}}, {Title: "", Lines: []string{"B."}}}}
	m2 := newReaderModel(multi, "last-multi", "Multi Book", nil, 80, 24)
	if got := m2.currentChapterTitle(); got != "Chapter 1" {
		t.Fatalf("untitled multi chapter title = %q, want Chapter 1", got)
	}
}

func TestAppWindowTitleTracksReaderAndShelf(t *testing.T) {
	isolateHome(t)
	app := &App{prefs: config.DefaultPreferences(), width: 80, height: 24, screen: screenReader}
	r := newReaderModel(memoryTestContent(), "title-book", "Title Book", nil, 80, 24)
	r.setBookContext("Ann Author", "/tmp/book.epub")
	app.reader = r
	view := app.View()
	if view.WindowTitle != r.windowTitle() {
		t.Fatalf("WindowTitle = %q, want %q", view.WindowTitle, r.windowTitle())
	}
	if !strings.Contains(view.WindowTitle, "Title Book") || !strings.Contains(view.WindowTitle, "%") {
		t.Fatalf("WindowTitle = %q, want book title and percent", view.WindowTitle)
	}
	app.screen = screenShelf
	app.shelf = nil
	if got := app.View().WindowTitle; got != "colophon" {
		t.Fatalf("shelf WindowTitle = %q, want colophon", got)
	}
}

func TestMemoryPanelFitsTerminalSizes(t *testing.T) {
	isolateHome(t)
	content := memoryTestContent()
	titleH := content.Chapters[0].TitleHeight()
	m := newReaderModel(content, "panel-fit", "A Very Long Book Title For Fitting", nil, 80, 24)
	for i := range 4 {
		m.mem.AddHighlight(memory.Highlight{
			Chapter: 0, StartLine: titleH, StartOffset: i, EndLine: titleH, EndOffset: i + 3,
			Text: "Highlighted text that goes on for a while.", Color: "yellow",
			Note: "A note that is also fairly long so the row must be clipped cleanly.",
		})
	}
	for i := range 3 {
		m.mem.AddBookmark(0, titleH+i, 0, "Bookmark preview text that is long enough to clip.", 50)
	}
	for i := range 4 {
		m.mem.AddHistory(0, titleH+i%3, i)
	}
	m = sendKey(t, m, "m")
	for _, size := range []struct{ w, h int }{{80, 24}, {20, 8}} {
		updated, _ := m.Update(tea.WindowSizeMsg{Width: size.w, Height: size.h})
		resized := updated.(readerModel)
		assertFits(t, resized.render(), size.w, size.h)
	}
	// Scroll the narrow panel and confirm it still fits.
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 20, Height: 8})
	m = updated.(readerModel)
	m = sendKey(t, m, "G")
	assertFits(t, m.render(), 20, 8)
	m = sendKey(t, m, "g")
	assertFits(t, m.render(), 20, 8)

	empty := newReaderModel(content, "panel-empty", "Empty Panel", nil, 80, 24)
	empty = sendKey(t, empty, "m")
	for _, size := range []struct{ w, h int }{{80, 24}, {20, 8}} {
		updated, _ := empty.Update(tea.WindowSizeMsg{Width: size.w, Height: size.h})
		resized := updated.(readerModel)
		assertFits(t, resized.render(), size.w, size.h)
		assertContains(t, resized.render(), "No bookmarks")
	}
}

func TestMemoryPanelMarkdownAndPlainRenderText(t *testing.T) {
	isolateHome(t)
	content := memoryTestContent()
	titleH := content.Chapters[0].TitleHeight()
	m := newReaderModel(content, "panel-render", "Render Book", nil, 80, 24)
	m.mem.AddHighlight(memory.Highlight{
		Chapter: 0, StartLine: titleH, StartOffset: 0, EndLine: titleH, EndOffset: 5,
		Text: "First\nsecond line of quote", Color: "pink", Note: "note text",
	})
	m = sendKey(t, m, "m")
	view := ansi.Strip(m.render())
	if !strings.Contains(view, "pink") || !strings.Contains(view, "First") {
		t.Fatalf("panel view missing highlight details:\n%s", view)
	}
	if !strings.Contains(view, "Note: note text") {
		t.Fatalf("panel view missing note:\n%s", view)
	}
}
