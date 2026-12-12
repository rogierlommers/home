package httpmiddleware

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestAccessLog(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cases := []struct {
		name      string
		status    int
		wantLevel string
	}{
		{"success", http.StatusOK, "INFO"},
		{"client error", http.StatusNotFound, "WARN"},
		{"server error", http.StatusInternalServerError, "ERROR"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			router := gin.New()
			router.Use(AccessLog(slog.New(slog.NewJSONHandler(&buf, nil))))
			router.GET("/feed", func(c *gin.Context) {
				c.String(tc.status, "hello")
			})

			req := httptest.NewRequest(http.MethodGet, "/feed?token=secret", nil)
			router.ServeHTTP(httptest.NewRecorder(), req)

			if bytes.Contains(buf.Bytes(), []byte("secret")) {
				t.Fatalf("access log leaked the query string: %s", buf.String())
			}
			var entry map[string]any
			if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
				t.Fatalf("decode log line %q: %v", buf.String(), err)
			}
			want := map[string]any{
				"level":  tc.wantLevel,
				"msg":    "http request",
				"method": "GET",
				"path":   "/feed",
				"status": float64(tc.status),
				"bytes":  float64(5),
			}
			for k, v := range want {
				if entry[k] != v {
					t.Errorf("%s = %v, want %v", k, entry[k], v)
				}
			}
			if _, ok := entry["duration"]; !ok {
				t.Error("duration missing")
			}
		})
	}
}
