package reader

import (
	"bytes"
	"fmt"
	"strings"

	"golang.org/x/net/html"
)

func parseHTMLDocument(data []byte) (*BookContent, error) {
	if len(data) > maxBookSize {
		return nil, tooLargeError(len(data))
	}
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("parse html: %w", err)
	}
	root := findHTMLBody(doc)
	if root == nil {
		root = doc
	}
	walked := walkLines(fromHTML(root), nil, false)

	title := strings.TrimSpace(extractTitle(doc))
	if title == "" {
		for i, line := range walked.lines {
			if i < len(walked.kinds) && walked.kinds[i] == LineHeading && strings.TrimSpace(line) != "" {
				title = strings.TrimSpace(line)
				break
			}
		}
	}

	chapterTitle := title
	if title != "" && len(walked.lines) > 0 && strings.TrimSpace(walked.lines[0]) == title {
		// Keep the heading line in the body instead of showing the same text
		// as chapter chrome and as the first body line.
		chapterTitle = ""
	}

	ch := Chapter{
		Title: chapterTitle,
		Lines: walked.lines,
		Kinds: walked.kinds,
		Spans: walked.spans,
	}
	return &BookContent{
		Title:    title,
		Format:   "html",
		Chapters: []Chapter{ch},
	}, nil
}

func findHTMLBody(n *html.Node) *html.Node {
	if n.Type == html.ElementNode && n.Data == "body" {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if body := findHTMLBody(c); body != nil {
			return body
		}
	}
	return nil
}
