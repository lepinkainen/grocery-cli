package db

import (
	"os"
	"path/filepath"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	store, err := NewStoreWithPath(dbPath)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func TestUpsertAndGetLists(t *testing.T) {
	store := newTestStore(t)

	err := store.UpsertList("list1", "Groceries", "v1", 3)
	if err != nil {
		t.Fatalf("upsert list: %v", err)
	}
	err = store.UpsertList("list2", "Hardware", "v2", 0)
	if err != nil {
		t.Fatalf("upsert list: %v", err)
	}

	lists, err := store.GetLists()
	if err != nil {
		t.Fatalf("get lists: %v", err)
	}
	if len(lists) != 2 {
		t.Fatalf("expected 2 lists, got %d", len(lists))
	}

	// Lists are ordered by name
	if lists[0].Name != "Groceries" {
		t.Errorf("expected first list to be Groceries, got %s", lists[0].Name)
	}
}

func TestUpsertListUpdatesExisting(t *testing.T) {
	store := newTestStore(t)

	_ = store.UpsertList("list1", "Groceries", "v1", 3)
	_ = store.UpsertList("list1", "Groceries", "v2", 5)

	lists, err := store.GetLists()
	if err != nil {
		t.Fatalf("get lists: %v", err)
	}
	if len(lists) != 1 {
		t.Fatalf("expected 1 list, got %d", len(lists))
	}
	if lists[0].VersionID != "v2" {
		t.Errorf("expected version v2, got %s", lists[0].VersionID)
	}
	if lists[0].ActiveCount != 5 {
		t.Errorf("expected active count 5, got %d", lists[0].ActiveCount)
	}
}

func TestGetListVersionID(t *testing.T) {
	store := newTestStore(t)

	_ = store.UpsertList("list1", "Groceries", "v42", 0)
	ver, err := store.GetListVersionID("list1")
	if err != nil {
		t.Fatalf("get version: %v", err)
	}
	if ver != "v42" {
		t.Errorf("expected v42, got %s", ver)
	}
}

func TestReplaceAndGetItems(t *testing.T) {
	store := newTestStore(t)

	_ = store.UpsertList("list1", "Groceries", "v1", 0)

	items := []CachedItem{
		{ID: "i1", ListID: "list1", Value: "Milk", CrossedOff: false, CategoryID: "dairy"},
		{ID: "i2", ListID: "list1", Value: "Bread", CrossedOff: true, CategoryID: "bakery"},
	}
	err := store.ReplaceItems("list1", items)
	if err != nil {
		t.Fatalf("replace items: %v", err)
	}

	got, err := store.GetItems("list1")
	if err != nil {
		t.Fatalf("get items: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 items, got %d", len(got))
	}

	// Items are ordered by value
	if got[0].Value != "Bread" {
		t.Errorf("expected first item Bread, got %s", got[0].Value)
	}
	if !got[0].CrossedOff {
		t.Error("expected Bread to be crossed off")
	}
}

func TestReplaceItemsReplacesOld(t *testing.T) {
	store := newTestStore(t)

	_ = store.UpsertList("list1", "Groceries", "v1", 0)

	_ = store.ReplaceItems("list1", []CachedItem{
		{ID: "i1", ListID: "list1", Value: "Milk"},
	})
	_ = store.ReplaceItems("list1", []CachedItem{
		{ID: "i2", ListID: "list1", Value: "Eggs"},
	})

	got, err := store.GetItems("list1")
	if err != nil {
		t.Fatalf("get items: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 item, got %d", len(got))
	}
	if got[0].Value != "Eggs" {
		t.Errorf("expected Eggs, got %s", got[0].Value)
	}
}

func TestFindListByName(t *testing.T) {
	store := newTestStore(t)

	_ = store.UpsertList("l1", "Groceries", "v1", 0)
	_ = store.UpsertList("l2", "Hardware Store", "v2", 0)

	// Exact match
	l, err := store.FindListByName("Groceries")
	if err != nil {
		t.Fatalf("find by exact name: %v", err)
	}
	if l.ID != "l1" {
		t.Errorf("expected l1, got %s", l.ID)
	}

	// Prefix match
	l, err = store.FindListByName("hard")
	if err != nil {
		t.Fatalf("find by prefix: %v", err)
	}
	if l.ID != "l2" {
		t.Errorf("expected l2, got %s", l.ID)
	}

	// No match
	_, err = store.FindListByName("nonexistent")
	if err == nil {
		t.Error("expected error for nonexistent list")
	}
}

func TestFindListByNameAmbiguous(t *testing.T) {
	store := newTestStore(t)

	_ = store.UpsertList("l1", "Groceries", "v1", 0)
	_ = store.UpsertList("l2", "Grocery Store", "v2", 0)

	_, err := store.FindListByName("grocer")
	if err == nil {
		t.Error("expected ambiguous error")
	}
}

func TestFindItemByName(t *testing.T) {
	store := newTestStore(t)

	_ = store.UpsertList("list1", "Groceries", "v1", 0)
	_ = store.ReplaceItems("list1", []CachedItem{
		{ID: "i1", ListID: "list1", Value: "Milk"},
		{ID: "i2", ListID: "list1", Value: "Bread"},
	})

	item, err := store.FindItemByName("list1", "milk")
	if err != nil {
		t.Fatalf("find item: %v", err)
	}
	if item.ID != "i1" {
		t.Errorf("expected i1, got %s", item.ID)
	}

	// Prefix match
	item, err = store.FindItemByName("list1", "bre")
	if err != nil {
		t.Fatalf("find item by prefix: %v", err)
	}
	if item.ID != "i2" {
		t.Errorf("expected i2, got %s", item.ID)
	}

	// No match
	_, err = store.FindItemByName("list1", "eggs")
	if err == nil {
		t.Error("expected error for nonexistent item")
	}
}

func TestGetListsActiveCountFromItems(t *testing.T) {
	store := newTestStore(t)

	// Insert a list with API-reported activeCount of 0
	_ = store.UpsertList("list1", "Groceries", "v1", 0)

	// Add items: 2 active, 1 crossed off
	_ = store.ReplaceItems("list1", []CachedItem{
		{ID: "i1", ListID: "list1", Value: "Milk", CrossedOff: false},
		{ID: "i2", ListID: "list1", Value: "Bread", CrossedOff: false},
		{ID: "i3", ListID: "list1", Value: "Eggs", CrossedOff: true},
	})

	lists, err := store.GetLists()
	if err != nil {
		t.Fatalf("get lists: %v", err)
	}
	if len(lists) != 1 {
		t.Fatalf("expected 1 list, got %d", len(lists))
	}
	// Should compute active count from items (2), not use stored value (0)
	if lists[0].ActiveCount != 2 {
		t.Errorf("expected active count 2 from items, got %d", lists[0].ActiveCount)
	}
}

func TestNewStoreDefaultPath(t *testing.T) {
	// Just verify the default path logic doesn't error
	p, err := defaultDBPath()
	if err != nil {
		t.Fatalf("defaultDBPath: %v", err)
	}
	if p == "" {
		t.Error("expected non-empty path")
	}
}

func TestNewStoreWithInvalidPath(t *testing.T) {
	// Try to create a store in a path that can't exist
	_, err := NewStoreWithPath(filepath.Join(os.DevNull, "subdir", "test.db"))
	if err == nil {
		t.Error("expected error for invalid path")
	}
}
