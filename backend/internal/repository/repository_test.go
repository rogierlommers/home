package repository

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSQLiteDeleteReadingListItemsOlderThan(t *testing.T) {
	// Use in-memory SQLite for testing
	tmpDb, err := os.CreateTemp("", "test-*.db")
	if err != nil {
		t.Fatalf("create temp db: %v", err)
	}
	defer os.Remove(tmpDb.Name())
	tmpDb.Close()

	store, err := NewSQLiteStore(tmpDb.Name())
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	now := time.Now().UTC()

	// Create items with different ages
	old := ReadingListItem{URL: "http://old.com", Title: "Old"}
	recent := ReadingListItem{URL: "http://recent.com", Title: "Recent"}

	// Insert old item manually with past timestamp
	_, err = store.db.ExecContext(ctx,
		`INSERT INTO reading_list_items(url, title, created_at) VALUES(?, ?, ?)`,
		old.URL, old.Title, now.AddDate(0, 0, -45).Format(time.RFC3339Nano),
	)
	if err != nil {
		t.Fatalf("insert old item: %v", err)
	}

	// Insert recent item
	_, err = store.db.ExecContext(ctx,
		`INSERT INTO reading_list_items(url, title, created_at) VALUES(?, ?, ?)`,
		recent.URL, recent.Title, now.Format(time.RFC3339Nano),
	)
	if err != nil {
		t.Fatalf("insert recent item: %v", err)
	}

	// Delete items older than 30 days
	deleted, err := store.DeleteReadingListItemsOlderThan(ctx, now.AddDate(0, 0, -30))
	if err != nil {
		t.Fatalf("delete old items: %v", err)
	}

	if deleted != 1 {
		t.Fatalf("deleted = %d, want 1", deleted)
	}

	// Verify old item is gone
	items, err := store.ListReadingListItems(ctx)
	if err != nil {
		t.Fatalf("list items: %v", err)
	}

	if len(items) != 1 {
		t.Fatalf("items count = %d, want 1 (only recent)", len(items))
	}

	if items[0].URL != recent.URL {
		t.Fatalf("remaining item URL = %q, want %q", items[0].URL, recent.URL)
	}
}

func TestSQLiteDeleteReadingListItemsNothingToDelete(t *testing.T) {
	tmpDb, err := os.CreateTemp("", "test-*.db")
	if err != nil {
		t.Fatalf("create temp db: %v", err)
	}
	defer os.Remove(tmpDb.Name())
	tmpDb.Close()

	store, err := NewSQLiteStore(tmpDb.Name())
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	now := time.Now().UTC()

	// Insert a recent item
	_, err = store.db.ExecContext(ctx,
		`INSERT INTO reading_list_items(url, title, created_at) VALUES(?, ?, ?)`,
		"http://recent.com", "Recent", now.Format(time.RFC3339Nano),
	)
	if err != nil {
		t.Fatalf("insert item: %v", err)
	}

	// Try to delete items older than 30 days (should find nothing)
	deleted, err := store.DeleteReadingListItemsOlderThan(ctx, now.AddDate(0, 0, -30))
	if err != nil {
		t.Fatalf("delete old items: %v", err)
	}

	if deleted != 0 {
		t.Fatalf("deleted = %d, want 0", deleted)
	}
}

func TestMemoryStoreDeleteReadingListItemsOlderThan(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()
	now := time.Now().UTC()

	// Create items using public API
	oldInput := ReadingListItem{URL: "http://old.com", Title: "Old"}
	recentInput := ReadingListItem{URL: "http://recent.com", Title: "Recent"}

	_, err := store.CreateReadingListItem(ctx, oldInput)
	if err != nil {
		t.Fatalf("create old item: %v", err)
	}

	_, err = store.CreateReadingListItem(ctx, recentInput)
	if err != nil {
		t.Fatalf("create recent item: %v", err)
	}

	// Delete items with cutoff of 1 second in future - should delete all
	deleted, err := store.DeleteReadingListItemsOlderThan(ctx, now.Add(1*time.Second))
	if err != nil {
		t.Fatalf("delete items: %v", err)
	}

	if deleted != 2 {
		t.Fatalf("deleted = %d, want 2", deleted)
	}

	// Verify all items are gone
	items, err := store.ListReadingListItems(ctx)
	if err != nil {
		t.Fatalf("list items: %v", err)
	}

	if len(items) != 0 {
		t.Fatalf("items count = %d, want 0", len(items))
	}
}

func TestSQLiteMigrationBackfillsExistingBankConnection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bank-v4.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	statements := []string{
		`CREATE TABLE categories (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`,
		`CREATE TABLE bookmarks (id INTEGER PRIMARY KEY, url TEXT, title TEXT, category_id INTEGER, position INTEGER, hidden INTEGER, created_at TEXT)`,
		`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL)`,
		`CREATE TABLE reading_list_items (id INTEGER PRIMARY KEY AUTOINCREMENT, url TEXT NOT NULL, title TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL)`,
		`INSERT INTO schema_migrations(version, name, applied_at) VALUES
			(1, 'initial_schema', '2026-10-10T00:00:00Z'),
			(2, 'add_bookmark_tags', '2026-10-10T00:00:00Z'),
			(3, 'add_bookmark_csv', '2026-10-10T00:00:00Z'),
			(4, 'add_bank_connection', '2026-10-10T00:00:00Z')`,
		`CREATE TABLE bank_connection (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			session_id TEXT NOT NULL,
			account_id TEXT NOT NULL,
			account_name TEXT NOT NULL DEFAULT '',
			currency TEXT NOT NULL DEFAULT '',
			valid_until TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`INSERT INTO bank_connection(id, session_id, account_id, account_name, currency, valid_until, updated_at)
		 VALUES(1, 'session', 'account-1', 'Current account', 'EUR', '2027-01-01T00:00:00Z', '2026-10-10T10:00:00Z')`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			_ = db.Close()
			t.Fatalf("prepare v4 database: %v", err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close v4 database: %v", err)
	}

	store, err := NewSQLiteStore(path)
	if err != nil {
		t.Fatalf("NewSQLiteStore() error = %v", err)
	}
	defer store.Close()
	// Historical migrations remain intact even though the feature no longer has a store API.
	var accountID string
	var transactionsEnabled bool
	if err := store.db.QueryRow(`SELECT account_id, transactions_enabled FROM bank_connections`).Scan(&accountID, &transactionsEnabled); err != nil {
		t.Fatalf("read historical connection: %v", err)
	}
	if accountID != "account-1" || transactionsEnabled {
		t.Fatalf("backfilled connection = (%q, %v)", accountID, transactionsEnabled)
	}
}

func TestSQLiteReopenPreservesRetiredBankingData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing.db")
	store, err := NewSQLiteStore(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO bank_connection VALUES(1, 'session', 'account', 'Original', 'EUR', '2027-01-01', '2026-12-01')`,
		`INSERT INTO bank_connections(account_id, session_id, account_name, currency, valid_until, updated_at, position, transactions_enabled, identification_hash)
		 VALUES('account', 'session', 'Original', 'EUR', '2027-01-01', '2026-12-01', 1, 1, 'stable')`,
		`INSERT INTO bank_account_aliases VALUES('stable', 'Household', '2026-12-01')`,
	} {
		if _, err := store.db.Exec(statement); err != nil {
			_ = store.Close()
			t.Fatal(err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = NewSQLiteStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, query := range []string{
		`SELECT account_name FROM bank_connection WHERE account_id = 'account'`,
		`SELECT account_name FROM bank_connections WHERE account_id = 'account' AND transactions_enabled = 1 AND identification_hash = 'stable'`,
		`SELECT alias FROM bank_account_aliases WHERE identification = 'stable'`,
	} {
		var value string
		if err := store.db.QueryRow(query).Scan(&value); err != nil {
			t.Fatal(err)
		}
		if value != "Original" && value != "Household" {
			t.Fatalf("retired data changed: %q", value)
		}
	}
}
