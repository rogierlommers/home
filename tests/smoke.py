"""Exercise only a disposable loopback home instance; this writes test data."""

import json
import re
import sys
import uuid
from urllib.error import HTTPError
from urllib.parse import urlparse
from urllib.request import Request, urlopen

base = sys.argv[1] if len(sys.argv) == 2 else "http://127.0.0.1:3302"
if urlparse(base).hostname not in {"localhost", "127.0.0.1", "::1"}:
    raise SystemExit("Use a disposable loopback-only test instance")


def request(path, status=200, method="GET", data=None, headers=None):
    if isinstance(data, dict):
        data = json.dumps(data).encode()
        headers = {"Content-Type": "application/json", **(headers or {})}
    req = Request(base + path, data=data, method=method, headers=headers or {})
    try:
        response = urlopen(req, timeout=15)
    except HTTPError as error:
        response = error
    with response:
        body = response.read()
        assert response.status == status, (method, path, response.status, body)
        return body, response.headers


def api(path, **kwargs):
    body, _ = request(path, **kwargs)
    return json.loads(body)


assert api("/api/health") == {"status": "ok"}
html, headers = request("/")
assert b"<title>home</title>" in html
assert headers["Cache-Control"] == "no-cache"
assets = re.findall(rb'(?:src|href)="(/assets/[^\"]+)"', html)
assert len(assets) >= 2
for path in assets:
    body, headers = request(path.decode())
    assert body and "immutable" in headers["Cache-Control"]
request("/api/unknown", status=404)
request("/assets/", status=404)
request("/docs/index.html")
spec, _ = request("/openapi.yaml")
assert b"title: home API" in spec
request("/api/external/bookmarks", status=503)
request("/api/incident-manager", status=503)

suffix = uuid.uuid4().hex
category = api("/api/categories", method="POST", status=201, data={"name": "Personal " + suffix})
bookmark = api("/api/bookmarks", method="POST", status=201, data={"title": "Useful " + suffix, "url": "https://example.org/" + suffix})
assert bookmark["category_id"] == 0 and "tag" not in bookmark and "tags" not in bookmark
bookmark.update(category_id=category["id"], hidden=True)
api(f'/api/bookmarks/{bookmark["id"]}', method="PATCH", data=bookmark)
assert not any(item["id"] == bookmark["id"] for item in api("/api/bookmarks"))
assert any(item.get("id") == bookmark["id"] and item["title"] == bookmark["title"] for item in api("/api/bookmarks/alfred?include_hidden=true")["items"])
assert not any(item.get("id") == bookmark["id"] for item in api("/api/bookmarks/alfred")["items"])

boundary = "home-smoke-boundary"
filename = f"smoke-{suffix}.txt"
payload = (
    f"--{boundary}\r\n"
    f'Content-Disposition: form-data; name="file"; filename="{filename}"\r\n'
    "Content-Type: text/plain\r\n\r\n"
    "a small file\r\n"
    f"--{boundary}--\r\n"
).encode()
uploaded = api("/api/storage/upload", method="POST", status=201, data=payload, headers={"Content-Type": f"multipart/form-data; boundary={boundary}"})
body, _ = request("/api/storage/files/" + uploaded["filename"])
assert body == b"a small file"
assert any(item["filename"] == filename for item in api("/api/storage/downloads")["downloads"])
api("/api/reading-list/items", method="POST", status=201, data={"url": "https://example.net/" + suffix, "title": "Reading " + suffix})
rss, _ = request("/api/reading-list/rss")
assert b"<title>home reading list</title>" in rss
assert ("Reading " + suffix).encode() in rss
_, headers = request("/api/reading-list/bookmarklet-input?url=https%3A%2F%2Fexample.com")
assert "__Host-home_reading_list_csrf=" in headers["Set-Cookie"]
request("/api/reading-list/bookmarklet-input", status=403, method="POST", data=b"url=https%3A%2F%2Fexample.com", headers={"Content-Type": "application/x-www-form-urlencoded"})
print("PASS: embedded bundle, API boundaries, optional category, hidden/Alfred, uploads/history, RSS, bookmarklet CSRF")
