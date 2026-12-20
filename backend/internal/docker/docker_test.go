package docker

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func frame(stream byte, payload string) string {
	size := len(payload)
	return string([]byte{stream, 0, 0, 0, byte(size >> 24), byte(size >> 16), byte(size >> 8), byte(size)}) + payload
}

func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client, err := New(strings.Replace(server.URL, "http://", "tcp://", 1))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return client
}

func TestNewRejectsUnsupportedHosts(t *testing.T) {
	for _, host := range []string{"ssh://example", "unix://", "tcp://", "://bad"} {
		if _, err := New(host); err == nil {
			t.Errorf("New(%q) error = nil, want error", host)
		}
	}
	for _, host := range []string{"", "unix:///var/run/docker.sock", "tcp://proxy:2375", "http://proxy:2375"} {
		if _, err := New(host); err != nil {
			t.Errorf("New(%q) error = %v", host, err)
		}
	}
}

func TestListContainers(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/containers/json" || r.URL.Query().Get("all") != "true" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		_, _ = w.Write([]byte(`[
			{"Id":"aaaaaaaaaaaaaaaa","Names":["/web"],"Image":"nginx:1","State":"running","Status":"Up 2 hours (healthy)","Created":1700000000,
			 "Labels":{"com.docker.compose.project":"stack","com.docker.compose.service":"web"},
			 "Ports":[{"IP":"0.0.0.0","PrivatePort":80,"PublicPort":8080,"Type":"tcp"},{"IP":"::","PrivatePort":80,"PublicPort":8080,"Type":"tcp"},{"PrivatePort":443,"Type":"tcp"}]},
			{"Id":"bbbbbbbbbbbbbbbb","Names":[],"Image":"job","State":"exited","Status":"Exited (1) 3 days ago","Created":1700000001}
		]`))
	})
	containers, err := client.ListContainers(context.Background())
	if err != nil {
		t.Fatalf("ListContainers() error = %v", err)
	}
	if len(containers) != 2 {
		t.Fatalf("len = %d, want 2", len(containers))
	}
	web := containers[0]
	if web.Name != "web" || web.Health != "healthy" || web.Project != "stack" || web.Service != "web" {
		t.Fatalf("web = %+v", web)
	}
	if len(web.Ports) != 1 || web.Ports[0] != "8080→80/tcp" {
		t.Fatalf("ports = %v, want the published mapping once", web.Ports)
	}
	if job := containers[1]; job.Name != "bbbbbbbbbbbb" || job.Health != "" || job.Ports == nil {
		t.Fatalf("job = %+v", job)
	}
}

func TestContainerStatsMatchesDockerArithmetic(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/containers/abc/stats" || r.URL.Query().Get("stream") != "false" || r.URL.Query().Get("one-shot") != "true" {
			t.Errorf("unexpected request %s", r.URL)
		}
		_, _ = w.Write([]byte(`{
			"cpu_stats":{"cpu_usage":{"total_usage":300},"system_cpu_usage":2000,"online_cpus":4},
			"memory_stats":{"usage":1000,"limit":4000,"stats":{"inactive_file":250}},
			"pids_stats":{"current":7},
			"networks":{"eth0":{"rx_bytes":10,"tx_bytes":20},"eth1":{"rx_bytes":1,"tx_bytes":2}}
		}`))
	})
	stats, err := client.ContainerStats(context.Background(), "abc")
	if err != nil {
		t.Fatalf("ContainerStats() error = %v", err)
	}
	cpu := CPUSample{ContainerUsage: 300, SystemUsage: 2000, CPUs: 4}
	want := Stats{CPU: cpu, MemoryUsage: 750, MemoryLimit: 4000, NetworkRx: 11, NetworkTx: 22, PIDs: 7}
	if stats != want {
		t.Fatalf("stats = %+v, want %+v", stats, want)
	}
}

func TestCPUPercentMatchesDockerArithmetic(t *testing.T) {
	previous := CPUSample{ContainerUsage: 100, SystemUsage: 1000, CPUs: 4}
	current := CPUSample{ContainerUsage: 300, SystemUsage: 2000, CPUs: 4}
	if got, ok := CPUPercent(previous, current); !ok || got != 80 {
		t.Fatalf("CPUPercent() = %v, %v, want 80, true", got, ok)
	}
	if got, ok := CPUPercent(previous, CPUSample{ContainerUsage: 100, SystemUsage: 2000, CPUs: 4}); !ok || got != 0 {
		t.Fatalf("idle CPUPercent() = %v, %v, want 0, true", got, ok)
	}
	for name, sample := range map[string]CPUSample{
		"no host counter":     {ContainerUsage: 300, CPUs: 4},
		"host counter stuck":  {ContainerUsage: 300, SystemUsage: 1000, CPUs: 4},
		"container restarted": {ContainerUsage: 50, SystemUsage: 2000, CPUs: 4},
		"no cpu count":        {ContainerUsage: 300, SystemUsage: 2000},
	} {
		if _, ok := CPUPercent(previous, sample); ok {
			t.Errorf("%s: CPUPercent() reported a rate", name)
		}
	}
}

func TestLogsDemultiplexesStreamsAndStripsEscapes(t *testing.T) {
	body := frame(1, "2026-12-20T10:00:00.5Z \x1b[32mready\x1b[0m\n") +
		// One line split across two frames, interleaved with stderr.
		frame(1, "2026-12-20T10:00:01Z first ") +
		frame(2, "2026-12-20T10:00:02Z boom\r\n") +
		frame(1, "half\n2026-12-20T10:00:03Z\n") +
		frame(1, "no timestamp here")
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if r.URL.Path != "/containers/web/logs" || query.Get("tail") != "50" || query.Get("stdout") != "true" || query.Get("stderr") != "true" || query.Has("since") {
			t.Errorf("unexpected request %s", r.URL)
		}
		w.Header().Set("Content-Type", "application/vnd.docker.multiplexed-stream")
		_, _ = w.Write([]byte(body))
	})
	lines, err := client.Logs(context.Background(), "web", 50, time.Time{})
	if err != nil {
		t.Fatalf("Logs() error = %v", err)
	}
	type summary struct{ stream, text string }
	var got []summary
	for _, line := range lines {
		got = append(got, summary{line.Stream, line.Text})
	}
	want := []summary{
		{"stdout", "ready"},
		{"stderr", "boom"},
		{"stdout", "first half"},
		{"stdout", ""},
		{"stdout", "no timestamp here"},
	}
	if len(got) != len(want) {
		t.Fatalf("lines = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("line %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if lines[0].Timestamp.IsZero() || lines[0].Timestamp.Nanosecond() != 500_000_000 {
		t.Fatalf("timestamp = %v", lines[0].Timestamp)
	}
	if !lines[4].Timestamp.IsZero() {
		t.Fatalf("line without timestamp parsed one: %v", lines[4].Timestamp)
	}
}

func TestLogsSincePassesNanosecondPrecision(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("since"); got != "1798020000.000000500" {
			t.Errorf("since = %q, want 1798020000.000000500", got)
		}
		w.Header().Set("Content-Type", "application/vnd.docker.raw-stream")
	})
	since := time.Unix(1798020000, 500)
	if _, err := client.Logs(context.Background(), "web", 10, since); err != nil {
		t.Fatalf("Logs() error = %v", err)
	}
}

func TestLogsReadsRawTTYStreams(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.docker.raw-stream")
		_, _ = w.Write([]byte("2026-12-20T10:00:00Z one\r\n2026-12-20T10:00:01Z two\r\n"))
	})
	lines, err := client.Logs(context.Background(), "tty", 10, time.Time{})
	if err != nil {
		t.Fatalf("Logs() error = %v", err)
	}
	if len(lines) != 2 || lines[0].Text != "one" || lines[1].Text != "two" || lines[1].Stream != "stdout" {
		t.Fatalf("lines = %+v", lines)
	}
}

func TestLogsDetectsUnlabelledMultiplexedStreams(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write([]byte(frame(2, "old daemon\n")))
	})
	lines, err := client.Logs(context.Background(), "old", 10, time.Time{})
	if err != nil || len(lines) != 1 || lines[0].Stream != "stderr" || lines[0].Text != "old daemon" {
		t.Fatalf("lines = %+v, err = %v", lines, err)
	}
}

func TestInvalidContainerReferencesNeverReachDocker(t *testing.T) {
	client := newTestClient(t, func(http.ResponseWriter, *http.Request) {
		t.Error("request reached the daemon")
	})
	for _, id := range []string{"", "../info", "a/b", "a?b=c", "a b", ".hidden", strings.Repeat("a", 129)} {
		if _, err := client.Logs(context.Background(), id, 10, time.Time{}); !errors.Is(err, ErrInvalidID) {
			t.Errorf("Logs(%q) error = %v, want ErrInvalidID", id, err)
		}
		if _, err := client.ContainerStats(context.Background(), id); !errors.Is(err, ErrInvalidID) {
			t.Errorf("ContainerStats(%q) error = %v, want ErrInvalidID", id, err)
		}
	}
}

func TestErrorsAreClassified(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "missing") {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"No such container: missing"}`))
			return
		}
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"blocked by proxy"}`))
	})
	if _, err := client.Logs(context.Background(), "missing", 10, time.Time{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing container error = %v, want ErrNotFound", err)
	}
	_, err := client.ListContainers(context.Background())
	if err == nil || errors.Is(err, ErrUnavailable) || !strings.Contains(err.Error(), "blocked by proxy") {
		t.Fatalf("forbidden error = %v", err)
	}

	missing, err := New("unix:///nonexistent-home-test/docker.sock")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	_, err = missing.ListContainers(context.Background())
	if !errors.Is(err, ErrUnavailable) || !strings.Contains(err.Error(), "mount") {
		t.Fatalf("missing socket error = %v, want ErrUnavailable with a mount hint", err)
	}
}
