package repository

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func TestStorageDownloadStoreRetention(t *testing.T) {
	for _, kind := range []string{"sqlite", "memory"} {
		t.Run(kind, func(t *testing.T) {
			var store StorageDownloadStore = NewMemoryStore()
			if kind == "sqlite" {
				sqlite, err := NewSQLiteStore(":memory:")
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = sqlite.Close() })
				store = sqlite
			}
			ctx := context.Background()
			entries, err := store.ListStorageDownloads(ctx, 3)
			if err != nil || entries == nil || len(entries) != 0 {
				t.Fatalf("empty history = %v, %v", entries, err)
			}
			for i := 0; i < 6; i++ {
				// Request timestamps can arrive out of order; recording order is authoritative.
				if err := store.RecordStorageDownload(ctx, StorageDownload{
					Filename: fmt.Sprint(i), Timestamp: time.Unix(int64(6-i), 123).UTC(),
					ClientIP: "203.0.113.1", UserAgent: "Browser/1.0",
				}, 3); err != nil {
					t.Fatal(err)
				}
			}
			entries, err = store.ListStorageDownloads(ctx, 10)
			if err != nil || len(entries) != 3 || entries[0].Filename != "5" || entries[1].Filename != "4" || entries[2].Filename != "3" {
				t.Fatalf("retained entries = %v, %v", entries, err)
			}
			entries[0].Filename = "mutated"
			entries, err = store.ListStorageDownloads(ctx, 1)
			if err != nil || len(entries) != 1 || entries[0].Filename != "5" {
				t.Fatalf("lower read limit = %v, %v", entries, err)
			}
			if err := store.RecordStorageDownload(ctx, StorageDownload{Filename: "latest"}, 1); err != nil {
				t.Fatal(err)
			}
			entries, err = store.ListStorageDownloads(ctx, 10)
			if err != nil || len(entries) != 1 || entries[0].Filename != "latest" {
				t.Fatalf("lower write limit = %v, %v", entries, err)
			}
			if err := store.RecordStorageDownload(ctx, StorageDownload{}, 0); err == nil {
				t.Fatal("accepted invalid write limit")
			}
			if _, err := store.ListStorageDownloads(ctx, 0); err == nil {
				t.Fatal("accepted invalid read limit")
			}
		})
	}
}

func TestSQLiteStorageDownloadPruneFailureRollsBackInsert(t *testing.T) {
	store, err := NewSQLiteStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	if err := store.RecordStorageDownload(ctx, StorageDownload{Filename: "original"}, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`CREATE TRIGGER fail_download_prune BEFORE DELETE ON storage_downloads
		BEGIN SELECT RAISE(ABORT, 'prune failed'); END`); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordStorageDownload(ctx, StorageDownload{Filename: "rolled back"}, 1); err == nil {
		t.Fatal("expected prune failure")
	}
	entries, err := store.ListStorageDownloads(ctx, 10)
	if err != nil || len(entries) != 1 || entries[0].Filename != "original" {
		t.Fatalf("history after rollback = %v, %v", entries, err)
	}
}

func TestSQLiteStorageDownloadMigrationAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v8.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	for _, migration := range sqliteMigrations {
		if migration.version >= 9 {
			break
		}
		for _, statement := range migration.statements {
			if _, err := db.Exec(statement); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := db.Exec(`INSERT INTO schema_migrations VALUES(?, ?, ?)`, migration.version, migration.name, "2026-12-01T00:00:00Z"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO categories(name) VALUES('Existing category')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := NewSQLiteStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	categories, err := store.ListCategories(ctx)
	if err != nil || len(categories) != 1 || categories[0].Name != "Existing category" {
		_ = store.Close()
		t.Fatalf("existing data after migration = %v, %v", categories, err)
	}
	download := StorageDownload{
		Filename: "quote's-file.txt", ClientIP: "2001:db8::42", UserAgent: "Browser/1.0",
		Timestamp: time.Date(2026, 12, 8, 10, 0, 0, 123456789, time.FixedZone("test", 3600)),
	}
	if err := store.RecordStorageDownload(ctx, download, 3); err != nil {
		_ = store.Close()
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := NewSQLiteStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	entries, err := reopened.ListStorageDownloads(ctx, 3)
	download.Timestamp = download.Timestamp.UTC()
	if err != nil || len(entries) != 1 || entries[0] != download {
		t.Fatalf("reopened history = %v, %v; want %v", entries, err, download)
	}
	var count int
	if err := reopened.db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = 9`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("migration applied count = %d, %v", count, err)
	}
}
