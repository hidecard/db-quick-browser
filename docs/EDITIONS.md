# Editions & licensing — decision document

Status: **decision pending (Smith)**. This document changes nothing:
no licence code, no feature gates, no repository or GitHub setting
changes. It exists so the choice is made deliberately, before any
future feature is placed on the wrong side of a boundary that cannot
be moved afterwards.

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
- အကြံပြုချက်: **(၁) ကို အခု ရွေးပါ။** အသုံးပြုသူ အရေအတွက်၊
  အဖွဲ့အစည်း တောင်းဆိုမှု သက်သေ မရှိသေးဘဲ licence စနစ်
  ဆောက်ခြင်းသည် အချိန်ကုန်ပြီး SignPath free signing
  (proprietary code ပါလျှင် မရပါ) နှင့် Flathub တင်ခွင့်ကိုပါ
  ထိခိုက်နိုင်သည်။ Team server ကဲ့သို့ feature အသစ် အမှန်တကယ်
  လိုအပ်လာမှသာ (၂) ကို ပြန်စဉ်းစားပါ။
- Safety feature များ (read-only lock, SQL preview, audit log,
  backup verify, security fix) ကို မည်သည့်အခါမျှ အခကြေးငွေ
  နောက်တွင် မထားသင့်ပါ။
- ဆုံးဖြတ်ရန် checklist ကို §8 တွင် ထားသည်။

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
  underlying data stays free)
- Priority support with an SLA, onboarding/training, migration
  consulting — services, sellable under option A today

**Explicitly not recommended as paid gates:** new database drivers
(adoption driver, and each one is hard to keep proprietary-clean
next to MIT neighbours), performance fixes, themes, or "unlimited"
versions of existing limits. Artificial limits on the free core
(connection counts, row caps) would be a take-back in spirit.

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

## 6. Offline licence design sketch (only if option B is chosen)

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
  paths open for the Community build).

This is a sketch, not a spec. Building it before there is a feature
worth licensing would be pure overhead.

## 7. Recommendation

**Stay fully open MIT now (option A).** Reasons, in order:

1. There is not yet proven demand to monetise: no user/team counts,
   no inbound "can we buy this" evidence in the repo record.
   Licence infrastructure without a buyer is cost, not revenue.
2. Everything valuable already shipped is MIT anyway (§2); the only
   sellable future asset is a Team layer that does not exist.
   Building it speculatively, behind a licence, before knowing if
   teams want it, inverts the order of evidence.
3. Option A keeps every distribution door open — SignPath free
   signing, Flathub, package managers — and those (signed,
   easy installs) are the current adoption bottleneck, not features.
4. A is reversible: B can still be chosen for genuinely new Team
   features later. C is the only option that burns trust that
   cannot be re-earned, and it converts nobody while adoption is
   still being built.

Monetisation available under A, when Smith wants it: paid support/
SLA, training (EN/MY), consulting/migration help, sponsorships, and
optional hosted extras that are services rather than code gates.
Revisit B when a concrete trigger fires (§8), not on a schedule.

## 8. Decision checklist for Smith

Answer in order; stop at the first "no".

1. [ ] Is there evidence of demand — users/teams asking for team
       features, support contracts, or procurement paperwork?
       If no → stay A, revisit when evidence appears.
2. [ ] Is the thing they want genuinely new (§4), not a v1.0.0
       feature (§2) or a safety feature (§3)? If no → it ships MIT.
3. [ ] Am I willing to run the business side: pricing, invoicing,
       tax, refunds, licence issuing, support SLA? If no → sell
       services under A instead.
4. [ ] Do I accept losing/confirming SignPath free signing for any
       combined binary, and budgeting paid signing if needed (§5)?
5. [ ] Module boundary decided before code: separate private repo,
       core builds without it, contributor terms written down (§2.3,
       §6)?
6. [ ] Licence terms drafted (seats, perpetual fallback, grace,
       refund) and reviewed — not copied from another product?
7. [ ] Announcement written that states plainly: core stays MIT,
       nothing existing moves behind a paywall, security fixes stay
       free for everyone (§3)?

If 1–7 are all yes, option B is a legitimate choice and §6 is the
starting sketch. Until then, the standing decision is **A: public
MIT, no licence code, no gates**.
