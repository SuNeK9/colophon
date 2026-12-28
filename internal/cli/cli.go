// Package cli implements the colophon command-line interface.
package cli

import (
	"context"
	"crypto/md5"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/aliefe04/colophon/internal/config"
	"github.com/aliefe04/colophon/internal/kosync"
	"github.com/aliefe04/colophon/internal/memory"
	"github.com/aliefe04/colophon/internal/state"
	"github.com/aliefe04/colophon/internal/tui"
)

// Dependencies holds the process resources the command-line interface uses.
type Dependencies struct {
	RunTUI  func(tui.StartOptions) error
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
	Version string
}

const usageText = `colophon - terminal ebook reader

Usage:
  colophon                     open the local library
  colophon <file>              open one book
  colophon <directory>         open a library directory
  colophon -                   read plain text from standard input
  colophon <command> [flags]   run a command

Commands:
  title     print the last reading position
  export    export bookmarks and highlights
  kosync    configure KOReader progress sync
  catalogs  manage OPDS catalogs

Examples:
  colophon
  colophon book.epub
  colophon ~/Books
  colophon -
  colophon title
  colophon export --format md
  colophon kosync --url URL --user USER --password PASS
  colophon catalogs list|add|remove
`

// Run executes the command-line interface and returns the process exit code.
func Run(args []string, deps Dependencies) int {
	if len(args) == 0 {
		if err := deps.RunTUI(tui.StartOptions{}); err != nil {
			fmt.Fprintf(deps.Stderr, "colophon: %v\n", err)
			return 1
		}
		return 0
	}

	switch args[0] {
	case "--help", "-h", "help":
		fmt.Fprint(deps.Stdout, usageText)
		return 0
	case "--version", "-v", "version":
		version := deps.Version
		if version == "" {
			version = "dev"
		}
		fmt.Fprintf(deps.Stdout, "colophon %s\n", version)
		return 0
	case "title":
		return runTitle(args[1:], deps)
	case "export":
		return runExport(args[1:], deps)
	case "kosync":
		return runKosync(args[1:], deps)
	case "catalogs":
		return runCatalogs(args[1:], deps)
	}

	if len(args) > 1 {
		fmt.Fprintln(deps.Stderr, "colophon: expected a single path or command")
		return 2
	}

	arg := args[0]
	if arg == "-" {
		data, err := io.ReadAll(deps.Stdin)
		if err != nil {
			fmt.Fprintf(deps.Stderr, "colophon: read standard input: %v\n", err)
			return 1
		}
		if err := deps.RunTUI(tui.StartOptions{OpenBytes: data}); err != nil {
			fmt.Fprintf(deps.Stderr, "colophon: %v\n", err)
			return 1
		}
		return 0
	}
	if strings.HasPrefix(arg, "-") {
		fmt.Fprintf(deps.Stderr, "colophon: unknown flag %q\n", arg)
		return 2
	}

	info, err := os.Stat(arg)
	if err != nil {
		fmt.Fprintf(deps.Stderr, "colophon: %v\n", err)
		return 1
	}
	var opts tui.StartOptions
	if info.IsDir() {
		opts.LibraryDir = arg
	} else {
		opts.OpenPath = arg
	}
	if err := deps.RunTUI(opts); err != nil {
		fmt.Fprintf(deps.Stderr, "colophon: %v\n", err)
		return 1
	}
	return 0
}

func runTitle(args []string, deps Dependencies) int {
	if len(args) > 0 {
		fmt.Fprintln(deps.Stderr, "usage: colophon title")
		return 2
	}
	last, err := state.LoadLast()
	if err != nil {
		fmt.Fprintf(deps.Stderr, "colophon: %v\n", err)
		return 1
	}
	if last.BookID == "" {
		fmt.Fprintln(deps.Stdout, "colophon")
		return 0
	}
	title := last.BookTitle
	if title == "" {
		title = last.BookID
	}
	parts := []string{title}
	if last.ChapterTitle != "" {
		parts = append(parts, last.ChapterTitle)
	}
	parts = append(parts, fmt.Sprintf("%d%%", last.Percent))
	fmt.Fprintln(deps.Stdout, strings.Join(parts, " · "))
	return 0
}

func runExport(args []string, deps Dependencies) int {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	fs.SetOutput(deps.Stderr)
	format := fs.String("format", "md", "output format: md or json")
	readwise := fs.Bool("readwise", false, "send highlights to Readwise")
	token := fs.String("token", "", "Readwise API token")
	book := fs.String("book", "", "book ID")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(deps.Stderr, "usage: colophon export [--format md|json] [--readwise] [--token TOKEN] [--book id]")
		return 2
	}
	if *format != "md" && *format != "json" {
		fmt.Fprintf(deps.Stderr, "colophon: unknown export format %q\n", *format)
		return 2
	}

	last, err := state.LoadLast()
	if err != nil {
		fmt.Fprintf(deps.Stderr, "colophon: %v\n", err)
		return 1
	}
	bookID := last.BookID
	title := last.BookTitle
	author := last.Author
	if *book != "" {
		if *book != last.BookID {
			title = *book
			author = ""
		}
		bookID = *book
	}
	store, err := memory.Load(bookID)
	if err != nil {
		fmt.Fprintf(deps.Stderr, "colophon: %v\n", err)
		return 1
	}

	if *readwise {
		tok := *token
		if tok == "" {
			tok = os.Getenv("READWISE_TOKEN")
		}
		if tok == "" {
			fmt.Fprintln(deps.Stderr, "colophon: Readwise token is required (use --token or READWISE_TOKEN)")
			return 1
		}
		if len(store.Highlights) == 0 {
			fmt.Fprintln(deps.Stderr, "No highlights to export")
			return 0
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := memory.SendReadwise(ctx, nil, "", tok, title, author, store.Highlights); err != nil {
			fmt.Fprintf(deps.Stderr, "colophon: %v\n", err)
			return 1
		}
		fmt.Fprintf(deps.Stdout, "Exported %d highlights to Readwise\n", len(store.Highlights))
		return 0
	}

	switch *format {
	case "md":
		out := store.ExportMarkdown(title, author)
		if !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		fmt.Fprint(deps.Stdout, out)
	case "json":
		data, err := store.ExportJSON(title, author)
		if err != nil {
			fmt.Fprintf(deps.Stderr, "colophon: %v\n", err)
			return 1
		}
		fmt.Fprintf(deps.Stdout, "%s\n", data)
	}
	return 0
}

func runKosync(args []string, deps Dependencies) int {
	fs := flag.NewFlagSet("kosync", flag.ContinueOnError)
	fs.SetOutput(deps.Stderr)
	urlFlag := fs.String("url", "", "KOReader sync server URL")
	user := fs.String("user", "", "KOReader sync user")
	password := fs.String("password", "", "KOReader sync password")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(deps.Stderr, "usage: colophon kosync --url URL --user USER --password PASS")
		return 2
	}
	if *user == "" || *password == "" {
		fmt.Fprintln(deps.Stderr, "colophon: --user and --password are required")
		return 2
	}

	settings, err := config.LoadSync()
	if err != nil {
		fmt.Fprintf(deps.Stderr, "colophon: %v\n", err)
		return 1
	}
	if *urlFlag != "" {
		settings.KOReaderURL = *urlFlag
	}
	settings.KOReaderUser = *user
	sum := md5.Sum([]byte(*password))
	settings.KOReaderKey = fmt.Sprintf("%x", sum)
	if _, err := settings.EnsureDeviceID(); err != nil {
		fmt.Fprintf(deps.Stderr, "colophon: %v\n", err)
		return 1
	}
	if err := settings.Save(); err != nil {
		fmt.Fprintf(deps.Stderr, "colophon: %v\n", err)
		return 1
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client := kosync.New(settings.KOReaderURL, settings.KOReaderUser, *password, 10*time.Second)
	if err := client.Auth(ctx); err != nil {
		fmt.Fprintf(deps.Stderr, "saved, but connection failed: %v\n", err)
		return 0
	}
	fmt.Fprintln(deps.Stdout, "KOReader sync configured")
	return 0
}

func runCatalogs(args []string, deps Dependencies) int {
	if len(args) == 0 {
		fmt.Fprintln(deps.Stderr, "usage: colophon catalogs list|add|remove")
		return 2
	}
	switch args[0] {
	case "list":
		if len(args) > 1 {
			fmt.Fprintln(deps.Stderr, "usage: colophon catalogs list")
			return 2
		}
		catalogs, err := config.LoadCatalogs()
		if err != nil {
			fmt.Fprintf(deps.Stderr, "colophon: %v\n", err)
			return 1
		}
		for _, catalog := range catalogs {
			fmt.Fprintf(deps.Stdout, "%s\t%s\n", catalog.Name, catalog.URL)
		}
		return 0
	case "add":
		if len(args) != 3 {
			fmt.Fprintln(deps.Stderr, "usage: colophon catalogs add NAME URL")
			return 2
		}
		catalog := config.Catalog{Name: args[1], URL: args[2]}
		if err := config.ValidateCatalog(catalog); err != nil {
			fmt.Fprintf(deps.Stderr, "colophon: %v\n", err)
			return 1
		}
		catalogs, err := config.LoadCatalogs()
		if err != nil {
			fmt.Fprintf(deps.Stderr, "colophon: %v\n", err)
			return 1
		}
		for _, existing := range catalogs {
			if existing.Name == catalog.Name {
				fmt.Fprintf(deps.Stderr, "colophon: catalog name already exists: %s\n", catalog.Name)
				return 1
			}
			if existing.URL == catalog.URL {
				fmt.Fprintf(deps.Stderr, "colophon: catalog URL already exists: %s\n", catalog.URL)
				return 1
			}
		}
		catalogs = append(catalogs, catalog)
		if err := config.SaveCatalogs(catalogs); err != nil {
			fmt.Fprintf(deps.Stderr, "colophon: %v\n", err)
			return 1
		}
		fmt.Fprintf(deps.Stdout, "Added %s\n", catalog.Name)
		return 0
	case "remove":
		if len(args) != 2 {
			fmt.Fprintln(deps.Stderr, "usage: colophon catalogs remove URL")
			return 2
		}
		url := args[1]
		catalogs, err := config.LoadCatalogs()
		if err != nil {
			fmt.Fprintf(deps.Stderr, "colophon: %v\n", err)
			return 1
		}
		index := -1
		for i, catalog := range catalogs {
			if catalog.URL == url {
				index = i
				break
			}
		}
		if index < 0 {
			fmt.Fprintf(deps.Stderr, "colophon: catalog not found: %s\n", url)
			return 1
		}
		catalogs = append(catalogs[:index], catalogs[index+1:]...)
		if err := config.SaveCatalogs(catalogs); err != nil {
			fmt.Fprintf(deps.Stderr, "colophon: %v\n", err)
			return 1
		}
		fmt.Fprintf(deps.Stdout, "Removed %s\n", url)
		return 0
	default:
		fmt.Fprintf(deps.Stderr, "colophon: unknown catalogs subcommand %q\n", args[0])
		return 2
	}
}
