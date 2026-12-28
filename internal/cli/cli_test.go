package cli

import (
	"bytes"
	"crypto/md5"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aliefe04/colophon/internal/config"
	"github.com/aliefe04/colophon/internal/memory"
	"github.com/aliefe04/colophon/internal/state"
	"github.com/aliefe04/colophon/internal/tui"
)

type harness struct {
	stdout  bytes.Buffer
	stderr  bytes.Buffer
	calls   []tui.StartOptions
	runErr  error
	stdin   string
	version string
}

func (h *harness) run(args ...string) int {
	return Run(args, Dependencies{
		RunTUI: func(opts tui.StartOptions) error {
			h.calls = append(h.calls, opts)
			return h.runErr
		},
		Stdin:   strings.NewReader(h.stdin),
		Stdout:  &h.stdout,
		Stderr:  &h.stderr,
		Version: h.version,
	})
}

func isolate(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", filepath.Join(t.TempDir(), "xdg-data"))
	t.Setenv("READWISE_TOKEN", "")
}

func saveLast(t *testing.T, last state.LastBook) {
	t.Helper()
	if err := state.SaveLast(last); err != nil {
		t.Fatalf("SaveLast: %v", err)
	}
}

func saveHighlights(t *testing.T, bookID string, highlights ...memory.Highlight) {
	t.Helper()
	store, err := memory.Load(bookID)
	if err != nil {
		t.Fatalf("memory.Load(%q): %v", bookID, err)
	}
	store.Highlights = append(store.Highlights, highlights...)
	if err := store.Save(bookID); err != nil {
		t.Fatalf("store.Save(%q): %v", bookID, err)
	}
}

func TestNoArgsRunsTUI(t *testing.T) {
	isolate(t)
	h := &harness{version: "1.0.0"}
	if code := h.run(); code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%q", code, h.stderr.String())
	}
	if len(h.calls) != 1 {
		t.Fatalf("RunTUI calls = %d, want 1", len(h.calls))
	}
	got := h.calls[0]
	if got.OpenPath != "" || len(got.OpenBytes) != 0 || got.OpenName != "" || got.LibraryDir != "" {
		t.Fatalf("StartOptions = %+v, want zero value", got)
	}
	if h.stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", h.stderr.String())
	}
}

func TestNoArgsRunTUIError(t *testing.T) {
	isolate(t)
	h := &harness{runErr: errors.New("boom")}
	if code := h.run(); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if !strings.Contains(h.stderr.String(), "boom") {
		t.Fatalf("stderr = %q, want error text", h.stderr.String())
	}
}

func TestHelpOutput(t *testing.T) {
	for _, arg := range []string{"--help", "-h", "help"} {
		t.Run(arg, func(t *testing.T) {
			isolate(t)
			h := &harness{}
			if code := h.run(arg); code != 0 {
				t.Fatalf("exit code = %d, want 0", code)
			}
			out := h.stdout.String()
			for _, want := range []string{
				"Usage:",
				"title",
				"export",
				"kosync",
				"catalogs",
				"colophon book.epub",
				"colophon ~/Books",
				"colophon -",
				"colophon title",
				"colophon export --format md",
				"colophon kosync --url URL --user USER --password PASS",
				"colophon catalogs list|add|remove",
			} {
				if !strings.Contains(out, want) {
					t.Fatalf("help output missing %q:\n%s", want, out)
				}
			}
			if len(h.calls) != 0 {
				t.Fatalf("RunTUI called %d times, want 0", len(h.calls))
			}
		})
	}
}

func TestVersionOutput(t *testing.T) {
	cases := []struct {
		arg     string
		version string
		want    string
	}{
		{arg: "--version", version: "1.2.3", want: "colophon 1.2.3\n"},
		{arg: "-v", version: "", want: "colophon dev\n"},
		{arg: "version", version: "dev", want: "colophon dev\n"},
	}
	for _, tc := range cases {
		t.Run(tc.arg, func(t *testing.T) {
			isolate(t)
			h := &harness{version: tc.version}
			if code := h.run(tc.arg); code != 0 {
				t.Fatalf("exit code = %d, want 0", code)
			}
			if got := h.stdout.String(); got != tc.want {
				t.Fatalf("stdout = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestOpenFile(t *testing.T) {
	isolate(t)
	path := filepath.Join(t.TempDir(), "book.epub")
	if err := os.WriteFile(path, []byte("book"), 0600); err != nil {
		t.Fatal(err)
	}
	h := &harness{}
	if code := h.run(path); code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%q", code, h.stderr.String())
	}
	if len(h.calls) != 1 {
		t.Fatalf("RunTUI calls = %d, want 1", len(h.calls))
	}
	got := h.calls[0]
	if got.OpenPath != path || len(got.OpenBytes) != 0 || got.LibraryDir != "" || got.OpenName != "" {
		t.Fatalf("StartOptions = %+v, want OpenPath=%q", got, path)
	}
}

func TestOpenDirectory(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	h := &harness{}
	if code := h.run(dir); code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%q", code, h.stderr.String())
	}
	if len(h.calls) != 1 {
		t.Fatalf("RunTUI calls = %d, want 1", len(h.calls))
	}
	got := h.calls[0]
	if got.LibraryDir != dir || got.OpenPath != "" || len(got.OpenBytes) != 0 {
		t.Fatalf("StartOptions = %+v, want LibraryDir=%q", got, dir)
	}
}

func TestOpenMissingPath(t *testing.T) {
	isolate(t)
	missing := filepath.Join(t.TempDir(), "missing.epub")
	h := &harness{}
	if code := h.run(missing); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if h.stderr.Len() == 0 {
		t.Fatal("stderr is empty, want error message")
	}
	if len(h.calls) != 0 {
		t.Fatalf("RunTUI called %d times, want 0", len(h.calls))
	}
}

func TestUnknownFlag(t *testing.T) {
	isolate(t)
	h := &harness{}
	if code := h.run("--nope"); code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if h.stderr.Len() == 0 {
		t.Fatal("stderr is empty, want usage error")
	}
	if len(h.calls) != 0 {
		t.Fatalf("RunTUI called %d times, want 0", len(h.calls))
	}
}

func TestStdinOpen(t *testing.T) {
	isolate(t)
	h := &harness{stdin: "first line\nsecond line\n"}
	if code := h.run("-"); code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%q", code, h.stderr.String())
	}
	if len(h.calls) != 1 {
		t.Fatalf("RunTUI calls = %d, want 1", len(h.calls))
	}
	got := h.calls[0]
	if string(got.OpenBytes) != "first line\nsecond line\n" {
		t.Fatalf("OpenBytes = %q, want stdin bytes", got.OpenBytes)
	}
	if got.OpenPath != "" || got.LibraryDir != "" {
		t.Fatalf("StartOptions = %+v, want only OpenBytes", got)
	}
}

func TestExtraPositionalArgs(t *testing.T) {
	isolate(t)
	h := &harness{}
	if code := h.run("one.epub", "two.epub"); code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if h.stderr.Len() == 0 {
		t.Fatal("stderr is empty, want error")
	}
	if len(h.calls) != 0 {
		t.Fatalf("RunTUI called %d times, want 0", len(h.calls))
	}
}

func TestTitleEmpty(t *testing.T) {
	isolate(t)
	h := &harness{}
	if code := h.run("title"); code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%q", code, h.stderr.String())
	}
	if got := h.stdout.String(); got != "colophon\n" {
		t.Fatalf("stdout = %q, want %q", got, "colophon\n")
	}
}

func TestTitlePopulated(t *testing.T) {
	isolate(t)
	saveLast(t, state.LastBook{
		BookID:       "book-1",
		BookTitle:    "Dune",
		Author:       "Frank Herbert",
		ChapterTitle: "Chapter 7",
		Percent:      31,
	})
	h := &harness{}
	if code := h.run("title"); code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%q", code, h.stderr.String())
	}
	if got, want := h.stdout.String(), "Dune · Chapter 7 · 31%\n"; got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
}

func TestTitleFallbacks(t *testing.T) {
	isolate(t)
	saveLast(t, state.LastBook{BookID: "book-9", Percent: 5})
	h := &harness{}
	if code := h.run("title"); code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%q", code, h.stderr.String())
	}
	if got, want := h.stdout.String(), "book-9 · 5%\n"; got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
}

func TestTitleLoadError(t *testing.T) {
	isolate(t)
	if err := os.MkdirAll(filepath.Dir(state.Path()), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(state.Path(), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	h := &harness{}
	if code := h.run("title"); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if h.stderr.Len() == 0 {
		t.Fatal("stderr is empty, want load error")
	}
}

func TestExportMarkdown(t *testing.T) {
	isolate(t)
	saveLast(t, state.LastBook{BookID: "book-1", BookTitle: "Dune", Author: "Frank Herbert", ChapterTitle: "Chapter 7", Percent: 31})
	saveHighlights(t, "book-1", memory.Highlight{
		Chapter:   1,
		StartLine: 4,
		Text:      "quoted text",
		Note:      "a note",
		Color:     "yellow",
	})
	h := &harness{}
	if code := h.run("export"); code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%q", code, h.stderr.String())
	}
	out := h.stdout.String()
	for _, want := range []string{"# Dune\n", "*Frank Herbert*", "## Highlights", "> quoted text", "Note: a note"} {
		if !strings.Contains(out, want) {
			t.Fatalf("markdown output missing %q:\n%s", want, out)
		}
	}
	if !strings.HasSuffix(out, "\n") {
		t.Fatalf("markdown output does not end with newline: %q", out)
	}
	if h.stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", h.stderr.String())
	}
}

func TestExportJSON(t *testing.T) {
	isolate(t)
	saveLast(t, state.LastBook{BookID: "book-1", BookTitle: "Dune", Author: "Frank Herbert"})
	saveHighlights(t, "book-1", memory.Highlight{Chapter: 1, StartLine: 4, Text: "quoted text"})
	h := &harness{}
	if code := h.run("export", "--format", "json"); code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%q", code, h.stderr.String())
	}
	out := h.stdout.String()
	if !strings.HasSuffix(out, "\n") {
		t.Fatalf("json output does not end with newline: %q", out)
	}
	var parsed struct {
		Title      string `json:"title"`
		Author     string `json:"author"`
		Highlights []struct {
			Text string `json:"text"`
		} `json:"highlights"`
	}
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("json output invalid: %v\n%s", err, out)
	}
	if parsed.Title != "Dune" || parsed.Author != "Frank Herbert" {
		t.Fatalf("parsed title/author = %q/%q", parsed.Title, parsed.Author)
	}
	if len(parsed.Highlights) != 1 || parsed.Highlights[0].Text != "quoted text" {
		t.Fatalf("parsed highlights = %+v", parsed.Highlights)
	}
}

func TestExportBookOverrideUsesIDTitle(t *testing.T) {
	isolate(t)
	saveLast(t, state.LastBook{BookID: "book-1", BookTitle: "Dune", Author: "Frank Herbert"})
	saveHighlights(t, "other-book", memory.Highlight{Chapter: 2, StartLine: 8, Text: "other quote"})
	h := &harness{}
	if code := h.run("export", "--format", "md", "--book", "other-book"); code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%q", code, h.stderr.String())
	}
	out := h.stdout.String()
	if !strings.HasPrefix(out, "# other-book\n") {
		t.Fatalf("output title = %q, want # other-book", out)
	}
	if !strings.Contains(out, "> other quote") {
		t.Fatalf("output missing other quote:\n%s", out)
	}
	if strings.Contains(out, "Frank Herbert") {
		t.Fatalf("output should not use last author:\n%s", out)
	}
}

func TestExportBookSameAsLastKeepsMetadata(t *testing.T) {
	isolate(t)
	saveLast(t, state.LastBook{BookID: "book-1", BookTitle: "Dune", Author: "Frank Herbert"})
	saveHighlights(t, "book-1", memory.Highlight{Chapter: 1, StartLine: 4, Text: "quote"})
	h := &harness{}
	if code := h.run("export", "--book", "book-1"); code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%q", code, h.stderr.String())
	}
	out := h.stdout.String()
	if !strings.Contains(out, "# Dune\n") || !strings.Contains(out, "*Frank Herbert*") {
		t.Fatalf("output lost last-book metadata:\n%s", out)
	}
}

func TestExportEmptyBookID(t *testing.T) {
	isolate(t)
	h := &harness{}
	if code := h.run("export"); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if h.stderr.Len() == 0 {
		t.Fatal("stderr is empty, want error")
	}
}

func TestExportUnknownFormat(t *testing.T) {
	isolate(t)
	h := &harness{}
	if code := h.run("export", "--format", "xml"); code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if h.stderr.Len() == 0 {
		t.Fatal("stderr is empty, want usage error")
	}
}

type rewriteTransport struct {
	target *url.URL
	base   http.RoundTripper
}

func (rt rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme = rt.target.Scheme
	clone.URL.Host = rt.target.Host
	return rt.base.RoundTrip(clone)
}

func redirectDefaultHTTPClient(t *testing.T, target string) {
	t.Helper()
	parsed, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	old := http.DefaultClient
	http.DefaultClient = &http.Client{Transport: rewriteTransport{target: parsed, base: http.DefaultTransport}}
	t.Cleanup(func() { http.DefaultClient = old })
}

type capturedRequest struct {
	method string
	path   string
	auth   string
	body   []byte
}

func TestReadwiseExport(t *testing.T) {
	isolate(t)
	saveLast(t, state.LastBook{BookID: "book-1", BookTitle: "Dune", Author: "Frank Herbert"})
	saveHighlights(t, "book-1", memory.Highlight{Chapter: 1, StartLine: 4, Text: "first highlight", Note: "a note"})

	requests := make(chan capturedRequest, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests <- capturedRequest{
			method: r.Method,
			path:   r.URL.Path,
			auth:   r.Header.Get("Authorization"),
			body:   body,
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	redirectDefaultHTTPClient(t, srv.URL)

	h := &harness{}
	if code := h.run("export", "--readwise", "--token", "tok-123"); code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%q", code, h.stderr.String())
	}
	if got, want := h.stdout.String(), "Exported 1 highlights to Readwise\n"; got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
	if h.stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", h.stderr.String())
	}

	var got capturedRequest
	select {
	case got = <-requests:
	default:
		t.Fatal("no Readwise request received")
	}
	if got.method != http.MethodPost {
		t.Fatalf("method = %q, want POST", got.method)
	}
	if got.path != "/api/v2/highlights/" {
		t.Fatalf("path = %q, want /api/v2/highlights/", got.path)
	}
	if got.auth != "Token tok-123" {
		t.Fatalf("Authorization = %q, want Token tok-123", got.auth)
	}
	var body struct {
		Highlights []struct {
			Text   string `json:"text"`
			Title  string `json:"title"`
			Author string `json:"author"`
			Note   string `json:"note"`
		} `json:"highlights"`
	}
	if err := json.Unmarshal(got.body, &body); err != nil {
		t.Fatalf("request body invalid: %v\n%s", err, got.body)
	}
	if len(body.Highlights) != 1 {
		t.Fatalf("highlights in body = %d, want 1", len(body.Highlights))
	}
	highlight := body.Highlights[0]
	if highlight.Text != "first highlight" || highlight.Title != "Dune" || highlight.Author != "Frank Herbert" || highlight.Note != "a note" {
		t.Fatalf("posted highlight = %+v", highlight)
	}
}

func TestReadwiseExportUsesEnvToken(t *testing.T) {
	isolate(t)
	t.Setenv("READWISE_TOKEN", "env-token")
	saveLast(t, state.LastBook{BookID: "book-1", BookTitle: "Dune", Author: "Frank Herbert"})
	saveHighlights(t, "book-1", memory.Highlight{Chapter: 1, StartLine: 4, Text: "quote"})

	requests := make(chan capturedRequest, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests <- capturedRequest{method: r.Method, path: r.URL.Path, auth: r.Header.Get("Authorization"), body: body}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	redirectDefaultHTTPClient(t, srv.URL)

	h := &harness{}
	if code := h.run("export", "--readwise"); code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%q", code, h.stderr.String())
	}
	select {
	case got := <-requests:
		if got.auth != "Token env-token" {
			t.Fatalf("Authorization = %q, want Token env-token", got.auth)
		}
	default:
		t.Fatal("no Readwise request received")
	}
}

func TestReadwiseMissingToken(t *testing.T) {
	isolate(t)
	saveLast(t, state.LastBook{BookID: "book-1", BookTitle: "Dune"})
	saveHighlights(t, "book-1", memory.Highlight{Chapter: 1, StartLine: 4, Text: "quote"})
	h := &harness{}
	if code := h.run("export", "--readwise"); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if h.stderr.Len() == 0 {
		t.Fatal("stderr is empty, want token error")
	}
}

func TestReadwiseEmptyHighlights(t *testing.T) {
	isolate(t)
	saveLast(t, state.LastBook{BookID: "book-1", BookTitle: "Dune", Author: "Frank Herbert"})

	requests := make(chan capturedRequest, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- capturedRequest{method: r.Method, path: r.URL.Path}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	redirectDefaultHTTPClient(t, srv.URL)

	h := &harness{}
	if code := h.run("export", "--readwise", "--token", "tok"); code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%q", code, h.stderr.String())
	}
	if !strings.Contains(h.stderr.String(), "No highlights to export") {
		t.Fatalf("stderr = %q, want No highlights to export", h.stderr.String())
	}
	if h.stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", h.stdout.String())
	}
	select {
	case got := <-requests:
		t.Fatalf("unexpected Readwise request: %+v", got)
	default:
	}
}

func TestReadwiseServerFailure(t *testing.T) {
	isolate(t)
	saveLast(t, state.LastBook{BookID: "book-1", BookTitle: "Dune"})
	saveHighlights(t, "book-1", memory.Highlight{Chapter: 1, StartLine: 4, Text: "quote"})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("upstream error"))
	}))
	defer srv.Close()
	redirectDefaultHTTPClient(t, srv.URL)

	h := &harness{}
	if code := h.run("export", "--readwise", "--token", "tok"); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if h.stderr.Len() == 0 {
		t.Fatal("stderr is empty, want server error")
	}
}

func md5Hex(s string) string {
	sum := md5.Sum([]byte(s))
	return fmt.Sprintf("%x", sum)
}

func TestKosyncSuccess(t *testing.T) {
	isolate(t)
	type authRequest struct {
		method string
		path   string
		user   string
		key    string
	}
	requests := make(chan authRequest, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- authRequest{
			method: r.Method,
			path:   r.URL.Path,
			user:   r.Header.Get("X-Auth-User"),
			key:    r.Header.Get("X-Auth-Key"),
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	h := &harness{}
	if code := h.run("kosync", "--url", srv.URL, "--user", "alice", "--password", "s3cret"); code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%q", code, h.stderr.String())
	}
	if got, want := h.stdout.String(), "KOReader sync configured\n"; got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
	if h.stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", h.stderr.String())
	}

	select {
	case got := <-requests:
		if got.method != http.MethodGet {
			t.Fatalf("method = %q, want GET", got.method)
		}
		if got.path != "/users/auth" {
			t.Fatalf("path = %q, want /users/auth", got.path)
		}
		if got.user != "alice" {
			t.Fatalf("X-Auth-User = %q, want alice", got.user)
		}
		if got.key != md5Hex("s3cret") {
			t.Fatalf("X-Auth-Key = %q, want %q", got.key, md5Hex("s3cret"))
		}
	default:
		t.Fatal("no kosync auth request received")
	}

	settings, err := config.LoadSync()
	if err != nil {
		t.Fatalf("LoadSync: %v", err)
	}
	if settings.KOReaderURL != srv.URL {
		t.Fatalf("KOReaderURL = %q, want %q", settings.KOReaderURL, srv.URL)
	}
	if settings.KOReaderUser != "alice" {
		t.Fatalf("KOReaderUser = %q, want alice", settings.KOReaderUser)
	}
	if settings.KOReaderKey != md5Hex("s3cret") {
		t.Fatalf("KOReaderKey = %q, want %q", settings.KOReaderKey, md5Hex("s3cret"))
	}
	if settings.DeviceID == "" {
		t.Fatal("DeviceID is empty, want generated id")
	}
	raw, err := os.ReadFile(config.SyncPath())
	if err != nil {
		t.Fatalf("read sync.json: %v", err)
	}
	if strings.Contains(string(raw), "s3cret") {
		t.Fatalf("sync.json contains plaintext password: %s", raw)
	}
}

func TestKosyncKeepsDeviceID(t *testing.T) {
	isolate(t)
	settings, err := config.LoadSync()
	if err != nil {
		t.Fatalf("LoadSync: %v", err)
	}
	settings.DeviceID = "existing-device"
	if err := settings.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	h := &harness{}
	if code := h.run("kosync", "--url", srv.URL, "--user", "bob", "--password", "pw"); code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%q", code, h.stderr.String())
	}
	got, err := config.LoadSync()
	if err != nil {
		t.Fatalf("LoadSync: %v", err)
	}
	if got.DeviceID != "existing-device" {
		t.Fatalf("DeviceID = %q, want existing-device", got.DeviceID)
	}
	if got.KOReaderURL != srv.URL || got.KOReaderUser != "bob" || got.KOReaderKey != md5Hex("pw") {
		t.Fatalf("saved settings = %+v", got)
	}
}

func TestKosyncConnectionFailureStillSaves(t *testing.T) {
	isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	h := &harness{}
	if code := h.run("kosync", "--url", srv.URL, "--user", "alice", "--password", "wrong"); code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%q", code, h.stderr.String())
	}
	if !strings.Contains(h.stderr.String(), "saved, but connection failed") {
		t.Fatalf("stderr = %q, want saved, but connection failed", h.stderr.String())
	}
	if strings.Contains(h.stdout.String(), "configured") {
		t.Fatalf("stdout = %q, want no configured message", h.stdout.String())
	}
	settings, err := config.LoadSync()
	if err != nil {
		t.Fatalf("LoadSync: %v", err)
	}
	if settings.KOReaderURL != srv.URL || settings.KOReaderUser != "alice" || settings.KOReaderKey != md5Hex("wrong") {
		t.Fatalf("saved settings = %+v", settings)
	}
}

func TestKosyncMissingFlags(t *testing.T) {
	cases := [][]string{
		{"kosync"},
		{"kosync", "--user", "alice"},
		{"kosync", "--password", "pw"},
		{"kosync", "--url", "https://example.com", "--user", "alice"},
	}
	for _, args := range cases {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			isolate(t)
			h := &harness{}
			if code := h.run(args...); code != 2 {
				t.Fatalf("exit code = %d, want 2", code)
			}
			if h.stderr.Len() == 0 {
				t.Fatal("stderr is empty, want usage error")
			}
		})
	}
}

func TestCatalogsListDefault(t *testing.T) {
	isolate(t)
	h := &harness{}
	if code := h.run("catalogs", "list"); code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%q", code, h.stderr.String())
	}
	want := "Project Gutenberg\thttps://www.gutenberg.org/ebooks.opds/\n"
	if got := h.stdout.String(); got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
}

func TestCatalogsAddAndList(t *testing.T) {
	isolate(t)
	h := &harness{}
	if code := h.run("catalogs", "add", "Standard Ebooks", "https://standardebooks.org/feeds/opds"); code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%q", code, h.stderr.String())
	}
	if got, want := h.stdout.String(), "Added Standard Ebooks\n"; got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
	catalogs, err := config.LoadCatalogs()
	if err != nil {
		t.Fatalf("LoadCatalogs: %v", err)
	}
	if len(catalogs) != 2 || catalogs[1].Name != "Standard Ebooks" || catalogs[1].URL != "https://standardebooks.org/feeds/opds" {
		t.Fatalf("LoadCatalogs = %+v", catalogs)
	}

	list := &harness{}
	if code := list.run("catalogs", "list"); code != 0 {
		t.Fatalf("list exit code = %d, want 0", code)
	}
	want := "Project Gutenberg\thttps://www.gutenberg.org/ebooks.opds/\n" +
		"Standard Ebooks\thttps://standardebooks.org/feeds/opds\n"
	if got := list.stdout.String(); got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
}

func TestCatalogsDuplicateErrors(t *testing.T) {
	isolate(t)
	add := &harness{}
	if code := add.run("catalogs", "add", "Standard Ebooks", "https://standardebooks.org/feeds/opds"); code != 0 {
		t.Fatalf("initial add exit code = %d, want 0", code)
	}

	t.Run("name", func(t *testing.T) {
		h := &harness{}
		if code := h.run("catalogs", "add", "Standard Ebooks", "https://example.com/opds"); code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if h.stderr.Len() == 0 {
			t.Fatal("stderr is empty, want duplicate error")
		}
	})
	t.Run("url", func(t *testing.T) {
		h := &harness{}
		if code := h.run("catalogs", "add", "Another", "https://standardebooks.org/feeds/opds"); code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if h.stderr.Len() == 0 {
			t.Fatal("stderr is empty, want duplicate error")
		}
	})
	catalogs, err := config.LoadCatalogs()
	if err != nil {
		t.Fatalf("LoadCatalogs: %v", err)
	}
	if len(catalogs) != 2 {
		t.Fatalf("catalog count = %d, want 2", len(catalogs))
	}
}

func TestCatalogsAddValidation(t *testing.T) {
	isolate(t)
	h := &harness{}
	if code := h.run("catalogs", "add", "Bad", "ftp://example.com/opds"); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if h.stderr.Len() == 0 {
		t.Fatal("stderr is empty, want validation error")
	}
}

func TestCatalogsRemove(t *testing.T) {
	isolate(t)
	url := "https://www.gutenberg.org/ebooks.opds/"
	h := &harness{}
	if code := h.run("catalogs", "remove", url); code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%q", code, h.stderr.String())
	}
	if got, want := h.stdout.String(), "Removed "+url+"\n"; got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
	catalogs, err := config.LoadCatalogs()
	if err != nil {
		t.Fatalf("LoadCatalogs: %v", err)
	}
	if len(catalogs) != 0 {
		t.Fatalf("catalogs after remove = %+v, want empty", catalogs)
	}
}

func TestCatalogsRemoveMissing(t *testing.T) {
	isolate(t)
	h := &harness{}
	if code := h.run("catalogs", "remove", "https://missing.example/opds"); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if h.stderr.Len() == 0 {
		t.Fatal("stderr is empty, want not found error")
	}
}

func TestCatalogsUsageErrors(t *testing.T) {
	cases := [][]string{
		{"catalogs"},
		{"catalogs", "list", "extra"},
		{"catalogs", "add", "Name"},
		{"catalogs", "remove"},
		{"catalogs", "unknown"},
	}
	for _, args := range cases {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			isolate(t)
			h := &harness{}
			if code := h.run(args...); code != 2 {
				t.Fatalf("exit code = %d, want 2", code)
			}
			if h.stderr.Len() == 0 {
				t.Fatal("stderr is empty, want usage error")
			}
		})
	}
}
