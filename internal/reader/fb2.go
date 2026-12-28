package reader

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"image"
	"io"
	"strings"
	"unicode"

	"golang.org/x/net/html/charset"
)

type fb2SectionState struct {
	chapter   int
	titleSeen bool
}

type fb2TitleMode uint8

const (
	fbTitleNone fb2TitleMode = iota
	fbTitleSection
	fbTitleHeading
	fbTitleIgnore
)

type fb2Author struct {
	first  strings.Builder
	middle strings.Builder
	last   strings.Builder
}

type fb2Parser struct {
	stack []string

	chapters []Chapter
	sections []fb2SectionState
	implicit int

	lineActive bool
	lineKind   LineKind
	cur        styledLine

	titleMode fb2TitleMode
	titleLine styledLine

	bookTitle     string
	authors       []string
	inTitleInfo   bool
	currentAuthor *fb2Author
	metaTarget    string
	metaBuf       strings.Builder

	inBody     int
	inCite     int
	inEpigraph int
	italic     int
	strong     int

	inCoverpage   int
	coverID       string
	inBinary      bool
	captureBinary bool
	binaryID      string
	binaryBuf     bytes.Buffer
	earlyBinaries map[string][]byte
	cover         *EmbeddedImage
}

func parseFB2(data []byte) (*BookContent, error) {
	if len(data) > maxBookSize {
		return nil, tooLargeError(len(data))
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.CharsetReader = charset.NewReaderLabel
	p := &fb2Parser{implicit: -1}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("parse fb2: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			p.startElement(t)
		case xml.EndElement:
			p.endElement(t)
		case xml.CharData:
			p.charData(t)
		}
	}
	p.flushLine()
	if p.cover == nil && p.coverID != "" && p.earlyBinaries != nil {
		if data, ok := p.earlyBinaries[p.coverID]; ok {
			p.setCover(p.coverID, data)
		}
	}
	return &BookContent{
		Chapters: p.chapters,
		Title:    strings.TrimSpace(p.bookTitle),
		Author:   strings.Join(p.authors, ", "),
		Format:   "fb2",
		Cover:    p.cover,
	}, nil
}

func fb2Attr(t xml.StartElement, local string) string {
	for _, a := range t.Attr {
		name := strings.ToLower(a.Name.Local)
		if name == local || strings.HasSuffix(name, ":"+local) {
			return a.Value
		}
	}
	return ""
}

func (p *fb2Parser) startElement(t xml.StartElement) {
	local := strings.ToLower(t.Name.Local)
	parent := ""
	if len(p.stack) > 0 {
		parent = p.stack[len(p.stack)-1]
	}

	switch local {
	case "title-info":
		if p.inBody == 0 {
			p.inTitleInfo = true
		}
	case "book-title":
		if p.inTitleInfo && p.inBody == 0 {
			p.metaTarget = "book-title"
			p.metaBuf.Reset()
		}
	case "author":
		if p.inTitleInfo && p.inBody == 0 && parent == "title-info" {
			p.currentAuthor = &fb2Author{}
		}
	case "first-name", "middle-name", "last-name":
		if p.currentAuthor != nil && parent == "author" {
			p.metaTarget = local
			p.metaBuf.Reset()
		}
	case "coverpage":
		if p.inBody == 0 {
			p.inCoverpage++
		}
	case "image":
		if p.inCoverpage > 0 {
			href := fb2Attr(t, "href")
			if href != "" {
				if i := strings.IndexByte(href, '#'); i >= 0 {
					href = href[i+1:]
				}
				if href != "" {
					p.coverID = href
				}
			}
		}
	case "binary":
		p.inBinary = true
		p.binaryID = fb2Attr(t, "id")
		p.binaryBuf.Reset()
		p.captureBinary = false
		ct := strings.ToLower(fb2Attr(t, "content-type"))
		if strings.HasPrefix(ct, "image/") && p.binaryID != "" {
			if p.coverID == "" || p.binaryID == p.coverID {
				p.captureBinary = true
			}
		}
	case "body":
		p.inBody++
	case "section":
		if p.inBody > 0 {
			p.flushLine()
			idx := len(p.chapters)
			p.chapters = append(p.chapters, Chapter{})
			p.sections = append(p.sections, fb2SectionState{chapter: idx})
			p.implicit = -1
		}
	case "title":
		if p.inBody > 0 && p.inCoverpage == 0 && !p.inBinary {
			p.startTitle()
		}
	case "p":
		if p.inBody > 0 && p.titleMode == fbTitleNone {
			p.beginLine(p.currentLineKind())
		}
	case "subtitle":
		if p.inBody > 0 && p.titleMode == fbTitleNone {
			p.beginLine(LineHeading)
		}
	case "cite":
		if p.inBody > 0 && p.titleMode == fbTitleNone {
			p.flushLine()
			p.inCite++
		}
	case "epigraph":
		if p.inBody > 0 && p.titleMode == fbTitleNone {
			p.flushLine()
			p.inEpigraph++
		}
	case "v", "text-author":
		if p.inBody > 0 && p.titleMode == fbTitleNone {
			p.beginLine(p.currentLineKind())
		}
	case "emphasis":
		if p.inBody > 0 {
			p.italic++
		}
	case "strong":
		if p.inBody > 0 {
			p.strong++
		}
	}
	p.stack = append(p.stack, local)
}

func (p *fb2Parser) endElement(t xml.EndElement) {
	local := strings.ToLower(t.Name.Local)
	switch local {
	case "book-title":
		if p.metaTarget == "book-title" {
			p.bookTitle = strings.TrimSpace(p.metaBuf.String())
			p.metaTarget = ""
			p.metaBuf.Reset()
		}
	case "first-name", "middle-name", "last-name":
		if p.metaTarget == local && p.currentAuthor != nil {
			value := strings.TrimSpace(p.metaBuf.String())
			switch local {
			case "first-name":
				p.currentAuthor.first.WriteString(value)
			case "middle-name":
				p.currentAuthor.middle.WriteString(value)
			case "last-name":
				p.currentAuthor.last.WriteString(value)
			}
			p.metaTarget = ""
			p.metaBuf.Reset()
		}
	case "author":
		if p.currentAuthor != nil {
			var parts []string
			for _, part := range []string{p.currentAuthor.first.String(), p.currentAuthor.middle.String(), p.currentAuthor.last.String()} {
				if part = strings.TrimSpace(part); part != "" {
					parts = append(parts, part)
				}
			}
			if name := strings.Join(parts, " "); name != "" {
				p.authors = append(p.authors, name)
			}
			p.currentAuthor = nil
		}
	case "title-info":
		if p.inBody == 0 {
			p.inTitleInfo = false
		}
	case "coverpage":
		if p.inCoverpage > 0 {
			p.inCoverpage--
		}
	case "binary":
		if p.inBinary {
			p.finishBinary()
		}
		p.inBinary = false
		p.captureBinary = false
	case "title":
		p.finishTitle()
	case "p":
		switch p.titleMode {
		case fbTitleSection:
			p.titleLine.write(" ", false, false, false)
		case fbTitleHeading:
			p.cur.write(" ", false, false, false)
		case fbTitleNone:
			if p.inBody > 0 {
				p.flushLine()
			}
		}
	case "subtitle":
		if p.inBody > 0 && p.titleMode == fbTitleNone {
			p.flushLine()
		}
	case "cite":
		if p.inBody > 0 && p.titleMode == fbTitleNone {
			p.flushLine()
			if p.inCite > 0 {
				p.inCite--
			}
		}
	case "epigraph":
		if p.inBody > 0 && p.titleMode == fbTitleNone {
			p.flushLine()
			if p.inEpigraph > 0 {
				p.inEpigraph--
			}
		}
	case "v", "text-author":
		if p.inBody > 0 && p.titleMode == fbTitleNone {
			p.flushLine()
		}
	case "section":
		if p.inBody > 0 {
			p.flushLine()
			if len(p.sections) > 0 {
				p.sections = p.sections[:len(p.sections)-1]
			}
		}
	case "body":
		if p.inBody > 0 {
			p.flushLine()
			p.inBody--
		}
	case "emphasis":
		if p.inBody > 0 && p.italic > 0 {
			p.italic--
		}
	case "strong":
		if p.inBody > 0 && p.strong > 0 {
			p.strong--
		}
	}
	if len(p.stack) > 0 {
		p.stack = p.stack[:len(p.stack)-1]
	}
}

func (p *fb2Parser) charData(t xml.CharData) {
	if p.inBinary {
		if p.captureBinary {
			p.binaryBuf.Write(t)
		}
		return
	}
	if p.metaTarget != "" {
		p.metaBuf.Write(t)
		return
	}
	switch p.titleMode {
	case fbTitleSection:
		p.titleLine.write(string(t), p.italic > 0, p.strong > 0, false)
		return
	case fbTitleHeading:
		p.cur.write(string(t), p.italic > 0, p.strong > 0, false)
		return
	case fbTitleIgnore:
		return
	}
	if p.inBody == 0 {
		return
	}
	if !p.lineActive {
		if strings.TrimSpace(string(t)) == "" {
			return
		}
		p.beginLine(p.currentLineKind())
	}
	p.cur.write(string(t), p.italic > 0, p.strong > 0, false)
}

func (p *fb2Parser) startTitle() {
	p.flushLine()
	if len(p.sections) > 0 {
		state := &p.sections[len(p.sections)-1]
		if !state.titleSeen {
			state.titleSeen = true
			p.titleMode = fbTitleSection
			p.titleLine = styledLine{}
			return
		}
		p.titleMode = fbTitleHeading
		p.beginLine(LineHeading)
		return
	}
	p.titleMode = fbTitleIgnore
	p.titleLine = styledLine{}
}

func (p *fb2Parser) finishTitle() {
	switch p.titleMode {
	case fbTitleSection:
		text, _ := p.titleLine.finish()
		if len(p.sections) > 0 {
			idx := p.sections[len(p.sections)-1].chapter
			if idx >= 0 && idx < len(p.chapters) {
				p.chapters[idx].Title = text
			}
		}
		p.titleLine = styledLine{}
	case fbTitleHeading:
		p.flushLine()
	case fbTitleIgnore:
		p.titleLine = styledLine{}
	}
	p.titleMode = fbTitleNone
}

func (p *fb2Parser) currentLineKind() LineKind {
	if p.inCite > 0 {
		return LineQuote
	}
	if p.inEpigraph > 0 {
		return LineEpigraph
	}
	return LineBody
}

func (p *fb2Parser) beginLine(kind LineKind) {
	p.flushLine()
	p.lineKind = kind
	p.lineActive = true
	p.cur = styledLine{}
}

func (p *fb2Parser) flushLine() {
	if !p.lineActive {
		return
	}
	line, spans := p.cur.finish()
	kind := p.lineKind
	p.cur = styledLine{}
	p.lineActive = false
	if line == "" {
		return
	}
	idx := p.currentChapter()
	if idx < 0 || idx >= len(p.chapters) {
		return
	}
	ch := &p.chapters[idx]
	ch.Lines = append(ch.Lines, line)
	ch.Kinds = append(ch.Kinds, kind)
	ch.Spans = append(ch.Spans, spans)
}

func (p *fb2Parser) currentChapter() int {
	if len(p.sections) > 0 {
		return p.sections[len(p.sections)-1].chapter
	}
	if p.implicit < 0 {
		p.chapters = append(p.chapters, Chapter{})
		p.implicit = len(p.chapters) - 1
	}
	return p.implicit
}

func (p *fb2Parser) finishBinary() {
	id := p.binaryID
	defer p.binaryBuf.Reset()
	if !p.captureBinary || p.binaryBuf.Len() == 0 {
		return
	}
	raw := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, p.binaryBuf.String())
	if raw == "" {
		return
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		data, err = base64.RawStdEncoding.DecodeString(raw)
	}
	if err != nil || len(data) == 0 {
		return
	}
	if p.coverID == "" {
		if p.earlyBinaries == nil {
			p.earlyBinaries = make(map[string][]byte)
		}
		p.earlyBinaries[id] = data
		return
	}
	if id != p.coverID {
		return
	}
	p.setCover(id, data)
}

func (p *fb2Parser) setCover(name string, data []byte) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return
	}
	p.cover = &EmbeddedImage{
		LineOffset: 0,
		Name:       name,
		Data:       data,
		Width:      cfg.Width,
		Height:     cfg.Height,
	}
}
