import { useEffect, useRef } from "react";
import { ArrowUpRight, BookOpen, BookmarkPlus, Rss } from "lucide-react";
import { dateTime, hostname, safeURL, useResource } from "../api";
import { Empty, ErrorMessage, Loading, Refresh, SectionHeader } from "./UI";

export default function ReadingList() {
  const items = useResource("/api/reading-list/items", []);
  const bookmarklet = useRef();
  useEffect(() => {
    // Set on the DOM directly: React deliberately blocks javascript: links.
    // The source is app-owned code and a JSON-escaped same-origin endpoint.
    const endpoint = JSON.stringify(
      `${location.origin}/api/reading-list/bookmarklet-input`,
    );
    bookmarklet.current.setAttribute(
      "href",
      `javascript:(()=>{location.href=${endpoint}+'?url='+encodeURIComponent(location.href)+'&title='+encodeURIComponent(document.title)})()`,
    );
  }, []);
  return (
    <>
      <SectionHeader
        eyebrow="FOR A QUIETER MOMENT"
        title="Worth coming back to."
        description="Interesting things don’t have to interrupt what you’re doing."
      >
        <a className="button secondary" href="/api/reading-list/rss">
          <Rss size={16} />
          RSS feed
        </a>
        <Refresh loading={items.loading} onClick={items.refresh} />
      </SectionHeader>
      <div className="bookmarklet-panel">
        <span className="mini-icon">
          <BookmarkPlus size={23} />
        </span>
        <div>
          <h2>A good read, saved in a click.</h2>
          <p>
            Drag this button to your bookmarks bar. On any page, use it to
            review the address and save it securely.
          </p>
        </div>
        <a
          className="button primary"
          ref={bookmarklet}
          href="#"
          draggable
          onClick={(event) => event.preventDefault()}
        >
          <BookmarkPlus size={17} />
          Save to home
        </a>
      </div>
      <div className="collection-toolbar">
        <h2>
          Your reading list <span className="count">{items.data.length}</span>
        </h2>
        <span className="muted">No rush. It’ll be here.</span>
      </div>
      <ErrorMessage>{items.error}</ErrorMessage>
      {items.loading && !items.data.length ? (
        <Loading />
      ) : !items.data.length && !items.error ? (
        <Empty icon={BookOpen} title="Something for a slower moment">
          Save your first article with the bookmarklet above. Your personal RSS
          feed updates automatically.
        </Empty>
      ) : (
        <div className="reading-list">
          {items.data.map((item) => (
            <article className="reading-card" key={item.id}>
              <div className="article-icon">
                <BookOpen size={22} strokeWidth={1.5} />
              </div>
              <div className="article-body">
                <p className="eyebrow">{hostname(item.url)}</p>
                <a className="article-title" href={safeURL(item.url)}>
                  {item.title || item.url}
                  <ArrowUpRight size={18} />
                </a>
                <p className="muted">Saved {dateTime(item.created_at)}</p>
                <details>
                  <summary>Request details</summary>
                  {item.client_ip || item.user_agent || item.referer ? (
                    <dl>
                      <dt>IP address</dt>
                      <dd>{item.client_ip || "Not provided"}</dd>
                      <dt>User agent</dt>
                      <dd>{item.user_agent || "Not provided"}</dd>
                      <dt>Referrer</dt>
                      <dd>{item.referer || "Not provided"}</dd>
                    </dl>
                  ) : (
                    <p className="muted">No request details recorded.</p>
                  )}
                </details>
              </div>
            </article>
          ))}
        </div>
      )}
    </>
  );
}
