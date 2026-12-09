---
title: Reorder filtered bookmarks without shifting unrelated slots
date: 2026-12-09
category: architecture-patterns
module: home bookmark drag and drop
problem_type: architecture_pattern
component: frontend
severity: medium
applies_when:
  - "A sortable category list is a filtered view of the globally ordered bookmark API"
tags:
  - "drag-and-drop"
  - "bookmarks"
  - "ordering"
  - "hidden-records"
---

# Reorder filtered bookmarks without shifting unrelated slots

## Context

The browser displays separate category lists and normally hides hidden links.
The reorder API, however, accepts a single complete permutation of every bookmark
ID, including hidden links and links in other categories. It assigns numeric
positions in one database transaction.

A direct move in the complete array would shift unrelated categories and hidden
links between the source and destination. Sending only the displayed category's
IDs would instead fail the API's completeness check. Neither matches a local
drag within one category.

## Guidance

Move the selected ID in the displayed category's ordered ID list, then replace
only that list's slots in the complete order. Leave every other slot unchanged.
Validate that source and destination both exist, are displayed, and belong to the
same category. A canceled, unchanged, or cross-category move produces no request.

For example, suppose the full order is:

```text
1: category A, visible
2: category B
3: category A, hidden
4: category A, visible
5: category A, visible
6: Uncategorized
```

Moving visible item `1` after `5` produces `[4, 2, 3, 5, 1, 6]`, not a global
array move. Category B's item and the hidden item remain in their existing slots.
With Show hidden enabled, the hidden item joins the sortable category list and
can move within that category too.

## Why This Matters

The GUI's filter is presentation, not the persistence model. Construct the
payload from canonical API data, retaining all IDs exactly once, and do not send
bookmark-edit requests that could rewrite names, URLs, categories, or hidden flags.
The backend may renumber positions densely, so unchanged slots do not promise
that old numeric positions with gaps remain equal.

The UI previews a drop immediately, then saves the complete permutation and
refreshes canonical data. Rejected or unconfirmed saves clear the preview and
reload server state. Other mutation/refresh controls are disabled during the
gesture or pending save so they cannot change list membership underneath it.

Each category has its own sortable context. Pointer collision detection requires
the pointer to be inside a row; keyboard sorting uses center-based collision
detection. Thus a pointer dropped outside the category cancels rather than
selecting an unrelated or merely nearest row. Grip handles keep link clicks and
normal touch scrolling separate from drag activation.

## When to Apply

Use this slot-preserving approach when a filtered sortable UI shares a complete
ordering contract with records that are not currently visible. Keep the
operation scoped to the intended group and preserve hidden-state semantics.

## Verification

Pure helper tests check interleaved categories, hidden records, missing IDs,
unchanged/cross-category moves, and Uncategorized. Browser flows verify pointer,
keyboard, touch, cancellation, failure reconciliation, full payloads, and reload
persistence against a disposable Go backend. Drag-test gestures must center the
category and wait for activation/rendering before release; static off-screen
coordinates can otherwise cause a canceled synthetic drop rather than test the
intended operation.

## Related

- [Slot-preserving helper](../../../frontend/src/components/bookmark-order.js)
- [Helper regressions](../../../frontend/src/components/bookmark-order.test.js)
- [Gesture flows](../../../frontend/tests/bookmark-drag.spec.js)
- [API ordering contract](../../api.md#bookmarks-and-categories)
