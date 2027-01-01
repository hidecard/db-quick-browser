# Editions & licensing — decision document

**English** | [မြန်မာ](EDITIONS.my.md)

Status: **decided — open-core (Arkar Yan, 2026-12-17)**. The Phase 15
foundation is implemented: edition/feature registry
(`internal/edition`), offline Ed25519 licence verification
(`internal/license`), Settings > Edition & Licence, and the offline
`tools/licensegen` tool. **No existing feature is gated** — everything
through v1.0.0 stays free MIT forever (§2). The **first Professional
feature has shipped in-tree: Audit Export & Compliance**
(`audit-export`, source-available in `pro/`, not MIT — §4.1), with
the audit log + hash chain staying Community/MIT and licence-free to
read. Phase 14 (Team) is skipped for now. Price, production signing
key and private-repo decisions remain open (§8), so nothing is on
sale yet; §9 gives the trial steps with a self-generated key.

Context: Database Engineering Studio v1.0.0 (2026-12-17) is public
and MIT-licensed (`LICENSE`, Copyright (c) 2026 Arkar Yan (hidecard)).
Phase 14 (Team Collaboration) and Phase 15 (Licensing &
Distribution) in `TODO.md` are the two unbuilt phases; this document
is the Phase 15 decision input. It supersedes the framing in
`docs/STUDIO_SPEC.md` §10.3, which was written when migration and
pipeline features were still unbuilt — they have since shipped, under
MIT (see §2).

---

## အကျဉ်းချုပ် (Myanmar summary)

- v1.0.0 အထိ ထုတ်ပြီးသမျှ (Migration Studio, Pipelines, Testing
  Studio, Backup, CLI အကုန်) သည် MIT ဖြင့် ထုတ်ပြီးသားဖြစ်သည်။
  ပြန်သိမ်း၍ မရပါ။ မည်သူမဆို အခမဲ့ သုံး၊ ပြင်၊ ပြန်ဖြန့်နိုင်ပြီး
  fork လုပ်ထားသူများလည်း ထိုအခွင့်အရေး ဆက်ရှိနေမည်။
- ရွေးချယ်စရာ ၃ ခု ရှိသည် — (၁) MIT အတိုင်း ဆက်ထားပြီး
  support/services ဖြင့် ဝင်ငွေရှာခြင်း၊ (၂) Open-core: လက်ရှိ
  app ကို MIT ဆက်ထား၊ အနာဂတ် Team/Professional feature အသစ်များ
  ကိုသာ သီးခြား အခကြေးငွေ module အဖြစ် ထားခြင်း၊ (၃) အနာဂတ်
  version များကို source-available (ဥပမာ BSL) ပြောင်းခြင်း။
- Arkar Yan ဆုံးဖြတ်ချက် (2026-12-17): **(၂) Open-core** ကို ရွေးပြီး
  foundation (registry + offline licence verify + Settings UI)
  တည်ဆောက်ပြီးပြီ။ ပထမဆုံး Professional feature **Audit Export &
  Compliance** ကို `pro/` ထဲမှာ source-available (MIT မဟုတ်)
  အဖြစ် ထုတ်ပြီးပြီ (§4.1) — audit log နှင့် hash chain က
  Community/MIT အဖြစ် licence မလိုဘဲ ဖတ်နိုင်ဆဲပါ။ Price,
  production signing key, private repo ဆုံးဖြတ်ရန် ကျန်သည် (§8)။
  ကိုယ်ပိုင် key ဖြင့် trial စမ်းနည်းကို §9 မှာ ထားသည်။
  SignPath/Flathub ကိစ္စ §5 အတိုင်း သတိထားရမည်။
- Safety feature များ (read-only lock, SQL preview, audit log,
  backup verify, security fix) ကို မည်သည့်အခါမျှ အခကြေးငွေ
  နောက်တွင် မထားသင့်ပါ။
- ကျန်ဆုံးဖြတ်ချက် checklist ကို §8 တွင် ထားသည်။

---

## 1. The three options

| | A. Open MIT (stay) | B. Open-core | C. Source-available relicense |
|---|---|---|---|
| Licence for future code | MIT, same as today | Core stays MIT; new Professional/Team module(s) proprietary | Whole product moves to e.g. BSL / Elastic-style terms for new versions |
| What users pay for | Support, services, training, hosted extras (optional) | Seats for the proprietary module | Production use / seats, per the new licence |
| Licence/activation code needed | None | Yes — offline signed licence (§6) | Yes, plus licence-text enforcement posture |
| Community / fork risk | Lowest; contributions stay simple | Medium; boundary disputes ("why is this paid?") | Highest; v1.0.0 MIT fork can legally continue without you |
| Distribution effects | SignPath free OSS signing stays available; Flathub source-build path stays open | Signed binary must not contain the proprietary module or SignPath eligibility is lost (see §5); Flathub can only ship the MIT core | SignPath free signing lost (not OSI, proprietary components); Flathub possible only if terms allow redistribution and source build — check per licence |
| Revenue realism today | Small but real (support/training); zero licence overhead | Only if a team feature people will pay for actually gets built and sold | Only with existing adoption to convert — not the case yet |
| Reversibility | Fully reversible later (B remains possible for *future* features) | Hard to reverse once customers/licences exist | Effectively one-way for trust, even if legally changeable again |

## 2. The honest caveat: v1.0.0 cannot be clawed back

Everything released through v1.0.0 is MIT-licensed, irrevocably, for
everyone who has it. That includes the features `STUDIO_SPEC.md`
§10.3 once imagined as Professional candidates — they shipped in the
open product:

- Migration Studio + schema comparison (Phases 5+6)
- Data Studio + Performance Analyzer (Phases 7+8)
- Data Engineering pipelines + Testing Studio (Phases 9+10)
- Backup & Restore, Projects, CLI & Automation (`dbes`)
  (Phases 11–13)
- Schema Designer, SQL Studio, connections/explorer, Explore tools,
  Redis/MongoDB browsers, Oracle, read-replica routing, plugins

Consequences that must be stated plainly:

1. **No edition may re-gate any of the above.** Putting an existing
   MIT feature behind a licence in a later version does not remove
   it from v1.0.0, and users would correctly read it as a take-back.
   A fork of v1.0.0 could keep shipping it free, legally.
2. **Only genuinely new capability** — code that does not exist yet —
   can ever sit in a paid edition. §4 lists candidates; anything not
   clearly new belongs in the MIT core.
3. Contributors' past code is MIT too. A future proprietary module
   must not quietly absorb community contributions made under MIT
   expectations; if option B is ever chosen, the module boundary and
   contribution terms (e.g. a CLA for the core, or keeping the module
   100% first-party) need deciding *before* the module exists.
4. The **name/trademark** is separate from the code licence. MIT
   grants code rights, not brand rights; a fork may use the code but
   should not present itself as the official Database Engineering
   Studio. If editions ever happen, a short trademark note protects
   this without touching the code licence.

## 3. What stays free under every option (non-negotiables)

These are safety/trust features. Gating any of them would damage the
product's core promise ("safe-by-default") and should be ruled out
now, in writing:

- Read-only profile locks (UI, backend, session layers)
- SQL preview / confirm flows, typed confirmations, audit log
- Backup creation, checksum/integrity verification, restore
- Security fixes and data-loss bug fixes, for all users, promptly
- Import/export of the user's own data and project files (no lock-in
  by format)
- The `dbes` CLI surface that exists at v1.0.0

## 4. What *future* features could be Professional / Team

Only unbuilt capability, and only if option B is chosen later.
Roughly in order of plausibility for this product:

**Team (the natural paid tier — Phase 14 territory):**

- Self-hosted team server: shared projects/connections metadata,
  shared SQL collections, activity feed
- Schema/migration **review + approval workflow** (a second person
  approves a production migration — new governance layer on top of
  the existing single-user typed confirm, which stays free)
- Roles (Owner / Admin / Engineer / Developer / Viewer) and
  organisation policy: e.g. "production connections are read-only
  unless approved", enforced centrally
- Centralised audit export (SIEM/syslog/JSON stream) and retention
- SSO (OIDC/SAML), SCIM provisioning, enforced MFA policy

**Professional (single-user power/governance):**

- Managed deployment pack: silent MSI/pkg/deb with pre-seeded
  config, managed update channel, fleet licence reporting
- Compliance report packs (scheduled evidence exports built on the
  existing audit/backup/test data — the *reporting pack* is new, the
  underlying data stays free) — **shipped first, as Audit Export &
  Compliance (§4.1)**
- Priority support with an SLA, onboarding/training, migration
  consulting — services, sellable under option A today

**Explicitly not recommended as paid gates:** new database drivers
(adoption driver, and each one is hard to keep proprietary-clean
next to MIT neighbours), performance fixes, themes, or "unlimited"
versions of existing limits. Artificial limits on the free core
(connection counts, row caps) would be a take-back in spirit.

### 4.1 Shipped: Audit Export & Compliance (`audit-export`)

The first Professional module, implemented source-available in
`pro/auditexport` under `pro/LICENSE` (commercial, not MIT; reading
and building for evaluation is permitted, production/commercial use
needs a licence entitling `audit-export`):

- **Community/MIT (free, no licence):** the audit log itself, its
  SHA-256 hash chain and OS-actor recording (schema v17; pre-v17
  entries are honestly reported as pre-chain, never backfilled),
  Activity History viewing, and export status/preview counts.
- **Professional (licence required):** hash-chain verification
  (tamper/gap detection), filtered compliance export bundles (HTML
  report + CSV + JSON + `manifest.json` with per-file hashes and a
  manifest hash; secrets always redacted, SQL literals optionally),
  scheduled daily/weekly exports with retention pruning, and the
  `dbes audit export|verify` CLI verbs.
- UI: Activity History > Compliance Export panel (Community sees
  counts + upsell; entitled users get filters/preview/export/verify/
  schedule). Settings > Edition & Licence imports the licence.
- Without a licence the gated calls return AppError
  `professional_required` (CLI exits 3) and never touch the log.

## 5. Interaction with distribution (why this decision is not isolated)

- **SignPath free OSS signing** (see `docs/PACKAGING.md` §6)
  requires an OSI-approved licence **without commercial
  dual-licensing** and **no proprietary component** in the signed
  project. Under option B, the free Community build could remain
  signable only if it contains zero proprietary code and the
  arrangement still satisfies SignPath's conditions — that needs
  confirming with SignPath before relying on it. A combined
  "Pro" binary would need paid signing (Azure Trusted Signing / OV
  certificate).
- **Flathub** requires source-available apps to build entirely from
  source; a proprietary module cannot be in the Flathub build. The
  MIT core can be, under A or B.
- **Package managers** (Homebrew tap, Scoop, Winget, AUR) can carry
  either, but each paid artefact doubles the manifest/signing/
  update-channel work in `docs/PACKAGING.md`.

## 6. Offline licence design (implemented foundation, 2026-12-17)

Design goals, matching the product's local-first character: **no
mandatory cloud, no phone-home, no DRM that breaks offline use.**

- **Signed licence file**: a small JSON document (licensee,
  edition, seat count, issued/expiry dates, entitled version range,
  licence ID) signed with **Ed25519**. The app embeds the public
  key and verifies locally; the private key never leaves an offline
  signing machine/HSM and is never in CI.
- **Activation = file placement**: user drops the file in Settings
  or a known folder; works air-gapped. Optional online activation
  may exist for convenience but must never be required.
- **Seat model**: named-user seats, honour-based with the count in
  the signed file; a team licence file can be shared to the team.
  No hardware fingerprinting (breaks VMs, rebuilds, privacy).
- **Grace + perpetual fallback**: expiry stops *new-version*
  entitlement, not use — versions released during the term keep
  working forever (perpetual fallback), with a 30–90 day grace
  period and clear in-app notice, never a hard lockout mid-work and
  never blocking access to the user's own data/projects.
- **Clock tolerance**: tolerate reasonable clock skew; no
  anti-tamper arms race. Revocation, if ever needed (leaked keys),
  via a denylist shipped in later releases — accepting that old
  versions cannot be revoked, which is the honest price of offline.
- **Privacy**: licence verification sends nothing anywhere. Any
  future telemetry is opt-in and separate.
- **Trial**: time-boxed signed trial file generated on request, or
  a built-in 30-day trial of the Team module — decide then; no
  account wall to evaluate.
- **Boundary hygiene**: proprietary module in a separate private
  repo, loaded through a defined interface; the MIT core must build,
  test and ship fully without it (also what keeps SignPath/Flathub
  paths open for the Community build). *Current state:* the first
  module lives in-tree under `pro/` (source-available, `pro/LICENSE`)
  behind the `internal/edition` registry; moving it to a private
  repo and producing a module-free Community build variant is still
  an open decision (§8) and matters for SignPath/Flathub (§5).

Implemented as designed, with one deliberate simplification: an
expired licence falls back to Community immediately (grace/perpetual
fallback can be added when the first paid feature exists — existing
MIT features are unaffected either way). Mechanics:

- `internal/license` verifies the Ed25519 signature + expiry locally;
  the public key is injected at build time via
  `-ldflags -X dbquickbrowser/internal/license.PublicKeyBase64=...`.
  Community/dev builds embed no key and always run as Community.
- `tools/licensegen keygen|sign` is Arkar Yan's offline tool: it creates
  the key pair (private key file 0600, refuses overwrite) and issues
  signed licence files. The private key must never enter git or CI.
  No production key pair exists yet — generating and backing it up
  is an Arkar Yan action (§8).
- `internal/edition` is the extension boundary: Community features
  are always usable; a future module registers new features and they
  need module + licence entitlement. Registering a module that
  shadows a Community feature is rejected in code.
- Settings > Edition & Licence shows edition/licensee/seats/expiry,
  imports a licence file, and removes it. Invalid/expired shows the
  reason and stays Community.

## 7. Decided direction, pricing and channels (sketch)

Arkar Yan chose **open-core** on 2026-12-17, with Phase 14 (Team)
skipped for now. The foundation above is built and the first
Professional feature (Audit Export & Compliance, §4.1) is
implemented, but with no price, production key or sales channel
decided (§8) nothing is sellable today. The open choices are:

**Pricing models to choose from (not decided):**

| Model | Shape | Notes |
|---|---|---|
| One-time per seat | Pay once, licence file with long/perpetual expiry for that major version | Simplest offline story; matches licence-file design; upgrade fee per major version |
| Annual subscription | Licence expires yearly, renewal issues a new file | Recurring revenue; expiry fallback to Community must stay painless; needs renewal reminders |
| Myanmar local pricing | Lower MMK price via local payment (e.g. KBZPay/Wave) + manual licence issuing | Fits local teams; manual issuing is fine at small volume with `licensegen` |
| International pricing | USD via a merchant-of-record (e.g. Paddle/Lemon Squeezy) handling tax/VAT | Needed before selling abroad at scale; they take a percentage |

Indicative anchors only (Arkar Yan to set): comparable DB tools charge
roughly USD 99–299/seat/year for professional tiers; a one-time
licence is often priced at 2–3x the annual rate. A Myanmar-local
price would sensibly be a fraction of the international one.

**Sales channels:** direct (website + manual/MoR checkout + licence
file by email), later possibly resellers. App stores are a poor fit
for licence-file desktop software. Support/training/consulting
(EN/MY) can be sold under any model, starting now.

**Legal notes:**

- MIT code stays MIT: anyone may fork v1.0.0 (and future Community
  releases). The paid asset is the new module code + support, not
  control of the core.
- The name "Database Engineering Studio" is a trademark matter,
  separate from the code licence: forks should not present
  themselves as the official product. A short trademark note in the
  repo is recommended before selling.
- A licence terms document (seats, expiry/fallback, refunds,
  liability) must be drafted before the first sale — not copied
  from another product. Myanmar/international tax treatment of
  software sales needs local advice.
- Contributor terms: if community contributions arrive, decide CLA
  vs keeping the Pro module 100% first-party before merging code
  near the boundary (§2.3).

## 8. Remaining decisions for Arkar Yan

Foundation done; these are still open, roughly in order:

1. [x] **First Professional feature** — Audit Export & Compliance
       (`audit-export`, §4.1), shipped source-available in `pro/`.
       Next Professional/Team items from §4 are undecided.
2. [ ] **Private repo** for the Professional module (currently
       in-tree under `pro/`), and the build variant that links it
       (Community build must stay module-free for SignPath/Flathub,
       §5). Until then, do not claim a module-free Community build.
3. [ ] **Production signing key** — run `tools/licensegen keygen`
       offline, back up the private key encrypted in two places,
       embed the public key in Professional builds. Losing the
       private key means issuing a new key + new licences.
4. [ ] **Price + model** — one-time vs subscription, Myanmar vs
       international pricing, sales channel / merchant-of-record (§7).
5. [ ] **Licence terms + trademark note** drafted before first sale.
6. [ ] **Announcement** stating plainly: core stays MIT, nothing
       existing moves behind a paywall, security fixes stay free (§3).
7. [ ] SignPath eligibility confirmed for the Community build once
       a combined Pro binary exists (§5).

## 9. Trial steps (self-generated key, evaluation)

Until a production key and price exist (§8), Arkar Yan (or an evaluator)
can trial Audit Export & Compliance end to end with a throwaway key.
Never commit the private key or use a trial key for real customers.

```sh
# 1. Generate a key pair offline (private key file is 0600 and
#    refuses to overwrite; keep it out of git/CI).
go run ./tools/licensegen keygen -out ~/offline/dbes-trial-key
#    Prints the public key and the -ldflags line for step 3.

# 2. Sign a licence entitling the audit-export feature.
go run ./tools/licensegen sign -key ~/offline/dbes-trial-key.private \
  -licensee "Trial" -edition professional -seats 1 \
  -expires 2027-12-17 -features audit-export \
  -out ~/offline/trial-license.json

# 3. Build with the public key embedded (use the exact value
#    keygen printed).
go build -ldflags "-X dbquickbrowser/internal/license.PublicKeyBase64=<base64-from-keygen>" .
#    Desktop/Wails builds take the same -ldflags value.

# 4. Import ~/offline/trial-license.json in
#    Settings > Edition & Licence, then open
#    Activity History > Compliance Export: verify the hash chain,
#    preview counts, export a bundle, enable a schedule.
#    CLI: place the licence as license.json next to app.db (or set
#    $DBES_LICENSE_FILE) and run `dbes audit verify` /
#    `dbes audit export --out DIR`.
```

A build without the embedded public key, or with a missing/invalid/
expired licence, simply runs as Community: the audit log stays
readable and only export/verify are refused
(`professional_required`).
