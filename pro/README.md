# Professional modules (`pro/`)

Source-available Professional extensions for Database Engineering
Studio. **Not MIT** — see [LICENSE](LICENSE) in this directory. Use
requires a valid Professional licence entitling the feature; reading
and building for evaluation is permitted.

Everything outside `pro/` is the Community edition: MIT-licensed,
free forever, and fully functional without a licence. No Community
feature is gated by anything in here. Professional modules plug into
the open-core boundary in `internal/edition`: a feature is usable
only when its module is registered **and** a verified offline licence
(`internal/license`) entitles it.

## Modules

### `auditexport` — Audit Export & Compliance (`audit-export`)

Compliance evidence export over the local audit log:

- The audit log itself and its SHA-256 hash chain are Community/MIT
  core (`internal/storage`, `internal/model`): every entry appended
  since schema v17 records the OS actor and a hash chained to the
  previous entry. Pre-v17 entries are honestly reported as
  "pre-chain" (unverifiable), never backfilled.
- This module adds: chain verification (tamper/gap detection),
  filtered export bundles (HTML report + CSV + JSON + `manifest.json`
  with per-file SHA-256 hashes and a manifest hash), secret redaction
  (always) and SQL-literal redaction (optional), scheduled exports
  with retention, and the `dbes audit export|verify` CLI commands.
- Preview counts are licence-free; export and verification require
  the `audit-export` entitlement. Without it the app stays Community
  and the audit log remains fully readable in the UI.

## Layout

- `pro/LICENSE` — commercial licence for everything under `pro/`.
- `pro/auditexport/` — the Audit Export & Compliance module
  (`edition.Module` ID `audit-export-module`).

App/CLI wiring lives in `internal/app/auditexport.go` and
`internal/cli/audit.go`; DTOs in `internal/model/auditexport.go`.
