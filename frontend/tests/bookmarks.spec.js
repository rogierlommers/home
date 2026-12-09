import { test, expect } from "@playwright/test";

test("navigation and functional page headers omit the removed promotional copy", async ({
  page,
}) => {
  await page.route("**/api/categories", (route) => route.fulfill({ json: [] }));
  await page.route("**/api/bookmarks?include_hidden=true", (route) =>
    route.fulfill({ json: [] }),
  );
  await page.route("**/api/storage/files", (route) =>
    route.fulfill({ json: [] }),
  );
  await page.route("**/api/storage/downloads", (route) =>
    route.fulfill({ json: { limit: 1000, downloads: [] } }),
  );
  await page.route("**/api/reading-list/items", (route) =>
    route.fulfill({ json: [] }),
  );
  await page.route("**/api/incident-manager", (route) =>
    route.fulfill({ json: { timezone: "Europe/Amsterdam", duties: [] } }),
  );
  await page.goto("/");
  const navigation = page.getByRole("navigation", { name: "Main navigation" });
  for (const name of [
    "Bookmarks",
    "Notify",
    "Storage",
    "Reading list",
    "Incident manager",
  ]) {
    await navigation.getByRole("button", { name, exact: true }).click();
    if (name !== "Incident manager") {
      await expect(
        page.getByRole("heading", {
          name: name === "Bookmarks" ? /^Bookmarks/ : name,
          level: 1,
        }),
      ).toBeVisible();
    }
    for (const text of [
      "A place for your everyday things.",
      "✳",
      "Made for your everyday.",
      "Just for you",
      "YOUR PERSONAL CORNER",
      "OFF YOUR MIND, INTO YOUR INBOX",
      "A note for later.",
      "Send yourself a thought, a reminder, or something worth keeping.",
      "A MOMENT OF CLARITY",
      "Files, within reach.",
      "Upload, share, and pick up where you left off.",
      "FOR A QUIETER MOMENT",
      "Worth coming back to.",
      "Interesting things don’t have to interrupt what you’re doing.",
    ]) {
      await expect(page.getByText(text, { exact: true })).toHaveCount(0);
    }
    await expect(page.getByText(/Capture it\.\s*Carry on\./)).toHaveCount(0);
    await expect(
      page.getByText(/The first line becomes your email’s subject/),
    ).toHaveCount(0);
    await expect(page.getByText(/Pick your private or work inbox/)).toHaveCount(
      0,
    );
    await expect(
      page.getByText(/Queued doesn’t mean delivered yet/),
    ).toHaveCount(0);
    await expect(
      page.getByText(
        /Previews, range requests, and cache revalidations count separately/,
      ),
    ).toHaveCount(0);
  }
  await expect(
    page.locator(
      ".sidebar-caption, .sidebar-bottom, .sidebar-drawing, .aside-note",
    ),
  ).toHaveCount(0);
  await expect(
    page.getByRole("link", { name: "API reference", exact: true }),
  ).toBeVisible();
});

test("compact category columns contain vertical bookmark lists and stack on mobile", async ({
  page,
}) => {
  const categories = [
    { id: 1, name: "Personal" },
    { id: 2, name: "Work" },
    { id: 3, name: "Empty" },
  ];
  const bookmarks = [
    {
      id: 1,
      title: "Calendar",
      url: "https://calendar.example.com",
      category_id: 1,
      hidden: false,
    },
    {
      id: 2,
      title: "Documents",
      url: "https://docs.example.com",
      category_id: 1,
      hidden: false,
    },
    {
      id: 3,
      title: "Hidden link",
      url: "https://hidden.example.com",
      category_id: 1,
      hidden: true,
    },
    {
      id: 4,
      title: "Workplace",
      url: "https://work.example.com",
      category_id: 2,
      hidden: false,
    },
    {
      id: 5,
      title: "An unassigned link",
      url: "https://other.example.com",
      category_id: 0,
      hidden: false,
    },
  ];
  await page.route("**/api/categories", (route) =>
    route.fulfill({ json: categories }),
  );
  await page.route("**/api/bookmarks?include_hidden=true", (route) =>
    route.fulfill({ json: bookmarks }),
  );
  await page.setViewportSize({ width: 1360, height: 900 });
  await page.goto("/");
  for (const text of [
    "YOUR EVERYDAY, ORGANIZED",
    "Good to be home.",
    "Your favorite corners of the internet. All in one quiet place.",
    "Less looking.",
    "More finding.",
    "Your links, your categories. Hidden links stay out of the way.",
  ]) {
    await expect(page.getByText(text, { exact: true })).toHaveCount(0);
  }
  await expect(
    page.getByRole("button", { name: "Edit CSV", exact: true }),
  ).toBeVisible();
  const personal = page.getByRole("region", {
    name: "Personal bookmarks",
    exact: true,
  });
  const work = page.getByRole("region", {
    name: "Work bookmarks",
    exact: true,
  });
  await expect(personal.getByRole("listitem")).toHaveCount(2);
  await expect(
    page.getByRole("region", { name: "Empty bookmarks", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("region", { name: "Uncategorized bookmarks", exact: true }),
  ).toBeVisible();
  const personalBox = await personal.boundingBox(),
    workBox = await work.boundingBox();
  expect(Math.abs(personalBox.y - workBox.y)).toBeLessThan(2);
  expect(workBox.x).toBeGreaterThanOrEqual(personalBox.x + personalBox.width);
  const rows = personal.getByRole("listitem");
  const first = await rows.nth(0).boundingBox(),
    second = await rows.nth(1).boundingBox();
  expect(second.y).toBeGreaterThanOrEqual(first.y + first.height);
  expect(Math.abs(first.x - second.x)).toBeLessThan(2);
  expect(first.height).toBeLessThanOrEqual(64);
  expect(first.y).toBeLessThan(240);
  await page.getByLabel("Show hidden").check();
  await expect(personal.getByRole("listitem")).toHaveCount(3);
  await expect(
    personal.getByRole("link", { name: /Hidden link/ }),
  ).toBeVisible();
  await page.setViewportSize({ width: 390, height: 844 });
  const mobilePersonal = await personal.boundingBox(),
    mobileWork = await work.boundingBox();
  expect(Math.abs(mobilePersonal.x - mobileWork.x)).toBeLessThan(2);
  expect(mobileWork.y).toBeGreaterThanOrEqual(
    mobilePersonal.y + mobilePersonal.height,
  );
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
});

test("CSV editor saves the full text through the API, preserves failed edits, and stays independent of regular bookmarks", async ({
  page,
  request,
}) => {
  const suffix = Date.now();
  const original = `"Original ${suffix}","https://original.example/${suffix}"\n\n# a comment\n`;
  const edited = `"Edited, with comma ${suffix}","https://edited.example/${suffix}"\n\n# keep whitespace\n"  Another ${suffix}  ","https://another.example/${suffix}"\n`;
  await request.put("/api/bookmark-csv", { data: { content: original } });
  const bookmarks = await (
    await request.get("/api/bookmarks?include_hidden=true")
  ).json();
  let rejected = false;
  await page.route("**/api/bookmark-csv", (route) => {
    if (route.request().method() === "PUT" && !rejected) {
      rejected = true;
      return route.fulfill({
        status: 503,
        json: { error: "CSV save temporarily unavailable" },
      });
    }
    return route.continue();
  });
  await page.goto("/");
  await page.getByRole("button", { name: "Edit CSV", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Edit CSV", exact: true });
  const editor = dialog.getByRole("textbox", {
    name: "CSV contents",
    exact: true,
  });
  await expect(editor).toHaveValue(original);
  await expect(editor).toHaveAttribute("wrap", "off");
  await editor.fill(edited);
  await dialog.getByRole("button", { name: "Save CSV", exact: true }).click();
  await expect(dialog.getByRole("alert")).toContainText(
    "CSV save temporarily unavailable",
  );
  await expect(editor).toHaveValue(edited);
  expect((await (await request.get("/api/bookmark-csv")).json()).content).toBe(
    original,
  );
  await dialog.getByRole("button", { name: "Save CSV", exact: true }).click();
  await expect(dialog).not.toBeVisible();
  expect((await (await request.get("/api/bookmark-csv")).json()).content).toBe(
    edited,
  );
  expect(
    await (await request.get("/api/bookmarks?include_hidden=true")).json(),
  ).toEqual(bookmarks);
  const alfred = await (await request.get("/api/bookmarks/alfred")).json();
  expect(
    alfred.items.some(
      (item) =>
        item.title === `Edited, with comma ${suffix}` &&
        item.arg === `https://edited.example/${suffix}`,
    ),
  ).toBe(true);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.getByRole("button", { name: "Edit CSV", exact: true }).click();
  await expect(editor).toHaveValue(edited);
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await editor.fill("");
  await dialog.getByRole("button", { name: "Save CSV", exact: true }).click();
  await expect(dialog).not.toBeVisible();
  expect((await (await request.get("/api/bookmark-csv")).json()).content).toBe(
    "",
  );
});

test("failed CSV loading cannot accidentally clear the document", async ({
  page,
}) => {
  let failed = true,
    writes = 0;
  await page.route("**/api/bookmark-csv", (route) => {
    if (route.request().method() === "PUT") writes++;
    return route.fulfill({
      status: failed ? 500 : 200,
      json: failed
        ? { error: "CSV could not be loaded" }
        : { content: '"Retained","https://example.com"' },
    });
  });
  await page.goto("/");
  await page.getByRole("button", { name: "Edit CSV", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Edit CSV", exact: true });
  await expect(dialog.getByRole("alert")).toContainText(
    "CSV could not be loaded",
  );
  await expect(dialog.getByRole("textbox")).toHaveCount(0);
  await expect(dialog.getByRole("button", { name: "Save CSV" })).toHaveCount(0);
  failed = false;
  await dialog.getByRole("button", { name: "Retry loading CSV" }).click();
  await expect(
    dialog.getByRole("textbox", { name: "CSV contents" }),
  ).toHaveValue('"Retained","https://example.com"');
  await dialog.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(dialog).not.toBeVisible();
  expect(writes).toBe(0);
});

test("a successful HTML response cannot masquerade as a confirmed CSV save", async ({
  page,
}) => {
  await page.route("**/api/bookmark-csv", (route) =>
    route.request().method() === "GET"
      ? route.fulfill({ json: { content: '"Existing","https://example.org"' } })
      : route.fulfill({
          status: 200,
          contentType: "text/html",
          body: "<html>Log in</html>",
        }),
  );
  await page.goto("/");
  await page.getByRole("button", { name: "Edit CSV", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Edit CSV", exact: true });
  const editor = dialog.getByRole("textbox", { name: "CSV contents" });
  await editor.fill('"Keep my draft","https://example.net"');
  await dialog.getByRole("button", { name: "Save CSV", exact: true }).click();
  await expect(dialog.getByRole("alert")).toContainText("did not confirm");
  await expect(editor).toHaveValue('"Keep my draft","https://example.net"');
  await expect(dialog).toBeVisible();
});
