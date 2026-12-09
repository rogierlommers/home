import { useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { EyeOff, GripVertical, Pencil, Trash2 } from "lucide-react";
import { safeURL } from "../api";

export default function SortableBookmark({
  bookmark,
  disabled,
  dragging,
  onEdit,
  onDelete,
}) {
  const {
    attributes,
    listeners,
    setNodeRef,
    setActivatorNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id: bookmark.id, disabled });
  return (
    <li
      ref={setNodeRef}
      style={{ transform: CSS.Transform.toString(transform), transition }}
      className={`bookmark-row ${bookmark.hidden ? "is-hidden" : ""} ${isDragging ? "is-dragging" : ""}`}
    >
      <button
        ref={setActivatorNodeRef}
        {...attributes}
        {...listeners}
        type="button"
        className="icon-button bookmark-drag-handle"
        data-bookmark-handle={bookmark.id}
        aria-label={`Reorder ${bookmark.title}`}
        title="Drag to reorder; Space or Enter picks up, arrow keys move, Escape cancels"
        disabled={disabled}
      >
        <GripVertical size={14} />
      </button>
      <a
        className="bookmark-link"
        href={safeURL(bookmark.url)}
        draggable={false}
      >
        <span className="bookmark-text">
          <strong>{bookmark.title}</strong>
        </span>
      </a>
      {bookmark.hidden && (
        <span
          className="hidden-label"
          role="img"
          aria-label="Hidden bookmark"
          title="Hidden"
        >
          <EyeOff size={12} aria-hidden="true" />
        </span>
      )}
      <div className="row-actions">
        <button
          type="button"
          className="icon-button"
          aria-label={`Edit ${bookmark.title}`}
          disabled={disabled || dragging}
          onClick={onEdit}
        >
          <Pencil size={14} />
        </button>
        <button
          type="button"
          className="icon-button danger-text"
          aria-label={`Delete ${bookmark.title}`}
          disabled={disabled || dragging}
          onClick={onDelete}
        >
          <Trash2 size={14} />
        </button>
      </div>
    </li>
  );
}
