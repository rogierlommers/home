import { useEffect, useState } from "react";
import { api } from "../api";

const units = [
  ["day", 86400],
  ["hour", 3600],
  ["minute", 60],
];

// "3 days, 4 hours" — the two largest non-zero units, rounded down.
export function formatUptime(totalSeconds) {
  if (!Number.isFinite(totalSeconds) || totalSeconds < 60)
    return "less than a minute";
  let rest = Math.floor(totalSeconds);
  const parts = [];
  for (const [name, size] of units) {
    const value = Math.floor(rest / size);
    rest %= size;
    if (value > 0) parts.push(`${value} ${name}${value === 1 ? "" : "s"}`);
    else if (parts.length > 0) break;
    if (parts.length === 2) break;
  }
  return parts.join(", ");
}

const REFRESH_MS = 60_000;

export default function Uptime() {
  // Server-reported uptime plus the local time it was received, so client clock skew does not matter.
  const [base, setBase] = useState(null);
  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    const controller = new AbortController();
    api("/api/uptime", { signal: controller.signal })
      .then((body) => {
        if (Number.isFinite(body?.uptime_seconds))
          setBase({
            seconds: body.uptime_seconds,
            at: Date.now(),
            startedAt: body.started_at,
          });
      })
      .catch(() => {
        /* Uptime is decorative; hide it when unavailable. */
      });
    const timer = setInterval(() => setNow(Date.now()), REFRESH_MS);
    return () => {
      controller.abort();
      clearInterval(timer);
    };
  }, []);

  if (!base) return null;
  const seconds = base.seconds + Math.max(0, (now - base.at) / 1000);
  const started = new Date(base.startedAt);
  return (
    <span
      className="uptime"
      title={
        Number.isNaN(started.getTime())
          ? undefined
          : `Server started ${started.toLocaleString()}`
      }
    >
      {" "}
      <span aria-hidden="true">·</span> up {formatUptime(seconds)}
    </span>
  );
}
