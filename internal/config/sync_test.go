package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeSyncFile(t *testing.T, body string) {
	t.Helper()
	if err := os.MkdirAll(ConfigDir(), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(SyncPath(), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadSyncDefaults(t *testing.T) {
	useHome(t)
	got, err := LoadSync()
	if err != nil {
		t.Fatalf("LoadSync: %v", err)
	}
	if got.KOReaderURL != "https://sync.koreader.rocks" {
		t.Fatalf("KOReaderURL = %q, want default", got.KOReaderURL)
	}
	if got.KOReaderUser != "" || got.KOReaderKey != "" || got.DeviceID != "" {
		t.Fatalf("defaults should leave account fields empty: %+v", got)
	}
	if got.Enabled() {
		t.Fatal("defaults should not be enabled")
	}
}

func TestSyncSaveAndLoadRoundTrip(t *testing.T) {
	useHome(t)

	want := SyncSettings{
		KOReaderURL:  "https://sync.example.com",
		KOReaderUser: "reader",
		KOReaderKey:  "0123456789abcdef0123456789abcdef",
		DeviceID:     "device-1",
	}
	if err := want.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	info, err := os.Stat(SyncPath())
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0600 {
		t.Fatalf("sync.json mode = %o, want 0600", mode)
	}
	entries, err := os.ReadDir(filepath.Dir(SyncPath()))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".tmp" {
			t.Fatalf("temporary file left behind: %s", e.Name())
		}
	}

	got, err := LoadSync()
	if err != nil {
		t.Fatalf("LoadSync: %v", err)
	}
	if got != want {
		t.Fatalf("round trip changed settings:\n got %+v\nwant %+v", got, want)
	}
	if !got.Enabled() {
		t.Fatal("complete settings should be enabled")
	}
}

func TestLoadSyncCorruptFileReportsError(t *testing.T) {
	useHome(t)
	writeSyncFile(t, `{"koreader_url": `)

	got, err := LoadSync()
	if err == nil {
		t.Fatal("LoadSync accepted malformed JSON")
	}
	if got != defaultSyncSettings() {
		t.Fatalf("corrupt file should fall back to defaults, got %+v", got)
	}
}

func TestLoadSyncInvalidSettingsReportsError(t *testing.T) {
	useHome(t)
	writeSyncFile(t, `{"koreader_url": "ftp://example.com"}`)

	got, err := LoadSync()
	if err == nil {
		t.Fatal("LoadSync accepted an invalid URL")
	}
	if got != defaultSyncSettings() {
		t.Fatalf("invalid file should fall back to defaults, got %+v", got)
	}
}

func TestSyncValidate(t *testing.T) {
	validKey := "0123456789abcdef0123456789abcdef"
	cases := []struct {
		name string
		s    SyncSettings
		ok   bool
	}{
		{"empty settings", SyncSettings{}, true},
		{"http url", SyncSettings{KOReaderURL: "http://example.com"}, true},
		{"https url", SyncSettings{KOReaderURL: "https://sync.koreader.rocks"}, true},
		{"blank url", SyncSettings{KOReaderURL: "   "}, false},
		{"ftp url", SyncSettings{KOReaderURL: "ftp://example.com"}, false},
		{"no scheme", SyncSettings{KOReaderURL: "sync.koreader.rocks"}, false},
		{"no host", SyncSettings{KOReaderURL: "https:///sync"}, false},
		{"user and key", SyncSettings{KOReaderUser: "reader", KOReaderKey: validKey}, true},
		{"user without key", SyncSettings{KOReaderUser: "reader"}, false},
		{"key without user", SyncSettings{KOReaderKey: validKey}, false},
		{"short key", SyncSettings{KOReaderUser: "reader", KOReaderKey: validKey[:31]}, false},
		{"long key", SyncSettings{KOReaderUser: "reader", KOReaderKey: validKey + "0"}, false},
		{"uppercase key", SyncSettings{KOReaderUser: "reader", KOReaderKey: "0123456789ABCDEF0123456789abcdef"}, false},
		{"non hex key", SyncSettings{KOReaderUser: "reader", KOReaderKey: "zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.s.Validate(); (err == nil) != tc.ok {
				t.Fatalf("Validate() error = %v, want ok=%v", err, tc.ok)
			}
		})
	}
}

func TestSyncSaveRejectsInvalidSettings(t *testing.T) {
	useHome(t)
	bad := SyncSettings{KOReaderURL: "ftp://example.com"}
	if err := bad.Save(); err == nil {
		t.Fatal("Save accepted an invalid URL")
	}
	if _, err := os.Stat(SyncPath()); !os.IsNotExist(err) {
		t.Fatalf("failed save created sync.json: %v", err)
	}
}

func TestEnsureDeviceIDIsStableAndPersisted(t *testing.T) {
	useHome(t)
	s := defaultSyncSettings()

	id, err := s.EnsureDeviceID()
	if err != nil {
		t.Fatalf("EnsureDeviceID: %v", err)
	}
	if len(id) != 32 {
		t.Fatalf("device ID length = %d, want 32", len(id))
	}
	for _, r := range id {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			t.Fatalf("device ID %q is not lowercase hex", id)
		}
	}
	if s.DeviceID != id {
		t.Fatalf("EnsureDeviceID updated field to %q, returned %q", s.DeviceID, id)
	}

	again, err := s.EnsureDeviceID()
	if err != nil {
		t.Fatalf("second EnsureDeviceID: %v", err)
	}
	if again != id {
		t.Fatalf("second EnsureDeviceID = %q, want %q", again, id)
	}

	loaded, err := LoadSync()
	if err != nil {
		t.Fatalf("LoadSync: %v", err)
	}
	if loaded.DeviceID != id {
		t.Fatalf("persisted device ID = %q, want %q", loaded.DeviceID, id)
	}
	fromDisk, err := loaded.EnsureDeviceID()
	if err != nil {
		t.Fatalf("EnsureDeviceID from disk: %v", err)
	}
	if fromDisk != id {
		t.Fatalf("EnsureDeviceID from disk = %q, want %q", fromDisk, id)
	}
}
