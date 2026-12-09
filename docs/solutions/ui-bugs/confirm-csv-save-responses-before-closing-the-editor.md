---
title: Confirm CSV save responses before closing the editor
date: 2026-12-09
category: ui-bugs
module: home additional-bookmark CSV editor
problem_type: ui_bug
component: frontend
severity: medium
symptoms:
  - "An HTTP-success response without the expected CSV acknowledgment could discard an unsaved draft"
root_cause: missing_validation
resolution_type: code_fix
tags:
  - "csv"
  - "draft-preservation"
  - "api-contracts"
  - "authentication"
---

# Confirm CSV save responses before closing the editor

## Problem

The shared browser API helper accepts successful non-JSON responses and returns
`null` for them. That is appropriate for some application endpoints, but the CSV
editor must not treat it as proof that its full-document replacement was saved.
Closing the dialog after an unconfirmed response would discard the user's draft.

## Symptoms

A controlled test returns an HTML login page with HTTP `200` after the CSV PUT.
The generic API helper does not throw: the status is successful, and it intentionally
does not parse the HTML as JSON. A CSV consumer relying only on request success
would therefore show success and close despite having no valid acknowledgment.

This is a simulated ingress-response case, not a claim that the deployed VoidAuth
configuration was tested or that a production user lost data.

## Root Cause

HTTP success and the CSV operation's response contract were being conflated.
The CSV endpoint returns JSON containing the submitted `content` after its
synchronous store operation. A login page, missing field, wrong field type, or
different returned contents does not satisfy that contract.

## Solution

Validate the response at the CSV boundary before notifying success or closing:

```js
const saved = await write("/api/bookmark-csv", "PUT", { content });
if (typeof saved?.content !== "string" || saved.content !== content) {
  throw new Error("The server did not confirm the saved CSV.");
}
onSaved();
```

The error path leaves the draft in the mounted form and releases the pending-save
lock. The user can inspect stored data or reauthenticate before deciding to retry.
An empty string is a valid acknowledged replacement, so intentionally clearing the
CSV still works.

## Why the Validation Is Local

Do not change the shared helper to reject every successful non-JSON response.
The mail handler legitimately returns plain text with HTTP `202`, and Notify
accepts that as queue acknowledgment. CSV requires a different, operation-specific
JSON acknowledgment. Keeping the check local preserves the existing mail contract.

## Prevention

The CSV component tests cover unconfirmed JSON responses, successful HTML responses,
draft retention, pending-save locking, and confirmed empty saves. A Chromium flow
also verifies that an HTTP `200` HTML response does not close the dialog or discard
its edited text. The real-backend CSV flow verifies the saved text and confirms
that category bookmarks remain unchanged.

Use operation-specific acknowledgment checks in full-document editors rather than
assuming every endpoint shares the same successful-response shape.

## Related

- [CSV editor](../../../frontend/src/components/BookmarkCSV.jsx)
- [Component regressions](../../../frontend/src/components/BookmarkCSV.test.jsx)
- [Browser flows](../../../frontend/tests/bookmarks.spec.js)
- [Shared API helper](../../../frontend/src/api.js)
- [Mail response contract](../../../backend/internal/httpapi/mail.go)
