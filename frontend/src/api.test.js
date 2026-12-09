import { afterEach, expect, it, vi } from "vitest";
import { api, useResource } from "./api";
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("accepts an explicitly expected empty 204 response", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(new Response(null, { status: 204 })),
  );
  expect(await api("/api/categories/1", { method: "DELETE" }, 204)).toBeNull();
});

it("rejects a successful login response when category deletion requires 204", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(
      new Response("<html>Log in</html>", {
        status: 200,
        headers: { "content-type": "text/html" },
      }),
    ),
  );
  await expect(
    api("/api/categories/1", { method: "DELETE" }, 204),
  ).rejects.toThrow("Request failed (200)");
});

it("keeps valid non-JSON responses supported for other endpoints", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(new Response("queued", { status: 202 })),
  );
  expect(await api("/api/mail/send", { method: "POST" })).toBeNull();
});

it("retains canonical list data when a refresh receives a non-JSON login response", async () => {
  const original = [{ id: 1, title: "Retained" }];
  vi.stubGlobal(
    "fetch",
    vi
      .fn()
      .mockResolvedValueOnce(
        new Response(JSON.stringify(original), {
          headers: { "content-type": "application/json" },
        }),
      )
      .mockResolvedValueOnce(
        new Response("<html>Log in</html>", {
          headers: { "content-type": "text/html" },
        }),
      ),
  );
  const { result } = renderHook(() =>
    useResource("/api/bookmarks", [], Array.isArray),
  );
  await waitFor(() => expect(result.current.loading).toBe(false));
  expect(result.current.data).toEqual(original);
  await act(() => result.current.refresh());
  expect(result.current.data).toEqual(original);
  expect(result.current.error).toContain("Invalid response");
});
