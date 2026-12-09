package repository

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestDeleteCategoryPreservesAllBookmarks(t *testing.T) {
	for name, factory := range map[string]func(*testing.T) Store{
		"sqlite": func(t *testing.T) Store { return mustNewSQLiteStore(t) },
		"memory": func(t *testing.T) Store { return NewMemoryStore() },
	} {
		t.Run(name, func(t *testing.T) {
			s := factory(t)
			ctx := context.Background()
			category, err := s.CreateCategory(ctx, Category{Name: "Delete me"})
			if err != nil {
				t.Fatal(err)
			}
			other, err := s.CreateCategory(ctx, Category{Name: "Keep me"})
			if err != nil {
				t.Fatal(err)
			}
			for i, b := range []Bookmark{
				{Title: "Visible", URL: "https://visible.example", CategoryID: category.ID},
				{Title: "Hidden", URL: "https://hidden.example", CategoryID: category.ID, Hidden: true},
				{Title: "Other", URL: "https://other.example", CategoryID: other.ID},
				{Title: "Already unassigned", URL: "https://unassigned.example"},
			} {
				if _, err := s.CreateBookmark(ctx, b); err != nil {
					t.Fatalf("bookmark %d: %v", i, err)
				}
			}
			if err := s.SaveBookmarkCSV(ctx, "keep CSV"); err != nil {
				t.Fatal(err)
			}
			item, err := s.CreateReadingListItem(ctx, ReadingListItem{Title: "Keep reading", URL: "https://reading.example"})
			if err != nil {
				t.Fatal(err)
			}
			before, err := s.ListBookmarks(ctx, true)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.DeleteCategory(ctx, category.ID); err != nil {
				t.Fatal(err)
			}
			after, err := s.ListBookmarks(ctx, true)
			if err != nil {
				t.Fatal(err)
			}
			for i := range before {
				if before[i].CategoryID == category.ID {
					before[i].CategoryID = 0
				}
			}
			if !reflect.DeepEqual(before, after) {
				t.Fatalf("bookmark fields changed: before=%+v after=%+v", before, after)
			}
			categories, err := s.ListCategories(ctx)
			if err != nil || len(categories) != 1 || categories[0].ID != other.ID {
				t.Fatalf("categories: %+v %v", categories, err)
			}
			if csv, err := s.GetBookmarkCSV(ctx); err != nil || csv != "keep CSV" {
				t.Fatalf("CSV changed: %q %v", csv, err)
			}
			if items, err := s.ListReadingListItems(ctx); err != nil || len(items) != 1 || items[0] != item {
				t.Fatalf("reading data changed: %+v %v", items, err)
			}
			if err := s.DeleteCategory(ctx, category.ID); !errors.Is(err, ErrCategoryNotFound) {
				t.Fatalf("missing category: %v", err)
			}
		})
	}
}

func TestSQLiteDeleteCategoryRollsBackBothSteps(t *testing.T) {
	for _, failure := range []string{"unassignment", "deletion"} {
		t.Run(failure, func(t *testing.T) {
			s := mustNewSQLiteStore(t)
			ctx := context.Background()
			category, err := s.CreateCategory(ctx, Category{Name: "Retain on failure"})
			if err != nil {
				t.Fatal(err)
			}
			b, err := s.CreateBookmark(ctx, Bookmark{Title: "Hidden", URL: "https://example.org", CategoryID: category.ID, Hidden: true})
			if err != nil {
				t.Fatal(err)
			}
			trigger := `CREATE TRIGGER fail_delete BEFORE DELETE ON categories BEGIN SELECT RAISE(ABORT,'test failure'); END`
			if failure == "unassignment" {
				trigger = `CREATE TRIGGER fail_unassign BEFORE UPDATE OF category_id ON bookmarks BEGIN SELECT RAISE(ABORT,'test failure'); END`
			}
			if _, err := s.db.Exec(trigger); err != nil {
				t.Fatal(err)
			}
			if err := s.DeleteCategory(ctx, category.ID); err == nil {
				t.Fatal("expected failure")
			}
			rows, err := s.ListBookmarks(ctx, true)
			if err != nil || len(rows) != 1 || !reflect.DeepEqual(rows[0], b) {
				t.Fatalf("bookmark not rolled back: %+v %v", rows, err)
			}
			categories, err := s.ListCategories(ctx)
			if err != nil || len(categories) != 1 || categories[0] != category {
				t.Fatalf("category not retained: %+v %v", categories, err)
			}
		})
	}
}

func TestDeleteEmptyCategory(t *testing.T) {
	s := mustNewSQLiteStore(t)
	category, err := s.CreateCategory(context.Background(), Category{Name: "Empty"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteCategory(context.Background(), category.ID); err != nil {
		t.Fatal(err)
	}
	if categories, err := s.ListCategories(context.Background()); err != nil || len(categories) != 0 {
		t.Fatalf("empty category not deleted: %+v %v", categories, err)
	}
}
