# Project agent memory

This file is the project's committed home for project-intrinsic agent knowledge: build, test, release, architecture, and sharp-edge notes that should travel with the code.

- Add durable project-specific notes here as they are discovered through real work.

## Maintaining this file

Keep this file for knowledge useful to almost every future agent session in this project.
Do not repeat what the codebase already shows; point to the authoritative file or command instead.
Prefer rewriting or pruning existing entries over appending new ones.
When updating this file, preserve this bar for all agents and keep entries concise.

## Run from source, not the stale binary

The repo root often contains a gitignored prebuilt `stock-tui` binary that
predates the add-merge feature (built 2026-07-16 from `47e359e`; the merge
feature landed 2026-08-01 in PR #3). Running `./stock-tui` shows the OLD
no-merge behavior and produces a false "adding duplicates" report. Always
build/run fresh: `go run ./cmd/stock-tui` or `go build ./cmd/stock-tui`.
