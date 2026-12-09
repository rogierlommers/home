package web

import (
	"github.com/gin-gonic/gin"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStaticFrontendBoundary(t *testing.T) {
	router := gin.New()
	Register(router)
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}
	index := get("/")
	if index.Code != 200 || !strings.Contains(index.Body.String(), "<title>home</title>") || index.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("index: %d %s", index.Code, index.Body.String())
	}
	assets, err := fs.Glob(files, "dist/assets/*")
	if err != nil || len(assets) < 2 {
		t.Fatalf("expected CSS and JS bundle: %v %v", assets, err)
	}
	for _, asset := range assets {
		rec := get(strings.TrimPrefix(asset, "dist"))
		if rec.Code != 200 || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
			t.Fatalf("asset: %s %d", asset, rec.Code)
		}
	}
	for _, path := range []string{"/assets/", "/assets/missing.js", "/assets/../index.html", "/api/missing", "/missing"} {
		if rec := get(path); rec.Code != 404 || strings.Contains(rec.Body.String(), "<title>home</title>") {
			t.Fatalf("must not swallow %s: %d", path, rec.Code)
		}
	}
}
