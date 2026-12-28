package kosync

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	testUser     = "alice"
	testPassword = "s3cret"
)

func testKey() string {
	sum := md5.Sum([]byte(testPassword))
	return hex.EncodeToString(sum[:])
}

type syncServer struct {
	*httptest.Server
	mu       sync.Mutex
	puts     []Progress
	putRaw   []map[string]any
	progress map[string]string
}

func newSyncServer(t *testing.T) *syncServer {
	t.Helper()
	s := &syncServer{
		progress: map[string]string{
			"doc1": `{"document":"doc1","progress":"/body/doc[3]","percentage":0.42,"device":"dev","device_id":"id","timestamp":1234567890}`,
			"a/b":  `{"document":"a/b","progress":"1","percentage":1.0,"device":"dev","device_id":"id"}`,
		},
	}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-Auth-User"); got != testUser && got != "bad" {
			t.Errorf("%s %s: X-Auth-User = %q, want %q", r.Method, r.URL.Path, got, testUser)
		}
		if got := r.Header.Get("X-Auth-Key"); got != testKey() {
			t.Errorf("%s %s: X-Auth-Key = %q, want %q", r.Method, r.URL.Path, got, testKey())
		}
		if got := r.Header.Get("Accept"); got != "application/vnd.koreader.v1+json" {
			t.Errorf("%s %s: Accept = %q", r.Method, r.URL.Path, got)
		}

		if r.URL.Path == "/users/auth" && r.Method == http.MethodGet {
			if r.Header.Get("X-Auth-User") == "bad" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/vnd.koreader.v1+json")
			io.WriteString(w, `{"authorized":true}`)
			return
		}

		if strings.HasPrefix(r.URL.Path, "/syncs/progress/") && r.Method == http.MethodGet {
			doc := strings.TrimPrefix(r.URL.Path, "/syncs/progress/")
			if doc == "a/b" {
				if got := r.URL.EscapedPath(); got != "/syncs/progress/a%2Fb" {
					t.Errorf("EscapedPath = %q, want /syncs/progress/a%%2Fb", got)
				}
			}
			s.mu.Lock()
			body, ok := s.progress[doc]
			s.mu.Unlock()
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/vnd.koreader.v1+json")
			io.WriteString(w, body)
			return
		}

		if r.URL.Path == "/syncs/progress" && r.Method == http.MethodPut {
			if got := r.Header.Get("Content-Type"); got != "application/json" {
				t.Errorf("PUT Content-Type = %q, want application/json", got)
			}
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read PUT body: %v", err)
				http.Error(w, "read", http.StatusBadRequest)
				return
			}
			var p Progress
			if err := json.Unmarshal(raw, &p); err != nil {
				t.Errorf("decode PUT body: %v", err)
				http.Error(w, "decode", http.StatusBadRequest)
				return
			}
			var fields map[string]any
			if err := json.Unmarshal(raw, &fields); err != nil {
				t.Errorf("decode PUT fields: %v", err)
				http.Error(w, "decode", http.StatusBadRequest)
				return
			}
			s.mu.Lock()
			s.puts = append(s.puts, p)
			s.putRaw = append(s.putRaw, fields)
			s.mu.Unlock()
			if p.Document == "bad" {
				http.Error(w, "rejected", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/vnd.koreader.v1+json")
			io.WriteString(w, `{"document":"`+p.Document+`","timestamp":1234567890}`)
			return
		}

		http.NotFound(w, r)
	}))
	return s
}

func testClient(srv *syncServer) *Client {
	return New(srv.URL, testUser, testPassword, 5*time.Second)
}

func TestNew(t *testing.T) {
	c := New("", testUser, testPassword, 7*time.Second)
	if c.BaseURL != "https://sync.koreader.rocks" {
		t.Errorf("BaseURL = %q, want default", c.BaseURL)
	}
	if c.User != testUser {
		t.Errorf("User = %q, want %q", c.User, testUser)
	}
	if c.Key != testKey() {
		t.Errorf("Key = %q, want %q", c.Key, testKey())
	}
	if c.Device != "colophon" || c.DeviceID != "colophon" {
		t.Errorf("Device/DeviceID = %q/%q, want colophon/colophon", c.Device, c.DeviceID)
	}
	if c.HTTP == nil || c.HTTP.Timeout != 7*time.Second {
		t.Errorf("HTTP timeout = %v, want 7s", c.HTTP)
	}

	trimmed := New("http://example.test/api///", testUser, testPassword, time.Second)
	if trimmed.BaseURL != "http://example.test/api" {
		t.Errorf("BaseURL = %q, want http://example.test/api", trimmed.BaseURL)
	}
}

func TestAuth(t *testing.T) {
	srv := newSyncServer(t)
	defer srv.Close()

	c := testClient(srv)
	if err := c.Auth(context.Background()); err != nil {
		t.Fatalf("Auth: %v", err)
	}

	bad := New(srv.URL, "bad", testPassword, 5*time.Second)
	if err := bad.Auth(context.Background()); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("Auth bad err = %v, want status 401", err)
	}
}

func TestGetProgress(t *testing.T) {
	srv := newSyncServer(t)
	defer srv.Close()
	c := testClient(srv)
	ctx := context.Background()

	p, found, err := c.GetProgress(ctx, "doc1")
	if err != nil || !found || p == nil {
		t.Fatalf("GetProgress(doc1) = %v, %v, %v", p, found, err)
	}
	if p.Document != "doc1" || p.Progress != "/body/doc[3]" || p.Percentage != 0.42 ||
		p.Device != "dev" || p.DeviceID != "id" || p.Timestamp != 1234567890 {
		t.Errorf("GetProgress(doc1) = %+v", p)
	}

	p, found, err = c.GetProgress(ctx, "missing")
	if err != nil || found || p != nil {
		t.Fatalf("GetProgress(missing) = %v, %v, %v; want nil, false, nil", p, found, err)
	}

	p, found, err = c.GetProgress(ctx, "a/b")
	if err != nil || !found || p == nil || p.Document != "a/b" {
		t.Fatalf("GetProgress(a/b) = %v, %v, %v", p, found, err)
	}
}

func TestPutProgress(t *testing.T) {
	srv := newSyncServer(t)
	defer srv.Close()
	c := testClient(srv)
	ctx := context.Background()

	err := c.PutProgress(ctx, Progress{
		Document:   "doc1",
		Progress:   "/body/doc[4]",
		Percentage: 0.75,
		Timestamp:  1700000000,
	})
	if err != nil {
		t.Fatalf("PutProgress: %v", err)
	}

	err = c.PutProgress(ctx, Progress{
		Document:   "doc2",
		Progress:   "1",
		Percentage: 1,
		Device:     "mydevice",
		DeviceID:   "myid",
	})
	if err != nil {
		t.Fatalf("PutProgress custom device: %v", err)
	}

	err = c.PutProgress(ctx, Progress{Document: "bad", Progress: "1"})
	if err == nil || !strings.Contains(err.Error(), "400") {
		t.Fatalf("PutProgress bad err = %v, want status 400", err)
	}

	srv.mu.Lock()
	defer srv.mu.Unlock()
	if len(srv.puts) != 3 {
		t.Fatalf("PUT count = %d, want 3", len(srv.puts))
	}
	first := srv.puts[0]
	if first.Document != "doc1" || first.Progress != "/body/doc[4]" || first.Percentage != 0.75 || first.Timestamp != 1700000000 {
		t.Errorf("first PUT = %+v", first)
	}
	if first.Device != "colophon" || first.DeviceID != "colophon" {
		t.Errorf("first PUT device = %q/%q, want colophon/colophon", first.Device, first.DeviceID)
	}
	if _, ok := srv.putRaw[0]["timestamp"]; !ok {
		t.Error("first PUT body missing timestamp")
	}
	second := srv.puts[1]
	if second.Device != "mydevice" || second.DeviceID != "myid" {
		t.Errorf("second PUT device = %q/%q, want mydevice/myid", second.Device, second.DeviceID)
	}
	if _, ok := srv.putRaw[1]["timestamp"]; ok {
		t.Error("second PUT body should omit zero timestamp")
	}
}

func TestDocumentHash(t *testing.T) {
	dir := t.TempDir()

	hashOf := func(data []byte, offsets []int64) string {
		h := md5.New()
		for _, off := range offsets {
			if off >= int64(len(data)) {
				break
			}
			end := off + 1024
			if end > int64(len(data)) {
				end = int64(len(data))
			}
			h.Write(data[off:end])
		}
		return hex.EncodeToString(h.Sum(nil))
	}
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		return p
	}

	small := make([]byte, 100)
	for i := range small {
		small[i] = byte(i*7 + 3)
	}
	got, err := DocumentHash(write("small.bin", small))
	if err != nil {
		t.Fatalf("DocumentHash small: %v", err)
	}
	if want := hashOf(small, []int64{0}); got != want {
		t.Errorf("small hash = %s, want %s", got, want)
	}

	exact := make([]byte, 1024)
	for i := range exact {
		exact[i] = byte(i*13 + 1)
	}
	got, err = DocumentHash(write("exact.bin", exact))
	if err != nil {
		t.Fatalf("DocumentHash exact: %v", err)
	}
	if want := hashOf(exact, []int64{0}); got != want {
		t.Errorf("exact hash = %s, want %s", got, want)
	}

	mid := make([]byte, 5000)
	for i := range mid {
		mid[i] = byte(i*31 + 7)
	}
	got, err = DocumentHash(write("mid.bin", mid))
	if err != nil {
		t.Fatalf("DocumentHash mid: %v", err)
	}
	combined := make([]byte, 0, 1024+1024+904)
	combined = append(combined, mid[0:1024]...)
	combined = append(combined, mid[1024:2048]...)
	combined = append(combined, mid[4096:5000]...)
	midSum := md5.Sum(combined)
	if want := hex.EncodeToString(midSum[:]); got != want {
		t.Errorf("mid hash = %s, want %s", got, want)
	}

	large := make([]byte, 70000)
	for i := range large {
		large[i] = byte(i*17 + 5)
	}
	got, err = DocumentHash(write("large.bin", large))
	if err != nil {
		t.Fatalf("DocumentHash large: %v", err)
	}
	if want := hashOf(large, []int64{0, 1024, 4096, 16384, 65536}); got != want {
		t.Errorf("large hash = %s, want %s", got, want)
	}

	got, err = DocumentHash(write("empty.bin", nil))
	if err != nil {
		t.Fatalf("DocumentHash empty: %v", err)
	}
	if want := hashOf(nil, []int64{0}); got != want {
		t.Errorf("empty hash = %s, want %s", got, want)
	}

	if _, err := DocumentHash(filepath.Join(dir, "missing.bin")); err == nil {
		t.Fatal("DocumentHash on missing file: expected error")
	}
}
