package reader

import (
	"strconv"
	"strings"
	"sync"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

var markdownParser = sync.OnceValue(goldmark.DefaultParser)

type mdContext struct {
	quote  bool
	prefix string
}

type mdBuilder struct {
	source   []byte
	chapters []Chapter
	cur      int
}

func parseMarkdown(data []byte) (*BookContent, error) {
	if len(data) > maxBookSize {
		return nil, tooLargeError(len(data))
	}
	doc := markdownParser().Parse(text.NewReader(data))
	b := &mdBuilder{source: data, cur: -1}
	b.walkChildren(doc, mdContext{})
	return &BookContent{Chapters: b.chapters, Format: "markdown"}, nil
}

func (b *mdBuilder) startChapter(title string) {
	b.chapters = append(b.chapters, Chapter{Title: title})
	b.cur = len(b.chapters) - 1
}

func (b *mdBuilder) addLine(line string, kind LineKind, spans []Span) {
	if b.cur < 0 {
		b.startChapter("")
	}
	ch := &b.chapters[b.cur]
	ch.Lines = append(ch.Lines, line)
	ch.Kinds = append(ch.Kinds, kind)
	ch.Spans = append(ch.Spans, spans)
}

func (b *mdBuilder) walkChildren(n ast.Node, ctx mdContext) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		b.walkBlock(c, ctx)
	}
}

func (b *mdBuilder) walkBlock(n ast.Node, ctx mdContext) {
	switch n.Kind() {
	case ast.KindHeading:
		h := n.(*ast.Heading)
		line, spans := b.renderInline(n, "")
		if h.Level <= 2 {
			b.startChapter(line)
		} else if line != "" {
			b.addLine(line, LineHeading, spans)
		}
	case ast.KindParagraph, ast.KindTextBlock:
		kind := LineBody
		if ctx.quote {
			kind = LineQuote
		}
		b.emitInlineLine(n, kind, ctx.prefix)
	case ast.KindBlockquote:
		child := ctx
		child.quote = true
		b.walkChildren(n, child)
	case ast.KindList:
		b.walkList(n.(*ast.List), ctx)
	case ast.KindCodeBlock, ast.KindFencedCodeBlock:
		b.emitCode(n)
	case ast.KindThematicBreak, ast.KindHTMLBlock, ast.KindLinkReferenceDefinition:
		// Not rendered as reader lines.
	default:
		if n.Type() == ast.TypeBlock {
			b.walkChildren(n, ctx)
		}
	}
}

func (b *mdBuilder) emitInlineLine(n ast.Node, kind LineKind, prefix string) {
	line, spans := b.renderInline(n, prefix)
	if line == "" {
		return
	}
	b.addLine(line, kind, spans)
}

func (b *mdBuilder) renderInline(n ast.Node, prefix string) (string, []Span) {
	var lb styledLine
	if prefix != "" {
		lb.writeRaw(prefix)
	}
	b.walkInlineChildren(n, &lb, false, false, false)
	return lb.finish()
}

func (b *mdBuilder) walkInlineChildren(n ast.Node, lb *styledLine, italic, bold, under bool) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		b.walkInlineNode(c, lb, italic, bold, under)
	}
}

func (b *mdBuilder) walkInlineNode(n ast.Node, lb *styledLine, italic, bold, under bool) {
	switch t := n.(type) {
	case *ast.Text:
		lb.write(string(t.Value(b.source)), italic, bold, under)
		if t.SoftLineBreak() || t.HardLineBreak() {
			lb.write(" ", italic, bold, under)
		}
	case *ast.String:
		lb.write(string(t.Value), italic, bold, under)
	case *ast.Emphasis:
		b.walkInlineChildren(n, lb, italic || t.Level == 1, bold || t.Level >= 2, under)
	case *ast.Link:
		b.walkInlineChildren(n, lb, italic, bold, true)
	case *ast.AutoLink:
		lb.write(string(t.Label(b.source)), italic, bold, true)
	case *ast.Image:
		b.walkInlineChildren(n, lb, italic, bold, under)
	case *ast.CodeSpan:
		b.walkInlineChildren(n, lb, italic, bold, under)
	case *ast.RawHTML:
		// Skip raw inline HTML.
	default:
		if n.Type() == ast.TypeInline {
			b.walkInlineChildren(n, lb, italic, bold, under)
		}
	}
}

func (b *mdBuilder) walkList(l *ast.List, ctx mdContext) {
	ordered := l.IsOrdered()
	num := l.Start
	if num <= 0 {
		num = 1
	}
	for c := l.FirstChild(); c != nil; c = c.NextSibling() {
		item, ok := c.(*ast.ListItem)
		if !ok {
			continue
		}
		prefix := "• "
		if ordered {
			marker := "."
			if l.Marker == ')' {
				marker = ")"
			}
			prefix = strconv.Itoa(num) + marker + " "
			num++
		}
		b.walkListItem(item, mdContext{quote: ctx.quote, prefix: prefix})
	}
}

func (b *mdBuilder) walkListItem(item *ast.ListItem, ctx mdContext) {
	first := true
	for c := item.FirstChild(); c != nil; c = c.NextSibling() {
		switch c.Kind() {
		case ast.KindParagraph, ast.KindTextBlock:
			prefix := ""
			if first {
				prefix = ctx.prefix
			}
			first = false
			kind := LineBody
			if ctx.quote {
				kind = LineQuote
			}
			b.emitInlineLine(c, kind, prefix)
		case ast.KindList:
			b.walkList(c.(*ast.List), mdContext{quote: ctx.quote})
		default:
			b.walkBlock(c, mdContext{quote: ctx.quote})
		}
	}
}

func (b *mdBuilder) emitCode(n ast.Node) {
	lines := n.Lines()
	if lines == nil {
		return
	}
	for i := range lines.Len() {
		seg := lines.At(i)
		line := strings.TrimRight(string(seg.Value(b.source)), " \t\r\n")
		b.addLine(line, LineBody, nil)
	}
}
