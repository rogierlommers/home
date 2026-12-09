import { useEffect, useState } from "react";
import {
  BookOpen,
  Bookmark,
  Check,
  ChevronRight,
  Files,
  House,
  Mail,
  ShieldCheck,
  X,
} from "lucide-react";
import Bookmarks from "./components/Bookmarks";
import Notify from "./components/Notify";
import Storage from "./components/Storage";
import ReadingList from "./components/ReadingList";
import IncidentManager from "./components/IncidentManager";

const pages = [
  { id: "bookmarks", name: "Bookmarks", icon: Bookmark, component: Bookmarks },
  { id: "notify", name: "Notify", icon: Mail, component: Notify },
  { id: "storage", name: "Storage", icon: Files, component: Storage },
  {
    id: "reading-list",
    name: "Reading list",
    icon: BookOpen,
    component: ReadingList,
  },
  {
    id: "incident-manager",
    name: "Incident manager",
    icon: ShieldCheck,
    component: IncidentManager,
  },
];
function initialPage() {
  try {
    const saved = sessionStorage.getItem("home-page");
    return pages.some((page) => page.id === saved) ? saved : "bookmarks";
  } catch {
    return "bookmarks";
  }
}

export default function App() {
  const [active, setActive] = useState(initialPage);
  const [visited, setVisited] = useState(() => new Set([active]));
  const [message, notify] = useState("");
  const page = pages.find((page) => page.id === active);
  const today = new Date().toLocaleDateString(undefined, {
    weekday: "long",
    month: "long",
    day: "numeric",
  });
  useEffect(() => {
    if (!message) return;
    const timer = setTimeout(() => notify(""), 5000);
    return () => clearTimeout(timer);
  }, [message]);
  function navigate(id) {
    setActive(id);
    setVisited((previous) => new Set([...previous, id]));
    try {
      sessionStorage.setItem("home-page", id);
    } catch {
      /* Storage is optional. */
    }
  }
  return (
    <div className="app-shell">
      <a className="skip-link" href="#main">
        Skip to content
      </a>
      <aside className="sidebar">
        <a href="/" className="brand" aria-label="home homepage">
          <span className="brand-mark">
            <House size={23} strokeWidth={1.7} />
          </span>
          <span>
            home<span className="brand-period">.</span>
          </span>
        </a>
        <p className="sidebar-caption">YOUR PERSONAL CORNER</p>
        <nav aria-label="Main navigation">
          {pages.map(({ id, name, icon: Icon }) => (
            <button
              key={id}
              onClick={() => navigate(id)}
              className={`nav-item ${active === id ? "active" : ""}`}
              aria-current={active === id ? "page" : undefined}
            >
              <Icon size={19} strokeWidth={1.65} />
              <span>{name}</span>
              {active === id && <span className="nav-dot" />}
            </button>
          ))}
        </nav>
        <div className="sidebar-bottom">
          <div className="sidebar-drawing" aria-hidden="true">
            ✳
          </div>
          <p>
            A place for your
            <br />
            <strong>everyday things.</strong>
          </p>
          <div className="sidebar-meta">
            <span className="status-dot" />
            Just for you
          </div>
        </div>
      </aside>
      <div className="main-shell">
        <header className="topbar">
          <div className="breadcrumb">
            <House size={14} />
            <span>home</span>
            <ChevronRight size={13} />
            <strong>{page.name}</strong>
          </div>
          <time>{today}</time>
        </header>
        <main id="main" tabIndex={-1}>
          {pages.map(
            ({ id, component: Component }) =>
              visited.has(id) && (
                <section
                  key={id}
                  hidden={active !== id}
                  aria-label={pages.find((page) => page.id === id).name}
                >
                  <Component notify={notify} />
                </section>
              ),
          )}
        </main>
        <footer className="footer">
          <span>Made for your everyday.</span>
          <span>
            home <span aria-hidden="true">·</span>{" "}
            <a href="/docs/index.html">API reference</a>
            <span
              className="build-info"
              title={new Date(__BUILD_TIME__).toLocaleString()}
            >
              {" "}
              · web build {new Date(__BUILD_TIME__).toLocaleDateString()}
            </span>
          </span>
        </footer>
      </div>
      {message && (
        <div className="toast" role="status">
          <Check size={18} />
          <span>{message}</span>
          <button
            className="icon-button"
            onClick={() => notify("")}
            aria-label="Dismiss notification"
          >
            <X size={16} />
          </button>
        </div>
      )}
    </div>
  );
}
