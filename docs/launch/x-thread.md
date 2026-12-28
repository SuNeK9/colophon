# X thread

Assets to record before posting:

- `<DEMO_GIF>`: a 10 to 20 second recording of opening a book, searching,
  highlighting a passage, adding a note, and opening the memory panel.
- `<SCREENSHOT_MEMORY>`: the memory panel with a highlight and a note.
- `<SCREENSHOT_SYNC>`: the Cloud conflict or progress view, if you want to show
  sync.

Use `docs/assets/demo.gif` for `<DEMO_GIF>`. Use a frame of the same recording
or a fresh capture for `<SCREENSHOT_MEMORY>`. Post each item as a reply to the
previous one. Attach the GIF to post 1. Replace remaining placeholders before
posting. Do not add metrics or user counts.

---

**1/8**

I built colophon, a terminal ebook reader with a memory.

It reads EPUB, TXT, Markdown, HTML, FB2, CBZ, and PDF in your terminal. It keeps
bookmarks, highlights, notes, reading history, and stats in local JSON files.

Open source, MIT, v0.2.0.

<DEMO_GIF>

---

**2/8**

I read a lot in the terminal, but my notes ended up in a second window or a
scratch file. I wanted the book, the search, and the notes in one place.

So I built a reader around a simple memory store. No account is needed for
local reading. The files stay on your machine.

---

**3/8**

What it opens:

- EPUB 2 and EPUB 3
- TXT and Markdown
- HTML and FB2
- CBZ comic archives
- PDF text through `pdftotext` when you install Poppler

The local shelf shows covers and sorts your books. OPDS 1.2 and 2.0 catalogs
work too, with Project Gutenberg as the default.

---

**4/8**

The memory is the main feature.

Press `B` to bookmark. Press `v` to select text, then `h` to highlight, `n` to
add a note, and `c` to change the colour. Press `m` to open the memory panel.
Reading stats and history sit in the same panel.

<SCREENSHOT_MEMORY>

---

**5/8**

You can take your notes with you:

- Export Markdown or JSON with `colophon export`
- Send highlights to Readwise with `colophon export --readwise`
- Sync progress with PocketBook Cloud
- Sync progress with a KOReader kosync server

Sync is optional. Local reading does not need a network connection.

---

**6/8**

It also does the small terminal things:

- Table of contents with `t`
- In-book search with `/`, then `]` and `[` for matches
- Links, footnotes, inline images, and an image viewer
- Dictionary lookup with `sdcv`
- Settings for theme, hyphenation, first-line indent, and chapter page breaks
- `terminal` theme that follows your terminal or Omarchy palette
- `colophon title` for a tmux status bar

---

**7/8**

Install on Linux or macOS, amd64 or arm64:

```sh
curl -fsSL https://raw.githubusercontent.com/aliefe04/colophon/main/install.sh | sh
```

Also available as `.deb` and `.rpm` packages, a Homebrew formula, and a `mise`
install command. An Arch Linux PKGBUILD is in the repository.

Source code: https://github.com/aliefe04/colophon

---

**8/8**

What is not in v0.2.0 yet:

- Two-column reading turns off for books with inline photos
- CBR comic archives are not supported. Convert them to CBZ
- PDF is text only and needs `pdftotext`
- Expect rough edges in an early release

Reports and small fixes are welcome:
https://github.com/aliefe04/colophon/issues
