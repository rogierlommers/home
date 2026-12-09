import React from "react";
import { afterAll, afterEach, beforeAll, expect, it, vi } from "vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import BookmarkCSV from "./BookmarkCSV";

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

function response(data, status = 200) {
  return new Response(JSON.stringify(data), {
    status,
    headers: { "content-type": "application/json" },
  });
}

it("does not offer an editable blank document while loading, then saves all text without trimming", async () => {
  let resolveLoad;
  const fetch = vi
    .fn()
    .mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveLoad = resolve;
        }),
    )
    .mockImplementationOnce((_, options) =>
      Promise.resolve(response(JSON.parse(options.body))),
    );
  vi.stubGlobal("fetch", fetch);
  const notify = vi.fn(),
    onClose = vi.fn();
  render(<BookmarkCSV notify={notify} onClose={onClose} />);
  expect(screen.getByText("Loading CSV…")).toBeTruthy();
  expect(screen.queryByRole("textbox")).toBeNull();
  expect(screen.queryByRole("button", { name: "Save CSV" })).toBeNull();
  const original =
    '"Original, quoted name","https://example.com"\n\n# comment\n';
  resolveLoad(response({ content: original }));
  const editor = await screen.findByRole("textbox", { name: "CSV contents" });
  expect(editor.value).toBe(original);
  expect(editor.getAttribute("wrap")).toBe("off");
  const content =
    '  "Changed, quoted name","https://example.org?a=1&b=2"\n\n# keep this comment\n';
  fireEvent.change(editor, { target: { value: content } });
  fireEvent.click(screen.getByRole("button", { name: "Save CSV" }));
  await waitFor(() => expect(onClose).toHaveBeenCalledOnce());
  expect(fetch.mock.calls[0][0]).toBe("/api/bookmark-csv");
  expect(fetch.mock.calls[0][1].cache).toBe("no-store");
  expect(fetch.mock.calls[1][1].method).toBe("PUT");
  expect(JSON.parse(fetch.mock.calls[1][1].body)).toEqual({ content });
  expect(notify).toHaveBeenCalledWith("CSV saved.");
});

it("blocks saving after a load error and allows retrying a genuinely empty CSV", async () => {
  const fetch = vi
    .fn()
    .mockResolvedValueOnce(response({ error: "Could not read CSV" }, 500))
    .mockResolvedValueOnce(response({ content: "" }))
    .mockImplementationOnce((_, options) =>
      Promise.resolve(response(JSON.parse(options.body))),
    );
  vi.stubGlobal("fetch", fetch);
  const onClose = vi.fn();
  render(<BookmarkCSV notify={() => {}} onClose={onClose} />);
  await screen.findByText("Could not read CSV");
  expect(screen.queryByRole("textbox")).toBeNull();
  expect(screen.queryByRole("button", { name: "Save CSV" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Retry loading CSV" }));
  expect(
    (await screen.findByRole("textbox", { name: "CSV contents" })).value,
  ).toBe("");
  fireEvent.click(screen.getByRole("button", { name: "Save CSV" }));
  await waitFor(() => expect(onClose).toHaveBeenCalledOnce());
  expect(JSON.parse(fetch.mock.calls[2][1].body)).toEqual({ content: "" });
});

it.each([null, {}, { content: null }, { content: 42 }])(
  "refuses to treat a malformed GET response as an empty CSV: %j",
  async (data) => {
    const fetch = vi.fn().mockResolvedValue(response(data));
    vi.stubGlobal("fetch", fetch);
    render(<BookmarkCSV notify={() => {}} onClose={() => {}} />);
    await screen.findByRole("alert");
    expect(screen.queryByRole("textbox")).toBeNull();
    expect(screen.queryByRole("button", { name: "Save CSV" })).toBeNull();
    expect(fetch).toHaveBeenCalledTimes(1);
  },
);

it("retains edits on save failure and retries the same complete draft", async () => {
  const fetch = vi
    .fn()
    .mockResolvedValueOnce(
      response({ content: '"Existing","https://example.org"' }),
    )
    .mockResolvedValueOnce(response({ error: "Database unavailable" }, 500))
    .mockImplementationOnce((_, options) =>
      Promise.resolve(response(JSON.parse(options.body))),
    );
  vi.stubGlobal("fetch", fetch);
  const onClose = vi.fn(),
    notify = vi.fn(),
    user = userEvent.setup();
  render(<BookmarkCSV notify={notify} onClose={onClose} />);
  const editor = await screen.findByRole("textbox", { name: "CSV contents" });
  const content = '"My edited link","https://example.net"\n';
  fireEvent.change(editor, { target: { value: content } });
  await user.click(screen.getByRole("button", { name: "Save CSV" }));
  await screen.findByText("Database unavailable");
  expect(editor.value).toBe(content);
  expect(onClose).not.toHaveBeenCalled();
  expect(notify).not.toHaveBeenCalled();
  await user.click(screen.getByRole("button", { name: "Save CSV" }));
  await waitFor(() => expect(onClose).toHaveBeenCalledOnce());
  expect(JSON.parse(fetch.mock.calls[2][1].body)).toEqual({ content });
});

it("locks edits and closing while saving and prevents duplicate submissions", async () => {
  let resolveSave;
  const fetch = vi
    .fn()
    .mockResolvedValueOnce(response({ content: "" }))
    .mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveSave = resolve;
        }),
    );
  vi.stubGlobal("fetch", fetch);
  const onClose = vi.fn();
  render(<BookmarkCSV notify={() => {}} onClose={onClose} />);
  const editor = await screen.findByRole("textbox", { name: "CSV contents" });
  const form = editor.closest("form");
  fireEvent.submit(form);
  fireEvent.submit(form);
  expect(fetch).toHaveBeenCalledTimes(2);
  expect(editor.closest("fieldset").disabled).toBe(true);
  expect(screen.getByRole("button", { name: "Close dialog" }).disabled).toBe(
    true,
  );
  fireEvent(
    screen.getByRole("dialog"),
    new Event("cancel", { cancelable: true }),
  );
  expect(onClose).not.toHaveBeenCalled();
  resolveSave(response({ content: "" }));
  await waitFor(() => expect(onClose).toHaveBeenCalledOnce());
});

it("cancel discards local edits without making a write request", async () => {
  const fetch = vi.fn().mockResolvedValue(response({ content: "original" }));
  vi.stubGlobal("fetch", fetch);
  const onClose = vi.fn();
  render(<BookmarkCSV notify={() => {}} onClose={onClose} />);
  fireEvent.change(
    await screen.findByRole("textbox", { name: "CSV contents" }),
    { target: { value: "unsaved" } },
  );
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
  expect(onClose).toHaveBeenCalledOnce();
  expect(fetch).toHaveBeenCalledTimes(1);
});

it.each([null, {}, { content: 42 }, { content: "different contents" }])(
  "retains the draft when a successful save response does not confirm its contents: %j",
  async (data) => {
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValueOnce(response({ content: "original" }))
        .mockResolvedValueOnce(response(data)),
    );
    const onClose = vi.fn(),
      notify = vi.fn();
    render(<BookmarkCSV notify={notify} onClose={onClose} />);
    const editor = await screen.findByRole("textbox", { name: "CSV contents" });
    fireEvent.change(editor, { target: { value: "keep this draft" } });
    fireEvent.click(screen.getByRole("button", { name: "Save CSV" }));
    await screen.findByText(/The server did not confirm/);
    expect(editor.value).toBe("keep this draft");
    expect(onClose).not.toHaveBeenCalled();
    expect(notify).not.toHaveBeenCalled();
  },
);

it("does not close or discard edits when an expired session returns an HTML login page", async () => {
  vi.stubGlobal(
    "fetch",
    vi
      .fn()
      .mockResolvedValueOnce(response({ content: "original" }))
      .mockResolvedValueOnce(
        new Response("<html>Log in</html>", {
          status: 200,
          headers: { "content-type": "text/html" },
        }),
      ),
  );
  const onClose = vi.fn();
  render(<BookmarkCSV notify={() => {}} onClose={onClose} />);
  const editor = await screen.findByRole("textbox", { name: "CSV contents" });
  fireEvent.change(editor, { target: { value: "still here" } });
  fireEvent.click(screen.getByRole("button", { name: "Save CSV" }));
  await screen.findByText(/The server did not confirm/);
  expect(editor.value).toBe("still here");
  expect(onClose).not.toHaveBeenCalled();
});
