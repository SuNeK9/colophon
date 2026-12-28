package tui

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/aliefe04/colophon/internal/reader"
)

func buildTestEPUB(t *testing.T, docs map[string]string, spine []string) []byte {
	t.Helper()
	files := map[string]string{
		"META-INF/container.xml": `<?xml version="1.0"?><container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`,
	}
	var manifest, spineXML strings.Builder
	for id, doc := range docs {
		files["OEBPS/"+id+".xhtml"] = doc
		fmt.Fprintf(&manifest, `<item id="%s" href="%s.xhtml" media-type="application/xhtml+xml"/>`, id, id)
	}
	for _, idref := range spine {
		fmt.Fprintf(&spineXML, `<itemref idref="%s"/>`, idref)
	}
	files["OEBPS/content.opf"] = `<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0"><metadata/><manifest>` +
		manifest.String() + `</manifest><spine>` + spineXML.String() + `</spine></package>`

	buf := new(bytes.Buffer)
	zw := zip.NewWriter(buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func linkedBookContent(t *testing.T) *reader.BookContent {
	t.Helper()
	docs := map[string]string{
		"one": "<html><head><title>One</title></head><body>" +
			`<p>Go to <a href="two.xhtml#target">second target</a>.</p>` +
			`<p>Visit <a href="https://example.com/a">the site</a>.</p>` +
			`<p>Chapter start <a href="two.xhtml">second chapter</a>.</p>` +
			`</body></html>`,
		"two": `<html><head><title>Two</title></head><body><p>First.</p><p id="target">Target point.</p></body></html>`,
	}
	content, err := reader.ParseEPUB(buildTestEPUB(t, docs, []string{"one", "two"}))
	if err != nil {
		t.Fatalf("ParseEPUB: %v", err)
	}
	return content
}

func plainLinkContent(line string, spans ...reader.Span) *reader.BookContent {
	return &reader.BookContent{Chapters: []reader.Chapter{{
		Title: "One",
		Lines: []string{line},
		Spans: [][]reader.Span{spans},
	}}}
}

func TestLinkPickerListsVisibleLinksAndFollowsInternal(t *testing.T) {
	isolateHome(t)
	content := linkedBookContent(t)
	m := newReaderModel(content, "links-internal", "Linked Book", nil, 80, 24)

	items := m.visibleLinks()
	if len(items) != 3 {
		t.Fatalf("visible links = %d, want 3: %+v", len(items), items)
	}
	chap, line, ok := content.ResolveLink(0, "two.xhtml#target")
	if !ok || chap != 1 || line < 0 {
		t.Fatalf("ResolveLink(two.xhtml#target) = (%d, %d, %v)", chap, line, ok)
	}
	wantFirst := fmt.Sprintf("Two · line %d", line+1)
	if items[0].href != "two.xhtml#target" || items[0].label != wantFirst {
		t.Fatalf("first link = %+v, want href two.xhtml#target label %q", items[0], wantFirst)
	}
	if items[1].href != "https://example.com/a" || items[1].label != "↗ https://example.com/a" {
		t.Fatalf("second link = %+v", items[1])
	}
	if items[2].href != "two.xhtml" || items[2].label != "Two" {
		t.Fatalf("third link = %+v, want chapter title Two", items[2])
	}

	updated, cmd := m.Update(enterKey)
	m = updated.(readerModel)
	if cmd != nil {
		t.Fatal("opening the link picker returned a command")
	}
	if !m.showLinks || len(m.links) != 3 || m.linkCursor != 0 {
		t.Fatalf("picker = show %v links %d cursor %d", m.showLinks, len(m.links), m.linkCursor)
	}
	view := m.render()
	assertContains(t, view, "Links on this page")
	assertContains(t, view, wantFirst)
	assertContains(t, view, "enter follow · esc close")
	assertFits(t, view, 80, 24)

	m = send(m, tea.WindowSizeMsg{Width: 20, Height: 8}).(readerModel)
	assertContains(t, m.render(), "Links on this page")
	assertFits(t, m.render(), 20, 8)
	m = send(m, tea.WindowSizeMsg{Width: 80, Height: 24}).(readerModel)

	m = sendKey(t, m, "j")
	if m.linkCursor != 1 {
		t.Fatalf("j moved cursor to %d, want 1", m.linkCursor)
	}
	m = sendKey(t, m, "k")
	if m.linkCursor != 0 {
		t.Fatalf("k moved cursor to %d, want 0", m.linkCursor)
	}
	m = sendKey(t, m, "G")
	if m.linkCursor != 2 {
		t.Fatalf("G moved cursor to %d, want 2", m.linkCursor)
	}
	m = sendKey(t, m, "g")
	if m.linkCursor != 0 {
		t.Fatalf("g moved cursor to %d, want 0", m.linkCursor)
	}
	m = sendSpecial(t, m, tea.KeyPgDown)
	if m.linkCursor != 2 {
		t.Fatalf("pgdown moved cursor to %d, want 2", m.linkCursor)
	}
	m = sendSpecial(t, m, tea.KeyPgUp)
	if m.linkCursor != 0 {
		t.Fatalf("pgup moved cursor to %d, want 0", m.linkCursor)
	}

	updated, cmd = m.Update(enterKey)
	m = updated.(readerModel)
	if cmd != nil {
		t.Fatal("following an internal link returned a command")
	}
	if m.showLinks {
		t.Fatal("following a link left the picker open")
	}
	if m.chapterIdx != chap || m.lineOffset != content.Chapters[chap].TitleHeight()+line {
		t.Fatalf("jump = chapter %d line %d, want chapter %d line %d", m.chapterIdx, m.lineOffset, chap, content.Chapters[chap].TitleHeight()+line)
	}
	if m.withinLineOffset != 0 || m.withinLinePart != 0 {
		t.Fatalf("jump kept within-line position %d/%d", m.withinLineOffset, m.withinLinePart)
	}
	if m.statusMsg != "Jumped to Two" {
		t.Fatalf("status = %q, want Jumped to Two", m.statusMsg)
	}
	if len(m.mem.History) != 1 || m.mem.History[0].Chapter != 0 {
		t.Fatalf("history = %+v, want one entry from chapter 0", m.mem.History)
	}
}

func TestLinkPickerFollowsExternalAndChapterStart(t *testing.T) {
	isolateHome(t)
	content := linkedBookContent(t)

	m := newReaderModel(content, "links-external", "Linked Book", nil, 80, 24)
	m = sendSpecial(t, m, tea.KeyEnter) // open picker
	m = sendKey(t, m, "j")              // external link
	updated, cmd := m.Update(enterKey)
	m = updated.(readerModel)
	if cmd == nil {
		t.Fatal("external link did not return a clipboard command")
	}
	if got := fmt.Sprint(cmd()); got != "https://example.com/a" {
		t.Fatalf("clipboard = %q, want external URL", got)
	}
	if m.statusMsg != "External link copied: https://example.com/a" {
		t.Fatalf("status = %q", m.statusMsg)
	}
	if m.showLinks {
		t.Fatal("external link left the picker open")
	}

	m = newReaderModel(content, "links-chapter", "Linked Book", nil, 80, 24)
	m = sendSpecial(t, m, tea.KeyEnter)
	m = sendKey(t, m, "G")
	updated, _ = m.Update(enterKey)
	m = updated.(readerModel)
	if m.chapterIdx != 1 || m.lineOffset != 0 {
		t.Fatalf("chapter link = chapter %d line %d, want chapter 1 line 0", m.chapterIdx, m.lineOffset)
	}
	if m.statusMsg != "Jumped to Two" {
		t.Fatalf("status = %q, want Jumped to Two", m.statusMsg)
	}
}

func TestLinkPickerNoLinksSingleLinkAndErrors(t *testing.T) {
	isolateHome(t)
	empty := newReaderModel(plainLinkContent("No links here."), "links-none", "None", nil, 80, 24)
	updated, cmd := empty.Update(enterKey)
	empty = updated.(readerModel)
	if cmd != nil || empty.showLinks || empty.statusMsg != "No links on this page" {
		t.Fatalf("no-links enter = cmd %v picker %v status %q", cmd != nil, empty.showLinks, empty.statusMsg)
	}

	single := newReaderModel(plainLinkContent("Read https://example.com now.", reader.Span{Start: 5, End: 24, Link: "https://example.com"}), "links-one", "One", nil, 80, 24)
	updated, cmd = single.Update(enterKey)
	single = updated.(readerModel)
	if cmd == nil || single.showLinks {
		t.Fatalf("single external link = cmd %v picker %v", cmd != nil, single.showLinks)
	}
	if single.statusMsg != "External link copied: https://example.com" {
		t.Fatalf("status = %q", single.statusMsg)
	}
	if got := fmt.Sprint(cmd()); got != "https://example.com" {
		t.Fatalf("clipboard = %q", got)
	}

	unresolved := newReaderModel(plainLinkContent("Broken link here.", reader.Span{Start: 7, End: 11, Link: "missing.xhtml"}), "links-broken", "Broken", nil, 80, 24)
	items := unresolved.visibleLinks()
	if len(items) != 1 || items[0].label != "Unresolved: missing.xhtml" {
		t.Fatalf("unresolved items = %+v", items)
	}
	updated, cmd = unresolved.Update(enterKey)
	unresolved = updated.(readerModel)
	if cmd != nil || unresolved.showLinks || unresolved.statusMsg != "Link target not found" {
		t.Fatalf("unresolved enter = cmd %v picker %v status %q", cmd != nil, unresolved.showLinks, unresolved.statusMsg)
	}

	duplicate := newReaderModel(plainLinkContent("one two", reader.Span{Start: 0, End: 3, Link: "https://x.test"}, reader.Span{Start: 4, End: 7, Link: "https://x.test"}), "links-dup", "Dup", nil, 80, 24)
	if got := len(duplicate.visibleLinks()); got != 1 {
		t.Fatalf("duplicate links = %d, want 1", got)
	}

	titled := newReaderModel(&reader.BookContent{Chapters: []reader.Chapter{{Title: "  Opening  "}, {}}}, "links-titles", "Titles", nil, 80, 24)
	if got := titled.chapterTitleOr(0); got != "Opening" {
		t.Fatalf("chapterTitleOr(0) = %q, want Opening", got)
	}
	if got := titled.chapterTitleOr(1); got != "Chapter 2" {
		t.Fatalf("chapterTitleOr(1) = %q, want Chapter 2", got)
	}
}

func TestLinkPickerClosesOnEscapeAndCapsAtFifty(t *testing.T) {
	isolateHome(t)
	var b strings.Builder
	var spans []reader.Span
	for i := range 60 {
		if i > 0 {
			b.WriteString(" ")
		}
		start := b.Len()
		href := fmt.Sprintf("https://example.com/%02d", i)
		b.WriteString(href)
		spans = append(spans, reader.Span{Start: start, End: b.Len(), Link: href})
	}
	content := &reader.BookContent{Chapters: []reader.Chapter{{Lines: []string{b.String()}, Spans: [][]reader.Span{spans}}}}
	m := newReaderModel(content, "links-cap", "Cap", nil, 400, 100)
	items := m.visibleLinks()
	if len(items) != 50 {
		t.Fatalf("visible links = %d, want 50", len(items))
	}
	if items[0].href != "https://example.com/00" || items[49].href != "https://example.com/49" {
		t.Fatalf("link order = %q .. %q", items[0].href, items[49].href)
	}

	updated, _ := m.Update(enterKey)
	m = updated.(readerModel)
	if !m.showLinks {
		t.Fatal("enter did not open the link picker")
	}
	m = sendSpecial(t, m, tea.KeyEsc)
	if m.showLinks {
		t.Fatal("esc did not close the link picker")
	}
	updated, _ = m.Update(enterKey)
	m = updated.(readerModel)
	m = sendKey(t, m, "q")
	if m.showLinks {
		t.Fatal("q did not close the link picker")
	}
}
