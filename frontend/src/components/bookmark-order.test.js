import { expect, it } from "vitest";
import { reorderBookmarkIds } from "./bookmark-order";

const bookmarks = [
  { id: 1, category_id: 7, hidden: false },
  { id: 2, category_id: 8, hidden: false },
  { id: 3, category_id: 7, hidden: true },
  { id: 4, category_id: 7, hidden: false },
  { id: 5, category_id: 7, hidden: false },
  { id: 6, category_id: 0, hidden: false },
];

it("moves rather than swaps and preserves other categories and hidden slots", () => {
  const before = structuredClone(bookmarks);
  expect(reorderBookmarkIds(bookmarks, 1, 5, false)).toEqual([
    4, 2, 3, 5, 1, 6,
  ]);
  expect(reorderBookmarkIds(bookmarks, 5, 1, false)).toEqual([
    5, 2, 3, 1, 4, 6,
  ]);
  expect(bookmarks).toEqual(before);
});

it("includes every ID exactly once when hidden bookmarks are shown", () => {
  const ids = reorderBookmarkIds(bookmarks, 3, 5, true);
  expect(ids).toEqual([1, 2, 4, 5, 3, 6]);
  expect([...ids].sort()).toEqual(bookmarks.map((bookmark) => bookmark.id));
  expect(bookmarks[2].hidden).toBe(true);
});

it.each([
  [1, 1],
  [1, 2],
  [1, 99],
  [99, 1],
  [3, 4],
  [1, 3],
])(
  "ignores invalid, cross-category, hidden, or unchanged moves: %s -> %s",
  (active, over) => {
    expect(reorderBookmarkIds(bookmarks, active, over, false)).toBeNull();
  },
);

it("supports Uncategorized without shifting other category slots", () => {
  expect(
    reorderBookmarkIds(
      [
        { id: 1, category_id: 0 },
        { id: 2, category_id: 7 },
        { id: 3, category_id: 0 },
      ],
      1,
      3,
      false,
    ),
  ).toEqual([3, 2, 1]);
});
