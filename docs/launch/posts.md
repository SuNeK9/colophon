# Launch posts (can1357 + 0xSero tone)

Tone reference: @_can1357 (Can Bölük) and @0xSero, analyzed via fxtwitter. Facts: colophon v0.2.0.

Stacked by platform. Replace the placeholders before posting: `<DEMO_GIF>`, `<SCREENSHOT_MEMORY>`, `<SCREENSHOT_SYNC>`, `<SCREENSHOT/GIF>`, `<TERMINAL>`, `<FONT>`, `<PALETTE>`, `<TMUX_OR_ZELLIJ>`.

X posts are 280 characters or fewer. URLs count as 23 characters on X.

---

## X

**Post 1 (opener)**

colophon v0.2.0

terminal ebook reader with a memory. go, bubble tea v2, lip gloss v2.

epub 2/3, txt, md, html, fb2, cbz, pdf text via pdftotext. local shelf, no account, no network.

<DEMO_GIF>

https://github.com/aliefe04/colophon

---

**Post 2 (1/)**

1/

so why another reader?

book, search and notes in one window. no login, no sync server, no account. you own the data.

memory is plain json in ~/.local/share/colophon/. grep it, back it up.

shelf has covers, sorting, metadata cache.

---

**Post 3 (2/)**

2/

sources: 1 local, 2 pocketbook cloud, 3 opds, tab cycles.

opds 1.2 and 2.0 browser, project gutenberg as default catalog. calibre-web, kavita, komga also work. add or remove catalogs in the ui.

---

**Post 4 (3/)**

3/

keys: t toc, / search, ]/[ match, enter links/footnotes.

memory: B bookmark, v select, h highlight, n note, c colour, m panel.

<SCREENSHOT_MEMORY>

colophon export --format md
colophon export --format json
colophon export --readwise --token "$READWISE_TOKEN"

---

**Post 5 (4/)**

4/

it is a tui built with bubble tea v2 and lip gloss v2. two-column layout on wide terminals. inline images through kitty, iterm2, sixel or half-blocks.

terminal theme follows your palette. w runs sdcv if installed. colophon title feeds your tmux status bar.

---

**Post 6 (5/)**

5/

<SCREENSHOT_SYNC>

optional cloud sync: pocketbook cloud login, library and reading position. kosync for koreader progress.

skip both and it stays local, no account, no network.

---

**Post 7 (6/)**

6/

install:
curl -fsSL https://raw.githubusercontent.com/aliefe04/colophon/main/install.sh | sh
brew install aliefe04/tap/colophon
go install github.com/aliefe04/colophon/cmd/colophon@latest
mise use -g go:github.com/aliefe04/colophon/cmd/colophon@latest

---

**Post 8 (7/)**

7/

releases: linux and macos, amd64 and arm64, cgo disabled, .deb and .rpm plus checksums.

arch pkgbuild in packaging/aur/PKGBUILD, package name colophon-reader-bin. not on the aur yet.

aur colophon and colophon-bin belong to an unrelated static site generator.

---

**Post 9 (8/)**

8/

honest limits. two-column turns off when a book has inline photos. cbr unsupported, convert to cbz. pdf is text only, needs pdftotext. drm books won't open.

v0.2.0 has rough edges. tested on my own machines and terminals.

https://github.com/aliefe04/colophon

---

## r/commandline

**Title:** colophon v0.2.0: a terminal ebook reader with a memory

**Body:**

colophon 0.2.0 is out. Go, MIT, Bubble Tea v2 and Lip Gloss v2.

Terminal ebook reader that keeps what you mark.

Formats: EPUB 2 and 3, TXT, Markdown, HTML, FB2, CBZ. PDF text through `pdftotext`.

Opens local shelves, folders, single files, stdin.

Keys:

- `B` bookmark
- `v` selection
- `h` highlight
- `n` note
- `c` colour
- `m` memory panel

Memory is plain JSON under `~/.local/share/colophon/`. Config under `~/.config/colophon/`.

Export:

```sh
colophon export --format md > quotes.md
colophon export --format json > memory.json
colophon export --readwise --token "$READWISE_TOKEN"
```

Also in the reader: search on `/` with `]` and `[` to step matches, table of contents on `t`, links and footnotes through the enter picker, dictionary lookup with `sdcv` on `w`, and `colophon title` for tmux.

Install:

```sh
curl -fsSL https://raw.githubusercontent.com/aliefe04/colophon/main/install.sh | sh
```

Limits in 0.2.0: two-column reading turns off for books with inline photos. CBR is not supported, convert to CBZ. PDF is text only and needs `pdftotext`. DRM books do not open. There are still some rough edges to fix.

Source and issues:
https://github.com/aliefe04/colophon

---

## r/unixporn

**Title:** colophon v0.2.0: a TUI ebook reader that follows your terminal palette

**Body:**

<SCREENSHOT/GIF>

colophon 0.2.0 is a terminal ebook reader with a memory. Go, Bubble Tea v2 and Lip Gloss v2. MIT.

The `terminal` theme takes text, selection, highlights and borders from the terminal palette. On Omarchy it follows the palette when the theme changes. Open settings with `S` and pick `terminal`.

Setup:

- Terminal: `<TERMINAL>`
- Font: `<FONT>`
- Palette: `<PALETTE>`
- Multiplexer: `<TMUX_OR_ZELLIJ>`
- Reader theme: `terminal`

Reads EPUB 2/3, TXT, Markdown, HTML, FB2, CBZ, and PDF text through `pdftotext`. Local shelf with covers and sorting, OPDS 1.2 and 2.0 catalogs with Project Gutenberg as the default. Bookmarks, selection, highlights, notes, reading history and stats live in plain JSON under `~/.local/share/colophon/`.

Optional sync with PocketBook Cloud and KOReader kosync. Optional dictionary lookup through `sdcv` on `w`.

Install:

```sh
curl -fsSL https://raw.githubusercontent.com/aliefe04/colophon/main/install.sh | sh
```

Repo:
https://github.com/aliefe04/colophon

Limits in 0.2.0: two-column reading turns off for books with inline photos. No CBR, convert to CBZ. PDF is text only. DRM books do not open. Tested on my own machines and terminals, so some rough edges remain.

---

## r/linux

**Title:** colophon v0.2.0: terminal ebook reader with local JSON memory and optional sync

**Body:**

colophon 0.2.0 is a terminal ebook reader for Linux and macOS. Go, MIT. Builds with CGO_ENABLED=0 for amd64 and arm64.

What it does:

- reads EPUB 2/3, TXT, Markdown, HTML, FB2, CBZ
- PDF text through `pdftotext` when Poppler is installed
- bookmarks, highlights, notes, reading history and stats in plain JSON under `~/.local/share/colophon/`
- exports to Markdown, JSON, and Readwise
- OPDS 1.2 and 2.0 browser, Project Gutenberg default, Calibre-Web, Kavita, Komga
- optional PocketBook Cloud and KOReader kosync progress sync
- `terminal` theme that follows the terminal palette

Local reading needs no account and no network. Network access happens only for catalogs, optional sync, and Readwise export.

Install:

```sh
curl -fsSL https://raw.githubusercontent.com/aliefe04/colophon/main/install.sh | sh
```

Releases include `.deb` and `.rpm` packages with checksums, plus tarballs. Also available through `go install github.com/aliefe04/colophon/cmd/colophon@latest`.

Limits in 0.2.0: two-column reading turns off for books with inline photos. CBR is not supported, convert to CBZ. PDF is text only. DRM books do not open. New release, so expect some rough edges.

Source:
https://github.com/aliefe04/colophon

---

## r/archlinux

**Title:** colophon v0.2.0: PKGBUILD for a terminal ebook reader

**Body:**

colophon 0.2.0 is a terminal ebook reader with a memory. Go, MIT.

Package name: `colophon-reader-bin`. It is not on the AUR yet. Build the PKGBUILD from the repository:

```sh
git clone https://github.com/aliefe04/colophon.git
cd colophon/packaging/aur
makepkg -si
```

When it reaches the AUR, the package name will be `colophon-reader-bin`. Do not use AUR `colophon` or `colophon-bin` for this reader. Those belong to an unrelated static-site generator.

The package installs the prebuilt `colophon` binary to `/usr/bin/colophon` and the MIT license to `/usr/share/licenses/colophon-reader-bin/`.

Optional packages:

- `poppler` for PDF text through `pdftotext`
- `sdcv` with a dictionary for lookup on `w`

Reads EPUB 2/3, TXT, Markdown, HTML, FB2, CBZ. Local shelf with covers and sorting, OPDS catalogs, table of contents, in-book search. Bookmarks, highlights, notes, reading history and stats. Export to Markdown, JSON, Readwise. Optional PocketBook Cloud and KOReader kosync sync. `terminal` theme that follows the terminal palette.

Config in `~/.config/colophon/`. Data in `~/.local/share/colophon/`.

Limits in 0.2.0: two-column reading turns off for books with inline photos. No CBR, convert to CBZ. PDF is text only. DRM books do not open.

PKGBUILD lives at `packaging/aur/PKGBUILD` in the repository:
https://github.com/aliefe04/colophon

Report packaging bugs on the issue tracker:
https://github.com/aliefe04/colophon/issues

---

## r/Omarchy

**Title:** colophon v0.2.0: a terminal ebook reader that matches your Omarchy palette

**Body:**

<SCREENSHOT/GIF>

colophon 0.2.0 is a terminal ebook reader with a memory. Go, MIT. Not on the AUR yet. Build the PKGBUILD from the repository:

```sh
git clone https://github.com/aliefe04/colophon.git
cd colophon/packaging/aur
makepkg -si
```

AUR name will be `colophon-reader-bin` once published. AUR `colophon` and `colophon-bin` belong to an unrelated static-site generator.

Add it to the Omarchy menu:

1. Open the Omarchy menu.
2. Choose `Install > TUI`.
3. Use `colophon` as the name and `colophon` as the command.
4. Pick a window style and an icon.

Theme: open settings with `S`, set Theme to `terminal`. Text, selection, highlights and borders follow the terminal palette, and follow Omarchy themes when the palette changes.

Optional packages: `poppler` for PDF text, `sdcv` for dictionary lookup on `w`.

Reads EPUB 2/3, TXT, Markdown, HTML, FB2, CBZ, and PDF text. Local shelf with covers, OPDS catalogs, table of contents, search, bookmarks, highlights, notes, reading stats. Optional PocketBook Cloud and KOReader kosync sync. Memory is plain JSON in `~/.local/share/colophon/`.

Guide:
https://github.com/aliefe04/colophon/blob/main/docs/omarchy.md

Source and issues:
https://github.com/aliefe04/colophon

Limits in v0.2.0: two-column reading turns off for books with inline photos. No CBR, convert to CBZ. PDF is text only and needs `pdftotext`. DRM books do not open. New release, still some rough edges.

---

## Show HN

**Title:** Show HN: colophon - terminal ebook reader with a memory

**Body:**

colophon is a terminal ebook reader with a memory.

Local reading needs no account and no network.

Formats:

- EPUB 2 and 3
- TXT, Markdown, HTML, FB2
- CBZ comic archives
- Optional PDF text through pdftotext (Poppler)

Reading:

- Pagination and row scrolling
- Table of contents (t)
- In-book search (/ to search, ] and [ to step matches)
- Links and footnotes (enter opens the link picker)
- Inline images and an image viewer through Kitty/iTerm2/Sixel/half-block
- Two-column reading on wide terminals
- Optional hyphenation
- First-line indent
- Chapter page breaks
- Pull quotes
- Justified text
- Dictionary lookup via sdcv (w key when installed)
- terminal theme that follows the terminal/Omarchy palette
- colophon title for the tmux status bar

Memory:

- Bookmarks (B) and selection (v)
- Highlights (h), notes (n), colour change (c)
- Memory panel (m), reading history, reading stats, time left in chapter
- Data is plain JSON under ~/.local/share/colophon/
- Config under ~/.config/colophon/
- Export with colophon export --format md or json
- Readwise export with colophon export --readwise --token "$READWISE_TOKEN"

Sync and catalogs:

- Optional PocketBook Cloud login, library and reading position
- Optional KOReader kosync progress
- OPDS 1.2 and 2.0 browser, Project Gutenberg by default
- Also Calibre-Web, Kavita, Komga
- Add and remove catalogs in the UI
- Sources are tabs: 1 Local, 2 PocketBook Cloud, 3 OPDS. tab cycles

Shelf:

- colophon opens the local shelf
- colophon ~/Books opens a folder shelf
- colophon book.epub opens one file
- colophon - reads stdin
- Covers, sorting, metadata cache

Install:

```
curl -fsSL https://raw.githubusercontent.com/aliefe04/colophon/main/install.sh | sh
```

Other installs:

- go install github.com/aliefe04/colophon/cmd/colophon@latest
- brew install aliefe04/tap/colophon
- mise use -g go:github.com/aliefe04/colophon/cmd/colophon@latest
- Releases include .deb and .rpm packages and checksums

Arch: the PKGBUILD is in packaging/aur/PKGBUILD. The AUR package name is colophon-reader-bin once published. The existing AUR colophon and colophon-bin packages belong to an unrelated static-site generator.

Honest limits in v0.2.0:

- Two-column reading turns off for books with inline photos
- CBR is not supported, convert to CBZ
- PDF is text only and needs pdftotext (Poppler)
- DRM-encrypted books are not supported
- New release with rough edges, tested on my own machines and terminals

Repo: https://github.com/aliefe04/colophon (MIT license)
Issues: https://github.com/aliefe04/colophon/issues

Built in Go with Bubble Tea v2 and Lip Gloss v2. Builds with CGO_ENABLED=0 for Linux and macOS, amd64 and arm64.

---

## Mastodon / Bluesky

colophon v0.2.0: a terminal ebook reader with a memory. EPUB, CBZ, Markdown and more. Bookmarks, highlights and notes are plain JSON. Optional PocketBook Cloud/KOReader sync, OPDS catalogs.

curl -fsSL https://raw.githubusercontent.com/aliefe04/colophon/main/install.sh | sh
