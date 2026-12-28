# Colophon for Omarchy

This directory holds the packaging notes for Omarchy users.
Colophon is a terminal ebook reader with a memory. It runs in any terminal
that supports Go programs and 256 colors.

## Install

### From the package recipe

Build the included PKGBUILD:

```sh
git clone https://github.com/aliefe04/colophon.git
cd colophon/packaging/aur
makepkg -si
```

The AUR package name is `colophon-reader-bin` once it is published. The AUR
`colophon-bin` package is an unrelated static-site generator, so do not install
that one.

### Build from source

```sh
git clone https://github.com/aliefe04/colophon.git
cd colophon
go build -o colophon ./cmd/colophon
install -Dm755 colophon "$HOME/.local/bin/colophon"
```

Make sure `$HOME/.local/bin` is in your `PATH`.

## Add Colophon to the Omarchy menu

1. Open the Omarchy menu.
2. Choose **Install > TUI**.
3. Fill in the fields:
   - Name: `colophon`
   - Command: `colophon`
   - Window style: choose any style you like.
   - Icon: choose any icon you like.
4. Submit the form.

The new entry opens the local shelf. Point it at a directory by changing the
command to `colophon ~/Books`, or open a single file with
`colophon /path/to/book.epub`.

## Terminal colors

Colophon follows the terminal palette when the theme is set to `terminal`.
Open the reader settings with `S` and set **Theme** to `terminal`.
With this setting, Colophon uses the Omarchy palette for text, highlights,
selection, and borders.

The `auto` theme also adapts to the terminal background, but it uses its own
colors. Use `terminal` when you want Colophon to match the Omarchy theme
exactly.

## Optional tools

- PDF reading needs `poppler`: `sudo pacman -S poppler`
- Word lookup with `w` needs `sdcv` and a dictionary:
  `sudo pacman -S sdcv`

## Send the package upstream

Omarchy community packages live in the `omacom/omarchy-pkgs` repository.
The submission adds two files:

```text
pkgbuilds/colophon-reader-bin/PKGBUILD
pkgbuilds/colophon-reader-bin/.omarchy/package.json
```

The directory name matches the package name. `colophon-bin` is already taken
by an unrelated AUR package, so the package must stay out of that name.

Steps:

1. Fork `omacom/omarchy-pkgs`.
2. Copy `packaging/aur/PKGBUILD` to `pkgbuilds/colophon-reader-bin/PKGBUILD`.
3. Add `pkgbuilds/colophon-reader-bin/.omarchy/package.json` using the same
   manifest format as the packages already in that folder.
4. Add the package to `release/owners.json`.
5. Open a pull request with a short description and a link to the release.
