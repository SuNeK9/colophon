package tui

import (
	"context"
	"os/exec"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

type dictMsg struct {
	session uint64
	word    string
	text    string
	err     error
}

// lookupSelection looks up the selected text with sdcv.
func (m *readerModel) lookupSelection() tea.Cmd {
	text := strings.TrimSpace(m.selectionText())
	if text == "" {
		m.setStatus("Select a word first", false)
		return nil
	}
	if _, err := exec.LookPath("sdcv"); err != nil {
		m.setStatus("Dictionary needs sdcv (install the sdcv package)", false)
		return nil
	}
	word := strings.Join(strings.Fields(text), " ")
	if r := []rune(word); len(r) > 64 {
		word = string(r[:64])
	}
	session := m.session
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "sdcv", "-n", "--", word)
		cmd.Stdin = strings.NewReader("")
		out, err := cmd.CombinedOutput()
		return dictMsg{session: session, word: word, text: strings.TrimSpace(string(out)), err: err}
	}
}

// onDict shows the dictionary result in an overlay.
func (m readerModel) onDict(msg dictMsg) (tea.Model, tea.Cmd) {
	if msg.session != m.session {
		return m, nil
	}
	if msg.err != nil {
		m.setStatus("No definition for "+msg.word, true)
		return m, nil
	}
	trimmed := strings.TrimSpace(msg.text)
	if trimmed == "" {
		m.setStatus("No definition for "+msg.word, false)
		return m, nil
	}
	w, _ := termSize(m.width, m.height)
	width := max(w-4, 1)
	text := strings.ReplaceAll(trimmed, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var lines []string
	for _, raw := range strings.Split(text, "\n") {
		raw = strings.TrimRight(raw, " \t")
		if raw == "" {
			lines = append(lines, "")
			continue
		}
		lines = append(lines, wrapText(raw, width)...)
	}
	m.showDict = true
	m.dictWord = msg.word
	m.dictLines = lines
	m.dictScroll = 0
	return m, nil
}

func (m *readerModel) dictCapacity() int {
	_, h := termSize(m.width, m.height)
	return max(h-2, 1)
}

func (m *readerModel) dictMaxScroll() int {
	return max(len(m.dictLines)-m.dictCapacity(), 0)
}

func (m *readerModel) dictScrollBy(delta int) {
	m.dictScroll = min(max(m.dictScroll+delta, 0), m.dictMaxScroll())
}

func (m *readerModel) dictScrollTo(pos int) {
	m.dictScroll = min(max(pos, 0), m.dictMaxScroll())
}

// dictKey handles the keys of the open dictionary overlay.
func (m readerModel) dictKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "q", "esc", "w":
		m.showDict = false
	case "j", "down":
		m.dictScrollBy(1)
	case "k", "up":
		m.dictScrollBy(-1)
	case "pgdown":
		m.dictScrollBy(m.dictCapacity())
	case "pgup":
		m.dictScrollBy(-m.dictCapacity())
	case "g", "home":
		m.dictScrollTo(0)
	case "G", "end":
		m.dictScrollTo(m.dictMaxScroll())
	case "ctrl+c":
		m.invalidate()
		return m, tea.Quit
	}
	return m, nil
}

// dictView shows the definition with a scroll window.
func (m readerModel) dictView() string {
	w, h := termSize(m.width, m.height)
	header := []string{titleRow(w, "Dictionary: "+m.dictWord, "")}
	capacity := m.dictCapacity()
	start := min(max(m.dictScroll, 0), m.dictMaxScroll())
	end := min(start+capacity, len(m.dictLines))
	body := make([]string, 0, end-start)
	for i := start; i < end; i++ {
		body = append(body, truncate(m.dictLines[i], w))
	}
	footer := truncate("j/k scroll · esc close", w)
	return frame(w, h, header, body, []string{footer})
}
