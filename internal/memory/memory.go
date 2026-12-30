// Package memory stores per-book bookmarks, highlights, reading history and
// reading stats as JSON files under config.DataDir()/memory.
package memory

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/aliefe04/colophon/internal/config"
)

type Bookmark struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Chapter   int       `json:"chapter"`
	Line      int       `json:"line"`
	Offset    int       `json:"offset"`
	Preview   string    `json:"preview"`
	Percent   int       `json:"percent"`
	CreatedAt time.Time `json:"created_at"`
}

type Highlight struct {
	ID          string    `json:"id"`
	Chapter     int       `json:"chapter"`
	StartLine   int       `json:"start_line"`
	StartOffset int       `json:"start_offset"`
	EndLine     int       `json:"end_line"`
	EndOffset   int       `json:"end_offset"`
	Text        string    `json:"text"`
	Color       string    `json:"color"`
	Note        string    `json:"note"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type HistoryEntry struct {
	Chapter int       `json:"chapter"`
	Line    int       `json:"line"`
	Offset  int       `json:"offset"`
	At      time.Time `json:"at"`
}

type Stats struct {
	Seconds  int       `json:"seconds"`
	Sessions int       `json:"sessions"`
	LastRead time.Time `json:"last_read"`
}

type Store struct {
	Bookmarks  []Bookmark     `json:"bookmarks"`
	Highlights []Highlight    `json:"highlights"`
	History    []HistoryEntry `json:"history"`
	Stats      Stats          `json:"stats"`
}

// maxHistory is the number of recent reading positions kept per book.
const maxHistory = 50

// Dir returns the directory that holds per-book memory files.
func Dir() string {
	return filepath.Join(config.DataDir(), "memory")
}

func validateBookID(bookID string) error {
	if bookID == "" {
		return errors.New("book id is empty")
	}
	if strings.Contains(bookID, "/") || strings.Contains(bookID, `\`) || strings.Contains(bookID, "..") {
		return fmt.Errorf("invalid book id %q", bookID)
	}
	return nil
}

func pathFor(bookID string) string {
	return filepath.Join(Dir(), bookID+".json")
}

func emptyStore() *Store {
	return &Store{
		Bookmarks:  []Bookmark{},
		Highlights: []Highlight{},
		History:    []HistoryEntry{},
	}
}

// Load reads the stored memory for a book. A missing file returns an empty
// store and no error.
const memoryReadPoolMax = 1 << 20

var memoryReadPool = sync.Pool{New: func() any { return new(bytes.Buffer) }}

func Load(bookID string) (*Store, error) {
	if err := validateBookID(bookID); err != nil {
		return nil, err
	}

	f, err := os.Open(pathFor(bookID))
	if err != nil {
		if os.IsNotExist(err) {
			return emptyStore(), nil
		}
		return nil, fmt.Errorf("read memory: %w", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("read memory: %w", err)
	}
	var data []byte
	var release func()
	if size := info.Size(); size > 0 && size <= memoryReadPoolMax {
		buf := memoryReadPool.Get().(*bytes.Buffer)
		buf.Reset()
		buf.Grow(int(size))
		if _, err := buf.ReadFrom(f); err != nil {
			memoryReadPool.Put(buf)
			return nil, fmt.Errorf("read memory: %w", err)
		}
		data = buf.Bytes()
		release = func() { memoryReadPool.Put(buf) }
	} else {
		data, err = io.ReadAll(f)
		if err != nil {
			return nil, fmt.Errorf("read memory: %w", err)
		}
	}
	if release != nil {
		defer release()
	}

	store := emptyStore()
	if err := json.Unmarshal(data, store); err != nil {
		return nil, fmt.Errorf("parse memory: %w", err)
	}
	if store.Bookmarks == nil {
		store.Bookmarks = []Bookmark{}
	}
	if store.Highlights == nil {
		store.Highlights = []Highlight{}
	}
	if store.History == nil {
		store.History = []HistoryEntry{}
	}
	return store, nil
}

// Save writes the store atomically through a temporary file and rename.
func (s *Store) Save(bookID string) error {
	if err := validateBookID(bookID); err != nil {
		return err
	}

	if s.Bookmarks == nil {
		s.Bookmarks = []Bookmark{}
	}
	if s.Highlights == nil {
		s.Highlights = []Highlight{}
	}
	if s.History == nil {
		s.History = []HistoryEntry{}
	}

	dir := Dir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create memory dir: %w", err)
	}

	tmp, err := os.CreateTemp(dir, bookID+".*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		tmp.Close()
		os.Remove(tmpName)
	}
	enc := json.NewEncoder(tmp)
	enc.SetIndent("", "  ")
	if err := enc.Encode(s); err != nil {
		cleanup()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpName, pathFor(bookID)); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("rename temp file: %w", err)
	}
	return nil
}

func nowUTC() time.Time {
	return time.Now().UTC().Truncate(time.Second)
}

func normalizeTime(t time.Time) time.Time {
	return t.UTC().Truncate(time.Second)
}

func cleanPreview(preview string) string {
	return strings.Join(strings.Fields(preview), " ")
}

func (s *Store) usedIDs() map[string]bool {
	used := make(map[string]bool, len(s.Bookmarks)+len(s.Highlights))
	for _, b := range s.Bookmarks {
		used[b.ID] = true
	}
	for _, h := range s.Highlights {
		used[h.ID] = true
	}
	return used
}

func newID(used map[string]bool) string {
	for {
		var buf [8]byte
		if _, err := rand.Read(buf[:]); err != nil {
			return fmt.Sprintf("%x", time.Now().UTC().UnixNano())
		}
		id := hex.EncodeToString(buf[:])
		if !used[id] {
			return id
		}
	}
}

func (s *Store) AddBookmark(chapter, line, offset int, preview string, percent int) Bookmark {
	b := Bookmark{
		ID:        newID(s.usedIDs()),
		Chapter:   chapter,
		Line:      line,
		Offset:    offset,
		Preview:   cleanPreview(preview),
		Percent:   percent,
		CreatedAt: nowUTC(),
	}
	s.Bookmarks = append(s.Bookmarks, b)
	return b
}

func (s *Store) RemoveBookmark(id string) bool {
	for i, b := range s.Bookmarks {
		if b.ID == id {
			s.Bookmarks = append(s.Bookmarks[:i], s.Bookmarks[i+1:]...)
			return true
		}
	}
	return false
}

func (s *Store) RenameBookmark(id, name string) bool {
	for i := range s.Bookmarks {
		if s.Bookmarks[i].ID == id {
			s.Bookmarks[i].Name = name
			return true
		}
	}
	return false
}

func (s *Store) AddHighlight(h Highlight) Highlight {
	now := nowUTC()
	if h.ID == "" {
		h.ID = newID(s.usedIDs())
	}
	if h.CreatedAt.IsZero() {
		h.CreatedAt = now
	} else {
		h.CreatedAt = normalizeTime(h.CreatedAt)
	}
	if h.UpdatedAt.IsZero() {
		h.UpdatedAt = now
	} else {
		h.UpdatedAt = normalizeTime(h.UpdatedAt)
	}
	if h.Color == "" {
		h.Color = "yellow"
	}
	s.Highlights = append(s.Highlights, h)
	return h
}

func (s *Store) UpdateHighlightNote(id, note string) bool {
	for i := range s.Highlights {
		if s.Highlights[i].ID == id {
			s.Highlights[i].Note = note
			s.Highlights[i].UpdatedAt = nowUTC()
			return true
		}
	}
	return false
}

func (s *Store) SetHighlightColor(id, color string) bool {
	for i := range s.Highlights {
		if s.Highlights[i].ID == id {
			s.Highlights[i].Color = color
			s.Highlights[i].UpdatedAt = nowUTC()
			return true
		}
	}
	return false
}

func (s *Store) RemoveHighlight(id string) bool {
	for i, h := range s.Highlights {
		if h.ID == id {
			s.Highlights = append(s.Highlights[:i], s.Highlights[i+1:]...)
			return true
		}
	}
	return false
}

func (s *Store) AddHistory(chapter, line, offset int) {
	if n := len(s.History); n > 0 {
		last := s.History[n-1]
		if last.Chapter == chapter && last.Line == line && last.Offset == offset {
			return
		}
	}
	s.History = append(s.History, HistoryEntry{
		Chapter: chapter,
		Line:    line,
		Offset:  offset,
		At:      nowUTC(),
	})
	if len(s.History) > maxHistory {
		s.History = append([]HistoryEntry(nil), s.History[len(s.History)-maxHistory:]...)
	}
}

func (s *Store) RecordTime(seconds int) {
	if seconds <= 0 {
		return
	}
	s.Stats.Seconds += seconds
	s.Stats.Sessions++
	s.Stats.LastRead = nowUTC()
}

func sortedHighlights(hs []Highlight) []Highlight {
	out := make([]Highlight, len(hs))
	copy(out, hs)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Chapter != b.Chapter {
			return a.Chapter < b.Chapter
		}
		if a.StartLine != b.StartLine {
			return a.StartLine < b.StartLine
		}
		if a.StartOffset != b.StartOffset {
			return a.StartOffset < b.StartOffset
		}
		if a.EndLine != b.EndLine {
			return a.EndLine < b.EndLine
		}
		if a.EndOffset != b.EndOffset {
			return a.EndOffset < b.EndOffset
		}
		return a.ID < b.ID
	})
	return out
}

func (s *Store) ExportMarkdown(bookTitle, author string) string {
	var b strings.Builder

	if bookTitle != "" {
		b.WriteString("# ")
		b.WriteString(bookTitle)
		b.WriteString("\n")
	}
	if author != "" {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString("*")
		b.WriteString(author)
		b.WriteString("*\n")
	}

	if len(s.Highlights) > 0 {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString("## Highlights\n")
		for _, h := range sortedHighlights(s.Highlights) {
			b.WriteString("\n")
			for _, line := range strings.Split(h.Text, "\n") {
				b.WriteString("> ")
				b.WriteString(line)
				b.WriteString("\n")
			}
			if h.Note != "" {
				b.WriteString("\nNote: ")
				b.WriteString(h.Note)
				b.WriteString("\n")
			}
			b.WriteString(fmt.Sprintf("\nChapter %d, line %d\n", h.Chapter, h.StartLine))
		}
	}

	if len(s.Bookmarks) > 0 {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString("## Bookmarks\n")
		for _, bm := range s.Bookmarks {
			b.WriteString(fmt.Sprintf("\n- %s — %s (Chapter %d)\n", bm.Name, bm.Preview, bm.Chapter))
		}
	}

	return b.String()
}

type jsonExport struct {
	Title      string      `json:"title"`
	Author     string      `json:"author"`
	Bookmarks  []Bookmark  `json:"bookmarks"`
	Highlights []Highlight `json:"highlights"`
	Stats      Stats       `json:"stats"`
}

func (s *Store) ExportJSON(bookTitle, author string) ([]byte, error) {
	bookmarks := s.Bookmarks
	if bookmarks == nil {
		bookmarks = []Bookmark{}
	}
	highlights := sortedHighlights(s.Highlights)
	if highlights == nil {
		highlights = []Highlight{}
	}
	out := jsonExport{
		Title:      bookTitle,
		Author:     author,
		Bookmarks:  bookmarks,
		Highlights: highlights,
		Stats:      s.Stats,
	}
	return json.MarshalIndent(out, "", "  ")
}

type readwiseHighlight struct {
	Text     string `json:"text"`
	Title    string `json:"title"`
	Author   string `json:"author"`
	Note     string `json:"note"`
	Location string `json:"location"`
}

type readwiseRequest struct {
	Highlights []readwiseHighlight `json:"highlights"`
}

// SendReadwise posts highlights to the Readwise v2 highlights endpoint.
func SendReadwise(ctx context.Context, client *http.Client, baseURL, token, bookTitle, author string, highlights []Highlight) error {
	if token == "" {
		return errors.New("readwise token is empty")
	}
	if client == nil {
		client = http.DefaultClient
	}
	baseURL = strings.TrimRight(baseURL, "/")
	if baseURL == "" {
		baseURL = "https://readwise.io"
	}

	reqBody := readwiseRequest{Highlights: make([]readwiseHighlight, 0, len(highlights))}
	for _, h := range highlights {
		reqBody.Highlights = append(reqBody.Highlights, readwiseHighlight{
			Text:     h.Text,
			Title:    bookTitle,
			Author:   author,
			Note:     h.Note,
			Location: fmt.Sprintf("Chapter %d, line %d", h.Chapter, h.StartLine),
		})
	}

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("marshal readwise payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/v2/highlights/", bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("create readwise request: %w", err)
	}
	req.Header.Set("Authorization", "Token "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("send readwise request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		io.Copy(io.Discard, resp.Body)
		return nil
	}

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	excerpt := strings.TrimSpace(string(body))
	if len(excerpt) > 200 {
		excerpt = excerpt[:200]
	}
	if excerpt == "" {
		return fmt.Errorf("readwise returned status %d", resp.StatusCode)
	}
	return fmt.Errorf("readwise returned status %d: %s", resp.StatusCode, excerpt)
}
