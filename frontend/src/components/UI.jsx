import { useEffect, useRef } from "react";
import { ArrowUpRight, LoaderCircle, RefreshCw, X } from "lucide-react";

export function Button({
  children,
  icon: Icon,
  className = "",
  busy,
  ...props
}) {
  return (
    <button className={`button ${className}`} {...props}>
      {busy ? (
        <LoaderCircle size={16} className="spin" />
      ) : (
        Icon && <Icon size={16} />
      )}
      <span>{children}</span>
    </button>
  );
}
export function Refresh({
  loading,
  onClick,
  children = "Refresh",
  disabled = false,
}) {
  return (
    <Button
      className="quiet"
      icon={RefreshCw}
      busy={loading}
      onClick={onClick}
      disabled={loading || disabled}
    >
      {children}
    </Button>
  );
}
export function ErrorMessage({ children }) {
  return children ? (
    <div className="error-message" role="alert">
      {children}
    </div>
  ) : null;
}
export function Empty({ icon: Icon, title, children, action }) {
  return (
    <div className="empty">
      <span className="empty-icon">
        <Icon size={25} strokeWidth={1.5} />
      </span>
      <h3>{title}</h3>
      <p>{children}</p>
      {action}
    </div>
  );
}
export function Loading({ children = "Loading your space…" }) {
  return (
    <div className="loading" role="status">
      <LoaderCircle size={18} className="spin" />
      {children}
    </div>
  );
}
export function SectionHeader({ eyebrow, title, description, children }) {
  return (
    <header
      className={`section-header ${!eyebrow && !description ? "compact-header" : ""}`}
    >
      <div>
        {eyebrow && <p className="eyebrow">{eyebrow}</p>}
        <h1>{title}</h1>
        {description && <p className="description">{description}</p>}
      </div>
      {children && <div className="header-actions">{children}</div>}
    </header>
  );
}
export function Modal({
  title,
  children,
  onClose,
  busy = false,
  className = "",
}) {
  const dialog = useRef();
  useEffect(() => {
    const node = dialog.current;
    const previous = document.activeElement;
    node.showModal();
    return () => {
      node.close();
      previous?.focus();
    };
  }, []);
  return (
    <dialog
      ref={dialog}
      className={`modal ${className}`}
      aria-labelledby="modal-title"
      onCancel={(event) => {
        event.preventDefault();
        if (!busy) onClose();
      }}
      onClick={(event) => {
        if (event.target === event.currentTarget && !busy) onClose();
      }}
    >
      <div className="modal-inner">
        <div className="modal-heading">
          <h2 id="modal-title">{title}</h2>
          <button
            className="icon-button"
            aria-label="Close dialog"
            onClick={onClose}
            disabled={busy}
          >
            <X size={20} />
          </button>
        </div>
        {children}
      </div>
    </dialog>
  );
}
export function ExternalLink({ href, children, ...props }) {
  return (
    <a href={href} {...props}>
      {children}
      <ArrowUpRight size={15} aria-hidden="true" />
    </a>
  );
}
