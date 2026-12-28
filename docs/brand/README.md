# colophon brand

**colophon** — the note at the end of a book that records how it was made: the
typeface, the press, the people. A terminal ebook reader with a memory should
carry a name about craft, not about files.

## Brief

| | |
|---|---|
| Name | colophon (lowercase wordmark) |
| Product | Open-source terminal ebook reader: EPUB and other formats, bookmarks, highlights, notes, sync with PocketBook Cloud and KOReader, local library, OPDS |
| Audience | Terminal lovers, Linux and Omarchy users, developers, people who read over SSH and in tmux |
| Adjectives | literary, crafted, calm, precise, warm, timeless |
| Avoided clichés | open book, feather or quill, bookmark ribbon, literal `>_` prompt |

## The mark

**Cursor C** — a bold lowercase `c` cut from a circular stroke, with a
terminal cursor bar held in its opening. One shape carries both halves of the
product: the first letter of *colophon* and the block cursor of a terminal.

Concepts explored before this one:

- **B — Fleuron**: a four-petal hedera rosette, the historic ornament printed
  at the end of a book. Friendly, but reads as a generic flower.
- **C — Asterism**: three asterisks in a triangle, a print section divider.
  Crisp, but looks like snowflakes or a footnote marker.

The selected mark is monochrome, geometric, and reads at 16 px. It scored
99/100 on the SVG audit (single colour, 11 anchors, centred, balanced fill).
The master uses a stroked arc; raster and icon variants are exported from it.

## Palette

| Name | Hex | Use |
|---|---|---|
| Ink | `#1C1917` | Dark backgrounds, primary mark on light |
| Paper | `#F5F0E6` | Light backgrounds, reversed mark |
| Amber | `#C2820E` | Accent, selected rows, progress, highlights |
| Ember | `#E3A33B` | Accent on dark terminals |

The app itself follows the terminal palette (theme `terminal`); these colours
are for brand assets, the README, and the launch thread.

## Clear space and sizes

- Clear space on every side equals the width of the cursor bar (about 1/10 of
  the mark height).
- Minimum size: 16 px for the square favicon mark, 64 px for standalone use in
  prose.
- Use the white variant on dark backgrounds; never place the black variant on
  a dark tile.
- Do not rotate, outline, add gradients, or replace the cursor bar with text.

## Files

| File | Use |
|---|---|
| `colophon-mark.svg` | Master mark (stroke-based, black) |
| `web/colophon-mark-white.svg` | Reversed mark for dark backgrounds |
| `web/colophon-mark-mono-1c1917.svg`, `-c2820e.svg` | Brand-colour marks |
| `web/colophon-mark-app-icon.svg`, `icon-512.png` | App icon on ink tile |
| `web/colophon-mark-square.svg` | Avatar / social square |
| `web/favicon.ico`, `favicon.svg`, `favicon-16/32/48.png` | Favicons |
| `concepts/` | Three exploration concepts kept for reference |
