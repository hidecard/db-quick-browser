# Packaging နှင့် ဖြန့်ချိမှု — ပိုင်ရှင် အဆင့်များ

[English](PACKAGING.md) | **မြန်မာ**

Package manager များအတွက် manifest များသည်
[`packaging/`](../packaging/) ထဲတွင် ရှိသည်။ ၎င်းတို့တွင် လက်ရှိ
နောက်ဆုံး release ၏ တကယ့် version + sha256 တန်ဖိုးများ ပါဝင်ပြီး
(v1.1.5၊ 2026-12-28 v1.1.5 release ပြီးနောက် update လုပ်ထားသည်၊
manifest တိုင်းရှိ version စာကြောင်းများကို 2026-12-30 တွင် ပြန်စစ်ထားသည် —
အောက်က "သိရှိထားသော manifest ချို့ယွင်းချက်များ" တွင် ယခင် v1.1.0
audit ကို ကြည့်ပါ) release တိုင်းပြီးနောက်
နေရာတွင်ပင် update လုပ်သည် —

```bash
# vX.Y.Z ကို tag/release လုပ်ပြီးနောက် (CI က asset များ တွဲပေးသည်) —
scripts/update-packaging.sh --version X.Y.Z --dry-run   # preview
scripts/update-packaging.sh --version X.Y.Z             # နေရာတွင်ပင် update
```

Script သည် release ၏ `SHA256SUMS` asset ကို download လုပ်ပြီး
(GitHub API မရှိ၊ ထို့ကြောင့် rate limit မရှိ) manifest တိုင်းရှိ
version စာကြောင်းများ၊ download URL များနှင့် hash များကို
ပြန်ရေးသည် — ၎င်းတို့တွင် `__VERSION__` / `__SHA256_…__`
placeholder များ ဆက်ပါသည်ဖြစ်စေ၊ ယခင် release မှ ဖြည့်ပြီးသား
တန်ဖိုးများ ပါသည်ဖြစ်စေ ဖြစ်သည်။ Idempotent ဖြစ်သည် — version
အတူတူအတွက် ပြန် run လျှင် ဘာမှ မပြောင်းပါ။ Offline အခြားရွေးစရာ
များ — `--sha256sums FILE` (local SHA256SUMS) သို့မဟုတ်
`--assets-dir DIR` (local asset file များကို hash လုပ်ပါ)။

**Package identifier များ မပြောင်းလဲပါ** (`db-quick-browser`၊
`db-quick-browser-bin`၊ `dbqb` Homebrew formula၊
`hidecard.DBQuickBrowser`၊ `io.github.hidecard.DBQuickBrowser`) —
၎င်းတို့ကို အမြဲတမ်း အမည်ပြောင်းမည်လားဆိုသည်မှာ Smith ၏
ဆုံးဖြတ်ချက်ဖြစ်ပြီး (အောက်က ချို့ယွင်းချက် 3) manifest ပြင်ဆင်မှု
တစ်ခုက ကြိုတင် ဆုံးဖြတ်သင့်သောအရာ မဟုတ်ပါ။ 2026-12-17 တွင်
ပြောင်းလဲခဲ့သောအရာ — manifest တိုင်းသည် ယခု `dbes_*` CLI release
asset ကို download လုပ်ပြီး (deprecated `dbqb_*` alias asset ကို
မဟုတ်) `dbes` ကို အဓိက command အဖြစ် install လုပ်ကာ အကူးအပြောင်း
ကာလအတွင်း `dbqb` ကို alias (symlink/shim) အဖြစ် ဆက်ထားသည်။

**တင်သွင်းမှု အခြေအနေ (2026-12-30) — Scoop live ဖြစ်နေပြီး Winget PR
(microsoft/winget-pkgs #517777) ဖွင့်ထားသည် — validation အောင်ပြီး
Smith ၏ CLA သဘောတူညီချက်နှင့် moderator ကို စောင့်နေသည်။**
`packaging/` ထဲက ကျန်တာများ (Homebrew tap၊ AUR၊ Flatpak) ကို
တင်သွင်းမထားသေးပါ။ Account/repo များ ဖန်တီးခြင်း၊ PR အသစ်များ
ဖွင့်ခြင်းနှင့် signing အတွက် လျှောက်ထားခြင်းတို့သည်
ပိုင်ရှင်သာလုပ်နိုင်သော လုပ်ဆောင်ချက်များဖြစ်သည် — ၎င်းတို့ကို
အောက်တွင် စာရင်းပြုပြီး **[Smith သာ]** ဟု အမှတ်အသားပြုထားသည်။
မည်သည့် agent ကမျှ ထို တင်သွင်းမှုအတွက် Smith ၏ ရှင်းလင်းသော
ခွင့်ပြုချက်မရှိဘဲ မလုပ်သင့်ပါ။

Artefact များ၏ လက်ရှိအခြေအနေ (asset အမည်များသည် app အတွက်
`database-engineering-studio_<version>_*` ဖြစ်ပြီး
`.github/workflows/build.yml` အတိုင်းဖြစ်သည်) — Windows NSIS
installer + portable `.exe`၊ Linux `.tar.gz` + `.deb`၊ macOS
universal `.dmg` + app `.zip`၊ OS အလိုက် `dbes` CLI binary နှင့်
deprecated `dbqb` alias binary (release တစ်ခုစာ ဆက်ထား)၊ SPDX
SBOM တစ်ခုနှင့် `SHA256SUMS` — အားလုံး **unsigned** ဖြစ်သည်
(SmartScreen / Gatekeeper က ပထမဆုံး run တွင် သတိပေးသည်)။
SBOM asset ထဲတွင် tag ပါပြီး (`..._v1.1.5_sbom...`) အခြား asset
တိုင်းက bare version (`..._1.1.5_...`) သုံးကြောင်း သတိပြုပါ။
အန္တရာယ်မရှိသော်လည်း workflow ထဲတွင် တစ်ချိန်ချိန် ပုံမှန်ဖြစ်အောင်
လုပ်သင့်သည်။

## သိရှိထားသော manifest ချို့ယွင်းချက်များ — မည်သည့်နေရာသို့မျှ မတင်သွင်းခင် ပြင်ပါ

2026-12-17 တွင် `.github/workflows/build.yml` ထဲက v1.1.0 asset
အမည်များနှင့် တိုက်ဆိုင် အတည်ပြုထားသည်။ Manifest ရှစ်ခုလုံးတွင်
version `1.1.0`၊ `database-engineering-studio_*` download URL များ
နှင့် ပုံစံမှန်သော 64-hex sha256 တန်ဖိုးများ ပါဝင်ပြီး asset
မျှဝေသော manifest များအကြား hash များ ကိုက်ညီသည် (Linux
tarball + `dbes` Linux သည် AUR နှင့် Flatpak တွင် တူညီသည်)။
Hash အားလုံးကို 2026-12-17 တွင် live v1.1.0 `SHA256SUMS` release
asset နှင့် ပြန်လည် အတည်ပြုထားသည်။ အောက်က ချို့ယွင်းချက် 1၊ 2၊
4 နှင့် 5 ကို 2026-12-17 တွင် ပြင်ပြီးပြီ (binary/app အမည်များ ယခု
`database-engineering-studio`၊ placeholder comment များ ပြန်ရေး၊
Scoop description/shortcut update၊ CLI asset `dbqb_*` → `dbes_*`
ရွှေ့)။ 3 နှင့် 6 သည် မည်သည့် တင်သွင်းမှုမတိုင်ခင် ပွင့်လင်းသော
ဆုံးဖြတ်ချက်/အလုပ်အဖြစ် ဆက်ရှိသည် —

1. **[2026-12-17 ပြင်ပြီး] AUR + Flatpak က tarball ထဲတွင် မရှိသော
   binary တစ်ခုကို install လုပ်သည်။** Linux tarball ထဲတွင်
   `database-engineering-studio` ပါဝင်သော်လည်း (workflow —
   `tar -czf ... -C build/bin database-engineering-studio`)၊
   `packaging/aur/PKGBUILD` က `${srcdir}/db-quick-browser` ကို
   install လုပ်ပြီး Flatpak manifest က `db-quick-browser` ကို
   `/app/bin/db-quick-browser` အဖြစ် install လုပ်သည် (၎င်း၏
   `command:` လည်း ဖြစ်သည်)။ နှစ်ခုလုံး မအောင်မြင်မည် သို့မဟုတ်
   ဘာမှ မထုတ်မည်။ နှစ်ခုလုံးရှိ desktop entry/icon အမည်များသည်လည်း
   အမည်မပြောင်းခင်ကအတိုင်း ဖြစ်သည် (`build/linux/` ထဲတွင် ယခု
   `database-engineering-studio.desktop` ရှိသည်)။
2. **[2026-12-17 ပြင်ပြီး] Homebrew cask က app bundle အမည်ဟောင်းကို
   ညွှန်သည်။** `app "db-quick-browser.app"` — macOS zip ထဲတွင် ယခု
   `database-engineering-studio.app` ပါဝင်သည် (`wails.json`
   name/outputfilename နှင့် workflow ၏ `ditto` အဆင့်)။ `zap`
   path များနှင့် caveat စာသားသည်လည်း အမည်မပြောင်းခင်က
   ဖြစ်ပြီး တကယ့် bundle/data path များနှင့် ပြန်စစ်ရန် လိုသည်။
3. **Branding သည် နေရာတိုင်းတွင် အမည်မပြောင်းခင်ကအတိုင်း ဖြစ်သည်**
   (cask/formula `desc`၊ Scoop description/shortcut၊ Winget
   `PackageName`/description၊ AUR `pkgdesc`/desktop `Name`၊
   Flatpak app-id `io.github.hidecard.DBQuickBrowser`)။ Package
   *identifier* များသည် ဆက်လက်တည်ရှိမှုအတွက် ဆက်ရှိနိုင်သော်လည်း
   (`db-quick-browser`၊ `hidecard.DBQuickBrowser`) display
   အမည်/description များသည် ပထမဆုံး တင်သွင်းမှုမတိုင်ခင်
   Database Engineering Studio (အရင်က DB Quick-Browser) ဟု
   ပြောသင့်သည် — တင်သွင်းပြီးနောက် အမည်ပြောင်းခြင်းက များစွာ
   ပိုခက်သည် (Winget/AUR/Flathub identifier များသည် လက်တွေ့တွင်
   အမြဲတမ်းဖြစ်သည်)။
4. **[2026-12-17 ပြင်ပြီး] Manifest များက `dbes` မဟုတ်ဘဲ `dbqb` ကို
   ဆက်ထုတ်သည်။** Manifest အားလုံး (AUR၊ Flatpak၊ Homebrew
   formula၊ Scoop၊ cask နှင့် Winget က CLI asset ဘယ်တော့မှ
   မသယ်ဆောင်ခဲ့) သည် ယခု live `SHA256SUMS` မှ hash များဖြင့်
   `dbes_*` v1.0.0 asset များကို download လုပ်ပြီး `dbes` ကို
   အဓိက command အဖြစ် install လုပ်ကာ အကူးအပြောင်းကာလအတွင်း
   `dbqb` ကို alias symlink/shim အဖြစ် ဆက်ထားသည်။
   `scripts/update-packaging.sh` ၏ asset map သည် `dbes_*`
   ဖြစ်ပြီး (ကျန်ရှိသော `dbqb_*` asset အမည်များကို ဖြည့်ပြီးသည်
   ဖြစ်စေ template ဖြစ်စေ `dbes_*` သို့ ပြန်ရေးသည်) ထို့ကြောင့်
   နောက် release တစ်ခုတွင် alias asset ကို ဖယ်ရှားခြင်းက ၎င်းကို
   မပျက်စေပါ။ Package identifier များကို တမင် မပြောင်းဘဲ
   ထားခဲ့သည် — အထက်က မှတ်ချက်ကို ကြည့်ပါ။
5. **[2026-12-17 ပြင်ပြီး] ခေတ်နောက်ကျသော "PLACEHOLDER"
   comment/note များ။** Manifest header များတွင် ယခု ဥပမာ
   "PLACEHOLDERS: 1.0.0 and <real hash> are filled by..." ဟု
   ဖတ်ရပြီး Scoop note များက end user များကို hash များသည်
   placeholder များဟု ပြောသည်။ အလှအပအတွက်သာဖြစ်သော်လည်း
   Scoop note သည် အသုံးပြုသူ မြင်ရသည် — bucket ဖန်တီးသောအခါ
   ဖယ်ရှားပါ။
6. **Flatpak draft က ရှိသည့်အတိုင်း build လုပ်၍ မရပါ** — ၎င်းသည်
   `packaging/flatpak/` ထဲတွင် မရှိသော local
   `db-quick-browser.desktop` / `db-quick-browser.png` file များကို
   ရည်ညွှန်းပြီး AppStream metainfo မရှိဘဲ သက်တမ်းကုန်ပြီးသော
   GNOME runtime `47` ကို pin လုပ်ထားသည် — Flathub က EOL runtime
   များကို ပယ်ချသည် (အပိုင်း 5 ကိုကြည့်ပါ)။

---

## 1. Homebrew tap (macOS) — `packaging/homebrew/`

`Casks/db-quick-browser.rb` (desktop app) နှင့် `Formula/dbqb.rb`
(CLI၊ formula အမည် မပြောင်းလဲ၊ `dbes_*` asset ကို download လုပ်ပြီး
`dbes` + `dbqb` alias symlink install လုပ်သည်)။

1. **[Smith သာ]** `hidecard/homebrew-tap` ဟု အတိအကျ အမည်ပေးထားသော
   public GitHub repo တစ်ခု ဖန်တီးပါ (`homebrew-` prefix က
   `brew tap hidecard/tap` ကို အလုပ်လုပ်စေသည်)။
2. ထုတ်ပြီးသော version အတွက် `scripts/update-packaging.sh` ကို
   run ပြီးနောက် `packaging/homebrew/Casks/` နှင့်
   `packaging/homebrew/Formula/` ကို ထို repo ထဲသို့ ကူးပါ
   (path အတူတူ)။
3. အရင် အထက်က ချို့ယွင်းချက် 2 (app bundle အမည်) ကို ပြင်ပြီး
   local တွင် စမ်းပါ —
   `brew install --cask ./packaging/homebrew/Casks/db-quick-browser.rb`
   (ရနိုင်လျှင် `brew audit --cask` / `brew style` လည်း)။
4. `homebrew-tap` သို့ commit + push လုပ်ပါ။ ထို့နောက် အသုံးပြုသူ
   များက run သည် —
   `brew tap hidecard/tap && brew install --cask db-quick-browser`
   (နှင့်/သို့မဟုတ် `brew install dbqb`၊ ၎င်းက `dbes` command ကို
   install လုပ်သည်)။
5. Release တိုင်းတွင် — update script ကို ပြန် run ပါ၊ file နှစ်ခုကို
   အပေါ်မှ ကူးပါ၊ commit လုပ်ပါ။ (ရွေးချယ်နိုင် နောက်ပိုင်း — tap
   repo ထဲက version/sha256 ကို အလိုအလျောက် bump လုပ်သော GitHub
   Action တစ်ခု။)
6. မှတ်ချက် — app ကို sign + notarize မလုပ်ရသေးချိန်အထိ (အပိုင်း 7)
   right-click → Open အကြောင်း cask caveat ဆက်ရှိသည်။ Homebrew
   core (`homebrew-cask`) တင်သွင်းမှုသည် သီးခြား၊ ပိုမို တင်းကျပ်သော
   လုပ်ငန်းစဉ်ဖြစ်ပြီး ယေဘုယျအားဖြင့် signed/notarized app များကို
   မျှော်လင့်သည် — personal tap ကို အရင် လုပ်ပါ။

## 2. Scoop bucket (Windows) — `packaging/scoop/db-quick-browser.json`

1. **[Smith သာ]** Bucket အတွက် public GitHub repo တစ်ခု ဖန်တီးပါ၊
   ဥပမာ `hidecard/scoop-bucket`၊ `bucket/` folder ပါဝင်သည်။
2. ဖြည့်ပြီးသော manifest ကို ထို repo ထဲက
   `bucket/db-quick-browser.json` သို့ ကူးပါ။ အသုံးပြုသူများက
   run သည် —
   `scoop bucket add hidecard https://github.com/hidecard/scoop-bucket`
   ထို့နောက် `scoop install db-quick-browser`။
3. Manifest တွင် `checkver` (GitHub) + `autoupdate` block များ
   ပါဝင်သောကြောင့် scoop ၏ excavator ပုံစံ autoupdate က ၎င်းကို
   bump လုပ်နိုင်သည်။ Hash များအတွက် release အလိုက် update
   script (သို့မဟုတ် Scoop ၏ `checkver -u`) ဆက်လိုအပ်သည်။
4. Scoop သည် portable `.exe` + `dbes.exe` ကို သုံးသည်
   (installer မရှိ၊ `dbqb` shim alias ကို `bin` ထဲတွင်
   ကြေညာထားသည်)၊ ၎င်းသည် Scoop ၏ portable-app model နှင့်
   ကိုက်ညီသည်။ URL များထဲက `#/database-engineering-studio.exe` /
   `#/dbes.exe` အမည်ပြောင်း fragment များသည် တမင်ဖြစ်ပြီး
   အလုပ်လုပ်သည်။ `checkver`/`autoupdate` က `dbes_*` asset ကို
   အမည်ပေးပြီးဖြစ်သောကြောင့် autoupdate က အမည်မပြောင်းဘဲ
   version + hash ကို bump လုပ်သည်။

## 3. Winget (Windows) — `packaging/winget/`

File သုံးခုပါ manifest အစုံ (`hidecard.DBQuickBrowser` version /
installer / locale.en-US)၊ NSIS installer၊ silent switch `/S`။

1. **[Smith သာ]** GitHub တွင် `microsoft/winget-pkgs` ကို fork
   လုပ်ပါ။
2. Placeholder များ ဖြည့်ပြီးနောက် file သုံးခုကို fork ထဲက
   `manifests/h/hidecard/DBQuickBrowser/<version>/` သို့ ကူးပါ။
3. ဖြစ်နိုင်လျှင် local တွင် validate လုပ်ပါ (Windows တွင်
   `winget validate --manifest <dir>`၊ သို့မဟုတ် `wingetcreate`)၊
   ထို့နောက် **[Smith သာ]** `microsoft/winget-pkgs` သို့ PR ဖွင့်ပါ။
   ၎င်းတို့၏ CI က package ကို sandbox ထဲတွင် install လုပ်ပြီး
   hash ကို စစ်သည် — installer URL သည် တည်ငြိမ်သော GitHub
   release asset ဖြစ်ရမည် (ဖြစ်သည်)။
4. ပထမဆုံး PR မတိုင်ခင် display အမည်ကို ဆုံးဖြတ်ပါ
   (ချို့ယွင်းချက် 3) — `PackageIdentifier:
   hidecard.DBQuickBrowser` ဆက်ရှိနိုင်သော်လည်း
   `PackageName`/description က Database Engineering Studio ဟု
   ပြောပြီးဖြစ်သင့်သည် — identifier များသည် အမြဲတမ်းဖြစ်ပြီး
   display စာသားသည် version အလိုက် ဖြစ်သည်။ NSIS installer က
   တကယ် per-user ဖြစ်ကြောင်းလည်း အတည်ပြုပါ (installer manifest
   ထဲက `Scope: user`)၊ Windows တွင် တစ်ကြိမ် install လုပ်ကြည့်ပါ။
   မကိုက်ညီမှုက ၎င်းတို့၏ sandbox validation ကို မအောင်မြင်စေမည်။
5. Unsigned installer များကို winget က လက်ခံသော်လည်း
   SmartScreen က အသုံးပြုသူများကို ဆက်သတိပေးသည်။ Signing
   (အပိုင်း 6) က ၎င်းကို ဖယ်ရှားသည်။
6. Version အသစ်တိုင်း = PR အသစ်တစ်ခု (သို့မဟုတ်
   `wingetcreate update`)။

## 4. AUR (Arch Linux) — `packaging/aur/PKGBUILD`

Binary package `db-quick-browser-bin` (prebuilt tarball + `dbqb`
alias symlink ပါသော `dbes`၊ `gtk3` + `webkit2gtk-4.1` အပေါ်
မှီခိုသည်)။

1. **[Smith သာ]** <https://aur.archlinux.org> တွင် AUR account
   တစ်ခု ဖန်တီးပြီး SSH public key ကို ထည့်ပါ။
2. မတင်သွင်းခင် — ချို့ယွင်းချက် 1 ကို ပြင်ပါ (tarball binary က
   `database-engineering-studio` ဖြစ်ပြီး `db-quick-browser`
   မဟုတ်ပါ)၊ icon install ကို ထည့်ပါ (PKGBUILD တွင် TODO ရှိသည် —
   icon + desktop file သည် ဤ repo ထဲက `build/appicon.png` /
   `build/linux/` မှ လာသည်၊ tag လုပ်ထားသော source tarball ကို
   အပို source အဖြစ် ထည့်ပါ)၊ package အမည်ကို ဆုံးဖြတ်ပါ
   (`db-quick-browser-bin` နှင့် `database-engineering-studio-bin`
   အမည်ပြောင်း — AUR အမည်များသည် တင်သွင်းပြီးလျှင် အမြဲတမ်း
   ဖြစ်သည်)၊ Arch ပေါ်တွင် စမ်းပါ — `makepkg -si` နှင့်
   `namcap PKGBUILD`။
3. **[Smith သာ]**
   `ssh://aur@aur.archlinux.org/db-quick-browser-bin.git` ကို clone
   လုပ်ပါ၊ `PKGBUILD` ကို ကူးပါ၊ `.SRCINFO` ထုတ်လုပ်ပါ
   (`makepkg --printsrcinfo > .SRCINFO`)၊ commit + push လုပ်ပါ။
4. Release အလိုက် — `pkgver` bump လုပ်ပါ၊ sha256sums refresh
   လုပ်ပါ (update script)၊ `.SRCINFO` ပြန်ထုတ်လုပ်ပါ၊ push လုပ်ပါ။
   `-bin` suffix ပါသော AUR package များသည် prebuilt binary
   များအတွက် ပုံမှန်ဖြစ်သည်။ Source မှ `db-quick-browser`
   PKGBUILD သည် နောက်ပိုင်း ထည့်နိုင်သော အရာတစ်ခု ဖြစ်နိုင်သည်။

## 5. Flatpak / Flathub — `packaging/flatpak/`

Draft manifest `io.github.hidecard.DBQuickBrowser.yml` (GNOME
runtime၊ Linux tarball ကို ပြန် pack လုပ်သည်)။

1. အရင် draft ကို ပြီးအောင်လုပ်ပါ — ချို့ယွင်းချက် 1 နှင့် 6 ကို
   ပြင်ပါ (binary အမည်၊ ပျောက်နေသော desktop/icon file များ)၊
   AppStream metainfo ထည့်ပါ (app-id သို့ အမည်ပြောင်းပြီး၊
   metadata သည် ဤ repo ထဲတွင် upstream အဖြစ် ရှိသင့်သည်)၊
   လက်ရှိ ထောက်ခံထားသော (EOL မဟုတ်သော) GNOME runtime သို့
   ရွှေ့ပါ၊ ထို့နောက် local တွင် အတည်ပြုပါ —
   `flatpak-builder --user --install --force-clean build-dir packaging/flatpak/io.github.hidecard.DBQuickBrowser.yml`
   နှင့် ရလဒ်ကို run ပါ။ လက်ရှိ `--filesystem=home` permission ကို
   review မတိုင်ခင် တင်းကျပ်သင့်သည် (portal file chooser)။
   Database tool တစ်ခုအတွက် ကျယ်ပြန့်သော filesystem access က
   reviewer မေးခွန်းများ ဆွဲဆောင်မည်၊ ထို့ကြောင့် ၎င်းကို
   အကြောင်းပြရန် သို့မဟုတ် ကျဉ်းမြောင်းရန် ပြင်ဆင်ထားပါ။
2. **[Smith သာ]** Flathub တင်သွင်းမှု — `flathub/flathub` ကို fork
   လုပ်ပါ၊ **`new-pr`** မှ branch ခွဲပါ (master မဟုတ်)၊ manifest
   ကို ထည့်ပါ၊ "Add io.github.hidecard.DBQuickBrowser" ဟု
   ခေါင်းစဉ်တပ်ထားသော PR ဖွင့်ပြီး review ဖြတ်သန်းပါ (GitHub
   account အတွက် 2FA လိုသည်၊ merge ပြီးနောက် app-repo ဖိတ်ကြားမှု
   ကို အမြန် လက်ခံပါ)။ ၎င်းသည် ဦးစားပေးမှုထက် ပိုအားကောင်းသည် —
   Flathub ၏ လိုအပ်ချက်များက source-available app များသည်
   prebuilt binary မပါဘဲ offline၊ source မှ **လုံးဝ** build
   လုပ်ရမည်ဟု ဆိုသည် — လက်ရှိ draft က release tarball ကို ပြန်
   pack လုပ်သောကြောင့် ရှိသည့်အတိုင်း ပယ်ချခံရမည်။ Source build
   တစ်ခုအတွက် dependency တိုင်းကို pinned source အဖြစ် vendor
   လုပ်ထားပြီး sandbox ထဲတွင် Go + Node + Wails လိုအပ်သည်၊
   ၎င်းသည် တကယ့် အလုပ်ဖြစ်သည်။ မစတင်ခင် တန်ဖိုးရှိမရှိ
   ဆုံးဖြတ်ပါ။ တင်သွင်းချိန်တွင်
   <https://docs.flathub.org/docs/for-app-authors/requirements>
   ကို ပြန်ဖတ်ပါ — policy က ရွေ့လျားသည်။
3. Flathub မပါသော အခြားရွေးစရာ — ကိုယ်တိုင် sign လုပ်ထားသော
   Flatpak repo / `.flatpak` bundle ကို GitHub release များမှ
   host လုပ်ပါ။ ပိုရိုးရှင်းသော်လည်း အသုံးပြုသူများက remote ကို
   manual ထည့်ရမည်။

## 6. Windows code signing

ရွေးချယ်စရာများ၊ အသက်သာဆုံးမှ စပြီး —

- **SignPath (open source အတွက် အခမဲ့)** — SignPath Foundation က
  အရည်အချင်းပြည့်မီသော OSS project များအတွက် အခမဲ့ code signing
  ပေးသည်။ **[Smith သာ]** <https://signpath.org> / SignPath
  Foundation OSS program တွင် လျှောက်ထားပါ။ အရည်အချင်း
  (၎င်းတို့၏ စည်းမျဉ်းများ၊ <https://signpath.org/terms.html>၊
  လျှောက်ထားချိန်တွင် ပြန်စစ်ပါ) — အစိတ်အပိုင်းအားလုံးအတွက်
  commercial dual-licensing **မပါသော** OSI အတည်ပြု licence နှင့်
  လက်မှတ်ထိုးမည့် project ထဲတွင် **proprietary/non-OSS
  အစိတ်အပိုင်း မရှိခြင်း**။ ၎င်းသည် v1.0.0 တွင် မှန်ခဲ့သည်။
  ထို့နောက် ပထမဆုံး Professional module (Audit Export &
  Compliance) သည် `pro/` အောက်တွင် repo ထဲ၌ ရှိသည်
  (source-available၊ commercial licence)၊ ထို့ကြောင့် ပေါင်းစပ်
  binary တစ်ခုတွင် proprietary code ပါဝင်မည်ဖြစ်ပြီး module
  ကင်းသော Community build အတွက် SignPath အရည်အချင်းကို ၎င်းအပေါ်
  မမှီခိုခင် SignPath နှင့် အတည်ပြုရမည် — `docs/EDITIONS.md` §5
  ကို ကြည့်ပါ။ ထို့အပြင် တက်ကြွစွာ ထိန်းသိမ်းထားခြင်း၊
  လက်မှတ်ထိုးမည့် ပုံစံဖြင့် ထုတ်ပြီးဖြစ်ခြင်း (v1.0.0)၊ download
  page တွင် functionality မှတ်တမ်းတင်ထားခြင်း၊ GitHub + SignPath
  ပေါ်ရှိ team member အားလုံးအတွက် MFA၊ အမည်ပါ
  author/reviewer/approver role များနှင့် project home/release
  page တွင် SignPath ကို credit ပေးသော ထုတ်ပြန်ထားသည့်
  code-signing policy လိုအပ်သည်။ ၎င်းတို့သည် အတည်ပြု၍ရသော
  ဂုဏ်သတင်းကိုလည်း လိုအပ်သည် — download မရှိသော brand အသစ်
  project တစ်ခုကို အရှိန်အဟုန် အနည်းငယ် ရရှိသည်အထိ ငြင်းပယ်နိုင်
  သည်၊ ထို့ကြောင့် အစောပိုင်း "မရ" သည် နောက်ဆုံးမဟုတ်ပါ။
  အတည်ပြုပြီးနောက် signing ကို CI ထဲတွင် ချိတ်ဆက်သည် (SignPath
  GitHub Action၊ GitHub-hosted job များဖြင့် build လုပ်ထားသော
  artefact များ) နှင့် artefact များကို ၎င်းတို့၏ certificate
  ဖြင့် လက်မှတ်ထိုးသည် (ပြသော publisher သည် SignPath
  Foundation ဖြစ်သည်)။ SmartScreen ဂုဏ်သတင်းသည် download
  များအပေါ် ဆက်လက် တည်ဆောက်သော်လည်း "unknown publisher"
  သတိပေးချက် ပျောက်သွားသည်။ Release တိုင်းအတွက် ၎င်းတို့၏
  flow ထဲတွင် လူ approver တစ်ဦး လိုအပ်သည်။
- **Azure Trusted Signing** (~US$10/လ) — Microsoft ၏ cloud
  signing၊ Azure account + identity validation လိုအပ်သည်
  (**[Smith သာ]**၊ အခကြေးငွေ)။
- **CA မှ OV/EV certificate** (တစ်နှစ်လျှင် US$ ရာချီ၊ hardware
  token သို့မဟုတ် cloud HSM) — အစျေးအကြီးဆုံး၊ EV က SmartScreen
  ဂုဏ်သတင်း ချက်ချင်း ပေးသည်။ ဤ project အတွက် အလွန်အကျွံ
  ဖြစ်နိုင်သည်။

ထောက်ခံချက် — အရင် SignPath သို့ လျှောက်ထားပါ (အခမဲ့၊ ဤအတွက်
အတိအကျ design လုပ်ထားသည်)၊ မှတ်တမ်းတင်ထားသော "More info →
Run anyway" ညွှန်ကြားချက်များဖြင့် unsigned ဆက်နေခြင်းသို့
ပြန်ကျပါ။

## 7. macOS signing + notarization

- **[Smith သာ]** Apple Developer Program သို့ ဝင်ပါ
  (**US$99/နှစ်**)၊ Smith ၏ ကိုယ်ပိုင် Apple ID ဖြင့် — ၎င်းကို
  အခြားမည်သူမျှ မလုပ်နိုင်ဘဲ identity/payment အသေးစိတ်များ
  လိုအပ်သည်။
- ထို့နောက် — hardened runtime ဖြင့် "Developer ID Application"
  certificate တစ်ခု ဖန်တီးပါ (`codesign --options runtime`)၊
  `notarytool` ဖြင့် notarize လုပ်ပါ (app-specific password
  သို့မဟုတ် API key ကို CI secret များအဖြစ် သိမ်းသည်)၊ ticket ကို
  staple လုပ်ပါ။ Wails က flow ကို မှတ်တမ်းတင်ထားသည်။ CI
  (`.github/workflows/build.yml`) က Smith သာ ဖန်တီးနိုင်သော
  secret များကို သုံး၍ macOS job ပေါ်တွင် sign + notarize အဆင့်များ
  ရရှိမည်။
- ထိုအချိန်အထိ — unsigned universal build၊ ပထမဆုံး launch တွင်
  right-click → Open၊ README နှင့် Homebrew cask caveat က
  ပြောပြီးသည့်အတိုင်း။

## Release checklist (version အလိုက်)

1. Version bump လုပ်ပါ (`wails.json`၊ frontend About)၊
   [CHANGELOG.md](../CHANGELOG.md) update လုပ်ပါ (Unreleased →
   version + ရက်စွဲ ရွှေ့ပါ)။
2. `vX.Y.Z` tag လုပ်ပါ၊ CI က GitHub release asset များ ထုတ်ပြန်
   ပါစေ။
3. `scripts/update-packaging.sh --version X.Y.Z`
4. ဖြည့်ပြီးသော manifest များကို tap/bucket repo များသို့ ကူးပါ၊
   winget PR လုပ်ပါ၊ AUR push လုပ်ပါ၊ (Flatpak — manifest update
   + Flathub PR) — Smith က channel ကို setup လုပ်ထားသော
   နေရာတိုင်းတွင်သာ။
5. ရှိသော channel တစ်ခုစီမှ install တစ်ခုကို အတည်ပြုပါ။
6. Release note များ — ယနေ့ CI က `generate_release_notes: true`
   နှင့် ပုံသေ Downloads table ကို သုံးသောကြောင့် GitHub release
   page သည် အလိုအလျောက် ထုတ်လုပ်ထားသော commit/PR စာရင်းဖြစ်ပြီး
   အကျဉ်းချုပ် မဟုတ်ပါ၊ `CHANGELOG.md` တွင် သုံးခုလုံး ရှိသော်လည်း
   highlight၊ upgrade note သို့မဟုတ် သိရှိထားသော ပြဿနာများကို
   မဖော်ပြပါ။ ထောက်ခံချက် — version အတွက် changelog အပိုင်းကို
   Downloads table အပေါ်ရှိ release body ထဲသို့ ကူးထည့်ပါ
   (သို့မဟုတ် script လုပ်ပါ)၊ unsigned-build သတိပေးချက်နှင့်
   `SHA256SUMS` verification စာကြောင်းကို ဆက်ထားပါ။ v1.0.0
   အတွက် အထူးသဖြင့် အရည်အသွေး မှတ်ချက် — changelog entry သည်
   စေ့စပ်သော်လည်း release page သည် ၎င်း၏ အားနည်းသော
   မိတ္တူဖြစ်သည်။

## 8. Product website + web demo (GitHub Pages)

Static product site နှင့် WASM SQLite demo သည်
[`website/`](../website/) ထဲတွင် ရှိပြီး (`website/README.md`
ကိုကြည့်ပါ) `website/**` ကို ထိသော `main` push များတွင်
`.github/workflows/pages.yml` မှတစ်ဆင့် deploy လုပ်ကာ manual
`workflow_dispatch` လည်း ရှိသည်။

- **[Smith သာ၊ တစ်ကြိမ်]** Repo **Settings → Pages → Build and
  deployment → Source = "GitHub Actions"**။ ၎င်းကို မသတ်မှတ်ရသေး
  ချိန်အထိ workflow သည် `deploy-pages` အဆင့်တွင် မအောင်မြင်ဘဲ
  ဘာမှ မထုတ်ပြန်ပါ — README link များကို "pending Pages enable"
  ဟု အမှတ်အသားပြုထားသည်။
- Enable လုပ်ပြီးလျှင် မျှော်လင့်ရသော URL သည်
  <https://hidecard.github.io/db-quick-browser/> ဖြစ်ပြီး demo က
  `…/db-quick-browser/demo/` တွင် ရှိသည်။ နှစ်ခုလုံးကို ဖွင့်၍
  EN/မြန်မာ switcher၊ download button များ (နောက်ဆုံး release /
  တိုက်ရိုက် asset များ) နှင့် demo က query run ကြောင်း
  အတည်ပြုပါ (sql.js က cdnjs မှ load လုပ်ပြီး pinned + SRI
  ဖြစ်သည်)။
- Custom domain မသတ်မှတ်ထားပါ။ နောက်ပိုင်း ထည့်ခြင်းသည်
  Settings → Pages အဆင့်နှင့် `website/` ထဲက `CNAME` file
  ဖြစ်သည်။

## နောက်ဆက်တွဲ — GitHub About description + topic များ (အကြံပြုချက်)

**[Smith သာ]** Repo → About (gear icon)။ ဤနေရာရှိ မည်သည့်အရာမျှ
အလိုအလျောက် မသက်ရောက်ပါ။ အကြံပြုထားသော description (GitHub ၏
စာလုံး 350 ကန့်သတ်ချက်အောက်၊ လူတွေ ရှာသော engine များကို
အမည်ပေးပြီး အဟောင်းကို ရှာသူများအတွက် နာမည်ဟောင်းကို ဆက်ထား
သည်) —

> Database Engineering Studio (formerly DB Quick-Browser) —
> safe-by-default local database IDE for SQLite, MySQL, PostgreSQL,
> SQL Server and Oracle, with Redis/MongoDB browsers, schema
> designer, migration studio, pipelines, testing studio and the
> `dbes` CLI. Go + Wails, MIT Community core, offline-first.

အကြံပြုထားသော topic များ (GitHub က 20 ခွင့်ပြုသည်၊ ၎င်းတို့သည်
20 ဖြစ်သည်) —

`database` · `database-client` · `sql` · `sqlite` · `mysql` ·
`postgresql` · `sql-server` · `oracle` · `redis` · `mongodb` ·
`wails` · `golang` · `react` · `typescript` · `migration` ·
`schema-designer` · `data-engineering` · `developer-tools` ·
`desktop-app` · `offline-first`

About panel အတူတူတွင်ပင် အပိုင်း 8 enable လုပ်ပြီးလျှင် Website ကို
Pages URL သို့ သတ်မှတ်ပါ (ထိုအချိန်အထိ 404 သို့ link မလုပ်ဘဲ
အလွတ်ထားပါ)၊ "Releases" / "Packages" မြင်နိုင်မှုကို ဆက်ဖွင့်ထားပါ။
Repository ကို တစ်ချိန်ချိန်တွင် အမည်ပြောင်းလျှင်
(`docs/STUDIO_SPEC.md` §10.1 depth C ကိုကြည့်ပါ) `packaging/`
ထဲက manifest URL တိုင်းကို ပြောင်းလဲမှုအတူတူတွင် update လုပ်ပါ —
GitHub redirect များက browser များကို ကာမိသော်လည်း
package-manager hash/URL များက canonical အမည်ကို ညွှန်သင့်သည်။
