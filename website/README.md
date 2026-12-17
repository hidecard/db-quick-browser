# Database Engineering Studio — product website

Design. Query. Compare. Engineer. (Formerly DB Quick-Browser;
repo/URLs still use the old name. Current release v1.1.1 —
Studio Phases 1–13 done, Phase 14 skipped for now, Phase 15
decided (open-core; Audit Export is the first Professional feature). CLI is `dbes`, `dbqb` deprecated
alias for one release cycle.)

Pure static HTML/CSS/JS, no build step. Dark theme tokens match the
app (`frontend/src/styles.css`). EN/MY language switcher for the
whole site (English is the inline HTML; Myanmar strings live in
`i18n.js`, choice persists in `localStorage`).

```
website/
  index.html    landing: hero, features, databases, screenshots,
                downloads, security, docs, FAQ (EN + MY)
  style.css     shared site styles
  i18n.js       EN/MY switcher + Myanmar strings
  site.js       download buttons: releases/latest fallback, upgraded
                to direct asset links via the GitHub API when reachable
  images/       screenshots/GIFs copied from docs/images + app icon
  demo/         WASM web demo (see below)
```

Screenshots are copies of `docs/images/*` so the Pages artifact is
self-contained; re-copy them when the docs images change:

```bash
cp docs/images/*.png docs/images/*.gif website/images/
cp build/appicon.png website/images/
```

## Web demo (`demo/`)

A clearly-labelled demo subset: SQLite compiled to WebAssembly via
[sql.js](https://sql.js.org/) 1.10.3 (MIT), loaded from cdnjs with a
pinned version + Subresource Integrity hash, over an in-memory
Myanmar-flavoured sample shop database (`users` / `products` /
`orders`). Table browser grid + SQL runner (SELECT/WITH and safe
INSERT/UPDATE/DELETE on the in-memory copy, DDL/PRAGMA/ATTACH
refused, Reset restores the sample). If the CDN is blocked the page
shows a fallback message instead of a broken UI. The demo is not
part of the desktop bundle and cannot connect to real databases.

## Deploy (GitHub Pages)

`.github/workflows/pages.yml` deploys this directory on pushes to
`main` that touch `website/**` (or the workflow), plus manual
`workflow_dispatch`.

**Owner step, once:** repo **Settings → Pages → Build and
deployment → Source = "GitHub Actions"**. Until that is set, the
workflow's `deploy-pages` step fails and no site is published.
Expected URL once enabled:
<https://hidecard.github.io/db-quick-browser/> (demo at
`…/db-quick-browser/demo/`).

## Preview locally

```bash
python3 -m http.server 8000 --directory website
# open http://localhost:8000/ and http://localhost:8000/demo/
```
