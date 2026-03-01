// Package commands implements the CLI command handlers.
package commands

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/lepinkainen/grocery-cli/internal/api"
	"github.com/lepinkainen/grocery-cli/internal/db"
)

// App holds the shared dependencies for all commands.
type App struct {
	Client *api.Client
	Store  *db.Store
}

// resolveListID resolves a list name or ID to a list ID.
// It first syncs lists from the API, then looks up by ID or name.
func (a *App) resolveListID(nameOrID string) (string, error) {
	if err := a.syncLists(); err != nil {
		return "", err
	}

	// Try as direct ID first
	lists, err := a.Store.GetLists()
	if err != nil {
		return "", fmt.Errorf("getting cached lists: %w", err)
	}
	for _, l := range lists {
		if l.ID == nameOrID {
			return l.ID, nil
		}
	}

	// Try as name
	cached, err := a.Store.FindListByName(nameOrID)
	if err != nil {
		return "", err
	}
	return cached.ID, nil
}

// syncLists fetches lists from API and updates the cache.
func (a *App) syncLists() error {
	lists, err := a.Client.GetOverview()
	if err != nil {
		return fmt.Errorf("fetching lists: %w", err)
	}

	for _, l := range lists {
		if err := a.Store.UpsertList(l.ID, l.Name, l.VersionID, l.ActiveCount); err != nil {
			return fmt.Errorf("caching list %q: %w", l.Name, err)
		}
	}

	return nil
}

// syncListItems fetches list items from API if the version has changed.
func (a *App) syncListItems(listID, currentVersionID string) error {
	cachedItemsVersion, err := a.Store.GetItemsVersionID(listID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("getting cached items version: %w", err)
	}

	if cachedItemsVersion == currentVersionID && currentVersionID != "" {
		return nil // items cache is fresh
	}

	detail, err := a.Client.GetList(listID)
	if err != nil {
		return fmt.Errorf("fetching list items: %w", err)
	}

	items := make([]db.CachedItem, len(detail.Items))
	for i, item := range detail.Items {
		items[i] = db.CachedItem{
			ID:         item.ID,
			ListID:     listID,
			Value:      item.Value,
			CrossedOff: item.CrossedOff(),
			CategoryID: item.CategoryID,
		}
	}

	if err := a.Store.ReplaceItems(listID, items); err != nil {
		return fmt.Errorf("caching items: %w", err)
	}

	if err := a.Store.SetItemsVersionID(listID, currentVersionID); err != nil {
		return fmt.Errorf("updating items version: %w", err)
	}

	return nil
}

// RunLists handles the "lists" command.
func (a *App) RunLists() error {
	if err := a.syncLists(); err != nil {
		return err
	}

	lists, err := a.Store.GetLists()
	if err != nil {
		return fmt.Errorf("getting cached lists: %w", err)
	}

	if len(lists) == 0 {
		fmt.Println("📋 No lists found")
		return nil
	}

	fmt.Println("📋 Shopping lists:")
	for _, l := range lists {
		fmt.Printf("  - %s (%d active)\n", l.Name, l.ActiveCount)
	}

	return nil
}

// RunItems handles the "items" command.
func (a *App) RunItems(listNameOrID string, showAll bool) error {
	listID, err := a.resolveListID(listNameOrID)
	if err != nil {
		return err
	}

	// Get the current version from cache
	cachedList, err := a.Store.FindListByName(listNameOrID)
	if err != nil {
		// Fallback: try by ID
		lists, listErr := a.Store.GetLists()
		if listErr != nil {
			return err
		}
		for _, l := range lists {
			if l.ID == listID {
				cachedList = &l
				break
			}
		}
		if cachedList == nil {
			return err
		}
	}

	if syncErr := a.syncListItems(listID, cachedList.VersionID); syncErr != nil {
		return syncErr
	}

	items, err := a.Store.GetItems(listID)
	if err != nil {
		return fmt.Errorf("getting cached items: %w", err)
	}

	var active, crossed int
	for _, item := range items {
		if item.CrossedOff {
			crossed++
		} else {
			active++
		}
	}

	if active == 0 && !showAll {
		fmt.Printf("🛒 %s has no active items\n", cachedList.Name)
		return nil
	}

	fmt.Printf("🛒 %s:\n", cachedList.Name)
	for _, item := range items {
		if item.CrossedOff && !showAll {
			continue
		}
		if item.CrossedOff {
			fmt.Printf("  ✅ %s\n", item.Value)
		} else {
			fmt.Printf("  ⬜ %s\n", item.Value)
		}
	}
	if crossed > 0 && !showAll {
		fmt.Printf("  (%d crossed off items hidden, use --all to show)\n", crossed)
	}

	return nil
}

// RunAdd handles the "add" command.
func (a *App) RunAdd(listNameOrID, itemName string, quantity int) error {
	listID, err := a.resolveListID(listNameOrID)
	if err != nil {
		return err
	}

	_, err = a.Client.AddItem(listID, itemName, quantity)
	if err != nil {
		return fmt.Errorf("adding item: %w", err)
	}

	fmt.Printf("✅ Added %q to list\n", itemName)
	return nil
}

// RunCheck handles the "check" command.
func (a *App) RunCheck(listNameOrID, itemName string) error {
	return a.setItemCrossedOff(listNameOrID, itemName, true)
}

// RunUncheck handles the "uncheck" command.
func (a *App) RunUncheck(listNameOrID, itemName string) error {
	return a.setItemCrossedOff(listNameOrID, itemName, false)
}

// RunDelete handles the "delete" command.
func (a *App) RunDelete(listNameOrID, itemName string) error {
	listID, err := a.resolveListID(listNameOrID)
	if err != nil {
		return err
	}

	// Ensure items are synced
	cachedList, _ := a.Store.FindListByName(listNameOrID)
	versionID := ""
	if cachedList != nil {
		versionID = cachedList.VersionID
	}
	if syncErr := a.syncListItems(listID, versionID); syncErr != nil {
		return syncErr
	}

	item, err := a.Store.FindItemByName(listID, itemName)
	if err != nil {
		return fmt.Errorf("finding item: %w", err)
	}

	if delErr := a.Client.DeleteItem(listID, item.ID); delErr != nil {
		return fmt.Errorf("deleting item: %w", delErr)
	}

	fmt.Printf("🗑️ Deleted %q\n", item.Value)
	return nil
}

func (a *App) setItemCrossedOff(listNameOrID, itemName string, crossedOff bool) error {
	listID, err := a.resolveListID(listNameOrID)
	if err != nil {
		return err
	}

	// Ensure items are synced
	cachedList, _ := a.Store.FindListByName(listNameOrID)
	versionID := ""
	if cachedList != nil {
		versionID = cachedList.VersionID
	}
	if syncErr := a.syncListItems(listID, versionID); syncErr != nil {
		return syncErr
	}

	item, err := a.Store.FindItemByName(listID, itemName)
	if err != nil {
		return fmt.Errorf("finding item: %w", err)
	}

	if crossErr := a.Client.SetItemCrossedOff(listID, item.ID, crossedOff); crossErr != nil {
		return fmt.Errorf("updating item: %w", crossErr)
	}

	if crossedOff {
		fmt.Printf("✅ Checked %q\n", item.Value)
	} else {
		fmt.Printf("⬜ Unchecked %q\n", item.Value)
	}

	return nil
}
