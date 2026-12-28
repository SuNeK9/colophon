package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const defaultKOReaderURL = "https://sync.koreader.rocks"

// SyncSettings are the KOReader sync server settings. They live in their own
// file so a sync change never touches preferences or login state.
type SyncSettings struct {
	KOReaderURL  string `json:"koreader_url,omitempty"`
	KOReaderUser string `json:"koreader_user,omitempty"`
	KOReaderKey  string `json:"koreader_key,omitempty"` // lowercase hex md5 of the KOReader password
	DeviceID     string `json:"device_id,omitempty"`
}

func defaultSyncSettings() SyncSettings {
	return SyncSettings{KOReaderURL: defaultKOReaderURL}
}

func SyncPath() string {
	return filepath.Join(ConfigDir(), "sync.json")
}

// LoadSync reads the sync settings file. A missing file yields defaults with
// no error. A file that cannot be read, parsed, or validated yields defaults
// together with an error.
func LoadSync() (SyncSettings, error) {
	settings := defaultSyncSettings()
	data, err := os.ReadFile(SyncPath())
	if err != nil {
		if os.IsNotExist(err) {
			return settings, nil
		}
		return defaultSyncSettings(), fmt.Errorf("read sync settings: %w", err)
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return defaultSyncSettings(), fmt.Errorf("parse sync settings: %w", err)
	}
	if err := settings.Validate(); err != nil {
		return defaultSyncSettings(), fmt.Errorf("invalid sync settings: %w", err)
	}
	return settings, nil
}

// Save validates s and writes sync.json atomically with mode 0600.
func (s *SyncSettings) Save() error {
	if err := s.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal sync settings: %w", err)
	}
	data = append(data, '\n')
	if err := writeAtomic0600(SyncPath(), data); err != nil {
		return fmt.Errorf("write sync settings: %w", err)
	}
	return nil
}

// Validate reports the first sync setting that is malformed.
func (s SyncSettings) Validate() error {
	if s.KOReaderURL != "" {
		if err := validateHTTPURL(s.KOReaderURL); err != nil {
			return fmt.Errorf("koreader_url: %w", err)
		}
	}
	if s.KOReaderKey != "" {
		if len(s.KOReaderKey) != 32 {
			return fmt.Errorf("koreader_key must be 32 lowercase hex characters")
		}
		for i := range len(s.KOReaderKey) {
			c := s.KOReaderKey[i]
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
				return fmt.Errorf("koreader_key must be 32 lowercase hex characters")
			}
		}
	}
	if s.KOReaderUser != "" && s.KOReaderKey == "" {
		return fmt.Errorf("koreader_user requires koreader_key")
	}
	if s.KOReaderKey != "" && s.KOReaderUser == "" {
		return fmt.Errorf("koreader_key requires koreader_user")
	}
	return nil
}

// Enabled reports whether the settings hold a complete sync account.
func (s SyncSettings) Enabled() bool {
	return s.KOReaderURL != "" && s.KOReaderUser != "" && s.KOReaderKey != ""
}

// EnsureDeviceID returns the stored device ID, generating and saving a random
// 16-byte hex ID when none is stored yet.
func (s *SyncSettings) EnsureDeviceID() (string, error) {
	if s.DeviceID != "" {
		return s.DeviceID, nil
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate device id: %w", err)
	}
	id := hex.EncodeToString(buf)
	s.DeviceID = id
	if err := s.Save(); err != nil {
		s.DeviceID = ""
		return "", err
	}
	return id, nil
}

// writeAtomic0600 writes data to a temporary file next to path, then renames
// it over path. A failed write leaves the previous file intact.
func writeAtomic0600(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	committed = true
	return nil
}

func validateHTTPURL(raw string) error {
	if strings.TrimSpace(raw) != raw || raw == "" {
		return fmt.Errorf("must be an http or https URL with a host")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("must be an http or https URL with a host")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("must use http or https")
	}
	if u.Host == "" {
		return fmt.Errorf("must include a host")
	}
	return nil
}
