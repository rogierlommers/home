package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"home/internal/config"
	"home/internal/docker"
	"home/internal/mailer"
	"home/internal/repository"
)

func TestRateTrackerMeasuresBetweenReadings(t *testing.T) {
	var tracker rateTracker
	start := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	// Each step uses 100 of the host's 1000 CPU time across 2 CPUs, and moves 500 and 50 bytes.
	reading := func(n uint64) docker.Stats {
		return docker.Stats{
			CPU:       docker.CPUSample{ContainerUsage: n * 100, SystemUsage: n * 1000, CPUs: 2},
			NetworkRx: n * 500,
			NetworkTx: n * 50,
		}
	}
	check := func(label string, got ServiceRates, cpu, rx, tx float64) {
		t.Helper()
		if got.CPUPercent == nil || got.NetworkRxRate == nil || got.NetworkTxRate == nil {
			t.Fatalf("%s: rates = %+v, want all known", label, got)
		}
		if *got.CPUPercent != cpu || *got.NetworkRxRate != rx || *got.NetworkTxRate != tx {
			t.Fatalf("%s: rates = %v%% %v/s %v/s, want %v%% %v/s %v/s", label,
				*got.CPUPercent, *got.NetworkRxRate, *got.NetworkTxRate, cpu, rx, tx)
		}
	}
	unknown := func(label string, got ServiceRates) {
		t.Helper()
		if got != (ServiceRates{}) {
			t.Fatalf("%s: rates = %+v, want none yet", label, got)
		}
	}

	unknown("first reading", tracker.rates("a", reading(1), start))
	check("second reading", tracker.rates("a", reading(2), start.Add(2*time.Second)), 20, 250, 25)

	// A reading right after another reuses its rates and keeps its baseline.
	check("inside the minimum window", tracker.rates("a", reading(50), start.Add(2*time.Second+rateMinWindow/2)), 20, 250, 25)
	check("third reading", tracker.rates("a", reading(3), start.Add(3*time.Second)), 20, 500, 50)

	// A restarted container starts counting from zero again.
	restarted := reading(4)
	restarted.CPU.ContainerUsage, restarted.NetworkRx = 10, 10
	got := tracker.rates("a", restarted, start.Add(4*time.Second))
	if got.CPUPercent != nil || got.NetworkRxRate != nil || got.NetworkTxRate == nil {
		t.Fatalf("after a restart: rates = %+v, want only the counter that kept growing", got)
	}

	// After a long gap the old baseline is stale.
	late := start.Add(4*time.Second + rateMaxWindow + time.Second)
	unknown("after a long gap", tracker.rates("a", reading(9), late))
	check("after the gap recovered", tracker.rates("a", reading(10), late.Add(time.Second)), 20, 500, 50)

	// A stopped container loses its baseline.
	tracker.forget(map[string]bool{"b": true})
	unknown("after forget", tracker.rates("a", reading(11), late.Add(2*time.Second)))
}

func TestOneRefreshSharesTheContainerListAndHostInfo(t *testing.T) {
	var lists, infos atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/containers/json":
			lists.Add(1)
			_, _ = w.Write([]byte(`[{"Id":"b","Names":["/b"],"State":"exited"},{"Id":"a","Names":["/a"],"State":"exited"}]`))
		case "/info":
			infos.Add(1)
			_, _ = w.Write([]byte(`{"Name":"nas","NCPU":8}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	cfg := config.Config{DockerHost: strings.Replace(server.URL, "http://", "tcp://", 1)}
	svc := New(repository.NewMemoryStore(), mailer.DisabledSender{}, cfg)
	t.Cleanup(svc.Close)

	// The dashboard asks for the list and the statistics at the same time.
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if _, err := svc.ListServiceStats(context.Background()); err != nil {
			t.Errorf("ListServiceStats() error = %v", err)
		}
	}()
	go func() {
		defer wg.Done()
		if _, err := svc.ListServices(context.Background()); err != nil {
			t.Errorf("ListServices() error = %v", err)
		}
	}()
	wg.Wait()
	overview, err := svc.ListServices(context.Background())
	if err != nil {
		t.Fatalf("ListServices() error = %v", err)
	}
	if overview.Host == nil || overview.Host.Name != "nas" || len(overview.Containers) != 2 || overview.Containers[0].Name != "a" {
		t.Fatalf("overview = %+v", overview)
	}
	if lists.Load() != 1 || infos.Load() != 1 {
		t.Fatalf("Docker saw %d list and %d info requests, want 1 of each", lists.Load(), infos.Load())
	}

	// Sorting one caller's copy must not reorder the cached list.
	if cached := svc.dockerCache.containers; cached[0].Name != "b" {
		t.Fatalf("cached list was reordered: %+v", cached)
	}
}
