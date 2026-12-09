import { useState } from "react";
import {
  ArrowDown,
  ArrowUp,
  Bookmark,
  EyeOff,
  FilePenLine,
  FolderPlus,
  Pencil,
  Plus,
  Trash2,
} from "lucide-react";
import { api, hostname, safeURL, useResource, write } from "../api";
import { Button, Empty, ErrorMessage, Loading, Modal, Refresh } from "./UI";
import BookmarkCSV from "./BookmarkCSV";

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
  const bookmarks = useResource("/api/bookmarks?include_hidden=true", []);
  const categories = useResource("/api/categories", []);
  const [showHidden, setShowHidden] = useState(false);
  const [modal, setModal] = useState(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [categoryError, setCategoryError] = useState("");
  const groups = groupBookmarks(categories.data, bookmarks.data, showHidden);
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
  async function move(bookmark, direction) {
    const group = bookmarks.data.filter(
      (item) =>
        item.category_id === bookmark.category_id &&
        (showHidden || !item.hidden),
    );
    const neighbor =
      group[group.findIndex((item) => item.id === bookmark.id) + direction];
    if (!neighbor || busy) return;
    const ids = bookmarks.data.map((item) => item.id);
    const from = ids.indexOf(bookmark.id),
      to = ids.indexOf(neighbor.id);
    [ids[from], ids[to]] = [ids[to], ids[from]];
    setBusy(true);
    setError("");
    try {
      await write("/api/bookmarks/reorder", "PATCH", { ids });
      await bookmarks.refresh();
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
            onClick={() => setModal({ type: "csv" })}
          >
            Edit CSV
          </Button>
          <Button
            icon={Plus}
            className="primary"
            onClick={() => setModal({ type: "bookmark" })}
          >
            Add bookmark
          </Button>
          <div className="toolbar-actions">
            <label className="toggle">
              <input
                type="checkbox"
                checked={showHidden}
                onChange={(event) => setShowHidden(event.target.checked)}
              />
              Show hidden
            </label>
            <Refresh
              loading={bookmarks.loading || categories.loading}
              onClick={refresh}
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
                </div>
                {!group.bookmarks.length ? (
                  <p className="category-empty">No visible bookmarks.</p>
                ) : (
                  <ul
                    className="bookmark-list"
                    aria-label={`${group.name} links`}
                  >
                    {group.bookmarks.map((bookmark) => (
                      <li
                        className={`bookmark-row ${bookmark.hidden ? "is-hidden" : ""}`}
                        key={bookmark.id}
                      >
                        <a
                          className="bookmark-link"
                          href={safeURL(bookmark.url)}
                        >
                          <span className="bookmark-text">
                            <strong>{bookmark.title}</strong>
                            <span className="bookmark-meta">
                              {hostname(bookmark.url)}
                              {bookmark.hidden && (
                                <span className="hidden-label">
                                  <EyeOff size={12} />
                                  Hidden
                                </span>
                              )}
                            </span>
                          </span>
                        </a>
                        <div className="row-actions">
                          <button
                            className="icon-button"
                            aria-label={`Move ${bookmark.title} up`}
                            disabled={
                              busy || group.bookmarks[0]?.id === bookmark.id
                            }
                            onClick={() => move(bookmark, -1)}
                          >
                            <ArrowUp size={13} />
                          </button>
                          <button
                            className="icon-button"
                            aria-label={`Move ${bookmark.title} down`}
                            disabled={
                              busy || group.bookmarks.at(-1)?.id === bookmark.id
                            }
                            onClick={() => move(bookmark, 1)}
                          >
                            <ArrowDown size={13} />
                          </button>
                          <button
                            className="icon-button"
                            aria-label={`Edit ${bookmark.title}`}
                            onClick={() =>
                              setModal({ type: "bookmark", bookmark })
                            }
                          >
                            <Pencil size={14} />
                          </button>
                          <button
                            className="icon-button danger-text"
                            aria-label={`Delete ${bookmark.title}`}
                            onClick={() => {
                              setError("");
                              setModal({ type: "delete", bookmark });
                            }}
                          >
                            <Trash2 size={14} />
                          </button>
                        </div>
                      </li>
                    ))}
                  </ul>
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
    </>
  );
}
