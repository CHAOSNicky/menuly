---
paths:
  - "apps/**"
  - "packages/**"
---

# Front end (React + TypeScript)

Design: [doc 03](../../docs/03-system-architecture.md) §13, [doc 02](../../docs/02-prd.md), budgets in [doc 08](../../docs/08-pilot-success-criteria.md). ESLint and Prettier enforce style.

- **Strings:** every new text a user sees exists in English, Kannada, Hindi and Tamil (D-139). Claude writes all four values together; no pending marker; a native speaker checks them before launch. Existing screens change in the task Four languages. Never hard-code visible text.
- **No raw HTML injection:** no `dangerouslySetInnerHTML`, `innerHTML` or `eval`. Restaurant content is text.
- **Accessibility (QR-5):** semantic elements, a label for every input, visible focus, alt text for every image, colour contrast AA, usable at 200% zoom and on a 360 px wide screen.
- **Public menu budgets (QR-4):** the public menu app stays small. Before adding a dependency to `apps/public-menu`, state its gzipped size in the commit message. Lazy-load images; serve the renditions the API provides.
- **API types:** use the types generated from `services/api/openapi/openapi.yaml`; never write API response types by hand.
- **Templates (D-37):** the founder's screenshots are the specification. Build, screenshot at the reference mobile viewport, compare, fix, repeat.
- **Dashboards:** an Owner or Manager has one Save button, live at once on a live menu (D-116); existing "Save Changes & Approve" and "Save as Draft" buttons change in Roles and one Save. Screens follow the user's capabilities from the API; the UI hides what the API would refuse, the API still checks.
- Long Indic strings: allow wrapping; never fixed widths for text.
- **State and secrets:** state that follows a prop changes during render, and a secret leaves the address in a layout effect, never in `useEffect`.
- **Session state in the client:** the CSRF token and the signed-in flag are tested against each 401 and 403 code the contract lists, not the status alone. The CSRF value sent per route follows the server's rule for that route (the pre-session routes always send `1`), with a test that holds a session token.

## Dashboard design (restaurant and admin dashboards only; templates follow D-37 above)

- One design system: colours, typography, spacing, radius, shadows, breakpoints and transitions are tokens in one place (from Branding and menu designs, Impeccable's `DESIGN.md`). Reuse them; never start a second set. Components come in variants, not one-off styles.
- A clear visual hierarchy, consistent controls and forms, and a professional look. The frontend-design skill may set the direction for the dashboards; never apply it to a public menu template.
- No generic AI look: no purple gradients, repeated three-card layouts, glassmorphism, cards nested in cards or decoration-only animation.
- Every data view has a loading, an empty and an error state; every action shows its success or failure.
- Motion has a purpose (feedback, a change of state), uses CSS `transform` and `opacity`, and respects `prefers-reduced-motion`. The public menu has no page transitions or scroll animations (QR-4).

## Done means seen, and speed means measured

- A UI task is not done because it compiles: open the rendered page (`/run` or Chrome DevTools MCP) at 360 px, tablet and desktop widths, in English, Kannada, Hindi and Tamil, and fix spacing, alignment, overflow and console errors. axe checks accessibility; from Branding and menu designs Impeccable `critique` and `audit` review the design; from Public menu and QR Lighthouse CI checks the budgets.
- The first browser run of a new screen (axe at 360 px and desktop) is part of that screen's task, not only of the journeys task: jsdom does not see scroll containers or landmarks.
- A table that can scroll sideways sits in a focusable, named region (`TableRegion` in `@menuly/dashboard-shell`).
- Fix a re-render, add `memo`/`useMemo` or split a bundle only after measuring the problem (React Profiler, Chrome DevTools performance trace); record the before and after in the plan file.
- Fetch only what the screen shows; no request waterfalls where requests can run in parallel.
