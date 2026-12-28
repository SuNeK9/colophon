# Launch posts

colophon v0.2.0.

## X

Attach `docs/assets/demo.gif`. Two posts: main and one optional reply.

**Post**

```text
colophon 0.2.0 is out!

A terminal ebook reader with a memory. EPUB, Markdown, HTML, FB2, CBZ, TXT, PDF text via pdftotext. Highlights, notes and bookmarks in plain JSON. Two columns on wide terminals. Still rough in spots.

https://github.com/aliefe04/colophon
```

**Reply (optional)**

```text
OPDS catalogs, PocketBook Cloud and KOReader kosync if you want them.

curl -fsSL https://raw.githubusercontent.com/aliefe04/colophon/main/install.sh | sh
brew install aliefe04/tap/colophon
go install github.com/aliefe04/colophon/cmd/colophon@latest

Open to contributions.
```

## r/commandline

**Title:** colophon 0.2.0: a terminal ebook reader with plain JSON notes

**Body:**

I read a lot of EPUBs over SSH and wanted my notes in files I can grep, not in another account.

colophon is a terminal reader written in Go. It opens EPUB 2/3, Markdown, HTML, FB2, CBZ, TXT, and PDF text via pdftotext. Highlights, bookmarks, and notes stay in plain JSON under `~/.local/share/colophon/`. There is a memory panel, in-book search, and a table of contents.

The shelf works offline. OPDS catalogs (Project Gutenberg by default), PocketBook Cloud, and KOReader kosync are optional. Two columns appear on wide terminals.

Two columns turn off for books with inline photos, CBR is not supported, PDF is text only, and DRM books do not open. New release, so expect rough edges.

```sh
curl -fsSL https://raw.githubusercontent.com/aliefe04/colophon/main/install.sh | sh
```

Open to contributions.

Repo: https://github.com/aliefe04/colophon (MIT)

## r/unixporn

**Title:** [OC] colophon - terminal ebook reader

**Body:**

colophon is a terminal ebook reader with a memory, written in Go with Bubble Tea. It reads EPUB, Markdown, HTML, FB2, CBZ, TXT, and PDF text, keeps highlights and notes in JSON, and uses two columns on wide terminals.

The attached GIF shows six rendered frames from a real terminal output stream: the local shelf, chapter typography, in-book search, a saved highlight, the memory panel, and the table of contents.

- tmux: `colophon title` prints the reading position
- Theme: `terminal` follows the terminal palette
- Source: https://github.com/aliefe04/colophon (MIT)

```sh
curl -fsSL https://raw.githubusercontent.com/aliefe04/colophon/main/install.sh | sh
```

Open to contributions.

## r/linux

**Title:** colophon: terminal ebook reader with OPDS, kosync and plain JSON notes

**Body:**

colophon is a terminal ebook reader for Linux and macOS, written in Go. Release archives and `.deb`/`.rpm` packages are on GitHub for amd64 and arm64.

It reads EPUB 2/3, Markdown, HTML, FB2, CBZ, TXT, and PDF text via pdftotext. Bookmarks, highlights, and notes are plain JSON. Reading position can sync with PocketBook Cloud or KOReader kosync. OPDS catalogs are built in, and local reading needs no account or network.

Two columns appear on wide terminals, but turn off for books with inline photos. CBR is not supported yet. PDF is text only.

```sh
curl -fsSL https://raw.githubusercontent.com/aliefe04/colophon/main/install.sh | sh
```

Open to contributions.

Releases: https://github.com/aliefe04/colophon/releases/tag/v0.2.0

Repo: https://github.com/aliefe04/colophon

## r/archlinux

**Title:** colophon-reader-bin: PKGBUILD for a terminal ebook reader (not on AUR yet)

**Body:**

colophon 0.2.0 is a terminal ebook reader written in Go. Bookmarks, highlights, and notes are plain JSON. OPDS catalogs work out of the box, with optional PocketBook Cloud and KOReader kosync.

It is not on the AUR yet. Build the PKGBUILD from the repo:

```sh
git clone https://github.com/aliefe04/colophon.git
cd colophon/packaging/aur
makepkg -si
```

The package is `colophon-reader-bin`, and the AUR package will use that name once published. Existing AUR packages `colophon` and `colophon-bin` are an unrelated static-site generator. This PKGBUILD does not provide or conflict with them.

The binary is static, with x86_64 and aarch64 sources. `pdftotext` from poppler is needed for PDF text, and `sdcv` for dictionary lookup. The license installs to `/usr/share/licenses/colophon-reader-bin/`.

Issues and contributions: https://github.com/aliefe04/colophon/issues

## r/Omarchy

**Title:** colophon: terminal ebook reader with a memory

**Body:**

colophon is a terminal ebook reader that fits the Omarchy setup. The `terminal` theme follows the palette, and `colophon title` feeds the tmux status bar.

It reads EPUB, Markdown, HTML, FB2, CBZ, TXT, and PDF text. Highlights, bookmarks, and notes stay in plain JSON. OPDS, PocketBook Cloud, and KOReader kosync are optional.

Not on the AUR yet. Build the PKGBUILD:

```sh
git clone https://github.com/aliefe04/colophon.git
cd colophon/packaging/aur
makepkg -si
```

Then add it in the Omarchy menu under Install > TUI: name `colophon`, command `colophon`.

Open to contributions.

Guide: https://github.com/aliefe04/colophon/blob/main/docs/omarchy.md

## Show HN

**Title:** Show HN: colophon - terminal ebook reader with a memory

**Body:**

colophon is a terminal ebook reader written in Go. I built it to read EPUBs over SSH and keep my highlights and notes in files I control.

It reads EPUB 2/3, TXT, Markdown, HTML, FB2, CBZ, and PDF text via pdftotext. Highlights, bookmarks, and notes are plain JSON in `~/.local/share/colophon/`. The local shelf works offline. OPDS catalogs, PocketBook Cloud, and KOReader kosync are optional. Two columns appear on wide terminals.

Install:

```sh
curl -fsSL https://raw.githubusercontent.com/aliefe04/colophon/main/install.sh | sh
```

Also `brew install aliefe04/tap/colophon` and `go install github.com/aliefe04/colophon/cmd/colophon@latest`.

Limits: two columns turn off for books with inline photos, CBR is not supported, PDF is text only, DRM books will not open. New release, so rough edges.

Open to contributions.

https://github.com/aliefe04/colophon (MIT)

## Mastodon / Bluesky

```text
colophon 0.2.0: a terminal ebook reader with a memory. EPUB, Markdown, HTML, FB2, CBZ, TXT, PDF text. Highlights, notes and bookmarks stay in plain JSON. Two columns on wide terminals. No account.
https://github.com/aliefe04/colophon
```
