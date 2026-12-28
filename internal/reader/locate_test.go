package reader

import (
	"strings"
	"testing"
)

func TestEmptySelfClosingAnchorBeforeParagraphDoesNotShiftCFI(t *testing.T) {
	body := `<h1>Heading</h1><a id="empty-anchor"/><p>Target paragraph.</p><p>Next.</p>`
	data := buildEPUB(t, map[string]string{"one": testXHTML("One", body)}, []string{"one"})

	// Body step 4, then the second element of the body is the paragraph at
	// step 6, counting the empty anchor as a child.
	content, bm, err := ParseEPUBAt(data, "#epubcfi(/6/2!/4/6/1:0)")
	if err != nil {
		t.Fatalf("ParseEPUBAt: %v", err)
	}
	if bm.Err != nil {
		t.Fatalf("bookmark: %v", bm.Err)
	}
	if got := bookmarkLine(t, content, bm); got != "Target paragraph." {
		t.Errorf("CFI resolved to %q, want the target paragraph", got)
	}
}

// roundTripDocs has inline markup, entities, a self-closing anchor inside a
// paragraph, nested blocks and two chapters.
var roundTripDocs = map[string]string{
	"one": testXHTML("One", `<h1>Opening <em>bold</em> heading</h1>`+
		`<p>First <a id="x"/>paragraph with &amp; entity&nbsp;text.</p>`+
		`<div><p>Second.</p></div>`+
		`<p>&#x1F600; emoji first<span>tail</span></p>`),
	"two": testXHTML("Two", `<h2>Second chapter</h2><p>Only paragraph.</p>`),
}

func TestExportedPointersImportToTheSameParagraph(t *testing.T) {
	data := buildEPUB(t, roundTripDocs, []string{"one", "two"})
	content, err := ParseEPUB(data)
	if err != nil {
		t.Fatalf("ParseEPUB: %v", err)
	}

	checked := 0
	for ch := range content.Chapters {
		c := content.Chapters[ch]
		titleH := c.TitleHeight()
		// Line 0 is the <head> title text, which has no body location. Blank
		// lines are spacing and stand for the nearest paragraph instead.
		for b := 1; b < len(c.Lines); b++ {
			if c.Lines[b] == "" {
				continue
			}
			ptr, ok := content.PointerAt(ch, titleH+b)
			if !ok {
				t.Fatalf("chapter %d line %d has no pointer", ch, b)
			}
			_, bm, err := ParseEPUBAt(data, ptr)
			if err != nil {
				t.Fatalf("ParseEPUBAt(%q): %v", ptr, err)
			}
			if bm.Err != nil {
				t.Fatalf("exported %q does not import: %v", ptr, bm.Err)
			}
			if bm.Chapter != ch || bm.LineOffset != titleH+b {
				t.Errorf("exported %q imported as chapter %d line %d, want chapter %d line %d (%q)",
					ptr, bm.Chapter, bm.LineOffset, ch, titleH+b, c.Lines[b])
			}
			checked++
		}
	}
	if checked == 0 {
		t.Fatalf("no paragraph was checked")
	}
}

func TestTitleChromeStandsForTheFirstBodyParagraph(t *testing.T) {
	data := buildEPUB(t, map[string]string{"one": testXHTML("One", `<h1>Heading</h1><p>Para.</p>`)}, []string{"one"})
	content, err := ParseEPUB(data)
	if err != nil {
		t.Fatalf("ParseEPUB: %v", err)
	}
	want := "#epubcfi(/6/2!/4/2/1:0)"
	for _, line := range []int{0, 2} {
		got, ok := content.PointerAt(0, line)
		if !ok || got != want {
			t.Errorf("PointerAt(0, %d) = %q, %v; want %q", line, got, ok, want)
		}
	}
}

func TestIDAssertionsMustMatchTheElement(t *testing.T) {
	doc := `<html><head><title>T</title></head><body id="body01"><h1>H</h1><p id="p2">Target.</p></body></html>`
	data := buildEPUB(t, map[string]string{"one": doc}, []string{"one"})

	cases := []struct {
		pointer string
		want    string
	}{
		{"#epubcfi(/6/2!/4[body01]/4[p2]/1:0)", "Target."},
		{"#epubcfi(/6/2!/4[nope]/4/1:0)", ""},
		{"#epubcfi(/6/2!/4/4[other]/1:0)", ""},
	}
	for _, tc := range cases {
		content, bm, err := ParseEPUBAt(data, tc.pointer)
		if err != nil {
			t.Fatalf("ParseEPUBAt(%q): %v", tc.pointer, err)
		}
		if tc.want == "" {
			if bm.Err == nil {
				t.Errorf("ParseEPUBAt(%q) resolved to line %d, want an assertion error", tc.pointer, bm.LineOffset)
			}
			continue
		}
		if bm.Err != nil {
			t.Fatalf("ParseEPUBAt(%q): %v", tc.pointer, bm.Err)
		}
		if got := bookmarkLine(t, content, bm); got != tc.want {
			t.Errorf("ParseEPUBAt(%q) line = %q, want %q", tc.pointer, got, tc.want)
		}
	}
}

func TestMalformedXHTMLHasNoExactLocations(t *testing.T) {
	// The unclosed <br> is accepted by HTML but is not well-formed XML.
	doc := `<html><head><title>T</title></head><body><p>Broken <br> markup</p><p>Second</p></body></html>`
	data := buildEPUB(t, map[string]string{"one": doc}, []string{"one"})

	content, err := ParseEPUB(data)
	if err != nil {
		t.Fatalf("ParseEPUB: %v", err)
	}
	if len(content.Chapters[0].Lines) == 0 {
		t.Fatalf("the text was lost")
	}
	if _, ok := content.PointerAt(0, content.Chapters[0].TitleHeight()); ok {
		t.Errorf("PointerAt gave an exact location for markup that is not well-formed XML")
	}

	_, bm, err := ParseEPUBAt(data, "#epubcfi(/6/2!/4/4/1:0)")
	if err != nil {
		t.Fatalf("ParseEPUBAt: %v", err)
	}
	if bm.Err == nil {
		t.Errorf("a pointer into malformed markup resolved to line %d, want an error", bm.LineOffset)
	}
}

func TestTXTHasNoEPUBLocations(t *testing.T) {
	content, err := ParseTXT([]byte("First line.\n\nSecond line."))
	if err != nil {
		t.Fatalf("ParseTXT: %v", err)
	}
	if _, ok := content.PointerAt(0, 0); ok {
		t.Errorf("TXT content gave an EPUB pointer")
	}
}

// kindDocs is markup with the styled blocks that the device shows differently:
// an in-text heading, an epigraph, a quotation with its source, a figure
// caption, a caption with block children and an italic-only passage.
var kindDocs = `<h1>Chapter Seven</h1>` +
	`<p class="epigraph">Nothing is written unless it is read.</p>` +
	`<p>Body text starts here.</p>` +
	`<blockquote><p>Quoted words, set apart.</p><p class="attribution">— Someone Else</p></blockquote>` +
	`<figure><figcaption>Figure 7.1 — A caption</figcaption> tail after the caption</figure>` +
	`<p><em>An italic passage that stands alone.</em></p>` +
	`<blockquote>Inline quotation text.</blockquote>` +
	`<figure><figcaption><p>First caption part.</p><p>Second caption part.</p></figcaption></figure>` +
	`<p>After the figure.</p>`

func TestLineKindsFollowTheBookMarkup(t *testing.T) {
	data := buildEPUB(t, map[string]string{"one": testXHTML("Chapter Seven", kindDocs)}, []string{"one"})
	content, err := ParseEPUB(data)
	if err != nil {
		t.Fatalf("ParseEPUB: %v", err)
	}
	want := []struct {
		line string
		kind LineKind
	}{
		{"Chapter Seven", LineBody}, // the document title, shown as chapter chrome
		{"Chapter Seven", LineHeading},
		{"", LineBody},
		{"Nothing is written unless it is read.", LineEpigraph},
		{"Body text starts here.", LineBody},
		{"Quoted words, set apart.", LineQuote},
		{"— Someone Else", LineAttribution},
		{"Figure 7.1 — A caption tail after the caption", LineCaption},
		{"An italic passage that stands alone.", LineEpigraph},
		{"Inline quotation text.", LineQuote},
		{"First caption part.", LineCaption},
		{"Second caption part.", LineCaption},
		{"After the figure.", LineBody},
	}
	chapter := content.Chapters[0]
	if len(chapter.Lines) != len(want) {
		t.Fatalf("chapter has %d lines, want %d: %q", len(chapter.Lines), len(want), chapter.Lines)
	}
	for i, w := range want {
		if got := chapter.Lines[i]; got != w.line {
			t.Errorf("line %d = %q, want %q", i, got, w.line)
		}
		if got := chapter.KindAt(i); got != w.kind {
			t.Errorf("line %d kind = %d, want %d (%q)", i, got, w.kind, w.line)
		}
	}
	// Kinds are decoration: a book without them, and an index past the end,
	// still read as body text.
	if got := chapter.KindAt(len(want)); got != LineBody {
		t.Errorf("kind past the end = %d, want LineBody", got)
	}
	if got := chapter.KindAt(-1); got != LineBody {
		t.Errorf("kind before the start = %d, want LineBody", got)
	}
}

// inlineDocs has emphasis, bold, links and a word split across inline markup.
var inlineDocs = `<p>She said <em>yes</em>, and then <strong>left</strong>.</p>` +
	`<p>A <i>word</i>—and another.</p>` +
	`<p>Click <a href="x">this link</a> now.</p>` +
	`<p>un<em>read</em>able</p>`

func TestInlineMarkupKeepsSpacingAndRecordsSpans(t *testing.T) {
	data := buildEPUB(t, map[string]string{"one": testXHTML("T", inlineDocs)}, []string{"one"})
	content, err := ParseEPUB(data)
	if err != nil {
		t.Fatalf("ParseEPUB: %v", err)
	}
	ch := content.Chapters[0]
	lineOf := func(text string) int {
		for i, line := range ch.Lines {
			if line == text {
				return i
			}
		}
		t.Fatalf("line %q is missing; chapter lines are %q", text, ch.Lines)
		return 0
	}
	cases := []struct {
		line, word, link    string
		italic, bold, under bool
		wantSpans           int
	}{
		{"She said yes, and then left.", "yes", "", true, false, false, 2},
		{"She said yes, and then left.", "left", "", false, true, false, 2},
		{"A word—and another.", "word", "", true, false, false, 1},
		{"Click this link now.", "this link", "x", false, false, true, 1},
		{"unreadable", "read", "", true, false, false, 1},
	}
	for _, tc := range cases {
		index := lineOf(tc.line)
		spans := ch.SpansAt(index)
		if len(spans) != tc.wantSpans {
			t.Errorf("line %q has %d spans, want %d: %+v", tc.line, len(spans), tc.wantSpans, spans)
			continue
		}
		start := strings.Index(tc.line, tc.word)
		want := Span{Start: start, End: start + len(tc.word), Italic: tc.italic, Bold: tc.bold, Under: tc.under, Link: tc.link}
		found := false
		for _, span := range spans {
			if span == want {
				found = true
			}
		}
		if !found {
			t.Errorf("line %q spans = %+v, want a span %+v for %q", tc.line, spans, want, tc.word)
		}
	}
	// A line without styled markup carries no spans.
	if spans := ch.SpansAt(0); len(spans) != 0 {
		t.Errorf("plain line has spans %+v", spans)
	}
}

func TestPullQuoteKindsKeepLineCounts(t *testing.T) {
	paragraphs := []string{
		"Inside the pull quote.",
		"Also a pull quote.",
		"Another pull quote.",
		"Boxed pull quote.",
		"Underscored pull quote.",
		"Quoted box.",
		"Not a pull quote.",
	}
	styledBody := `<div class="pull-quote"><p>` + paragraphs[0] + `</p></div>` +
		`<blockquote class="pullquote"><p>` + paragraphs[1] + `</p></blockquote>` +
		`<div class="pull_quote"><p>` + paragraphs[2] + `</p></div>` +
		`<div class="quote-box"><p>` + paragraphs[3] + `</p></div>` +
		`<div class="quote_box"><p>` + paragraphs[4] + `</p></div>` +
		`<div class="quotebox"><p>` + paragraphs[5] + `</p></div>` +
		`<div class="ordinary"><p>` + paragraphs[6] + `</p></div>`
	plainBody := `<div><p>` + paragraphs[0] + `</p></div>` +
		`<blockquote><p>` + paragraphs[1] + `</p></blockquote>` +
		`<div><p>` + paragraphs[2] + `</p></div>` +
		`<div><p>` + paragraphs[3] + `</p></div>` +
		`<div><p>` + paragraphs[4] + `</p></div>` +
		`<div><p>` + paragraphs[5] + `</p></div>` +
		`<div><p>` + paragraphs[6] + `</p></div>`

	styledContent, err := ParseEPUB(buildEPUB(t, map[string]string{"one": testXHTML("T", styledBody)}, []string{"one"}))
	if err != nil {
		t.Fatalf("ParseEPUB styled: %v", err)
	}
	plainContent, err := ParseEPUB(buildEPUB(t, map[string]string{"one": testXHTML("T", plainBody)}, []string{"one"}))
	if err != nil {
		t.Fatalf("ParseEPUB plain: %v", err)
	}
	styled, plain := styledContent.Chapters[0], plainContent.Chapters[0]
	if len(styled.Lines) != len(plain.Lines) {
		t.Fatalf("pull-quote classes changed line count: %d vs %d", len(styled.Lines), len(plain.Lines))
	}
	for i := range paragraphs {
		index := lineIndex(styled, paragraphs[i])
		if index < 0 {
			t.Fatalf("line %q is missing; chapter lines are %q", paragraphs[i], styled.Lines)
		}
		want := LinePullQuote
		if i == len(paragraphs)-1 {
			want = LineBody
		}
		if got := styled.KindAt(index); got != want {
			t.Errorf("line %q kind = %d, want %d", paragraphs[i], got, want)
		}
	}
}
