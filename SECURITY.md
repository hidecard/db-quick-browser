# Security

DB Quick-Browser is a local desktop/CLI tool: no cloud account, no
telemetry. Passwords and SSH passphrases live in the OS keyring
(or the warned-about AES-256-GCM encrypted-file fallback), never
in `app.db` or plaintext.

## Reporting

Please report suspected vulnerabilities privately to the
maintainer (GitHub profile `hidecard`) instead of opening a
public issue with exploit details. Include the version, OS, and
reproduction steps; never include real credentials or customer
data.

## Read-only guarantee and SELECT-only accounts

Read-only profiles are locked in the UI, in the backend
(classifier + per-path re-checks), and in the database session
where the dialect supports it. SQL Server has no session
read-only switch, so there the backend layers carry the
guarantee — connect with a SELECT-only login for a hard
guarantee. Per-database examples are in the
[user guide](docs/USER_GUIDE.md#18-safety-read-only-means-read-only).

## CI security checks

`.github/workflows/security.yml` runs, with pinned tool versions:

- `govulncheck` (reachability-aware Go vulnerability scan)
- `npm audit --audit-level=high` (frontend lockfile)
- `staticcheck`
- `gosec` with documented exclusions: G104 (unhandled
  Close/defer errors), G201/G202 (SQL string building —
  identifiers are whitelist-checked and dialect-quoted, values
  are always bound parameters; pinned by the security regression
  tests in `internal/query` and `internal/drivers`), and G304
  (user-chosen local file paths are the product's purpose).
  Per-site `#nosec` comments carry their own justification.
- `gitleaks` secret scan over full history (pinned CLI, no
  allowlist — history and working tree scan clean)

CodeQL (Go + JavaScript/TypeScript) runs from
`.github/workflows/codeql.yml`; Dependabot watches Go modules,
npm and GitHub Actions. Releases attach an SPDX SBOM and
`SHA256SUMS`.
