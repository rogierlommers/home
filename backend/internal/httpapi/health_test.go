package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"home/internal/config"

	"github.com/gin-gonic/gin"
)

func TestPublicHealthEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	RegisterPublic(router, nil, config.Config{})

	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var resp healthResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	if resp.Status != "ok" {
		t.Fatalf("status field = %q, want %q", resp.Status, "ok")
	}
}

func TestUptimeEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router, _ := newAPITestRouter(t)

	rec := performJSONRequest(router, http.MethodGet, "/api/uptime", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var resp uptimeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.UptimeSeconds < 0 || resp.StartedAt.IsZero() || resp.StartedAt.After(time.Now()) {
		t.Fatalf("uptime response = %+v", resp)
	}
}

func TestUptimeIsNotPublic(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterPublic(router, nil, config.Config{})

	req := httptest.NewRequest(http.MethodGet, "/api/uptime", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("public /api/uptime status = %d, want 404", rec.Code)
	}
}
