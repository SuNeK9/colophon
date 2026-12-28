# Launch checklist

Wait-free master list for shipping colophon as an open-source product. Tick an
item only when the evidence exists in the repository or a release.

## Identity and docs

- [x] Name chosen: `colophon`
- [x] Logo mark and variants (`docs/brand/`)
- [x] MIT license
- [x] README: hero demo GIF, one-line install, feature list, keybindings, comparison table
- [x] `docs/` runbook: keybindings, formats, memory, sync, Omarchy setup
- [x] `CONTRIBUTING.md` and issue templates
- [x] Real PTY capture in `docs/assets/reader-demo.ansi`
- [x] Animated GIF rendered from a real PTY stream (`docs/assets/demo.gif`)

## Release engineering

- [x] Public repository `aliefe04/colophon` with releases v0.1.0 and v0.1.1
- [x] GitHub Actions CI: gofmt, go vet, `go test -race ./...` (run passed)
- [x] GoReleaser: linux/darwin amd64+arm64 archives, checksums, .deb/.rpm packages (v0.1.0 released)
- [x] `curl -fsSL ... | sh` installer (installed v0.1.0 with checksum verification)
- [x] `go install github.com/aliefe04/colophon/cmd/colophon@latest` (verified from proxy)
- [x] Homebrew tap formula (aliefe04/homebrew-tap) and AUR `colophon-bin` PKGBUILD with release checksums
- [x] Version flag and `--help`

## Product

- [x] Reader: pagination, row scrolling, typography, inline emphasis, images
- [x] Formats: EPUB 2/3, TXT, Markdown, HTML, FB2, CBZ, optional PDF via pdftotext
- [x] Local files: `colophon book.epub`, `colophon ~/Books`, stdin pipe
- [x] Local library with covers, sorting and a metadata cache
- [x] Table of contents and in-book search
- [x] Reader memory: bookmarks, highlights, notes, stats, history
- [x] Selection, copy, quote as Markdown (OSC 52)
- [x] Export: Markdown, JSON, Readwise
- [x] PocketBook Cloud sync (login, library, progress)
- [x] KOReader kosync progress sync
- [x] OPDS 1.2/2.0 catalog browser (Gutenberg, Calibre-Web, Kavita, Komga)
- [x] Typography options: chapter page breaks, hyphenation, first-line indent, pull quotes
- [x] Terminal palette theme and Omarchy colour following
- [x] Terminal title progress and `colophon title` command
- [ ] Adaptive multi-column reading on wide terminals (roadmap, not in v0.1)
- [x] Dictionary lookup via `sdcv` when installed
- [x] Links and footnotes navigation

## Packaging and communities

- [x] AUR `colophon-bin` PKGBUILD in `packaging/aur/` (submission to AUR needs the maintainer account)
- [x] Homebrew formula in `packaging/homebrew/` and published in `aliefe04/homebrew-tap`
- [x] Omarchy package recipe (`packaging/omarchy/`) and `Install > TUI` guide
- [x] PR to `omacom/omarchy-pkgs` (`pkgbuilds/colophon-bin/` + `.omarchy/package.json`): https://github.com/omacom/omarchy-pkgs/pull/6987
- [ ] Entry on omarchyapps.com after the AUR package exists
- [ ] Nix flake or `mise` snippet
- [ ] Submit to awesome-tui and The Terminal Index
- [ ] Homebrew core application once the repository reaches 225 stars

## Launch day

- [x] X thread draft with demo hook (`docs/launch/x-thread.md`)
- [x] Show HN draft (`docs/launch/show-hn.md`)
- [x] Reddit posts for r/commandline, r/unixporn, r/linux, r/archlinux (`docs/launch/reddit.md`)
- [ ] Post on a weekday 18:00-21:00 US Eastern
- [ ] Share the demo GIF in the first post and pin the thread
- [ ] Reply to every issue filed in the first 48 hours

## After launch

- [ ] Weekly release notes in `CHANGELOG.md`
- [ ] Roadmap issue with `good first issue` labels
- [ ] Tag a `v1.0.0` when formats, memory and sync survived two weeks of use
