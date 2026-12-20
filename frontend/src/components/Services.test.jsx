import { afterAll, afterEach, beforeAll, expect, test, vi } from "vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import Services, { formatBytes, formatPercent, stateTone } from "./Services";

const dialogPrototype = HTMLDialogElement.prototype;
const originalShow = Object.getOwnPropertyDescriptor(
  dialogPrototype,
  "showModal",
);
const originalClose = Object.getOwnPropertyDescriptor(dialogPrototype, "close");

beforeAll(() => {
  Object.defineProperty(dialogPrototype, "showModal", {
    configurable: true,
    value() {
      this.open = true;
    },
  });
  Object.defineProperty(dialogPrototype, "close", {
    configurable: true,
    value() {
      this.open = false;
    },
  });
});
afterAll(() => {
  if (originalShow)
    Object.defineProperty(dialogPrototype, "showModal", originalShow);
  else delete dialogPrototype.showModal;
  if (originalClose)
    Object.defineProperty(dialogPrototype, "close", originalClose);
  else delete dialogPrototype.close;
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const json = (body, status = 200) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });

const overview = {
  host: { name: "nas", version: "29.1.0", cpus: 8, memory_bytes: 16 * 2 ** 30 },
  containers: [
    {
      id: "aaa111",
      name: "web",
      image: "nginx:1",
      state: "running",
      status: "Up 2 hours (healthy)",
      health: "healthy",
      ports: ["8080→80/tcp"],
    },
    {
      id: "bbb222",
      name: "job",
      image: "<img src=x>",
      state: "exited",
      status: "Exited (1) 3 days ago",
      ports: [],
    },
  ],
};
const stats = {
  stats: {
    aaa111: {
      cpu_percent: 12.34,
      memory_usage_bytes: 512 * 2 ** 20,
      memory_limit_bytes: 2 * 2 ** 30,
      network_rx_bytes: 1536,
      network_tx_bytes: 10,
      pids: 4,
    },
  },
};

function stubAPI(routes) {
  const fetch = vi.fn(async (path) => {
    const match = Object.keys(routes).find((prefix) => path.startsWith(prefix));
    if (!match) throw new Error(`unexpected request ${path}`);
    return routes[match]();
  });
  vi.stubGlobal("fetch", fetch);
  return fetch;
}

test.each([
  [0, "0 B"],
  [1536, "1.5 KB"],
  [512 * 2 ** 20, "512 MB"],
  [2 * 2 ** 30, "2.0 GB"],
  [NaN, "–"],
])("formatBytes(%s) = %s", (value, expected) => {
  expect(formatBytes(value)).toBe(expected);
});

test("formats percentages and picks a state tone", () => {
  expect(formatPercent(0)).toBe("0.0%");
  expect(formatPercent(12.34)).toBe("12.3%");
  expect(formatPercent(250.4)).toBe("250%");
  expect(stateTone({ state: "running" })).toBe("good");
  expect(stateTone({ state: "running", health: "unhealthy" })).toBe("bad");
  expect(stateTone({ state: "running", health: "starting" })).toBe("warn");
  expect(stateTone({ state: "restarting" })).toBe("bad");
  expect(stateTone({ state: "exited" })).toBe("idle");
});

test("lists containers with their statistics and host totals", async () => {
  stubAPI({
    "/api/services/stats": () => json(stats),
    "/api/services": () => json(overview),
  });
  render(<Services />);
  const web = (await screen.findByText("web")).closest("tr");
  expect(within(web).getByText("running · healthy")).toBeTruthy();
  expect(within(web).getByText("8080→80/tcp")).toBeTruthy();
  expect(await within(web).findByText("12.3%")).toBeTruthy();
  expect(within(web).getByText("512 MB")).toBeTruthy();
  expect(within(web).getByText("1.5 KB / 10 B")).toBeTruthy();
  expect(within(web).getByRole("meter").getAttribute("aria-valuenow")).toBe(
    "25",
  );

  // Container metadata is shown as text and stopped containers have no readings.
  const job = screen.getByText("job").closest("tr");
  expect(within(job).getByText("<img src=x>")).toBeTruthy();
  expect(within(job).queryByRole("meter")).toBeNull();
  expect(document.querySelector("img")).toBeNull();

  const tiles = document.querySelector(".stat-tiles").textContent;
  expect(tiles).toContain("1 of 2");
  expect(tiles).toContain("of 8 cores");
  expect(tiles).toContain("of 16.0 GB");
  expect(tiles).toContain("nas");
});

test("reads statistics once more when CPU usage is not measured yet", async () => {
  const { cpu_percent: _, ...first } = stats.stats.aaa111;
  let calls = 0;
  stubAPI({
    "/api/services/stats": () => {
      calls += 1;
      return json(calls === 1 ? { stats: { aaa111: first } } : stats);
    },
    "/api/services": () => json(overview),
  });
  render(<Services />);
  const web = (await screen.findByText("web")).closest("tr");
  // Memory shows at once; CPU waits for the second reading.
  expect(await within(web).findByText("512 MB")).toBeTruthy();
  expect(within(web).queryByText("12.3%")).toBeNull();
  expect(document.querySelector(".stat-tiles").textContent).not.toContain("%");
  expect(
    await within(web).findByText("12.3%", {}, { timeout: 3000 }),
  ).toBeTruthy();
  expect(calls).toBe(2);
});

test("explains why Docker is unreachable", async () => {
  stubAPI({
    "/api/services": () =>
      json({ error: "docker is unavailable: no Docker socket" }, 503),
  });
  render(<Services />);
  expect((await screen.findByRole("alert")).textContent).toContain(
    "no Docker socket",
  );
  expect(screen.queryByRole("table")).toBeNull();
});

test("opens a container's logs and reloads them for a different tail", async () => {
  const fetch = stubAPI({
    "/api/services/stats": () => json(stats),
    "/api/services/aaa111/logs": () =>
      json({
        lines: [
          {
            stream: "stdout",
            timestamp: "2026-12-20T10:00:00Z",
            text: "<script>ready</script>",
          },
          { stream: "stderr", text: "boom" },
        ],
      }),
    "/api/services": () => json(overview),
  });
  const user = userEvent.setup();
  render(<Services />);
  await user.click(await screen.findByRole("button", { name: "Logs of web" }));

  expect(await screen.findByText("<script>ready</script>")).toBeTruthy();
  expect(screen.getByText("boom").closest(".log-line").className).toContain(
    "is-stderr",
  );
  expect(document.querySelector("script")).toBeNull();
  expect(document.querySelectorAll(".log-line time").length).toBe(1);
  const logCalls = () =>
    fetch.mock.calls.map(([path]) => path).filter((p) => p.includes("/logs"));
  expect(logCalls()).toEqual(["/api/services/aaa111/logs?tail=200"]);

  await user.click(screen.getByLabelText("Timestamps"));
  expect(document.querySelectorAll(".log-line time").length).toBe(0);

  await user.selectOptions(screen.getByLabelText("Lines"), "500");
  await vi.waitFor(() =>
    expect(logCalls().at(-1)).toBe("/api/services/aaa111/logs?tail=500"),
  );
});
