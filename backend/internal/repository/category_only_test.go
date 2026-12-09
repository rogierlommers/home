package repository

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestSQLiteCategoryOnlyNullableCategory(t *testing.T) {
	s := mustNewSQLiteStore(t)
	ctx := context.Background()
	bookmark, err := s.CreateBookmark(ctx, Bookmark{Title: "Unassigned", URL: "https://example.org"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := s.CreateCategory(ctx, Category{Name: "Personal"})
	if err != nil {
		t.Fatal(err)
	}
	bookmark.CategoryID = category.ID
	bookmark.Hidden = true
	bookmark, err = s.UpdateBookmark(ctx, bookmark)
	if err != nil || bookmark.CategoryID != category.ID || !bookmark.Hidden {
		t.Fatalf("assignment: %+v %v", bookmark, err)
	}
	bookmark.CategoryID = 0
	if _, err := s.UpdateBookmark(ctx, bookmark); err != nil {
		t.Fatal(err)
	}
	rows, err := s.ListBookmarks(ctx, true)
	if err != nil || len(rows) != 1 || rows[0].CategoryID != 0 {
		t.Fatalf("unassignment: %+v %v", rows, err)
	}
	var tagColumns int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('bookmarks') WHERE name IN ('tag','tags')`).Scan(&tagColumns); err != nil || tagColumns != 0 {
		t.Fatalf("bookmark schema must have no tags: %d %v", tagColumns, err)
	}
}

func TestCategoryOnlyMigrationPreservesBookmarkIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v9.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY,name TEXT NOT NULL,applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	for _, migration := range sqliteMigrations {
		if migration.version >= 10 {
			break
		}
		for _, statement := range migration.statements {
			if _, err := db.Exec(statement); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := db.Exec(`INSERT INTO schema_migrations VALUES(?,?,?)`, migration.version, migration.name, "2026-12-01T00:00:00Z"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO categories(id,name) VALUES(7,'Personal'); INSERT INTO bookmarks(id,url,title,tags,category_id,position,hidden,created_at) VALUES(42,'https://example.org','A name','legacy',7,3,1,'2026-12-01T12:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := NewSQLiteStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	rows, err := store.ListBookmarks(context.Background(), true)
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows after migration: %+v %v", rows, err)
	}
	b := rows[0]
	if b.ID != 42 || b.Title != "A name" || b.URL != "https://example.org" || b.CategoryID != 7 || b.Position != 3 || !b.Hidden || b.CreatedAt.Format("2006-01-02T15:04:05Z") != "2026-12-01T12:00:00Z" {
		t.Fatalf("identity changed: %+v", b)
	}
	if _, err := store.db.Exec(`INSERT INTO bookmarks(url,title,category_id,position,hidden,created_at) VALUES('https://invalid.example','Invalid',999,4,0,'2026-12-01T12:00:00Z')`); err == nil {
		t.Fatal("category foreign key must remain enforced")
	}
}
