---
title: Delete categories without rewriting bookmarks
date: 2026-12-09
category: architecture-patterns
module: home category deletion
problem_type: architecture_pattern
component: database
severity: medium
applies_when:
  - "Removing a bookmark category while retaining all of its visible and hidden bookmarks"
tags:
  - "categories"
  - "transactions"
  - "sqlite"
  - "data-integrity"
---

# Delete categories without rewriting bookmarks

## Context

home stores a nullable bookmark category foreign key with `ON DELETE RESTRICT`.
The browser's normal category lists filter hidden bookmarks, while the bookmark
edit API requires a full name/URL/category payload and accepts a hidden flag.
Neither a visible-list loop nor a plain category DELETE expresses the requested
operation: remove the category, but retain every bookmark unchanged except for
its category assignment.

## Guidance

Keep the operation in the repository, using one transaction:

```sql
UPDATE bookmarks SET category_id = NULL WHERE category_id = ?;
DELETE FROM categories WHERE id = ?;
```

Commit only when both statements succeed and the category existed. Any failure
rolls back both steps. The SQL update intentionally has no hidden-status filter
and changes only `category_id`. The existing scan maps SQL NULL to the API's
Uncategorized value `0`; the browser groups those records into its synthetic
Uncategorized column.

The in-memory store performs the equivalent operation under its write lock.
The public service validates positive IDs and maps missing categories to the
handler's `404`; the normal ingress-protected DELETE endpoint returns an empty
`204` on success. The synthetic `0` column is not a deletable database category.

## Why This Matters

A frontend loop over visible links would omit hidden records. A loop issuing full
bookmark edits would also carry stale names, URLs, and hidden flags, potentially
rewriting unrelated fields. Separate unassignment and deletion requests would
leave a partially changed category if the second operation failed.

Changing the foreign key to cascade deletion would lose bookmark data. Changing
the schema to `ON DELETE SET NULL` could express a similar policy, but would add
a migration to a feature that the existing nullable schema can already support.
The explicit repository transaction keeps the current schema and restrict rule.

## When to Apply

Use this pattern when deleting an organizing entity must preserve its children
and only remove their association. Base the operation on database relationships,
not on a filtered GUI list or a displayed count. Keep UI confirmation separate
from the server's authoritative reassignment of all current records.

## Verification

Repository tests compare every bookmark field before/after deletion, including
hidden records, ordering, and timestamps, for both SQLite and memory stores.
SQLite triggers force failures in each statement to confirm rollback. Tests also
verify unrelated categories, CSV data, and reading-list entries remain intact.
HTTP tests cover invalid/missing IDs and ensure no external-token delete route is
exposed. Browser flows cover confirmation, cancellation, reassignment, hidden
links, empty categories, and error handling against a disposable backend.

## Related

- [SQLite operation](../../../backend/internal/repository/sqlite.go)
- [Preservation and rollback tests](../../../backend/internal/repository/delete_category_test.go)
- [Category browser flows](../../../frontend/tests/delete-category.spec.js)
- [API contract](../../api.md#bookmarks-and-categories)
