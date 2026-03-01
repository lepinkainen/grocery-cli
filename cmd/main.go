package main

import (
	"fmt"
	"os"

	"github.com/alecthomas/kong"
	"github.com/joho/godotenv"
	"github.com/lepinkainen/grocery-cli/internal/api"
	"github.com/lepinkainen/grocery-cli/internal/commands"
	"github.com/lepinkainen/grocery-cli/internal/db"
)

// Version is set at build time via ldflags.
var Version = "dev"

// CLI defines the command-line interface.
type CLI struct {
	Lists   ListsCmd   `cmd:"" help:"List all shopping lists"`
	Items   ItemsCmd   `cmd:"" help:"Show items in a list"`
	Add     AddCmd     `cmd:"" help:"Add item to a list"`
	Check   CheckCmd   `cmd:"" help:"Cross off an item"`
	Uncheck UncheckCmd `cmd:"" help:"Uncross an item"`
	Delete  DeleteCmd  `cmd:"" help:"Delete an item permanently"`

	Version VersionCmd `cmd:"" help:"Show version"`
}

// ListsCmd lists all shopping lists.
type ListsCmd struct{}

// ItemsCmd shows items in a list.
type ItemsCmd struct {
	List string `arg:"" help:"List name or ID"`
	All  bool   `help:"Show all items including crossed off" default:"false"`
}

// AddCmd adds an item to a list.
type AddCmd struct {
	List string `arg:"" help:"List name or ID"`
	Item string `arg:"" help:"Item name"`
	Qty  int    `help:"Quantity" default:"1"`
}

// CheckCmd crosses off an item.
type CheckCmd struct {
	List string `arg:"" help:"List name or ID"`
	Item string `arg:"" help:"Item name"`
}

// UncheckCmd uncrosses an item.
type UncheckCmd struct {
	List string `arg:"" help:"List name or ID"`
	Item string `arg:"" help:"Item name"`
}

// DeleteCmd permanently deletes an item.
type DeleteCmd struct {
	List string `arg:"" help:"List name or ID"`
	Item string `arg:"" help:"Item name"`
}

// VersionCmd shows the version.
type VersionCmd struct{}

func main() {
	_ = godotenv.Load()

	var cli CLI
	ctx := kong.Parse(&cli,
		kong.Name("grocery-cli"),
		kong.Description("CLI for OurGroceries shopping lists"),
		kong.UsageOnError(),
	)

	// Handle version command without requiring auth
	if ctx.Command() == "version" {
		fmt.Println(Version)
		return
	}

	// Set version on API package
	api.Version = Version

	app, err := initApp()
	if err != nil {
		fmt.Printf("❌ %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = app.Store.Close() }()

	err = runCommand(ctx, &cli, app)
	if err != nil {
		fmt.Printf("❌ %v\n", err)
		os.Exit(1)
	}
}

func initApp() (*commands.App, error) {
	email := os.Getenv("OG_EMAIL")
	password := os.Getenv("OG_PASSWORD")
	if email == "" || password == "" {
		return nil, fmt.Errorf("OG_EMAIL and OG_PASSWORD must be set (in .env or environment)")
	}

	client, err := api.NewClient(email, password)
	if err != nil {
		return nil, fmt.Errorf("connecting to OurGroceries: %w", err)
	}

	store, err := db.NewStore()
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}

	return &commands.App{
		Client: client,
		Store:  store,
	}, nil
}

func runCommand(ctx *kong.Context, cli *CLI, app *commands.App) error {
	switch ctx.Command() {
	case "lists":
		return app.RunLists()
	case "items <list>":
		return app.RunItems(cli.Items.List, cli.Items.All)
	case "add <list> <item>":
		return app.RunAdd(cli.Add.List, cli.Add.Item, cli.Add.Qty)
	case "check <list> <item>":
		return app.RunCheck(cli.Check.List, cli.Check.Item)
	case "uncheck <list> <item>":
		return app.RunUncheck(cli.Uncheck.List, cli.Uncheck.Item)
	case "delete <list> <item>":
		return app.RunDelete(cli.Delete.List, cli.Delete.Item)
	case "version":
		fmt.Println(Version)
		return nil
	default:
		return fmt.Errorf("unknown command: %s", ctx.Command())
	}
}
