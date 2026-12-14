---
paths:
  - "apps/**"
  - "packages/**"
---

# Front end (React + TypeScript)

Design: [doc 03](../../docs/03-system-architecture.md) §13, [doc 02](../../docs/02-prd.md), budgets in [doc 08](../../docs/08-pilot-success-criteria.md). ESLint and Prettier enforce style.

- **Strings:** every dashboard text exists in English and Kannada (D-28). The founder writes the Kannada; add an English key and mark the Kannada value as pending in the plan file. Never hard-code visible text.
- **No raw HTML injection:** no `dangerouslySetInnerHTML`, `innerHTML` or `eval`. Restaurant content is text.
- **Accessibility (QR-5):** semantic elements, a label for every input, visible focus, alt text for every image, colour contrast AA, usable at 200% zoom and on a 360 px wide screen.
- **Public menu budgets (QR-4):** the public menu app stays small. Before adding a dependency to `apps/public-menu`, state its gzipped size in the commit message. Lazy-load images; serve the renditions the API provides.
- **API types:** use the types generated from `services/api/openapi/openapi.yaml`; never write API response types by hand.
- **Templates (D-37):** the founder's screenshots are the specification. Build, screenshot at the reference mobile viewport, compare, fix, repeat.
- **Dashboards:** "Save Changes & Approve" and "Save as Draft" follow the user's capabilities from the API; the UI hides what the API would refuse, the API still checks.
- Long Indic strings: allow wrapping; never fixed widths for text.
