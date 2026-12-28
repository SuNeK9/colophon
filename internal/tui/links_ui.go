package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
)

type linkKey struct {
	chapter int
	href    string
}

// linkItem is one link found on the visible page.
type linkItem struct {
	chapter int
	href    string
	label   string
}

// isExternalHref reports whether href points outside the book.
func isExternalHref(href string) bool {
	href = strings.TrimSpace(href)
	if href == "" || strings.HasPrefix(href, "#") {
		return false
	}
	lower := strings.ToLower(href)
	for _, prefix := range []string{"http://", "https://", "mailto:", "tel:"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return strings.Contains(href, "://")
}

// chapterTitleOr returns the chapter title, or its number when untitled.
func (m *readerModel) chapterTitleOr(chapter int) string {
	return m.chapterTitle(chapter)
}

// visibleLinks lists the links of the body rows on the current page.
func (m *readerModel) visibleLinks() []linkItem {
	if m.content == nil {
		return nil
	}
	m.ensureLayout()
	start := m.rowIndex()
	end := min(start+m.textCapacity(), len(m.layout.rows))
	seen := make(map[linkKey]bool)
	items := make([]linkItem, 0, 4)
	for i := start; i < end; i++ {
		r := m.layout.rows[i]
		if r.title || r.photo {
			continue
		}
		for _, span := range r.spans {
			if span.Link == "" {
				continue
			}
			key := linkKey{chapter: r.chapter, href: span.Link}
			if seen[key] {
				continue
			}
			seen[key] = true
			items = append(items, linkItem{chapter: r.chapter, href: span.Link, label: m.linkLabel(r.chapter, span.Link)})
			if len(items) >= 50 {
				return items
			}
		}
	}
	return items
}

// linkLabel names a link for the picker.
func (m *readerModel) linkLabel(chapter int, href string) string {
	if isExternalHref(href) {
		return "↗ " + href
	}
	if m.content != nil {
		if target, line, ok := m.content.ResolveLink(chapter, href); ok {
			title := m.chapterTitleOr(target)
			if line >= 0 {
				return fmt.Sprintf("%s · line %d", title, line+1)
			}
			return title
		}
	}
	return "Unresolved: " + href
}

// openLinks opens the link picker for the visible page.
func (m readerModel) openLinks() (tea.Model, tea.Cmd) {
	items := m.visibleLinks()
	switch len(items) {
	case 0:
		m.setStatus("No links on this page", false)
		return m, nil
	case 1:
		return m.followLink(items[0])
	}
	m.links = items
	m.showLinks = true
	m.linkCursor = 0
	m.linkScroll = 0
	return m, nil
}

// followLink copies an external link or jumps to an internal target.
func (m readerModel) followLink(item linkItem) (tea.Model, tea.Cmd) {
	m.showLinks = false
	if isExternalHref(item.href) {
		m.setStatus("External link copied: "+item.href, false)
		return m, tea.SetClipboard(item.href)
	}
	if m.content == nil {
		m.setStatus("Link target not found", true)
		return m, nil
	}
	chapter, line, ok := m.content.ResolveLink(item.chapter, item.href)
	if !ok {
		m.setStatus("Link target not found", true)
		return m, nil
	}
	virtual := 0
	if line >= 0 && chapter >= 0 && chapter < len(m.content.Chapters) {
		virtual = m.content.Chapters[chapter].TitleHeight() + line
	}
	m.pushHistory()
	m.jumpToChapterLineRaw(chapter, virtual, 0)
	m.setStatus("Jumped to "+m.chapterTitleOr(chapter), false)
	return m, nil
}

func (m *readerModel) linkCapacity() int {
	_, h := termSize(m.width, m.height)
	return max(h-2, 1)
}

func (m *readerModel) linkMove(delta int) {
	total := len(m.links)
	if total == 0 {
		m.linkCursor, m.linkScroll = 0, 0
		return
	}
	m.linkCursor = min(max(m.linkCursor+delta, 0), total-1)
	m.linkScroll = scrollWindow(m.linkScroll, m.linkCursor, total, m.linkCapacity())
}

func (m *readerModel) linkSetCursor(index int) {
	total := len(m.links)
	if total == 0 {
		m.linkCursor, m.linkScroll = 0, 0
		return
	}
	m.linkCursor = min(max(index, 0), total-1)
	m.linkScroll = scrollWindow(m.linkScroll, m.linkCursor, total, m.linkCapacity())
}

// linksKey handles the keys of the open link picker.
func (m readerModel) linksKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "q", "esc":
		m.showLinks = false
	case "j", "down":
		m.linkMove(1)
	case "k", "up":
		m.linkMove(-1)
	case "g", "home":
		m.linkSetCursor(0)
	case "G", "end":
		m.linkSetCursor(len(m.links) - 1)
	case "pgdown":
		m.linkMove(m.linkCapacity())
	case "pgup":
		m.linkMove(-m.linkCapacity())
	case "enter":
		if m.linkCursor < 0 || m.linkCursor >= len(m.links) {
			m.showLinks = false
			return m, nil
		}
		return m.followLink(m.links[m.linkCursor])
	case "ctrl+c":
		m.invalidate()
		return m, tea.Quit
	}
	return m, nil
}

// linksView lists the links of the current page with the cursor in view.
func (m readerModel) linksView() string {
	w, h := termSize(m.width, m.height)
	header := []string{titleRow(w, "Links on this page", "")}
	footer := truncate("enter follow · esc close", w)
	if len(m.links) == 0 {
		return frame(w, h, header, []string{"", mutedStyle.Render(truncate("  No links on this page.", w))}, []string{footer})
	}
	capacity := m.linkCapacity()
	cursor := min(max(m.linkCursor, 0), len(m.links)-1)
	start := scrollWindow(m.linkScroll, cursor, len(m.links), capacity)
	end := min(start+capacity, len(m.links))
	body := make([]string, 0, end-start)
	for i := start; i < end; i++ {
		title := truncate(m.links[i].label, max(w-2, 1))
		if i == cursor {
			body = append(body, selectedMark.Render("› ")+selectedStyle.Width(max(w-2, 1)).Render(title))
		} else {
			body = append(body, "  "+textStyle.Render(title))
		}
	}
	return frame(w, h, header, body, []string{footer})
}
