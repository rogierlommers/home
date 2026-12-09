package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestDeleteCategoryHandlerUnassignsVisibleAndHidden(t *testing.T) {
	router, _ := newAPITestRouter(t)
	if rec := performJSONRequest(router, http.MethodPost, "/api/categories", `{"name":"Delete me"}`); rec.Code != 201 {
		t.Fatal(rec.Body.String())
	}
	for _, payload := range []string{
		`{"title":"Visible","url":"https://visible.example","category_id":1}`,
		`{"title":"Hidden","url":"https://hidden.example","category_id":1,"hidden":true}`,
	} {
		if rec := performJSONRequest(router, http.MethodPost, "/api/bookmarks", payload); rec.Code != 201 {
			t.Fatal(rec.Body.String())
		}
	}
	before := performJSONRequest(router, http.MethodGet, "/api/bookmarks?include_hidden=true", "")
	var original []bookmarkResponse
	if err := json.Unmarshal(before.Body.Bytes(), &original); err != nil {
		t.Fatal(err)
	}
	rec := performJSONRequest(router, http.MethodDelete, "/api/categories/1", "")
	if rec.Code != 204 || rec.Body.Len() != 0 {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
	after := performJSONRequest(router, http.MethodGet, "/api/bookmarks?include_hidden=true", "")
	var result []bookmarkResponse
	if err := json.Unmarshal(after.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result) != 2 {
		t.Fatalf("lost bookmarks: %+v", result)
	}
	for i, b := range result {
		original[i].CategoryID = 0
		if b != original[i] {
			t.Fatalf("bookmark changed: %+v", b)
		}
	}
	for _, path := range []string{"/api/categories/0", "/api/categories/-1", "/api/categories/not-an-id", "/api/categories/9999999999999999999999"} {
		if rec := performJSONRequest(router, http.MethodDelete, path, ""); rec.Code != 400 {
			t.Fatalf("%s: %d", path, rec.Code)
		}
	}
	if rec := performJSONRequest(router, http.MethodDelete, "/api/categories/1", ""); rec.Code != 404 {
		t.Fatalf("missing: %d", rec.Code)
	}
	if rec := performJSONRequest(router, http.MethodDelete, "/api/external/categories/1", ""); rec.Code != 404 {
		t.Fatal("external category deletion must not be exposed")
	}
}
