# Command-line usage

The `colophon` binary opens a local shelf, opens one book, or runs a small
command. Run `colophon --help` for the full flag list.

## Open a shelf or a book

```sh
# Open the local shelf
colophon

# Open one file
colophon book.epub

# Open a shelf at a directory
colophon ~/Books

# Read plain text from standard input
cat notes.txt | colophon -
```

A file path can be relative or absolute. Supported extensions are listed in
[formats.md](formats.md).

With no arguments, Colophon scans its library directories and shows the local
shelf. Pass a directory to show the shelf for that directory instead. Pass `-`
to read text from a pipe.

## Terminal title

`colophon title` prints the title of the book you last read, together with the
reading progress. Use it in a tmux or terminal status bar.

```sh
colophon title
```

For tmux, add this to `~/.tmux.conf`:

```tmux
set -g status-interval 5
set -g status-right '#(colophon title)'
```

The title command reads the last-book record. It does not open the reader and
it does not change your position.

## Export memory

`colophon export` writes highlights and notes to standard output.

```sh
colophon export [--format md|json] [--readwise] [--token TOKEN] [--book id]
```

| Flag | Meaning |
|------|---------|
| `--format md` | Markdown output. This is the default |
| `--format json` | JSON output |
| `--readwise` | Send highlights to Readwise |
| `--token TOKEN` | Readwise API token |
| `--book id` | Export one book instead of all books |

Examples:

```sh
colophon export --format md > quotes.md
colophon export --format json > memory.json
colophon export --format md --book <book-id> > book-quotes.md
colophon export --readwise --token "$READWISE_TOKEN"
```

See [memory.md](memory.md) for the memory file layout and Readwise details.

## Version and help

```sh
colophon --version
colophon --help
```

`--version` prints the release version. `--help` prints the command list and
flags.

## Files and directories

Colophon uses two directories:

| Path | Contents |
|------|----------|
| `~/.config/colophon/` | `preferences.json`, `sync.json`, `catalogs.json`, Cloud session, and reading positions |
| `~/.local/share/colophon/` | Memory files, library index, cover cache, and last-book record |

Set `XDG_DATA_HOME` to move the data directory. Configuration stays in
`~/.config/colophon/`.
