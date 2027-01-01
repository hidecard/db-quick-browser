# Edition နှင့် licence — ဆုံးဖြတ်ချက် စာရွက်စာတမ်း

[English](EDITIONS.md) | **မြန်မာ**

အခြေအနေ — **ဆုံးဖြတ်ပြီးပါပြီ — open-core (Arkar Yan, 2026-12-17)**။
Phase 15 foundation ကို တည်ဆောက်ပြီးပါပြီ — edition/feature
registry (`internal/edition`)၊ offline Ed25519 licence
verification (`internal/license`)၊ Settings > Edition & Licence
နှင့် offline `tools/licensegen` tool တို့ဖြစ်သည်။ **ရှိပြီးသား
feature တစ်ခုကိုမှ gate မလုပ်ထားပါ** — v1.0.0 အထိ အရာအားလုံး
အခမဲ့ MIT အဖြစ် အမြဲတမ်း ဆက်ရှိသည် (§2)။ **ပထမဆုံး
Professional feature ကို repo ထဲတွင် ထုတ်ပြီးပါပြီ — Audit Export
& Compliance** (`audit-export`၊ `pro/` ထဲတွင် source-available၊
MIT မဟုတ် — §4.1) ဖြစ်ပြီး audit log + hash chain က Community/MIT
အဖြစ် licence မလိုဘဲ ဖတ်နိုင်ဆဲဖြစ်သည်။ Phase 14 (Team) ကို
လောလောဆယ် ကျော်ထားသည်။ Price၊ production signing key နှင့်
private-repo ဆုံးဖြတ်ချက်များ ကျန်သေးသောကြောင့် (§8) ဘာမှ
မရောင်းသေးပါ။ ကိုယ်ပိုင် key ဖြင့် trial စမ်းနည်းကို §9 တွင်
ထားသည်။

နောက်ခံ — Database Engineering Studio v1.0.0 (2026-12-17) သည်
public ဖြစ်ပြီး MIT licence ဖြင့် ထုတ်ထားသည် (`LICENSE`၊
Copyright (c) 2026 Arkar Yan (hidecard))။ `TODO.md` ထဲက
Phase 14 (Team Collaboration) နှင့် Phase 15 (Licensing &
Distribution) တို့သည် မဆောက်ရသေးသော phase နှစ်ခုဖြစ်ခဲ့ပြီး
ဤစာရွက်စာတမ်းသည် Phase 15 ဆုံးဖြတ်ချက် input ဖြစ်သည်။
Migration နှင့် pipeline feature များ မဆောက်ရသေးချိန်က ရေးခဲ့သော
`docs/STUDIO_SPEC.md` §10.3 ၏ framing ကို အစားထိုးသည် — ၎င်းတို့ကို
MIT ဖြင့် ထုတ်ပြီးပါပြီ (§2 ကိုကြည့်ပါ)။

---

## အကျဉ်းချုပ်

- v1.0.0 အထိ ထုတ်ပြီးသမျှ (Migration Studio၊ Pipelines၊ Testing
  Studio၊ Backup၊ CLI အကုန်) သည် MIT ဖြင့် ထုတ်ပြီးသားဖြစ်သည်။
  ပြန်သိမ်း၍ မရပါ။ မည်သူမဆို အခမဲ့ သုံး၊ ပြင်၊ ပြန်ဖြန့်နိုင်ပြီး
  fork လုပ်ထားသူများလည်း ထိုအခွင့်အရေး ဆက်ရှိနေမည်။
- ရွေးချယ်စရာ ၃ ခု ရှိသည် — (၁) MIT အတိုင်း ဆက်ထားပြီး
  support/services ဖြင့် ဝင်ငွေရှာခြင်း၊ (၂) Open-core — လက်ရှိ
  app ကို MIT ဆက်ထား၊ အနာဂတ် Team/Professional feature အသစ်များ
  ကိုသာ သီးခြား အခကြေးငွေ module အဖြစ် ထားခြင်း၊ (၃) အနာဂတ်
  version များကို source-available (ဥပမာ BSL) ပြောင်းခြင်း။
- Arkar Yan ဆုံးဖြတ်ချက် (2026-12-17) — **(၂) Open-core** ကို ရွေးပြီး
  foundation (registry + offline licence verify + Settings UI)
  တည်ဆောက်ပြီးပြီ။ ပထမဆုံး Professional feature **Audit Export &
  Compliance** ကို `pro/` ထဲမှာ source-available (MIT မဟုတ်)
  အဖြစ် ထုတ်ပြီးပြီ (§4.1) — audit log နှင့် hash chain က
  Community/MIT အဖြစ် licence မလိုဘဲ ဖတ်နိုင်ဆဲပါ။ Price၊
  production signing key၊ private repo ဆုံးဖြတ်ရန် ကျန်သည် (§8)။
  ကိုယ်ပိုင် key ဖြင့် trial စမ်းနည်းကို §9 မှာ ထားသည်။
  SignPath/Flathub ကိစ္စ §5 အတိုင်း သတိထားရမည်။
- Safety feature များ (read-only lock၊ SQL preview၊ audit log၊
  backup verify၊ security fix) ကို မည်သည့်အခါမျှ အခကြေးငွေ
  နောက်တွင် မထားသင့်ပါ။
- ကျန်ဆုံးဖြတ်ချက် checklist ကို §8 တွင် ထားသည်။

---

## 1. ရွေးချယ်စရာ သုံးခု

| | A. Open MIT (ဆက်ထား) | B. Open-core | C. Source-available ပြန်ပြောင်း |
|---|---|---|---|
| အနာဂတ် code အတွက် licence | MIT၊ ယနေ့အတိုင်း | Core က MIT ဆက်ရှိ၊ Professional/Team module အသစ်များ proprietary | Product တစ်ခုလုံး version အသစ်များအတွက် ဥပမာ BSL / Elastic ပုံစံ စည်းမျဉ်းသို့ ပြောင်း |
| အသုံးပြုသူများ ဘာအတွက် ပေးရသနည်း | Support၊ services၊ training၊ hosted extra များ (ရွေးချယ်နိုင်) | Proprietary module အတွက် seat များ | Production သုံးခြင်း / seat များ၊ licence အသစ်အတိုင်း |
| Licence/activation code လိုအပ်မှု | မလိုပါ | လိုသည် — offline လက်မှတ်ပါ licence (§6) | လိုသည်၊ ထို့အပြင် licence စာသား အတည်ပြုမှု ရပ်တည်ချက် |
| Community / fork အန္တရာယ် | အနည်းဆုံး၊ contribution များ ရိုးရှင်းဆဲ | အလယ်အလတ်၊ နယ်နိမိတ် အငြင်းပွားမှုများ ("ဒါက ဘာလို့ အခကြေးငွေလဲ") | အများဆုံး၊ v1.0.0 MIT fork က သင်မပါဘဲ တရားဝင် ဆက်သွားနိုင်သည် |
| ဖြန့်ချိမှုအပေါ် သက်ရောက်မှု | SignPath အခမဲ့ OSS signing ဆက်ရနိုင်သည်၊ Flathub source-build လမ်းကြောင်း ပွင့်ဆဲ | လက်မှတ်ထိုးမည့် binary ထဲတွင် proprietary module မပါရပါ၊ မဟုတ်လျှင် SignPath အရည်အချင်း ဆုံးရှုံးသည် (§5 ကိုကြည့်ပါ)၊ Flathub က MIT core ကိုသာ ထုတ်နိုင်သည် | SignPath အခမဲ့ signing ဆုံးရှုံးသည် (OSI မဟုတ်၊ proprietary အစိတ်အပိုင်းများ)၊ Flathub သည် စည်းမျဉ်းများက ပြန်ဖြန့်ခြင်းနှင့် source build ကို ခွင့်ပြုမှသာ ဖြစ်နိုင်သည် — licence အလိုက် စစ်ပါ |
| ယနေ့ ဝင်ငွေ လက်တွေ့ကျမှု | နည်းသော်လည်း တကယ်ရှိသည် (support/training)၊ licence overhead သုည | လူတွေ ပေးချင်မည့် team feature တစ်ခု တကယ် ဆောက်ပြီး ရောင်းနိုင်မှသာ | ပြောင်းလဲစရာ ရှိပြီးသား အသုံးပြုသူအခြေခံ ရှိမှသာ — လက်ရှိ မရှိသေးပါ |
| ပြန်လှည့်၍ ရနိုင်မှု | နောက်ပိုင်း လုံးဝ ပြန်လှည့်နိုင်သည် (*အနာဂတ်* feature များအတွက် B ဆက်ဖြစ်နိုင်သည်) | Customer/licence များ ရှိလာပြီးလျှင် ပြန်လှည့်ရန် ခက်သည် | ယုံကြည်မှုအရ လက်တွေ့တွင် တစ်လမ်းသွား၊ တရားဝင် ပြန်ပြောင်း၍ ရလျှင်ပင် |

## 2. ရိုးသားသော သတိပေးချက် — v1.0.0 ကို ပြန်သိမ်း၍ မရပါ

v1.0.0 အထိ ထုတ်ပြီးသမျှသည် ၎င်းကို ရရှိထားသူတိုင်းအတွက်
ပြန်သိမ်း၍မရသော MIT licence ဖြစ်သည်။ `STUDIO_SPEC.md` §10.3 က
Professional လျာထားချက်များဟု တစ်ချိန်က စိတ်ကူးခဲ့သော feature
များလည်း ပါဝင်သည် — ၎င်းတို့ကို open product ထဲတွင် ထုတ်ပြီးပါပြီ —

- Migration Studio + schema comparison (Phase 5+6)
- Data Studio + Performance Analyzer (Phase 7+8)
- Data Engineering pipeline များ + Testing Studio (Phase 9+10)
- Backup & Restore၊ Projects၊ CLI & Automation (`dbes`)
  (Phase 11–13)
- Schema Designer၊ SQL Studio၊ connection/explorer၊ Explore tool
  များ၊ Redis/MongoDB browser များ၊ Oracle၊ read-replica routing၊
  plugin များ

ရှင်းလင်းစွာ ဖော်ပြရမည့် အကျိုးဆက်များ —

1. **မည်သည့် edition ကမျှ အထက်ပါတို့ကို ပြန် gate မလုပ်ရပါ။**
   ရှိပြီးသား MIT feature တစ်ခုကို နောက် version တွင် licence
   နောက်သို့ ထားခြင်းက ၎င်းကို v1.0.0 မှ မဖယ်ရှားပါ၊
   အသုံးပြုသူများက ပြန်သိမ်းခြင်းဟု မှန်ကန်စွာ ဖတ်ကြမည်။
   v1.0.0 ၏ fork တစ်ခုက ၎င်းကို အခမဲ့ တရားဝင် ဆက်ထုတ်နိုင်သည်။
2. **တကယ် အသစ်ဖြစ်သော စွမ်းရည်** — မရှိသေးသော code — သာလျှင်
   အခကြေးငွေ edition ထဲတွင် ရှိနိုင်သည်။ §4 တွင် လျာထားချက်များ
   စာရင်းပြုထားသည်။ ရှင်းရှင်းလင်းလင်း အသစ်မဟုတ်သော မည်သည့်အရာမဆို
   MIT core ထဲတွင် ရှိရမည်။
3. Contributor များ၏ အတိတ် code သည်လည်း MIT ဖြစ်သည်။ အနာဂတ်
   proprietary module တစ်ခုသည် MIT မျှော်လင့်ချက်ဖြင့် ပြုလုပ်ခဲ့သော
   community contribution များကို တိတ်တဆိတ် မစုပ်ယူရပါ။
   ရွေးချယ်မှု B ကို ရွေးလျှင် module နယ်နိမိတ်နှင့် contribution
   စည်းမျဉ်းများ (ဥပမာ core အတွက် CLA၊ သို့မဟုတ် module ကို
   100% first-party ထားခြင်း) ကို module မရှိခင် ဆုံးဖြတ်ရမည်။
4. **အမည်/trademark** သည် code licence နှင့် သီးခြားဖြစ်သည်။ MIT က
   code အခွင့်အရေးပေးပြီး brand အခွင့်အရေး မပေးပါ။ Fork တစ်ခုက
   code ကို သုံးနိုင်သော်လည်း မိမိကိုယ်ကို တရားဝင် Database
   Engineering Studio ဟု မတင်ပြသင့်ပါ။ Edition များ ဖြစ်လာလျှင်
   trademark မှတ်ချက်တိုတစ်ခုက code licence ကို မထိဘဲ ၎င်းကို
   ကာကွယ်ပေးသည်။

## 3. ရွေးချယ်မှုတိုင်းတွင် အခမဲ့ ဆက်ရှိရမည့်အရာများ (ညှိနှိုင်း၍မရ)

၎င်းတို့သည် safety/trust feature များဖြစ်သည်။ တစ်ခုခုကို gate
လုပ်ခြင်းက product ၏ အဓိက ကတိ ("safe-by-default") ကို
ပျက်စီးစေမည်ဖြစ်ပြီး ယခုပင် စာဖြင့် ပယ်ချထားသင့်သည် —

- Read-only profile lock များ (UI၊ backend၊ session layer များ)
- SQL preview / confirm flow များ၊ typed confirmation များ၊
  audit log
- Backup ဖန်တီးခြင်း၊ checksum/integrity verification၊ restore
- Security fix များနှင့် data-loss bug fix များ၊ အသုံးပြုသူတိုင်းအတွက်၊
  အမြန်
- အသုံးပြုသူ၏ ကိုယ်ပိုင် data နှင့် project file များ import/export
  (format ဖြင့် lock-in မရှိ)
- v1.0.0 တွင် ရှိသော `dbes` CLI surface

## 4. အနာဂတ် feature မည်သည်တို့ Professional / Team ဖြစ်နိုင်သနည်း

မဆောက်ရသေးသော စွမ်းရည်သာဖြစ်ပြီး ရွေးချယ်မှု B ကို နောက်မှ
ရွေးမှသာဖြစ်သည်။ ဤ product အတွက် ဖြစ်နိုင်ခြေ အစဉ်အတိုင်း
အကြမ်းဖျင်း —

**Team (သဘာဝကျသော အခကြေးငွေ tier — Phase 14 နယ်မြေ) —**

- Self-hosted team server — မျှဝေ project/connection metadata၊
  မျှဝေ SQL collection များ၊ activity feed
- Schema/migration **review + approval workflow** (ဒုတိယလူက
  production migration ကို အတည်ပြုသည် — ရှိပြီးသား single-user
  typed confirm အပေါ်တွင် governance layer အသစ်၊ typed confirm က
  အခမဲ့ ဆက်ရှိသည်)
- Role များ (Owner / Admin / Engineer / Developer / Viewer) နှင့်
  organisation policy — ဥပမာ "production connection များသည်
  အတည်ပြုချက်မရှိလျှင် read-only" ကို ဗဟိုမှ အတည်ပြုခြင်း
- ဗဟိုပြု audit export (SIEM/syslog/JSON stream) နှင့် retention
- SSO (OIDC/SAML)၊ SCIM provisioning၊ အတင်းအကျပ် MFA policy

**Professional (single-user စွမ်းအား/governance) —**

- Managed deployment pack — config ကြိုထည့်ထားသော silent
  MSI/pkg/deb၊ managed update channel၊ fleet licence reporting
- Compliance report pack များ (ရှိပြီးသား audit/backup/test data
  အပေါ် တည်ဆောက်ထားသော scheduled evidence export များ —
  *reporting pack* က အသစ်ဖြစ်ပြီး အောက်ခံ data က အခမဲ့
  ဆက်ရှိသည်) — **ပထမဆုံး ထုတ်ပြီးပြီ၊ Audit Export & Compliance
  အဖြစ် (§4.1)**
- SLA ပါသော priority support၊ onboarding/training၊ migration
  consulting — service များ၊ ရွေးချယ်မှု A အောက်တွင် ယနေ့
  ရောင်းနိုင်သည်

**အခကြေးငွေ gate အဖြစ် ရှင်းလင်းစွာ မထောက်ခံသောအရာများ** —
database driver အသစ်များ (adoption driver ဖြစ်ပြီး MIT အိမ်နီးချင်း
များဘေးတွင် proprietary သန့်ရှင်းအောင် ထားရန် တစ်ခုချင်း ခက်သည်)၊
performance fix များ၊ theme များ၊ သို့မဟုတ် ရှိပြီးသား ကန့်သတ်ချက်
များ၏ "unlimited" version များ။ အခမဲ့ core အပေါ် အတုအယောင်
ကန့်သတ်ချက်များ (connection အရေအတွက်၊ row cap များ) သည်
စိတ်ဓာတ်အရ ပြန်သိမ်းခြင်းဖြစ်သည်။

### 4.1 ထုတ်ပြီးပြီ — Audit Export & Compliance (`audit-export`)

ပထမဆုံး Professional module ဖြစ်ပြီး `pro/auditexport` ထဲတွင်
`pro/LICENSE` အောက်တွင် source-available အဖြစ်
အကောင်အထည်ဖော်ထားသည် (commercial၊ MIT မဟုတ်၊ အကဲဖြတ်ရန်အတွက်
ဖတ်ခြင်းနှင့် build လုပ်ခြင်းကို ခွင့်ပြုပြီး production/commercial
သုံးခြင်းအတွက် `audit-export` အခွင့်အရေးပါသော licence လိုသည်) —

- **Community/MIT (အခမဲ့၊ licence မလို)** — audit log ကိုယ်တိုင်၊
  ၎င်း၏ SHA-256 hash chain နှင့် OS-actor မှတ်တမ်းတင်ခြင်း
  (schema v17၊ v17 မတိုင်မီ entry များကို pre-chain ဟု ရိုးသားစွာ
  report လုပ်ပြီး နောက်မှ ပြန်မဖြည့်ပါ)၊ Activity History
  ကြည့်ရှုခြင်းနှင့် export status/preview count များ။
- **Professional (licence လို)** — hash-chain verification
  (tamper/gap ရှာဖွေခြင်း)၊ filter ဖြင့် compliance export bundle
  များ (HTML report + CSV + JSON + file အလိုက် hash နှင့် manifest
  hash ပါသော `manifest.json`၊ secret များကို အမြဲ redact လုပ်ပြီး
  SQL literal များကို ရွေးချယ် redact လုပ်နိုင်)၊ retention pruning
  ပါသော scheduled daily/weekly export များနှင့်
  `dbes audit export|verify` CLI verb များ။
- UI — Activity History > Compliance Export panel (Community က
  count + upsell ကို မြင်ရပြီး အခွင့်အရေးရှိသူများက
  filter/preview/export/verify/schedule ရသည်)။ Settings >
  Edition & Licence က licence ကို import လုပ်သည်။
- Licence မရှိလျှင် gate လုပ်ထားသော call များက AppError
  `professional_required` ပြန်ပေးပြီး (CLI က exit 3) log ကို
  လုံးဝ မထိပါ။

## 5. ဖြန့်ချိမှုနှင့် ဆက်နွယ်မှု (ဤဆုံးဖြတ်ချက် သီးခြားမဟုတ်ရခြင်း)

- **SignPath အခမဲ့ OSS signing** (`docs/PACKAGING.md` §6 ကိုကြည့်ပါ)
  သည် commercial dual-licensing **မပါသော** OSI အတည်ပြု licence
  နှင့် လက်မှတ်ထိုးမည့် project ထဲတွင် **proprietary အစိတ်အပိုင်း
  မရှိခြင်း** ကို လိုအပ်သည်။ ရွေးချယ်မှု B အောက်တွင် အခမဲ့
  Community build သည် proprietary code သုည ပါဝင်ပြီး အစီအစဉ်က
  SignPath ၏ စည်းမျဉ်းများကို ဆက်လက် ပြည့်မီမှသာလျှင်
  လက်မှတ်ထိုး၍ ရနိုင်သည် — ၎င်းကို မှီခိုမီ SignPath နှင့်
  အတည်ပြုရန် လိုသည်။ ပေါင်းစပ် "Pro" binary တစ်ခုအတွက်
  အခကြေးငွေ signing (Azure Trusted Signing / OV certificate)
  လိုမည်။
- **Flathub** သည် source-available app များကို source မှ လုံးဝ
  build လုပ်ရန် လိုအပ်သည်။ Proprietary module တစ်ခုသည်
  Flathub build ထဲတွင် မရှိနိုင်ပါ။ MIT core ကတော့ A သို့မဟုတ် B
  အောက်တွင် ရှိနိုင်သည်။
- **Package manager များ** (Homebrew tap၊ Scoop၊ Winget၊ AUR) က
  နှစ်ခုလုံးကို သယ်ဆောင်နိုင်သော်လည်း အခကြေးငွေ artefact
  တစ်ခုချင်းစီက `docs/PACKAGING.md` ထဲက manifest/signing/
  update-channel အလုပ်ကို နှစ်ဆဖြစ်စေသည်။

## 6. Offline licence design (အကောင်အထည်ဖော်ပြီးသော foundation၊ 2026-12-17)

Design ပန်းတိုင်များ၊ product ၏ local-first သဘာဝနှင့် ကိုက်ညီသည် —
**မဖြစ်မနေ cloud မရှိ၊ phone-home မရှိ၊ offline သုံးခြင်းကို
ပျက်စေသော DRM မရှိ။**

- **လက်မှတ်ပါ licence file** — JSON စာရွက်စာတမ်းအသေး (licensee၊
  edition၊ seat အရေအတွက်၊ ထုတ်ပေးရက်/သက်တမ်းကုန်ရက်၊
  အခွင့်အရေးရ version အပိုင်းအခြား၊ licence ID) ကို **Ed25519**
  ဖြင့် လက်မှတ်ထိုးထားသည်။ App က public key ကို ထည့်သွင်းထားပြီး
  local တွင် verify လုပ်သည်။ Private key သည် offline signing
  machine/HSM မှ ဘယ်တော့မှ မထွက်ဘဲ CI ထဲတွင် ဘယ်တော့မှ မရှိပါ။
- **Activation = file ထားခြင်း** — အသုံးပြုသူက file ကို Settings
  သို့မဟုတ် သိရှိထားသော folder ထဲသို့ ထည့်သည်။ Air-gapped
  အလုပ်လုပ်သည်။ ရွေးချယ်နိုင်သော online activation သည်
  အဆင်ပြေမှုအတွက် ရှိနိုင်သော်လည်း ဘယ်တော့မှ မဖြစ်မနေ မဖြစ်ရပါ။
- **Seat model** — အမည်ပါ အသုံးပြုသူ seat များ၊ လက်မှတ်ပါ file
  ထဲက အရေအတွက်ဖြင့် honour-based ဖြစ်သည်။ Team licence file
  တစ်ခုကို team သို့ မျှဝေနိုင်သည်။ Hardware fingerprinting မရှိပါ
  (VM များ၊ rebuild များ၊ privacy ကို ပျက်စေသည်)။
- **Grace + perpetual fallback** — သက်တမ်းကုန်ခြင်းက *version
  အသစ်* အခွင့်အရေးကို ရပ်တန့်ပြီး သုံးခြင်းကို မရပ်ပါ — သက်တမ်း
  အတွင်း ထုတ်သော version များ အမြဲ ဆက်အလုပ်လုပ်သည်
  (perpetual fallback)၊ ရက် 30–90 grace ကာလနှင့် app ထဲတွင်
  ရှင်းလင်းသော အကြောင်းကြားချက်ဖြင့်၊ အလုပ်အလယ်တွင် hard
  lockout ဘယ်တော့မှ မရှိဘဲ အသုံးပြုသူ၏ ကိုယ်ပိုင် data/project
  များကို ဘယ်တော့မှ မပိတ်ပါ။
- **Clock tolerance** — ကျိုးကြောင်းဆီလျော်သော clock skew ကို
  ခံနိုင်သည်။ Anti-tamper လက်နက်ပြိုင်ပွဲ မရှိပါ။ Revocation
  လိုအပ်လျှင် (leak ဖြစ်သော key များ) နောက် release များတွင်
  ပါသော denylist ဖြင့် လုပ်သည် — version အဟောင်းများကို
  revoke လုပ်၍ မရကြောင်း လက်ခံခြင်းသည် offline ၏ ရိုးသားသော
  ဈေးနှုန်းဖြစ်သည်။
- **Privacy** — licence verification က ဘယ်ကိုမှ ဘာမှ မပို့ပါ။
  အနာဂတ် telemetry တစ်ခုခုသည် opt-in ဖြစ်ပြီး သီးခြားဖြစ်သည်။
- **Trial** — တောင်းဆိုမှုအပေါ် ထုတ်ပေးသော အချိန်ကန့်သတ်
  လက်မှတ်ပါ trial file၊ သို့မဟုတ် Team module ၏ built-in ရက် 30
  trial — ထိုအချိန်တွင် ဆုံးဖြတ်ပါ။ အကဲဖြတ်ရန် account wall မရှိပါ။
- **နယ်နိမိတ် သန့်ရှင်းမှု** — proprietary module ကို သီးခြား
  private repo ထဲတွင် ထားပြီး သတ်မှတ်ထားသော interface ဖြင့်
  load လုပ်သည်။ MIT core သည် ၎င်းမပါဘဲ လုံးဝ build၊ test၊
  ship လုပ်နိုင်ရမည် (Community build အတွက် SignPath/Flathub
  လမ်းကြောင်းများ ပွင့်နေစေသည်မှာလည်း ၎င်းပင်ဖြစ်သည်)။
  *လက်ရှိအခြေအနေ* — ပထမဆုံး module သည် `pro/` အောက်တွင် repo
  ထဲ၌ ရှိသည် (source-available၊ `pro/LICENSE`)၊
  `internal/edition` registry နောက်ကွယ်တွင်ဖြစ်သည်။ ၎င်းကို
  private repo သို့ ရွှေ့ခြင်းနှင့် module မပါသော Community build
  variant ထုတ်လုပ်ခြင်းသည် ပွင့်လင်းသော ဆုံးဖြတ်ချက်အဖြစ်
  ဆက်ရှိနေပြီး (§8) SignPath/Flathub အတွက် အရေးကြီးသည် (§5)။

Design အတိုင်း အကောင်အထည်ဖော်ထားပြီး တမင် ရိုးရှင်းစေမှု
တစ်ခုရှိသည် — သက်တမ်းကုန်သော licence သည် Community သို့
ချက်ချင်း ပြန်ကျသည် (grace/perpetual fallback ကို ပထမဆုံး
အခကြေးငွေ feature ရှိလာသောအခါ ထည့်နိုင်သည် — ရှိပြီးသား MIT
feature များ မည်သို့ပင်ဖြစ်စေ မထိခိုက်ပါ)။ Mechanics —

- `internal/license` က Ed25519 လက်မှတ်နှင့် သက်တမ်းကို local
  တွင် verify လုပ်သည်။ Public key ကို build time တွင်
  `-ldflags -X dbquickbrowser/internal/license.PublicKeyBase64=...`
  ဖြင့် ထည့်သွင်းသည်။ Community/dev build များတွင် key မပါဘဲ
  အမြဲ Community အဖြစ် run သည်။
- `tools/licensegen keygen|sign` သည် Arkar Yan ၏ offline tool
  ဖြစ်သည် — key pair ကို ဖန်တီးပြီး (private key file 0600၊
  overwrite ကို ငြင်းသည်) လက်မှတ်ပါ licence file များ
  ထုတ်ပေးသည်။ Private key သည် git သို့မဟုတ် CI ထဲသို့
  ဘယ်တော့မှ မဝင်ရပါ။ Production key pair မရှိသေးပါ — ၎င်းကို
  ထုတ်လုပ်ပြီး backup ယူခြင်းသည် Arkar Yan ၏ လုပ်ဆောင်ချက်ဖြစ်သည်
  (§8)။
- `internal/edition` သည် extension နယ်နိမိတ်ဖြစ်သည် — Community
  feature များ အမြဲ သုံးနိုင်သည်။ အနာဂတ် module တစ်ခုက feature
  အသစ်များ register လုပ်ပြီး ၎င်းတို့အတွက် module + licence
  အခွင့်အရေး လိုသည်။ Community feature တစ်ခုကို shadow လုပ်သော
  module register လုပ်ခြင်းကို code ထဲတွင် ပယ်ချသည်။
- Settings > Edition & Licence က edition/licensee/seat/
  သက်တမ်းကုန်ရက်ကို ပြပြီး licence file ကို import လုပ်ကာ
  ဖယ်ရှားနိုင်သည်။ မမှန်/သက်တမ်းကုန်လျှင် အကြောင်းရင်းကို ပြပြီး
  Community အဖြစ် ဆက်ရှိသည်။

## 7. ဆုံးဖြတ်ထားသော ဦးတည်ချက်၊ ဈေးနှုန်းနှင့် channel များ (အကြမ်းဖျင်း)

Arkar Yan က 2026-12-17 တွင် **open-core** ကို ရွေးခဲ့ပြီး Phase 14
(Team) ကို လောလောဆယ် ကျော်ထားသည်။ အထက်ပါ foundation ကို
တည်ဆောက်ပြီးဖြစ်ပြီး ပထမဆုံး Professional feature (Audit Export &
Compliance၊ §4.1) ကို အကောင်အထည်ဖော်ပြီးသော်လည်း price၊
production key သို့မဟုတ် sales channel မဆုံးဖြတ်ရသေးသောကြောင့်
(§8) ယနေ့ ရောင်းနိုင်သောအရာ မရှိပါ။ ပွင့်လင်းသော ရွေးချယ်မှုများ —

**ရွေးချယ်ရန် ဈေးနှုန်း model များ (မဆုံးဖြတ်ရသေး) —**

| Model | ပုံစံ | မှတ်ချက်များ |
|---|---|---|
| Seat တစ်ခုလျှင် တစ်ကြိမ်တည်း | တစ်ကြိမ်ပေး၊ ထို major version အတွက် ရှည်/အမြဲ သက်တမ်းပါသော licence file | အရိုးရှင်းဆုံး offline ဇာတ်လမ်း၊ licence-file design နှင့် ကိုက်ညီသည်၊ major version အလိုက် upgrade ကြေး |
| နှစ်စဉ် subscription | Licence နှစ်တိုင်း သက်တမ်းကုန်၊ သက်တမ်းတိုးခြင်းက file အသစ် ထုတ်ပေးသည် | ထပ်တလဲလဲ ဝင်ငွေ၊ Community သို့ သက်တမ်းကုန် fallback က နာကျင်မှုကင်းရမည်၊ သက်တမ်းတိုး သတိပေးချက်များ လိုသည် |
| မြန်မာ local ဈေးနှုန်း | Local payment (ဥပမာ KBZPay/Wave) ဖြင့် MMK ဈေးနှုန်း နိမ့်နိမ့် + manual licence ထုတ်ပေးခြင်း | Local team များနှင့် ကိုက်ညီသည်၊ အသေးစား ပမာဏတွင် `licensegen` ဖြင့် manual ထုတ်ပေးခြင်း အဆင်ပြေသည် |
| နိုင်ငံတကာ ဈေးနှုန်း | အခွန်/VAT ကိုင်တွယ်သော merchant-of-record (ဥပမာ Paddle/Lemon Squeezy) မှတစ်ဆင့် USD | နိုင်ငံခြားသို့ အကြီးစား မရောင်းခင် လိုအပ်သည်၊ ၎င်းတို့က ရာခိုင်နှုန်း ယူသည် |

ညွှန်ပြချက် anchor များသာ (Arkar Yan သတ်မှတ်ရန်) — နှိုင်းယှဉ်နိုင်သော
DB tool များသည် professional tier များအတွက် တစ်နှစ်လျှင် seat
တစ်ခုကို USD 99–299 ခန့် ကောက်ခံသည်။ တစ်ကြိမ်တည်း licence ကို
နှစ်စဉ်နှုန်း၏ 2–3 ဆ ဈေးသတ်မှတ်လေ့ရှိသည်။ မြန်မာ local
ဈေးနှုန်းသည် နိုင်ငံတကာ ဈေးနှုန်း၏ အစိတ်အပိုင်းတစ်ခု ဖြစ်သင့်သည်။

**Sales channel များ** — တိုက်ရိုက် (website + manual/MoR checkout
+ email ဖြင့် licence file)၊ နောက်ပိုင်းတွင် reseller များ
ဖြစ်နိုင်သည်။ App store များသည် licence-file desktop software
အတွက် မကိုက်ညီပါ။ Support/training/consulting (EN/MY) ကို မည်သည့်
model အောက်တွင်မဆို ယခုမှစ၍ ရောင်းနိုင်သည်။

**တရားဝင် မှတ်ချက်များ —**

- MIT code က MIT ဆက်ရှိသည် — မည်သူမဆို v1.0.0 (နှင့် အနာဂတ်
  Community release များ) ကို fork လုပ်နိုင်သည်။ အခကြေးငွေ
  ပိုင်ဆိုင်မှုသည် module code အသစ် + support ဖြစ်ပြီး core ကို
  ထိန်းချုပ်ခြင်း မဟုတ်ပါ။
- "Database Engineering Studio" အမည်သည် trademark ကိစ္စဖြစ်ပြီး
  code licence နှင့် သီးခြားဖြစ်သည် — fork များက မိမိကိုယ်ကို
  တရားဝင် product ဟု မတင်ပြသင့်ပါ။ မရောင်းခင် repo ထဲတွင်
  trademark မှတ်ချက်တိုတစ်ခု ထောက်ခံထားသည်။
- Licence စည်းမျဉ်း စာရွက်စာတမ်း (seat များ၊ သက်တမ်း/fallback၊
  refund များ၊ တာဝန်ယူမှု) ကို ပထမဆုံး အရောင်းမတိုင်ခင်
  ရေးဆွဲရမည် — အခြား product တစ်ခုမှ ကူးယူခြင်း မဟုတ်ပါ။
  Software အရောင်း၏ မြန်မာ/နိုင်ငံတကာ အခွန် ကိုင်တွယ်မှုအတွက်
  local အကြံဉာဏ် လိုအပ်သည်။
- Contributor စည်းမျဉ်းများ — community contribution များ
  ရောက်လာလျှင် နယ်နိမိတ်အနီး code merge မလုပ်ခင် CLA နှင့် Pro
  module ကို 100% first-party ထားခြင်းအကြား ဆုံးဖြတ်ပါ (§2.3)။

## 8. Arkar Yan အတွက် ကျန်ရှိသော ဆုံးဖြတ်ချက်များ

Foundation ပြီးပြီ၊ ၎င်းတို့ ပွင့်လင်းဆဲဖြစ်ပြီး အစဉ်အတိုင်း
အကြမ်းဖျင်း —

1. [x] **ပထမဆုံး Professional feature** — Audit Export &
       Compliance (`audit-export`၊ §4.1)၊ `pro/` ထဲတွင်
       source-available ထုတ်ပြီးပြီ။ §4 မှ နောက် Professional/Team
       အရာများ မဆုံးဖြတ်ရသေးပါ။
2. [ ] Professional module အတွက် **private repo** (လက်ရှိ `pro/`
       အောက်တွင် repo ထဲ၌ရှိသည်) နှင့် ၎င်းကို link လုပ်သော
       build variant (Community build သည် SignPath/Flathub
       အတွက် module ကင်းရမည်၊ §5)။ ထိုအချိန်အထိ module ကင်းသော
       Community build ဟု မပြောပါနှင့်။
3. [ ] **Production signing key** — `tools/licensegen keygen` ကို
       offline run ပြီး private key ကို encrypt လုပ်ကာ နှစ်နေရာတွင်
       backup ယူ၍ public key ကို Professional build များထဲတွင်
       ထည့်သွင်းပါ။ Private key ပျောက်ဆုံးခြင်းက key အသစ် +
       licence အသစ်များ ထုတ်ပေးရမည်ဟု ဆိုလိုသည်။
4. [ ] **Price + model** — တစ်ကြိမ်တည်း နှင့် subscription၊ မြန်မာ
       နှင့် နိုင်ငံတကာ ဈေးနှုန်း၊ sales channel /
       merchant-of-record (§7)။
5. [ ] ပထမဆုံး အရောင်းမတိုင်ခင် **licence စည်းမျဉ်းများ +
       trademark မှတ်ချက်** ရေးဆွဲပါ။
6. [ ] ရှင်းလင်းစွာ ဖော်ပြသော **ကြေညာချက်** — core က MIT
       ဆက်ရှိသည်၊ ရှိပြီးသားအရာ မည်သည့်အရာမျှ paywall နောက်သို့
       မရွေ့ပါ၊ security fix များ အခမဲ့ ဆက်ရှိသည် (§3)။
7. [ ] ပေါင်းစပ် Pro binary ရှိလာပြီးလျှင် Community build အတွက်
       SignPath အရည်အချင်း အတည်ပြုပါ (§5)။

## 9. Trial အဆင့်များ (ကိုယ်ပိုင် key၊ အကဲဖြတ်ရန်)

Production key နှင့် price မရှိသေးချိန်တွင် (§8) Arkar Yan (သို့မဟုတ်
အကဲဖြတ်သူတစ်ဦး) က Audit Export & Compliance ကို throwaway key
ဖြင့် အစမှ အဆုံး trial စမ်းနိုင်သည်။ Private key ကို ဘယ်တော့မှ
commit မလုပ်ပါနှင့်၊ trial key ကို တကယ့် customer များအတွက်
မသုံးပါနှင့်။

```sh
# 1. Key pair ကို offline ထုတ်လုပ်ပါ (private key file က 0600 ဖြစ်ပြီး
#    overwrite ကို ငြင်းသည်၊ git/CI မှ ဝေးဝေးထားပါ)။
go run ./tools/licensegen keygen -out ~/offline/dbes-trial-key
#    Public key နှင့် အဆင့် 3 အတွက် -ldflags စာကြောင်းကို print လုပ်သည်။

# 2. Audit-export feature အခွင့်အရေးပါသော licence ကို လက်မှတ်ထိုးပါ။
go run ./tools/licensegen sign -key ~/offline/dbes-trial-key.private \
  -licensee "Trial" -edition professional -seats 1 \
  -expires 2027-12-17 -features audit-export \
  -out ~/offline/trial-license.json

# 3. Public key ထည့်သွင်းပြီး build လုပ်ပါ (keygen print လုပ်သော
#    တန်ဖိုးအတိအကျကို သုံးပါ)။
go build -ldflags "-X dbquickbrowser/internal/license.PublicKeyBase64=<base64-from-keygen>" .
#    Desktop/Wails build များက -ldflags တန်ဖိုး အတူတူပင် ယူသည်။

# 4. ~/offline/trial-license.json ကို
#    Settings > Edition & Licence တွင် import လုပ်ပြီး
#    Activity History > Compliance Export ကို ဖွင့်ပါ — hash chain ကို
#    verify လုပ်ပါ၊ count များ preview ကြည့်ပါ၊ bundle တစ်ခု
#    export လုပ်ပါ၊ schedule တစ်ခု enable လုပ်ပါ။
#    CLI — licence ကို app.db ဘေးတွင် license.json အဖြစ် ထားပါ
#    (သို့မဟုတ် $DBES_LICENSE_FILE သတ်မှတ်ပါ) ပြီး
#    `dbes audit verify` / `dbes audit export --out DIR` run ပါ။
```

ထည့်သွင်းထားသော public key မပါသော build၊ သို့မဟုတ်
မရှိ/မမှန်/သက်တမ်းကုန်သော licence ပါသော build သည် Community
အဖြစ် run ရုံသာဖြစ်သည် — audit log က ဖတ်နိုင်ဆဲဖြစ်ပြီး
export/verify ကိုသာ ငြင်းပယ်သည် (`professional_required`)။
