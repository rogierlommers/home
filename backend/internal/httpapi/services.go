package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"home/internal/docker"

	"github.com/gin-gonic/gin"
)

const defaultServiceLogTail = 200

type serviceHostResponse struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	CPUs        int    `json:"cpus"`
	MemoryBytes uint64 `json:"memory_bytes"`
}

type serviceContainerResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Image     string    `json:"image"`
	State     string    `json:"state"`
	Status    string    `json:"status"`
	Health    string    `json:"health,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	Project   string    `json:"project,omitempty"`
	Service   string    `json:"service,omitempty"`
	Ports     []string  `json:"ports"`
}

type servicesResponse struct {
	Host       *serviceHostResponse       `json:"host,omitempty"`
	Containers []serviceContainerResponse `json:"containers"`
}

type serviceStatsResponse struct {
	// Absent until a second reading gives a window to measure CPU usage over.
	CPUPercent       *float64 `json:"cpu_percent,omitempty"`
	MemoryUsageBytes uint64   `json:"memory_usage_bytes"`
	MemoryLimitBytes uint64   `json:"memory_limit_bytes"`
	NetworkRxBytes   uint64   `json:"network_rx_bytes"`
	NetworkTxBytes   uint64   `json:"network_tx_bytes"`
	// The network rates are absent whenever cpu_percent can be.
	NetworkRxBytesPerSecond *float64 `json:"network_rx_bytes_per_second,omitempty"`
	NetworkTxBytesPerSecond *float64 `json:"network_tx_bytes_per_second,omitempty"`
	PIDs                    uint64   `json:"pids"`
}

type servicesStatsResponse struct {
	Stats map[string]serviceStatsResponse `json:"stats"`
}

type serviceLogLineResponse struct {
	Stream    string     `json:"stream"`
	Timestamp *time.Time `json:"timestamp,omitempty"`
	Text      string     `json:"text"`
}

type serviceLogsResponse struct {
	Lines []serviceLogLineResponse `json:"lines"`
}

// dockerError maps Docker client failures onto API responses.
func dockerError(c *gin.Context, action string, err error) {
	switch {
	case errors.Is(err, docker.ErrUnavailable):
		// The wrapped message says what to fix (missing mount, socket permissions).
		c.JSON(http.StatusServiceUnavailable, apiErrorResponse{Error: err.Error()})
	case errors.Is(err, docker.ErrInvalidID):
		c.JSON(http.StatusBadRequest, apiErrorResponse{Error: "invalid container id"})
	case errors.Is(err, docker.ErrNotFound):
		c.JSON(http.StatusNotFound, apiErrorResponse{Error: "container not found"})
	default:
		slog.Warn("docker request failed", "action", action, "error", err)
		c.JSON(http.StatusBadGateway, apiErrorResponse{Error: "failed to " + action})
	}
}

// listServices godoc
// @Summary List Docker containers on the host
// @Description Every container known to the Docker daemon, running ones first. Host facts are omitted when the daemon does not expose them.
// @Tags services
// @Produce json
// @Success 200 {object} servicesResponse
// @Failure 502 {object} apiErrorResponse
// @Failure 503 {object} apiErrorResponse
// @Router /api/services [get]
func (h handlers) listServices(c *gin.Context) {
	overview, err := h.svc.ListServices(c.Request.Context())
	if err != nil {
		dockerError(c, "list services", err)
		return
	}
	resp := servicesResponse{Containers: make([]serviceContainerResponse, len(overview.Containers))}
	if overview.Host != nil {
		resp.Host = &serviceHostResponse{
			Name:        overview.Host.Name,
			Version:     overview.Host.Version,
			CPUs:        overview.Host.CPUs,
			MemoryBytes: overview.Host.MemoryBytes,
		}
	}
	for i, container := range overview.Containers {
		resp.Containers[i] = serviceContainerResponse{
			ID:        container.ID,
			Name:      container.Name,
			Image:     container.Image,
			State:     container.State,
			Status:    container.Status,
			Health:    container.Health,
			CreatedAt: container.Created,
			Project:   container.Project,
			Service:   container.Service,
			Ports:     container.Ports,
		}
	}
	c.JSON(http.StatusOK, resp)
}

// listServiceStats godoc
// @Summary Resource usage of running containers
// @Description CPU, memory, network and process counts keyed by container ID. Docker samples each container for about a second, so this is slower than the list.
// @Tags services
// @Produce json
// @Success 200 {object} servicesStatsResponse
// @Failure 502 {object} apiErrorResponse
// @Failure 503 {object} apiErrorResponse
// @Router /api/services/stats [get]
func (h handlers) listServiceStats(c *gin.Context) {
	stats, err := h.svc.ListServiceStats(c.Request.Context())
	if err != nil {
		dockerError(c, "load service statistics", err)
		return
	}
	resp := servicesStatsResponse{Stats: make(map[string]serviceStatsResponse, len(stats))}
	for id, reading := range stats {
		resp.Stats[id] = serviceStatsResponse{
			CPUPercent:              reading.CPUPercent,
			MemoryUsageBytes:        reading.MemoryUsage,
			MemoryLimitBytes:        reading.MemoryLimit,
			NetworkRxBytes:          reading.NetworkRx,
			NetworkTxBytes:          reading.NetworkTx,
			NetworkRxBytesPerSecond: reading.NetworkRxRate,
			NetworkTxBytesPerSecond: reading.NetworkTxRate,
			PIDs:                    reading.PIDs,
		}
	}
	c.JSON(http.StatusOK, resp)
}

// getServiceLogs godoc
// @Summary Recent log lines of one container
// @Description The last lines of stdout and stderr, oldest first, with terminal escape sequences removed. With since, only lines written at or after that time, so a line stamped exactly since is returned again.
// @Tags services
// @Produce json
// @Param id path string true "Container ID or name"
// @Param tail query int false "Number of lines, 1-2000 (default 200)"
// @Param since query string false "RFC 3339 time; only return lines written at or after it"
// @Success 200 {object} serviceLogsResponse
// @Failure 400 {object} apiErrorResponse
// @Failure 404 {object} apiErrorResponse
// @Failure 502 {object} apiErrorResponse
// @Failure 503 {object} apiErrorResponse
// @Router /api/services/{id}/logs [get]
func (h handlers) getServiceLogs(c *gin.Context) {
	tail := defaultServiceLogTail
	if raw := c.Query("tail"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > docker.MaxLogTail {
			c.JSON(http.StatusBadRequest, apiErrorResponse{Error: "tail must be between 1 and " + strconv.Itoa(docker.MaxLogTail)})
			return
		}
		tail = parsed
	}
	var since time.Time
	if raw := c.Query("since"); raw != "" {
		parsed, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, apiErrorResponse{Error: "since must be an RFC 3339 time"})
			return
		}
		since = parsed
	}
	lines, err := h.svc.ServiceLogs(c.Request.Context(), c.Param("id"), tail, since)
	if err != nil {
		dockerError(c, "load service logs", err)
		return
	}
	resp := serviceLogsResponse{Lines: make([]serviceLogLineResponse, len(lines))}
	for i, line := range lines {
		resp.Lines[i] = serviceLogLineResponse{Stream: line.Stream, Text: line.Text}
		if !line.Timestamp.IsZero() {
			timestamp := line.Timestamp
			resp.Lines[i].Timestamp = &timestamp
		}
	}
	// Logs can contain secrets; never let an intermediary keep a copy.
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, resp)
}
