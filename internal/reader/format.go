package reader

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

var supportedExtensions = []string{
	".epub", ".txt", ".md", ".markdown", ".html", ".htm", ".xhtml", ".fb2", ".cbz", ".pdf",
}

// SupportedExtensions returns the file extensions that LoadFile and LoadBytes
// can load.
func SupportedExtensions() []string {
	return append([]string(nil), supportedExtensions...)
}

// IsSupported reports whether path names a supported book file.
func IsSupported(path string) bool {
	return slices.Contains(supportedExtensions, strings.ToLower(filepath.Ext(path)))
}

// LoadFile loads a book from a file on disk. The format is chosen by file
// extension, with content sniffing when the extension is unknown.
func LoadFile(path string) (*BookContent, error) {
	content, _, err := LoadFileBytes(path)
	return content, err
}

// LoadFileBytes loads a book from a file on disk and also returns the raw file
// bytes for non-PDF formats. PDF books are parsed from the path, so their bytes
// are nil.
func LoadFileBytes(path string) (*BookContent, []byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, nil, fmt.Errorf("read book: %w", err)
	}
	if info.Size() > maxBookSize {
		return nil, nil, tooLargeError(int(info.Size()))
	}

	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".pdf" {
		content, err := parsePDFPath(path)
		content, err = finishContent(content, "pdf", path, err)
		return content, nil, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("read book: %w", err)
	}
	content, err := loadBookData(data, path)
	return content, data, err
}

// LoadBytes loads a book from memory. name is used for format dispatch and as
// the fallback title; it may be empty.
func LoadBytes(data []byte, name string) (*BookContent, error) {
	if len(data) > maxBookSize {
		return nil, tooLargeError(len(data))
	}
	return loadBookData(data, name)
}

func loadBookData(data []byte, name string) (*BookContent, error) {
	if len(data) > maxBookSize {
		return nil, tooLargeError(len(data))
	}
	format, err := detectFormat(data, name)
	if err != nil {
		return nil, err
	}

	var content *BookContent
	switch format {
	case "epub":
		content, err = ParseEPUB(data)
	case "txt":
		content, err = ParseTXT(data)
	case "markdown":
		content, err = parseMarkdown(data)
	case "html":
		content, err = parseHTMLDocument(data)
	case "fb2":
		content, err = parseFB2(data)
	case "cbz":
		content, err = parseCBZ(data)
	case "pdf":
		content, err = parsePDFBytes(data)
	default:
		err = fmt.Errorf("unsupported file format")
	}
	return finishContent(content, format, name, err)
}

func finishContent(content *BookContent, format, name string, err error) (*BookContent, error) {
	if err != nil {
		return nil, err
	}
	if content == nil {
		content = &BookContent{}
	}
	if content.Format == "" {
		content.Format = format
	}
	if strings.TrimSpace(content.Title) == "" {
		content.Title = titleFromName(name)
	}
	return content, nil
}

func titleFromName(name string) string {
	if name == "" {
		return ""
	}
	base := filepath.Base(name)
	ext := filepath.Ext(base)
	return strings.TrimSuffix(base, ext)
}

func tooLargeError(size int) error {
	return fmt.Errorf("book too large: %d MB (max %d MB)", size/(1024*1024), maxBookSize/(1024*1024))
}

func formatForExtension(ext string) (string, bool) {
	switch ext {
	case ".epub":
		return "epub", true
	case ".txt":
		return "txt", true
	case ".md", ".markdown":
		return "markdown", true
	case ".html", ".htm", ".xhtml":
		return "html", true
	case ".fb2":
		return "fb2", true
	case ".cbz":
		return "cbz", true
	case ".pdf":
		return "pdf", true
	}
	return "", false
}

func detectFormat(data []byte, name string) (string, error) {
	if format, ok := formatForExtension(strings.ToLower(filepath.Ext(name))); ok {
		return format, nil
	}
	return sniffFormat(data, name)
}

func sniffFormat(data []byte, name string) (string, error) {
	if isZip, isEPUB := sniffEPUB(data); isZip {
		if isEPUB {
			return "epub", nil
		}
		return "", fmt.Errorf("unsupported zip archive: not an EPUB")
	}

	head := data
	if len(head) > 8192 {
		head = head[:8192]
	}
	trimmed := bytes.TrimLeft(head, "\xef\xbb\xbf \t\r\n")
	if bytes.HasPrefix(trimmed, []byte("%PDF-")) {
		return "pdf", nil
	}
	lowerHead := bytes.ToLower(head)
	if bytes.Contains(lowerHead, []byte("<fictionbook")) {
		return "fb2", nil
	}
	if bytes.Contains(lowerHead, []byte("<!doctype html")) || bytes.Contains(lowerHead, []byte("<html")) {
		return "html", nil
	}
	if looksBinary(data) {
		label := name
		if label == "" {
			label = "input"
		}
		return "", fmt.Errorf("unsupported binary file format: %s", label)
	}
	return "txt", nil
}

func sniffEPUB(data []byte) (isZip, isEPUB bool) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return false, false
	}
	for _, f := range zr.File {
		if f.Name == "META-INF/container.xml" {
			return true, true
		}
		if f.Name == "mimetype" {
			rc, err := f.Open()
			if err == nil {
				head, _ := io.ReadAll(io.LimitReader(rc, 64))
				rc.Close()
				if bytes.Contains(bytes.ToLower(head), []byte("epub")) {
					return true, true
				}
			}
		}
	}
	return true, false
}

func looksBinary(data []byte) bool {
	if bytes.IndexByte(data, 0) >= 0 {
		return true
	}
	sample := data
	if len(sample) > 4096 {
		sample = sample[:4096]
	}
	if len(sample) == 0 {
		return false
	}
	control := 0
	for _, b := range sample {
		if b < 0x20 && b != '\n' && b != '\r' && b != '\t' && b != '\f' && b != '\v' {
			control++
		}
	}
	return control > len(sample)/10+1
}

// styledLine builds one reader line from styled text chunks. Spans use byte
// offsets into the finished line, after whitespace collapse and trimming.
type styledLine struct {
	b         strings.Builder
	spans     []Span
	lastSpace bool
}

func (l *styledLine) writeRaw(s string) {
	if s == "" {
		return
	}
	l.b.WriteString(s)
	l.lastSpace = s[len(s)-1] == ' '
}

func (l *styledLine) write(s string, italic, bold, under bool) {
	if l.writePlainASCII(s, italic, bold, under) {
		return
	}
	pendingSpace := false
	wrote := false
	spanStart, spanEnd := 0, 0
	for _, r := range s {
		if unicode.IsSpace(r) {
			pendingSpace = true
			continue
		}
		if r < 32 || r == 127 || (r >= 128 && r < 160) {
			continue
		}
		if pendingSpace {
			if l.b.Len() > 0 && !l.lastSpace {
				l.b.WriteByte(' ')
				l.lastSpace = true
			}
			pendingSpace = false
		}
		if !wrote {
			spanStart = l.b.Len()
			wrote = true
		}
		l.b.WriteRune(r)
		l.lastSpace = false
		spanEnd = l.b.Len()
	}
	if pendingSpace && l.b.Len() > 0 && !l.lastSpace {
		l.b.WriteByte(' ')
		l.lastSpace = true
	}
	if wrote {
		l.addSpan(spanStart, spanEnd, italic, bold, under)
	}
}

func (l *styledLine) writePlainASCII(s string, italic, bold, under bool) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ' ' {
			if i == 0 || i == len(s)-1 || s[i-1] == ' ' {
				return false
			}
			continue
		}
		if c < 0x21 || c > 0x7e {
			return false
		}
	}
	start := l.b.Len()
	l.b.WriteString(s)
	l.lastSpace = false
	l.addSpan(start, l.b.Len(), italic, bold, under)
	return true
}

func (l *styledLine) addSpan(start, end int, italic, bold, under bool) {
	if start >= end || (!italic && !bold && !under) {
		return
	}
	mergeSpan(&l.spans, Span{Start: start, End: end, Italic: italic, Bold: bold, Under: under})
}

func (l *styledLine) finish() (string, []Span) {
	raw := l.b.String()
	left := strings.TrimLeftFunc(raw, unicode.IsSpace)
	if left == "" {
		return "", nil
	}
	lead := len(raw) - len(left)
	trimmed := strings.TrimRightFunc(left, unicode.IsSpace)
	end := lead + len(trimmed)
	if lead == 0 && end == len(raw) {
		return raw, l.spans
	}
	var spans []Span
	for _, sp := range l.spans {
		start := max(sp.Start, lead) - lead
		stop := min(sp.End, end) - lead
		if start >= stop {
			continue
		}
		mergeSpan(&spans, Span{Start: start, End: stop, Italic: sp.Italic, Bold: sp.Bold, Under: sp.Under, Link: sp.Link})
	}
	return raw[lead:end], spans
}

func mergeSpan(spans *[]Span, sp Span) {
	if n := len(*spans); n > 0 {
		last := &(*spans)[n-1]
		if last.End == sp.Start && last.Italic == sp.Italic && last.Bold == sp.Bold && last.Under == sp.Under && last.Link == sp.Link {
			last.End = sp.End
			return
		}
	}
	*spans = append(*spans, sp)
}
