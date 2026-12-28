package tui

import (
	"crypto/md5"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/aliefe04/colophon/internal/config"
	"github.com/aliefe04/colophon/internal/kosync"
	"github.com/aliefe04/colophon/internal/reader"
)

func kosyncTestContent() *reader.BookContent {
	chapter := func(title string) reader.Chapter {
		lines := make([]string, 47)
		for i := range lines {
			lines[i] = fmt.Sprintf("%s body line %d", title, i)
		}
		return reader.Chapter{Title: title, Lines: lines}
	}
	return &reader.BookContent{Chapters: []reader.Chapter{chapter("One"), chapter("Two")}}
}

func kosyncTestKey(password string) string {
	return fmt.Sprintf("%x", md5.Sum([]byte(password)))
}

func writeTestBook(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "book.txt")
	if err := os.WriteFile(path, []byte("Book bytes for KOReader hashing.\n"), 0o600); err != nil {
		t.Fatalf("write book: %v", err)
	}
	return path
}

func saveSyncSettings(t *testing.T, url, user, key, deviceID string) {
	t.Helper()
	settings := config.SyncSettings{KOReaderURL: url, KOReaderUser: user, KOReaderKey: key, DeviceID: deviceID}
	if err := settings.Save(); err != nil {
		t.Fatalf("save sync settings: %v", err)
	}
}

func TestKosyncSetupFetchesNewerRemoteProgress(t *testing.T) {
	isolateHome(t)
	bookPath := writeTestBook(t)
	doc, err := kosync.DocumentHash(bookPath)
	if err != nil {
		t.Fatalf("DocumentHash: %v", err)
	}
	key := kosyncTestKey("pw")
	future := time.Now().Add(time.Hour)

	var mu sync.Mutex
	var gotPath, gotUser, gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotPath, gotUser, gotKey = r.URL.Path, r.Header.Get("X-Auth-User"), r.Header.Get("X-Auth-Key")
		mu.Unlock()
		if r.Method != http.MethodGet || r.URL.Path != "/syncs/progress/"+doc {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"document":%q,"progress":"75","percentage":0.75,"device":"kobo","device_id":"other","timestamp":%d}`, doc, future.Unix())
	}))
	defer srv.Close()
	saveSyncSettings(t, srv.URL, "u", key, "dev1")

	m := newReaderModel(kosyncTestContent(), "kosync-new", "Kosync Book", nil, 80, 24)
	m.bookPath = bookPath
	m.localSavedAt = time.Now().Add(-time.Hour)

	setupCmd := m.setupKosync()
	if setupCmd == nil {
		t.Fatal("setupKosync returned no command")
	}
	rawSetup := setupCmd()
	setup, ok := rawSetup.(kosyncSetupMsg)
	if !ok {
		t.Fatalf("setup message = %T, want kosyncSetupMsg", rawSetup)
	}
	if setup.session != m.session || setup.bookHash != m.bookHash || setup.err != nil || setup.doc != doc {
		t.Fatalf("setup = %+v, want session %d hash %q doc %q", setup, m.session, m.bookHash, doc)
	}
	if setup.client == nil || setup.client.BaseURL != srv.URL || setup.client.User != "u" || setup.client.Key != key || setup.client.DeviceID != "dev1" || setup.client.Device != "colophon" {
		t.Fatalf("client = %+v", setup.client)
	}

	updated, fetchCmd := m.Update(setup)
	m = updated.(readerModel)
	if m.kosync == nil || !m.kosyncReady || m.kosyncDoc != doc || m.kosyncLastPct != -1 {
		t.Fatalf("after setup: client %v ready %v doc %q lastPct %d", m.kosync != nil, m.kosyncReady, m.kosyncDoc, m.kosyncLastPct)
	}
	if fetchCmd == nil {
		t.Fatal("setup did not return a fetch command")
	}
	fetch, ok := fetchCmd().(kosyncFetchMsg)
	if !ok {
		t.Fatalf("fetch command did not return kosyncFetchMsg")
	}
	if fetch.err != nil || !fetch.ok || fetch.progress == nil {
		t.Fatalf("fetch message = %+v", fetch)
	}

	updated, cmd := m.Update(fetch)
	m = updated.(readerModel)
	if cmd != nil {
		t.Fatalf("applying remote progress returned a command: %T", cmd)
	}
	if m.percent() != 75 {
		t.Fatalf("percent = %d, want 75", m.percent())
	}
	if m.chapterIdx != 1 || m.lineOffset != 25 {
		t.Fatalf("position = chapter %d line %d, want chapter 1 line 25", m.chapterIdx, m.lineOffset)
	}
	if !strings.Contains(m.statusMsg, "KOReader") || !strings.Contains(m.statusMsg, "75%") {
		t.Fatalf("status = %q", m.statusMsg)
	}
	if m.kosyncLastPct != 75 {
		t.Fatalf("kosyncLastPct = %d, want 75", m.kosyncLastPct)
	}
	if len(m.mem.History) != 1 || m.mem.History[0].Chapter != 0 {
		t.Fatalf("history = %+v, want one entry from the old position", m.mem.History)
	}
	saved, err := reader.LoadPosition("kosync-new")
	if err != nil {
		t.Fatalf("LoadPosition: %v", err)
	}
	if saved == nil || saved.ChapterIndex != 1 || saved.LineOffset != 25 || saved.Percent != 75 {
		t.Fatalf("saved position = %+v", saved)
	}

	mu.Lock()
	defer mu.Unlock()
	if gotPath != "/syncs/progress/"+doc || gotUser != "u" || gotKey != key {
		t.Fatalf("server request = path %q user %q key %q", gotPath, gotUser, gotKey)
	}
}

func TestKosyncFetchOlderRemoteProgressIsIgnored(t *testing.T) {
	isolateHome(t)
	bookPath := writeTestBook(t)
	doc, err := kosync.DocumentHash(bookPath)
	if err != nil {
		t.Fatalf("DocumentHash: %v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/syncs/progress/"+doc {
			http.NotFound(w, r)
			return
		}
		fmt.Fprintf(w, `{"document":%q,"progress":"75","percentage":0.75,"timestamp":%d}`, doc, time.Now().Add(-time.Hour).Unix())
	}))
	defer srv.Close()
	saveSyncSettings(t, srv.URL, "u", kosyncTestKey("pw"), "dev1")

	m := newReaderModel(kosyncTestContent(), "kosync-old", "Kosync Book", nil, 80, 24)
	m.bookPath = bookPath
	m.jumpToPercent(20)
	m.localSavedAt = time.Now()
	chapter, offset := m.chapterIdx, m.lineOffset
	percent := m.percent()

	setupCmd := m.setupKosync()
	if setupCmd == nil {
		t.Fatal("setupKosync returned no command")
	}
	updated, fetchCmd := m.Update(setupCmd())
	m = updated.(readerModel)
	if fetchCmd == nil {
		t.Fatal("setup did not return a fetch command")
	}
	updated, _ = m.Update(fetchCmd())
	m = updated.(readerModel)

	if m.chapterIdx != chapter || m.lineOffset != offset || m.percent() != percent {
		t.Fatalf("position changed to chapter %d line %d (%d%%), want chapter %d line %d (%d%%)",
			m.chapterIdx, m.lineOffset, m.percent(), chapter, offset, percent)
	}
	if len(m.mem.History) != 0 {
		t.Fatalf("history = %+v, want none for an older remote position", m.mem.History)
	}
	if strings.Contains(m.statusMsg, "KOReader") {
		t.Fatalf("status = %q, want no KOReader notice", m.statusMsg)
	}
}

func TestKosyncPushSendsProgressAndDeduplicates(t *testing.T) {
	isolateHome(t)
	key := kosyncTestKey("pw")
	var mu sync.Mutex
	var count int
	var gotUser, gotKey string
	var progress kosync.Progress
	var decodeErr error

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/syncs/progress" {
			http.NotFound(w, r)
			return
		}
		var p kosync.Progress
		err := json.NewDecoder(r.Body).Decode(&p)
		mu.Lock()
		count++
		gotUser, gotKey = r.Header.Get("X-Auth-User"), r.Header.Get("X-Auth-Key")
		progress, decodeErr = p, err
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"timestamp":1}`))
	}))
	defer srv.Close()

	m := newReaderModel(kosyncTestContent(), "kosync-push", "Push Book", nil, 80, 24)
	m.kosync = &kosync.Client{BaseURL: srv.URL, User: "u", Key: key, HTTP: srv.Client(), Device: "colophon", DeviceID: "dev1"}
	m.kosyncDoc = "doc-hash"
	m.kosyncLastPct = -1
	m.jumpToPercent(40)

	cmd := m.pushKosync()
	if cmd == nil {
		t.Fatal("pushKosync returned no command")
	}
	if m.kosyncLastPct != 40 {
		t.Fatalf("kosyncLastPct = %d, want 40", m.kosyncLastPct)
	}
	rawPut := cmd()
	msg, ok := rawPut.(kosyncPutMsg)
	if !ok {
		t.Fatalf("put command message = %T, want kosyncPutMsg", rawPut)
	}
	if msg.session != m.session || msg.bookHash != m.bookHash || msg.err != nil {
		t.Fatalf("put message = %+v", msg)
	}
	updated, _ := m.Update(msg)
	m = updated.(readerModel)
	if m.kosyncLastPct != 40 {
		t.Fatalf("kosyncLastPct after success = %d, want 40", m.kosyncLastPct)
	}

	mu.Lock()
	if count != 1 {
		t.Fatalf("PUT count = %d, want 1", count)
	}
	if gotUser != "u" || gotKey != key {
		t.Fatalf("auth headers = user %q key %q", gotUser, gotKey)
	}
	if decodeErr != nil {
		t.Fatalf("decode PUT body: %v", decodeErr)
	}
	if progress.Document != "doc-hash" || progress.Progress != "40" ||
		math.Abs(progress.Percentage-0.4) > 1e-9 || progress.DeviceID != "dev1" || progress.Device != "colophon" {
		t.Fatalf("PUT body = %+v", progress)
	}
	mu.Unlock()

	if next := m.pushKosync(); next != nil {
		t.Fatal("pushKosync returned a command for an unchanged percentage")
	}
	mu.Lock()
	if count != 1 {
		t.Fatalf("PUT count after unchanged push = %d, want 1", count)
	}
	mu.Unlock()
}

func TestKosyncPushErrorAllowsRetry(t *testing.T) {
	isolateHome(t)
	var mu sync.Mutex
	fail := true
	count := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/syncs/progress" {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		count++
		shouldFail := fail
		mu.Unlock()
		if shouldFail {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"timestamp":1}`))
	}))
	defer srv.Close()

	m := newReaderModel(kosyncTestContent(), "kosync-retry", "Retry Book", nil, 80, 24)
	m.kosync = &kosync.Client{BaseURL: srv.URL, User: "u", Key: kosyncTestKey("pw"), HTTP: srv.Client(), Device: "colophon", DeviceID: "dev1"}
	m.kosyncDoc = "doc-hash"
	m.kosyncLastPct = -1
	m.jumpToPercent(30)

	cmd := m.pushKosync()
	if cmd == nil {
		t.Fatal("pushKosync returned no command")
	}
	updated, _ := m.Update(cmd())
	m = updated.(readerModel)
	if m.kosyncLastPct != -1 {
		t.Fatalf("kosyncLastPct after error = %d, want -1", m.kosyncLastPct)
	}

	mu.Lock()
	fail = false
	mu.Unlock()
	cmd = m.pushKosync()
	if cmd == nil {
		t.Fatal("pushKosync did not retry after a failed put")
	}
	retryMsg, ok := cmd().(kosyncPutMsg)
	if !ok || retryMsg.err != nil {
		t.Fatalf("retry put message = %+v", retryMsg)
	}
	updated, _ = m.Update(retryMsg)
	m = updated.(readerModel)
	if m.kosyncLastPct != 30 {
		t.Fatalf("kosyncLastPct after retry = %d, want 30", m.kosyncLastPct)
	}
	mu.Lock()
	if count != 2 {
		t.Fatalf("PUT count = %d, want 2", count)
	}
	mu.Unlock()
	if next := m.pushKosync(); next != nil {
		t.Fatal("pushKosync returned a command after a successful retry")
	}
}

func TestKosyncLeaveBatchesChangedProgress(t *testing.T) {
	isolateHome(t)
	var mu sync.Mutex
	var count int
	var progress kosync.Progress
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/syncs/progress" {
			http.NotFound(w, r)
			return
		}
		var p kosync.Progress
		err := json.NewDecoder(r.Body).Decode(&p)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mu.Lock()
		count++
		progress = p
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"timestamp":1}`))
	}))
	defer srv.Close()

	m := newReaderModel(kosyncTestContent(), "kosync-leave", "Leave Book", nil, 80, 24)
	m.prefs.CloudSync = false
	m.kosync = &kosync.Client{BaseURL: srv.URL, User: "u", Key: kosyncTestKey("pw"), HTTP: srv.Client(), Device: "colophon", DeviceID: "dev1"}
	m.kosyncDoc = "doc-leave"
	m.kosyncLastPct = -1
	m.jumpToPercent(40)

	updated, cmd := m.Update(runeKey("q"))
	m = updated.(readerModel)
	if cmd == nil {
		t.Fatal("leave returned no command")
	}
	if m.kosyncLastPct != 40 {
		t.Fatalf("kosyncLastPct after leave = %d, want 40", m.kosyncLastPct)
	}
	batch, ok := cmd().(tea.BatchMsg)
	if !ok {
		t.Fatal("leave command did not batch the kosync push with the leave message")
	}
	puts, lefts := 0, 0
	for _, sub := range batch {
		if sub == nil {
			continue
		}
		switch msg := sub().(type) {
		case kosyncPutMsg:
			if msg.session != m.session || msg.bookHash != m.bookHash || msg.err != nil {
				t.Fatalf("leave put message = %+v", msg)
			}
			puts++
		case readerLeftMsg:
			_ = msg
			lefts++
		}
	}
	if puts != 1 || lefts != 1 {
		t.Fatalf("leave batch = %d put messages, %d leave messages", puts, lefts)
	}
	mu.Lock()
	defer mu.Unlock()
	if count != 1 {
		t.Fatalf("PUT count = %d, want 1", count)
	}
	if progress.Document != "doc-leave" || math.Abs(progress.Percentage-0.4) > 1e-9 || progress.DeviceID != "dev1" {
		t.Fatalf("leave PUT body = %+v", progress)
	}
}

func TestKosyncDisabledAndMissingBookDoNotAttach(t *testing.T) {
	isolateHome(t)
	if err := (&config.SyncSettings{KOReaderURL: "https://sync.example.com"}).Save(); err != nil {
		t.Fatalf("save disabled sync settings: %v", err)
	}
	m := newReaderModel(kosyncTestContent(), "kosync-disabled", "Disabled", nil, 80, 24)
	m.bookPath = writeTestBook(t)
	if cmd := m.setupKosync(); cmd != nil {
		t.Fatal("disabled sync settings returned a setup command")
	}
	if m.kosync != nil || !m.kosyncTried {
		t.Fatalf("disabled setup: client %v tried %v", m.kosync != nil, m.kosyncTried)
	}

	isolateHome(t)
	missing := newReaderModel(kosyncTestContent(), "kosync-missing", "Missing", nil, 80, 24)
	if cmd := missing.setupKosync(); cmd != nil {
		t.Fatal("setup without a book path returned a command")
	}
	if missing.kosync != nil || !missing.kosyncTried {
		t.Fatalf("missing path setup: client %v tried %v", missing.kosync != nil, missing.kosyncTried)
	}

	isolateHome(t)
	saveSyncSettings(t, "https://sync.example.com", "u", kosyncTestKey("pw"), "dev1")
	bad := newReaderModel(kosyncTestContent(), "kosync-bad", "Bad", nil, 80, 24)
	bad.bookPath = filepath.Join(t.TempDir(), "does-not-exist.txt")
	cmd := bad.setupKosync()
	if cmd == nil {
		t.Fatal("setupKosync returned no command for a missing file")
	}
	updated, next := bad.Update(cmd())
	bad = updated.(readerModel)
	if next != nil || bad.kosync != nil || !bad.kosyncTried {
		t.Fatalf("missing file setup = next %v client %v tried %v", next != nil, bad.kosync != nil, bad.kosyncTried)
	}
}

func TestNewReaderSessionRecordsLocalSavedAt(t *testing.T) {
	isolateHome(t)
	if err := reader.SavePosition(&reader.Position{BookHash: "saved-at", ChapterIndex: 0, LineOffset: 1, Percent: 10}); err != nil {
		t.Fatalf("SavePosition: %v", err)
	}
	at, ok := reader.SavedAt("saved-at")
	if !ok {
		t.Fatal("SavedAt did not find the saved position")
	}
	r := newReaderSession(OpenBookMsg{Content: testContent(), BookHash: "saved-at", BookTitle: "Saved At"}, nil, 80, 24)
	if !r.localSavedAt.Equal(at) {
		t.Fatalf("localSavedAt = %v, want %v", r.localSavedAt, at)
	}

	explicit := time.Now().Add(-10 * time.Minute).UTC().Truncate(time.Second)
	r2 := newReaderSession(OpenBookMsg{Content: testContent(), BookHash: "saved-at-explicit", BookTitle: "Explicit", PositionSavedAt: explicit}, nil, 80, 24)
	if !r2.localSavedAt.Equal(explicit) {
		t.Fatalf("explicit localSavedAt = %v, want %v", r2.localSavedAt, explicit)
	}
}
