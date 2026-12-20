package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"home/internal/config"
	"home/internal/mailer"
	"home/internal/repository"
	"home/internal/service"

	"github.com/gin-gonic/gin"
)

func newServicesTestRouter(t *testing.T, dockerHost string) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	cfg := config.Config{DockerHost: dockerHost}
	svc := service.New(repository.NewMemoryStore(), mailer.DisabledSender{}, cfg)
	t.Cleanup(svc.Close)
	router := gin.New()
	Register(router, svc, cfg)
	return router
}

func newFakeDocker(t *testing.T, handler http.HandlerFunc) string {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return strings.Replace(server.URL, "http://", "tcp://", 1)
}

func TestServicesHandlers(t *testing.T) {
	var writes, statsCalls atomic.Int32
	host := newFakeDocker(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writes.Add(1)
		}
		switch r.URL.Path {
		case "/containers/json":
			_, _ = w.Write([]byte(`[
				{"Id":"stopped1","Names":["/alpha"],"Image":"job","State":"exited","Status":"Exited (0) 2 days ago","Created":1700000000},
				{"Id":"running2","Names":["/zeta"],"Image":"nginx","State":"running","Status":"Up 1 hour","Created":1700000000},
				{"Id":"running1","Names":["/beta"],"Image":"redis","State":"running","Status":"Up 1 hour (unhealthy)","Created":1700000000}
			]`))
		case "/info":
			_, _ = w.Write([]byte(`{"Name":"nas","ServerVersion":"29.1.0","NCPU":8,"MemTotal":16000000000}`))
		case "/containers/running1/stats":
			// Cumulative counters: each reading uses 100 of the host's 1000 across 2 CPUs.
			n := uint64(statsCalls.Add(1))
			_, _ = fmt.Fprintf(w, `{"cpu_stats":{"cpu_usage":{"total_usage":%d},"system_cpu_usage":%d,"online_cpus":2},
				"memory_stats":{"usage":500,"limit":1000},"pids_stats":{"current":3}}`, n*100, n*1000)
		case "/containers/running2/stats":
			// One failing container must not fail the whole reading.
			w.WriteHeader(http.StatusInternalServerError)
		case "/containers/running1/logs":
			if r.URL.Query().Get("tail") != "5" {
				t.Errorf("tail = %q, want 5", r.URL.Query().Get("tail"))
			}
			w.Header().Set("Content-Type", "application/vnd.docker.raw-stream")
			_, _ = w.Write([]byte("2026-12-20T10:00:00Z <b>hello</b>\nplain\n"))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"no such container"}`))
		}
	})
	router := newServicesTestRouter(t, host)

	rec := performJSONRequest(router, http.MethodGet, "/api/services", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d body=%s", rec.Code, rec.Body.String())
	}
	var list servicesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("unmarshal list: %v", err)
	}
	var names []string
	for _, container := range list.Containers {
		names = append(names, container.Name)
	}
	if got := strings.Join(names, ","); got != "beta,zeta,alpha" {
		t.Fatalf("order = %s, want running containers first, then by name", got)
	}
	if list.Containers[0].Health != "unhealthy" || list.Host == nil || list.Host.CPUs != 8 || list.Host.Name != "nas" {
		t.Fatalf("list = %+v host = %+v", list.Containers[0], list.Host)
	}

	rec = performJSONRequest(router, http.MethodGet, "/api/services/stats", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("stats status = %d body=%s", rec.Code, rec.Body.String())
	}
	var stats servicesStatsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &stats); err != nil {
		t.Fatalf("unmarshal stats: %v", err)
	}
	reading, ok := stats.Stats["running1"]
	if len(stats.Stats) != 1 || !ok || reading.CPUPercent != nil || reading.MemoryUsageBytes != 500 || reading.PIDs != 3 {
		t.Fatalf("first stats = %+v, want a reading without CPU usage", stats.Stats)
	}
	if strings.Contains(rec.Body.String(), "cpu_percent") {
		t.Fatalf("first stats body = %s, want cpu_percent left out", rec.Body.String())
	}

	rec = performJSONRequest(router, http.MethodGet, "/api/services/running1/logs?tail=5", "")
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("logs status = %d cache=%q body=%s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body.String())
	}
	var logs serviceLogsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &logs); err != nil {
		t.Fatalf("unmarshal logs: %v", err)
	}
	if len(logs.Lines) != 2 || logs.Lines[0].Text != "<b>hello</b>" || logs.Lines[0].Timestamp == nil || logs.Lines[1].Timestamp != nil {
		t.Fatalf("logs = %+v", logs.Lines)
	}

	for path, want := range map[string]int{
		"/api/services/unknown/logs":             http.StatusNotFound,
		"/api/services/bad%20id/logs":            http.StatusBadRequest,
		"/api/services/running1/logs?tail=0":     http.StatusBadRequest,
		"/api/services/running1/logs?tail=abc":   http.StatusBadRequest,
		"/api/services/running1/logs?tail=2001":  http.StatusBadRequest,
		"/api/services/running1/logs?since=noon": http.StatusBadRequest,
	} {
		if rec := performJSONRequest(router, http.MethodGet, path, ""); rec.Code != want {
			t.Errorf("GET %s status = %d, want %d body=%s", path, rec.Code, want, rec.Body.String())
		}
	}
	if writes.Load() != 0 {
		t.Fatalf("the services API sent %d non-GET requests to Docker", writes.Load())
	}
}

func TestServicesHandlersWithoutDocker(t *testing.T) {
	// A fixed short path: long temp paths exceed the unix socket address limit.
	router := newServicesTestRouter(t, "unix:///nonexistent-home-test/docker.sock")
	for _, path := range []string{"/api/services", "/api/services/stats", "/api/services/abc/logs"} {
		rec := performJSONRequest(router, http.MethodGet, path, "")
		if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "mount the host's socket") {
			t.Errorf("GET %s = status %d body %q, want 503 with a mount hint", path, rec.Code, rec.Body.String())
		}
	}
}

func TestServicesAreNotPublic(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterPublic(router, nil, config.Config{})
	for _, path := range []string{"/api/services", "/api/services/stats", "/api/services/abc/logs"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("public %s status = %d, want 404", path, rec.Code)
		}
	}
}
