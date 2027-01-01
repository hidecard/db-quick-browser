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

`.github/workflows/security.yml` runs, with pinned tool versions
(and the newest patched Go of the supported 1.26 line — pinning
the exact `go 1.26.0` from go.mod would reintroduce fixed stdlib
vulnerabilities):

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
  allowlist — history and working tree scan clean; CI test
  database passwords now come from repository secrets, see
  below)

CodeQL (Go + JavaScript/TypeScript) runs from
`.github/workflows/codeql.yml`; Dependabot watches Go modules,
npm and GitHub Actions. Releases attach an SPDX SBOM and
`SHA256SUMS`.

## CI test database secrets

The live-test jobs in `.github/workflows/build.yml` start
throwaway PostgreSQL/MySQL/MariaDB/Redis/SQL Server/Oracle
containers. Their passwords are **not** in this repository
(SonarCloud correctly flagged the old hardcoded literals, and
this repo is public): CI reads them from five repository
secrets, and `docker-compose.test.yml` reads the same five
names from the local environment for local live runs.

**Arkar Yan creates these five secrets before the workflow
change is pushed** — GitHub repo → Settings → Secrets and
variables → Actions → New repository secret. Until all five
exist, the live-test and live-matrix jobs fail at container
start (the matrix job names the missing secret; the
service-container job cannot preflight, so it fails less
clearly). Fork pull requests never receive repository secrets,
so their live jobs fail the same way; that is expected, not a
code failure.

| Secret | Used for |
|---|---|
| `DBQB_TEST_USER_PASSWORD` | `dbqb` user: PostgreSQL, MySQL/MariaDB, Redis |
| `DBQB_TEST_ROOT_PASSWORD` | MySQL/MariaDB root |
| `DBQB_TEST_MSSQL_SA_PASSWORD` | SQL Server `sa` |
| `DBQB_TEST_ORACLE_ROOT_PASSWORD` | Oracle `SYS`/`SYSTEM` |
| `DBQB_TEST_ORACLE_USER_PASSWORD` | Oracle `dbqb` app user |

Choose a fresh random value per secret (at least 16
characters, upper + lower case + digit, charset `[A-Za-z0-9-]`
only — the SQL Server DSN embeds the password in a URL, and
SQL Server/Oracle enforce complexity rules). Never reuse a
real credential: these protect only ephemeral CI containers,
but they are still secrets. The old literals that used to be
in the workflow/compose files are public in git history and
must never be used anywhere real.

Locally, export the same five names before
`docker compose -f docker-compose.test.yml up` (the compose
file refuses to start without them; its header shows a
random-value recipe). The Go live tests read
`DBQB_LIVE_PASS` / `DBQB_TEST_*_PASS` from the environment and
have no built-in default password.

## SonarCloud (external check, not in this repo)

There is no SonarCloud configuration in this repository (no
`sonar-project.properties`, no workflow step, no token). The
SonarCloud check that appears on commits comes from the SonarCloud
GitHub App / automatic analysis configured on the GitHub/SonarCloud
side by the repository owner. The hardcoded-credential findings
(Security rating E) were the CI test database passwords above;
they are fixed in the tree by the secrets migration, so a fresh
analysis of a commit containing it should clear them — old
commits keep their findings, as their literals are in history.
If the check still fails after that, the owner needs to check the
project binding and quality gate in SonarCloud (and that automatic
analysis is not conflicting with a CI-based scan). The repo's own
workflows (Build, Security, CodeQL) are the checks maintained
here; they do not depend on SonarCloud.
