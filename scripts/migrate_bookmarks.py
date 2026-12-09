"""Preview or apply a bookmarks-only migration between private local backends."""

import argparse
import http.client
import ipaddress
import json
import math
import os
import tempfile
from datetime import datetime, timezone
from pathlib import Path
from urllib.error import HTTPError, URLError
from urllib.parse import urlsplit
from urllib.request import HTTPRedirectHandler, ProxyHandler, Request, build_opener

MAX_RESPONSE_BYTES = 32 * 1024 * 1024
ASCII_LOWER = str.maketrans("ABCDEFGHIJKLMNOPQRSTUVWXYZ", "abcdefghijklmnopqrstuvwxyz")
BOOKMARK_FIELDS = (
    "id",
    "url",
    "title",
    "category_id",
    "position",
    "hidden",
    "created_at",
)


class MigrationError(Exception):
    pass


def identity(value):
    # Match the backends' SQLite NOCASE indexes, without merging Unicode names
    # such as 'ß' and 'ss' that SQLite deliberately treats as different values.
    return value.strip().translate(ASCII_LOWER)


def endpoint(value):
    if value != value.strip() or any(
        ord(char) <= 32 or ord(char) == 127 for char in value
    ):
        raise MigrationError(
            "Backend URLs must not contain whitespace or control characters."
        )
    try:
        parts = urlsplit(value)
        host = parts.hostname
        port = (
            parts.port
            if parts.port is not None
            else (443 if parts.scheme == "https" else 80)
        )
        local = host == "localhost" or (host and ipaddress.ip_address(host).is_loopback)
    except ValueError:
        raise MigrationError(
            "Backend URLs must use localhost or a loopback IP and a valid port."
        ) from None
    if (
        not local
        or port == 0
        or parts.scheme not in ("http", "https")
        or parts.username is not None
        or parts.password is not None
        or parts.path not in ("", "/")
        or parts.query
        or parts.fragment
        or "?" in value
        or "#" in value
    ):
        raise MigrationError(
            "Use a root loopback backend URL, without credentials, query, or fragment."
        )
    return value.rstrip("/"), port


class NoRedirects(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


class Client:
    def __init__(self, base_url, timeout, writable=False):
        self.base_url = base_url
        self.timeout = timeout
        self.writable = writable
        # Local bookmark exports must not be sent through an environment proxy
        # or followed into an ingress login flow or a different service.
        self.opener = build_opener(ProxyHandler({}), NoRedirects())

    def request(self, path, method="GET", data=None):
        reads = {
            "/api/categories",
            "/api/bookmarks?include_hidden=true",
            "/api/bookmark-csv",
        }
        writes = {
            ("POST", "/api/categories"),
            ("POST", "/api/bookmarks"),
            ("PUT", "/api/bookmark-csv"),
        }
        if (method == "GET" and path not in reads) or (
            method != "GET" and (not self.writable or (method, path) not in writes)
        ):
            raise MigrationError(
                "Refusing a request outside the permitted bookmark operations."
            )
        headers = {"Accept": "application/json", "Cache-Control": "no-store"}
        body = None
        if data is not None:
            body = json.dumps(data, ensure_ascii=False).encode("utf-8")
            headers["Content-Type"] = "application/json"
        req = Request(self.base_url + path, data=body, method=method, headers=headers)
        uncertain = (
            " A write may have been accepted; inspect the journal and rerun a preview before retrying."
            if method != "GET"
            else ""
        )
        try:
            with self.opener.open(req, timeout=self.timeout) as response:
                expected = 201 if method == "POST" else 200
                if response.status != expected:
                    raise MigrationError(
                        f"{method} {path}: unexpected HTTP {response.status}.{uncertain}"
                    )
                if response.headers.get_content_type() != "application/json":
                    raise MigrationError(
                        f"{method} {path}: expected JSON, not an HTML/login page.{uncertain}"
                    )
                raw = response.read(MAX_RESPONSE_BYTES + 1)
                if len(raw) > MAX_RESPONSE_BYTES:
                    raise MigrationError(
                        f"{method} {path}: response exceeds 32 MiB.{uncertain}"
                    )
                return json.loads(raw)
        except HTTPError as error:
            code = error.code
            error.close()
            raise MigrationError(
                f"{method} {path}: HTTP {code}. Check the private backend address; redirects are refused.{uncertain}"
            ) from None
        except (URLError, OSError, http.client.HTTPException, ValueError):
            raise MigrationError(
                f"{method} {path}: connection, timeout, or JSON response error.{uncertain}"
            ) from None


def integer(value, label, minimum=0):
    if type(value) is not int or value < minimum:
        raise MigrationError(f"Invalid {label}; expected an integer >= {minimum}.")
    return value


def valid_bookmark_url(value):
    if not isinstance(value, str):
        raise MigrationError("A bookmark URL is not text.")
    value = value.strip()
    try:
        parts = urlsplit(value)
        if (
            parts.scheme not in ("http", "https")
            or not parts.hostname
            or any(ord(char) <= 32 or ord(char) == 127 for char in value)
        ):
            raise ValueError()
        _ = parts.port  # Validate the port without fetching the saved URL.
    except ValueError:
        raise MigrationError(
            "A bookmark has an invalid absolute HTTP(S) URL; inspect the snapshot."
        ) from None
    return value


def validate_snapshot(data):
    categories, bookmarks = data["categories"], data["bookmarks"]
    if not isinstance(categories, list) or not isinstance(bookmarks, list):
        raise MigrationError("Category and bookmark endpoints must return JSON arrays.")
    category_ids, names = set(), set()
    for category in categories:
        if not isinstance(category, dict):
            raise MigrationError("A category is not a JSON object.")
        cid = integer(category.get("id"), "category ID", 1)
        name = category.get("name")
        if not isinstance(name, str) or not name.strip():
            raise MigrationError(f"Category {cid} has no usable name.")
        if cid in category_ids or identity(name) in names:
            raise MigrationError(
                "Ambiguous duplicate category IDs or names; inspect the snapshot."
            )
        category_ids.add(cid)
        names.add(identity(name))
    bookmark_ids, urls = set(), set()
    for bookmark in bookmarks:
        if not isinstance(bookmark, dict):
            raise MigrationError("A bookmark is not a JSON object.")
        bid = integer(bookmark.get("id"), "bookmark ID", 1)
        url = valid_bookmark_url(bookmark.get("url"))
        if bid in bookmark_ids or identity(url) in urls:
            raise MigrationError(
                "Ambiguous duplicate bookmark IDs or URLs; inspect the snapshot."
            )
        if (
            not isinstance(bookmark.get("title"), str)
            or type(bookmark.get("hidden")) is not bool
        ):
            raise MigrationError(
                f"Bookmark {bid} has an invalid name or missing/invalid hidden flag."
            )
        if "category_id" not in bookmark:
            raise MigrationError(f"Bookmark {bid} has no category field.")
        cid = bookmark["category_id"]
        cid = 0 if cid is None else integer(cid, f"category for bookmark {bid}")
        if cid and cid not in category_ids:
            raise MigrationError(f"Bookmark {bid} refers to missing category {cid}.")
        integer(bookmark.get("position"), f"position for bookmark {bid}")
        bookmark_ids.add(bid)
        urls.add(identity(url))
    if "bookmark_csv" in data and not isinstance(data["bookmark_csv"], str):
        raise MigrationError(
            "The additional bookmark CSV endpoint must return a text content field."
        )


def snapshot(client, include_csv):
    data = {
        "categories": client.request("/api/categories"),
        "bookmarks": client.request("/api/bookmarks?include_hidden=true"),
    }
    if include_csv:
        result = client.request("/api/bookmark-csv")
        if not isinstance(result, dict):
            raise MigrationError("Invalid bookmark CSV response.")
        data["bookmark_csv"] = result.get("content")
    return data


def make_plan(source, target):
    validate_snapshot(source)
    validate_snapshot(target)
    source_categories = {
        category["id"]: category["name"].strip() for category in source["categories"]
    }
    target_categories = {
        category["id"]: category["name"].strip() for category in target["categories"]
    }
    target_names = {identity(name): cid for cid, name in target_categories.items()}
    target_urls = {
        identity(bookmark["url"]): bookmark for bookmark in target["bookmarks"]
    }
    plan = {"categories": [], "bookmarks": [], "csv": {"action": "not_requested"}}
    for cid, name in sorted(source_categories.items()):
        target_id = target_names.get(identity(name))
        plan["categories"].append(
            {
                "source_id": cid,
                "name": name,
                "target_id": target_id,
                "action": "reuse" if target_id is not None else "create",
            }
        )
    for bookmark in sorted(
        source["bookmarks"], key=lambda item: (item["position"], item["id"])
    ):
        cid = bookmark["category_id"] or 0
        url = bookmark["url"].strip()
        title = bookmark["title"].strip() or url
        name = source_categories.get(cid)
        record = {
            "source_id": bookmark["id"],
            "title": title,
            "url": url,
            "source_category_id": cid,
            "category_name": name,
            "hidden": bookmark["hidden"],
            "action": "create",
            "conflict_fields": [],
        }
        existing = target_urls.get(identity(url))
        if existing is not None:
            record.update(action="skip", target_id=existing["id"])
            if existing["title"] != title:
                record["conflict_fields"].append("title")
            existing_category = target_categories.get(existing["category_id"])
            if (identity(existing_category) if existing_category else None) != (
                identity(name) if name else None
            ):
                record["conflict_fields"].append("category")
            if existing["hidden"] != bookmark["hidden"]:
                record["conflict_fields"].append("hidden")
        plan["bookmarks"].append(record)
    if "bookmark_csv" in source:
        content = source["bookmark_csv"]
        previous = target["bookmark_csv"]
        if content and previous and content != previous:
            raise MigrationError(
                "The target already has different Alfred CSV content. Nothing was imported; omit --include-alfred-csv or resolve it manually."
            )
        plan["csv"] = {"action": "copy" if content and not previous else "keep"}
    return plan


class Audit:
    def __init__(self, parent):
        parent.expanduser().mkdir(parents=True, exist_ok=True, mode=0o700)
        stamp = datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%SZ-")
        self.directory = Path(
            tempfile.mkdtemp(prefix=stamp, dir=str(parent.expanduser()))
        )

    def write(self, name, data):
        path = self.directory / name
        with open(
            path,
            "x",
            encoding="utf-8",
            opener=lambda file, flags: os.open(file, flags, 0o600),
        ) as stream:
            json.dump(data, stream, indent=2, ensure_ascii=False)
            stream.write("\n")
            stream.flush()
            os.fsync(stream.fileno())

    def event(self, event, **data):
        with open(
            self.directory / "journal.jsonl",
            "a",
            encoding="utf-8",
            opener=lambda file, flags: os.open(file, flags, 0o600),
        ) as stream:
            json.dump({"event": event, **data}, stream, ensure_ascii=False)
            stream.write("\n")
            stream.flush()
            os.fsync(stream.fileno())


def verify(before, after, created):
    validate_snapshot(after)
    categories = {item["id"]: item for item in after["categories"]}
    bookmarks = {item["id"]: item for item in after["bookmarks"]}
    for category in before["categories"]:
        if categories.get(category["id"]) != category:
            raise MigrationError(
                "An existing target category changed during migration; inspect the snapshots."
            )
    for bookmark in before["bookmarks"]:
        current = bookmarks.get(bookmark["id"], {})
        if any(current.get(field) != bookmark.get(field) for field in BOOKMARK_FIELDS):
            raise MigrationError(
                "An existing target bookmark changed during migration; inspect the snapshots."
            )
    for item in created["categories"]:
        if categories.get(item["target_id"], {}).get("name") != item["name"]:
            raise MigrationError("An imported category failed verification.")
    positions = []
    for item in created["bookmarks"]:
        current = bookmarks.get(item["target_id"], {})
        if any(current.get(field) != value for field, value in item["payload"].items()):
            raise MigrationError("An imported bookmark failed verification.")
        positions.append((current["position"], current["id"]))
    if positions != sorted(positions):
        raise MigrationError("Imported bookmark order failed verification.")
    if "bookmark_csv" in before:
        expected = created.get("csv_content", before["bookmark_csv"])
        if after["bookmark_csv"] != expected:
            raise MigrationError("Alfred CSV verification failed.")


def apply_plan(
    source, target, original_source, before, plan, include_csv, audit, created
):
    # This is a stale-plan check, not a transaction or a lock. Operators must
    # pause bookmark edits and other importers until verification completes.
    if (
        snapshot(source, include_csv) != original_source
        or snapshot(target, include_csv) != before
    ):
        raise MigrationError(
            "Bookmark data changed while preparing the import. Rerun a preview with bookmark edits paused."
        )
    category_map = {0: 0}
    for item in plan["categories"]:
        if item["action"] == "reuse":
            category_map[item["source_id"]] = item["target_id"]
            continue
        audit.event("category_attempt", source_id=item["source_id"], name=item["name"])
        response = target.request("/api/categories", "POST", {"name": item["name"]})
        if not isinstance(response, dict):
            raise MigrationError(
                "Unexpected category creation response; inspect the journal before retrying."
            )
        target_id = integer(response.get("id"), "created category ID", 1)
        result = {
            "source_id": item["source_id"],
            "target_id": target_id,
            "name": item["name"],
        }
        created["categories"].append(result)
        audit.event("category_created", **result)
        if response.get("name") != item["name"]:
            raise MigrationError("Created category name differs from the request.")
        category_map[item["source_id"]] = target_id
    for item in plan["bookmarks"]:
        if item["action"] != "create":
            continue
        payload = {
            "title": item["title"],
            "url": item["url"],
            "category_id": category_map[item["source_category_id"]],
            "hidden": item["hidden"],
        }
        audit.event("bookmark_attempt", source_id=item["source_id"], payload=payload)
        response = target.request("/api/bookmarks", "POST", payload)
        if not isinstance(response, dict):
            raise MigrationError(
                "Unexpected bookmark creation response; inspect the journal before retrying."
            )
        target_id = integer(response.get("id"), "created bookmark ID", 1)
        result = {
            "source_id": item["source_id"],
            "target_id": target_id,
            "payload": payload,
        }
        created["bookmarks"].append(result)
        audit.event("bookmark_created", **result)
        if any(response.get(field) != value for field, value in payload.items()):
            raise MigrationError(
                "Created bookmark differs from the request (including its hidden flag); stop and inspect the journal."
            )
    if plan["csv"]["action"] == "copy":
        if target.request("/api/bookmark-csv") != {"content": before["bookmark_csv"]}:
            raise MigrationError("Target Alfred CSV changed; refusing to overwrite it.")
        audit.event("csv_attempt")
        target.request(
            "/api/bookmark-csv", "PUT", {"content": original_source["bookmark_csv"]}
        )
        created["csv_content"] = original_source["bookmark_csv"]
        audit.event("csv_copied")
    after = snapshot(target, include_csv)
    audit.write("target-after.json", after)
    verify(before, after, created)


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source-url", default="http://localhost:7001")
    parser.add_argument("--target-url", default="http://localhost:7008")
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument(
        "--apply",
        action="store_true",
        help="Create missing categories/bookmarks in the target; default is preview only.",
    )
    mode.add_argument(
        "--dry-run", action="store_true", help="Explicit preview mode (the default)."
    )
    parser.add_argument(
        "--include-alfred-csv",
        action="store_true",
        help="Also copy the separate Alfred CSV, only if the target CSV is empty.",
    )
    parser.add_argument(
        "--output-dir",
        type=Path,
        default=Path.home() / ".local/state/home/bookmark-migrations",
        help="Parent directory for private per-run snapshots, plan, journal, and report.",
    )
    parser.add_argument(
        "--timeout", type=float, default=15, help="Timeout per HTTP request in seconds."
    )
    args = parser.parse_args(argv)
    audit = None
    created = {"categories": [], "bookmarks": []}
    try:
        source_url, source_port = endpoint(args.source_url)
        target_url, target_port = endpoint(args.target_url)
        if source_port == target_port:
            raise MigrationError("Source and target must use different local ports.")
        if not math.isfinite(args.timeout) or args.timeout <= 0:
            raise MigrationError("Timeout must be finite and positive.")
        source = Client(source_url, args.timeout)
        target = Client(target_url, args.timeout, writable=args.apply)
        print(f"Source (read-only): {source_url}")
        print(
            f"Target ({'writes enabled' if args.apply else 'preview only'}): {target_url}"
        )
        audit = Audit(args.output_dir)
        print(f"Private migration files: {audit.directory}")
        original_source = snapshot(source, args.include_alfred_csv)
        audit.write("source.json", original_source)
        before = snapshot(target, args.include_alfred_csv)
        audit.write("target-before.json", before)
        plan = make_plan(original_source, before)
        audit.write("plan.json", plan)
        additions = sum(item["action"] == "create" for item in plan["bookmarks"])
        skipped = len(plan["bookmarks"]) - additions
        conflicts = [item for item in plan["bookmarks"] if item["conflict_fields"]]
        new_categories = sum(item["action"] == "create" for item in plan["categories"])
        print(
            f"Source: {len(original_source['categories'])} categories, {len(original_source['bookmarks'])} bookmarks (including hidden)."
        )
        print(
            f"Plan: create {new_categories} categories and {additions} bookmarks; keep {skipped} existing URLs unchanged."
        )
        print(
            "Tags are discarded. Blank names use their URL. IDs and creation timestamps are generated by home."
        )
        if conflicts:
            print(
                f"WARNING: {len(conflicts)} existing URLs have different names, categories, or hidden flags; they will NOT be overwritten. See plan.json."
            )
        print(f"Additional Alfred CSV: {plan['csv']['action']}.")
        if args.apply:
            apply_plan(
                source,
                target,
                original_source,
                before,
                plan,
                args.include_alfred_csv,
                audit,
                created,
            )
            status = "complete_with_conflicts" if conflicts else "complete"
            print(
                f"Verified: {len(created['bookmarks'])} imported bookmarks. Existing target bookmarks were not changed."
            )
        else:
            status = "preview"
            print(
                "PREVIEW ONLY: no HTTP writes made. Back up the databases, pause bookmark edits, review plan.json, then rerun with --apply."
            )
        audit.write(
            "report.json",
            {
                "status": status,
                "source_url": source_url,
                "target_url": target_url,
                "created": created,
                "skipped_urls": skipped,
                "conflicts": len(conflicts),
            },
        )
        return 2 if conflicts else 0
    except (MigrationError, OSError) as error:
        print(f"STOPPED: {error}")
        if audit is not None:
            try:
                audit.write(
                    "report.json",
                    {"status": "failed", "error": str(error), "created": created},
                )
            except OSError:
                print(
                    "Could not save the final report; retain the snapshots and journal."
                )
        print(
            "No automatic rollback or write retries were attempted. Inspect the run directory before retrying after any partial import."
        )
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
