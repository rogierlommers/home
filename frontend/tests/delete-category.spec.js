import { test, expect } from "@playwright/test";

test("deleting a category moves visible and hidden bookmarks to Uncategorized without changing other fields", async ({
  page,
  request,
}) => {
  const suffix = Date.now();
  const name = `Remove category ${suffix}`;
  const category = await (
    await request.post("/api/categories", { data: { name } })
  ).json();
  for (const [title, hidden] of [
    [`Visible ${suffix}`, false],
    [`Hidden ${suffix}`, true],
  ]) {
    await request.post("/api/bookmarks", {
      data: {
        title,
        url: `https://example.com/${title.replaceAll(" ", "-")}`,
        category_id: category.id,
        hidden,
      },
    });
  }
  const before = await (
    await request.get("/api/bookmarks?include_hidden=true")
  ).json();
  await page.goto("/");
  const column = page.getByRole("region", {
    name: `${name} bookmarks`,
    exact: true,
  });
  const trash = column.getByRole("button", {
    name: `Delete category ${name}`,
    exact: true,
  });
  await expect(trash).toBeVisible();
  await trash.click();
  const dialog = page.getByRole("dialog", {
    name: "Delete category?",
    exact: true,
  });
  await expect(dialog).toContainText("All 2 bookmarks");
  await expect(dialog).toContainText("including hidden ones");
  await dialog.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(column).toBeVisible();
  await trash.click();
  await dialog
    .getByRole("button", { name: "Delete category", exact: true })
    .click();
  await expect(column).toHaveCount(0);
  const uncategorized = page.getByRole("region", {
    name: "Uncategorized bookmarks",
    exact: true,
  });
  await expect(
    uncategorized.getByRole("link", { name: new RegExp(`Visible ${suffix}`) }),
  ).toBeVisible();
  await expect(
    uncategorized.getByRole("link", { name: new RegExp(`Hidden ${suffix}`) }),
  ).toHaveCount(0);
  await page.getByLabel("Show hidden").check();
  await expect(
    uncategorized.getByRole("link", { name: new RegExp(`Hidden ${suffix}`) }),
  ).toBeVisible();
  await expect(
    uncategorized.getByRole("button", { name: /Delete category/ }),
  ).toHaveCount(0);
  const after = await (
    await request.get("/api/bookmarks?include_hidden=true")
  ).json();
  expect(after).toEqual(
    before.map((bookmark) =>
      bookmark.category_id === category.id
        ? { ...bookmark, category_id: 0 }
        : bookmark,
    ),
  );
  const alfred = await (
    await request.get("/api/bookmarks/alfred?include_hidden=true")
  ).json();
  expect(alfred.items.some((item) => item.title === `Hidden ${suffix}`)).toBe(
    true,
  );

  const emptyName = `Empty category ${suffix}`;
  await request.post("/api/categories", { data: { name: emptyName } });
  await page.getByRole("button", { name: "Refresh", exact: true }).click();
  const empty = page.getByRole("region", {
    name: `${emptyName} bookmarks`,
    exact: true,
  });
  await empty
    .getByRole("button", { name: `Delete category ${emptyName}`, exact: true })
    .click();
  await expect(dialog).toContainText("All 0 bookmarks");
  await dialog
    .getByRole("button", { name: "Delete category", exact: true })
    .click();
  await expect(empty).toHaveCount(0);
});

test("category deletion failures retain the dialog and successful HTML cannot masquerade as deletion", async ({
  page,
  request,
}) => {
  const name = `Retry category ${Date.now()}`;
  const category = await (
    await request.post("/api/categories", { data: { name } })
  ).json();
  let attempts = 0;
  await page.route(`**/api/categories/${category.id}`, (route) => {
    if (route.request().method() !== "DELETE") return route.continue();
    attempts++;
    if (attempts === 1)
      return route.fulfill({
        status: 500,
        json: { error: "Category deletion failed" },
      });
    if (attempts === 2)
      return route.fulfill({
        status: 200,
        contentType: "text/html",
        body: "<html>Log in</html>",
      });
    return route.continue();
  });
  await page.goto("/");
  const column = page.getByRole("region", {
    name: `${name} bookmarks`,
    exact: true,
  });
  await column
    .getByRole("button", { name: `Delete category ${name}`, exact: true })
    .click();
  const dialog = page.getByRole("dialog", {
    name: "Delete category?",
    exact: true,
  });
  await dialog
    .getByRole("button", { name: "Delete category", exact: true })
    .click();
  await expect(dialog.getByRole("alert")).toContainText(
    "Category deletion failed",
  );
  await expect(dialog).toBeVisible();
  await dialog
    .getByRole("button", { name: "Delete category", exact: true })
    .click();
  await expect(dialog.getByRole("alert")).toContainText("Request failed (200)");
  expect(
    (await (await request.get("/api/categories")).json()).some(
      (item) => item.id === category.id,
    ),
  ).toBe(true);
  await dialog
    .getByRole("button", { name: "Delete category", exact: true })
    .click();
  await expect(dialog).not.toBeVisible();
  await expect(column).toHaveCount(0);
});
