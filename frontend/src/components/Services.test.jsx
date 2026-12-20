import { afterAll, afterEach, beforeAll, expect, test, vi } from "vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import Services, {
  appendLogLines,
  formatBytes,
  formatPercent,
  formatRate,
  stateTone,
} from "./Services";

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
  vi.useRealTimers();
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
      network_rx_bytes_per_second: 2048,
      network_tx_bytes_per_second: 0,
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
  expect(formatRate(2048)).toBe("2.0 KB/s");
  expect(formatRate(0)).toBe("0 B/s");
  expect(formatRate(undefined)).toBe("–");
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
  expect(within(web).getByText("2.0 KB/s / 0 B/s")).toBeTruthy();
  expect(within(web).getByText("1.5 KB / 10 B total")).toBeTruthy();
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
  const first = {
    memory_usage_bytes: 512 * 2 ** 20,
    memory_limit_bytes: 2 * 2 ** 30,
    network_rx_bytes: 1536,
    network_tx_bytes: 10,
    pids: 4,
  };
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
  expect(within(web).getByText("– / –")).toBeTruthy();
  expect(document.querySelector(".stat-tiles").textContent).not.toContain("%");
  expect(
    await within(web).findByText("12.3%", {}, { timeout: 3000 }),
  ).toBeTruthy();
  expect(calls).toBe(2);
});

test("refreshes when the section is shown again after a while", async () => {
  vi.useFakeTimers({ toFake: ["setInterval", "clearInterval", "Date"] });
  const fetch = stubAPI({
    "/api/services/stats": () => json(stats),
    "/api/services": () => json(overview),
  });
  const lists = () =>
    fetch.mock.calls.filter(([path]) => path === "/api/services").length;
  const { container } = render(
    <div>
      <Services />
    </div>,
  );
  await screen.findByText("web");
  expect(lists()).toBe(1);

  // Hidden sections do not poll, however long they stay hidden.
  container.firstChild.hidden = true;
  vi.advanceTimersByTime(60_000);
  expect(lists()).toBe(1);

  // Shown again with stale numbers: refresh on the next check, not the next poll.
  container.firstChild.hidden = false;
  vi.advanceTimersByTime(1_000);
  expect(lists()).toBe(2);

  // Fresh numbers are left alone until the poll interval has passed.
  vi.advanceTimersByTime(5_000);
  expect(lists()).toBe(2);
  vi.advanceTimersByTime(10_000);
  expect(lists()).toBe(3);
});

test("appends new log lines without repeating the newest one", () => {
  const at = (timestamp, text, stream = "stdout") => ({
    stream,
    timestamp,
    text,
  });
  const shown = [at("T1", "one"), at("T2", "two"), at("T2", "three")];
  const fresh = [
    at("T2", "two"),
    at("T2", "three"),
    at("T2", "three", "stderr"),
    at("T3", "four"),
  ];
  expect(appendLogLines(shown, fresh, "T2", 10).map((l) => l.text)).toEqual([
    "one",
    "two",
    "three",
    "three",
    "four",
  ]);
  expect(appendLogLines(shown, fresh, "T2", 3).map((l) => l.text)).toEqual([
    "three",
    "three",
    "four",
  ]);
  // Nothing new keeps the same array, so the view does not re-render.
  expect(appendLogLines(shown, fresh.slice(0, 2), "T2", 10)).toBe(shown);
});

test("live logs only fetch lines since the newest one shown", async () => {
  vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
  const first = {
    stream: "stdout",
    timestamp: "2026-12-20T10:00:00.5Z",
    text: "started",
  };
  const second = {
    stream: "stdout",
    timestamp: "2026-12-20T10:00:04Z",
    text: "request served",
  };
  const fetch = vi.fn(async (path) => {
    if (path.startsWith("/api/services/stats")) return json(stats);
    if (path.includes("/logs"))
      return json({
        lines: path.includes("since=") ? [first, second] : [first],
      });
    return json(overview);
  });
  vi.stubGlobal("fetch", fetch);
  const user = userEvent.setup();
  render(<Services />);
  await user.click(await screen.findByRole("button", { name: "Logs of web" }));
  await screen.findByText("started");
  await user.click(screen.getByLabelText("Live"));

  vi.advanceTimersByTime(3_000);
  expect(await screen.findByText("request served")).toBeTruthy();
  expect(screen.getAllByText("started").length).toBe(1);
  const logCalls = fetch.mock.calls
    .map(([path]) => path)
    .filter((path) => path.includes("/logs"));
  expect(logCalls).toEqual([
    "/api/services/aaa111/logs?tail=200",
    "/api/services/aaa111/logs?tail=200&since=2026-12-20T10%3A00%3A00.5Z",
  ]);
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
