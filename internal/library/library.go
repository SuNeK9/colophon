// Package library scans local book folders and caches book metadata and
// covers in a small JSON index.
package library

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/aliefe04/colophon/internal/config"
	"github.com/aliefe04/colophon/internal/reader"
)

const (
	indexVersion = 1
	maxFileSize  = int64(1) << 30 // 1 GiB
)

// Entry describes one book in the library.
type Entry struct {
	ID        string    `json:"id"`   // sha256 hex of file content
	Path      string    `json:"path"` // absolute path
	Title     string    `json:"title"`
	Author    string    `json:"author"`
	Format    string    `json:"format"`
	Size      int64     `json:"size"`
	ModTime   time.Time `json:"mod_time"`
	AddedAt   time.Time `json:"added_at"`
	CoverPath string    `json:"cover_path,omitempty"`
}

type persistedIndex struct {
	Version int              `json:"version"`
	Entries map[string]Entry `json:"entries"`
}

// DefaultDirs returns the existing book folders under the user's home
// directory. When none of them exist, it returns $HOME/Books.
func DefaultDirs() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	candidates := []string{
		filepath.Join(home, "Books"),
		filepath.Join(home, "Documents"),
		filepath.Join(home, "Downloads"),
	}
	var dirs []string
	for _, dir := range candidates {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			dirs = append(dirs, dir)
		}
	}
	if len(dirs) == 0 {
		return []string{filepath.Join(home, "Books")}
	}
	return dirs
}

// Scan walks the given directories and returns their supported book files,
// sorted by most recently added. Results reuse cached metadata from the
// persisted index when a file's size and modification time are unchanged.
func Scan(dirs []string) ([]Entry, error) {
	dataDir := config.DataDir()
	idx := loadIndex()
	dirty := idx.Version != indexVersion
	now := time.Now().UTC()
	seen := make(map[string]bool)
	var entries []Entry
	var candidates []scanCandidate

	collect := func(path string, info os.FileInfo) {
		abs, err := filepath.Abs(path)
		if err != nil {
			return
		}
		abs = filepath.Clean(abs)
		if seen[abs] {
			return
		}
		if !reader.IsSupported(abs) {
			return
		}
		size := info.Size()
		if size > maxFileSize {
			return
		}
		seen[abs] = true
		modTime := info.ModTime().UTC()
		if old, ok := idx.Entries[abs]; ok && old.ID != "" && old.Size == size && old.ModTime.Equal(modTime) {
			if old.Path != abs {
				old.Path = abs
				idx.Entries[abs] = old
				dirty = true
			}
			entries = append(entries, old)
			return
		}
		candidates = append(candidates, scanCandidate{abs: abs, size: size, modTime: modTime})
	}

	for _, root := range dirs {
		if root == "" {
			continue
		}
		absRoot, err := filepath.Abs(root)
		if err != nil {
			continue
		}
		absRoot = filepath.Clean(absRoot)
		info, err := os.Stat(absRoot)
		if err != nil || !info.IsDir() {
			continue
		}

		_ = filepath.WalkDir(absRoot, func(path string, d os.DirEntry, walkErr error) error {
			if walkErr != nil {
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if path == absRoot {
				return nil
			}
			if strings.HasPrefix(d.Name(), ".") {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				target, statErr := os.Stat(path)
				if statErr != nil || !target.Mode().IsRegular() {
					// Skip symlinked directories to avoid loops and dangling links.
					return nil
				}
				collect(path, target)
				return nil
			}
			if d.IsDir() {
				return nil
			}
			info, statErr := d.Info()
			if statErr != nil || !info.Mode().IsRegular() {
				return nil
			}
			collect(path, info)
			return nil
		})
	}

	results := make([]scanResult, len(candidates))
	runJob := func(i int) {
		c := candidates[i]
		content, data, err := reader.LoadFileBytes(c.abs)
		if err != nil || content == nil {
			results[i] = scanResult{remove: true}
			return
		}
		var id string
		if data == nil {
			id, err = hashFile(c.abs)
		} else {
			sum := sha256.Sum256(data)
			id = hex.EncodeToString(sum[:])
		}
		if err != nil {
			results[i] = scanResult{remove: true}
			return
		}
		title := content.Title
		if title == "" {
			title = filepath.Base(c.abs)
		}
		format := content.Format
		if format == "" {
			format = strings.TrimPrefix(strings.ToLower(filepath.Ext(c.abs)), ".")
		}
		res := scanResult{entry: Entry{
			ID:      id,
			Path:    c.abs,
			Title:   title,
			Author:  content.Author,
			Format:  format,
			Size:    c.size,
			ModTime: c.modTime,
			AddedAt: now,
		}}
		if content.Cover != nil && len(content.Cover.Data) > 0 {
			res.cover = content.Cover.Data
			res.coverExt = imageExt(content.Cover.Data)
		}
		results[i] = res
	}
	workers := runtime.GOMAXPROCS(0)
	if workers <= 1 || len(candidates) < 2 {
		for i := range candidates {
			runJob(i)
		}
	} else {
		if workers > len(candidates) {
			workers = len(candidates)
		}
		jobCh := make(chan int)
		var wg sync.WaitGroup
		wg.Add(workers)
		for w := 0; w < workers; w++ {
			go func() {
				defer wg.Done()
				for i := range jobCh {
					runJob(i)
				}
			}()
		}
		for i := range candidates {
			jobCh <- i
		}
		close(jobCh)
		wg.Wait()
	}
	for i, c := range candidates {
		res := results[i]
		if res.remove {
			if _, had := idx.Entries[c.abs]; had {
				delete(idx.Entries, c.abs)
				dirty = true
			}
			continue
		}
		entry := res.entry
		coverPath := ""
		if len(res.cover) > 0 {
			coverDir := filepath.Join(dataDir, "covers")
			if err := os.MkdirAll(coverDir, 0o755); err == nil {
				target := filepath.Join(coverDir, entry.ID+"."+res.coverExt)
				if err := os.WriteFile(target, res.cover, 0o644); err == nil {
					_ = os.Chmod(target, 0o644)
					coverPath = target
				}
			}
		}
		entry.CoverPath = coverPath
		idx.Entries[c.abs] = entry
		entries = append(entries, entry)
		dirty = true
	}

	if dirty {
		if err := writeIndex(idx); err != nil {
			return entries, err
		}
	}
	Sort(entries, "recent")
	return entries, nil
}

type scanCandidate struct {
	abs     string
	size    int64
	modTime time.Time
}

type scanResult struct {
	entry    Entry
	cover    []byte
	coverExt string
	remove   bool
}

// Sort orders entries in place. Supported keys are "recent", "title" and
// "author"; an unknown key falls back to "recent".
func Sort(entries []Entry, by string) {
	switch by {
	case "title":
		sort.SliceStable(entries, func(i, j int) bool {
			a := strings.ToLower(entries[i].Title)
			b := strings.ToLower(entries[j].Title)
			if a != b {
				return a < b
			}
			if entries[i].Title != entries[j].Title {
				return entries[i].Title < entries[j].Title
			}
			return entries[i].Path < entries[j].Path
		})
	case "author":
		sort.SliceStable(entries, func(i, j int) bool {
			if entries[i].Author != entries[j].Author {
				return entries[i].Author < entries[j].Author
			}
			if entries[i].Title != entries[j].Title {
				return entries[i].Title < entries[j].Title
			}
			return entries[i].Path < entries[j].Path
		})
	default: // "recent" and unknown values
		sort.SliceStable(entries, func(i, j int) bool {
			if !entries[i].AddedAt.Equal(entries[j].AddedAt) {
				return entries[i].AddedAt.After(entries[j].AddedAt)
			}
			if entries[i].Title != entries[j].Title {
				return entries[i].Title < entries[j].Title
			}
			return entries[i].Path < entries[j].Path
		})
	}
}

func indexPath() string {
	return filepath.Join(config.DataDir(), "library", "index.json")
}

func freshIndex() persistedIndex {
	return persistedIndex{
		Version: indexVersion,
		Entries: make(map[string]Entry),
	}
}

func loadIndex() persistedIndex {
	data, err := os.ReadFile(indexPath())
	if err != nil {
		return freshIndex()
	}
	var idx persistedIndex
	if err := json.Unmarshal(data, &idx); err != nil {
		return freshIndex()
	}
	if idx.Entries == nil {
		idx.Entries = make(map[string]Entry)
	}
	return idx
}

func writeIndex(idx persistedIndex) error {
	idx.Version = indexVersion
	if idx.Entries == nil {
		idx.Entries = make(map[string]Entry)
	}
	path := indexPath()
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	f, err := os.CreateTemp(dir, ".index-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Chmod(0o644); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func imageExt(data []byte) string {
	switch http.DetectContentType(data) {
	case "image/png":
		return "png"
	case "image/jpeg":
		return "jpg"
	case "image/gif":
		return "gif"
	}
	if _, format, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
		switch format {
		case "png":
			return "png"
		case "jpeg":
			return "jpg"
		case "gif":
			return "gif"
		}
	}
	return "img"
}
