package tui

import (
	"image/color"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"

	"github.com/aliefe04/colophon/internal/memory"
)

const (
	promptNote     = "highlight-note"
	promptEditNote = "edit-note"
	promptRename   = "rename-bookmark"
)

var highlightColorCycle = []string{"yellow", "green", "blue", "pink"}

// rowMark is a background overlay within one visual row's text.
type rowMark struct {
	Start, End int
	Bg         color.Color
}

func nextHighlightColor(current string) string {
	for i, name := range highlightColorCycle {
		if name == current {
			return highlightColorCycle[(i+1)%len(highlightColorCycle)]
		}
	}
	return highlightColorCycle[0]
}

func isSelectableRow(r visualRow) bool {
	return !r.title && !r.photo && len(r.text) > 0
}

// startSelection begins selecting at the top visible row, or the next row
// that holds body text.
func (m *readerModel) startSelection() {
	m.ensureLayout()
	if len(m.layout.rows) == 0 || m.content == nil {
		m.setStatus("Nothing to select here", false)
		return
	}
	top := m.rowIndex()
	capacity := m.textCapacity()
	limit := min(top+capacity, len(m.layout.rows))
	for i := top; i < limit; i++ {
		if !isSelectableRow(m.layout.rows[i]) {
			continue
		}
		m.selActive = true
		m.selAnchorRow, m.selRow = i, i
		m.selAnchorByte, m.selByte = 0, 0
		m.setStatus("Selecting · h highlight · n note · y copy · esc cancel", false)
		return
	}
	m.setStatus("Nothing to select here", false)
}

func (m *readerModel) clampSelection() {
	m.ensureLayout()
	n := len(m.layout.rows)
	if n == 0 {
		m.selActive = false
		return
	}
	m.selAnchorRow = min(max(m.selAnchorRow, 0), n-1)
	m.selRow = min(max(m.selRow, 0), n-1)
	m.selAnchorByte = min(max(m.selAnchorByte, 0), len(m.layout.rows[m.selAnchorRow].text))
	m.selByte = min(max(m.selByte, 0), len(m.layout.rows[m.selRow].text))
}

// selOrdered returns the selection in layout order.
func (m *readerModel) selOrdered() (startRow, startByte, endRow, endByte int, ok bool) {
	m.ensureLayout()
	n := len(m.layout.rows)
	if n == 0 {
		return 0, 0, 0, 0, false
	}
	aRow := min(max(m.selAnchorRow, 0), n-1)
	cRow := min(max(m.selRow, 0), n-1)
	aByte := min(max(m.selAnchorByte, 0), len(m.layout.rows[aRow].text))
	cByte := min(max(m.selByte, 0), len(m.layout.rows[cRow].text))
	if aRow < cRow || (aRow == cRow && aByte <= cByte) {
		return aRow, aByte, cRow, cByte, true
	}
	return cRow, cByte, aRow, aByte, true
}

// selectionText joins the selected slices of the visual rows. Rows continue
// directly after a display hyphen and otherwise join with a space.
func (m *readerModel) selectionText() string {
	startRow, startByte, endRow, endByte, ok := m.selOrdered()
	if !ok {
		return ""
	}
	var b strings.Builder
	prevHyphen, have := false, false
	for i := startRow; i <= endRow && i < len(m.layout.rows); i++ {
		r := m.layout.rows[i]
		if !isSelectableRow(r) {
			continue
		}
		from, to := 0, len(r.text)
		if i == startRow {
			from = startByte
		}
		if i == endRow {
			to = endByte
		}
		from = min(max(from, 0), len(r.text))
		to = min(max(to, from), len(r.text))
		if to <= from {
			continue
		}
		if have && !prevHyphen {
			b.WriteString(" ")
		}
		b.WriteString(r.text[from:to])
		have = true
		prevHyphen = r.hyphen
	}
	return b.String()
}

// selectionPositions maps the ordered selection to source coordinates.
func (m *readerModel) selectionPositions() (chapter, startLine, startOffset, endLine, endOffset int, ok bool) {
	startRow, startByte, endRow, endByte, ok := m.selOrdered()
	if !ok {
		return 0, 0, 0, 0, 0, false
	}
	start := m.layout.rows[startRow]
	end := m.layout.rows[endRow]
	startByte = min(max(startByte, 0), len(start.text))
	endByte = min(max(endByte, 0), len(end.text))
	return start.chapter, start.line, start.offset + startByte, end.line, end.offset + endByte, true
}

func (m *readerModel) findHighlight(chapter, startLine, startOffset, endLine, endOffset int) int {
	if m.mem == nil {
		return -1
	}
	for i, h := range m.mem.Highlights {
		if h.Chapter == chapter && h.StartLine == startLine && h.StartOffset == startOffset && h.EndLine == endLine && h.EndOffset == endOffset {
			return i
		}
	}
	return -1
}

// saveSelectionHighlight stores the selection as a highlight. With withNote
// it records note; otherwise it creates a highlight or updates an existing
// identical range with the current colour.
func (m *readerModel) saveSelectionHighlight(note string, withNote bool) bool {
	m.ensureMem()
	text := m.selectionText()
	if text == "" {
		m.setStatus("Select some text first", false)
		return false
	}
	chapter, startLine, startOffset, endLine, endOffset, ok := m.selectionPositions()
	if !ok {
		m.setStatus("Select some text first", false)
		return false
	}
	if idx := m.findHighlight(chapter, startLine, startOffset, endLine, endOffset); idx >= 0 {
		id := m.mem.Highlights[idx].ID
		if withNote {
			m.mem.UpdateHighlightNote(id, note)
		} else {
			m.mem.SetHighlightColor(id, m.selColor)
		}
	} else {
		h := memory.Highlight{
			Chapter:     chapter,
			StartLine:   startLine,
			StartOffset: startOffset,
			EndLine:     endLine,
			EndOffset:   endOffset,
			Text:        text,
			Color:       m.selColor,
			Note:        note,
		}
		if !withNote {
			h.Note = ""
		}
		m.mem.AddHighlight(h)
	}
	m.saveMemory()
	m.setStatus("Highlight saved", false)
	return true
}

func (m *readerModel) openSelectionNotePrompt() {
	text := m.selectionText()
	if text == "" {
		m.setStatus("Select some text first", false)
		return
	}
	note, target := "", ""
	if chapter, startLine, startOffset, endLine, endOffset, ok := m.selectionPositions(); ok {
		if idx := m.findHighlight(chapter, startLine, startOffset, endLine, endOffset); idx >= 0 {
			target = m.mem.Highlights[idx].ID
			note = m.mem.Highlights[idx].Note
		}
	}
	m.openPrompt(promptNote, target, note)
}

func (m *readerModel) cycleSelectionColor() {
	m.selColor = nextHighlightColor(m.selColor)
	if m.selActive && m.selectionText() != "" {
		if chapter, startLine, startOffset, endLine, endOffset, ok := m.selectionPositions(); ok {
			if idx := m.findHighlight(chapter, startLine, startOffset, endLine, endOffset); idx >= 0 {
				m.mem.SetHighlightColor(m.mem.Highlights[idx].ID, m.selColor)
				m.saveMemory()
			}
		}
	}
	m.setStatus("Highlight colour: "+m.selColor, false)
}

func (m *readerModel) copySelection() tea.Cmd {
	quote := markdownQuote(m.selectionText())
	m.setStatus("Quote copied", false)
	return tea.SetClipboard(quote)
}

// pushHistory records the current reading position before a jump.
func (m *readerModel) pushHistory() {
	m.ensureMem()
	m.mem.AddHistory(m.chapterIdx, m.lineOffset, m.withinLineOffset)
	m.saveMemory()
}

// historyBack pops the last history entry and returns to it.
func (m *readerModel) historyBack() {
	m.ensureMem()
	n := len(m.mem.History)
	if n == 0 {
		m.setStatus("No history", false)
		return
	}
	entry := m.mem.History[n-1]
	m.mem.History = m.mem.History[:n-1]
	m.jumpToChapterLineRaw(entry.Chapter, entry.Line, entry.Offset)
	m.saveMemory()
	m.setStatus("Back", false)
}

// jumpToChapterLine moves to a stored position after recording the old one.
func (m *readerModel) jumpToChapterLine(chapter, line, offset int) {
	if m.content == nil || chapter < 0 || chapter >= len(m.content.Chapters) {
		return
	}
	m.pushHistory()
	m.jumpToChapterLineRaw(chapter, line, offset)
}

// jumpToChapterLineRaw moves to a chapter's virtual line and source offset.
func (m *readerModel) jumpToChapterLineRaw(chapter, line, offset int) bool {
	if m.content == nil || chapter < 0 || chapter >= len(m.content.Chapters) {
		return false
	}
	ch := &m.content.Chapters[chapter]
	m.chapterIdx = chapter
	m.lineOffset = min(max(line, 0), max(ch.RenderedLineCount()-1, 0))
	m.withinLineOffset = max(offset, 0)
	m.withinLinePart = 0
	m.ensureLayout()
	return true
}

func markdownQuote(text string) string {
	if text == "" {
		return ""
	}
	var b strings.Builder
	for _, line := range strings.Split(text, "\n") {
		b.WriteString("> ")
		b.WriteString(line)
		b.WriteString("\n")
	}
	return b.String()
}

// selectionKey handles the keys while a selection is active.
func (m readerModel) selectionKey(key string) (tea.Model, tea.Cmd) {
	m.ensureLayout()
	if len(m.layout.rows) == 0 {
		m.selActive = false
		return m, nil
	}
	m.clampSelection()
	row := m.layout.rows[m.selRow]
	switch key {
	case "esc":
		m.selActive = false
	case "left":
		m.selByte = graphemeBoundary(row.text, m.selByte, -1)
	case "right":
		m.selByte = graphemeBoundary(row.text, m.selByte, 1)
	case "up":
		m.moveSelVertical(-1)
	case "down":
		m.moveSelVertical(1)
	case "pgup":
		m.moveSelPage(-1)
	case "pgdown":
		m.moveSelPage(1)
	case "home":
		m.selByte = 0
	case "end":
		m.selByte = len(row.text)
	case "h", "enter":
		m.saveSelectionHighlight("", false)
	case "n":
		m.openSelectionNotePrompt()
	case "c":
		m.cycleSelectionColor()
	case "y":
		return m, m.copySelection()
	}
	m.keepSelVisible()
	return m, nil
}

func (m *readerModel) keepSelVisible() {
	m.ensureLayout()
	top := m.rowIndex()
	capacity := m.textCapacity()
	if m.selRow < top {
		m.setRow(m.selRow)
	} else if m.selRow > top+capacity-1 {
		m.setRow(m.selRow - capacity + 1)
	}
}

func (m *readerModel) moveSelVertical(dir int) {
	m.ensureLayout()
	rows := m.layout.rows
	if m.selRow < 0 || m.selRow >= len(rows) {
		return
	}
	col := ansi.StringWidth(rows[m.selRow].text[:min(max(m.selByte, 0), len(rows[m.selRow].text))])
	for i := m.selRow + dir; i >= 0 && i < len(rows); i += dir {
		if !isSelectableRow(rows[i]) {
			continue
		}
		m.selRow = i
		m.selByte = byteAtColumn(rows[i].text, col)
		return
	}
}

func (m *readerModel) moveSelPage(dir int) {
	m.ensureLayout()
	rows := m.layout.rows
	if len(rows) == 0 {
		return
	}
	col := ansi.StringWidth(rows[m.selRow].text[:min(max(m.selByte, 0), len(rows[m.selRow].text))])
	target := min(max(m.selRow+dir*max(m.textCapacity(), 1), 0), len(rows)-1)
	for i := target; i >= 0 && i < len(rows); i += dir {
		if !isSelectableRow(rows[i]) {
			continue
		}
		m.selRow = i
		m.selByte = byteAtColumn(rows[i].text, col)
		return
	}
	// No selectable row beyond the page boundary: take the last selectable row
	// in the other direction.
	for i := target; i >= 0 && i < len(rows); i -= dir {
		if !isSelectableRow(rows[i]) {
			continue
		}
		m.selRow = i
		m.selByte = byteAtColumn(rows[i].text, col)
		return
	}
}

func graphemeBoundary(text string, pos, dir int) int {
	if len(text) == 0 {
		return 0
	}
	bounds := []int{0}
	g := uniseg.NewGraphemes(text)
	for g.Next() {
		_, end := g.Positions()
		bounds = append(bounds, end)
	}
	pos = min(max(pos, 0), len(text))
	if dir > 0 {
		for _, b := range bounds[1:] {
			if b > pos {
				return b
			}
		}
		return len(text)
	}
	for i := len(bounds) - 2; i >= 0; i-- {
		if bounds[i] < pos {
			return bounds[i]
		}
	}
	return 0
}

func byteAtColumn(text string, col int) int {
	if col <= 0 || len(text) == 0 {
		return 0
	}
	acc := 0
	g := uniseg.NewGraphemes(text)
	for g.Next() {
		start, end := g.Positions()
		w := g.Width()
		if acc+w > col {
			return start
		}
		acc += w
		if acc == col {
			return end
		}
	}
	return len(text)
}

// rowMarks collects the highlight and selection overlays for one visual row.
func (m *readerModel) rowMarks(index int, r visualRow) []rowMark {
	if r.title || r.photo || len(r.text) == 0 {
		return nil
	}
	var marks []rowMark
	if m.mem != nil {
		for _, h := range m.mem.Highlights {
			if h.Chapter != r.chapter || r.line < h.StartLine || r.line > h.EndLine {
				continue
			}
			start, end := 0, len(r.text)
			if r.line == h.StartLine {
				start = h.StartOffset - r.offset
			}
			if r.line == h.EndLine {
				end = h.EndOffset - r.offset
			}
			start = min(max(start, 0), len(r.text))
			end = min(max(end, start), len(r.text))
			if start < end {
				marks = append(marks, rowMark{Start: start, End: end, Bg: highlightBackground(h.Color)})
			}
		}
	}
	if m.selActive {
		if startRow, startByte, endRow, endByte, ok := m.selOrdered(); ok && index >= startRow && index <= endRow {
			start, end := 0, len(r.text)
			if index == startRow {
				start = startByte
			}
			if index == endRow {
				end = endByte
			}
			start = min(max(start, 0), len(r.text))
			end = min(max(end, start), len(r.text))
			if start < end {
				marks = append(marks, rowMark{Start: start, End: end, Bg: colorSelection})
			}
		}
	}
	return marks
}

// topBodyRow returns the first visible row that holds body text.
func (m *readerModel) topBodyRow() (int, visualRow, bool) {
	m.ensureLayout()
	start := m.rowIndex()
	for i := start; i < len(m.layout.rows); i++ {
		r := m.layout.rows[i]
		if !isSelectableRow(r) {
			continue
		}
		return i, r, true
	}
	return 0, visualRow{}, false
}

// sourceLineText returns the whole source line of a virtual chapter line.
func (m *readerModel) sourceLineText(chapter, virtualLine int) string {
	if m.content == nil || chapter < 0 || chapter >= len(m.content.Chapters) {
		return ""
	}
	ch := &m.content.Chapters[chapter]
	if li := virtualLine - ch.TitleHeight(); li >= 0 && li < len(ch.Lines) {
		return cleanBookText(strings.TrimSpace(ch.Lines[li]))
	}
	m.ensureLayout()
	var b strings.Builder
	prevHyphen, have := false, false
	for _, r := range m.layout.rows {
		if r.chapter != chapter || r.line != virtualLine || !isSelectableRow(r) {
			continue
		}
		if have && !prevHyphen {
			b.WriteString(" ")
		}
		b.WriteString(r.text)
		have = true
		prevHyphen = r.hyphen
	}
	return b.String()
}

func (m readerModel) copyTopQuote() (tea.Model, tea.Cmd) {
	_, r, ok := m.topBodyRow()
	if !ok {
		m.setStatus("Nothing to copy", false)
		return m, nil
	}
	text := m.sourceLineText(r.chapter, r.line)
	if text == "" {
		m.setStatus("Nothing to copy", false)
		return m, nil
	}
	m.setStatus("Quote copied", false)
	return m, tea.SetClipboard(markdownQuote(text))
}

func (m readerModel) copyTopParagraph() (tea.Model, tea.Cmd) {
	_, r, ok := m.topBodyRow()
	if !ok {
		m.setStatus("Nothing to copy", false)
		return m, nil
	}
	text := m.sourceLineText(r.chapter, r.line)
	if text == "" {
		m.setStatus("Nothing to copy", false)
		return m, nil
	}
	m.setStatus("Paragraph copied", false)
	return m, tea.SetClipboard(text)
}

func (m *readerModel) addBookmark() {
	m.ensureMem()
	for _, b := range m.mem.Bookmarks {
		if b.Chapter == m.chapterIdx && b.Line == m.lineOffset && b.Offset == m.withinLineOffset {
			m.setStatus("Bookmark already here", false)
			return
		}
	}
	preview := ""
	if _, r, ok := m.topBodyRow(); ok {
		preview = truncate(r.text, 80)
	}
	if preview == "" {
		preview = m.chapterTitle(m.chapterIdx)
	}
	m.mem.AddBookmark(m.chapterIdx, m.lineOffset, m.withinLineOffset, preview, m.percent())
	m.saveMemory()
	m.setStatus("Bookmark added", false)
}

// prompt a single-line text input for notes and bookmark names.
func (m *readerModel) openPrompt(kind, targetID, value string) {
	w, _ := termSize(m.width, m.height)
	m.promptInput.SetWidth(max(w-6, 10))
	m.promptInput.SetValue(value)
	m.promptInput.CursorEnd()
	m.promptInput.Focus()
	m.promptOpen = true
	m.promptKind = kind
	m.promptTargetID = targetID
}

func (m *readerModel) closePrompt() {
	m.promptOpen = false
	m.promptInput.Blur()
}

func promptTitle(kind string) string {
	switch kind {
	case promptNote:
		return "Note"
	case promptEditNote:
		return "Edit note"
	case promptRename:
		return "Rename bookmark"
	default:
		return "Input"
	}
}

func (m readerModel) promptKeyInput(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.closePrompt()
		return m, nil
	case "enter":
		m.applyPrompt()
		return m, nil
	}
	var cmd tea.Cmd
	m.promptInput, cmd = m.promptInput.Update(msg)
	return m, cmd
}

func (m *readerModel) applyPrompt() {
	value := m.promptInput.Value()
	kind, target := m.promptKind, m.promptTargetID
	m.closePrompt()
	m.promptKind, m.promptTargetID = "", ""
	switch kind {
	case promptNote:
		note := strings.TrimSpace(value)
		if m.saveSelectionHighlight(note, true) {
			m.setStatus("Note saved", false)
		}
	case promptEditNote:
		if m.mem != nil {
			m.mem.UpdateHighlightNote(target, strings.TrimSpace(value))
			m.saveMemory()
		}
		m.setStatus("Note saved", false)
	case promptRename:
		if m.mem != nil {
			name := strings.TrimSpace(value)
			if name == "" {
				name = "Bookmark"
			}
			m.mem.RenameBookmark(target, name)
			m.saveMemory()
		}
		m.setStatus("Bookmark renamed", false)
	}
}

// promptView draws the open text prompt over the bottom rows of the screen.
func (m readerModel) promptView() string {
	w, h := termSize(m.width, m.height)
	baseRows := strings.Split(m.renderBase(), "\n")
	box := []string{
		readDim.Render(strings.Repeat("─", w)),
		titleStyle.Render(truncate(promptTitle(m.promptKind), w)),
		fitLine("  "+m.promptInput.View(), w),
		readDim.Render(truncate("enter save · esc cancel", w)),
	}
	if len(box) >= h {
		return strings.Join(box[:h], "\n")
	}
	cut := max(len(baseRows)-(len(box)), 0)
	rows := make([]string, 0, len(baseRows)+len(box))
	rows = append(rows, baseRows[:cut]...)
	rows = append(rows, box...)
	if len(rows) > h {
		rows = rows[:h]
	}
	for len(rows) < h {
		rows = append(rows, "")
	}
	return strings.Join(rows, "\n")
}
