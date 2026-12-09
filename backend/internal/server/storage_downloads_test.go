package server

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"home/internal/config"
)

func TestStorageDownloadHistoryAndTrustedProxies(t *testing.T) {
	for _, test := range []struct {
		name      string
		proxies   []string
		peer      string
		forwarded string
		wantIP    string
	}{
		{"no proxies trusted", nil, "192.0.2.10:4321", "203.0.113.9", "192.0.2.10"},
		{"trusted Caddy", []string{"192.0.2.10"}, "192.0.2.10:4321", "203.0.113.9", "203.0.113.9"},
		{"untrusted peer", []string{"192.0.2.10"}, "192.0.2.20:4321", "203.0.113.9", "192.0.2.20"},
		{"spoofed leftmost IP", []string{"192.0.2.10"}, "192.0.2.10:4321", "198.51.100.99, 203.0.113.9", "203.0.113.9"},
		{"invalid forwarded IP", []string{"192.0.2.10"}, "192.0.2.10:4321", "not-an-ip", "192.0.2.10"},
		{"IPv6 client", []string{"192.0.2.10"}, "192.0.2.10:4321", "2001:db8::42", "2001:db8::42"},
		{"IPv6 proxy CIDR", []string{"2001:db8::/64"}, "[2001:db8::10]:4321", "203.0.113.9", "203.0.113.9"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			ctx, err := NewHTTPServer(config.Config{
				SQLitePath: filepath.Join(dir, "home.db"), StorageUploadDir: dir,
				TrustedProxies: test.proxies, StorageDownloadHistoryLimit: 2,
			}, "test")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(ctx.Service.Close)
			for _, name := range []string{"note.txt", "photo.png"} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte("hello"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			request := func(path string, headers map[string]string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(http.MethodGet, path, nil)
				req.RemoteAddr = test.peer
				req.Header.Set("X-Forwarded-For", test.forwarded)
				req.Header.Set("X-Real-IP", "198.51.100.200")
				req.Header.Set("User-Agent", "DownloadTest/1.0")
				for key, value := range headers {
					req.Header.Set(key, value)
				}
				rec := httptest.NewRecorder()
				ctx.Server.Handler.ServeHTTP(rec, req)
				return rec
			}
			initial := request("/api/storage/downloads", nil)
			if initial.Code != 200 || initial.Body.String() != `{"limit":2,"downloads":[]}` {
				t.Fatalf("initial history = %d %s", initial.Code, initial.Body.String())
			}
			start := time.Now().UTC()
			full := request("/api/storage/files/note.txt", nil)
			if full.Code != 200 || full.Body.String() != "hello" || full.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("file = %d %s", full.Code, full.Body.String())
			}
			image := request("/api/storage/files/photo.png", nil)
			if image.Code != 200 || image.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("image = %d, headers = %v", image.Code, image.Header())
			}
			if rec := request("/api/storage/files/note.txt", map[string]string{"Range": "bytes=0-1"}); rec.Code != 206 || rec.Body.String() != "he" || rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("range = %d %s", rec.Code, rec.Body.String())
			}
			// Older cached files may still trigger revalidation even after no-store is introduced.
			if rec := request("/api/storage/files/photo.png", map[string]string{"If-Modified-Since": image.Header().Get("Last-Modified")}); rec.Code != 304 || rec.Body.Len() != 0 || rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("revalidation = %d %s, headers = %v", rec.Code, rec.Body.String(), rec.Header())
			}
			for _, check := range []struct {
				path    string
				headers map[string]string
				code    int
			}{
				{"/api/storage/files/missing.txt", nil, 404},
				{"/api/storage/files/note.txt", map[string]string{"Range": "bytes=99-100"}, 416},
				{"/api/storage/files", nil, 200},
			} {
				if rec := request(check.path, check.headers); rec.Code != check.code {
					t.Fatalf("%s = %d, want %d", check.path, rec.Code, check.code)
				}
			}
			rec := request("/api/storage/downloads", nil)
			var history struct {
				Limit     int `json:"limit"`
				Downloads []struct {
					Filename  string    `json:"filename"`
					ClientIP  string    `json:"client_ip"`
					Timestamp time.Time `json:"timestamp"`
					UserAgent string    `json:"user_agent"`
				} `json:"downloads"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &history); err != nil {
				t.Fatal(err)
			}
			if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" || history.Limit != 2 || len(history.Downloads) != 2 {
				t.Fatalf("history = %d %s", rec.Code, rec.Body.String())
			}
			if history.Downloads[0].Filename != "photo.png" || history.Downloads[1].Filename != "note.txt" {
				t.Fatalf("order = %s", rec.Body.String())
			}
			for _, download := range history.Downloads {
				if download.ClientIP != test.wantIP || download.UserAgent != "DownloadTest/1.0" || download.Timestamp.Before(start) || download.Timestamp.After(time.Now()) || download.Timestamp.Location() != time.UTC {
					t.Fatalf("metadata = %+v", download)
				}
			}
		})
	}
}

func TestNewHTTPServerRejectsInvalidTrustedProxies(t *testing.T) {
	if _, err := NewHTTPServer(config.Config{TrustedProxies: []string{"not-an-ip"}}, "test"); err == nil {
		t.Fatal("invalid trusted proxies should fail before starting workers")
	}
}

func TestStorageDownloadExclusionsUseResolvedClientIP(t *testing.T) {
	_, network, err := net.ParseCIDR("192.168.1.0/24")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name      string
		peer      string
		forwarded string
		wantIP    string
	}{
		{"direct internal", "192.168.1.42:4321", "", ""},
		{"direct external", "203.0.113.9:4321", "", "203.0.113.9"},
		{"trusted proxy internal client", "192.0.2.10:4321", "192.168.1.42", ""},
		{"trusted proxy external client", "192.0.2.10:4321", "203.0.113.9", "203.0.113.9"},
		{"untrusted spoofed internal client", "203.0.113.9:4321", "192.168.1.42", "203.0.113.9"},
		{"spoofed leftmost internal client", "192.0.2.10:4321", "192.168.1.42, 203.0.113.9", "203.0.113.9"},
		{"untrusted spoofed external client", "192.168.1.1:4321", "203.0.113.9", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			ctx, err := NewHTTPServer(config.Config{
				SQLitePath: filepath.Join(dir, "home.db"), StorageUploadDir: dir,
				TrustedProxies:               []string{"192.0.2.10"},
				StorageDownloadExcludedCIDRs: []net.IPNet{*network},
			}, "test")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(ctx.Service.Close)
			if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("hello"), 0600); err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodGet, "/api/storage/files/note.txt", nil)
			req.RemoteAddr = test.peer
			req.Header.Set("X-Forwarded-For", test.forwarded)
			rec := httptest.NewRecorder()
			ctx.Server.Handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK || rec.Body.String() != "hello" {
				t.Fatalf("download = %d %q", rec.Code, rec.Body.String())
			}
			downloads, _, err := ctx.Service.StorageDownloads(req.Context())
			if err != nil {
				t.Fatal(err)
			}
			if test.wantIP == "" {
				if len(downloads) != 0 {
					t.Fatalf("excluded download recorded: %v", downloads)
				}
			} else if len(downloads) != 1 || downloads[0].ClientIP != test.wantIP {
				t.Fatalf("downloads = %v, want client IP %s", downloads, test.wantIP)
			}
		})
	}
}

func TestStorageDownloadHistorySurvivesServerRestart(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{
		SQLitePath: filepath.Join(dir, "home.db"), StorageUploadDir: dir,
		StorageDownloadHistoryLimit: 2,
	}
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	first, err := NewHTTPServer(cfg, "test")
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	first.Server.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/storage/files/note.txt", nil))
	if rec.Code != http.StatusOK {
		first.Service.Close()
		t.Fatalf("download = %d", rec.Code)
	}
	before := httptest.NewRecorder()
	first.Server.Handler.ServeHTTP(before, httptest.NewRequest(http.MethodGet, "/api/storage/downloads", nil))
	first.Service.Close()

	second, err := NewHTTPServer(cfg, "test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(second.Service.Close)
	after := httptest.NewRecorder()
	second.Server.Handler.ServeHTTP(after, httptest.NewRequest(http.MethodGet, "/api/storage/downloads", nil))
	if before.Code != http.StatusOK || after.Code != http.StatusOK || before.Body.String() != after.Body.String() {
		t.Fatalf("history changed across restart: before %d %s; after %d %s", before.Code, before.Body.String(), after.Code, after.Body.String())
	}
	var history struct {
		Downloads []struct{ Filename string } `json:"downloads"`
	}
	if err := json.Unmarshal(after.Body.Bytes(), &history); err != nil || len(history.Downloads) != 1 || history.Downloads[0].Filename != "note.txt" {
		t.Fatalf("persisted history = %s, %v", after.Body.String(), err)
	}
}
