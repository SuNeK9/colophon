package tui

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/aliefe04/colophon/internal/memory"
)

type memItemKind int

const (
	memHighlight memItemKind = iota
	memBookmark
	memHistory
)

type memItem struct {
	kind         memItemKind
	highlight    memory.Highlight
	bookmark     memory.Bookmark
	history      memory.HistoryEntry
	historyIndex int
}

func (m *readerModel) openMemory() {
	m.ensureMem()
	m.showMemory = true
	m.memCursor = 0
	m.memScroll = 0
}

// memoryItems lists highlights, bookmarks and recent history in panel order.
func (m *readerModel) memoryItems() []memItem {
	if m.mem == nil {
		return nil
	}
	items := make([]memItem, 0, len(m.mem.Highlights)+len(m.mem.Bookmarks)+len(m.mem.History))
	for _, h := range m.mem.Highlights {
		items = append(items, memItem{kind: memHighlight, highlight: h})
	}
	for _, b := range m.mem.Bookmarks {
		items = append(items, memItem{kind: memBookmark, bookmark: b})
	}
	for i := len(m.mem.History) - 1; i >= 0; i-- {
		items = append(items, memItem{kind: memHistory, history: m.mem.History[i], historyIndex: i})
	}
	return items
}

func (m *readerModel) memoryCapacity() int {
	_, h := termSize(m.width, m.height)
	return max(h-3, 1)
}

func (m *readerModel) memMove(delta int) {
	items := m.memoryItems()
	if len(items) == 0 {
		m.memCursor, m.memScroll = 0, 0
		return
	}
	m.memCursor = min(max(m.memCursor+delta, 0), len(items)-1)
	m.memScroll = scrollWindow(m.memScroll, m.memCursor, len(items), m.memoryCapacity())
}

func (m *readerModel) memSetCursor(index int) {
	items := m.memoryItems()
	if len(items) == 0 {
		m.memCursor, m.memScroll = 0, 0
		return
	}
	m.memCursor = min(max(index, 0), len(items)-1)
	m.memScroll = scrollWindow(m.memScroll, m.memCursor, len(items), m.memoryCapacity())
}

// memKey handles the keys of the memory panel.
func (m readerModel) memKey(key string) (tea.Model, tea.Cmd) {
	m.ensureMem()
	items := m.memoryItems()
	switch key {
	case "m", "q", "esc":
		m.showMemory = false
	case "j", "down":
		m.memMove(1)
	case "k", "up":
		m.memMove(-1)
	case "g", "home":
		m.memSetCursor(0)
	case "G", "end":
		m.memSetCursor(len(items) - 1)
	case "pgdown":
		m.memMove(max(m.memoryCapacity(), 1))
	case "pgup":
		m.memMove(-max(m.memoryCapacity(), 1))
	case "enter":
		if m.memCursor < 0 || m.memCursor >= len(items) {
			return m, nil
		}
		item := items[m.memCursor]
		switch item.kind {
		case memHighlight:
			m.jumpToChapterLine(item.highlight.Chapter, item.highlight.StartLine, item.highlight.StartOffset)
		case memBookmark:
			m.jumpToChapterLine(item.bookmark.Chapter, item.bookmark.Line, item.bookmark.Offset)
		case memHistory:
			m.jumpToChapterLine(item.history.Chapter, item.history.Line, item.history.Offset)
		}
		m.showMemory = false
		m.saveMemory()
		m.setStatus("Jumped", false)
	case "d":
		if m.memCursor < 0 || m.memCursor >= len(items) {
			return m, nil
		}
		item := items[m.memCursor]
		switch item.kind {
		case memHighlight:
			m.mem.RemoveHighlight(item.highlight.ID)
		case memBookmark:
			m.mem.RemoveBookmark(item.bookmark.ID)
		case memHistory:
			if item.historyIndex >= 0 && item.historyIndex < len(m.mem.History) {
				m.mem.History = append(m.mem.History[:item.historyIndex], m.mem.History[item.historyIndex+1:]...)
			}
		}
		m.saveMemory()
		m.memSetCursor(m.memCursor)
		m.setStatus("Deleted", false)
	case "e":
		if m.memCursor < 0 || m.memCursor >= len(items) {
			return m, nil
		}
		item := items[m.memCursor]
		switch item.kind {
		case memHighlight:
			m.openPrompt(promptEditNote, item.highlight.ID, item.highlight.Note)
		case memBookmark:
			name := item.bookmark.Name
			if strings.TrimSpace(name) == "" {
				name = "Bookmark"
			}
			m.openPrompt(promptRename, item.bookmark.ID, name)
		default:
			m.setStatus("Nothing to edit", false)
		}
	case "c":
		if m.memCursor < 0 || m.memCursor >= len(items) {
			return m, nil
		}
		if item := items[m.memCursor]; item.kind == memHighlight {
			color := nextHighlightColor(item.highlight.Color)
			m.mem.SetHighlightColor(item.highlight.ID, color)
			m.saveMemory()
			m.setStatus("Highlight colour: "+color, false)
		}
	case "y":
		if m.memCursor < 0 || m.memCursor >= len(items) {
			return m, nil
		}
		item := items[m.memCursor]
		switch item.kind {
		case memHighlight:
			m.setStatus("Copied", false)
			return m, tea.SetClipboard(markdownQuote(item.highlight.Text))
		case memBookmark:
			name := item.bookmark.Name
			if strings.TrimSpace(name) == "" {
				name = "Bookmark"
			}
			line := fmt.Sprintf("- %s — %s (Chapter %d)\n", name, item.bookmark.Preview, item.bookmark.Chapter+1)
			m.setStatus("Copied", false)
			return m, tea.SetClipboard(line)
		}
	case "x":
		m.setStatus("Memory copied as Markdown", false)
		return m, tea.SetClipboard(m.mem.ExportMarkdown(m.bookTitle, m.author))
	}
	return m, nil
}

func (m *readerModel) readingStats() string {
	total := 0
	sessions := 0
	if m.mem != nil {
		total = m.mem.Stats.Seconds
		sessions = m.mem.Stats.Sessions
	}
	timeText := fmt.Sprintf("%ds", total)
	if total >= 60 {
		timeText = fmt.Sprintf("%dm", total/60)
	}
	return fmt.Sprintf("Reading time: %s · %d sessions", timeText, sessions)
}

// chapterTitle names a chapter for locations, falling back to its number.
func (m *readerModel) chapterTitle(chapter int) string {
	if m.content != nil && chapter >= 0 && chapter < len(m.content.Chapters) {
		if title := strings.TrimSpace(cleanBookText(m.content.Chapters[chapter].Title)); title != "" {
			return title
		}
	}
	if chapter < 0 {
		chapter = 0
	}
	return fmt.Sprintf("Chapter %d", chapter+1)
}

func (m *readerModel) linePreview(chapter, virtualLine int) string {
	if m.content == nil || chapter < 0 || chapter >= len(m.content.Chapters) {
		return ""
	}
	ch := &m.content.Chapters[chapter]
	li := virtualLine - ch.TitleHeight()
	if li < 0 || li >= len(ch.Lines) {
		return ""
	}
	return truncate(cleanBookText(strings.TrimSpace(ch.Lines[li])), 60)
}

func (m *readerModel) memoryRow(item memItem, selected bool, width int) string {
	avail := max(width-2, 1)
	var detail string
	switch item.kind {
	case memHighlight:
		h := item.highlight
		excerpt := ""
		if lines := strings.Split(h.Text, "\n"); len(lines) > 0 {
			excerpt = strings.TrimSpace(lines[0])
		}
		excerpt = truncate(excerpt, 60)
		detail = h.Color + " · " + excerpt
		if note := strings.TrimSpace(h.Note); note != "" {
			detail += " · Note: " + strings.Join(strings.Fields(note), " ")
		}
		detail += " · " + m.chapterTitle(h.Chapter) + " · line " + strconv.Itoa(h.StartLine)
	case memBookmark:
		b := item.bookmark
		name := strings.TrimSpace(b.Name)
		if name == "" {
			name = "Bookmark"
		}
		detail = name
		if b.Preview != "" {
			detail += " · " + b.Preview
		}
		detail += " · " + m.chapterTitle(b.Chapter) + " · line " + strconv.Itoa(b.Line)
	case memHistory:
		e := item.history
		detail = m.chapterTitle(e.Chapter) + " · line " + strconv.Itoa(e.Line)
		if preview := m.linePreview(e.Chapter, e.Line); preview != "" {
			detail += " · " + preview
		}
	}
	if selected {
		return selectedMark.Render("› ") + selectedStyle.Width(avail).Render(truncate(detail, avail))
	}
	return "  " + textStyle.Render(truncate(detail, avail))
}

func (m readerModel) memoryFooter(width int, item memItem) string {
	hints := []keyHint{{key: "enter", label: "jump"}}
	switch item.kind {
	case memHighlight:
		hints = append(hints,
			keyHint{key: "e", label: "note"},
			keyHint{key: "c", label: "colour"},
			keyHint{key: "y", label: "copy"},
			keyHint{key: "d", label: "delete"},
		)
	case memBookmark:
		hints = append(hints,
			keyHint{key: "e", label: "rename"},
			keyHint{key: "y", label: "copy"},
			keyHint{key: "d", label: "delete"},
		)
	case memHistory:
		hints = append(hints, keyHint{key: "d", label: "delete"})
	}
	hints = append(hints, keyHint{key: "x", label: "markdown"}, keyHint{key: "m", label: "close"})
	return hintLine(width, hints...)
}

// memoryView lists the book's highlights, bookmarks, history and stats.
func (m readerModel) memoryView() string {
	w, h := termSize(m.width, m.height)
	header := []string{titleRow(w, "Memory", m.bookTitle)}
	stats := mutedStyle.Render(truncate("  "+m.readingStats(), w))
	items := m.memoryItems()
	if len(items) == 0 {
		body := []string{"", mutedStyle.Render(truncate("  No bookmarks, highlights or history yet.", w)), "", stats}
		footer := hintLine(w, keyHint{"x", "markdown"}, keyHint{"m", "close"})
		return frame(w, h, header, body, []string{footer})
	}
	capacity := m.memoryCapacity()
	cursor := min(max(m.memCursor, 0), len(items)-1)
	start := scrollWindow(m.memScroll, cursor, len(items), capacity)
	end := min(start+capacity, len(items))
	body := make([]string, 0, end-start+1)
	for i := start; i < end; i++ {
		body = append(body, m.memoryRow(items[i], i == cursor, w))
	}
	body = append(body, stats)
	footer := m.memoryFooter(w, items[cursor])
	return frame(w, h, header, body, []string{footer})
}
