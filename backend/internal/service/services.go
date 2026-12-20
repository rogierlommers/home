package service

import (
	"context"
	"log/slog"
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
	// Readings closer together than this share one CPU rate: the window is too
	// short to measure, and two open dashboards must not shorten each other's.
	cpuMinWindow = 500 * time.Millisecond
	// A rate over a longer gap than this would be a stale average, not current load.
	cpuMaxWindow = time.Minute
)

// ServiceStats is a resource reading for one running container.
type ServiceStats struct {
	docker.Stats
	// CPUPercent is nil until a recent earlier reading exists to measure against.
	CPUPercent *float64
}

// cpuTracker turns Docker's cumulative CPU counters into rates by remembering
// each container's previous reading. Nothing samples in the background: the
// window is simply the time between two requests for statistics.
type cpuTracker struct {
	mu       sync.Mutex
	readings map[string]cpuReading
}

type cpuReading struct {
	sample  docker.CPUSample
	at      time.Time
	percent *float64
}

// percent returns the CPU rate since the container's previous reading, or nil
// when there is none recent enough.
func (t *cpuTracker) percent(id string, sample docker.CPUSample, now time.Time) *float64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	previous, ok := t.readings[id]
	age := now.Sub(previous.at)
	if ok && age < cpuMinWindow {
		return previous.percent
	}
	var percent *float64
	if ok && age <= cpuMaxWindow {
		if value, known := docker.CPUPercent(previous.sample, sample); known {
			percent = &value
		}
	}
	if t.readings == nil {
		t.readings = map[string]cpuReading{}
	}
	t.readings[id] = cpuReading{sample: sample, at: now, percent: percent}
	return percent
}

// forget drops containers that are no longer running.
func (t *cpuTracker) forget(running map[string]bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for id := range t.readings {
		if !running[id] {
			delete(t.readings, id)
		}
	}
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

	containers, err := s.docker.ListContainers(ctx)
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
	if host, err := s.docker.Info(ctx); err == nil {
		overview.Host = &host
	} else {
		slog.Debug("docker host info unavailable", "error", err)
	}
	return overview, nil
}

// ListServiceStats takes a resource reading for every running container, keyed by container ID.
// Containers that stop or fail mid-reading are left out rather than failing the whole request.
// CPU usage is measured between calls, so the first reading of a container has none.
func (s *Service) ListServiceStats(ctx context.Context) (map[string]ServiceStats, error) {
	ctx, cancel := context.WithTimeout(ctx, dockerStatsTimeout)
	defer cancel()

	containers, err := s.docker.ListContainers(ctx)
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
			percent := s.cpu.percent(id, reading.CPU, time.Now())
			mu.Lock()
			stats[id] = ServiceStats{Stats: reading, CPUPercent: percent}
			mu.Unlock()
		}(container.ID)
	}
	wg.Wait()
	s.cpu.forget(running)
	return stats, nil
}

// ServiceLogs returns the most recent log lines of one container.
func (s *Service) ServiceLogs(ctx context.Context, id string, tail int) ([]docker.LogLine, error) {
	ctx, cancel := context.WithTimeout(ctx, dockerLogsTimeout)
	defer cancel()
	return s.docker.Logs(ctx, id, tail)
}
