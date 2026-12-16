package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"home/internal/config"
	"home/internal/mailer"
	"home/internal/repository"
	"home/internal/service"

	"github.com/gin-gonic/gin"
)

func TestParseBookmarkCSVSkipsMalformedRowsWithoutStopping(t *testing.T) {
	content := "# links\n" +
		"\"one\",\"https://one.example\"\r\n" +
		"\"only a name\"\n" +
		"\"bad \"quote\",\"https://bad.example\"\n" +
		"Acme, Inc,https://acme.example\n" +
		"\"empty\",\"\"\n" +
		"\"one\",\"https://one.example\"\n" +
		"  \"last\", \"https://last.example\"  \n" +
		"\"trailing\",\"https://trailing.example\",\n" +
		"\"trailing2\",\"https://trailing2.example\",\"\",\n"

	entries, skipped := parseBookmarkCSV(content)

	want := []bookmarkCSVEntry{
		{Line: 2, Name: "one", URL: "https://one.example"},
		{Line: 4, Name: "bad \"quote", URL: "https://bad.example"},
		{Line: 5, Name: "Acme, Inc", URL: "https://acme.example"},
		{Line: 8, Name: "last", URL: "https://last.example"},
		{Line: 9, Name: "trailing", URL: "https://trailing.example"},
		{Line: 10, Name: "trailing2", URL: "https://trailing2.example"},
	}
	if len(entries) != len(want) {
		t.Fatalf("entries = %+v, want %+v", entries, want)
	}
	for i := range want {
		if entries[i] != want[i] {
			t.Fatalf("entries[%d] = %+v, want %+v", i, entries[i], want[i])
		}
	}

	wantSkipped := []bookmarkCSVSkip{
		{Line: 3, Reason: "expected \"name\",\"URL\""},
		{Line: 6, Reason: "missing URL"},
		{Line: 7, Reason: "duplicate of line 2"},
	}
	if len(skipped) != len(wantSkipped) {
		t.Fatalf("skipped = %+v, want %+v", skipped, wantSkipped)
	}
	for i := range wantSkipped {
		if skipped[i] != wantSkipped[i] {
			t.Fatalf("skipped[%d] = %+v, want %+v", i, skipped[i], wantSkipped[i])
		}
	}
}

func TestAlfredKeepsRowsAfterMalformedCSVRow(t *testing.T) {
	items := alfredBookmarkCSVItems("\"a\",\"https://a.example\"\n\"broken\"\n\"b\",\"https://b.example\"")
	if len(items) != 2 || items[1].Arg != "https://b.example" {
		t.Fatalf("alfredBookmarkCSVItems() = %+v, want rows before and after the malformed one", items)
	}
}

func TestExternalRaycastBookmarks(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := config.Config{APIToken: "test-api-token"}
	svc := service.New(repository.NewMemoryStore(), mailer.DisabledSender{}, cfg)
	t.Cleanup(svc.Close)
	router := gin.New()
	RegisterExternal(router, svc, cfg)

	ctx := context.Background()
	category, err := svc.CreateCategory(ctx, service.CreateCategoryInput{Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	inputs := []service.CreateBookmarkInput{
		{URL: "https://work.example", Title: "Work tool", CategoryID: category.ID},
		{URL: "https://loose.example", Title: "Loose"},
		{URL: "https://hidden.example", Title: "Secret", CategoryID: category.ID, Hidden: true},
	}
	for _, in := range inputs {
		if _, err := svc.CreateBookmark(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.SaveBookmarkCSV(ctx, "\"csv link\",\"https://csv.example\"\nbroken\n\"after\",\"https://after.example\""); err != nil {
		t.Fatal(err)
	}

	get := func(path string) raycastBookmarksResponse {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer test-api-token")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d body = %s", path, rec.Code, rec.Body.String())
		}
		var resp raycastBookmarksResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		return resp
	}

	resp := get("/api/external/bookmarks/raycast")
	if len(resp.Items) != 5 {
		t.Fatalf("items = %+v, want 3 bookmarks (hidden included) + 2 CSV links", resp.Items)
	}
	first := resp.Items[0]
	if first.Title != "Work tool" || first.Category != "Work" || first.Source != "bookmark" || first.ID == "" {
		t.Fatalf("items[0] = %+v", first)
	}
	if resp.Items[1].Category != "Uncategorized" {
		t.Fatalf("items[1] = %+v, want Uncategorized", resp.Items[1])
	}
	if resp.Items[4].URL != "https://after.example" || resp.Items[4].Source != "csv" || resp.Items[4].Category != "" {
		t.Fatalf("items[4] = %+v, want the CSV row after the malformed one", resp.Items[4])
	}
	if len(resp.CSVSkipped) != 1 || resp.CSVSkipped[0].Line != 2 {
		t.Fatalf("csv_skipped = %+v, want line 2", resp.CSVSkipped)
	}

	foundHidden := false
	for _, item := range resp.Items {
		if item.URL == "https://hidden.example" {
			foundHidden = item.Hidden
		}
	}
	if !foundHidden {
		t.Fatalf("hidden bookmark missing or not flagged: %+v", resp.Items)
	}
}
