import { arrayMove } from "@dnd-kit/sortable";

// Replace only the displayed category's slots. The API requires every ID,
// including hidden links and links in other columns, in the reorder payload.
export function reorderBookmarkIds(bookmarks, activeId, overId, includeHidden) {
  const active = bookmarks.find((bookmark) => bookmark.id === activeId);
  const over = bookmarks.find((bookmark) => bookmark.id === overId);
  if (
    !active ||
    !over ||
    activeId === overId ||
    active.category_id !== over.category_id
  )
    return null;
  const included = (bookmark) =>
    bookmark.category_id === active.category_id &&
    (includeHidden || !bookmark.hidden);
  const categoryIds = bookmarks.filter(included).map((bookmark) => bookmark.id);
  const from = categoryIds.indexOf(activeId),
    to = categoryIds.indexOf(overId);
  if (from < 0 || to < 0) return null;
  const reordered = arrayMove(categoryIds, from, to);
  let index = 0;
  return bookmarks.map((bookmark) =>
    included(bookmark) ? reordered[index++] : bookmark.id,
  );
}
