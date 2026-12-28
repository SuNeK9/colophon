package reader

import (
	"strings"
	"testing"
)

func TestLinkSpansRecordHrefAndUnderline(t *testing.T) {
	body := `<p>Read <a href="two.xhtml#part">the <em>whole</em> section</a> today.</p>` +
		`<p>  <a href="https://example.com/a?b=1">  spaced link  </a>  </p>` +
		`<p><a href="nested.xhtml"><strong>Bold <em>deep</em></strong> tail</a>.</p>`
	content, err := ParseEPUB(buildEPUB(t, map[string]string{"one": testXHTML("T", body)}, []string{"one"}))
	if err != nil {
		t.Fatalf("ParseEPUB: %v", err)
	}
	chapter := content.Chapters[0]

	expectSpan := func(lineText, word string, italic, bold, under bool, link string) {
		t.Helper()
		index := lineIndex(chapter, lineText)
		if index < 0 {
			t.Fatalf("line %q is missing; chapter lines are %q", lineText, chapter.Lines)
		}
		start := strings.Index(lineText, word)
		if start < 0 {
			t.Fatalf("word %q is not in line %q", word, lineText)
		}
		want := Span{Start: start, End: start + len(word), Italic: italic, Bold: bold, Under: under, Link: link}
		for _, span := range chapter.SpansAt(index) {
			if span == want {
				return
			}
		}
		t.Errorf("line %q spans = %+v, want a span %+v for %q", lineText, chapter.SpansAt(index), want, word)
	}

	expectSpan("Read the whole section today.", "the", false, false, true, "two.xhtml#part")
	expectSpan("Read the whole section today.", "whole", true, false, true, "two.xhtml#part")
	expectSpan("Read the whole section today.", "section", false, false, true, "two.xhtml#part")
	expectSpan("spaced link", "spaced link", false, false, true, "https://example.com/a?b=1")
	expectSpan("Bold deep tail.", "Bold", false, true, true, "nested.xhtml")
	expectSpan("Bold deep tail.", "deep", true, true, true, "nested.xhtml")
	expectSpan("Bold deep tail.", "tail", false, false, true, "nested.xhtml")

	for i, line := range chapter.Lines {
		for _, span := range chapter.SpansAt(i) {
			if span.Start < 0 || span.End > len(line) || span.Start >= span.End {
				t.Errorf("line %d span %+v is outside line %q", i, span, line)
			}
		}
	}
}

func TestNoLinkSpansWithoutHref(t *testing.T) {
	body := `<p>An <a id="anchor">anchor without a target</a> here.</p>`
	content, err := ParseEPUB(buildEPUB(t, map[string]string{"one": testXHTML("T", body)}, []string{"one"}))
	if err != nil {
		t.Fatalf("ParseEPUB: %v", err)
	}
	chapter := content.Chapters[0]
	for i := range chapter.Lines {
		for _, span := range chapter.SpansAt(i) {
			if span.Link != "" || span.Under {
				t.Errorf("line %d span %+v has a link without href", i, span)
			}
		}
	}
}

func TestResolveLink(t *testing.T) {
	content := &BookContent{Chapters: []Chapter{
		{source: "OEBPS/text/ch1.xhtml", ids: map[string]int{"start": 2}},
		{source: "OEBPS/text/sub/ch2.xhtml", ids: map[string]int{"sec": 4, "sec tion": 5, "bad%zz": 6}},
		{source: "OEBPS/text/ch 3.xhtml", ids: map[string]int{}},
		{source: "OEBPS/other/unique.xhtml"},
		{source: "OEBPS/a/dup.xhtml"},
		{source: "OEBPS/b/dup.xhtml"},
		{source: "OEBPS/text/raw%zz.xhtml"},
	}}
	cases := []struct {
		name     string
		from     int
		href     string
		wantChap int
		wantLine int
		wantOK   bool
	}{
		{"same chapter fragment", 1, "#sec", 1, 4, true},
		{"same chapter missing fragment", 1, "  #missing  ", 1, -1, true},
		{"cross chapter parent path", 1, "../ch1.xhtml#start", 0, 2, true},
		{"percent encoded path", 0, "ch%203.xhtml#gone", 2, -1, true},
		{"percent encoded fragment", 1, "#sec%20tion", 1, 5, true},
		{"bad fragment escape uses raw", 1, "#bad%zz", 1, 6, true},
		{"bad path escape uses raw", 0, "raw%zz.xhtml", 6, -1, true},
		{"no fragment", 0, "ch1.xhtml", 0, -1, true},
		{"unique base name", 0, "unique.xhtml", 3, -1, true},
		{"ambiguous base name", 0, "dup.xhtml", 0, 0, false},
		{"external http", 0, "http://example.com/a#b", 0, 0, false},
		{"external https", 0, "https://example.com", 0, 0, false},
		{"external mailto", 0, "mailto:a@example.com", 0, 0, false},
		{"external tel", 0, "tel:+12345", 0, 0, false},
		{"missing chapter", 0, "missing.xhtml#x", 0, 0, false},
		{"empty href", 0, "", 0, 0, false},
		{"whitespace href", 0, "   ", 0, 0, false},
		{"invalid from chapter", -1, "#sec", 0, 0, false},
		{"past last chapter", 99, "#sec", 0, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			chap, line, ok := content.ResolveLink(tc.from, tc.href)
			if ok != tc.wantOK || (ok && (chap != tc.wantChap || line != tc.wantLine)) {
				t.Errorf("ResolveLink(%d, %q) = (%d, %d, %v), want (%d, %d, %v)",
					tc.from, tc.href, chap, line, ok, tc.wantChap, tc.wantLine, tc.wantOK)
			}
		})
	}

	plain, err := ParseTXT([]byte("Plain text.\n\nMore plain text."))
	if err != nil {
		t.Fatalf("ParseTXT: %v", err)
	}
	if _, _, ok := plain.ResolveLink(0, "#anything"); ok {
		t.Errorf("ResolveLink on a non-EPUB chapter succeeded")
	}
	var empty *BookContent
	if _, _, ok := empty.ResolveLink(0, "#x"); ok {
		t.Errorf("ResolveLink on nil content succeeded")
	}
}

func TestEPUBChaptersResolveInternalLinks(t *testing.T) {
	docs := map[string]string{
		"one": testXHTML("One", `<p>See <a href="two.xhtml#target">second chapter</a>.</p><p id="here">Here.</p>`),
		"two": testXHTML("Two", `<p>First.</p><p id="target">Target.</p>`),
	}
	content, err := ParseEPUB(buildEPUB(t, docs, []string{"one", "two"}))
	if err != nil {
		t.Fatalf("ParseEPUB: %v", err)
	}
	if got := content.Chapters[0].source; got != "OEBPS/one.xhtml" {
		t.Fatalf("chapter source = %q, want OEBPS/one.xhtml", got)
	}
	chap, line, ok := content.ResolveLink(0, "two.xhtml#target")
	if !ok || chap != 1 || line != lineIndex(content.Chapters[1], "Target.") {
		t.Errorf("ResolveLink(two.xhtml#target) = (%d, %d, %v), want chapter 1 line %d", chap, line, ok, lineIndex(content.Chapters[1], "Target."))
	}
	chap, line, ok = content.ResolveLink(0, "#here")
	if !ok || chap != 0 || line != lineIndex(content.Chapters[0], "Here.") {
		t.Errorf("ResolveLink(#here) = (%d, %d, %v), want chapter 0 line %d", chap, line, ok, lineIndex(content.Chapters[0], "Here."))
	}
	if _, _, ok := content.ResolveLink(0, "https://example.com"); ok {
		t.Errorf("external link resolved")
	}
	index := lineIndex(content.Chapters[0], "See second chapter.")
	if index < 0 {
		t.Fatalf("link line missing: %q", content.Chapters[0].Lines)
	}
	wantStart := strings.Index(content.Chapters[0].Lines[index], "second chapter")
	want := Span{Start: wantStart, End: wantStart + len("second chapter"), Under: true, Link: "two.xhtml#target"}
	found := false
	for _, span := range content.Chapters[0].SpansAt(index) {
		if span == want {
			found = true
		}
	}
	if !found {
		t.Errorf("link spans = %+v, want %+v", content.Chapters[0].SpansAt(index), want)
	}
}
