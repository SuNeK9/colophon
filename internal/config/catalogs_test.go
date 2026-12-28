package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeCatalogsFile(t *testing.T, body string) {
	t.Helper()
	if err := os.MkdirAll(ConfigDir(), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(CatalogsPath(), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadCatalogsDefaults(t *testing.T) {
	useHome(t)
	got, err := LoadCatalogs()
	if err != nil {
		t.Fatalf("LoadCatalogs: %v", err)
	}
	want := DefaultCatalogs()
	if len(want) != 1 || want[0].Name != "Project Gutenberg" || want[0].URL != "https://www.gutenberg.org/ebooks.opds/" {
		t.Fatalf("DefaultCatalogs = %+v", want)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadCatalogs = %+v, want %+v", got, want)
	}
}

func TestSaveAndLoadCatalogsRoundTrip(t *testing.T) {
	useHome(t)

	want := []Catalog{
		{Name: "Project Gutenberg", URL: "https://www.gutenberg.org/ebooks.opds/"},
		{Name: "Standard Ebooks", URL: "https://standardebooks.org/feeds/opds"},
	}
	if err := SaveCatalogs(want); err != nil {
		t.Fatalf("SaveCatalogs: %v", err)
	}
	info, err := os.Stat(CatalogsPath())
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0600 {
		t.Fatalf("catalogs.json mode = %o, want 0600", mode)
	}
	entries, err := os.ReadDir(filepath.Dir(CatalogsPath()))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".tmp" {
			t.Fatalf("temporary file left behind: %s", e.Name())
		}
	}

	got, err := LoadCatalogs()
	if err != nil {
		t.Fatalf("LoadCatalogs: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip changed catalogs:\n got %+v\nwant %+v", got, want)
	}
}

func TestLoadCatalogsCorruptFileReportsError(t *testing.T) {
	useHome(t)
	writeCatalogsFile(t, `[{"name": `)

	got, err := LoadCatalogs()
	if err == nil {
		t.Fatal("LoadCatalogs accepted malformed JSON")
	}
	if !reflect.DeepEqual(got, DefaultCatalogs()) {
		t.Fatalf("corrupt file should fall back to defaults, got %+v", got)
	}
}

func TestLoadCatalogsInvalidEntryReportsError(t *testing.T) {
	useHome(t)
	writeCatalogsFile(t, `[{"name": "Bad", "url": "ftp://example.com"}]`)

	got, err := LoadCatalogs()
	if err == nil {
		t.Fatal("LoadCatalogs accepted an invalid catalog")
	}
	if !reflect.DeepEqual(got, DefaultCatalogs()) {
		t.Fatalf("invalid catalog file should fall back to defaults, got %+v", got)
	}
}

func TestValidateCatalog(t *testing.T) {
	cases := []struct {
		name string
		c    Catalog
		ok   bool
	}{
		{"https", Catalog{Name: "Gutenberg", URL: "https://www.gutenberg.org/ebooks.opds/"}, true},
		{"http", Catalog{Name: "Local", URL: "http://localhost:8080/opds"}, true},
		{"empty name", Catalog{Name: "", URL: "https://example.com/opds"}, false},
		{"whitespace name", Catalog{Name: " \t", URL: "https://example.com/opds"}, false},
		{"empty url", Catalog{Name: "Empty", URL: ""}, false},
		{"ftp url", Catalog{Name: "FTP", URL: "ftp://example.com/opds"}, false},
		{"no scheme", Catalog{Name: "Plain", URL: "example.com/opds"}, false},
		{"no host", Catalog{Name: "NoHost", URL: "https:///opds"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateCatalog(tc.c); (err == nil) != tc.ok {
				t.Fatalf("ValidateCatalog() error = %v, want ok=%v", err, tc.ok)
			}
		})
	}
}

func TestSaveCatalogsRejectsInvalidEntry(t *testing.T) {
	useHome(t)
	bad := []Catalog{
		{Name: "Good", URL: "https://example.com/opds"},
		{Name: "", URL: "https://example.com/opds"},
	}
	if err := SaveCatalogs(bad); err == nil {
		t.Fatal("SaveCatalogs accepted an empty name")
	}
	if _, err := os.Stat(CatalogsPath()); !os.IsNotExist(err) {
		t.Fatalf("failed save created catalogs.json: %v", err)
	}
}
