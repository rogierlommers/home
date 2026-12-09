import { useEffect, useRef, useState } from "react";
import {
  DndContext,
  KeyboardSensor,
  PointerSensor,
  closestCenter,
  pointerWithin,
  useSensor,
  useSensors,
} from "@dnd-kit/core";
import {
  SortableContext,
  sortableKeyboardCoordinates,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import {
  Bookmark,
  EyeOff,
  FilePenLine,
  FolderPlus,
  Plus,
  Trash2,
} from "lucide-react";
import { api, useResource, write } from "../api";
import { Button, Empty, ErrorMessage, Loading, Modal, Refresh } from "./UI";
import BookmarkCSV from "./BookmarkCSV";
import SortableBookmark from "./SortableBookmark";
import { reorderBookmarkIds } from "./bookmark-order";

function categoryCollision(args) {
  return args.pointerCoordinates ? pointerWithin(args) : closestCenter(args);
}

export function groupBookmarks(categories, bookmarks, includeHidden) {
  const visible = bookmarks.filter(
    (bookmark) => includeHidden || !bookmark.hidden,
  );
  const groups = categories.map((category) => ({
    ...category,
    bookmarks: visible.filter(
      (bookmark) => bookmark.category_id === category.id,
    ),
  }));
  const ids = new Set(categories.map((category) => category.id));
  const uncategorized = visible.filter(
    (bookmark) => !ids.has(bookmark.category_id),
  );
  if (uncategorized.length)
    groups.push({ id: 0, name: "Uncategorized", bookmarks: uncategorized });
  return groups;
}

function BookmarkForm({ bookmark, categories, onClose, onSaved }) {
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  async function submit(event) {
    event.preventDefault();
    if (busy) return;
    const values = new FormData(event.currentTarget);
    const title = values.get("title").trim();
    if (!title) {
      setError("Give this bookmark a name.");
      return;
    }
    setBusy(true);
    setError("");
    try {
      await write(
        bookmark?.id ? `/api/bookmarks/${bookmark.id}` : "/api/bookmarks",
        bookmark?.id ? "PATCH" : "POST",
        {
          title,
          url: values.get("url").trim(),
          category_id: Number(values.get("category_id")),
          hidden: values.get("hidden") === "on",
        },
      );
      onSaved(bookmark?.id ? "Bookmark updated." : "Bookmark added.");
      onClose();
    } catch (error) {
      setError(error.message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <Modal
      title={bookmark?.id ? "Edit bookmark" : "A new favorite"}
      onClose={onClose}
      busy={busy}
    >
      <p className="muted">A name, a link, and a place to keep it.</p>
      <form onSubmit={submit}>
        <fieldset disabled={busy}>
          <label>
            Name
            <input
              name="title"
              autoFocus
              required
              maxLength={200}
              defaultValue={bookmark?.title}
              placeholder="e.g. Personal calendar"
            />
          </label>
          <label>
            URL
            <input
              name="url"
              type="url"
              required
              defaultValue={bookmark?.url}
              placeholder="https://…"
            />
          </label>
          <label>
            Category
            <select
              aria-label="Category"
              name="category_id"
              defaultValue={bookmark?.category_id || 0}
            >
              <option value="0">Uncategorized</option>
              {categories.map((category) => (
                <option value={category.id} key={category.id}>
                  {category.name}
                </option>
              ))}
            </select>
          </label>
          <label className="check-label">
            <input
              name="hidden"
              type="checkbox"
              defaultChecked={bookmark?.hidden}
            />
            <span>
              Hide from the homepage
              <small>You can still find it with “Show hidden”.</small>
            </span>
          </label>
          <ErrorMessage>{error}</ErrorMessage>
          <div className="form-actions">
            <Button type="button" className="quiet" onClick={onClose}>
              Cancel
            </Button>
            <Button className="primary" busy={busy}>
              {bookmark?.id ? "Save changes" : "Add bookmark"}
            </Button>
          </div>
        </fieldset>
      </form>
    </Modal>
  );
}

export default function Bookmarks({ notify }) {
  const bookmarks = useResource(
    "/api/bookmarks?include_hidden=true",
    [],
    Array.isArray,
  );
  const categories = useResource("/api/categories", [], Array.isArray);
  const [showHidden, setShowHidden] = useState(false);
  const [modal, setModal] = useState(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [categoryError, setCategoryError] = useState("");
  const [dragging, setDragging] = useState(false);
  const [previewIds, setPreviewIds] = useState(null);
  const [focusId, setFocusId] = useState(null);
  const sorting = useRef(false);
  const keyboardDrag = useRef(false);
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 6 } }),
    useSensor(KeyboardSensor, {
      coordinateGetter: sortableKeyboardCoordinates,
    }),
  );
  const byId = new Map(
    bookmarks.data.map((bookmark) => [bookmark.id, bookmark]),
  );
  const displayed = previewIds
    ? previewIds.map((id) => byId.get(id)).filter(Boolean)
    : bookmarks.data;
  const groups = groupBookmarks(categories.data, displayed, showHidden);
  const sortingDisabled =
    busy ||
    bookmarks.loading ||
    categories.loading ||
    !!bookmarks.error ||
    !!categories.error ||
    modal !== null;
  useEffect(() => {
    setPreviewIds(null);
  }, [bookmarks.data]);
  useEffect(() => {
    if (!busy && focusId !== null) {
      const handle = document.querySelector(
        `[data-bookmark-handle="${CSS.escape(String(focusId))}"]`,
      );
      if (handle && !handle.disabled) handle.focus();
      setFocusId(null);
    }
  }, [busy, focusId]);
  const visibleCount = bookmarks.data.filter(
    (bookmark) => !bookmark.hidden,
  ).length;
  async function refresh() {
    await Promise.all([bookmarks.refresh(), categories.refresh()]);
  }
  function saved(message) {
    notify(message);
    refresh();
  }
  async function createCategory(event) {
    event.preventDefault();
    const name = new FormData(event.currentTarget).get("name").trim();
    if (!name || busy) return;
    setBusy(true);
    setCategoryError("");
    try {
      await write("/api/categories", "POST", { name });
      await categories.refresh();
      setModal(null);
      notify("Category created.");
    } catch (error) {
      setCategoryError(error.message);
    } finally {
      setBusy(false);
    }
  }
  async function remove() {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await api(`/api/bookmarks/${modal.bookmark.id}`, { method: "DELETE" });
      setModal(null);
      saved("Bookmark deleted.");
    } catch (error) {
      setError(error.message);
    } finally {
      setBusy(false);
    }
  }
  async function reorder(activeId, overId) {
    if (sortingDisabled || sorting.current) return;
    const ids = reorderBookmarkIds(
      bookmarks.data,
      activeId,
      overId,
      showHidden,
    );
    if (!ids) return;
    sorting.current = true;
    setBusy(true);
    setError("");
    setPreviewIds(ids);
    try {
      const result = await write("/api/bookmarks/reorder", "PATCH", { ids });
      if (result?.status !== "updated")
        throw new Error(
          "The server did not confirm the bookmark order. Refresh before retrying.",
        );
      await bookmarks.refresh();
      notify("Bookmark order saved.");
    } catch (error) {
      setPreviewIds(null);
      setError(error.message);
      await bookmarks.refresh();
    } finally {
      sorting.current = false;
      setBusy(false);
    }
  }
  async function removeCategory() {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await api(
        `/api/categories/${modal.category.id}`,
        { method: "DELETE" },
        204,
      );
      await refresh();
      setModal(null);
      notify("Category deleted. Its bookmarks are now Uncategorized.");
    } catch (error) {
      setError(error.message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <header className="bookmarks-toolbar">
        <h1>
          Bookmarks <span className="count">{visibleCount}</span>
        </h1>
        <div className="bookmark-actions">
          <Button
            icon={FolderPlus}
            className="secondary"
            disabled={busy || dragging}
            onClick={() => {
              setCategoryError("");
              setModal({ type: "category" });
            }}
          >
            New category
          </Button>
          <Button
            icon={FilePenLine}
            className="secondary"
            disabled={busy || dragging}
            onClick={() => setModal({ type: "csv" })}
          >
            Edit CSV
          </Button>
          <Button
            icon={Plus}
            className="primary"
            disabled={busy || dragging}
            onClick={() => setModal({ type: "bookmark" })}
          >
            Add bookmark
          </Button>
          <div className="toolbar-actions">
            <label className="toggle">
              <input
                type="checkbox"
                checked={showHidden}
                disabled={busy || dragging}
                onChange={(event) => setShowHidden(event.target.checked)}
              />
              Show hidden
            </label>
            <Refresh
              loading={bookmarks.loading || categories.loading}
              onClick={refresh}
              disabled={busy || dragging}
            />
          </div>
        </div>
      </header>
      <ErrorMessage>
        {error || bookmarks.error || categories.error}
      </ErrorMessage>
      {(bookmarks.loading || categories.loading) && !bookmarks.data.length ? (
        <Loading />
      ) : (
        <>
          {!bookmarks.data.length &&
            !categories.data.length &&
            !bookmarks.error &&
            !categories.error && (
              <Empty
                icon={Bookmark}
                title="Make yourself at home"
                action={
                  <Button
                    className="primary"
                    icon={Plus}
                    onClick={() => setModal({ type: "bookmark" })}
                  >
                    Add your first bookmark
                  </Button>
                }
              >
                Save a useful link. Give it a name. Come back whenever you need
                it.
              </Empty>
            )}
          <div className="category-columns">
            {groups.map((group) => (
              <section
                className="category-section"
                key={group.id}
                aria-label={`${group.name} bookmarks`}
              >
                <div className="category-heading">
                  <h2>{group.name}</h2>
                  <span className="count">{group.bookmarks.length}</span>
                  {group.id !== 0 && (
                    <button
                      className="icon-button danger-text"
                      aria-label={`Delete category ${group.name}`}
                      title={`Delete category ${group.name}`}
                      disabled={
                        busy ||
                        dragging ||
                        bookmarks.loading ||
                        categories.loading ||
                        !!bookmarks.error ||
                        !!categories.error
                      }
                      onClick={() => {
                        setError("");
                        setModal({ type: "delete-category", category: group });
                      }}
                    >
                      <Trash2 size={14} />
                    </button>
                  )}
                </div>
                {!group.bookmarks.length ? (
                  <p className="category-empty">No visible bookmarks.</p>
                ) : (
                  <DndContext
                    sensors={sensors}
                    collisionDetection={categoryCollision}
                    onDragStart={(event) => {
                      keyboardDrag.current =
                        event.activatorEvent.type === "keydown";
                      setDragging(true);
                    }}
                    onDragCancel={() => setDragging(false)}
                    onDragEnd={({ active, over }) => {
                      setDragging(false);
                      if (keyboardDrag.current) setFocusId(active.id);
                      if (over) reorder(active.id, over.id);
                    }}
                    accessibility={{
                      screenReaderInstructions: {
                        draggable:
                          "To reorder a bookmark, press Space or Enter to pick it up. Use the up and down arrow keys to move within its category. Press Space or Enter to drop, or Escape to cancel.",
                      },
                      announcements: {
                        onDragStart: ({ active }) =>
                          `Picked up ${group.bookmarks.find((bookmark) => bookmark.id === active.id)?.title || "bookmark"} in ${group.name}.`,
                        onDragOver: ({ over }) =>
                          over
                            ? `Position ${group.bookmarks.findIndex((bookmark) => bookmark.id === over.id) + 1} of ${group.bookmarks.length} in ${group.name}.`
                            : `Outside ${group.name}. Drop here to cancel.`,
                        onDragEnd: ({ active, over }) =>
                          `${over ? "Dropped" : "Canceled reordering"} ${group.bookmarks.find((bookmark) => bookmark.id === active.id)?.title || "bookmark"}.`,
                        onDragCancel: () => "Reordering canceled.",
                      },
                    }}
                  >
                    <SortableContext
                      items={group.bookmarks.map((bookmark) => bookmark.id)}
                      strategy={verticalListSortingStrategy}
                    >
                      <ul
                        className="bookmark-list"
                        aria-label={`${group.name} links`}
                      >
                        {group.bookmarks.map((bookmark) => (
                          <SortableBookmark
                            key={bookmark.id}
                            bookmark={bookmark}
                            disabled={sortingDisabled}
                            dragging={dragging}
                            onEdit={() =>
                              setModal({ type: "bookmark", bookmark })
                            }
                            onDelete={() => {
                              setError("");
                              setModal({ type: "delete", bookmark });
                            }}
                          />
                        ))}
                      </ul>
                    </SortableContext>
                  </DndContext>
                )}
              </section>
            ))}
          </div>
          {!!bookmarks.data.length && !groups.length && (
            <Empty icon={EyeOff} title="A little quiet here">
              Your bookmarks are hidden. Enable “Show hidden” to manage them.
            </Empty>
          )}
        </>
      )}
      {modal?.type === "csv" && (
        <BookmarkCSV onClose={() => setModal(null)} notify={notify} />
      )}
      {modal?.type === "bookmark" && (
        <BookmarkForm
          bookmark={modal.bookmark}
          categories={categories.data}
          onClose={() => setModal(null)}
          onSaved={saved}
        />
      )}
      {modal?.type === "category" && (
        <Modal
          title="Give your links a home"
          onClose={() => setModal(null)}
          busy={busy}
        >
          <p className="muted">
            Create a category for things that belong together.
          </p>
          <form onSubmit={createCategory}>
            <fieldset disabled={busy}>
              <label>
                Category name
                <input
                  name="name"
                  autoFocus
                  required
                  maxLength={100}
                  placeholder="e.g. Everyday essentials"
                />
              </label>
              <ErrorMessage>{categoryError}</ErrorMessage>
              <div className="form-actions">
                <Button
                  type="button"
                  className="quiet"
                  onClick={() => setModal(null)}
                >
                  Cancel
                </Button>
                <Button className="primary" busy={busy}>
                  Create category
                </Button>
              </div>
            </fieldset>
          </form>
        </Modal>
      )}
      {modal?.type === "delete" && (
        <Modal
          title="Delete this bookmark?"
          onClose={() => setModal(null)}
          busy={busy}
        >
          <p>“{modal.bookmark.title}” will be removed. This can’t be undone.</p>
          <ErrorMessage>{error}</ErrorMessage>
          <div className="form-actions">
            <Button
              className="quiet"
              onClick={() => setModal(null)}
              disabled={busy}
            >
              Keep bookmark
            </Button>
            <Button
              className="danger"
              onClick={remove}
              busy={busy}
              disabled={busy}
            >
              Delete bookmark
            </Button>
          </div>
        </Modal>
      )}
      {modal?.type === "delete-category" && (
        <Modal
          title="Delete category?"
          onClose={() => setModal(null)}
          busy={busy}
        >
          <p>
            Delete “{modal.category.name}”? All{" "}
            {
              bookmarks.data.filter(
                (bookmark) => bookmark.category_id === modal.category.id,
              ).length
            }{" "}
            bookmarks in this category, including hidden ones, will move to
            Uncategorized. No bookmarks will be deleted.
          </p>
          <ErrorMessage>{error}</ErrorMessage>
          <div className="form-actions">
            <Button
              className="quiet"
              onClick={() => setModal(null)}
              disabled={busy}
            >
              Cancel
            </Button>
            <Button
              className="danger"
              onClick={removeCategory}
              busy={busy}
              disabled={busy}
            >
              Delete category
            </Button>
          </div>
        </Modal>
      )}
    </>
  );
}
