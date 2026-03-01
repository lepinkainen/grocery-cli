# grocery-cli

A small Go CLI for managing [OurGroceries](https://www.ourgroceries.com/) shopping lists from the terminal.

## Features

- List shopping lists
- Show items in a list (active only, or all)
- Add items
- Check / uncheck items
- Delete items permanently
- Local SQLite cache for faster reads

## Setup

1. Copy env template and add your credentials:

```bash
cp .env.example .env
```

2. Build:

```bash
task build
```

Binary is written to `build/grocery-cli`.

## Usage

```bash
./build/grocery-cli lists
./build/grocery-cli items "My List"
./build/grocery-cli items "My List" --all
./build/grocery-cli add "My List" "Milk" --qty 2
./build/grocery-cli check "My List" "Milk"
./build/grocery-cli uncheck "My List" "Milk"
./build/grocery-cli delete "My List" "Milk"
./build/grocery-cli version
```

## Development

```bash
task test
task lint
task build
```

Architecture overview:

- `cmd/main.go` – CLI wiring
- `internal/commands` – command logic
- `internal/api` – OurGroceries HTTP client
- `internal/db` – SQLite cache
