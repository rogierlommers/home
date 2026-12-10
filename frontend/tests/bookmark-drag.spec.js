import { test, expect } from "@playwright/test";

async function create(request, name, items) {
  const category = await (
    await request.post("/api/categories", { data: { name } })
  ).json();
  const bookmarks = [];
  for (const [title, hidden = false] of items) {
    bookmarks.push(
      await (
        await request.post("/api/bookmarks", {
          data: {
            title,
            url: `https://example.org/${Date.now()}-${bookmarks.length}`,
            category_id: category.id,
            hidden,
          },
        })
      ).json(),
    );
  }
  return { category, bookmarks };
}

// dnd-kit attaches its keydown listener in a setTimeout after a keyboard pickup,
// while the pressed state renders immediately. A timer queued now runs after
// that one, so arrow keys pressed afterwards are not lost.
async function keyboardSensorReady(page) {
  await page.evaluate(() => new Promise((resolve) => setTimeout(resolve)));
}

async function drag(page, handle, target) {
  await handle.evaluate((element) =>
    element
      .closest(".category-section")
      .scrollIntoView({ block: "center", inline: "nearest" }),
  );
  await handle.scrollIntoViewIfNeeded();
  await expect(handle).toBeEnabled();
  const from = await handle.boundingBox(),
    to = await target.boundingBox();
  await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2);
  await page.mouse.down();
  await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2 + 8, {
    steps: 3,
  });
  await expect(handle.locator("xpath=ancestor::li[1]")).toHaveClass(
    /is-dragging/,
  );
  await page.mouse.move(to.x + to.width / 2, to.y + to.height / 2, {
    steps: 15,
  });
  await page.evaluate(
    () =>
      new Promise((resolve) =>
        requestAnimationFrame(() => requestAnimationFrame(resolve)),
      ),
  );
  await page.mouse.up();
}

test("names-only bookmarks support pointer sorting, preserve hidden/other slots, and persist after reload", async ({
  page,
  request,
}) => {
  const suffix = Date.now();
  const category = await (
    await request.post("/api/categories", { data: { name: `Drag ${suffix}` } })
  ).json();
  const other = await (
    await request.post("/api/categories", { data: { name: `Other ${suffix}` } })
  ).json();
  const records = [];
  for (const [title, cid, hidden] of [
    ["First", category.id, false],
    ["Other", other.id, false],
    ["Hidden", category.id, true],
    ["Second", category.id, false],
    ["Third", category.id, false],
  ]) {
    records.push(
      await (
        await request.post("/api/bookmarks", {
          data: {
            title: `${title} ${suffix}`,
            url: `https://${title.toLowerCase()}.example/${suffix}`,
            category_id: cid,
            hidden,
          },
        })
      ).json(),
    );
  }
  const before = await (
    await request.get("/api/bookmarks?include_hidden=true")
  ).json();
  await page.setViewportSize({ width: 1360, height: 900 });
  await page.goto("/");
  const column = page.getByRole("region", {
    name: `${category.name} bookmarks`,
    exact: true,
  });
  await expect(
    column.getByRole("link", { name: `First ${suffix}`, exact: true }),
  ).toHaveText(`First ${suffix}`);
  await expect(column.getByText(/\.example/)).toHaveCount(0);
  await expect(
    column.getByRole("button", { name: /^Move .* (up|down)$/ }),
  ).toHaveCount(0);
  const response = page.waitForResponse(
    (response) =>
      response.url().endsWith("/api/bookmarks/reorder") &&
      response.request().method() === "PATCH",
  );
  await drag(
    page,
    column.getByRole("button", {
      name: `Reorder First ${suffix}`,
      exact: true,
    }),
    column
      .getByRole("link", { name: `Third ${suffix}`, exact: true })
      .locator(".."),
  );
  const saved = await response;
  expect(saved.status()).toBe(200);
  const payload = saved.request().postDataJSON().ids;
  const selectedSlots = before
    .filter((item) => item.category_id === category.id && !item.hidden)
    .map((item) => item.id);
  const sorted = [selectedSlots[1], selectedSlots[2], selectedSlots[0]];
  let index = 0;
  expect(payload).toEqual(
    before.map((item) =>
      selectedSlots.includes(item.id) ? sorted[index++] : item.id,
    ),
  );
  await expect(column.getByRole("link")).toHaveText([
    `Second ${suffix}`,
    `Third ${suffix}`,
    `First ${suffix}`,
  ]);
  const after = await (
    await request.get("/api/bookmarks?include_hidden=true")
  ).json();
  expect(after.map((item) => item.id)).toEqual(payload);
  for (const item of after) {
    const original = before.find((before) => before.id === item.id);
    expect({ ...item, position: original.position }).toEqual(original);
  }
  await page.reload();
  await expect(column.getByRole("link")).toHaveText([
    `Second ${suffix}`,
    `Third ${suffix}`,
    `First ${suffix}`,
  ]);
  await page.getByLabel("Show hidden").check();
  await expect(
    column.getByRole("img", { name: "Hidden bookmark" }),
  ).toBeVisible();
  const hiddenResponse = page.waitForResponse(
    (response) =>
      response.url().endsWith("/api/bookmarks/reorder") &&
      response.request().method() === "PATCH",
  );
  await drag(
    page,
    column.getByRole("button", {
      name: `Reorder Hidden ${suffix}`,
      exact: true,
    }),
    column
      .getByRole("link", { name: `First ${suffix}`, exact: true })
      .locator(".."),
  );
  await hiddenResponse;
  await expect(column.getByRole("link")).toHaveText([
    `Second ${suffix}`,
    `Third ${suffix}`,
    `First ${suffix}`,
    `Hidden ${suffix}`,
  ]);
});

test("keyboard sorting restores focus, Escape cancels, and cross-category drops do not save", async ({
  page,
  request,
}) => {
  const suffix = Date.now();
  const source = await create(request, `Keyboard ${suffix}`, [
    [`One ${suffix}`],
    [`Two ${suffix}`],
    [`Three ${suffix}`],
  ]);
  const target = await create(request, `No cross-category ${suffix}`, [
    [`Outside ${suffix}`],
  ]);
  await page.setViewportSize({ width: 1600, height: 1000 });
  await page.goto("/");
  const column = page.getByRole("region", {
    name: `${source.category.name} bookmarks`,
    exact: true,
  });
  const handle = column.getByRole("button", {
    name: `Reorder Three ${suffix}`,
    exact: true,
  });
  const status = column.getByRole("status");
  await handle.focus();
  await page.keyboard.press("Space");
  await expect(handle).toHaveAttribute("aria-pressed", "true");
  await keyboardSensorReady(page);
  await expect(status).toHaveText(`Position 3 of 3 in ${source.category.name}.`);
  await page.keyboard.press("ArrowUp");
  await expect(status).toHaveText(`Position 2 of 3 in ${source.category.name}.`);
  const savedOrder = page.waitForResponse(
    (response) =>
      response.url().endsWith("/api/bookmarks/reorder") &&
      response.request().method() === "PATCH",
  );
  await page.keyboard.press("Space");
  expect((await savedOrder).ok()).toBe(true);
  await expect(handle).not.toHaveAttribute("aria-pressed", "true");
  await expect(column.getByRole("link")).toHaveText([
    `One ${suffix}`,
    `Three ${suffix}`,
    `Two ${suffix}`,
  ]);
  await expect(handle).toBeEnabled();
  await expect(handle).toBeFocused();
  let writes = 0;
  page.on("request", (request) => {
    if (
      request.method() === "PATCH" &&
      request.url().endsWith("/api/bookmarks/reorder")
    )
      writes++;
  });
  await handle.press("Space");
  await expect(handle).toHaveAttribute("aria-pressed", "true");
  await keyboardSensorReady(page);
  await expect(status).toHaveText(`Position 2 of 3 in ${source.category.name}.`);
  await page.keyboard.press("ArrowDown");
  await expect(status).toHaveText(`Position 3 of 3 in ${source.category.name}.`);
  await page.keyboard.press("Escape");
  await expect(handle).not.toHaveAttribute("aria-pressed", "true");
  await expect(status).toHaveText("Reordering canceled.");
  await expect(column.getByRole("link")).toHaveText([
    `One ${suffix}`,
    `Three ${suffix}`,
    `Two ${suffix}`,
  ]);
  const outside = page
    .getByRole("region", {
      name: `${target.category.name} bookmarks`,
      exact: true,
    })
    .getByRole("link");
  await drag(page, handle, outside.locator(".."));
  await page.waitForTimeout(300);
  expect(writes).toBe(0);
});

test("failed sorting restores server order and retains all bookmarks", async ({
  page,
  request,
}) => {
  const suffix = Date.now();
  const source = await create(request, `Failed drag ${suffix}`, [
    [`Alpha ${suffix}`],
    [`Beta ${suffix}`],
  ]);
  await page.route("**/api/bookmarks/reorder", (route) =>
    route.fulfill({ status: 500, json: { error: "Order save failed" } }),
  );
  await page.goto("/");
  const column = page.getByRole("region", {
    name: `${source.category.name} bookmarks`,
    exact: true,
  });
  await drag(
    page,
    column.getByRole("button", {
      name: `Reorder Alpha ${suffix}`,
      exact: true,
    }),
    column
      .getByRole("link", { name: `Beta ${suffix}`, exact: true })
      .locator(".."),
  );
  await expect(page.getByRole("alert")).toContainText("Order save failed");
  await expect(column.getByRole("link")).toHaveText([
    `Alpha ${suffix}`,
    `Beta ${suffix}`,
  ]);
  expect(
    (await (await request.get("/api/bookmarks?include_hidden=true")).json())
      .filter((item) => item.category_id === source.category.id)
      .map((item) => item.id),
  ).toEqual(source.bookmarks.map((item) => item.id));
});

test("touch dragging works from the handle without requiring arrow buttons", async ({
  browser,
  request,
}) => {
  const suffix = Date.now();
  const source = await create(request, `Touch ${suffix}`, [
    [`Touch one ${suffix}`],
    [`Touch two ${suffix}`],
  ]);
  const context = await browser.newContext({
    baseURL: test.info().project.use.baseURL,
    viewport: { width: 390, height: 844 },
    hasTouch: true,
    isMobile: true,
  });
  const page = await context.newPage();
  try {
    await page.goto("/");
    const column = page.getByRole("region", {
      name: `${source.category.name} bookmarks`,
      exact: true,
    });
    const handle = column.getByRole("button", {
      name: `Reorder Touch one ${suffix}`,
      exact: true,
    });
    await handle.scrollIntoViewIfNeeded();
    const from = await handle.boundingBox(),
      to = await column
        .getByRole("link", { name: `Touch two ${suffix}`, exact: true })
        .locator("..")
        .boundingBox();
    const session = await context.newCDPSession(page);
    const x = from.x + from.width / 2,
      y = from.y + from.height / 2;
    await session.send("Input.dispatchTouchEvent", {
      type: "touchStart",
      touchPoints: [{ x, y, id: 1 }],
    });
    for (let step = 1; step <= 12; step++) {
      await session.send("Input.dispatchTouchEvent", {
        type: "touchMove",
        touchPoints: [
          {
            x: x + ((to.x + to.width / 2 - x) * step) / 12,
            y: y + ((to.y + to.height / 2 - y) * step) / 12,
            id: 1,
          },
        ],
      });
    }
    await session.send("Input.dispatchTouchEvent", {
      type: "touchEnd",
      touchPoints: [],
    });
    await expect(column.getByRole("link")).toHaveText([
      `Touch two ${suffix}`,
      `Touch one ${suffix}`,
    ]);
    await page.reload();
    await expect(column.getByRole("link")).toHaveText([
      `Touch two ${suffix}`,
      `Touch one ${suffix}`,
    ]);
  } finally {
    await context.close();
  }
});
