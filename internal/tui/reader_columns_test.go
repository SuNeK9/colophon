package tui

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/aliefe04/colophon/internal/reader"
	"github.com/charmbracelet/x/ansi"
)

// splitColumns returns the left and right column text of every rendered row
// that carries the two-column gutter.
func splitColumns(view string) (left, right []string) {
	for _, line := range strings.Split(ansi.Strip(view), "\n") {
		plain := strings.TrimLeft(line, " ")
		if i := strings.Index(plain, "│"); i >= 0 {
			left = append(left, strings.TrimRight(plain[:i], " "))
			right = append(right, strings.TrimLeft(plain[i+utf8.RuneLen('│'):], " "))
		}
	}
	return left, right
}

func TestWideTerminalShowsTwoColumns(t *testing.T) {
	m := numberedReader()
	m.width, m.height = 160, 24
	if got := m.columns(); got != 2 {
		t.Fatalf("columns at width 160 = %d, want 2", got)
	}
	view := m.render()
	assertFits(t, view, 160, 24)
	left, right := splitColumns(view)
	if len(left) == 0 {
		t.Fatal("wide terminal rendered no column gutter")
	}
	leftWords := numberedWord.FindAllString(strings.Join(left, " "), -1)
	rightWords := numberedWord.FindAllString(strings.Join(right, " "), -1)
	if len(leftWords) == 0 || len(rightWords) == 0 {
		t.Fatalf("columns are unevenly filled: left %d words, right %d words", len(leftWords), len(rightWords))
	}
	if leftWords[0] != "WORD001" {
		t.Fatalf("left column starts with %q, want WORD001", leftWords[0])
	}
	if rightWords[0] <= leftWords[len(leftWords)-1] {
		t.Fatalf("reading order broke: left ends at %q, right starts at %q", leftWords[len(leftWords)-1], rightWords[0])
	}
}

func TestNarrowTerminalKeepsOneColumn(t *testing.T) {
	m := numberedReader()
	m.width, m.height = 120, 24
	if got := m.columns(); got != 1 {
		t.Fatalf("columns at width 120 = %d, want 1", got)
	}
	view := m.render()
	assertFits(t, view, 120, 24)
	if strings.Contains(ansi.Strip(view), "│") {
		t.Fatal("narrow terminal rendered a column gutter")
	}
}

func TestColumnsFollowReadingWidth(t *testing.T) {
	m := numberedReader()
	m.width, m.height = 160, 24
	m.prefs.ReadingWidth = 100
	if got := m.columns(); got != 1 {
		t.Fatalf("columns at width 160 with reading width 100 = %d, want 1", got)
	}
	m.width = 210
	if got := m.columns(); got != 2 {
		t.Fatalf("columns at width 210 with reading width 100 = %d, want 2", got)
	}
	m.width = 90
	m.prefs.ReadingWidth = 40
	if got := m.columns(); got != 2 {
		t.Fatalf("columns at width 90 with reading width 40 = %d, want 2", got)
	}
}

func TestTwoColumnPageTurnsCoverLongParagraphExactlyOnce(t *testing.T) {
	m := numberedReader()
	m.width, m.height = 160, 24
	var got []string
	seam := false
	for range 100 {
		view := m.render()
		assertFits(t, view, 160, 24)
		left, right := splitColumns(view)
		if len(left) == 0 {
			t.Fatal("page turn left two-column mode")
		}
		ordered := append(append([]string{}, left...), right...)
		for _, line := range ordered {
			got = append(got, numberedWord.FindAllString(line, -1)...)
		}
		seam = seam || strings.Contains(ansi.Strip(view), "CHAPTER_SEAM")
		before := m.rowIndex()
		m.pageDown()
		if before == m.rowIndex() {
			break
		}
	}
	expected := make([]string, 0, 360)
	for i := 1; i <= 360; i++ {
		expected = append(expected, fmt.Sprintf("WORD%03d", i))
	}
	if !reflect.DeepEqual(got, expected) {
		t.Fatalf("two-column page turns lost or repeated words: got %d ordered words, want 360", len(got))
	}
	if !seam {
		t.Fatal("two-column page turns did not expose the next chapter")
	}
}

func TestOverlayPhotosKeepOneColumn(t *testing.T) {
	photo := reader.EmbeddedImage{LineOffset: 1, Alt: "Photo", Width: 2, Height: 2}
	content := &reader.BookContent{Chapters: []reader.Chapter{{Lines: []string{"Before photo.", "AFTER_PHOTO"}, Images: []reader.EmbeddedImage{photo}}}}
	m := newReaderModel(content, "photo-columns", "Photo columns", nil, 160, 24)
	if got := m.columns(); got != 1 {
		t.Fatalf("columns with overlaid photos = %d, want 1", got)
	}
	m.prefs.ImageMode = "captions"
	if got := m.columns(); got != 2 {
		t.Fatalf("columns with caption-only photos = %d, want 2", got)
	}
}
