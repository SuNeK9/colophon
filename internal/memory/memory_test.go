package memory

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func setup(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", "")
}

func TestSaveLoadRoundtrip(t *testing.T) {
	setup(t)

	empty, err := Load("book-1")
	if err != nil {
		t.Fatalf("Load missing: %v", err)
	}
	if len(empty.Bookmarks) != 0 || len(empty.Highlights) != 0 || len(empty.History) != 0 {
		t.Fatalf("expected empty store, got %+v", empty)
	}

	s := empty
	s.AddBookmark(3, 9, 100, "some preview", 25)
	s.AddHighlight(Highlight{
		Chapter:     1,
		StartLine:   4,
		StartOffset: 2,
		EndLine:     4,
		EndOffset:   10,
		Text:        "quoted text",
		Note:        "a note",
		Color:       "blue",
	})
	s.AddHistory(1, 4, 2)
	s.RecordTime(60)

	if err := s.Save("book-1"); err != nil {
		t.Fatalf("Save: %v", err)
	}

	dirInfo, err := os.Stat(Dir())
	if err != nil {
		t.Fatalf("stat dir: %v", err)
	}
	if dirInfo.Mode().Perm() != 0755 {
		t.Fatalf("dir mode = %v, want 0755", dirInfo.Mode().Perm())
	}
	fileInfo, err := os.Stat(filepath.Join(Dir(), "book-1.json"))
	if err != nil {
		t.Fatalf("stat file: %v", err)
	}
	if fileInfo.Mode().Perm() != 0600 {
		t.Fatalf("file mode = %v, want 0600", fileInfo.Mode().Perm())
	}

	loaded, err := Load("book-1")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !reflect.DeepEqual(s, loaded) {
		t.Fatalf("roundtrip mismatch:\n got %+v\nwant %+v", loaded, s)
	}

	raw, err := os.ReadFile(filepath.Join(Dir(), "book-1.json"))
	if err != nil {
		t.Fatalf("read saved file: %v", err)
	}
	text := string(raw)
	for _, key := range []string{`"created_at"`, `"updated_at"`, `"start_line"`, `"last_read"`} {
		if !strings.Contains(text, key) {
			t.Fatalf("saved JSON missing %s: %s", key, text)
		}
	}
}

func TestInvalidBookIDAndCorruptFile(t *testing.T) {
	setup(t)

	for _, id := range []string{"", "a/b", `a\b`, "..", "../escape", "a..b"} {
		if err := validateBookID(id); err == nil {
			t.Fatalf("validateBookID(%q) = nil, want error", id)
		}
		if _, err := Load(id); err == nil {
			t.Fatalf("Load(%q) = nil error, want error", id)
		}
	}

	if err := os.MkdirAll(Dir(), 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(Dir(), "bad.json"), []byte("{not valid json"), 0600); err != nil {
		t.Fatalf("write corrupt: %v", err)
	}
	if _, err := Load("bad"); err == nil {
		t.Fatalf("Load corrupt = nil error, want error")
	}
}

func TestBookmarks(t *testing.T) {
	setup(t)
	s := emptyStore()

	b1 := s.AddBookmark(2, 7, 12, "  first   line\nsecond\tline ", 42)
	if b1.ID == "" || len(b1.ID) != 16 {
		t.Fatalf("unexpected bookmark ID %q", b1.ID)
	}
	if b1.Preview != "first line second line" {
		t.Fatalf("Preview = %q", b1.Preview)
	}
	if b1.Chapter != 2 || b1.Line != 7 || b1.Offset != 12 || b1.Percent != 42 {
		t.Fatalf("unexpected bookmark fields: %+v", b1)
	}
	if b1.CreatedAt.IsZero() || b1.CreatedAt.Location() != time.UTC || b1.CreatedAt.Nanosecond() != 0 {
		t.Fatalf("CreatedAt not UTC-second: %v", b1.CreatedAt)
	}
	b2 := s.AddBookmark(3, 1, 0, "other", 10)
	if b2.ID == "" || b2.ID == b1.ID {
		t.Fatalf("bookmark IDs not unique: %q %q", b1.ID, b2.ID)
	}

	if s.RenameBookmark("missing", "x") {
		t.Fatalf("RenameBookmark unknown returned true")
	}
	if !s.RenameBookmark(b1.ID, "Opening") {
		t.Fatalf("RenameBookmark known returned false")
	}
	if s.Bookmarks[0].Name != "Opening" {
		t.Fatalf("Name = %q", s.Bookmarks[0].Name)
	}

	if s.RemoveBookmark("missing") {
		t.Fatalf("RemoveBookmark unknown returned true")
	}
	if !s.RemoveBookmark(b1.ID) {
		t.Fatalf("RemoveBookmark known returned false")
	}
	if len(s.Bookmarks) != 1 || s.Bookmarks[0].ID != b2.ID {
		t.Fatalf("unexpected bookmarks after remove: %+v", s.Bookmarks)
	}
}

func TestHighlights(t *testing.T) {
	setup(t)
	s := emptyStore()

	h := s.AddHighlight(Highlight{
		Chapter:     2,
		StartLine:   5,
		StartOffset: 1,
		EndLine:     6,
		EndOffset:   3,
		Text:        "highlight text",
	})
	if h.ID == "" || len(h.ID) != 16 {
		t.Fatalf("unexpected highlight ID %q", h.ID)
	}
	if h.Color != "yellow" {
		t.Fatalf("Color = %q, want yellow", h.Color)
	}
	if h.CreatedAt.IsZero() || h.UpdatedAt.IsZero() {
		t.Fatalf("times not filled: %+v", h)
	}
	if h.CreatedAt.Location() != time.UTC || h.CreatedAt.Nanosecond() != 0 {
		t.Fatalf("CreatedAt not UTC-second: %v", h.CreatedAt)
	}
	if !reflect.DeepEqual(h, s.Highlights[0]) {
		t.Fatalf("stored copy mismatch: %+v vs %+v", h, s.Highlights[0])
	}

	h2 := s.AddHighlight(Highlight{
		ID:        "custom-id",
		Chapter:   1,
		StartLine: 1,
		Text:      "second",
		Color:     "green",
		CreatedAt: time.Date(2025, 1, 2, 3, 4, 5, 999, time.FixedZone("x", 3600)),
		UpdatedAt: time.Date(2025, 1, 3, 4, 5, 6, 999, time.FixedZone("x", 3600)),
	})
	if h2.ID != "custom-id" || h2.Color != "green" {
		t.Fatalf("explicit fields lost: %+v", h2)
	}
	if h2.CreatedAt.Location() != time.UTC || h2.CreatedAt.Nanosecond() != 0 {
		t.Fatalf("CreatedAt not normalized: %v", h2.CreatedAt)
	}
	if h.ID == h2.ID {
		t.Fatalf("highlight IDs not unique")
	}

	if s.UpdateHighlightNote("missing", "note") {
		t.Fatalf("UpdateHighlightNote unknown returned true")
	}
	if !s.UpdateHighlightNote(h.ID, "my note") {
		t.Fatalf("UpdateHighlightNote known returned false")
	}
	if s.Highlights[0].Note != "my note" || s.Highlights[0].UpdatedAt.IsZero() {
		t.Fatalf("note not updated: %+v", s.Highlights[0])
	}

	if s.SetHighlightColor("missing", "red") {
		t.Fatalf("SetHighlightColor unknown returned true")
	}
	if !s.SetHighlightColor(h.ID, "red") {
		t.Fatalf("SetHighlightColor known returned false")
	}
	if s.Highlights[0].Color != "red" {
		t.Fatalf("Color = %q, want red", s.Highlights[0].Color)
	}

	if s.RemoveHighlight("missing") {
		t.Fatalf("RemoveHighlight unknown returned true")
	}
	if !s.RemoveHighlight(h.ID) {
		t.Fatalf("RemoveHighlight known returned false")
	}
	if len(s.Highlights) != 1 || s.Highlights[0].ID != h2.ID {
		t.Fatalf("unexpected highlights after remove: %+v", s.Highlights)
	}
}

func TestHistoryDedupeAndCap(t *testing.T) {
	setup(t)
	s := emptyStore()

	s.AddHistory(1, 10, 0)
	s.AddHistory(1, 10, 0)
	if len(s.History) != 1 {
		t.Fatalf("len(History) = %d, want 1", len(s.History))
	}
	if s.History[0].At.IsZero() || s.History[0].At.Location() != time.UTC {
		t.Fatalf("At not UTC: %v", s.History[0].At)
	}
	s.AddHistory(1, 10, 5)
	if len(s.History) != 2 {
		t.Fatalf("offset change not appended: len = %d", len(s.History))
	}

	s = emptyStore()
	for i := 1; i <= 60; i++ {
		s.AddHistory(i, i*10, i*100)
	}
	if len(s.History) != 50 {
		t.Fatalf("len(History) = %d, want 50", len(s.History))
	}
	if s.History[0].Chapter != 11 || s.History[len(s.History)-1].Chapter != 60 {
		t.Fatalf("unexpected retained range: first=%d last=%d", s.History[0].Chapter, s.History[len(s.History)-1].Chapter)
	}
	s.AddHistory(60, 600, 6000)
	if len(s.History) != 50 {
		t.Fatalf("duplicate last entry changed history len: %d", len(s.History))
	}
}

func TestRecordTime(t *testing.T) {
	setup(t)
	s := emptyStore()

	s.RecordTime(0)
	s.RecordTime(-10)
	if s.Stats.Seconds != 0 || s.Stats.Sessions != 0 || !s.Stats.LastRead.IsZero() {
		t.Fatalf("non-positive time recorded: %+v", s.Stats)
	}

	s.RecordTime(30)
	if s.Stats.Seconds != 30 || s.Stats.Sessions != 1 {
		t.Fatalf("stats after first: %+v", s.Stats)
	}
	if s.Stats.LastRead.IsZero() || s.Stats.LastRead.Location() != time.UTC || s.Stats.LastRead.Nanosecond() != 0 {
		t.Fatalf("LastRead not UTC-second: %v", s.Stats.LastRead)
	}
	s.RecordTime(45)
	if s.Stats.Seconds != 75 || s.Stats.Sessions != 2 {
		t.Fatalf("stats after second: %+v", s.Stats)
	}
}

func TestExportMarkdown(t *testing.T) {
	setup(t)
	s := emptyStore()
	s.AddBookmark(1, 2, 3, "In the beginning", 5)
	s.RenameBookmark(s.Bookmarks[0].ID, "Opening")
	s.AddHighlight(Highlight{
		Chapter:   2,
		StartLine: 5,
		Text:      "Fear is the mind-killer.\nSecond line.",
		Note:      "Remember this",
	})
	s.AddHighlight(Highlight{
		Chapter:   1,
		StartLine: 10,
		Text:      "A beginning.",
	})

	want := "# Dune\n\n" +
		"*Frank Herbert*\n\n" +
		"## Highlights\n\n" +
		"> A beginning.\n\n" +
		"Chapter 1, line 10\n\n" +
		"> Fear is the mind-killer.\n> Second line.\n\n" +
		"Note: Remember this\n\n" +
		"Chapter 2, line 5\n\n" +
		"## Bookmarks\n\n" +
		"- Opening — In the beginning (Chapter 1)\n"

	got := s.ExportMarkdown("Dune", "Frank Herbert")
	if got != want {
		t.Fatalf("markdown mismatch:\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}

	empty := emptyStore()
	if got := empty.ExportMarkdown("", ""); got != "" {
		t.Fatalf("empty export = %q, want empty", got)
	}
	if got := empty.ExportMarkdown("Only Title", ""); got != "# Only Title\n" {
		t.Fatalf("title-only export = %q", got)
	}

	onlyBookmark := emptyStore()
	onlyBookmark.AddBookmark(4, 1, 0, "preview", 1)
	onlyBookmark.RenameBookmark(onlyBookmark.Bookmarks[0].ID, "Mark")
	if got := onlyBookmark.ExportMarkdown("", ""); got != "## Bookmarks\n\n- Mark — preview (Chapter 4)\n" {
		t.Fatalf("bookmarks-only export = %q", got)
	}
	if got := onlyBookmark.ExportMarkdown("", "Author"); got != "*Author*\n\n## Bookmarks\n\n- Mark — preview (Chapter 4)\n" {
		t.Fatalf("author+bookmarks export = %q", got)
	}
}

func TestExportJSON(t *testing.T) {
	setup(t)
	s := emptyStore()
	s.AddBookmark(1, 2, 3, "preview", 10)
	s.RenameBookmark(s.Bookmarks[0].ID, "Mark")
	s.AddHighlight(Highlight{Chapter: 2, StartLine: 5, Text: "later"})
	s.AddHighlight(Highlight{Chapter: 1, StartLine: 9, Text: "earlier"})
	s.RecordTime(12)

	data, err := s.ExportJSON("Dune", "Frank Herbert")
	if err != nil {
		t.Fatalf("ExportJSON: %v", err)
	}

	var out struct {
		Title      string      `json:"title"`
		Author     string      `json:"author"`
		Bookmarks  []Bookmark  `json:"bookmarks"`
		Highlights []Highlight `json:"highlights"`
		Stats      Stats       `json:"stats"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("unmarshal export: %v", err)
	}
	if out.Title != "Dune" || out.Author != "Frank Herbert" {
		t.Fatalf("metadata = %q / %q", out.Title, out.Author)
	}
	if len(out.Bookmarks) != 1 || out.Bookmarks[0].Name != "Mark" {
		t.Fatalf("bookmarks = %+v", out.Bookmarks)
	}
	if len(out.Highlights) != 2 || out.Highlights[0].Text != "earlier" || out.Highlights[1].Text != "later" {
		t.Fatalf("highlights not sorted: %+v", out.Highlights)
	}
	if out.Stats.Seconds != 12 || out.Stats.Sessions != 1 {
		t.Fatalf("stats = %+v", out.Stats)
	}
	if !strings.Contains(string(data), "\n  \"highlights\": [") {
		t.Fatalf("export not indented: %s", data)
	}

	emptyData, err := emptyStore().ExportJSON("", "")
	if err != nil {
		t.Fatalf("ExportJSON empty: %v", err)
	}
	if !strings.Contains(string(emptyData), `"bookmarks": []`) || !strings.Contains(string(emptyData), `"highlights": []`) {
		t.Fatalf("empty export should use [] arrays: %s", emptyData)
	}
}

func TestSendReadwise(t *testing.T) {
	setup(t)

	var gotPath, gotAuth, gotContentType string
	var gotBody readwiseRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotContentType = r.Header.Get("Content-Type")
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	highlights := []Highlight{
		{Chapter: 1, StartLine: 4, Text: "first", Note: "n1"},
		{Chapter: 2, StartLine: 8, Text: "second"},
	}
	if err := SendReadwise(context.Background(), srv.Client(), srv.URL+"/", "tok123", "Dune", "Frank Herbert", highlights); err != nil {
		t.Fatalf("SendReadwise: %v", err)
	}
	if gotPath != "/api/v2/highlights/" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotAuth != "Token tok123" {
		t.Fatalf("Authorization = %q", gotAuth)
	}
	if gotContentType != "application/json" {
		t.Fatalf("Content-Type = %q", gotContentType)
	}
	if len(gotBody.Highlights) != 2 {
		t.Fatalf("body highlights = %+v", gotBody.Highlights)
	}
	want0 := readwiseHighlight{Text: "first", Title: "Dune", Author: "Frank Herbert", Note: "n1", Location: "Chapter 1, line 4"}
	if gotBody.Highlights[0] != want0 {
		t.Fatalf("highlight[0] = %+v, want %+v", gotBody.Highlights[0], want0)
	}
	if gotBody.Highlights[1].Location != "Chapter 2, line 8" {
		t.Fatalf("highlight[1] location = %q", gotBody.Highlights[1].Location)
	}

	// Non-2xx response includes status code and body excerpt.
	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		io.WriteString(w, "rate limited: slow down")
	}))
	defer failSrv.Close()
	err := SendReadwise(context.Background(), failSrv.Client(), failSrv.URL, "tok", "Dune", "", highlights)
	if err == nil {
		t.Fatalf("expected error for non-2xx response")
	}
	if !strings.Contains(err.Error(), "429") || !strings.Contains(err.Error(), "rate limited") {
		t.Fatalf("error = %q, want status and body excerpt", err.Error())
	}
}

func TestSendReadwiseEmptyToken(t *testing.T) {
	setup(t)

	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	err := SendReadwise(context.Background(), srv.Client(), srv.URL, "", "Dune", "Author", []Highlight{{Text: "x"}})
	if err == nil || !strings.Contains(err.Error(), "readwise token is empty") {
		t.Fatalf("error = %v, want readwise token is empty", err)
	}
	if called {
		t.Fatalf("request sent despite empty token")
	}
}

type captureTransport struct {
	url   string
	auth  string
	calls int
}

func (c *captureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	c.calls++
	c.url = r.URL.String()
	c.auth = r.Header.Get("Authorization")
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader("")),
		Header:     make(http.Header),
	}, nil
}

func TestSendReadwiseDefaultBaseURL(t *testing.T) {
	rt := &captureTransport{}
	client := &http.Client{Transport: rt}

	err := SendReadwise(context.Background(), client, "", "tok", "Dune", "Author", []Highlight{{Chapter: 1, StartLine: 2, Text: "x"}})
	if err != nil {
		t.Fatalf("SendReadwise: %v", err)
	}
	if rt.calls != 1 {
		t.Fatalf("calls = %d, want 1", rt.calls)
	}
	if rt.url != "https://readwise.io/api/v2/highlights/" {
		t.Fatalf("url = %q", rt.url)
	}
	if rt.auth != "Token tok" {
		t.Fatalf("Authorization = %q", rt.auth)
	}
}
