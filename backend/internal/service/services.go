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
	// Each stats call holds a daemon connection for about a second.
	dockerStatsConcurrency = 8
)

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
func (s *Service) ListServiceStats(ctx context.Context) (map[string]docker.Stats, error) {
	ctx, cancel := context.WithTimeout(ctx, dockerStatsTimeout)
	defer cancel()

	containers, err := s.docker.ListContainers(ctx)
	if err != nil {
		return nil, err
	}

	var (
		mu     sync.Mutex
		wg     sync.WaitGroup
		stats  = map[string]docker.Stats{}
		tokens = make(chan struct{}, dockerStatsConcurrency)
	)
	for _, container := range containers {
		if container.State != "running" {
			continue
		}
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
			mu.Lock()
			stats[id] = reading
			mu.Unlock()
		}(container.ID)
	}
	wg.Wait()
	return stats, nil
}

// ServiceLogs returns the most recent log lines of one container.
func (s *Service) ServiceLogs(ctx context.Context, id string, tail int) ([]docker.LogLine, error) {
	ctx, cancel := context.WithTimeout(ctx, dockerLogsTimeout)
	defer cancel()
	return s.docker.Logs(ctx, id, tail)
}
