package reader

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// tocTarget is one table-of-contents link before its target is matched to a
// chapter and line. path is the zip path of the linked document and frag the
// fragment identifier without its "#".
type tocTarget struct {
	title, path, frag string
	depth             int
}

// readTOC reads the book's table of contents. The navigation document of an
// EPUB 3 package wins over the NCX of an EPUB 2 package. Entries are not yet
// matched to chapters: resolveTOC does that once the chapters are known.
func readTOC(zr *zip.Reader, opfPath string, opf opfPackage) []tocTarget {
	opfDir := filepath.Dir(opfPath)

	// EPUB 3: the manifest item whose properties include "nav".
	for _, item := range opf.items {
		if !slices.Contains(strings.Fields(item.properties), "nav") {
			continue
		}
		path := filepath.ToSlash(filepath.Join(opfDir, item.href))
		data, err := readZipPath(zr, path)
		if err != nil {
			continue
		}
		if targets := readNav(data, path); len(targets) > 0 {
			return targets
		}
	}

	// EPUB 2: the NCX that the spine names, or the manifest item of its type.
	if opf.tocID != "" {
		if item, ok := opf.manifest[opf.tocID]; ok && item.href != "" {
			path := filepath.ToSlash(filepath.Join(opfDir, item.href))
			if data, err := readZipPath(zr, path); err == nil {
				return readNCX(data, path)
			}
		}
	}
	for _, item := range opf.items {
		if item.mediaType != "application/x-dtbncx+xml" {
			continue
		}
		path := filepath.ToSlash(filepath.Join(opfDir, item.href))
		if data, err := readZipPath(zr, path); err == nil {
			return readNCX(data, path)
		}
	}
	return nil
}

// readNav reads the table of contents from an EPUB 3 navigation document. It
// follows the nav element that is marked as the table of contents, and falls
// back to the first nav element when none is marked.
func readNav(data []byte, base string) []tocTarget {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	var nav *html.Node
	var first *html.Node
	var find func(*html.Node)
	find = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "nav" {
			if first == nil {
				first = n
			}
			if navIsTOC(n) {
				nav = n
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			find(c)
		}
	}
	find(doc)
	if nav == nil {
		nav = first
	}
	if nav == nil {
		return nil
	}
	var targets []tocTarget
	collectNav(nav, 0, base, &targets)
	return targets
}

// navIsTOC reports whether a nav element holds the table of contents rather
// than, say, the landmarks or the page list.
func navIsTOC(n *html.Node) bool {
	for _, a := range n.Attr {
		if a.Key == "role" && slices.Contains(strings.Fields(a.Val), "doc-toc") {
			return true
		}
		// HTML parsers keep epub:type either as its own attribute name or as a
		// namespaced "type" attribute.
		isType := a.Key == "epub:type" || (a.Key == "type" && a.Namespace == "http://www.idpf.org/2007/ops")
		if isType && slices.Contains(strings.Fields(a.Val), "toc") {
			return true
		}
	}
	return false
}

// collectNav walks one navigation list. Every list level is one depth, and
// every link is one entry, so a nested table of contents keeps its shape.
func collectNav(n *html.Node, depth int, base string, out *[]tocTarget) {
	if n.Type == html.ElementNode {
		switch n.Data {
		case "ol", "ul":
			depth++
		case "a":
			if href := attrValue(n, "href"); href != "" {
				if title, _, _ := collapseSpace(nodeText(n)); title != "" {
					path, frag := splitHref(base, href)
					*out = append(*out, tocTarget{title: title, path: path, frag: frag, depth: max(depth-1, 0)})
				}
			}
			return
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		collectNav(c, depth, base, out)
	}
}

type ncxPoint struct {
	Label struct {
		Text string `xml:"text"`
	} `xml:"navLabel"`
	Content struct {
		Src string `xml:"src,attr"`
	} `xml:"content"`
	Points []ncxPoint `xml:"navPoint"`
}

// readNCX reads the table of contents from an EPUB 2 NCX document.
func readNCX(data []byte, base string) []tocTarget {
	var doc struct {
		NavMap struct {
			Points []ncxPoint `xml:"navPoint"`
		} `xml:"navMap"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil
	}
	var targets []tocTarget
	var walk func(points []ncxPoint, depth int)
	walk = func(points []ncxPoint, depth int) {
		for _, point := range points {
			title, _, _ := collapseSpace(point.Label.Text)
			if title != "" && point.Content.Src != "" {
				path, frag := splitHref(base, point.Content.Src)
				targets = append(targets, tocTarget{title: title, path: path, frag: frag, depth: depth})
			}
			walk(point.Points, depth+1)
		}
	}
	walk(doc.NavMap.Points, 0)
	return targets
}

// splitHref turns a link inside the table-of-contents document into the zip
// path of the linked document and its fragment. A link without a path stays in
// the table-of-contents document itself.
func splitHref(base, href string) (string, string) {
	href = strings.TrimSpace(href)
	pathPart, frag, _ := strings.Cut(href, "#")
	if decoded, err := url.PathUnescape(pathPart); err == nil {
		pathPart = decoded
	}
	if decoded, err := url.PathUnescape(frag); err == nil {
		frag = decoded
	}
	switch {
	case pathPart == "":
		return base, frag
	case strings.HasPrefix(pathPart, "/"):
		return filepath.ToSlash(filepath.Clean(strings.TrimPrefix(pathPart, "/"))), frag
	default:
		return filepath.ToSlash(filepath.Clean(filepath.Join(filepath.Dir(base), pathPart))), frag
	}
}

// resolveTOC matches the links of a table of contents to readable chapters and
// body lines. An entry whose document is not a chapter is dropped. An entry
// with an unknown fragment names the start of its chapter.
func resolveTOC(targets []tocTarget, paths []string, ids []map[string]int) []TOCEntry {
	if len(targets) == 0 {
		return nil
	}
	chapterOf := make(map[string]int, len(paths))
	for i, path := range paths {
		chapterOf[filepath.ToSlash(filepath.Clean(path))] = i
	}
	var toc []TOCEntry
	for _, target := range targets {
		chapter, ok := chapterOf[target.path]
		if !ok {
			continue
		}
		line := -1
		if target.frag != "" && chapter < len(ids) {
			if got, ok := ids[chapter][target.frag]; ok {
				line = got
			}
		}
		toc = append(toc, TOCEntry{Title: target.title, Chapter: chapter, Line: line, Depth: target.depth})
	}
	return toc
}

// readZipPath reads one named member of the archive.
func readZipPath(zr *zip.Reader, name string) ([]byte, error) {
	for _, f := range zr.File {
		if f.Name == name {
			return readZipFile(f)
		}
	}
	return nil, fmt.Errorf("archive member not found: %s", name)
}

// nodeText returns the text of a node and its children.
func nodeText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

// attrValue returns the value of an HTML attribute, or "" when it is missing.
func attrValue(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
