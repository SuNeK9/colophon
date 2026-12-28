package reader

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

const pdfTextTimeout = 60 * time.Second

func parsePDFBytes(data []byte) (*BookContent, error) {
	if len(data) > maxBookSize {
		return nil, tooLargeError(len(data))
	}
	f, err := os.CreateTemp("", "colophon-*.pdf")
	if err != nil {
		return nil, fmt.Errorf("write temporary pdf: %w", err)
	}
	tmpPath := f.Name()
	defer os.Remove(tmpPath)
	if _, err := f.Write(data); err != nil {
		f.Close()
		return nil, fmt.Errorf("write temporary pdf: %w", err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("write temporary pdf: %w", err)
	}
	return parsePDFPath(tmpPath)
}

func parsePDFPath(path string) (*BookContent, error) {
	bin, err := exec.LookPath("pdftotext")
	if err != nil {
		return nil, errors.New("PDF support requires pdftotext (install poppler-utils)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), pdfTextTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-enc", "UTF-8", "-layout", path, "-")
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return nil, errors.New("pdftotext timed out")
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			if msg := strings.TrimSpace(string(exitErr.Stderr)); msg != "" {
				return nil, fmt.Errorf("pdftotext: %s", msg)
			}
		}
		return nil, fmt.Errorf("pdftotext: %w", err)
	}
	return parsePDFText(string(out))
}

func parsePDFText(text string) (*BookContent, error) {
	var chapters []Chapter
	for _, page := range strings.Split(text, "\f") {
		var lines []string
		for _, raw := range strings.Split(page, "\n") {
			if line := strings.TrimSpace(raw); line != "" {
				lines = append(lines, line)
			}
		}
		if len(lines) == 0 {
			continue
		}
		chapters = append(chapters, Chapter{Title: "", Lines: lines})
	}
	if len(chapters) == 0 {
		return nil, errors.New("PDF contains no extractable text")
	}
	return &BookContent{Chapters: chapters, Format: "pdf"}, nil
}
