// Package opds reads OPDS 1.2 Atom and OPDS 2.0 JSON catalogs and downloads
// their acquisition links.
package opds

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	acceptHeader    = "application/atom+xml;profile=opds-catalog;kind=acquisition, application/atom+xml, application/opds+json, application/json;q=0.9"
	defaultMaxBytes = 300 << 20
)

// Link is a catalog link as defined by OPDS.
type Link struct {
	Rel   string
	Href  string
	Type  string
	Title string
}

// Entry is one catalog entry: a publication or a navigation subfeed.
type Entry struct {
	ID      string
	Title   string
	Author  string
	Summary string
	Links   []Link
	Updated time.Time
}

// Feed is a parsed OPDS feed.
type Feed struct {
	Title   string
	Entries []Entry
	Links   []Link
	URL     string
}

// Client fetches OPDS feeds and downloads acquisition links.
type Client struct {
	HTTP *http.Client
}

// NewClient returns a Client whose HTTP requests time out after timeout.
func NewClient(timeout time.Duration) *Client {
	return &Client{HTTP: &http.Client{Timeout: timeout}}
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}

// Fetch GETs an OPDS 1.2 Atom or OPDS 2.0 JSON feed and resolves every
// relative link against the final request URL.
func (c *Client) Fetch(ctx context.Context, target string) (*Feed, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, fmt.Errorf("opds: create request: %w", err)
	}
	req.Header.Set("Accept", acceptHeader)

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("opds: fetch %s: %w", target, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		io.Copy(io.Discard, resp.Body)
		return nil, fmt.Errorf("opds: fetch %s: status %d", target, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("opds: read %s: %w", target, err)
	}

	finalURL := resp.Request.URL
	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	isJSON := strings.Contains(contentType, "json") || bytes.HasPrefix(bytes.TrimSpace(body), []byte("{"))

	var feed *Feed
	if isJSON {
		feed, err = parseJSONFeed(body, finalURL)
	} else {
		feed, err = parseAtomFeed(body, finalURL)
	}
	if err != nil {
		return nil, fmt.Errorf("opds: parse %s: %w", finalURL, err)
	}
	feed.URL = finalURL.String()
	return feed, nil
}

type atomLink struct {
	Rel   string `xml:"rel,attr"`
	Href  string `xml:"href,attr"`
	Type  string `xml:"type,attr"`
	Title string `xml:"title,attr"`
}

func parseAtomFeed(body []byte, base *url.URL) (*Feed, error) {
	dec := xml.NewDecoder(bytes.NewReader(body))
	var root xml.StartElement
	found := false
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		if start, ok := tok.(xml.StartElement); ok {
			root = start
			found = true
			break
		}
	}
	if !found {
		return nil, io.EOF
	}
	feed := &Feed{}
	if err := parseAtomRoot(dec, root, feed, base); err != nil {
		return nil, err
	}
	return feed, nil
}

func parseAtomRoot(dec *xml.Decoder, root xml.StartElement, feed *Feed, base *url.URL) error {
	for {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "title":
				text, err := readAtomText(dec)
				if err != nil {
					return err
				}
				feed.Title = strings.TrimSpace(text)
			case "link":
				feed.Links = append(feed.Links, convertAtomLinkStart(t, base))
				if err := dec.Skip(); err != nil {
					return err
				}
			case "entry":
				entry, err := parseAtomEntry(dec, base)
				if err != nil {
					return err
				}
				feed.Entries = append(feed.Entries, entry)
			default:
				if err := dec.Skip(); err != nil {
					return err
				}
			}
		case xml.EndElement:
			if t.Name == root.Name {
				return nil
			}
		}
	}
}

func parseAtomEntry(dec *xml.Decoder, base *url.URL) (Entry, error) {
	var id, title, author, summary, content, updated string
	var links []Link
	for {
		tok, err := dec.Token()
		if err != nil {
			return Entry{}, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "id":
				id, err = readAtomText(dec)
			case "title":
				title, err = readAtomText(dec)
			case "author":
				author, err = readAtomAuthor(dec)
			case "summary":
				summary, err = readAtomText(dec)
			case "content":
				content, err = readAtomText(dec)
			case "updated":
				updated, err = readAtomText(dec)
			case "link":
				links = append(links, convertAtomLinkStart(t, base))
				err = dec.Skip()
			default:
				err = dec.Skip()
			}
			if err != nil {
				return Entry{}, err
			}
		case xml.EndElement:
			entry := Entry{
				ID:      strings.TrimSpace(id),
				Title:   strings.TrimSpace(title),
				Author:  strings.TrimSpace(author),
				Summary: strings.TrimSpace(summary),
				Links:   links,
			}
			if entry.Summary == "" {
				entry.Summary = strings.TrimSpace(content)
			}
			if s := strings.TrimSpace(updated); s != "" {
				if parsed, err := time.Parse(time.RFC3339, s); err == nil {
					entry.Updated = parsed
				}
			}
			return entry, nil
		}
	}
}

func readAtomText(dec *xml.Decoder) (string, error) {
	var b strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.CharData:
			b.Write(t)
		case xml.StartElement:
			if err := dec.Skip(); err != nil {
				return "", err
			}
		case xml.EndElement:
			return b.String(), nil
		}
	}
}

func readAtomAuthor(dec *xml.Decoder) (string, error) {
	var name string
	for {
		tok, err := dec.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "name" {
				name, err = readAtomText(dec)
			} else {
				err = dec.Skip()
			}
			if err != nil {
				return "", err
			}
		case xml.EndElement:
			return name, nil
		}
	}
}

func convertAtomLinkStart(start xml.StartElement, base *url.URL) Link {
	var l atomLink
	for _, attr := range start.Attr {
		switch attr.Name.Local {
		case "rel":
			l.Rel = attr.Value
		case "href":
			l.Href = attr.Value
		case "type":
			l.Type = attr.Value
		case "title":
			l.Title = attr.Value
		}
	}
	return convertAtomLink(l, base)
}

func convertAtomLink(l atomLink, base *url.URL) Link {
	return Link{
		Rel:   strings.TrimSpace(l.Rel),
		Href:  resolveHref(base, strings.TrimSpace(l.Href)),
		Type:  strings.TrimSpace(l.Type),
		Title: strings.TrimSpace(l.Title),
	}
}

type jsonFeed struct {
	Metadata     jsonFeedMetadata  `json:"metadata"`
	Links        []jsonLink        `json:"links"`
	Navigation   []jsonNavigation  `json:"navigation"`
	Publications []jsonPublication `json:"publications"`
}

type jsonFeedMetadata struct {
	Title string `json:"title"`
}

type jsonLink struct {
	Rel   string `json:"rel"`
	Href  string `json:"href"`
	Type  string `json:"type"`
	Title string `json:"title"`
}

type jsonNavigation struct {
	Title string `json:"title"`
	Href  string `json:"href"`
	Type  string `json:"type"`
}

type jsonPublication struct {
	Metadata jsonPublicationMetadata `json:"metadata"`
	Links    []jsonLink              `json:"links"`
}

type jsonPublicationMetadata struct {
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Author      json.RawMessage `json:"author"`
}

func parseJSONFeed(body []byte, base *url.URL) (*Feed, error) {
	var doc jsonFeed
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	feed := &Feed{Title: strings.TrimSpace(doc.Metadata.Title)}
	for _, l := range doc.Links {
		feed.Links = append(feed.Links, convertJSONLink(l, base))
	}
	for _, nav := range doc.Navigation {
		typ := strings.TrimSpace(nav.Type)
		if typ == "" {
			typ = "application/opds+json"
		}
		title := strings.TrimSpace(nav.Title)
		feed.Entries = append(feed.Entries, Entry{
			Title: title,
			Links: []Link{{
				Rel:   "subsection",
				Href:  resolveHref(base, strings.TrimSpace(nav.Href)),
				Type:  typ,
				Title: title,
			}},
		})
	}
	for _, pub := range doc.Publications {
		entry := Entry{
			Title:   strings.TrimSpace(pub.Metadata.Title),
			Author:  parseJSONAuthor(pub.Metadata.Author),
			Summary: strings.TrimSpace(pub.Metadata.Description),
		}
		for _, l := range pub.Links {
			entry.Links = append(entry.Links, convertJSONLink(l, base))
		}
		feed.Entries = append(feed.Entries, entry)
	}
	return feed, nil
}

func convertJSONLink(l jsonLink, base *url.URL) Link {
	return Link{
		Rel:   strings.TrimSpace(l.Rel),
		Href:  resolveHref(base, strings.TrimSpace(l.Href)),
		Type:  strings.TrimSpace(l.Type),
		Title: strings.TrimSpace(l.Title),
	}
}

func parseJSONAuthor(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var single struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &single); err == nil {
		return strings.TrimSpace(single.Name)
	}
	var list []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &list); err == nil && len(list) > 0 {
		return strings.TrimSpace(list[0].Name)
	}
	return ""
}

func resolveHref(base *url.URL, href string) string {
	if base == nil || href == "" {
		return href
	}
	ref, err := url.Parse(href)
	if err != nil {
		return href
	}
	return base.ResolveReference(ref).String()
}

// DownloadLink returns the best acquisition link for the entry. It prefers an
// acquisition EPUB link, then any EPUB link, then any acquisition link.
func (e Entry) DownloadLink() (Link, bool) {
	var epubOnly, acqOnly Link
	var hasEpubOnly, hasAcqOnly bool
	for _, l := range e.Links {
		rel := strings.ToLower(l.Rel)
		typ := strings.ToLower(l.Type)
		epub := strings.Contains(typ, "epub")
		acq := strings.Contains(rel, "acquisition")
		if epub && acq {
			return l, true
		}
		if epub && !hasEpubOnly {
			epubOnly, hasEpubOnly = l, true
		}
		if acq && !hasAcqOnly {
			acqOnly, hasAcqOnly = l, true
		}
	}
	if hasEpubOnly {
		return epubOnly, true
	}
	if hasAcqOnly {
		return acqOnly, true
	}
	return Link{}, false
}

// SubfeedLink returns the link to a nested catalog feed, if the entry has one.
// Only navigation links count as subfeeds. Related and alternate links that
// happen to be Atom feeds (author and subject pages, for example) stay out of
// the way, so opening a book entry downloads the book.
func (e Entry) SubfeedLink() (Link, bool) {
	for _, l := range e.Links {
		rel := strings.ToLower(l.Rel)
		if strings.Contains(rel, "acquisition") {
			continue
		}
		if strings.Contains(rel, "subsection") {
			return l, true
		}
		if rel != "" {
			continue
		}
		typ := strings.ToLower(l.Type)
		if strings.Contains(typ, "atom+xml") || strings.Contains(typ, "opds+json") {
			return l, true
		}
	}
	return Link{}, false
}

// Download GETs an acquisition link and saves it under destDir. It returns the
// path of the saved file. A maxBytes value <= 0 uses a 300 MiB limit.
func (c *Client) Download(ctx context.Context, link Link, destDir string, maxBytes int64) (string, error) {
	if maxBytes <= 0 {
		maxBytes = defaultMaxBytes
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link.Href, nil)
	if err != nil {
		return "", fmt.Errorf("opds: create download request: %w", err)
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return "", fmt.Errorf("opds: download %s: %w", link.Href, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		io.Copy(io.Discard, resp.Body)
		return "", fmt.Errorf("opds: download %s: status %d", link.Href, resp.StatusCode)
	}

	name := contentDispositionFilename(resp.Header.Get("Content-Disposition"))
	if name == "" {
		name = urlFilename(resp.Request.URL.String())
	}
	name = sanitizeFilename(name)
	if name == "" {
		return "", fmt.Errorf("opds: download %s: empty filename", link.Href)
	}
	if filepath.Ext(name) == "" && strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "epub") {
		name += ".epub"
	}

	destDir = filepath.Clean(destDir)
	destPath := filepath.Join(destDir, name)
	if rel, err := filepath.Rel(destDir, destPath); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("opds: filename %q escapes %s", name, destDir)
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", fmt.Errorf("opds: create directory: %w", err)
	}

	tmp, err := os.CreateTemp(destDir, ".opds-*.part")
	if err != nil {
		return "", fmt.Errorf("opds: create temp file: %w", err)
	}
	tmpName := tmp.Name()
	keepTemp := true
	defer func() {
		tmp.Close()
		if keepTemp {
			os.Remove(tmpName)
		}
	}()

	n, err := io.Copy(tmp, io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return "", fmt.Errorf("opds: download %s: %w", link.Href, err)
	}
	if n > maxBytes {
		return "", fmt.Errorf("opds: download %s: exceeds %d bytes", link.Href, maxBytes)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("opds: write %s: %w", destPath, err)
	}
	if err := os.Rename(tmpName, destPath); err != nil {
		return "", fmt.Errorf("opds: save %s: %w", destPath, err)
	}
	keepTemp = false
	return destPath, nil
}

func contentDispositionFilename(header string) string {
	if strings.TrimSpace(header) == "" {
		return ""
	}
	_, params, err := mime.ParseMediaType(header)
	if err != nil {
		return ""
	}
	return params["filename"]
}

func urlFilename(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	p := u.Path
	if p == "" {
		p = u.Opaque
	}
	if p == "" {
		return ""
	}
	return path.Base(p)
}

func sanitizeFilename(name string) string {
	name = strings.TrimSpace(name)
	name = strings.ReplaceAll(name, "\\", "/")
	if idx := strings.LastIndexByte(name, '/'); idx >= 0 {
		name = name[idx+1:]
	}
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || strings.ContainsRune(name, 0) {
		return ""
	}
	return name
}
