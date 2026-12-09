---
title: Measure secondary text on pale dashboard surfaces
date: 2026-12-09
category: ui-bugs
module: home dashboard theme
problem_type: ui_bug
component: frontend
severity: medium
symptoms:
  - "Small labels and secondary copy looked coherent but failed contrast checks"
  - "An accessibility score of 96 still contained many low-contrast text elements"
root_cause: missing_validation
resolution_type: code_fix
tags:
  - "accessibility"
  - "contrast"
  - "design-tokens"
---

# Measure secondary text on pale dashboard surfaces

## Problem

The initial sage-colored dashboard looked consistent in screenshots, but small
secondary text blended into its pale surfaces. A visual check did not establish
readability, and a high aggregate accessibility score obscured the breadth of
the problem.

## Symptoms

The initial browser Lighthouse accessibility score was 96. Its contrast audit
flagged navigation labels, descriptive copy, counts, metadata, and the footer.
Examples measured on the rendered page included:

- Sidebar caption: 2.77:1 against the sidebar surface.
- Inactive navigation labels: 3.65:1.
- Welcome-card secondary copy: 2.68:1.

These were small text, for which the audit expected 4.5:1. Even a seemingly
reasonable reading-list heading later measured 4.45:1 and failed.

## What Didn't Work

Neither a screenshot nor the aggregate score was a sufficient acceptance check.
Checking only the bookmark page would also have missed the reading-list heading,
whose distinct surface and selector produced a different contrast result.

## Solution

The stylesheet now uses a shared secondary-ink token and explicitly applies it
to small text across the dashboard's pale surfaces. More-specific alternating
bookmark icon selectors and the reading-list heading also use that token.

```css
:root {
  --muted: #52664e;
}

.bookmarklet-panel h2 {
  color: var(--muted);
}
```

After the fixes, separate Lighthouse accessibility audits scored 100 on all five
sections in the Vite development frontend connected to the Go API. This is
evidence for the audited states, not a claim of exhaustive accessibility or
coverage of every modal, data combination, and assistive technology.

## Why This Works

The same ink measures above 4.5:1 on the dashboard's checked pale backgrounds;
its weakest measured pair among the checked surfaces was approximately 4.94:1.
Keeping small text attached to a semantic token avoids choosing each muted label
by appearance alone. The palette stays soft through its surfaces and decorative
elements rather than through low-contrast functional text.

## Prevention

For future theme work, audit each section and inspect individual contrast
findings rather than accepting a high summary score. Include populated cards,
empty states, and distinct tinted panels. A future automated browser contrast
check would be a stronger regression guard, but no audit dependency was added
to the product or test toolchain for this fix.

The Vite development server can return HTML for an absent robots file, producing
an unrelated SEO finding. Do not treat that dev-only routing result as evidence
about the production static adapter. Evaluate production delivery separately.

## Related

- [Dashboard stylesheet](../../../frontend/src/styles.css)
- [Browser flow tests](../../../frontend/tests/home.spec.js)
- [Development and validation](../../../README.md#validation)
