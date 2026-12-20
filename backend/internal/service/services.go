package service

import (
	"context"
	"log/slog"
	"slices"
	"sort"
	"sync"
	"time"

	"home/internal/docker"
)

const (
	dockerListTimeout  = 10 * time.Second
	dockerStatsTimeout = 15 * time.Second
	dockerLogsTimeout  = 20 * time.Second
	// Matches the idle connections the Docker client keeps open.
	dockerStatsConcurrency = 8
	// Readings closer together than this share their rates: the window is too
	// short to measure, and two open dashboards must not shorten each other's.
	rateMinWindow = 500 * time.Millisecond
	// A rate over a longer gap than this would be a stale average, not current load.
	rateMaxWindow = time.Minute
	// One dashboard refresh asks for the list and the statistics at the same
	// time; both use the same container list.
	containerListTTL = 2 * time.Second
	// The host's name, version, and size rarely change.
	hostInfoTTL = 10 * time.Minute
)

// ServiceStats is a resource reading for one running container.
type ServiceStats struct {
	docker.Stats
	ServiceRates
}

// ServiceRates are measured between two readings. Each is nil until a recent
// earlier reading exists to measure against.
type ServiceRates struct {
	CPUPercent    *float64
	NetworkRxRate *float64 // bytes per second
	NetworkTxRate *float64 // bytes per second
}

// rateTracker turns Docker's cumulative counters into rates by remembering each
// container's previous reading. Nothing samples in the background: the window
// is simply the time between two requests for statistics.
type rateTracker struct {
	mu       sync.Mutex
	readings map[string]trackedReading
}

type trackedReading struct {
	stats docker.Stats
	at    time.Time
	rates ServiceRates
}

// rates returns the rates since the container's previous reading.
func (t *rateTracker) rates(id string, stats docker.Stats, now time.Time) ServiceRates {
	t.mu.Lock()
	defer t.mu.Unlock()
	previous, ok := t.readings[id]
	age := now.Sub(previous.at)
	if ok && age < rateMinWindow {
		return previous.rates
	}
	var rates ServiceRates
	if ok && age <= rateMaxWindow {
		if value, known := docker.CPUPercent(previous.stats.CPU, stats.CPU); known {
			rates.CPUPercent = &value
		}
		rates.NetworkRxRate = byteRate(previous.stats.NetworkRx, stats.NetworkRx, age)
		rates.NetworkTxRate = byteRate(previous.stats.NetworkTx, stats.NetworkTx, age)
	}
	if t.readings == nil {
		t.readings = map[string]trackedReading{}
	}
	t.readings[id] = trackedReading{stats: stats, at: now, rates: rates}
	return rates
}

// byteRate is nil when the counter went backwards because the container restarted.
func byteRate(previous, current uint64, elapsed time.Duration) *float64 {
	if current < previous {
		return nil
	}
	rate := float64(current-previous) / elapsed.Seconds()
	return &rate
}

// forget drops containers that are no longer running.
func (t *rateTracker) forget(running map[string]bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for id := range t.readings {
		if !running[id] {
			delete(t.readings, id)
		}
	}
}

// dockerCache holds the answers that several requests of one dashboard refresh share.
type dockerCache struct {
	mu           sync.Mutex
	containers   []docker.Container
	containersAt time.Time
	host         *docker.Host
	hostAt       time.Time
}

// listContainers returns the container list, reusing one that is at most
// containerListTTL old. Concurrent callers wait for a single Docker request.
func (s *Service) listContainers(ctx context.Context) ([]docker.Container, error) {
	cache := &s.dockerCache
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.containers == nil || time.Since(cache.containersAt) > containerListTTL {
		containers, err := s.docker.ListContainers(ctx)
		if err != nil {
			return nil, err
		}
		if containers == nil {
			containers = []docker.Container{}
		}
		cache.containers, cache.containersAt = containers, time.Now()
	}
	// Callers sort the list, so each gets a copy.
	return slices.Clone(cache.containers), nil
}

// hostInfo returns the Docker host's facts, asking the daemon at most once per hostInfoTTL.
func (s *Service) hostInfo(ctx context.Context) (*docker.Host, error) {
	cache := &s.dockerCache
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.host == nil || time.Since(cache.hostAt) > hostInfoTTL {
		host, err := s.docker.Info(ctx)
		if err != nil {
			return nil, err
		}
		cache.host, cache.hostAt = &host, time.Now()
	}
	host := *cache.host
	return &host, nil
}

// ServicesOverview lists the containers on the Docker host.
type ServicesOverview struct {
	Host       *docker.Host // nil when the daemon does not expose /info
	Containers []docker.Container
}

// ListServices returns every container on the Docker host, running ones first.
func (s *Service) ListServices(ctx context.Context) (ServicesOverview, error) {
	ctx, cancel := context.WithTimeout(ctx, dockerListTimeout)
	defer cancel()

	containers, err := s.listContainers(ctx)
	if err != nil {
		return ServicesOverview{}, err
	}
	sort.SliceStable(containers, func(i, j int) bool {
		if a, b := containers[i].State == "running", containers[j].State == "running"; a != b {
			return a
		}
		return containers[i].Name < containers[j].Name
	})

	overview := ServicesOverview{Containers: containers}
	// Host facts are a bonus: a restricted socket proxy may only allow container routes.
	if host, err := s.hostInfo(ctx); err == nil {
		overview.Host = host
	} else {
		slog.Debug("docker host info unavailable", "error", err)
	}
	return overview, nil
}

// ListServiceStats takes a resource reading for every running container, keyed by container ID.
// Containers that stop or fail mid-reading are left out rather than failing the whole request.
// Rates are measured between calls, so the first reading of a container has none.
func (s *Service) ListServiceStats(ctx context.Context) (map[string]ServiceStats, error) {
	ctx, cancel := context.WithTimeout(ctx, dockerStatsTimeout)
	defer cancel()

	containers, err := s.listContainers(ctx)
	if err != nil {
		return nil, err
	}

	var (
		mu      sync.Mutex
		wg      sync.WaitGroup
		stats   = map[string]ServiceStats{}
		running = map[string]bool{}
		tokens  = make(chan struct{}, dockerStatsConcurrency)
	)
	for _, container := range containers {
		if container.State != "running" {
			continue
		}
		running[container.ID] = true
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			tokens <- struct{}{}
			defer func() { <-tokens }()
			reading, err := s.docker.ContainerStats(ctx, id)
			if err != nil {
				slog.Debug("docker stats unavailable", "container", id, "error", err)
				return
			}
			rates := s.rates.rates(id, reading, time.Now())
			mu.Lock()
			stats[id] = ServiceStats{Stats: reading, ServiceRates: rates}
			mu.Unlock()
		}(container.ID)
	}
	wg.Wait()
	s.rates.forget(running)
	return stats, nil
}

// ServiceLogs returns the most recent log lines of one container. A non-zero
// since limits them to lines written at or after that time.
func (s *Service) ServiceLogs(ctx context.Context, id string, tail int, since time.Time) ([]docker.LogLine, error) {
	ctx, cancel := context.WithTimeout(ctx, dockerLogsTimeout)
	defer cancel()
	return s.docker.Logs(ctx, id, tail, since)
}
