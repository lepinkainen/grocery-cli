// Package db provides SQLite storage for caching OurGroceries data.
package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Store manages SQLite storage for grocery list data.
type Store struct {
	db *sql.DB
}

// CachedList represents a list stored in the local cache.
type CachedList struct {
	ID          string
	Name        string
	VersionID   string
	ActiveCount int
	UpdatedAt   time.Time
}

// CachedItem represents an item stored in the local cache.
type CachedItem struct {
	ID         string
	ListID     string
	Value      string
	CrossedOff bool
	CategoryID string
	UpdatedAt  time.Time
}

const schema = `
CREATE TABLE IF NOT EXISTS lists (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    version_id TEXT NOT NULL DEFAULT '',
    items_version_id TEXT NOT NULL DEFAULT '',
    active_count INTEGER NOT NULL DEFAULT 0,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS items (
    id TEXT PRIMARY KEY,
    list_id TEXT NOT NULL,
    value TEXT NOT NULL,
    crossed_off BOOLEAN NOT NULL DEFAULT FALSE,
    category_id TEXT NOT NULL DEFAULT '',
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (list_id) REFERENCES lists(id)
);
`

// NewStore creates a new Store with a SQLite database at the default location.
func NewStore() (*Store, error) {
	dbPath, err := defaultDBPath()
	if err != nil {
		return nil, err
	}
	return NewStoreWithPath(dbPath)
}

// NewStoreWithPath creates a new Store with a SQLite database at the given path.
func NewStoreWithPath(dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("creating database directory: %w", err)
	}

	db, err := sql.Open("sqlite", dbPath+"?_busy_timeout=5000&_journal_mode=WAL")
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}

	// Ensure only one connection to avoid locking issues with modernc/sqlite
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("creating schema: %w", err)
	}

	return &Store{db: db}, nil
}

// Close closes the database connection.
func (s *Store) Close() error {
	return s.db.Close()
}

func defaultDBPath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("getting executable path: %w", err)
	}
	return filepath.Join(filepath.Dir(exe), "grocery.db"), nil
}

// UpsertList inserts or updates a list in the cache.
func (s *Store) UpsertList(id, name, versionID string, activeCount int) error {
	_, err := s.db.Exec(
		`INSERT INTO lists (id, name, version_id, active_count, updated_at)
		 VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)
		 ON CONFLICT(id) DO UPDATE SET
		   name = excluded.name,
		   version_id = excluded.version_id,
		   active_count = excluded.active_count,
		   updated_at = CURRENT_TIMESTAMP`,
		id, name, versionID, activeCount,
	)
	if err != nil {
		return fmt.Errorf("upserting list: %w", err)
	}
	return nil
}

// GetListVersionID returns the cached versionId for a list.
func (s *Store) GetListVersionID(listID string) (string, error) {
	var versionID string
	err := s.db.QueryRow("SELECT version_id FROM lists WHERE id = ?", listID).Scan(&versionID)
	if err != nil {
		return "", err
	}
	return versionID, nil
}

// GetItemsVersionID returns the version for which items were last fetched.
func (s *Store) GetItemsVersionID(listID string) (string, error) {
	var versionID string
	err := s.db.QueryRow("SELECT items_version_id FROM lists WHERE id = ?", listID).Scan(&versionID)
	if err != nil {
		return "", err
	}
	return versionID, nil
}

// SetItemsVersionID records that items were fetched for this version.
func (s *Store) SetItemsVersionID(listID, versionID string) error {
	_, err := s.db.Exec("UPDATE lists SET items_version_id = ? WHERE id = ?", versionID, listID)
	if err != nil {
		return fmt.Errorf("setting items version: %w", err)
	}
	return nil
}

// GetLists returns all cached lists.
// ActiveCount is computed from cached items when available, falling back to the
// API-provided active_count for lists whose items have not been fetched yet.
func (s *Store) GetLists() ([]CachedList, error) {
	rows, err := s.db.Query(`
		SELECT l.id, l.name, l.version_id,
		       COALESCE(ic.cnt, l.active_count) AS active_count,
		       l.updated_at
		FROM lists l
		LEFT JOIN (
			SELECT list_id, COUNT(*) AS cnt
			FROM items
			WHERE crossed_off = 0
			GROUP BY list_id
		) ic ON ic.list_id = l.id
		ORDER BY l.name`)
	if err != nil {
		return nil, fmt.Errorf("querying lists: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var lists []CachedList
	for rows.Next() {
		var l CachedList
		if err := rows.Scan(&l.ID, &l.Name, &l.VersionID, &l.ActiveCount, &l.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scanning list: %w", err)
		}
		lists = append(lists, l)
	}
	return lists, rows.Err()
}

// ReplaceItems replaces all items for a list in the cache.
func (s *Store) ReplaceItems(listID string, items []CachedItem) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // rollback is no-op after commit

	if _, execErr := tx.Exec("DELETE FROM items WHERE list_id = ?", listID); execErr != nil {
		return fmt.Errorf("deleting old items: %w", execErr)
	}

	stmt, err := tx.Prepare(
		`INSERT INTO items (id, list_id, value, crossed_off, category_id, updated_at)
		 VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)`,
	)
	if err != nil {
		return fmt.Errorf("preparing insert: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	for _, item := range items {
		if _, err := stmt.Exec(item.ID, listID, item.Value, item.CrossedOff, item.CategoryID); err != nil {
			return fmt.Errorf("inserting item: %w", err)
		}
	}

	return tx.Commit()
}

// GetItems returns all cached items for a list.
func (s *Store) GetItems(listID string) ([]CachedItem, error) {
	rows, err := s.db.Query(
		"SELECT id, list_id, value, crossed_off, category_id, updated_at FROM items WHERE list_id = ? ORDER BY value",
		listID,
	)
	if err != nil {
		return nil, fmt.Errorf("querying items: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var items []CachedItem
	for rows.Next() {
		var i CachedItem
		if err := rows.Scan(&i.ID, &i.ListID, &i.Value, &i.CrossedOff, &i.CategoryID, &i.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scanning item: %w", err)
		}
		items = append(items, i)
	}
	return items, rows.Err()
}

// FindListByName finds a list by name prefix (case-insensitive).
func (s *Store) FindListByName(name string) (*CachedList, error) {
	name = strings.ToLower(name)

	// Try exact match first
	var l CachedList
	err := s.db.QueryRow(
		"SELECT id, name, version_id, active_count, updated_at FROM lists WHERE LOWER(name) = ?",
		name,
	).Scan(&l.ID, &l.Name, &l.VersionID, &l.ActiveCount, &l.UpdatedAt)
	if err == nil {
		return &l, nil
	}

	// Try prefix match
	rows, err := s.db.Query(
		"SELECT id, name, version_id, active_count, updated_at FROM lists WHERE LOWER(name) LIKE ?",
		name+"%",
	)
	if err != nil {
		return nil, fmt.Errorf("querying lists by prefix: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var matches []CachedList
	for rows.Next() {
		var m CachedList
		if err := rows.Scan(&m.ID, &m.Name, &m.VersionID, &m.ActiveCount, &m.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scanning list: %w", err)
		}
		matches = append(matches, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(matches) == 0 {
		return nil, fmt.Errorf("no list found matching %q", name)
	}
	if len(matches) > 1 {
		names := make([]string, len(matches))
		for i, m := range matches {
			names[i] = m.Name
		}
		return nil, fmt.Errorf("ambiguous list name %q, matches: %s", name, strings.Join(names, ", "))
	}

	return &matches[0], nil
}

// FindItemByName finds an item in a list by name (case-insensitive prefix match).
func (s *Store) FindItemByName(listID, name string) (*CachedItem, error) {
	name = strings.ToLower(name)

	// Try exact match first
	var item CachedItem
	err := s.db.QueryRow(
		"SELECT id, list_id, value, crossed_off, category_id, updated_at FROM items WHERE list_id = ? AND LOWER(value) = ?",
		listID, name,
	).Scan(&item.ID, &item.ListID, &item.Value, &item.CrossedOff, &item.CategoryID, &item.UpdatedAt)
	if err == nil {
		return &item, nil
	}

	// Try prefix match
	rows, err := s.db.Query(
		"SELECT id, list_id, value, crossed_off, category_id, updated_at FROM items WHERE list_id = ? AND LOWER(value) LIKE ?",
		listID, name+"%",
	)
	if err != nil {
		return nil, fmt.Errorf("querying items by prefix: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var matches []CachedItem
	for rows.Next() {
		var m CachedItem
		if err := rows.Scan(&m.ID, &m.ListID, &m.Value, &m.CrossedOff, &m.CategoryID, &m.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scanning item: %w", err)
		}
		matches = append(matches, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(matches) == 0 {
		return nil, fmt.Errorf("no item found matching %q", name)
	}
	if len(matches) > 1 {
		names := make([]string, len(matches))
		for i, m := range matches {
			names[i] = m.Value
		}
		return nil, fmt.Errorf("ambiguous item name %q, matches: %s", name, strings.Join(names, ", "))
	}

	return &matches[0], nil
}
