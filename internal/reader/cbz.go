package reader

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	"io"
	"path"
	"sort"
	"strings"
)

const maxCBZImageBytes = 16 << 20
const maxCBZTotalBytes = 256 << 20

func parseCBZ(data []byte) (*BookContent, error) {
	if len(data) > maxBookSize {
		return nil, tooLargeError(len(data))
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("open cbz zip: %w", err)
	}

	var entries []*zip.File
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/") {
			continue
		}
		base := path.Base(f.Name)
		if strings.HasPrefix(f.Name, "__MACOSX/") || strings.HasPrefix(base, "._") {
			continue
		}
		switch strings.ToLower(path.Ext(f.Name)) {
		case ".jpg", ".jpeg", ".png", ".gif":
			entries = append(entries, f)
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		return naturalLess(entries[i].Name, entries[j].Name)
	})

	var chapters []Chapter
	var total int64
	for _, f := range entries {
		if f.UncompressedSize64 > maxCBZImageBytes {
			continue
		}
		if total+int64(f.UncompressedSize64) > maxCBZTotalBytes {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		imgData, readErr := io.ReadAll(io.LimitReader(rc, maxCBZImageBytes+1))
		closeErr := rc.Close()
		if readErr != nil || closeErr != nil || len(imgData) > maxCBZImageBytes {
			continue
		}
		if total+int64(len(imgData)) > maxCBZTotalBytes {
			continue
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(imgData))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
			continue
		}
		total += int64(len(imgData))
		chapters = append(chapters, Chapter{
			Title: "",
			Lines: []string{""},
			Kinds: []LineKind{LineBody},
			Images: []EmbeddedImage{{
				LineOffset: 0,
				Data:       imgData,
				Width:      cfg.Width,
				Height:     cfg.Height,
				Name:       f.Name,
			}},
		})
	}
	if len(chapters) == 0 {
		return nil, fmt.Errorf("cbz archive contains no usable images")
	}
	cover := chapters[0].Images[0]
	return &BookContent{
		Chapters: chapters,
		Format:   "cbz",
		Cover:    &cover,
	}, nil
}

func naturalLess(a, b string) bool {
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		ca, cb := a[i], b[j]
		if isASCIIDigit(ca) && isASCIIDigit(cb) {
			i0, j0 := i, j
			for i < len(a) && isASCIIDigit(a[i]) {
				i++
			}
			for j < len(b) && isASCIIDigit(b[j]) {
				j++
			}
			na := strings.TrimLeft(a[i0:i], "0")
			nb := strings.TrimLeft(b[j0:j], "0")
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if na != nb {
				return na < nb
			}
			continue
		}
		la, lb := lowerASCII(ca), lowerASCII(cb)
		if la != lb {
			return la < lb
		}
		i++
		j++
	}
	if i < len(a) || j < len(b) {
		return i == len(a)
	}
	return a < b
}

func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func lowerASCII(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + ('a' - 'A')
	}
	return b
}
