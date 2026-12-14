import { getPreferenceValues } from "@raycast/api";
import { openAsBlob } from "node:fs";
import { basename } from "node:path";

export type Recipient = "private" | "work";

export interface Bookmark {
  /** Stable per bookmark ("bookmark:<id>" or "csv:<hash>"), used for frecency ranking. */
  id: string;
  title: string;
  url: string;
  category?: string;
  source: "bookmark" | "csv";
  hidden: boolean;
}

export interface SkippedCSVRow {
  line: number;
  reason: string;
}

export interface BookmarksResponse {
  items: Bookmark[];
  csv_skipped: SkippedCSVRow[];
}

export function bookmarksUrl(): string {
  return apiUrl("/api/external/bookmarks/raycast");
}

export interface NoteInput {
  body: string;
  subject?: string;
  recipient: Recipient;
  attachments?: string[];
}

export function apiUrl(path: string): string {
  const { baseUrl } = getPreferenceValues<Preferences>();
  return `${baseUrl.replace(/\/+$/, "")}${path}`;
}

export function authHeaders(): Record<string, string> {
  const { apiToken } = getPreferenceValues<Preferences>();
  return { Authorization: `Bearer ${apiToken}` };
}

export function defaultRecipient(): Recipient {
  const { defaultRecipient } = getPreferenceValues<Preferences>();
  return defaultRecipient === "work" ? "work" : "private";
}

export async function sendNote(input: NoteInput): Promise<void> {
  const form = new FormData();
  form.append("body", input.body);
  if (input.subject?.trim()) {
    form.append("subject", input.subject.trim());
  }
  form.append("recipient", input.recipient);
  for (const path of input.attachments ?? []) {
    form.append("attachments", await openAsBlob(path), basename(path));
  }

  const response = await fetch(apiUrl("/api/external/mail/send"), {
    method: "POST",
    headers: authHeaders(),
    body: form,
  });

  if (!response.ok) {
    const detail = (await response.text()).trim();
    throw new Error(detail ? `${response.status}: ${detail}` : `HTTP ${response.status}`);
  }
}
