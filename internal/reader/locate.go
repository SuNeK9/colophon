package reader

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

// srcKind says what a srcNode stands for.
type srcKind uint8

const (
	srcContainer srcKind = iota // the document itself
	srcElement
	srcText
)

// srcNode is an element or text node of one content document. It is built
// from the HTML parse tree, which gives the text the reader shows, or from the
// XML tree, which is what EPUB CFI steps count. Comments, processing
// instructions and the doctype are left out, because CFI does not count them.
type srcNode struct {
	kind       srcKind
	name       string // lower-case local name of an element
	id         string // id attribute of an element
	class      string // class attribute of an element
	href       string // href attribute of an anchor
	text       string // character data of a text node
	src, alt   string
	imageSteps []cfiStep
	kids       []*srcNode
}

// fromHTML copies the part of an HTML parse tree that the reader uses.
func fromHTML(n *html.Node) *srcNode {
	switch n.Type {
	case html.DocumentNode:
		return &srcNode{kind: srcContainer, kids: copyHTMLChildren(n)}
	case html.ElementNode:
		s := &srcNode{kind: srcElement, name: n.Data, kids: copyHTMLChildren(n)}
		for _, a := range n.Attr {
			if a.Namespace != "" {
				continue
			}
			switch a.Key {
			case "id":
				s.id = a.Val
			case "class":
				s.class = a.Val
			case "href":
				s.href = a.Val
				s.src = a.Val
			case "src":
				s.src = a.Val
			case "alt", "title":
				s.alt = a.Val
			}
		}
		return s
	case html.TextNode:
		return &srcNode{kind: srcText, text: n.Data}
	}
	return nil
}

func copyHTMLChildren(n *html.Node) []*srcNode {
	var kids []*srcNode
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if s := fromHTML(c); s != nil {
			kids = append(kids, s)
		}
	}
	return kids
}

// parseXHTML builds the XML tree of an XHTML content document and returns its
// root element. The parser is strict about well-formedness. It also accepts
// the HTML named entities that EPUB text commonly uses, such as &nbsp;.
func parseXHTML(data []byte) (*srcNode, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Entity = xml.HTMLEntity
	dec.CharsetReader = func(charset string, input io.Reader) (io.Reader, error) {
		if strings.EqualFold(charset, "utf-8") || strings.EqualFold(charset, "utf8") {
			return input, nil
		}
		return nil, fmt.Errorf("unsupported encoding %q", charset)
	}

	doc := &srcNode{kind: srcContainer}
	open := []*srcNode{doc}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		parent := open[len(open)-1]
		switch t := tok.(type) {
		case xml.StartElement:
			n := &srcNode{kind: srcElement, name: strings.ToLower(t.Name.Local)}
			for _, a := range t.Attr {
				if a.Name.Space == "" && a.Name.Local == "id" {
					n.id = a.Value
				}
				if a.Name.Local == "src" {
					n.src = a.Value
				}
				if a.Name.Local == "href" {
					n.href = a.Value
					n.src = a.Value
				}
				if a.Name.Local == "alt" || a.Name.Local == "title" {
					n.alt = a.Value
				}
			}
			parent.kids = append(parent.kids, n)
			open = append(open, n)
		case xml.EndElement:
			if len(open) > 1 {
				open = open[:len(open)-1]
			}
		case xml.CharData:
			parent.kids = append(parent.kids, &srcNode{kind: srcText, text: string(t)})
		}
	}
	for _, k := range doc.kids {
		if k.kind == srcElement {
			return k, nil
		}
	}
	return nil, errors.New("content document has no root element")
}

// flowWalk turns a srcNode tree into the reader's virtual body lines. It is the
// only code that decides where lines break, so the text the reader shows and
// the source locations of those lines cannot drift apart. With trace set, it
// also records for every line the CFI path of the text that starts the line.
type flowWalk struct {
	trace    bool
	watch    map[*srcNode]bool
	at       map[*srcNode]int
	ids      map[string]int // id attribute to the body line the element starts on
	lines    []string
	cur      strings.Builder
	path     []cfiStep // steps from the root element to the node being walked
	start    []cfiStep // path of the text that starts the pending line
	hasStart bool
	body     int // depth inside body elements; only body text has a location
	flat     []cfiStep
	ends     []int

	// block, quote and caption are the elements around the text being
	// walked. With the emphasis flags they decide the kind of the line that
	// is being collected.
	kinds     []LineKind
	spans     [][]Span
	curSpans  []Span
	block     *srcNode
	quote     *srcNode
	caption   *srcNode
	pullQuote *srcNode
	lineKind  LineKind
	emphasis  int
	strong    int
	underline int
	italics   bool
	plain     bool
	link      string

	// pendingSpace remembers whitespace seen between two text chunks, so the
	// next chunk starts with a space without adding one where the markup
	// already separates the words.
	pendingSpace bool
}

// walkLines flattens root into body lines. For each node in watch that the walk
// reaches inside body, at records the index of the line the node starts on.
func walkLines(root *srcNode, watch map[*srcNode]bool, trace bool) *flowWalk {
	f := &flowWalk{trace: trace, watch: watch, ids: make(map[string]int)}
	if watch != nil {
		f.at = make(map[*srcNode]int, len(watch))
	}
	if root.kind == srcElement {
		f.element(root)
	} else {
		f.children(root)
	}
	f.flush()
	return f
}

func (f *flowWalk) emit(line string, kind LineKind) {
	f.lines = append(f.lines, line)
	f.kinds = append(f.kinds, kind)
	f.spans = append(f.spans, f.curSpans)
	f.curSpans = nil
	if f.trace {
		if f.hasStart {
			f.flat = append(f.flat, f.start...)
		}
		f.ends = append(f.ends, len(f.flat))
	}
	f.hasStart = false
}

func (f *flowWalk) flush() {
	if f.cur.Len() == 0 {
		return
	}
	raw := f.cur.String()
	f.cur.Reset()
	left := strings.TrimLeftFunc(raw, unicode.IsSpace)
	lead := len(raw) - len(left)
	line := strings.TrimRightFunc(left, unicode.IsSpace)
	end := lead + len(line)
	if len(f.curSpans) > 0 && (lead != 0 || end != len(raw)) {
		f.curSpans = clipSpans(f.curSpans, lead, end)
	}
	kind := f.lineKind
	switch {
	case kind == LineQuote && isAttribution(line):
		kind = LineAttribution
	case kind == LineBody && f.italics && !f.plain:
		// A passage set entirely in italics: an epigraph or a displayed quote.
		kind = LineEpigraph
	}
	f.emit(line, kind)
	f.italics, f.plain = false, false
	f.pendingSpace = false
}

// addSpan records the styled range that was just written to the pending line.
// Neighbouring ranges with the same style become one span.
func (f *flowWalk) addSpan(start, end int, italic, bold, underline bool, link string) {
	if start >= end || (!italic && !bold && !underline && link == "") {
		return
	}
	if n := len(f.curSpans); n > 0 {
		last := &f.curSpans[n-1]
		if last.End == start && last.Italic == italic && last.Bold == bold && last.Under == underline && last.Link == link {
			last.End = end
			return
		}
	}
	f.curSpans = append(f.curSpans, Span{Start: start, End: end, Italic: italic, Bold: bold, Under: underline, Link: link})
}

// clipSpans trims span ranges to the kept part of a line, raw[lead:end], and
// shifts them to offsets from the start of the trimmed line.
func clipSpans(spans []Span, lead, end int) []Span {
	var clipped []Span
	for _, sp := range spans {
		start := max(sp.Start, lead) - lead
		stop := min(sp.End, end) - lead
		if start >= stop {
			continue
		}
		sp.Start, sp.End = start, stop
		if n := len(clipped); n > 0 {
			last := &clipped[n-1]
			if last.End == sp.Start && last.Italic == sp.Italic && last.Bold == sp.Bold && last.Under == sp.Under && last.Link == sp.Link {
				last.End = sp.End
				continue
			}
		}
		clipped = append(clipped, sp)
	}
	return clipped
}

// collapseSpace turns text into its reading form: runs of whitespace become
// one space, control characters are dropped, and the text has no leading or
// trailing space. The two booleans report whether the source had leading or
// trailing whitespace, which decides where spaces go between inline chunks.
func collapseSpace(s string) (text string, leading, trailing bool) {
	if printableASCII(s) {
		leading = len(s) > 0 && s[0] == ' '
		trailing = len(s) > 0 && s[len(s)-1] == ' '
		start, end := 0, len(s)
		for start < end && s[start] == ' ' {
			start++
		}
		for end > start && s[end-1] == ' ' {
			end--
		}
		if start == end {
			return "", leading, trailing
		}
		for i := start; i+1 < end; i++ {
			if s[i] == ' ' && s[i+1] == ' ' {
				b := make([]byte, 0, end-start)
				space := false
				for j := start; j < end; j++ {
					c := s[j]
					if c == ' ' {
						if space {
							continue
						}
						space = true
					} else {
						space = false
					}
					b = append(b, c)
				}
				return string(b), leading, trailing
			}
		}
		return s[start:end], leading, trailing
	}
	leading = s != strings.TrimLeftFunc(s, unicode.IsSpace)
	trailing = s != strings.TrimRightFunc(s, unicode.IsSpace)
	var b strings.Builder
	space := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			space = b.Len() > 0
			continue
		}
		if r < 32 || r == 127 || (r >= 128 && r < 160) {
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		b.WriteRune(r)
	}
	return b.String(), leading, trailing
}

func printableASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 32 || s[i] >= 127 {
			return false
		}
	}
	return true
}

// startKind is the kind of the line that is about to start. The caption, the
// class and the block around the first text decide it. A caption that is not a
// block element still marks its own line, because the kind is read here and
// not when the enclosing block flushes.
func (f *flowWalk) startKind() LineKind {
	if f.caption != nil {
		return LineCaption
	}
	if f.pullQuote != nil {
		return LinePullQuote
	}
	if kind := classKind(f.block); kind != LineBody {
		return kind
	}
	if f.block != nil {
		switch f.block.name {
		case "h1", "h2", "h3", "h4", "h5", "h6":
			return LineHeading
		case "figcaption", "caption":
			return LineCaption
		}
	}
	if f.quote != nil {
		return LineQuote
	}
	return LineBody
}

// classKind maps the class names that books commonly use for styled blocks.
func classKind(n *srcNode) LineKind {
	if n == nil {
		return LineBody
	}
	names := strings.Fields(strings.ToLower(n.class))
	for _, name := range names {
		switch name {
		case "pullquote", "pull-quote", "pull_quote", "quotebox", "quote-box", "quote_box":
			return LinePullQuote
		}
	}
	for _, name := range names {
		switch name {
		case "epigraph":
			return LineEpigraph
		case "caption", "figcaption", "figure-caption":
			return LineCaption
		case "quote", "blockquote":
			return LineQuote
		case "attribution", "cite", "source":
			return LineAttribution
		case "heading", "heading1", "chapter-title", "subtitle":
			return LineHeading
		}
	}
	return LineBody
}

// isAttribution reports whether a quotation line names its source.
func isAttribution(line string) bool {
	line = strings.TrimSpace(line)
	for _, dash := range []string{"—", "–", "-"} {
		if strings.HasPrefix(line, dash) {
			return true
		}
	}
	return false
}

// children walks the children of n. A text chunk is the text between element
// children: its CFI step is 2k+1, where k is the number of element children
// before it, and its offset counts UTF-16 units from the start of the chunk.
func (f *flowWalk) children(n *srcNode) {
	elem := 0
	chunk := 0
	for _, c := range n.kids {
		switch c.kind {
		case srcElement:
			elem++
			chunk = 0
			f.path = append(f.path, cfiStep{index: 2 * elem})
			f.element(c)
			f.path = f.path[:len(f.path)-1]
		case srcText:
			f.text(c, 2*elem+1, chunk)
			chunk += utf16Len(c.text)
		}
	}
}

// text adds the character data of n to the pending line. index is the CFI step
// of the chunk n belongs to, and before counts the UTF-16 units of that chunk
// that come before n.
func (f *flowWalk) text(n *srcNode, index, before int) {
	if f.watch[n] && f.body > 0 {
		f.at[n] = len(f.lines)
	}
	t, leading, trailing := collapseSpace(n.text)
	if t == "" {
		// Whitespace between two inline elements separates the words on its
		// two sides. Other empty chunks, such as a stray control character,
		// do not.
		if f.cur.Len() > 0 && strings.TrimSpace(n.text) == "" {
			f.pendingSpace = true
		}
		return
	}
	if f.cur.Len() == 0 {
		f.lineKind = f.startKind()
		f.pendingSpace = false
		if f.trace && f.body > 0 {
			lead := len(n.text) - len(strings.TrimLeftFunc(n.text, unicode.IsSpace))
			f.start = append(f.start[:0], f.path...)
			f.start = append(f.start, cfiStep{index: index, offset: before + utf16Len(n.text[:lead])})
			f.hasStart = true
		}
	} else if f.pendingSpace || leading {
		f.cur.WriteByte(' ')
	}
	if f.emphasis > 0 {
		f.italics = true
	} else {
		f.plain = true
	}
	start := f.cur.Len()
	f.cur.WriteString(t)
	f.addSpan(start, f.cur.Len(), f.emphasis > 0, f.strong > 0, f.underline > 0, f.link)
	f.pendingSpace = trailing
}

func (f *flowWalk) element(n *srcNode) {
	switch n.name {
	case "script", "style", "nav":
		return
	}
	if isBlockElement(n.name) {
		f.flush()
	}
	isBody := n.name == "body"
	if isBody {
		f.body++
	}
	if f.watch[n] && f.body > 0 {
		f.at[n] = len(f.lines)
	}
	if n.id != "" && f.body > 0 {
		if _, seen := f.ids[n.id]; !seen {
			f.ids[n.id] = len(f.lines)
		}
	}
	previous := f.block
	if isBlockElement(n.name) {
		f.block = n
	}
	previousQuote := f.quote
	if n.name == "blockquote" || classKind(n) == LineQuote {
		f.quote = n
	}
	previousPullQuote := f.pullQuote
	if classKind(n) == LinePullQuote {
		f.pullQuote = n
	}
	previousCaption := f.caption
	if n.name == "figcaption" || n.name == "caption" {
		f.caption = n
	}
	emphasis := n.name == "em" || n.name == "i"
	if emphasis {
		f.emphasis++
	}
	strong := n.name == "strong" || n.name == "b"
	if strong {
		f.strong++
	}
	underline := (n.name == "a" && n.href != "") || n.name == "u"
	if underline {
		f.underline++
	}
	previousLink := f.link
	if n.name == "a" && n.href != "" {
		f.link = n.href
	}
	f.children(n)
	if emphasis {
		f.emphasis--
	}
	if strong {
		f.strong--
	}
	if underline {
		f.underline--
	}
	f.link = previousLink
	f.quote = previousQuote
	f.pullQuote = previousPullQuote
	f.caption = previousCaption
	if isBlockElement(n.name) {
		f.flush()
		f.block = previous
	}
	if isBlockElement(n.name) && isHeaderElement(n.name) {
		f.emit("", LineBody)
	}
	if isBody {
		f.body--
	}
}

// anchorTable gives the EPUB source of every body line of one chapter, so a
// line can be written as a CFI without keeping the XML tree. The paths of all
// lines share one slice: line i's path is steps[ends[i-1]:ends[i]], and an
// empty path means the line has no location in the body.
type anchorTable struct {
	itemref int // package child step of the spine item, e.g. 24
	steps   []cfiStep
	ends    []int
}

func (a *anchorTable) path(line int) []cfiStep {
	start := 0
	if line > 0 {
		start = a.ends[line-1]
	}
	return a.steps[start:a.ends[line]]
}

// nearest returns the line that stands for line. That is line itself when it
// has a location, else the closest located line before it, else the first
// located line after it. Title chrome and head-only text therefore stand for
// the first body paragraph. ok is false when no line has a location.
func (a *anchorTable) nearest(line int) (int, bool) {
	n := len(a.ends)
	if n == 0 {
		return 0, false
	}
	line = min(max(line, 0), n-1)
	for i := line; i >= 0; i-- {
		if len(a.path(i)) > 0 {
			return i, true
		}
	}
	for i := line + 1; i < n; i++ {
		if len(a.path(i)) > 0 {
			return i, true
		}
	}
	return 0, false
}

// pointer returns the EPUB CFI that names line, which must have a location.
func (a *anchorTable) pointer(line int) string {
	var b strings.Builder
	b.WriteString("#epubcfi(/6/")
	b.WriteString(strconv.Itoa(a.itemref))
	b.WriteByte('!')
	for _, st := range a.path(line) {
		b.WriteByte('/')
		b.WriteString(strconv.Itoa(st.index))
		if st.index%2 == 1 {
			b.WriteByte(':')
			b.WriteString(strconv.Itoa(st.offset))
		}
	}
	b.WriteByte(')')
	return b.String()
}

// PointerAt returns the EPUB CFI for the paragraph shown at virtual line
// lineOffset of chapter chapterIdx, as "#epubcfi(...)". Title chrome, and
// lines that come from outside the body, stand for the nearest body paragraph.
// ok is false when the chapter has no EPUB source, as for TXT books, or when
// its markup could not be matched exactly. The caller must then not write a
// pointer for it.
func (bc *BookContent) PointerAt(chapterIdx, lineOffset int) (string, bool) {
	if chapterIdx < 0 || chapterIdx >= len(bc.Chapters) {
		return "", false
	}
	ch := &bc.Chapters[chapterIdx]
	if ch.anchors == nil {
		return "", false
	}
	line, ok := ch.anchors.nearest(lineOffset - ch.TitleHeight())
	if !ok {
		return "", false
	}
	return ch.anchors.pointer(line), true
}

// xhtmlChapter is one content document read for the reader.
type xhtmlChapter struct {
	lines      []string
	kinds      []LineKind
	spans      [][]Span
	ids        map[string]int // id attribute to the body line the element starts on
	title      string
	anchors    *anchorTable // nil when the XML tree gives different lines
	line       int          // body line that the pointer names, or -1
	locateErr  error        // why the pointer did not resolve
	images     []imageReference
	imageIndex int
	isImage    bool
}

// readXHTML reads one content document. steps is the content path of a pointer
// into this document, or nil. itemref is the document's package step. The text
// and title come from the HTML parse, as they always have. The locations come
// from the XML tree, which is what CFI steps count. Both trees must give the
// same lines. If they do not, the chapter has no locations, and a pointer into
// it is reported as unresolved so that the caller can fall back.
func readXHTML(data []byte, steps []cfiStep, itemref int) xhtmlChapter {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return xhtmlChapter{line: -1, locateErr: fmt.Errorf("parse document: %w", err)}
	}
	res := xhtmlChapter{title: extractTitle(doc), line: -1}
	walked := walkLines(fromHTML(doc), nil, false)
	res.lines, res.kinds, res.spans, res.ids = walked.lines, walked.kinds, walked.spans, walked.ids

	root, err := parseXHTML(data)
	if err != nil {
		if steps != nil {
			res.locateErr = fmt.Errorf("content document is not well-formed XML: %w", err)
		}
		return res
	}

	var target *srcNode
	var resolveErr error
	if steps != nil {
		target, resolveErr = resolveEPUBTarget(root, steps)
	}
	watch := make(map[*srcNode]bool)
	nodes := imageNodes(root)
	for _, node := range nodes {
		watch[node] = true
	}
	if target != nil {
		watch[target] = true
	}
	traced := walkLines(root, watch, true)
	if !slices.Equal(traced.lines, res.lines) {
		if steps != nil {
			res.locateErr = errors.New("pointer cannot be placed exactly in this document")
		}
		return res
	}
	res.anchors = &anchorTable{itemref: itemref, steps: traced.flat, ends: traced.ends}
	for _, node := range nodes {
		if node == target {
			res.isImage = true
			res.imageIndex = len(res.images)
		}
		pointer := (&anchorTable{itemref: itemref, steps: node.imageSteps, ends: []int{len(node.imageSteps)}}).pointer(0)
		res.images = append(res.images, imageReference{source: node.src, alt: node.alt, line: traced.at[node], pointer: pointer})
	}

	switch {
	case steps == nil:
	case resolveErr != nil:
		res.locateErr = resolveErr
	default:
		pos, ok := traced.at[target]
		switch {
		case !ok:
			res.locateErr = errors.New("pointer names content outside the readable text")
		case len(res.lines) == 0 && !res.isImage:
			res.locateErr = errors.New("spine item has no readable text")
		default:
			res.line = min(pos, max(len(res.lines)-1, 0))
		}
	}
	return res
}
