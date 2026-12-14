import { useState } from "react";
import { Save } from "lucide-react";
import { useResource, write } from "../api";
import { Button, ErrorMessage, Loading, Modal } from "./UI";

function CSVForm({ initialContent, saving, setSaving, onClose, onSaved }) {
  const [content, setContent] = useState(initialContent);
  const [error, setError] = useState("");

  async function submit(event) {
    event.preventDefault();
    if (saving) return;
    setSaving(true);
    setError("");
    try {
      const saved = await write("/api/bookmark-csv", "PUT", { content });
      if (typeof saved?.content !== "string" || saved.content !== content) {
        throw new Error(
          "The server did not confirm the saved CSV. Your draft is retained; check the stored contents before retrying.",
        );
      }
      onSaved();
    } catch (error) {
      setError(error.message);
    } finally {
      setSaving(false);
    }
  }

  return (
    <form onSubmit={submit}>
      <fieldset disabled={saving}>
        <label>
          CSV contents
          <textarea
            className="csv-editor"
            value={content}
            onChange={(event) => setContent(event.target.value)}
            rows={16}
            wrap="off"
            spellCheck={false}
            autoCapitalize="off"
            autoCorrect="off"
            aria-describedby="csv-help"
            autoFocus
          />
        </label>
        <p id="csv-help" className="fine-print">
          One {`"Name","https://example.com"`} row per link. Saving replaces the
          full contents; saving an empty editor clears the CSV. Malformed
          rows are skipped; the rows after them still load.
        </p>
        <ErrorMessage>{error}</ErrorMessage>
        <div className="form-actions">
          <Button type="button" className="quiet" onClick={onClose}>
            Cancel
          </Button>
          <Button className="primary" icon={Save} busy={saving}>
            {saving ? "Saving…" : "Save CSV"}
          </Button>
        </div>
      </fieldset>
    </form>
  );
}

export default function BookmarkCSV({ onClose, notify }) {
  const csv = useResource("/api/bookmark-csv", null);
  const [saving, setSaving] = useState(false);
  const loaded = typeof csv.data?.content === "string";

  return (
    <Modal
      title="Edit CSV"
      className="csv-modal"
      onClose={onClose}
      busy={saving}
    >
      <p className="muted">
        Additional bookmarks for Alfred and Raycast only. Your category bookmarks are not
        changed.
      </p>
      {csv.loading ? (
        <Loading>Loading CSV…</Loading>
      ) : csv.error || !loaded ? (
        <>
          <ErrorMessage>
            {csv.error ||
              "The CSV response was invalid. Reload before editing."}
          </ErrorMessage>
          <Button className="secondary" onClick={csv.refresh}>
            Retry loading CSV
          </Button>
        </>
      ) : (
        <CSVForm
          initialContent={csv.data.content}
          saving={saving}
          setSaving={setSaving}
          onClose={onClose}
          onSaved={() => {
            notify("CSV saved.");
            onClose();
          }}
        />
      )}
    </Modal>
  );
}
