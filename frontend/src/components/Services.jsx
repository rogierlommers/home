import { useCallback, useEffect, useRef, useState } from "react";
import { Container, ScrollText } from "lucide-react";
import { api } from "../api";
import {
  Button,
  Empty,
  ErrorMessage,
  Loading,
  Modal,
  Refresh,
  SectionHeader,
} from "./UI";

const POLL_MS = 15_000;
// How often to check whether the section is on screen and due for a refresh.
const VISIBLE_CHECK_MS = 1_000;
const LIVE_LOG_MS = 3_000;
// CPU usage is measured between two readings; the server wants them at least half a second apart.
const CPU_WINDOW_MS = 1_000;
const TAIL_OPTIONS = [100, 200, 500, 1000];

export function formatBytes(value) {
  if (!Number.isFinite(value) || value < 0) return "–";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let amount = value;
  let unit = 0;
  while (amount >= 1024 && unit < units.length - 1) {
    amount /= 1024;
    unit += 1;
  }
  return `${amount.toFixed(unit === 0 || amount >= 100 ? 0 : 1)} ${units[unit]}`;
}

export function formatPercent(value) {
  if (!Number.isFinite(value)) return "–";
  return `${value.toFixed(value >= 100 ? 0 : 1)}%`;
}

export function formatRate(value) {
  return Number.isFinite(value) && value >= 0 ? `${formatBytes(value)}/s` : "–";
}

// One word for the dot colour; the visible label always spells the state out.
export function stateTone(container) {
  if (container.health === "unhealthy") return "bad";
  if (["dead", "restarting"].includes(container.state)) return "bad";
  if (container.state === "running")
    return container.health === "starting" ? "warn" : "good";
  if (container.state === "paused") return "warn";
  return "idle";
}

function stateLabel(container) {
  return container.health
    ? `${container.state} · ${container.health}`
    : container.state;
}

function Meter({ value, max, label }) {
  const ratio = max > 0 ? Math.min(1, Math.max(0, value / max)) : 0;
  return (
    <span
      className="meter"
      role="meter"
      aria-label={label}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={Math.round(ratio * 100)}
    >
      <span style={{ width: `${ratio * 100}%` }} />
    </span>
  );
}

function logTime(value) {
  const date = new Date(value);
  return Number.isNaN(date.getTime())
    ? ""
    : date.toLocaleTimeString(undefined, { hour12: false });
}

// Docker returns lines written at or after `since`, so the newest line already
// shown comes back again: drop what is already there at that exact time.
export function appendLogLines(lines, fresh, since, limit) {
  const same = (a, b) =>
    a.timestamp === b.timestamp && a.stream === b.stream && a.text === b.text;
  const shown = lines.filter((line) => line.timestamp === since);
  const added = fresh.filter(
    (line) => line.timestamp !== since || !shown.some((old) => same(old, line)),
  );
  return added.length ? [...lines, ...added].slice(-limit) : lines;
}

function Logs({ container, onClose }) {
  const [tail, setTail] = useState(200);
  const [live, setLive] = useState(false);
  const [timestamps, setTimestamps] = useState(true);
  const [lines, setLines] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const controller = useRef();
  const output = useRef();
  // The newest timestamp on screen; live updates only ask for lines from then on.
  const newest = useRef("");
  // Keep following new output only while the reader is already at the bottom.
  const pinned = useRef(true);

  const load = useCallback(
    async (quiet = false) => {
      controller.current?.abort();
      const current = new AbortController();
      controller.current = current;
      if (!quiet) setLoading(true);
      // A manual refresh reloads everything; a live update only fetches what is new.
      const since = quiet ? newest.current : "";
      const query = since ? `&since=${encodeURIComponent(since)}` : "";
      try {
        const body = await api(
          `/api/services/${encodeURIComponent(container.id)}/logs?tail=${tail}${query}`,
          { signal: current.signal },
        );
        if (current.signal.aborted) return;
        const fresh = Array.isArray(body?.lines) ? body.lines : [];
        newest.current =
          fresh.findLast((line) => line.timestamp)?.timestamp ?? since;
        setLines((shown) =>
          since ? appendLogLines(shown, fresh, since, tail) : fresh,
        );
        setError("");
      } catch (failure) {
        if (!current.signal.aborted) setError(failure.message);
      } finally {
        if (!current.signal.aborted) setLoading(false);
      }
    },
    [container.id, tail],
  );

  useEffect(() => {
    load();
    return () => controller.current?.abort();
  }, [load]);
  useEffect(() => {
    if (!live) return;
    const timer = setInterval(() => load(true), LIVE_LOG_MS);
    return () => clearInterval(timer);
  }, [live, load]);
  useEffect(() => {
    const node = output.current;
    if (node && pinned.current) node.scrollTop = node.scrollHeight;
  }, [lines]);

  return (
    <Modal
      title={`Logs · ${container.name}`}
      onClose={onClose}
      className="logs-modal"
    >
      <div className="logs-toolbar">
        <label>
          <span>Lines</span>
          <select
            value={tail}
            onChange={(event) => setTail(Number(event.target.value))}
          >
            {TAIL_OPTIONS.map((option) => (
              <option key={option} value={option}>
                Last {option}
              </option>
            ))}
          </select>
        </label>
        <label className="toggle">
          <input
            type="checkbox"
            checked={timestamps}
            onChange={(event) => setTimestamps(event.target.checked)}
          />
          Timestamps
        </label>
        <label className="toggle">
          <input
            type="checkbox"
            checked={live}
            onChange={(event) => setLive(event.target.checked)}
          />
          Live
        </label>
        <Refresh loading={loading} onClick={() => load()} />
      </div>
      <ErrorMessage>{error}</ErrorMessage>
      <div
        className="log-output"
        ref={output}
        tabIndex={0}
        role="log"
        aria-label={`Log output of ${container.name}`}
        onScroll={(event) => {
          const node = event.currentTarget;
          pinned.current =
            node.scrollHeight - node.scrollTop - node.clientHeight < 40;
        }}
      >
        {lines.length === 0 ? (
          <p className="log-empty">
            {loading ? "Loading logs…" : error ? "" : "No log output yet."}
          </p>
        ) : (
          lines.map((line, index) => (
            <div
              key={index}
              className={`log-line ${line.stream === "stderr" ? "is-stderr" : ""}`}
            >
              {timestamps && line.timestamp && (
                <time dateTime={line.timestamp}>{logTime(line.timestamp)}</time>
              )}
              <span>{line.text}</span>
            </div>
          ))
        )}
      </div>
    </Modal>
  );
}

export default function Services() {
  const [overview, setOverview] = useState({ host: null, containers: [] });
  const [stats, setStats] = useState({});
  const [loaded, setLoaded] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [logsFor, setLogsFor] = useState(null);
  const controller = useRef();
  const root = useRef();
  const loadedAt = useRef(0);

  const load = useCallback(async (quiet = false) => {
    controller.current?.abort();
    const current = new AbortController();
    controller.current = current;
    loadedAt.current = Date.now();
    const options = { signal: current.signal };
    if (!quiet) setLoading(true);
    const readStats = async () => {
      const body = await api("/api/services/stats", options);
      if (current.signal.aborted) return false;
      const next = body?.stats ?? {};
      setStats(next);
      return Object.values(next).some(
        (item) => !Number.isFinite(item?.cpu_percent),
      );
    };
    // The first reading after a pause has no CPU usage yet: read once more for it.
    const reading = readStats()
      .then(async (missingCPU) => {
        if (!missingCPU) return;
        await new Promise((resolve) => setTimeout(resolve, CPU_WINDOW_MS));
        if (!current.signal.aborted) await readStats();
      })
      .catch(() => {
        /* The list request reports the failure. */
      });
    try {
      const body = await api("/api/services", options);
      if (current.signal.aborted) return;
      if (!Array.isArray(body?.containers))
        throw new Error("Invalid response. Please refresh and try again.");
      setOverview({ host: body.host ?? null, containers: body.containers });
      setLoaded(true);
      setError("");
    } catch (failure) {
      if (!current.signal.aborted) setError(failure.message);
    }
    await reading;
    if (!current.signal.aborted) setLoading(false);
  }, []);

  useEffect(() => {
    load();
    // Sections stay mounted when hidden; only poll the one being looked at.
    // Checking often means coming back to it refreshes stale numbers right away.
    const timer = setInterval(() => {
      const visible =
        document.visibilityState === "visible" &&
        !root.current?.closest("[hidden]");
      if (visible && Date.now() - loadedAt.current >= POLL_MS) load(true);
    }, VISIBLE_CHECK_MS);
    return () => {
      clearInterval(timer);
      controller.current?.abort();
    };
  }, [load]);

  const { host, containers } = overview;
  const running = containers.filter((item) => item.state === "running");
  const readings = running.map((item) => stats[item.id]).filter(Boolean);
  const cpuReadings = readings
    .map((item) => item.cpu_percent)
    .filter(Number.isFinite);
  const totalCPU = cpuReadings.reduce((sum, value) => sum + value, 0);
  const totalMemory = readings.reduce(
    (sum, item) => sum + item.memory_usage_bytes,
    0,
  );
  const hasReadings = readings.length > 0;

  return (
    <div ref={root}>
      <SectionHeader title="Services">
        <Refresh loading={loading} onClick={() => load()} />
      </SectionHeader>
      <ErrorMessage>{error}</ErrorMessage>
      {!loaded ? (
        loading && <Loading>Asking Docker…</Loading>
      ) : !containers.length ? (
        <Empty icon={Container} title="No containers">
          Docker is reachable, but there are no containers on this host.
        </Empty>
      ) : (
        <>
          <dl className="stat-tiles">
            <div className="stat-tile">
              <dt>Running</dt>
              <dd>
                {running.length}
                <small> of {containers.length}</small>
              </dd>
            </div>
            <div className="stat-tile">
              <dt>CPU</dt>
              <dd>
                {cpuReadings.length > 0 ? formatPercent(totalCPU) : "–"}
                {host?.cpus > 0 && (
                  <small>
                    {" "}
                    of {host.cpus} {host.cpus === 1 ? "core" : "cores"}
                  </small>
                )}
              </dd>
            </div>
            <div className="stat-tile">
              <dt>Memory</dt>
              <dd>
                {hasReadings ? formatBytes(totalMemory) : "–"}
                {host?.memory_bytes > 0 && (
                  <small> of {formatBytes(host.memory_bytes)}</small>
                )}
              </dd>
            </div>
            {host && (
              <div className="stat-tile">
                <dt>Host</dt>
                <dd className="stat-text">
                  {host.name || "Docker"}
                  {host.version && <small> Docker {host.version}</small>}
                </dd>
              </div>
            )}
          </dl>
          <div className="panel services-panel">
            <table className="services-table">
              <caption className="sr-only">
                Docker containers on this host
              </caption>
              <thead>
                <tr>
                  <th>Service</th>
                  <th>State</th>
                  <th className="numeric">CPU</th>
                  <th>Memory</th>
                  <th>Network in / out</th>
                  <th>
                    <span className="sr-only">Actions</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {containers.map((item) => {
                  const reading = stats[item.id];
                  const isRunning = item.state === "running";
                  return (
                    <tr key={item.id} className={isRunning ? "" : "is-stopped"}>
                      <td data-label="Service">
                        <strong>{item.name}</strong>
                        <span className="service-meta">{item.image}</span>
                        {item.ports.length > 0 && (
                          <span className="service-meta">
                            {item.ports.join(", ")}
                          </span>
                        )}
                      </td>
                      <td data-label="State">
                        <span className={`state state-${stateTone(item)}`}>
                          <span className="state-dot" aria-hidden="true" />
                          {stateLabel(item)}
                        </span>
                        <span className="service-meta">{item.status}</span>
                      </td>
                      <td data-label="CPU" className="numeric">
                        {reading ? formatPercent(reading.cpu_percent) : "–"}
                      </td>
                      <td data-label="Memory">
                        {reading ? (
                          <>
                            {formatBytes(reading.memory_usage_bytes)}
                            {reading.memory_limit_bytes > 0 && (
                              <>
                                <span className="service-meta">
                                  of {formatBytes(reading.memory_limit_bytes)}
                                </span>
                                <Meter
                                  value={reading.memory_usage_bytes}
                                  max={reading.memory_limit_bytes}
                                  label={`Memory used by ${item.name}`}
                                />
                              </>
                            )}
                          </>
                        ) : (
                          "–"
                        )}
                      </td>
                      <td data-label="Network in / out">
                        {reading ? (
                          <>
                            {formatRate(reading.network_rx_bytes_per_second)}
                            {" / "}
                            {formatRate(reading.network_tx_bytes_per_second)}
                            <span className="service-meta">
                              {formatBytes(reading.network_rx_bytes)}
                              {" / "}
                              {formatBytes(reading.network_tx_bytes)} total
                            </span>
                          </>
                        ) : (
                          "–"
                        )}
                      </td>
                      <td className="service-actions">
                        <Button
                          className="quiet"
                          icon={ScrollText}
                          onClick={() => setLogsFor(item)}
                          aria-label={`Logs of ${item.name}`}
                        >
                          Logs
                        </Button>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </>
      )}
      {logsFor && <Logs container={logsFor} onClose={() => setLogsFor(null)} />}
    </div>
  );
}
