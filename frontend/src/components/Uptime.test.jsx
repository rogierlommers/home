import { afterEach, expect, test, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import Uptime, { formatUptime } from "./Uptime";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test.each([
  [0, "less than a minute"],
  [59, "less than a minute"],
  [60, "1 minute"],
  [61 * 60, "1 hour, 1 minute"],
  [2 * 3600, "2 hours"],
  [3 * 86400 + 4 * 3600 + 59 * 60, "3 days, 4 hours"],
  [86400 + 30 * 60, "1 day"],
  [400 * 86400, "400 days"],
])("formatUptime(%i) = %s", (seconds, expected) => {
  expect(formatUptime(seconds)).toBe(expected);
});

test("shows the server uptime from /api/uptime", async () => {
  const fetch = vi.fn().mockResolvedValue(
    new Response(
      JSON.stringify({
        started_at: "2026-12-11T10:00:00Z",
        uptime_seconds: 2 * 86400 + 5 * 3600,
      }),
      { headers: { "Content-Type": "application/json" } },
    ),
  );
  vi.stubGlobal("fetch", fetch);
  render(<Uptime />);
  expect(
    await screen.findByText((_, el) => el?.className === "uptime"),
  ).toBeTruthy();
  expect(document.querySelector(".uptime").textContent).toBe(
    " · up 2 days, 5 hours",
  );
  expect(fetch.mock.calls[0][0]).toBe("/api/uptime");
});

test("renders nothing when the request fails", async () => {
  const fetch = vi.fn().mockRejectedValue(new Error("offline"));
  vi.stubGlobal("fetch", fetch);
  const { container } = render(<Uptime />);
  await vi.waitFor(() => expect(fetch).toHaveBeenCalled());
  expect(container.textContent).toBe("");
});
