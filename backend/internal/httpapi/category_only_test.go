package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

func TestCategoryOnlyBookmarksAllowUnassignedAndPreserveHiddenEdits(t *testing.T) {
	router, _ := newAPITestRouter(t)
	for _, payload := range []string{`{"title":" ","url":"https://example.org"}`, `{"title":"Invalid","url":"javascript:alert(1)"}`, `{"title":"Invalid","url":"https://example.org","category_id":-1}`, `{"title":"Invalid","url":"https://example.org","category_id":[1,2]}`} {
		if rec := performJSONRequest(router, http.MethodPost, "/api/bookmarks", payload); rec.Code != 400 {
			t.Fatalf("invalid bookmark accepted: %s %d", payload, rec.Code)
		}
	}
	rec := performJSONRequest(router, http.MethodPost, "/api/bookmarks", `{"title":"A link","url":"https://example.org","hidden":true}`)
	if rec.Code != 201 || !strings.Contains(rec.Body.String(), `"category_id":0`) || strings.Contains(rec.Body.String(), `"tag"`) {
		t.Fatalf("uncategorized: %d %s", rec.Code, rec.Body.String())
	}
	rec = performJSONRequest(router, http.MethodPatch, "/api/bookmarks/1", `{"title":"Edited","url":"https://example.org","category_id":0,"hidden":true}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"hidden":true`) {
		t.Fatalf("hidden edit: %d %s", rec.Code, rec.Body.String())
	}
	if rec := performJSONRequest(router, http.MethodGet, "/api/bookmarks/alfred", ""); strings.Contains(rec.Body.String(), "Edited") {
		t.Fatal("hidden link exposed by default")
	}
	if rec := performJSONRequest(router, http.MethodGet, "/api/bookmarks/alfred?include_hidden=true", ""); !strings.Contains(rec.Body.String(), `"title":"Edited"`) {
		t.Fatal("Alfred title must be the name, without prefixes")
	}
}
