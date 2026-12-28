# Reddit posts

Post one community at a time. Do not crosspost the same text. Read each
subreddit's rules and self-promotion policy first. Use `docs/assets/demo.gif`
(or a frame from it) for `<SCREENSHOT/GIF>` where
a post expects an image. Do not add metrics, user counts, or fake quotes.

---

## r/commandline

**Title:** Colophon: a terminal ebook reader with bookmarks, highlights, and Markdown/JSON export

**Body:**

I released Colophon 0.2.0, an open-source terminal ebook reader written in Go.

It opens EPUB 2/3, TXT, Markdown, HTML, FB2, CBZ, and PDF text through
`pdftotext`. It has a local shelf, OPDS catalogs, table of contents, in-book
search with `]` and `[`, links, footnotes, and inline images.

The memory part is the reason I built it. `B` adds a bookmark, `v` starts a
selection, `h` saves a highlight, `n` adds a note, `c` changes colour, and `m`
opens the memory panel. You can export with:

```sh
colophon export --format md > quotes.md
colophon export --format json > memory.json
colophon export --readwise --token "$READWISE_TOKEN"
```

Other commands:

```sh
colophon                 # local shelf
colophon book.epub       # open a file
colophon ~/Books         # shelf at a directory
colophon -               # read from stdin
colophon title           # print the current reading title for tmux
```

Install on Linux or macOS:

```sh
curl -fsSL https://raw.githubusercontent.com/aliefe04/colophon/main/install.sh | sh
```

Limits: two-column reading turns off for books with inline photos. CBR is not
supported. PDF is text only and needs Poppler.

Repo and docs: https://github.com/aliefe04/colophon

MIT license. Feedback and bug reports are welcome.

---

## r/unixporn

**Title:** Colophon, a TUI ebook reader that follows your terminal palette

**Body:**

<SCREENSHOT/GIF>

I built Colophon, a terminal ebook reader with memory. This is a release post
for v0.2.0.

The theme option `terminal` uses the terminal palette for text, highlights,
selection, and borders. It follows Omarchy themes when the terminal palette
changes. Open settings with `S` and pick `terminal`.

Setup in the screenshots:

- Terminal: `<TERMINAL>`
- Font: `<FONT>`
- Palette: `<PALETTE>`
- Multiplexer: `<TMUX_OR_ZELLIJ>`
- Colophon theme: `terminal`

Features include EPUB, TXT, Markdown, HTML, FB2, CBZ, and PDF text, a local
shelf with covers, OPDS catalogs, search, bookmarks, highlights, notes, and a
memory panel. PocketBook Cloud and KOReader kosync progress sync are optional.

Install:

```sh
curl -fsSL https://raw.githubusercontent.com/aliefe04/colophon/main/install.sh | sh
```

Repo: https://github.com/aliefe04/colophon

It is written in Go with Bubble Tea v2 and Lip Gloss v2. MIT license.

---

## r/linux

**Title:** Colophon 0.2.0: open-source terminal ebook reader with memory, sync, and local JSON notes

**Body:**

I released Colophon 0.2.0, a terminal ebook reader for Linux and macOS. It is
written in Go and licensed under MIT.

What it does:

- Reads EPUB 2/3, TXT, Markdown, HTML, FB2, and CBZ.
- Reads PDF text through `pdftotext` when Poppler is installed.
- Keeps bookmarks, highlights, coloured notes, reading history, and stats in
  local JSON files under `~/.local/share/colophon/`.
- Exports notes as Markdown or JSON, and sends highlights to Readwise on request.
- Syncs progress with PocketBook Cloud and KOReader kosync servers. Both are
  optional.
- Browses OPDS 1.2 and 2.0 catalogs, with Project Gutenberg as the default.
- Includes a `terminal` theme that follows the terminal palette.

Install with the script:

```sh
curl -fsSL https://raw.githubusercontent.com/aliefe04/colophon/main/install.sh | sh
```

Releases also include `.deb` and `.rpm` packages, tarballs for amd64 and arm64,
and `checksums.txt`. An Arch Linux PKGBUILD and a Homebrew formula recipe are
in the repository.

Local reading needs no account and no network. Network access happens only for
OPDS catalogs, optional sync, and Readwise export.

Known limits in v0.2.0: two-column reading turns off for books with inline
photos, no CBR support, and PDF is text only.

Source: https://github.com/aliefe04/colophon

Bug reports with your distribution, terminal, and version are welcome.

---

## r/archlinux

**Title:** Colophon 0.2.0: PKGBUILD for a terminal ebook reader

**Body:**

I packaged Colophon 0.2.0 for Arch Linux as `colophon-reader-bin`. It is a
terminal ebook reader with memory.

The AUR package is not published yet. Until it is, build the PKGBUILD from the
repository:

```sh
git clone https://github.com/aliefe04/colophon.git
cd colophon/packaging/aur
makepkg -si
```

When the package reaches the AUR, its name is `colophon-reader-bin`. The AUR
`colophon` and `colophon-bin` packages belong to an unrelated static-site
generator, so the reader does not use those names.

The package installs the prebuilt `colophon` binary to `/usr/bin/colophon` and
the MIT license to `/usr/share/licenses/colophon-reader-bin/`.

Optional packages:

- `poppler` for PDF text through `pdftotext`
- `sdcv` and a dictionary for the `w` lookup key

What it does:

- Reads EPUB, TXT, Markdown, HTML, FB2, CBZ, and PDF text
- Local shelf with covers and sorting
- OPDS catalogs, table of contents, and in-book search
- Bookmarks, highlights, notes, reading history, and stats
- Export to Markdown, JSON, and Readwise
- Optional PocketBook Cloud and KOReader kosync sync
- `terminal` theme that follows your terminal palette

Config lives in `~/.config/colophon/`. Data lives in
`~/.local/share/colophon/`.

The PKGBUILD is in the repository under `packaging/aur/PKGBUILD`:
https://github.com/aliefe04/colophon

Report packaging bugs through the GitHub issue tracker.

---

## r/Omarchy

**Title:** Colophon, a terminal ebook reader that matches your Omarchy palette

**Body:**

<SCREENSHOT/GIF>

Colophon 0.2.0 is not on the AUR yet. Build the PKGBUILD from the repository:

```sh
git clone https://github.com/aliefe04/colophon.git
cd colophon/packaging/aur
makepkg -si
```

The AUR package name is `colophon-reader-bin` once it is published. It is a
terminal ebook reader with bookmarks, highlights, notes, search, and optional
sync.

Add it to the Omarchy menu:

1. Open the Omarchy menu.
2. Choose **Install > TUI**.
3. Use `colophon` as the name and `colophon` as the command.
4. Choose a window style and an icon.

To match your current Omarchy theme, open reader settings with `S` and set
**Theme** to `terminal`. Colophon then follows the terminal palette.

Optional packages: `poppler` for PDF text and `sdcv` for dictionary lookup.

A short guide is here:
https://github.com/aliefe04/colophon/blob/main/docs/omarchy.md

Source and issues: https://github.com/aliefe04/colophon

Limits in v0.2.0: two-column reading turns off for books with inline photos, no
CBR support, and PDF is text only.
