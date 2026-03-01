# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Build Commands

```bash
task build          # Build (runs test + lint first)
task test           # Run tests
task lint           # Lint (goimports + go vet + golangci-lint)
task clean          # Clean build artifacts

# Run a single package's tests
go test ./internal/db -v
go test ./internal/api -v
```

`task build` is the gate — always run it before claiming a task is done. Output goes to `build/grocery-cli`.

## Architecture

CLI tool for managing OurGroceries shopping lists. Three-layer design:

```
cmd/main.go                    → Kong CLI parsing, env loading, wiring
internal/commands/commands.go  → Business logic, sync orchestration
internal/api/client.go         → HTTP client for OurGroceries API
internal/db/store.go           → SQLite cache (modernc.org/sqlite, no cgo)
```

**Data flow**: Commands layer syncs from API → caches in SQLite → reads from cache for display. Lists have a `versionId`; items are only re-fetched when the version changes.

**Authentication**: Cookie-based. POST credentials to `/sign-in`, then scrape `g_teamId` from HTML at `/your-lists/`. All subsequent API calls are POST with JSON body containing a `command` field and `teamId`.

**Config**: `OG_EMAIL` and `OG_PASSWORD` env vars (loaded from `.env` via godotenv).

## API Reference

Full API documentation is in `ai-docs/api-documentation.md`.

## Key Conventions

- Version injected at build time via ldflags (`-X main.Version=...`)
- Lists/items resolved by name (case-insensitive prefix match) or ID
- `llm-shared/` is a git submodule — do not modify it. Tests and linters exclude it.
- Use `goimports` (not `gofmt`) for formatting
- CLI output uses emoji prefixes for UX
