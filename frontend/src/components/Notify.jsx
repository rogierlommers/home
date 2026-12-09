import { useRef, useState } from "react";
import { ArrowUpRight, Mail, Paperclip, Send, X } from "lucide-react";
import { api, fileSize } from "../api";
import { Button, ErrorMessage, SectionHeader } from "./UI";

export const MAX_ATTACHMENT = 10 * 1024 * 1024;
export function mergeAttachments(existing, incoming) {
  const files = [...existing],
    rejected = [];
  for (const file of incoming) {
    if (file.size > MAX_ATTACHMENT) {
      rejected.push(file.name);
      continue;
    }
    if (
      !files.some(
        (other) =>
          other.name === file.name &&
          other.size === file.size &&
          other.lastModified === file.lastModified,
      )
    )
      files.push(file);
  }
  return { files, rejected };
}

export default function Notify({ notify }) {
  const [recipient, setRecipient] = useState("private");
  const [body, setBody] = useState("");
  const [files, setFiles] = useState([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [dragging, setDragging] = useState(false);
  const picker = useRef();
  function add(incoming) {
    if (busy) return;
    const next = mergeAttachments(files, incoming);
    setFiles(next.files);
    setError(
      next.rejected.length
        ? `Not added (over 10 MiB): ${next.rejected.join(", ")}`
        : "",
    );
  }
  async function submit(event) {
    event.preventDefault();
    if (busy || !body.trim()) return;
    setBusy(true);
    setError("");
    const data = new FormData();
    data.append("body", body);
    data.append("recipient", recipient);
    files.forEach((file) => data.append("attachments", file));
    try {
      await api("/api/mail/send", { method: "POST", body: data });
      setBody("");
      setFiles([]);
      setRecipient("private");
      notify("Email queued. It’s on its way.");
    } catch (error) {
      setError(error.message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <SectionHeader
        eyebrow="OFF YOUR MIND, INTO YOUR INBOX"
        title="A note for later."
        description="Send yourself a thought, a reminder, or something worth keeping."
      />
      <div className="two-panel">
        <section className="panel">
          <div className="panel-title">
            <span className="mini-icon">
              <Send size={19} />
            </span>
            <div>
              <h2>Send a note</h2>
              <p className="muted">A small favor for your future self.</p>
            </div>
          </div>
          <form onSubmit={submit}>
            <fieldset disabled={busy}>
              <legend className="sr-only">Email note</legend>
              <div className="field-label" id="recipient-label">
                DELIVER TO
              </div>
              <div
                className="recipient-options"
                role="radiogroup"
                aria-labelledby="recipient-label"
              >
                {["private", "work"].map((value) => (
                  <label
                    key={value}
                    className={recipient === value ? "selected" : ""}
                  >
                    <input
                      type="radio"
                      name="recipient"
                      value={value}
                      checked={recipient === value}
                      onChange={() => setRecipient(value)}
                    />
                    <Mail size={16} />
                    {value === "private" ? "Private email" : "Work email"}
                  </label>
                ))}
              </div>
              <label>
                Your message
                <textarea
                  required
                  rows={8}
                  value={body}
                  onChange={(event) => setBody(event.target.value)}
                  placeholder="What would you like to remember?"
                />
              </label>
              <div
                className={`drop-zone ${dragging ? "is-dragging" : ""}`}
                onDragOver={(event) => {
                  if (Array.from(event.dataTransfer.types).includes("Files")) {
                    event.preventDefault();
                    if (!busy) setDragging(true);
                  }
                }}
                onDragLeave={(event) => {
                  if (!event.currentTarget.contains(event.relatedTarget))
                    setDragging(false);
                }}
                onDrop={(event) => {
                  event.preventDefault();
                  setDragging(false);
                  add(Array.from(event.dataTransfer.files));
                }}
              >
                <Paperclip size={21} />
                <div>
                  <strong>Drop a little extra here</strong>
                  <p>
                    or{" "}
                    <button
                      type="button"
                      className="text-button"
                      onClick={() => picker.current.click()}
                    >
                      choose attachments
                    </button>{" "}
                    · up to 10 MiB each
                  </p>
                </div>
                <input
                  ref={picker}
                  className="sr-only"
                  type="file"
                  aria-label="Choose attachments"
                  multiple
                  onChange={(event) => {
                    add(Array.from(event.target.files));
                    event.target.value = "";
                  }}
                />
              </div>
              {!!files.length && (
                <ul className="attachment-list">
                  {files.map((file, index) => (
                    <li key={`${file.name}-${file.lastModified}-${file.size}`}>
                      <Paperclip size={14} />
                      <span>
                        {file.name}
                        <small>{fileSize(file.size)}</small>
                      </span>
                      <button
                        type="button"
                        className="icon-button"
                        aria-label={`Remove ${file.name}`}
                        onClick={() =>
                          setFiles(
                            files.filter((_, position) => position !== index),
                          )
                        }
                      >
                        <X size={15} />
                      </button>
                    </li>
                  ))}
                </ul>
              )}
              <p className="muted" role="status">
                {files.length
                  ? `${files.length} attachment${files.length === 1 ? "" : "s"} ready`
                  : "No attachments selected."}
              </p>
              <ErrorMessage>{error}</ErrorMessage>
              <div className="form-actions">
                <Button
                  className="primary"
                  icon={ArrowUpRight}
                  disabled={busy || !body.trim()}
                  busy={busy}
                >
                  {busy ? "Sending…" : "Send to my inbox"}
                </Button>
              </div>
            </fieldset>
          </form>
        </section>
        <aside className="aside-note">
          <span className="eyebrow">A MOMENT OF CLARITY</span>
          <h2>
            Capture it.
            <br />
            Carry on.
          </h2>
          <p>
            The first line becomes your email’s subject. Your message stays
            exactly as you wrote it.
          </p>
          <div className="aside-rule" />
          <p>
            Pick your private or work inbox. Your destination addresses are
            configured securely on the server.
          </p>
          <small>
            Queued doesn’t mean delivered yet. If sending fails here, your draft
            and attachments stay put.
          </small>
        </aside>
      </div>
    </>
  );
}
