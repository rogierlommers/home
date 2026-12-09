---
title: Distinguish bookmarklet review from save confirmation
date: 2026-12-09
module: home reading-list bookmarklet
problem_type: ui_bug
component: frontend
severity: low
symptoms:
  - "The neutral review card did not make the unsaved state obvious enough"
root_cause: missing_validation
resolution_type: code_fix
tags:
  - "bookmarklet"
  - "save-confirmation"
  - "accessibility"
---

# Distinguish bookmarklet review from save confirmation

## Problem and reasoning

The bookmarklet first opens a review form, not a saved-item receipt. The user
requested red for this unsaved state and green after saving because the neutral
card made the difference too easy to miss. Red here deliberately means “not yet
saved,” not a failed request; keep that distinction explicit in the text rather
than presenting the initial review as an error alert.

## Solution

The pending change gives the review card a red surface and a separate bold
“Nothing has been saved yet” message. The successful confirmation gets a green
surface and retains “Saved to your reading list.” Both palettes cover dark mode.
Color supplements the wording; it does not replace it.

## Prevention and validation

Preserve the two-step flow when changing this presentation. In
`backend/internal/httpapi/bookmarklet_test.go`,
`TestBookmarkletRequiresExplicitCSRFProtectedSave` checks that opening/revisiting
the form creates no items and a valid explicit POST creates one. The form helper
and success assertions also cover both state palettes. These tests passed in the
Docker backend test image, as did Go vet and the full Go suite.

For future visual changes, distinguish an unsaved review from an actual failure;
never show the green confirmation merely because the form opened or was submitted.
