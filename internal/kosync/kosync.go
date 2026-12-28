// Package kosync speaks the KOReader progress sync protocol.
package kosync

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	// DefaultBaseURL is the public KOReader sync server.
	DefaultBaseURL = "https://sync.koreader.rocks"
	// DefaultDevice is the device name used when the caller sets none.
	DefaultDevice = "colophon"
	acceptHeader  = "application/vnd.koreader.v1+json"
)

// Progress is one KOReader reading-progress record.
type Progress struct {
	Document   string  `json:"document"`
	Progress   string  `json:"progress"`
	Percentage float64 `json:"percentage"`
	Device     string  `json:"device"`
	DeviceID   string  `json:"device_id"`
	Timestamp  int64   `json:"timestamp,omitempty"`
}

// Client talks to one KOReader sync server as one user.
type Client struct {
	BaseURL  string
	User     string
	Key      string
	HTTP     *http.Client
	Device   string
	DeviceID string
}

// New returns a Client for baseURL and user. An empty baseURL selects
// DefaultBaseURL, and Key is the MD5 hex digest of password.
func New(baseURL, user, password string, timeout time.Duration) *Client {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{
		BaseURL:  baseURL,
		User:     user,
		Key:      md5Hex(password),
		HTTP:     &http.Client{Timeout: timeout},
		Device:   DefaultDevice,
		DeviceID: DefaultDevice,
	}
}

func md5Hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func (c *Client) baseURL() string {
	base := strings.TrimRight(c.BaseURL, "/")
	if base == "" {
		base = DefaultBaseURL
	}
	return base
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}

func (c *Client) newRequest(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL()+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Auth-User", c.User)
	req.Header.Set("X-Auth-Key", c.Key)
	req.Header.Set("Accept", acceptHeader)
	return req, nil
}

// Auth checks the credentials against GET /users/auth.
func (c *Client) Auth(ctx context.Context) error {
	req, err := c.newRequest(ctx, http.MethodGet, "/users/auth", nil)
	if err != nil {
		return fmt.Errorf("kosync: auth request: %w", err)
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("kosync: auth: %w", err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("kosync: auth: status %d", resp.StatusCode)
	}
	return nil
}

// GetProgress fetches the stored progress for document. It returns
// (nil, false, nil) when the server has no record for the document.
func (c *Client) GetProgress(ctx context.Context, document string) (*Progress, bool, error) {
	req, err := c.newRequest(ctx, http.MethodGet, "/syncs/progress/"+url.PathEscape(document), nil)
	if err != nil {
		return nil, false, fmt.Errorf("kosync: progress request: %w", err)
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, false, fmt.Errorf("kosync: get progress: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		io.Copy(io.Discard, resp.Body)
		return nil, false, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		io.Copy(io.Discard, resp.Body)
		return nil, false, fmt.Errorf("kosync: get progress: status %d", resp.StatusCode)
	}

	var p Progress
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		return nil, false, fmt.Errorf("kosync: decode progress: %w", err)
	}
	return &p, true, nil
}

// PutProgress stores p on the server. Empty Device and DeviceID fields are
// filled from the client.
func (c *Client) PutProgress(ctx context.Context, p Progress) error {
	if p.Device == "" {
		p.Device = c.Device
	}
	if p.DeviceID == "" {
		p.DeviceID = c.DeviceID
	}
	body, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("kosync: encode progress: %w", err)
	}
	req, err := c.newRequest(ctx, http.MethodPut, "/syncs/progress", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("kosync: put progress request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("kosync: put progress: %w", err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("kosync: put progress: status %d", resp.StatusCode)
	}
	return nil
}

// DocumentHash computes the KOReader partial MD5 of the file at path. It
// hashes 1024-byte samples at offset 0 and at 1024 << (2*i) for i in 0..10,
// stopping at the first offset at or beyond the end of the file.
func DocumentHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	size := info.Size()

	offsets := make([]int64, 0, 12)
	offsets = append(offsets, 0)
	for i := 0; i <= 10; i++ {
		offsets = append(offsets, int64(1024)<<(2*i))
	}

	h := md5.New()
	buf := make([]byte, 1024)
	for _, off := range offsets {
		if off >= size {
			break
		}
		n, err := f.ReadAt(buf, off)
		if n > 0 {
			h.Write(buf[:n])
		}
		if err != nil && err != io.EOF {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
