package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Catalog struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

func CatalogsPath() string {
	return filepath.Join(ConfigDir(), "catalogs.json")
}

func DefaultCatalogs() []Catalog {
	return []Catalog{
		{Name: "Project Gutenberg", URL: "https://www.gutenberg.org/ebooks.opds/"},
	}
}

// LoadCatalogs reads the catalog list. A missing file yields the default list
// with no error. A file that cannot be parsed or contains an invalid catalog
// yields the default list together with an error.
func LoadCatalogs() ([]Catalog, error) {
	data, err := os.ReadFile(CatalogsPath())
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultCatalogs(), nil
		}
		return DefaultCatalogs(), fmt.Errorf("read catalogs: %w", err)
	}
	var catalogs []Catalog
	if err := json.Unmarshal(data, &catalogs); err != nil {
		return DefaultCatalogs(), fmt.Errorf("parse catalogs: %w", err)
	}
	for i, c := range catalogs {
		if err := ValidateCatalog(c); err != nil {
			return DefaultCatalogs(), fmt.Errorf("invalid catalogs[%d]: %w", i, err)
		}
	}
	return catalogs, nil
}

// SaveCatalogs validates every catalog and writes catalogs.json atomically
// with mode 0600.
func SaveCatalogs(catalogs []Catalog) error {
	for i, c := range catalogs {
		if err := ValidateCatalog(c); err != nil {
			return fmt.Errorf("invalid catalogs[%d]: %w", i, err)
		}
	}
	data, err := json.MarshalIndent(catalogs, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal catalogs: %w", err)
	}
	data = append(data, '\n')
	if err := writeAtomic0600(CatalogsPath(), data); err != nil {
		return fmt.Errorf("write catalogs: %w", err)
	}
	return nil
}

func ValidateCatalog(c Catalog) error {
	if strings.TrimSpace(c.Name) == "" {
		return fmt.Errorf("name must not be empty")
	}
	if err := validateHTTPURL(c.URL); err != nil {
		return fmt.Errorf("url %w", err)
	}
	return nil
}
