package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/aliefe04/colophon/internal/reader"
)

func fakeSDCV(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "sdcv")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatalf("write fake sdcv: %v", err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func dictTestReader() readerModel {
	content := &reader.BookContent{Chapters: []reader.Chapter{{Lines: []string{"alpha beta."}}}}
	return newReaderModel(content, "dict-book", "Dict Book", nil, 80, 24)
}

func TestSelectionDictionaryMissingToolAndEmptySelection(t *testing.T) {
	isolateHome(t)
	t.Setenv("PATH", t.TempDir())

	m := dictTestReader()
	m = sendKey(t, m, "v")
	m, cmd := sendKeyWithCmd(t, m, "w")
	if cmd != nil {
		t.Fatal("empty selection returned a dictionary command")
	}
	if m.statusMsg != "Select a word first" || !m.selActive {
		t.Fatalf("empty selection = cmd %v status %q active %v", cmd != nil, m.statusMsg, m.selActive)
	}

	m = sendSpecial(t, m, tea.KeyRight)
	m, cmd = sendKeyWithCmd(t, m, "w")
	if cmd != nil {
		t.Fatal("missing sdcv returned a dictionary command")
	}
	if m.statusMsg != "Dictionary needs sdcv (install the sdcv package)" {
		t.Fatalf("status = %q", m.statusMsg)
	}
	if !m.selActive {
		t.Fatal("missing sdcv closed the selection")
	}
}

func TestSelectionDictionaryLookupOverlayAndKeys(t *testing.T) {
	isolateHome(t)
	fakeSDCV(t, "printf 'alpha: first letter\\nbeta: second letter\\n'\n")

	m := dictTestReader()
	m = sendKey(t, m, "v")
	m = sendSpecial(t, m, tea.KeyEnd)
	m, cmd := sendKeyWithCmd(t, m, "w")
	if cmd == nil {
		t.Fatal("w did not return a dictionary command")
	}
	msg, ok := cmd().(dictMsg)
	if !ok {
		t.Fatalf("command message = %T, want dictMsg", msg)
	}
	if msg.session != m.session || msg.word != "alpha beta." || msg.err != nil {
		t.Fatalf("dictMsg = %+v", msg)
	}
	if !strings.Contains(msg.text, "alpha: first letter") || !strings.Contains(msg.text, "beta: second letter") {
		t.Fatalf("dictMsg text = %q", msg.text)
	}

	updated, _ := m.Update(msg)
	m = updated.(readerModel)
	if !m.showDict || m.dictWord != "alpha beta." || len(m.dictLines) == 0 || m.dictScroll != 0 {
		t.Fatalf("overlay = show %v word %q lines %d scroll %d", m.showDict, m.dictWord, len(m.dictLines), m.dictScroll)
	}
	view := m.render()
	assertContains(t, view, "Dictionary: alpha beta.")
	assertContains(t, view, "alpha: first letter")
	assertContains(t, view, "j/k scroll · esc close")
	assertFits(t, view, 80, 24)

	m = send(m, tea.WindowSizeMsg{Width: 20, Height: 8}).(readerModel)
	assertContains(t, m.render(), "Dictionary:")
	assertFits(t, m.render(), 20, 8)
	m = send(m, tea.WindowSizeMsg{Width: 80, Height: 24}).(readerModel)

	m = sendSpecial(t, m, tea.KeyEsc)
	if m.showDict {
		t.Fatal("esc did not close the dictionary overlay")
	}
	if !m.selActive {
		t.Fatal("closing the dictionary ended the selection")
	}

	updated, _ = m.Update(msg)
	m = updated.(readerModel)
	m = sendKey(t, m, "w")
	if m.showDict || !m.selActive {
		t.Fatalf("w close = show %v active %v", m.showDict, m.selActive)
	}

	updated, _ = m.Update(msg)
	m = updated.(readerModel)
	m = sendKey(t, m, "q")
	if m.showDict || !m.selActive {
		t.Fatalf("q close = show %v active %v", m.showDict, m.selActive)
	}
	m = sendSpecial(t, m, tea.KeyEsc)
	if m.selActive {
		t.Fatal("esc did not end the selection after the dictionary closed")
	}
}

func TestDictionaryOverlayScrollsLongText(t *testing.T) {
	isolateHome(t)
	m := dictTestReader()
	var lines []string
	for i := range 60 {
		lines = append(lines, "definition line number "+string(rune('A'+i%26)))
	}
	updated, _ := m.Update(dictMsg{session: m.session, word: "word", text: strings.Join(lines, "\n")})
	m = updated.(readerModel)
	if !m.showDict {
		t.Fatal("dictMsg did not open the overlay")
	}
	capacity := m.dictCapacity()
	maxScroll := len(m.dictLines) - capacity
	if maxScroll <= 0 {
		t.Fatalf("test text does not scroll: lines %d capacity %d", len(m.dictLines), capacity)
	}

	m = sendKey(t, m, "j")
	if m.dictScroll != 1 {
		t.Fatalf("j scroll = %d, want 1", m.dictScroll)
	}
	m = sendKey(t, m, "k")
	if m.dictScroll != 0 {
		t.Fatalf("k scroll = %d, want 0", m.dictScroll)
	}
	m = sendSpecial(t, m, tea.KeyPgDown)
	if m.dictScroll != capacity {
		t.Fatalf("pgdown scroll = %d, want %d", m.dictScroll, capacity)
	}
	m = sendKey(t, m, "G")
	if m.dictScroll != maxScroll {
		t.Fatalf("G scroll = %d, want %d", m.dictScroll, maxScroll)
	}
	assertFits(t, m.render(), 80, 24)
	m = sendKey(t, m, "g")
	if m.dictScroll != 0 {
		t.Fatalf("g scroll = %d, want 0", m.dictScroll)
	}
	m = sendSpecial(t, m, tea.KeyPgUp)
	if m.dictScroll != 0 {
		t.Fatalf("pgup scroll = %d, want 0", m.dictScroll)
	}
}

func TestSelectionDictionaryErrorsAndOtherSession(t *testing.T) {
	isolateHome(t)
	fakeSDCV(t, "exit 1\n")

	m := dictTestReader()
	m = sendKey(t, m, "v")
	m = sendSpecial(t, m, tea.KeyEnd)
	m, cmd := sendKeyWithCmd(t, m, "w")
	if cmd == nil {
		t.Fatal("w returned no command with sdcv present")
	}
	updated, _ := m.Update(cmd())
	m = updated.(readerModel)
	if m.showDict || m.statusMsg != "No definition for alpha beta." || !m.statusIsError {
		t.Fatalf("error result = show %v status %q err %v", m.showDict, m.statusMsg, m.statusIsError)
	}

	fakeSDCV(t, "exit 0\n")
	updated, _ = m.Update(dictMsg{session: m.session, word: "word", err: nil, text: ""})
	m = updated.(readerModel)
	if m.showDict || m.statusMsg != "No definition for word" || m.statusIsError {
		t.Fatalf("empty result = show %v status %q err %v", m.showDict, m.statusMsg, m.statusIsError)
	}

	updated, _ = m.Update(dictMsg{session: m.session + 1, word: "other", text: "definition"})
	m = updated.(readerModel)
	if m.showDict || len(m.dictLines) != 0 {
		t.Fatal("dictMsg for another session was applied")
	}
}
