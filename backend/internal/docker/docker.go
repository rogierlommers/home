// Package docker is a small read-only client for the Docker Engine API.
//
// It only issues GET requests: listing containers, one-shot statistics, and log
// tails. It deliberately avoids the full Docker SDK and its dependency tree.
package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// DefaultHost is the conventional location of the Docker socket.
const DefaultHost = "unix:///var/run/docker.sock"

const (
	maxJSONBytes = 8 << 20
	maxLogBytes  = 4 << 20
	// MaxLogTail is the largest number of log lines a single request returns.
	MaxLogTail = 2000
)

var (
	// ErrUnavailable means the Docker daemon could not be reached at all.
	ErrUnavailable = errors.New("docker is unavailable")
	// ErrNotFound means Docker does not know the requested container.
	ErrNotFound = errors.New("container not found")
	// ErrInvalidID means the container reference is not a valid ID or name.
	ErrInvalidID = errors.New("invalid container id")

	containerRef = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)
	// CSI sequences (colors, cursor movement) and OSC sequences (titles, links).
	ansiEscape = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]|\x1b\\][^\x07\x1b]*(?:\x07|\x1b\\\\)")
)

// Client talks to one Docker daemon.
type Client struct {
	host    string
	baseURL string
	http    *http.Client
}

// Container is the subset of container metadata the dashboard shows.
type Container struct {
	ID      string
	Name    string
	Image   string
	State   string // running, exited, paused, restarting, created, dead
	Status  string // human-readable, e.g. "Up 3 days (healthy)"
	Health  string // healthy, unhealthy, starting, or empty without a health check
	Created time.Time
	Project string // Compose project, when started by Compose
	Service string // Compose service, when started by Compose
	Ports   []string
}

// Stats is a point-in-time resource reading for one running container.
type Stats struct {
	CPU         CPUSample
	MemoryUsage uint64
	MemoryLimit uint64
	NetworkRx   uint64
	NetworkTx   uint64
	PIDs        uint64
}

// CPUSample holds the cumulative CPU counters of one reading. A rate needs two
// of them; see CPUPercent.
type CPUSample struct {
	ContainerUsage uint64 // CPU time the container has used, in nanoseconds
	SystemUsage    uint64 // CPU time the whole host has used, in nanoseconds
	CPUs           uint64
}

// CPUPercent is the container's CPU usage between two samples, where 100 is one
// full core, as in `docker stats`. It reports false when the samples cannot be
// compared: no host counter (as on Windows), or counters that went backwards
// because the container restarted.
func CPUPercent(previous, current CPUSample) (float64, bool) {
	if current.CPUs == 0 || current.SystemUsage <= previous.SystemUsage || current.ContainerUsage < previous.ContainerUsage {
		return 0, false
	}
	usage := float64(current.ContainerUsage - previous.ContainerUsage)
	system := float64(current.SystemUsage - previous.SystemUsage)
	return usage / system * float64(current.CPUs) * 100, true
}

// Host describes the machine the daemon runs on.
type Host struct {
	Name        string
	Version     string
	CPUs        int
	MemoryBytes uint64
}

// LogLine is one line of container output.
type LogLine struct {
	Stream    string // stdout or stderr
	Timestamp time.Time
	Text      string
}

// New builds a client for a DOCKER_HOST-style address: unix:///path, tcp://host:port,
// or http(s)://host:port. An empty host means DefaultHost.
func New(host string) (*Client, error) {
	host = strings.TrimSpace(host)
	if host == "" {
		host = DefaultHost
	}
	parsed, err := url.Parse(host)
	if err != nil {
		return nil, fmt.Errorf("invalid docker host %q: %w", host, err)
	}
	transport := &http.Transport{
		MaxIdleConns:          8,
		IdleConnTimeout:       30 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
	}
	client := &Client{host: host, http: &http.Client{Transport: transport}}
	switch parsed.Scheme {
	case "unix":
		path := parsed.Path
		if path == "" {
			return nil, fmt.Errorf("invalid docker host %q: missing socket path", host)
		}
		transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "unix", path)
		}
		client.baseURL = "http://docker"
	case "tcp", "http":
		if parsed.Host == "" {
			return nil, fmt.Errorf("invalid docker host %q: missing host", host)
		}
		client.baseURL = "http://" + parsed.Host
	case "https":
		if parsed.Host == "" {
			return nil, fmt.Errorf("invalid docker host %q: missing host", host)
		}
		client.baseURL = "https://" + parsed.Host
	default:
		return nil, fmt.Errorf("invalid docker host %q: expected unix://, tcp://, http:// or https://", host)
	}
	return client, nil
}

// ValidID reports whether ref is safe to use as a container ID or name in a request path.
func ValidID(ref string) bool {
	return containerRef.MatchString(ref)
}

func (c *Client) get(ctx context.Context, path string, query url.Values) (*http.Response, error) {
	target := c.baseURL + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, c.unavailable(err)
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return resp, nil
	}
	defer resp.Body.Close()
	var body struct {
		Message string `json:"message"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&body)
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	return nil, fmt.Errorf("docker API %s returned %d: %s", path, resp.StatusCode, body.Message)
}

// unavailable explains a transport failure in terms the operator can act on.
func (c *Client) unavailable(err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%w: no Docker socket at %s; mount the host's socket into the container", ErrUnavailable, c.host)
	case errors.Is(err, fs.ErrPermission):
		return fmt.Errorf("%w: permission denied on %s; add the socket's group to the container user", ErrUnavailable, c.host)
	default:
		return fmt.Errorf("%w: cannot reach Docker at %s", ErrUnavailable, c.host)
	}
}

func (c *Client) getJSON(ctx context.Context, path string, query url.Values, out any) error {
	resp, err := c.get(ctx, path, query)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxJSONBytes)).Decode(out); err != nil {
		return fmt.Errorf("decode docker API %s response: %w", path, err)
	}
	return nil
}

// Info returns basic facts about the Docker host.
func (c *Client) Info(ctx context.Context) (Host, error) {
	var raw struct {
		Name          string
		ServerVersion string
		NCPU          int
		MemTotal      uint64
	}
	if err := c.getJSON(ctx, "/info", nil, &raw); err != nil {
		return Host{}, err
	}
	return Host{Name: raw.Name, Version: raw.ServerVersion, CPUs: raw.NCPU, MemoryBytes: raw.MemTotal}, nil
}

// ListContainers returns every container on the host, including stopped ones.
func (c *Client) ListContainers(ctx context.Context) ([]Container, error) {
	var raw []struct {
		ID      string `json:"Id"`
		Names   []string
		Image   string
		State   string
		Status  string
		Created int64
		Labels  map[string]string
		Ports   []struct {
			PrivatePort int
			PublicPort  int
			Type        string
		}
	}
	if err := c.getJSON(ctx, "/containers/json", url.Values{"all": {"true"}}, &raw); err != nil {
		return nil, err
	}
	containers := make([]Container, 0, len(raw))
	for _, item := range raw {
		name := item.ID
		if len(name) > 12 {
			name = name[:12]
		}
		if len(item.Names) > 0 {
			name = strings.TrimPrefix(item.Names[0], "/")
		}
		container := Container{
			ID:      item.ID,
			Name:    name,
			Image:   item.Image,
			State:   item.State,
			Status:  item.Status,
			Health:  healthFromStatus(item.Status),
			Created: time.Unix(item.Created, 0).UTC(),
			Project: item.Labels["com.docker.compose.project"],
			Service: item.Labels["com.docker.compose.service"],
			Ports:   []string{},
		}
		// Published ports are listed once per host address family; show each mapping once.
		seen := map[string]bool{}
		for _, port := range item.Ports {
			if port.PublicPort == 0 {
				continue
			}
			label := fmt.Sprintf("%d→%d/%s", port.PublicPort, port.PrivatePort, port.Type)
			if !seen[label] {
				seen[label] = true
				container.Ports = append(container.Ports, label)
			}
		}
		sort.Strings(container.Ports)
		containers = append(containers, container)
	}
	return containers, nil
}

func healthFromStatus(status string) string {
	switch {
	case strings.Contains(status, "(healthy)"):
		return "healthy"
	case strings.Contains(status, "(unhealthy)"):
		return "unhealthy"
	case strings.Contains(status, "(health: starting)"):
		return "starting"
	default:
		return ""
	}
}

// ContainerStats takes one resource reading. It asks for a one-shot sample, so
// Docker answers at once instead of waiting a second for a second CPU sample;
// the caller derives the CPU rate from two readings with CPUPercent. Daemons
// older than API 1.41 ignore one-shot and take about a second.
func (c *Client) ContainerStats(ctx context.Context, id string) (Stats, error) {
	if !ValidID(id) {
		return Stats{}, ErrInvalidID
	}
	var raw statsResponse
	if err := c.getJSON(ctx, "/containers/"+id+"/stats", url.Values{"stream": {"false"}, "one-shot": {"true"}}, &raw); err != nil {
		return Stats{}, err
	}
	return raw.stats(), nil
}

type cpuStats struct {
	CPUUsage struct {
		TotalUsage  uint64   `json:"total_usage"`
		PercpuUsage []uint64 `json:"percpu_usage"`
	} `json:"cpu_usage"`
	SystemCPUUsage uint64 `json:"system_cpu_usage"`
	OnlineCPUs     uint64 `json:"online_cpus"`
}

type statsResponse struct {
	CPUStats    cpuStats `json:"cpu_stats"`
	MemoryStats struct {
		Usage uint64            `json:"usage"`
		Limit uint64            `json:"limit"`
		Stats map[string]uint64 `json:"stats"`
	} `json:"memory_stats"`
	PIDsStats struct {
		Current uint64 `json:"current"`
	} `json:"pids_stats"`
	Networks map[string]struct {
		RxBytes uint64 `json:"rx_bytes"`
		TxBytes uint64 `json:"tx_bytes"`
	} `json:"networks"`
}

// stats applies the same arithmetic as `docker stats`.
func (r statsResponse) stats() Stats {
	out := Stats{MemoryLimit: r.MemoryStats.Limit, PIDs: r.PIDsStats.Current}

	out.CPU = CPUSample{
		ContainerUsage: r.CPUStats.CPUUsage.TotalUsage,
		SystemUsage:    r.CPUStats.SystemCPUUsage,
		CPUs:           r.CPUStats.OnlineCPUs,
	}
	if out.CPU.CPUs == 0 {
		out.CPU.CPUs = uint64(len(r.CPUStats.CPUUsage.PercpuUsage))
	}

	// Page cache is reclaimable, so it is not counted as the container's usage.
	// cgroup v2 reports it as inactive_file, cgroup v1 as total_inactive_file.
	cache := r.MemoryStats.Stats["inactive_file"]
	if v1, ok := r.MemoryStats.Stats["total_inactive_file"]; ok {
		cache = v1
	}
	out.MemoryUsage = r.MemoryStats.Usage
	if cache < out.MemoryUsage {
		out.MemoryUsage -= cache
	}

	for _, network := range r.Networks {
		out.NetworkRx += network.RxBytes
		out.NetworkTx += network.TxBytes
	}
	return out
}

// Logs returns the last tail lines of a container's stdout and stderr, oldest first.
// A non-zero since limits them to lines written at or after that time, so a line
// stamped exactly since is returned again.
func (c *Client) Logs(ctx context.Context, id string, tail int, since time.Time) ([]LogLine, error) {
	if !ValidID(id) {
		return nil, ErrInvalidID
	}
	if tail <= 0 || tail > MaxLogTail {
		tail = MaxLogTail
	}
	query := url.Values{
		"stdout":     {"true"},
		"stderr":     {"true"},
		"timestamps": {"true"},
		"tail":       {strconv.Itoa(tail)},
	}
	if !since.IsZero() {
		// Docker takes UNIX seconds with an optional nanosecond fraction.
		query.Set("since", fmt.Sprintf("%d.%09d", since.Unix(), since.Nanosecond()))
	}
	resp, err := c.get(ctx, "/containers/"+id+"/logs", query)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxLogBytes))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("read docker logs: %w", err)
	}

	var lines []LogLine
	switch contentType := resp.Header.Get("Content-Type"); {
	case strings.Contains(contentType, "multiplexed-stream"):
		lines = demultiplex(data)
	case strings.Contains(contentType, "raw-stream"):
		lines = splitLines(nil, "stdout", data)
	case looksMultiplexed(data):
		// Daemons older than API 1.42 do not label the stream format.
		lines = demultiplex(data)
	default:
		lines = splitLines(nil, "stdout", data)
	}
	// The byte cap can cut into the oldest lines; the newest ones are what matter.
	if len(lines) > tail {
		lines = lines[len(lines)-tail:]
	}
	return lines, nil
}

func looksMultiplexed(data []byte) bool {
	return len(data) >= 8 && data[0] <= 2 && data[1] == 0 && data[2] == 0 && data[3] == 0
}

// demultiplex decodes Docker's framed stream: an 8-byte header holding the
// stream number and a big-endian payload length, followed by the payload.
// Containers without a TTY use this format so stdout and stderr stay separate.
func demultiplex(data []byte) []LogLine {
	var lines []LogLine
	pending := map[string][]byte{}
	for len(data) >= 8 {
		stream := "stdout"
		if data[0] == 2 {
			stream = "stderr"
		}
		size := int(uint32(data[4])<<24 | uint32(data[5])<<16 | uint32(data[6])<<8 | uint32(data[7]))
		data = data[8:]
		if size > len(data) {
			size = len(data) // truncated by the byte cap
		}
		chunk := append(pending[stream], data[:size]...)
		data = data[size:]
		// A frame may end mid-line; keep the remainder for the stream's next frame.
		if cut := strings.LastIndexByte(string(chunk), '\n'); cut >= 0 {
			lines = splitLines(lines, stream, chunk[:cut])
			pending[stream] = append([]byte(nil), chunk[cut+1:]...)
		} else {
			pending[stream] = chunk
		}
	}
	for _, stream := range []string{"stdout", "stderr"} {
		if len(pending[stream]) > 0 {
			lines = splitLines(lines, stream, pending[stream])
		}
	}
	return lines
}

func splitLines(lines []LogLine, stream string, data []byte) []LogLine {
	text := strings.TrimSuffix(string(data), "\n")
	if text == "" && len(data) == 0 {
		return lines
	}
	for _, raw := range strings.Split(text, "\n") {
		line := LogLine{Stream: stream, Text: strings.TrimSuffix(raw, "\r")}
		// With timestamps=true every line starts with an RFC 3339 time and a space.
		if stamp, rest, ok := strings.Cut(line.Text, " "); ok {
			if parsed, err := time.Parse(time.RFC3339Nano, stamp); err == nil {
				line.Timestamp = parsed.UTC()
				line.Text = rest
			}
		} else if parsed, err := time.Parse(time.RFC3339Nano, line.Text); err == nil {
			// An empty log line is just its timestamp.
			line.Timestamp = parsed.UTC()
			line.Text = ""
		}
		line.Text = strings.ToValidUTF8(ansiEscape.ReplaceAllString(line.Text, ""), "\uFFFD")
		lines = append(lines, line)
	}
	return lines
}
