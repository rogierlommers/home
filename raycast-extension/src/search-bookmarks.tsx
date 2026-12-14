import { Action, ActionPanel, Color, Icon, Keyboard, LaunchProps, List, Toast, showToast } from "@raycast/api";
import { useState } from "react";
import { getFavicon, useFetch, useFrecencySorting } from "@raycast/utils";
import { authHeaders, Bookmark, BookmarksResponse, bookmarksUrl } from "./api";

function hostname(url: string): string {
  try {
    return new URL(url).hostname;
  } catch {
    return url;
  }
}

function accessories(bookmark: Bookmark): List.Item.Accessory[] {
  const out: List.Item.Accessory[] = [];
  if (bookmark.hidden) {
    out.push({ icon: Icon.EyeDisabled, tooltip: "Hidden on the dashboard" });
  }
  if (bookmark.category) {
    out.push({ tag: bookmark.category });
  } else if (bookmark.source === "csv") {
    out.push({ tag: { value: "CSV", color: Color.SecondaryText } });
  }
  return out;
}

export default function Command(props: LaunchProps<{ arguments: Arguments.SearchBookmarks }>) {
  // Start from the text typed in Raycast's root search (fallback command) or the optional argument (`bm jira`).
  const [searchText, setSearchText] = useState((props.fallbackText ?? props.arguments.query ?? "").trim());

  // useFetch caches the last response, so the list shows instantly and refreshes in the background.
  const { data, isLoading, revalidate } = useFetch<BookmarksResponse>(bookmarksUrl(), {
    headers: authHeaders(),
    keepPreviousData: true,
    onData: (result) => {
      const skipped = result.csv_skipped ?? [];
      if (skipped.length > 0) {
        showToast({
          style: Toast.Style.Failure,
          title: `${skipped.length} CSV row${skipped.length === 1 ? "" : "s"} skipped`,
          message: skipped.map((row) => `line ${row.line}: ${row.reason}`).join("; "),
        });
      }
    },
  });

  // Most-opened bookmarks float to the top; ranking is stored locally by Raycast.
  const { data: bookmarks, visitItem, resetRanking } = useFrecencySorting(data?.items ?? []);

  return (
    <List
      isLoading={isLoading}
      searchText={searchText}
      onSearchTextChange={setSearchText}
      filtering
      searchBarPlaceholder={`Search ${bookmarks.length} bookmarks…`}
    >
      {bookmarks.map((bookmark) => (
        <List.Item
          key={bookmark.id}
          title={bookmark.title}
          subtitle={hostname(bookmark.url)}
          keywords={[bookmark.url, hostname(bookmark.url), ...(bookmark.category ? [bookmark.category] : [])]}
          icon={getFavicon(bookmark.url, { fallback: Icon.Bookmark })}
          accessories={accessories(bookmark)}
          actions={
            <ActionPanel>
              <Action.OpenInBrowser url={bookmark.url} onOpen={() => visitItem(bookmark)} />
              <Action.CopyToClipboard title="Copy URL" content={bookmark.url} onCopy={() => visitItem(bookmark)} />
              <Action.CopyToClipboard
                title="Copy as Markdown"
                content={`[${bookmark.title}](${bookmark.url})`}
                shortcut={Keyboard.Shortcut.Common.Copy}
              />
              <Action.CreateQuicklink
                title="Create Quicklink"
                quicklink={{ name: bookmark.title, link: bookmark.url }}
                shortcut={{ modifiers: ["cmd", "shift"], key: "l" }}
              />
              <Action
                title="Reload Bookmarks"
                icon={Icon.ArrowClockwise}
                shortcut={Keyboard.Shortcut.Common.Refresh}
                onAction={revalidate}
              />
              <Action title="Reset Ranking" icon={Icon.ArrowCounterClockwise} onAction={() => resetRanking(bookmark)} />
            </ActionPanel>
          }
        />
      ))}
    </List>
  );
}
