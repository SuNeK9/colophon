# Keybindings

This page lists the keys for each screen. The footer on every screen shows the
keys that apply to the current state.

Keys are case-sensitive. `space` means the space bar. `↑` and `↓` mean the
arrow keys.

The reader navigation keys are configurable. Open Settings with `S` and edit
**Next page**, **Previous page**, **Line down**, and **Line up**.

## Source tabs

The shelf, PocketBook Cloud library, OPDS screen and sign-in screen show the
source tabs at the top. The active tab is bracketed.

| Key | Action |
|-----|--------|
| `1` | Go to the local shelf |
| `2` | Go to the PocketBook Cloud library, or sign in |
| `3` | Go to OPDS catalogs |
| `tab` | Go to the next source |

## Local shelf and library

| Key | Action |
|-----|--------|
| `j` / `↓` | Move down |
| `k` / `↑` | Move up |
| `enter` | Open the selected book or entry |
| `r` | Rescan the local library or refresh the current list |
| `/` | Filter the shelf by title or author |
| `backspace` | Delete the last character of the filter |
| `esc` | Clear the filter, go back, or quit |
| `S` | Open settings |
| `q` / `ctrl+c` | Quit |

While the filter prompt is open, type to filter the list. Press `enter` to
keep the filter or `esc` to cancel it.

## Catalog screen

OPDS 1.2 and 2.0 catalogs use the same list keys as the local shelf.

| Key | Action |
|-----|--------|
| `j` / `↓` | Move down |
| `k` / `↑` | Move up |
| `enter` | Open the selected catalog entry or search |
| `r` | Refresh the current catalog feed |
| `esc` / `q` | Go back or quit |

## Reader

| Key | Action |
|-----|--------|
| `space` | Next page (configurable) |
| `b` | Previous page (configurable) |
| `j` | Line down (configurable) |
| `k` | Line up (configurable) |
| `d` | Half page down |
| `u` | Half page up |
| `f` | Next page |
| `pgdn` / `pgup` | Next page / previous page |
| `←` / `→` | Previous page / next page |
| `P` | Toggle page mode and scroll mode |
| `t` | Open the table of contents |
| `/` | Search in the book |
| `]` | Jump to the next search match |
| `[` | Jump to the previous search match |
| `g` | Go to the start of the chapter |
| `G` | Go to the end of the chapter |
| `n` | Next chapter |
| `p` | Previous chapter |
| `m` | Open the memory panel |
| `B` | Add a bookmark at the current position |
| `v` | Start a selection |
| `y` | Copy the current quote or selection as Markdown |
| `Q` | Copy the current paragraph |
| `enter` | Open the link or footnote picker |
| `backspace` | Go back in reading history |
| `I` | Open the image viewer |
| `O` | Open the original image when an image is shown |
| `C` | Check PocketBook Cloud now |
| `S` | Open settings |
| `?` | Open help |
| `q` / `esc` | Leave the reader |

In scroll mode, `↑` and `↓` move one line and `space` / `b` move one page.
In page mode, `↑` and `↓` turn pages.

## Selection mode

Press `v` in the reader to start a selection.

| Key | Action |
|-----|--------|
| `v` | Start a selection at the cursor |
| `←` `→` `↑` `↓` | Move the selection cursor |
| `pgup` / `pgdn` | Move one page in the selection |
| `home` / `end` | Move to the start or end of the row |
| `h` or `enter` | Save the selection as a highlight |
| `n` | Add or edit a note on the selection |
| `c` | Change the highlight colour |
| `y` | Copy the quote as Markdown |
| `w` | Look up the selected word with `sdcv` |
| `esc` | Cancel the selection |

Outside selection mode, `y` copies the current quote as Markdown and `Q`
copies the current paragraph as plain text.

The `w` key needs `sdcv` on your `PATH` and a dictionary installed. If the
tool is missing, Colophon shows a message.

## Table of contents

| Key | Action |
|-----|--------|
| `j` / `↓` | Move down |
| `k` / `↑` | Move up |
| `pgdn` / `pgup` | Move one page in long contents |
| `home` / `g` | Go to the first entry |
| `end` / `G` | Go to the last entry |
| `enter` | Jump to the selected chapter |
| `t` / `q` / `esc` | Close the table of contents |

## Search

| Key | Action |
|-----|--------|
| type text | Enter the search query |
| `enter` | Run the search or jump to the next match |
| `backspace` | Delete the last character |
| `esc` / `/` | Cancel the search prompt |
| `]` | Next match |
| `[` | Previous match |
| `esc` | Clear the active search |

After you run a search, `/` opens the prompt again with the current query.
Press `]` or `[` to move through matches without reopening the prompt.

## Memory panel

Press `m` in the reader to open the memory panel.

| Key | Action |
|-----|--------|
| `j` / `↓` | Move down |
| `k` / `↑` | Move up |
| `pgup` / `pgdn` | Move one page |
| `home` / `g` | Go to the first entry |
| `end` / `G` | Go to the last entry |
| `enter` | Jump to the selected bookmark, highlight, or history entry |
| `d` | Delete the selected entry |
| `e` | Edit the note of a highlight or rename a bookmark |
| `c` | Change the colour of a highlight |
| `y` | Copy a highlight quote or bookmark line |
| `x` | Copy the whole memory as Markdown |
| `m` / `q` / `esc` | Close the panel |

The panel lists bookmarks, highlights, notes, reading history, and reading
stats for the current book. The footer shows the keys for the current entry.

## Settings

Open settings with `S` from the reader, the shelf, or the details screen.

| Key | Action |
|-----|--------|
| `j` / `↓` | Move to the next setting |
| `k` / `↑` | Move to the previous setting |
| `←` / `→` | Change the value |
| `enter` | Record a new key for a navigation binding |
| `s` | Save and close |
| `r` | Reset all settings to their defaults |
| `esc` | Close without saving |

Settings are saved to `~/.config/colophon/preferences.json`.

## Image viewer

The viewer opens with `I`. Press `n` and `p` to move between images in the
book.

| Key | Action |
|-----|--------|
| `+` / `=` | Zoom in |
| `-` | Zoom out |
| `0` | Reset zoom and pan |
| `n` | Next image |
| `p` | Previous image |
| `j` / `↓` | Pan down |
| `k` / `↑` | Pan up |
| `h` / `←` | Pan left |
| `l` / `→` | Pan right |
| `O` / `o` | Open the original image in the system viewer |
| `q` / `esc` / `I` | Close the viewer |

## Help

| Key | Action |
|-----|--------|
| `j` / `↓` / `pgdn` | Scroll down |
| `k` / `↑` / `pgup` | Scroll up |
| `?` / `q` / `esc` | Close help |
| `ctrl+c` | Quit |

## Link and footnote picker

| Key | Action |
|-----|--------|
| `j` / `↓` | Move down |
| `k` / `↑` | Move up |
| `g` / `G` | Go to the first or last link |
| `pgdn` / `pgup` | Move one page |
| `enter` | Open the selected link or footnote |
| `esc` / `q` | Cancel |

External links are copied to the clipboard. Internal links jump to the target
chapter or line.


## Resume prompt

Colophon shows the resume prompt when the local and Cloud positions for a book
differ.

| Key | Action |
|-----|--------|
| `j` / `↓` | Move down |
| `k` / `↑` | Move up |
| `enter` | Open the book at the selected position |
| `esc` / `q` | Cancel and go back |
| `ctrl+c` | Quit |

## Book details

| Key | Action |
|-----|--------|
| `j` / `↓` | Scroll down |
| `k` / `↑` | Scroll up |
| `pgdn` / `pgup` | Scroll one page |
| `r` | Read the book |
| `d` | Download a Cloud book |
| `esc` / `b` / `backspace` | Go back |
| `S` | Open settings |
| `q` / `ctrl+c` | Quit |

## PocketBook Cloud sign-in

The sign-in screen appears when you use PocketBook Cloud without a saved
session.

| Key | Action |
|-----|--------|
| `tab` / `↓` | Go to the next field |
| `↑` | Go to the previous field |
| `enter` | Continue or sign in |
| `esc` | Quit |
