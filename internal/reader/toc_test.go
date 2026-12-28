package reader

import (
	"archive/zip"
	"bytes"
	"testing"
)

// zipEPUB packs the given archive members into an EPUB.
func zipEPUB(t *testing.T, files map[string]string) []byte {
	t.Helper()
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

const containerXML = `<?xml version="1.0"?><container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`

func navBook(t *testing.T) []byte {
	return zipEPUB(t, map[string]string{
		"META-INF/container.xml": containerXML,
		"OEBPS/content.opf": `<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0"><metadata/>` +
			`<manifest><item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>` +
			`<item id="c1" href="ch1.xhtml" media-type="application/xhtml+xml"/>` +
			`<item id="c2" href="ch2.xhtml" media-type="application/xhtml+xml"/></manifest>` +
			`<spine><itemref idref="c1"/><itemref idref="c2"/></spine></package>`,
		"OEBPS/nav.xhtml": `<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><head><title>Contents</title></head><body>` +
			`<nav epub:type="landmarks"><ol><li><a href="ch1.xhtml">Start</a></li></ol></nav>` +
			`<nav epub:type="toc"><ol>` +
			`<li><a href="ch1.xhtml">Chapter One</a></li>` +
			`<li><a href="ch2.xhtml#sec">Chapter Two</a><ol><li><a href="ch2.xhtml#sub">A Subsection</a></li></ol></li>` +
			`<li><a href="missing.xhtml">Missing chapter</a></li>` +
			`</ol></nav></body></html>`,
		"OEBPS/ch1.xhtml": testXHTML("Ch1", `<h1>Chapter One</h1><p>Text one.</p>`),
		"OEBPS/ch2.xhtml": testXHTML("Ch2", `<h1>Chapter Two</h1><p>First para.</p><h2 id="sec">A Section</h2><p>Second <span id="sub">para</span>.</p>`),
	})
}

func TestTableOfContentsFromNavigationDocument(t *testing.T) {
	content, err := ParseEPUB(navBook(t))
	if err != nil {
		t.Fatalf("ParseEPUB: %v", err)
	}
	ids := content.Chapters[1]
	want := []TOCEntry{
		{Title: "Chapter One", Chapter: 0, Line: -1, Depth: 0},
		{Title: "Chapter Two", Chapter: 1, Line: lineIndex(ids, "A Section"), Depth: 0},
		{Title: "A Subsection", Chapter: 1, Line: lineIndex(ids, "Second para."), Depth: 1},
	}
	if len(content.TOC) != len(want) {
		t.Fatalf("TOC = %+v, want %d entries", content.TOC, len(want))
	}
	for i, entry := range want {
		if content.TOC[i] != entry {
			t.Errorf("TOC[%d] = %+v, want %+v", i, content.TOC[i], entry)
		}
	}
}

func lineIndex(ch Chapter, text string) int {
	for i, line := range ch.Lines {
		if line == text {
			return i
		}
	}
	return -99
}

func ncxBook(t *testing.T) []byte {
	return zipEPUB(t, map[string]string{
		"META-INF/container.xml": containerXML,
		"OEBPS/content.opf": `<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="2.0"><metadata/>` +
			`<manifest><item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>` +
			`<item id="c1" href="ch1.xhtml" media-type="application/xhtml+xml"/>` +
			`<item id="c2" href="ch2.xhtml" media-type="application/xhtml+xml"/></manifest>` +
			`<spine toc="ncx"><itemref idref="c1"/><itemref idref="c2"/></spine></package>`,
		"OEBPS/toc.ncx": `<?xml version="1.0"?><ncx xmlns="http://www.daisy.org/z3986/2005/ncx/">` +
			`<navMap>` +
			`<navPoint id="p1"><navLabel><text>Chapter One</text></navLabel><content src="ch1.xhtml"/></navPoint>` +
			`<navPoint id="p2"><navLabel><text>Chapter Two</text></navLabel><content src="ch2.xhtml#sec"/>` +
			`<navPoint id="p3"><navLabel><text>Section</text></navLabel><content src="ch2.xhtml#sub"/></navPoint>` +
			`</navPoint></navMap></ncx>`,
		"OEBPS/ch1.xhtml": testXHTML("Ch1", `<h1>Chapter One</h1><p>Text one.</p>`),
		"OEBPS/ch2.xhtml": testXHTML("Ch2", `<h1>Chapter Two</h1><p>First para.</p><h2 id="sec">A Section</h2><p>Second <span id="sub">para</span>.</p>`),
	})
}

func TestTableOfContentsFromNCX(t *testing.T) {
	content, err := ParseEPUB(ncxBook(t))
	if err != nil {
		t.Fatalf("ParseEPUB: %v", err)
	}
	want := []TOCEntry{
		{Title: "Chapter One", Chapter: 0, Line: -1, Depth: 0},
		{Title: "Chapter Two", Chapter: 1, Line: lineIndex(content.Chapters[1], "A Section"), Depth: 0},
		{Title: "Section", Chapter: 1, Line: lineIndex(content.Chapters[1], "Second para."), Depth: 1},
	}
	if len(content.TOC) != len(want) {
		t.Fatalf("TOC = %+v, want %d entries", content.TOC, len(want))
	}
	for i, entry := range want {
		if content.TOC[i] != entry {
			t.Errorf("TOC[%d] = %+v, want %+v", i, content.TOC[i], entry)
		}
	}
}

func TestBookWithoutTableOfContentsHasNone(t *testing.T) {
	data := buildEPUB(t, map[string]string{"c1": testXHTML("Ch1", `<p>Text.</p>`)}, []string{"c1"})
	content, err := ParseEPUB(data)
	if err != nil {
		t.Fatalf("ParseEPUB: %v", err)
	}
	if len(content.TOC) != 0 {
		t.Errorf("TOC = %+v, want none", content.TOC)
	}
}
