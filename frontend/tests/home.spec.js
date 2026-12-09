import { test, expect } from "@playwright/test";

test("partial uploads retain only failed files for retry", async ({ page }) => {
  await page.route("**/api/storage/uploads", route => route.fulfill({
    status: 207, contentType: "application/json",
    body: JSON.stringify({ uploaded: 1, failed: 1, results: [
      { filename: "accepted.txt", status: "uploaded" },
      { filename: "duplicate.txt", status: "failed", error: "file already exists" },
    ] }),
  }));
  await page.goto("/");
  await page.getByRole("button", { name: "Storage", exact: true }).click();
  await page.getByLabel("Choose storage files").setInputFiles([
    { name: "accepted.txt", mimeType: "text/plain", buffer: Buffer.from("one") },
    { name: "duplicate.txt", mimeType: "text/plain", buffer: Buffer.from("two") },
  ]);
  await page.getByRole("button", { name: "Upload 2 files", exact: true }).click();
  await expect(page.getByRole("button", { name: "Upload 1 file", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Remove upload accepted.txt" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Remove upload duplicate.txt" })).toBeVisible();
  await expect(page.getByRole("alert")).toContainText("file already exists");
});

test("category-only bookmark lifecycle, hidden links, Alfred, and responsive layout", async ({
  page,
  request,
}) => {
  const suffix = Date.now(),
    name = `Everyday ${suffix}`,
    title = `A useful link ${suffix}`;
  await page.goto("/");
  await expect(page).toHaveTitle("home");
  await expect(page.getByRole("searchbox")).toHaveCount(0);
  await expect(page.getByPlaceholder(/search bookmarks/i)).toHaveCount(0);
  await page.getByRole("button", { name: "New category" }).click();
  await page.getByLabel("Category name").fill(name);
  await page
    .getByRole("button", { name: "Create category", exact: true })
    .click();
  await expect(page.getByRole("heading", { name, exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Add bookmark", exact: true }).click();
  await page.getByLabel("Name", { exact: true }).fill(title);
  await page
    .getByLabel("URL", { exact: true })
    .fill(`https://example.com/${suffix}`);
  await page
    .getByLabel("Category", { exact: true })
    .selectOption({ label: name });
  await expect(page.getByLabel("Tag", { exact: true })).toHaveCount(0);
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "Add bookmark", exact: true })
    .click();
  await expect(
    page.getByRole("link", { name: new RegExp(title) }),
  ).toBeVisible();
  await page
    .getByRole("button", { name: `Edit ${title}`, exact: true })
    .click();
  await page.getByLabel("Name", { exact: true }).fill(`${title} edited`);
  await page.getByLabel("Hide from the homepage").check();
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByRole("link", { name: new RegExp(title) })).toHaveCount(
    0,
  );
  await page.getByLabel("Show hidden").check();
  await expect(
    page.getByRole("link", { name: new RegExp(`${title} edited`) }),
  ).toBeVisible();
  const alfred = await (
    await request.get("/api/bookmarks/alfred?include_hidden=true")
  ).json();
  expect(
    alfred.items.some(
      (item) =>
        item.title === `${title} edited` &&
        item.arg === `https://example.com/${suffix}`,
    ),
  ).toBe(true);
  const visible = await (await request.get("/api/bookmarks/alfred")).json();
  expect(visible.items.some((item) => item.title === `${title} edited`)).toBe(
    false,
  );
  await page.setViewportSize({ width: 390, height: 844 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page
    .getByRole("button", { name: `Delete ${title} edited`, exact: true })
    .click();
  await page
    .getByRole("button", { name: "Delete bookmark", exact: true })
    .click();
  await expect(page.getByRole("link", { name: new RegExp(title) })).toHaveCount(
    0,
  );
});

test("notify retains failed drafts and attachments; successful queueing resets it", async ({
  page,
}) => {
  let calls = 0;
  await page.route("**/api/mail/send", (route) =>
    route.fulfill({
      status: ++calls === 1 ? 503 : 202,
      contentType: "application/json",
      body: calls === 1 ? '{"error":"Mail queue temporarily full"}' : "{}",
    }),
  );
  await page.goto("/");
  await page.getByRole("button", { name: "Notify", exact: true }).click();
  await page.getByLabel("Work email").check();
  await page.getByLabel("Your message").fill("A thought worth keeping");
  await page
    .getByLabel("Choose attachments")
    .setInputFiles({
      name: "note.txt",
      mimeType: "text/plain",
      buffer: Buffer.from("Keep this"),
    });
  await page.getByRole("button", { name: "Send to my inbox" }).click();
  await expect(page.getByRole("alert")).toContainText(
    "Mail queue temporarily full",
  );
  await expect(page.getByLabel("Your message")).toHaveValue(
    "A thought worth keeping",
  );
  await expect(page.getByRole("button", { name: "Remove note.txt", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Bookmarks", exact: true }).click();
  await page.getByRole("button", { name: "Notify", exact: true }).click();
  await expect(page.getByLabel("Your message")).toHaveValue(
    "A thought worth keeping",
  );
  await page.getByRole("button", { name: "Send to my inbox" }).click();
  await expect(page.getByLabel("Your message")).toHaveValue("");
  await expect(page.getByLabel("Private email")).toBeChecked();
});

test("storage upload, download history, reading list provenance, and calendar states", async ({
  page,
  request,
}) => {
  const suffix = Date.now(),
    filename = `browser-${suffix}.txt`;
  await page.goto("/");
  await page.getByRole("button", { name: "Storage", exact: true }).click();
  await page
    .getByLabel("Choose storage files")
    .setInputFiles({
      name: filename,
      mimeType: "text/plain",
      buffer: Buffer.from("A small file"),
    });
  await page
    .getByRole("button", { name: "Upload 1 file", exact: true })
    .click();
  const file = page.getByRole("link", { name: new RegExp(filename) });
  await expect(file).toBeVisible();
  expect((await request.get(await file.getAttribute("href"))).status()).toBe(
    200,
  );
  await page.getByRole("button", { name: "Refresh downloads" }).click();
  await expect(
    page.getByRole("cell", { name: filename, exact: true }),
  ).toBeVisible();
  await request.post("/api/reading-list/items", {
    data: { title: `Reading ${suffix}`, url: `https://example.org/${suffix}` },
  });
  await page.getByRole("button", { name: "Reading list", exact: true }).click();
  await expect(
    page.getByRole("link", { name: new RegExp(`Reading ${suffix}`) }),
  ).toBeVisible();
  await page.getByText("Request details", { exact: true }).last().click();
  await expect(
    page.getByText("IP address", { exact: true }).last(),
  ).toBeVisible();
  await expect(
    page.getByRole("link", { name: "Save to home" }),
  ).toHaveAttribute("href", /^javascript:/);
  await page
    .getByRole("button", { name: "Incident manager", exact: true })
    .click();
  await expect(page.getByRole("alert")).toContainText("not configured");
  await page.route("**/api/incident-manager", (route) =>
    route.fulfill({
      contentType: "application/json",
      body: JSON.stringify({
        timezone: "Europe/Amsterdam",
        duties: [
          {
            summary: "<b>On call</b>",
            start: "2026-12-09T08:00:00Z",
            end: "2026-12-09T16:00:00Z",
            all_day: false,
            location: "Remote",
            description: "<script>not executable</script>",
          },
        ],
      }),
    }),
  );
  await page.getByRole("button", { name: "Refresh", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "<b>On call</b>" }),
  ).toBeVisible();
  await expect(
    page.getByText("<script>not executable</script>", { exact: true }),
  ).toBeVisible();
});
