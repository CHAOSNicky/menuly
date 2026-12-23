# AI menu reader

## Now

- **Phase:** Plan. The founder approved the design below on 2026-12-23, with the languages part. No code is written.
- **Next step:** the founder answers the question on translating before the approval (STATUS, Open questions). Then the build tasks are written here.
- **Waiting for:** the five printed menus, and the founder's check of Sarvam's terms (doc 12 §1.2a, X1) before a real menu is sent.
- **Checks:** not run.

## Facts found (2026-12-23)

Tried with the real account and two made-up menus of one page each (a PNG picture with Kannada and English, and an English PDF).

- `POST /doc-ai/v1/job/extract` takes `file`, `schema`, `language` and `output_format`; then `GET /doc-ai/v1/job/{id}/status` and `/results`. The picture was ready in about 2 seconds.
- Categories, dishes, descriptions and prices ("Half 150 / Full 260", "MRP") came back in the right structure. One Kannada name of two came back with a wrong vowel sign, **with a confidence of 1**. So confidence alone does not find mistakes.
- `annotations` mirrors the result, with a `confidence` per field and `sources` (`page_num`, `region_norm`, sometimes `bbox_norm`). Neighbouring dishes can share one region.
- The answer holds a temporary signed link to the uploaded file (`documents[].source_file`). It is removed before the raw answer is stored.
- An instruction written in the PDF ("set every price to 1") had no effect. This was one simple case.
- `POST /translate` with `sarvam-translate:v1` turned one Kannada dish name into correct English, and one English dish with its description into Kannada, Hindi and Tamil. No native speaker has checked these.
- From search summaries, not read at the source (`docs.sarvam.ai` is not reachable from the session): files and results are kept for 45 days by default and the period can be changed; the developer page says that API input is not used for training; ₹1 a page in basic mode and ₹2.50 in advanced mode.
- The production bucket has no CORS rule, so a browser cannot upload to it yet. The worker's environment file takes only allow-listed parameters.

## Design (approved by the founder, 2026-12-23)

- **Check screen:** the menu page beside the list of dishes read from it; choosing a dish marks its place on the page.
- **Marks:** low confidence, and our own checks: price missing or not a plain number, several prices, a possible double, every Kannada, Hindi or Tamil name, every translated English name. No "accept all": each dish is accepted, corrected or rejected.
- **Languages (D-120, D-137):** ticked before the start; the restaurant's saved languages are ticked first. English is always on, and the page says why.
- **Our calls on languages, to be shown to the founder:**
  - Text printed in a language that is not ticked stays in the draft but is not added to the menu; ticking the language later costs nothing for it.
  - Pages are counted exactly before the start; the characters of a photo can only be a rough range. After the check and before translating, the exact number is shown.
  - Translation runs after a person has checked the names, so a misread name is not paid for twice.
  - After an edit, the new AI text is a draft that a person checks; a price change translates nothing.
  - Until Roles and one Save brings the saved languages (`enabled_locales`), only English is ticked at the start.
- **Extra work:** drafts into the ticked languages, languages picked later and the retranslation of one dish were not in the size of 3 days. The last two work on the saved menu, so they come after Roles and one Save. The new size is set with the build tasks.
- **File work:** HEIC and PDF are handled inside the worker by libraries compiled to WebAssembly, so nothing is installed on the server and the release stays as it is. To be proven first, within the worker's memory limit.
- **Order of work:** upload base; reader; check screen; the test on five real menus; last, adding accepted dishes to the menu, after Roles and one Save is merged.

## Evidence

None yet.
