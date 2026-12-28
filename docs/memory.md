# Memory

Colophon keeps a local memory for each book. The memory holds bookmarks,
highlights, notes, reading history, and reading stats. It works without an
account and without a network connection.

## Making marks in the reader

| Key | Action |
|-----|--------|
| `B` | Add a bookmark at the current position |
| `v` | Start a selection |
| `h` or `enter` | Save the selection as a highlight |
| `n` | Add or edit a note on the selection |
| `c` | Change the highlight colour |
| `y` | Copy the selection as Markdown |
| `w` | Look up the selected word with `sdcv` |
| `Q` | Copy the current paragraph |
| `m` | Open the memory panel |
| `backspace` | Go back in reading history |

The memory panel lists the entries for the current book. Press `enter` on an
entry to jump to its position. Press `m` or `esc` to close the panel.

Colophon records reading time and session count for each book. The memory panel
shows these stats together with the recent reading history.

## Where memory lives

Colophon respects the XDG data directory. The default locations are:

```text
~/.local/share/colophon/memory/    per-book memory JSON files
~/.config/colophon/               preferences, positions, sync config
```

When `XDG_DATA_HOME` is set, memory files go to
`$XDG_DATA_HOME/colophon/memory/`.

Each book has one JSON file in the memory directory. The file contains:

| Field | Contents |
|-------|----------|
| `bookmarks` | ID, optional name, chapter, line, offset, preview, percent, and creation time |
| `highlights` | ID, chapter, start and end line and offset, text, colour, note, and timestamps |
| `history` | Recent reading positions with chapter, line, offset, and time. Colophon keeps up to 50 entries |
| `stats` | Total seconds read, session count, and last read time |

Colophon writes each file through a temporary file and rename, so a crash does
not leave a partial JSON file.

To back up your memory, copy the memory directory:

```sh
cp -R ~/.local/share/colophon/memory ~/colophon-memory-backup
```

Stop the reader before you edit a memory JSON file by hand.

## Export

The `colophon export` command writes highlights and notes to standard output.
It does not change the stored memory.

```sh
# Markdown, all books
colophon export --format md > quotes.md

# JSON, all books
colophon export --format json > memory.json

# Markdown for one book
colophon export --format md --book <book-id> > book-quotes.md

# JSON for one book
colophon export --format json --book <book-id> > book-memory.json
```

If `--format` is omitted, Markdown is the default. The `book id` is the ID that
Colophon shows for the book and uses as the memory file name.

### Readwise

`--readwise` sends highlights to Readwise through the Readwise v2 highlights
API. Pass your token with `--token` or set it in the shell first.

```sh
colophon export --readwise --token "$READWISE_TOKEN"
colophon export --readwise --token "$READWISE_TOKEN" --book <book-id>
```

Colophon sends the highlight text, the book title, the author, and any note.
The command prints an error when the token is missing or Readwise rejects the
request. The token is used for this request only. Colophon does not store it
in the memory files.

## JSON example

A memory file has this shape:

```json
{
  "bookmarks": [
    {
      "id": "b1",
      "name": "Chapter 3",
      "chapter": 2,
      "line": 12,
      "offset": 0,
      "preview": "The next morning...",
      "percent": 42,
      "created_at": "2026-12-28T10:00:00Z"
    }
  ],
  "highlights": [
    {
      "id": "h1",
      "chapter": 2,
      "start_line": 12,
      "start_offset": 4,
      "end_line": 12,
      "end_offset": 38,
      "text": "The next morning the town was quiet.",
      "color": "amber",
      "note": "Quiet before the storm.",
      "created_at": "2026-12-28T10:01:00Z",
      "updated_at": "2026-12-28T10:02:00Z"
    }
  ],
  "history": [
    {
      "chapter": 2,
      "line": 12,
      "offset": 0,
      "at": "2026-12-28T10:02:00Z"
    }
  ],
  "stats": {
    "seconds": 1800,
    "sessions": 3,
    "last_read": "2026-12-28T10:02:00Z"
  }
}
```
