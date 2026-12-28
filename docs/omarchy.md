# Colophon on Omarchy

This guide covers installation and daily use on Omarchy. Omarchy uses Arch
Linux and a tiling window manager. Colophon runs in its terminal.

## Install

Build from the included PKGBUILD:

```sh
git clone https://github.com/aliefe04/colophon.git
cd colophon/packaging/aur
makepkg -si
```

The AUR package name is `colophon-reader-bin` once it is published. The AUR
`colophon-bin` package is an unrelated static-site generator, so do not install
it.

If you prefer not to use a package, build from source:

```sh
git clone https://github.com/aliefe04/colophon.git
cd colophon
go build -o colophon ./cmd/colophon
install -Dm755 colophon "$HOME/.local/bin/colophon"
```

Check the install with `colophon --version`.

## Add Colophon to the Omarchy menu

1. Open the Omarchy menu.
2. Choose **Install > TUI**.
3. Set the name to `colophon`.
4. Set the command to `colophon`.
5. Choose a window style and an icon.
6. Submit the form.

To open a fixed folder, use `colophon ~/Books` as the command. To open one
file, pass its path.

## Match the Omarchy palette

Open the reader, press `S`, and set **Theme** to `terminal`. Colophon then
reads the terminal palette for text, highlights, selection, and borders. When
you change the Omarchy theme, Colophon follows the new palette.

## Optional tools

- PDF files need Poppler: `sudo pacman -S poppler`
- The `w` dictionary lookup needs `sdcv` and a dictionary:
  `sudo pacman -S sdcv`

## Use in tmux

`colophon title` prints the current book title and progress. Add it to a tmux
status bar:

```tmux
set -g status-interval 5
set -g status-right '#(colophon title)'
```

## Uninstall

```sh
sudo pacman -Rns colophon-reader-bin
```

Your memory files stay in `~/.local/share/colophon/`. Remove that directory
only when you want to delete your bookmarks, highlights, and notes.

For package details and the upstream Omarchy package recipe, see
[packaging/omarchy/README.md](../packaging/omarchy/README.md).
