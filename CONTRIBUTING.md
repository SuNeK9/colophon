# Contributing to Colophon

Thank you for your interest in Colophon. This guide covers the local build,
the test commands, and the pull request process.

## Requirements

- Go 1.26.1 or newer. This is the version in `go.mod`.
- A terminal with at least 20x8 cells for interactive checks.
- Optional: `pdftotext` from poppler-utils for PDF files.
- Optional: `sdcv` and a dictionary for the `w` lookup key.

## Build

```sh
git clone https://github.com/aliefe04/colophon.git
cd colophon
go build -o colophon ./cmd/colophon
./colophon
```

The binary reads the local shelf by default. Open a file with
`./colophon book.epub` or open a folder with `./colophon ~/Books`.

## Format and test

Run these commands before you open a pull request:

```sh
gofmt -w .
go vet ./...
go test -race ./...
go build ./cmd/colophon
```

CI runs `gofmt -l .`, `go vet ./...`, `go test -race ./...`, and
`go build ./cmd/colophon` on every push and pull request.

## Code style

- Keep code simple and match the existing package structure.
- Use tabs. `gofmt` handles indentation.
- Keep the TUI responsive. Do not block the update loop on network or disk work.
- Store user data under the directories from `internal/config`.
- Do not add network calls for features the user did not ask for.

## Commit style

Use conventional commit prefixes:

- `feat:` a new feature.
- `fix:` a bug fix.
- `docs:` documentation only.
- `chore:` maintenance, dependencies, or packaging.
- `test:` tests only.

Make one commit per feature or fix. Keep each commit buildable and focused.
Write the subject in the imperative mood, for example
`feat: add Markdown export for highlights`.

## Pull requests

1. Open an issue first for large changes or new features so the design can be
   discussed.
2. Branch from `main`.
3. Keep the pull request focused on one change.
4. Update the relevant file in `docs/` when behavior changes.
5. Fill in the pull request template and list the commands you ran.

## Reporting bugs

Use the GitHub issue forms. Include `colophon --version`, the operating system,
the terminal, and the steps that show the problem.

## Release notes

User-visible changes go in `CHANGELOG.md` under `[Unreleased]`. Follow the
Keep a Changelog format. Do not mention internal refactors unless they affect
users.
