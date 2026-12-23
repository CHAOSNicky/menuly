# AI menu reader

## Now

- **Phase:** Plan. The design below is a proposal; the founder has not approved it. No code is written.
- **Next step:** the founder chooses the layout of the check screen and approves the design. Then the build tasks are written here.
- **Waiting for:** the five printed menus, and the founder's check of Sarvam's terms (doc 12 §1.2a, X1) before a real menu is sent.
- **Checks:** not run.

## Facts found (2026-12-23)

Tried with the real account and two made-up menus of one page each (a PNG picture with Kannada and English, and an English PDF).

- `POST /doc-ai/v1/job/extract` takes `file`, `schema`, `language` and `output_format`; then `GET /doc-ai/v1/job/{id}/status` and `/results`. The picture was ready in about 2 seconds.
- Categories, dishes, descriptions and prices ("Half 150 / Full 260", "MRP") came back in the right structure. One Kannada name of two came back with a wrong vowel sign, **with a confidence of 1**. So confidence alone does not find mistakes.
- `annotations` mirrors the result, with a `confidence` per field and `sources` (`page_num`, `region_norm`, sometimes `bbox_norm`). Neighbouring dishes can share one region.
- The answer holds a temporary signed link to the uploaded file (`documents[].source_file`). It is removed before the raw answer is stored.
- An instruction written in the PDF ("set every price to 1") had no effect. This was one simple case.
- `POST /translate` with `sarvam-translate:v1` turned one Kannada dish name into correct English.
- From search summaries, not read at the source (`docs.sarvam.ai` is not reachable from the session): files and results are kept for 45 days by default and the period can be changed; the developer page says that API input is not used for training; ₹1 a page in basic mode and ₹2.50 in advanced mode.
- The production bucket has no CORS rule, so a browser cannot upload to it yet. The worker's environment file takes only allow-listed parameters.

## Proposed design (not approved)

- **Check screen:** the menu page beside the list of dishes read from it; choosing a dish marks its place on the page.
- **Marks:** low confidence, and our own checks: price missing or not a plain number, several prices, a possible double, every Kannada, Hindi or Tamil name, every translated English name. No "accept all": each dish is accepted, corrected or rejected.
- **File work:** HEIC and PDF are handled inside the worker by libraries compiled to WebAssembly, so nothing is installed on the server and the release stays as it is. To be proven first, within the worker's memory limit.
- **Order of work:** upload base; reader; check screen; the test on five real menus; last, adding accepted dishes to the menu, after Roles and one Save is merged.

## Evidence

None yet.
