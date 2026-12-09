import { useRef, useState } from "react";
import { ArrowDownToLine, File, Files, Image, Upload, X } from "lucide-react";
import { api, dateTime, fileSize, useResource } from "../api";
import {
  Button,
  Empty,
  ErrorMessage,
  Loading,
  Refresh,
  SectionHeader,
} from "./UI";

export default function Storage({ notify }) {
  const files = useResource("/api/storage/files", []);
  const history = useResource("/api/storage/downloads", {
    limit: 1000,
    downloads: [],
  });
  const [selected, setSelected] = useState([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [results, setResults] = useState([]);
  const picker = useRef();
  function add(incoming) {
    if (busy) return;
    const combined = [...selected];
    for (const file of incoming)
      if (
        !combined.some(
          (other) =>
            other.name === file.name &&
            other.size === file.size &&
            other.lastModified === file.lastModified,
        )
      )
        combined.push(file);
    if (combined.length > 20) {
      setError("Choose up to 20 files per upload.");
      return;
    }
    setSelected(combined);
    setError("");
  }
  async function upload() {
    if (busy || !selected.length) return;
    setBusy(true);
    setError("");
    setResults([]);
    const data = new FormData();
    selected.forEach((file) => data.append("files", file));
    try {
      const response = await api("/api/storage/uploads", {
        method: "POST",
        body: data,
      });
      const failed = response.results.filter(
        (result) => result.status !== "uploaded",
      );
      setResults(failed);
      setSelected(
        selected.filter((file) =>
          failed.some((result) => result.filename === file.name),
        ),
      );
      if (response.uploaded)
        notify(
          `${response.uploaded} file${response.uploaded === 1 ? "" : "s"} uploaded.`,
        );
      await files.refresh();
    } catch (error) {
      setError(error.message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <SectionHeader
        eyebrow="A HANDY PLACE TO PUT THINGS"
        title="Files, within reach."
        description="Upload, share, and pick up where you left off."
      >
        <Refresh loading={files.loading} onClick={files.refresh} />
      </SectionHeader>
      <section className="upload-panel panel">
        <div
          className="drop-zone storage-drop"
          onDragOver={(event) => {
            if (Array.from(event.dataTransfer.types).includes("Files"))
              event.preventDefault();
          }}
          onDrop={(event) => {
            event.preventDefault();
            add(Array.from(event.dataTransfer.files));
          }}
        >
          <span className="empty-icon">
            <Upload size={24} />
          </span>
          <div>
            <h2>A soft landing for your files</h2>
            <p>Drag files here, or choose them from your device.</p>
          </div>
          <Button
            icon={Upload}
            className="secondary"
            disabled={busy}
            onClick={() => picker.current.click()}
          >
            Choose files
          </Button>
          <input
            className="sr-only"
            ref={picker}
            type="file"
            multiple
            aria-label="Choose storage files"
            disabled={busy}
            onChange={(event) => {
              add(Array.from(event.target.files));
              event.target.value = "";
            }}
          />
        </div>
        {!!selected.length && (
          <>
            <ul className="attachment-list">
              {selected.map((file, index) => (
                <li key={`${file.name}-${index}`}>
                  <File size={15} />
                  <span>
                    {file.name}
                    <small>{fileSize(file.size)}</small>
                  </span>
                  <button
                    className="icon-button"
                    disabled={busy}
                    aria-label={`Remove upload ${file.name}`}
                    onClick={() =>
                      setSelected(
                        selected.filter((_, position) => position !== index),
                      )
                    }
                  >
                    <X size={16} />
                  </button>
                </li>
              ))}
            </ul>
            <div className="form-actions">
              <Button
                className="primary"
                onClick={upload}
                disabled={busy}
                busy={busy}
              >
                Upload {selected.length} file{selected.length === 1 ? "" : "s"}
              </Button>
            </div>
          </>
        )}
        <ErrorMessage>{error}</ErrorMessage>
        {!!results.length && (
          <div className="error-message" role="alert">
            <strong>Some files weren’t uploaded.</strong>
            <ul>
              {results.map((result, index) => (
                <li key={index}>
                  {result.filename}: {result.error}
                </li>
              ))}
            </ul>
            <p>Only failed files remain selected for retry.</p>
          </div>
        )}
      </section>
      <div className="collection-toolbar">
        <h2>
          Stored files <span className="count">{files.data.length}</span>
        </h2>
        <span className="muted">Ready when you are</span>
      </div>
      <ErrorMessage>{files.error}</ErrorMessage>
      {files.loading && !files.data.length ? (
        <Loading />
      ) : !files.data.length && !files.error ? (
        <Empty icon={Files} title="Room for something useful">
          Your uploaded files will appear here, ready to download or share.
        </Empty>
      ) : (
        <div className="file-grid">
          {files.data.map((file) => {
            const url = `/api/storage/files/${encodeURIComponent(file.filename)}`;
            const image =
              file.content_type?.startsWith("image/") ||
              /\.(png|jpe?g|gif|webp|avif)$/i.test(file.filename);
            return (
              <a className="file-card" href={url} key={file.filename}>
                <div className={`file-preview ${image ? "image-preview" : ""}`}>
                  {image ? (
                    <img src={url} alt="" loading="lazy" />
                  ) : (
                    <File size={35} strokeWidth={1.2} />
                  )}
                  <span className="download-icon">
                    <ArrowDownToLine size={17} />
                  </span>
                </div>
                <div className="file-details">
                  <strong>{file.filename}</strong>
                  <span>
                    {fileSize(file.size)}
                    <span aria-hidden="true"> · </span>
                    {dateTime(file.uploaded_at)}
                  </span>
                </div>
              </a>
            );
          })}
        </div>
      )}
      <section className="panel history-panel">
        <div className="panel-heading">
          <div>
            <h2>Recent downloads</h2>
            <p className="muted">
              Recorded file responses, newest first. Times are local to your
              browser.
            </p>
          </div>
          <Refresh loading={history.loading} onClick={history.refresh}>
            Refresh downloads
          </Refresh>
        </div>
        <ErrorMessage>
          {history.error
            ? `${history.error} Previously loaded entries may be out of date.`
            : ""}
        </ErrorMessage>
        <p className="muted" role="status">
          {history.loading
            ? "Refreshing download history…"
            : `Keeping up to ${history.data.limit} records. History is retained in the database.`}
        </p>
        {!history.data.downloads.length ? (
          <p className="category-empty">No downloads recorded yet.</p>
        ) : (
          <div className="table-scroll">
            <table>
              <caption className="sr-only">
                Recent file download responses
              </caption>
              <thead>
                <tr>
                  <th>File</th>
                  <th>Client IP</th>
                  <th>When</th>
                  <th>User agent</th>
                </tr>
              </thead>
              <tbody>
                {history.data.downloads.map((download, index) => (
                  <tr key={index}>
                    <td>{download.filename}</td>
                    <td>{download.client_ip || "Unavailable"}</td>
                    <td>{dateTime(download.timestamp)}</td>
                    <td>{download.user_agent || "Not provided"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        <p className="fine-print">
          Previews, range requests, and cache revalidations count separately. A
          recorded response is not proof of a complete download.
        </p>
      </section>
    </>
  );
}
