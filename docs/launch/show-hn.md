# Show HN draft

Title: Show HN: Colophon, a terminal ebook reader with a memory

---

I built Colophon, an open-source terminal ebook reader. It opens EPUB 2 and 3,
TXT, Markdown, HTML, FB2, CBZ, and optional PDF text. It keeps bookmarks,
highlights, notes, reading history, and stats in local JSON files.

## Why

I read long books in the terminal. Most readers I tried could show text, but my
notes lived somewhere else. I wanted highlights, notes, full-text search, and a
memory panel in the same screen. I also wanted the data in plain files that I
can copy or export.

## What it does

- Local shelf with covers, sorting, and directory shelves
- Table of contents, in-book search, links, and footnotes
- Bookmarks, highlights with colours, notes, reading history, and stats
- Memory panel and Markdown, JSON, and Readwise export
- Optional PocketBook Cloud sign-in, library, and progress sync
- Optional KOReader kosync progress sync
- OPDS 1.2 and 2.0 catalogs with Project Gutenberg as the default
- Inline images where the terminal supports them, plus an image viewer
- Two-column reading on wide terminals
- Dictionary lookup with `sdcv` when it is installed
- Settings for theme, hyphenation, first-line indent, and chapter page breaks
- A `terminal` theme that follows the terminal palette, including Omarchy
- `colophon title` for tmux status bars

## How

Colophon is written in Go with Bubble Tea v2 and Lip Gloss v2. It builds with
`CGO_ENABLED=0` for Linux and macOS on amd64 and arm64. The local memory is JSON
under `~/.local/share/colophon/`. Configuration lives under `~/.config/colophon/`.

Network calls happen only for OPDS catalogs, optional PocketBook Cloud sync,
optional KOReader kosync, and Readwise export when you run it. Local reading
does not need an account.

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/aliefe04/colophon/main/install.sh | sh
```

You can also build from source:

```sh
go install github.com/aliefe04/colophon/cmd/colophon@latest
```

Release archives for Linux and macOS are on GitHub. The release also has `.deb`
and `.rpm` packages and a checksums file. An Arch Linux PKGBUILD and a Homebrew
formula recipe are in the repository.

Repository: https://github.com/aliefe04/colophon

License: MIT

## Limits

This is version 0.2.0. It is new and it will have rough edges.

- Two-column reading turns off for books with inline photos.
- CBR files are not supported. Convert CBR to CBZ.
- PDF reading is text only, needs `pdftotext` from Poppler, and does not show
  images or complex layout.
- DRM-encrypted books are not supported.
- I have tested it on my own machines and terminals. Other terminals may show
  rendering or key handling bugs.

Bug reports with the version, terminal, and steps to reproduce are useful.
Issues: https://github.com/aliefe04/colophon/issues
