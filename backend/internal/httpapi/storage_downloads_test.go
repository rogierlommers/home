package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"home/internal/config"
	"home/internal/repository"
	"home/internal/service"

	"github.com/gin-gonic/gin"
)

type cancelOnWriteRecorder struct {
	*httptest.ResponseRecorder
	cancel context.CancelFunc
}

func (w cancelOnWriteRecorder) Write(body []byte) (int, error) {
	n, err := w.ResponseRecorder.Write(body)
	w.cancel()
	return n, err
}

func TestStorageDownloadRecordsAfterRequestCancellation(t *testing.T) {
	store, err := repository.NewSQLiteStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{StorageUploadDir: t.TempDir()}
	if err := os.WriteFile(filepath.Join(cfg.StorageUploadDir, "note.txt"), []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	svc := service.New(store, nil, cfg)
	t.Cleanup(svc.Close)
	router := gin.New()
	Register(router, svc, cfg)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rec := cancelOnWriteRecorder{httptest.NewRecorder(), cancel}
	req := httptest.NewRequest(http.MethodGet, "/api/storage/files/note.txt", nil).WithContext(ctx)
	router.ServeHTTP(rec, req)
	if ctx.Err() != context.Canceled || rec.Code != http.StatusOK || rec.Body.String() != "hello" {
		t.Fatalf("file response = %d %s, context = %v", rec.Code, rec.Body.String(), ctx.Err())
	}
	entries, _, err := svc.StorageDownloads(context.Background())
	if err != nil || len(entries) != 1 || entries[0].Filename != "note.txt" {
		t.Fatalf("history after canceled request = %v, %v", entries, err)
	}
}

func TestStorageDownloadDatabaseFailure(t *testing.T) {
	store, err := repository.NewSQLiteStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{StorageUploadDir: t.TempDir()}
	if err := os.WriteFile(filepath.Join(cfg.StorageUploadDir, "note.txt"), []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	svc := service.New(store, nil, cfg)
	t.Cleanup(svc.Close)
	router := gin.New()
	Register(router, svc, cfg)
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordStorageDownload(context.Background(), service.StorageDownload{Filename: "note.txt"}); err == nil {
		t.Fatal("record should propagate database error")
	}
	rec := performJSONRequest(router, http.MethodGet, "/api/storage/downloads", "")
	if rec.Code != http.StatusInternalServerError || rec.Body.String() != `{"error":"failed to list downloads"}` || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("history error = %d %s, headers = %v", rec.Code, rec.Body.String(), rec.Header())
	}
	// History failure must not corrupt a successful file response already sent to the client.
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/storage/files/note.txt", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "hello" {
		t.Fatalf("file response = %d %s", rec.Code, rec.Body.String())
	}
}
