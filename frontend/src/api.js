import { useCallback, useEffect, useRef, useState } from "react";

export async function api(path, options = {}, expectedStatus) {
  const response = await fetch(path, {
    cache: "no-store",
    credentials: "same-origin",
    ...options,
  });
  const json = response.headers
    .get("content-type")
    ?.includes("application/json");
  const body = json ? await response.json() : null;
  if (
    !response.ok ||
    (expectedStatus !== undefined && response.status !== expectedStatus)
  )
    throw new Error(
      body?.error || `Request failed (${response.status}). Please try again.`,
    );
  return body;
}

export function write(path, method, data) {
  return api(path, {
    method,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
}

export function useResource(path, initialValue, validate) {
  const [data, setData] = useState(initialValue);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const controller = useRef();
  const refresh = useCallback(async () => {
    controller.current?.abort();
    const current = new AbortController();
    controller.current = current;
    setLoading(true);
    setError("");
    try {
      const value = await api(path, { signal: current.signal });
      if (validate && !validate(value))
        throw new Error("Invalid response. Please refresh and try again.");
      if (!current.signal.aborted) setData(value);
      return true;
    } catch (error) {
      if (!current.signal.aborted) setError(error.message);
      return false;
    } finally {
      if (!current.signal.aborted) setLoading(false);
    }
  }, [path, validate]);
  useEffect(() => {
    refresh();
    return () => controller.current?.abort();
  }, [refresh]);
  return { data, loading, error, refresh };
}

export const safeURL = (value) => {
  try {
    const url = new URL(value);
    return ["http:", "https:"].includes(url.protocol) ? url.href : "#";
  } catch {
    return "#";
  }
};
export const hostname = (value) => {
  try {
    return new URL(value).hostname.replace(/^www\./, "");
  } catch {
    return value;
  }
};
export const dateTime = (value) => {
  const date = new Date(value);
  return Number.isNaN(date.getTime())
    ? "Unknown time"
    : date.toLocaleString(undefined, {
        dateStyle: "medium",
        timeStyle: "short",
      });
};
export const fileSize = (value) =>
  value < 1024
    ? `${value} B`
    : value < 1048576
      ? `${(value / 1024).toFixed(1)} KB`
      : `${(value / 1048576).toFixed(1)} MB`;
