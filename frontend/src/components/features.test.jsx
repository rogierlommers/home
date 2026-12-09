import React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import Notify, { MAX_ATTACHMENT, mergeAttachments } from "./Notify";
import { groupBookmarks } from "./Bookmarks";
import { safeURL } from "../api";
import { dutyTime } from "./IncidentManager";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("category-only bookmarks", () => {
  it("groups each bookmark once, includes uncategorized, and hides private links", () => {
    const categories = [
      { id: 1, name: "Personal" },
      { id: 2, name: "Work" },
    ];
    const bookmarks = [
      { id: 1, category_id: 1 },
      { id: 2, category_id: 0 },
      { id: 3, category_id: 2, hidden: true },
    ];
    const groups = groupBookmarks(categories, bookmarks, false);
    expect(
      groups.map((group) => [
        group.name,
        group.bookmarks.map((bookmark) => bookmark.id),
      ]),
    ).toEqual([
      ["Personal", [1]],
      ["Work", []],
      ["Uncategorized", [2]],
    ]);
    expect(
      groupBookmarks(categories, bookmarks, true).flatMap(
        (group) => group.bookmarks,
      ).length,
    ).toBe(3);
  });
  it("does not make unsafe URLs executable", () => {
    expect(safeURL("javascript:alert(1)")).toBe("#");
    expect(safeURL("data:text/html,test")).toBe("#");
    expect(safeURL("https://example.com")).toBe("https://example.com/");
  });
});

describe("notify", () => {
  it("merges picker/drop files, deduplicates, and rejects oversized attachments", () => {
    const file = { name: "<img>.txt", size: 15, lastModified: 1 };
    const next = mergeAttachments(
      [file],
      [
        file,
        { name: "large", size: MAX_ATTACHMENT + 1 },
        { name: "boundary", size: MAX_ATTACHMENT },
      ],
    );
    expect(next.files.map((file) => file.name)).toEqual([
      "<img>.txt",
      "boundary",
    ]);
    expect(next.rejected).toEqual(["large"]);
  });
  it("keeps draft and recipient on errors, then clears on queue acceptance", async () => {
    const fetch = vi
      .fn()
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ error: "Queue is full" }), {
          status: 503,
          headers: { "content-type": "application/json" },
        }),
      )
      .mockResolvedValueOnce(
        new Response("{}", {
          status: 202,
          headers: { "content-type": "application/json" },
        }),
      );
    vi.stubGlobal("fetch", fetch);
    const notify = vi.fn(),
      user = userEvent.setup();
    render(<Notify notify={notify} />);
    await user.click(screen.getByLabelText("Work email"));
    await user.type(screen.getByLabelText("Your message"), "Keep this draft");
    await user.upload(
      screen.getByLabelText("Choose attachments"),
      new File(["hello"], "note.txt", { type: "text/plain" }),
    );
    await user.click(screen.getByRole("button", { name: "Send to my inbox" }));
    await screen.findByText("Queue is full");
    expect(screen.getByLabelText("Your message").value).toBe("Keep this draft");
    expect(screen.getByLabelText("Work email").checked).toBe(true);
    expect(screen.getByText("note.txt")).toBeTruthy();
    expect(fetch.mock.calls[0][1].body.get("recipient")).toBe("work");
    await user.click(screen.getByRole("button", { name: "Send to my inbox" }));
    await waitFor(() => expect(notify).toHaveBeenCalled());
    expect(screen.getByLabelText("Your message").value).toBe("");
    expect(screen.getByLabelText("Private email").checked).toBe(true);
    expect(screen.queryByText("note.txt")).toBeNull();
  });
  it("locks the form and prevents duplicate sends while awaiting the API", async () => {
    let resolve;
    const fetch = vi.fn(
      () =>
        new Promise((done) => {
          resolve = done;
        }),
    );
    vi.stubGlobal("fetch", fetch);
    render(<Notify notify={() => {}} />);
    fireEvent.change(screen.getByLabelText("Your message"), {
      target: { value: "Pending note" },
    });
    const button = screen.getByRole("button", { name: "Send to my inbox" });
    fireEvent.click(button);
    fireEvent.click(button);
    expect(fetch).toHaveBeenCalledTimes(1);
    expect(
      screen.getByLabelText("Your message").closest("fieldset").disabled,
    ).toBe(true);
    resolve(
      new Response("{}", {
        status: 202,
        headers: { "content-type": "application/json" },
      }),
    );
    await waitFor(() =>
      expect(
        screen.getByLabelText("Your message").closest("fieldset").disabled,
      ).toBe(false),
    );
  });
});

it("formats incident duties in the feed timezone, not the browser timezone", () => {
  expect(dutyTime({ all_day: true, start: "2026-03-28T00:00:00+01:00", end: "2026-03-29T00:00:00+01:00" }, "Europe/Amsterdam")).toBe("All day");
  const allDayRange = dutyTime({ all_day: true, start: "2026-03-28T00:00:00+01:00", end: "2026-03-31T00:00:00+02:00" }, "Europe/Amsterdam");
  expect(allDayRange).toContain("28");
  expect(allDayRange).toContain("30");
  expect(allDayRange).not.toContain("31");
  const formatted = dutyTime(
    { start: "2026-12-09T08:00:00Z", end: "2026-12-09T16:00:00Z" },
    "Europe/Amsterdam",
  );
  expect(formatted).toMatch(/9:00|09:00/);
  expect(formatted).toMatch(/5:00|17:00/);
});
