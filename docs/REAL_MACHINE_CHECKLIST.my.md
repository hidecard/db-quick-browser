# Real-machine checklist — Database Engineering Studio

[English](REAL_MACHINE_CHECKLIST.md) | **မြန်မာ**

Design. Query. Compare. Engineer. (အရင်က DB Quick-Browser၊ data
directory နှင့် repository က နာမည်ဟောင်းကို ဆက်သုံးသည်။)
လက်ရှိ release — **v1.0.0** — Studio Phase 1–13 ပြီးပါပြီ။
Phase 14 (Team Collaboration) ကို လောလောဆယ် ကျော်ထားသည်။
Phase 15 (Licensing & Distribution) ကို ဆုံးဖြတ်ပြီးပါပြီ
(open-core) — Community edition က အခမဲ့ MIT ဖြစ်ပြီး ပထမဆုံး
Professional feature ဖြစ်တဲ့ Audit Export & Compliance က
`pro/` ထဲတွင် source-available ဖြစ်သည် — ၎င်း၏ screen များကို
(Activity History > Compliance Export၊ Settings > Edition &
Licence) အောက်က Studio screen အပိုင်းတွင် licence ရှိသည်နှင့်
မရှိသည်နှစ်မျိုးလုံးဖြင့် စစ်ပါ။

CI ထဲက အရာအားလုံး headless run သည် — packaged app က တကယ့်
desktop ပေါ်တွင် ပြုမူပုံကို သက်သေမပြနိုင်ပါ (native dialog များ၊
OS keyring၊ drag-and-drop၊ တကယ့် WebView ထဲက JS↔Go bridge၊
installer များ)။ ဤ checklist သည် release candidate တစ်ခုအတွက်
manual pass ဖြစ်သည်။ သင့်တွင်ရှိသော OS တိုင်းတွင် run ပါ၊
အောင်မြင်တာကို အမှတ်ခြစ်ပါ၊ မအောင်မြင်တာကို အဆုံးက template
ဖြင့် report လုပ်ပါ။ Password/passphrase အစစ်များကို report ထဲ
ဘယ်တော့မှ မထည့်ပါနှင့်။

## မစတင်ခင်

- [ ] စမ်းမည့် release asset အတိအကျကို download လုပ်ပါ
      (version + file အမည်များ မှတ်ပါ)။ Release က ပေးလျှင်
      `SHA256SUMS` ကို အတည်ပြုပါ — `sha256sum -c SHA256SUMS`
      (Linux)၊ `shasum -a 256 -c SHA256SUMS` (macOS)၊
      `Get-FileHash` (Windows PowerShell)။
- [ ] Throwaway SQLite file တစ်ခု ရှိပါစေ၊ ဖြစ်နိုင်လျှင် သင်
      ရေးနိုင်သော local PostgreSQL/MySQL တစ်ခု ရှိပါစေ။ Write
      များကို production နှင့် ဘယ်တော့မှ မစမ်းပါနှင့်။
- [ ] OS version၊ CPU architecture နှင့် display scaling ကို
      မှတ်ပါ။

## Windows — installer နှင့် portable

- [ ] `*_windows_amd64_installer.exe` က admin error မရှိဘဲ
      install ဖြစ်သည် (သို့မဟုတ် မျှော်လင့်ထားသော UAC prompt
      ဖြင့်)။ SmartScreen သတိပေးချက်သည် သိရှိထားသော unsigned-build
      တစ်ခုဖြစ်သည် ("More info" → "Run anyway")၊ corruption error
      မဟုတ်ပါ။
- [ ] Install လုပ်ထားသော app က Start menu မှ launch ဖြစ်သည်။
      Window render ဖြစ်သည် (WebView2 အလွတ် မဟုတ်)၊ စာသားသည်
      100% နှင့် 125%/150% scaling တွင် ကြည်လင်သည်။
- [ ] Portable `*_windows_amd64.exe` က path ထဲတွင် space ပါသော
      folder တစ်ခုမှ install မလုပ်ဘဲ launch ဖြစ်သည်။
- [ ] `dbes_<version>_windows_amd64.exe version` နှင့် `dbes help`
      က PowerShell နှင့် cmd တွင် အလုပ်လုပ်သည်။ Deprecated
      `dbqb_<version>_windows_amd64.exe version` alias ကလည်း
      run ပြီး version အတူတူ report လုပ်သည်။
- [ ] Uninstall က app ကို ဖယ်ရှားသည်။ `%AppData%\db-quick-browser`
      အောက်က user data ကို မှတ်တမ်းတင်ထားသည့်အတိုင်း ထားသည်
      သို့မဟုတ် ဖယ်ရှားသည် (မည်သည်ကို မှတ်ပါ)။
- မျှော်လင့်ချက် — app က IDE shell သို့ ပွင့်သည် (menu bar၊
  studio 13 ခုပါ sidebar၊ workspace tab များ၊ inspector၊ bottom
  panel)၊ Overview dashboard ဖြင့် — သို့မဟုတ် fresh profile
  ပေါ်တွင် first-run onboarding — စက္ကန့်အနည်းငယ်အတွင်း၊
  ပျောက်နေသော DLL သို့မဟုတ် WebView2 error မရှိပါ။

## Ubuntu — .deb

- [ ] `sudo apt install ./database-engineering-studio_<version>_amd64.deb`
      က GTK 3 / WebKitGTK 4.1 dependency များကို သန့်ရှင်းစွာ
      ဖြေရှင်းသည်။
- [ ] App က desktop entry မှနှင့် terminal မှ launch ဖြစ်သည်။
      Window က Wayland နှင့်/သို့မဟုတ် X11 အောက်တွင် render
      ဖြစ်သည် (မည်သည်ကို မှတ်ပါ)။
- [ ] `dbes_<version>_linux_amd64 version` run သည် (deprecated
      `dbqb_<version>_linux_amd64` alias လည်း)။
- [ ] `sudo apt remove database-engineering-studio` က သန့်ရှင်းစွာ
      uninstall လုပ်သည်။
- မျှော်လင့်ချက် — window အလွတ် မဟုတ်ပါ။ Window အလွတ်ဖြစ်လျှင်
  report ထဲတွင် `ldd`/WebKitGTK version များကို မှတ်ပါ။

## macOS — .dmg

- [ ] `*_macos.dmg` mount ဖြစ်သည်။ App ကို Applications သို့
  drag လုပ်နိုင်သည်။
- [ ] ပထမဆုံး launch — Gatekeeper right-click → Open အလုပ်လုပ်သည်
  (unsigned build)။ နောက် launch များ ပုံမှန် ပွင့်သည်။
- [ ] Universal binary က Apple Silicon နှင့်/သို့မဟုတ် Intel
  ပေါ်တွင် run သည် (မည်သည်ကို မှတ်ပါ)။
  `dbes_<version>_macos_universal version` run သည် (deprecated
  `dbqb_<version>_macos_universal` alias လည်း)။
- [ ] Retina rendering ကြည်လင်သည်။ Window resize/minimise/
  full-screen ပြုမူပုံ မှန်သည်။
- မျှော်လင့်ချက် — "app is damaged" error မရှိပါ (၎င်းက ပုံမှန်
  Gatekeeper prompt မဟုတ်ဘဲ quarantine/signing ပျက်စီးခြင်းဟု
  ဆိုလိုမည်)။

## OS keyring (OS အလိုက်)

OS တိုင်းအတွက် password ပါသော profile တစ်ခုဖြင့် (passphrase key
များ သုံးလျှင် SSH passphrase လည်း) —

- [ ] Windows — profile တစ်ခု သိမ်းပြီးနောက် secret က Credential
      Manager ထဲတွင် ပေါ်သည်။ App restart ပြီးနောက် ပြန်ချိတ်ရန်
      password ပြန်ထည့်ရန် မလိုပါ။ Profile ကို ဖျက်ခြင်းက
      အံ့အားသင့်စရာ ဘာမှ မဖယ်ရှား/မချန်ထားပါ (ပြုမူပုံကို
      မှတ်ပါ)။
- [ ] macOS — secret က Keychain Access ထဲတွင် ပေါ်သည်။ ချိတ်ဆက်မှု
      တိုင်းတွင် ထပ်တလဲလဲ Keychain permission prompt များ မရှိပါ။
- [ ] Linux — GNOME Keyring/KWallet run နေလျှင် secret က Secret
      Service ထဲတွင် ရှိသည်။ မရှိလျှင် app က encrypted-file
      fallback သတိပေးချက်ကို ပြပြီး restart ပြီးနောက် ဆက်ချိတ်သည်။
- [ ] Password/passphrase ကို form ထဲတွင် ဘယ်တော့မှ ပြန်မပြပါ
      ("saved"/Clear သာ)၊ `app.db` ထဲတွင် ဘယ်တော့မှ မပေါ်ပါ
      (ဤစမ်းသပ်မှုအတွက် သင် တီထွင်ထားသော canary password ကို
      file ထဲတွင် ရှာပါ)။
- မျှော်လင့်ချက် — canary စာကြောင်းသည် `app.db`၊ log များနှင့်
  export များထဲတွင် မရှိပါ။

## Native dialog များ

- [ ] Open-file dialog (SQLite/data file) က OS picker ကို ပြသည်၊
      ကျိုးကြောင်းဆီလျော်စွာ filter လုပ်သည်၊ Cancel က error
      မရှိဘဲ ပြန်လာသည်။
- [ ] Save dialog များ (export၊ backup၊ ERD PNG/SVG၊ schema doc)
      က ကျိုးကြောင်းဆီလျော်သော အမည်/နေရာသို့ default ဖြစ်သည်။
      Overwrite လုပ်ခြင်းက အရင် မေးသည်။
- [ ] Directory picker (sync folder၊ restore) အလုပ်လုပ်သည်။
      ရှည်လျားသော export/backup ကို cancel လုပ်ခြင်းက ပြီးပြည့်စုံသော
      ပုံပေါက်သည့် partial file မချန်ထားပါ။
- မျှော်လင့်ချက် — dialog များသည် native ဖြစ်ပြီး app window သို့
  modal ဖြစ်ကာ keyboard ဖြင့် သွားလာနိုင်သည်။

## Drag-and-drop

- [ ] `.db`/`.sqlite` file တစ်ခုကို window ပေါ်သို့ drag လုပ်ခြင်းက
      ၎င်းကို ဖွင့်သည် (ရွေးချယ်ထားသော read-only အခြေအနေ)။
- [ ] CSV/JSON/Parquet data file တစ်ခုကို drag လုပ်ခြင်းက
      data-file flow ကို ကမ်းလှမ်း/ဖွင့်သည်။
- [ ] မထောက်ခံသော file တစ်ခု (ဥပမာ `.png`) ကို drag လုပ်ခြင်းကို
      ရှင်းလင်းသော message ဖြင့် ငြင်းပယ်သည်၊ crash သို့မဟုတ်
      တိတ်တဆိတ် လျစ်လျူရှုခြင်း မဟုတ်ပါ။
- မျှော်လင့်ချက် — drop highlight ပေါ်သည်။ File အတူတူကို ထပ်တလဲလဲ
  drop လုပ်ခြင်းတွင် duplicate profile များ မရှိပါ (တကယ့်
  ပြုမူပုံကို မှတ်ပါ)။

## JS↔Go bridge (တကယ့် WebView)

- [ ] Profile တစ်ခု ချိတ်ပါ။ Table/column များ load ဖြစ်သည်။
      Grid paging၊ sorting၊ filtering နှင့် search က row မှန်များ
      ပြန်ပေးသည်။
- [ ] SQL Studio တွင် SELECT တစ်ခု run ပါ။ Result များ၊ ကြာချိန်နှင့်
      row အရေအတွက် render ဖြစ်သည်။ Syntax error က ဖတ်နိုင်သော
      message ပြသည်။
- [ ] ရေးနိုင်သော မိတ္တူပေါ်တွင် cell တစ်ခု ပြင်ပါ — preview က
      sensitive param များ ဖုံးထားသော SQL ကို ပြသည်၊ confirm က
      apply လုပ်သည်၊ audit log entry ပေါ်သည်။
- [ ] Read-only profile — banner ပြသည်၊ mutation button များ
      disable ဖြစ်သည်၊ SQL Studio ထဲတွင် လက်ဖြင့် ရိုက်ထားသော
      `UPDATE` ကို ပယ်ချသည်။
- [ ] Result ကြီးတစ်ခု (row 10k+) က window ကို freeze မလုပ်ဘဲ
      truncation သတိပေးချက်ဖြင့် truncate ဖြစ်သည်။
- မျှော်လင့်ချက် — UI ထဲတွင် bridge error မရှိပါ။ ကိန်းဂဏန်း/
  ရက်စွဲ/NULL/စာကြောင်းအလွတ် ခွဲခြားစွာ render ဖြစ်သည်။

## Progress၊ cancel၊ ရှည်လျားသော လုပ်ဆောင်ချက်များ

- [ ] သေးငယ်မနေသော table တစ်ခု၏ export/import/backup က progress
      (row/byte များ) နှင့် အလုပ်လုပ်သော Cancel ကို ပြသည်။
      Cancel လုပ်ခြင်းက အမြန် ရပ်တန့်သည်။
- [ ] Query cancel က ရှည်လျားစွာ run နေသော SELECT ကို
      ရပ်တန့်သည်။ Session က ထို့နောက် ဆက်သုံးနိုင်သည်။
- [ ] Progress bar များကို ကြေညာသည် (ရနိုင်လျှင် screen reader)
      နှင့် နောက်ပြန် မခုန်ပါ။
- မျှော်လင့်ချက် — ရှည်လျားသော အလုပ်အတွင်း UI က တုံ့ပြန်နိုင်ဆဲ
  ဖြစ်သည်။ Cancel ပြီးနောက် မိဘမဲ့ partial file များ မရှိပါ။

## Shortcut များနှင့် Vim

- [ ] `Ctrl/Cmd+K` palette ပွင့်သည်၊ filter လုပ်သည်၊ arrow key
      များ + Enter အလုပ်လုပ်သည်၊ `Esc` က ပိတ်ပြီး focus ပြန်ပေးသည်။
- [ ] `Ctrl/Cmd+Enter` က SQL run သည် (အားလုံး / ရွေးချယ်မှု /
      cursor အောက်က statement)။ `Ctrl/Cmd+S` က query သိမ်းသည်။
      `?` က shortcut help ဖွင့်သည်။ `F5` က schema refresh
      လုပ်သည်။
- [ ] Grid — arrow များ၊ Home/End၊ PgUp/PgDn၊ Enter-to-edit၊
      `Ctrl+Z` က pending edit ကို undo လုပ်သည်။
- [ ] Vim mode (Settings → Editor) — `i`/`Esc` က mode များ
      ပြောင်းသည်၊ motion များနှင့် yank/paste အလုပ်လုပ်သည်၊ Vim
      ကို disable လုပ်ခြင်းက ပုံမှန် key များ ပြန်ပေးသည်။
- မျှော်လင့်ချက် — form field များထဲတွင် ရိုက်နေချိန် shortcut
  များ မပစ်ပါ (မှတ်တမ်းတင်ထားသော global များမှအပ)။

## ERD export

- [ ] Foreign key ပါသော schema တစ်ခုအတွက် ERD render ဖြစ်သည်။
      Pan/zoom အလုပ်လုပ်သည်။
- [ ] PNG export — file ပွင့်သည်၊ 100% တွင် ဖတ်နိုင်သည်၊ table
      အားလုံး ပါဝင်သည် (clip မဖြစ်)။ SVG export နှင့် Copy SVG
      အလုပ်လုပ်သည်။
- မျှော်လင့်ချက် — PNG သည် dark mode တွင် အလွတ်/transparent-black
  မဟုတ်ပါ။

## Restart နှင့် session restore

- [ ] Quit လုပ်ပြီး ပြန်ဖွင့်ပါ — profile များ၊ setting များ၊
      သိမ်းထားသော query များ၊ query tab များနှင့် history ဆက်ရှိ
      သည်။ Remote profile တစ်ခုက အလိုအလျောက် **မချိတ်ပါ**။
      Local SQLite session တစ်ခုက မှတ်တမ်းတင်ထားသည့်အတိုင်း
      restore ဖြစ်သည်။
- [ ] ပြင်ဆင်မှုအလယ်တွင် app ကို kill လုပ်ပါ (pending apply
      မလုပ်ရသေးသော အပြောင်းအလဲများ) — ပြန်ဖွင့်ခြင်းက ၎င်းတို့ကို
      တိတ်တဆိတ် apply မလုပ်ပါ။ Notebook/tab draft များ restore
      ဖြစ်သည် သို့မဟုတ် မှတ်တမ်းတင်ထားသည့်အတိုင်း သတိပေးသည်။
- [ ] Session အလယ်တွင် network/server ကို ချပါ (စမ်းနိုင်လျှင်) —
      reconnect banner ပေါ်သည်၊ reconnect က read-only ကို
      ပြန် apply လုပ်သည်၊ လုပ်ဆောင်နေဆဲ write တစ်ခုကို
      unknown-outcome ဟု report လုပ်ပြီး တိတ်တဆိတ် ပြန်မကြိုးစားပါ။
- မျှော်လင့်ချက် — မှတ်တမ်းတင်ထားသော draft ပြုမူပုံထက်ကျော်သော
  data ဆုံးရှုံးမှု မရှိပါ။

## Studio screen များ (v1.0.0၊ Phase 1–13)

၎င်းတို့ကို OS တိုင်းတွင် တကယ့် Wails window ထဲတွင် light နှင့်
dark၊ ကျဉ်းသော (~390px) နှင့် ပုံမှန် window အကျယ်တွင် run ပါ။
Throwaway database များသာ သုံးပါ။ Write၊ migration သို့မဟုတ်
restore များကို production နှင့် ဘယ်တော့မှ မစမ်းပါနှင့်။

- [ ] **IDE shell + dashboard (Phase 1)** — menu bar၊ studio 13
      ခုပါ sidebar (Overview / Connections / Projects / SQL Studio /
      Schema Designer / Query Builder / Migration Studio / Data
      Studio / Performance / Data Engineering / Testing / Backup
      & Restore / Activity History)၊ workspace tab များ၊
      inspector နှင့် bottom panel အားလုံး render ဖြစ်သည်။
      Placeholder screen များ မကျန်ပါ။ Sidebar collapse၊ tab
      close/reorder နှင့် panel resize အလုပ်လုပ်သည်။ Overview
      dashboard က တကယ့် count များ သို့မဟုတ် ရိုးသားသော အလွတ်
      အခြေအနေကို ပြသည်၊ တီထွင်ထားသော ကိန်းဂဏန်းများ ဘယ်တော့မှ
      မဟုတ်ပါ။
- [ ] **Connections + Database Explorer (Phase 2)** — profile
      တစ်ခု ဖန်တီး၊ group လုပ်၊ ရှာ၊ favourite လုပ်ပါ။ Explorer
      tree (connection → database/schema → table/view → column
      များ၊ index များ၊ FK များ) freeze မဖြစ်ဘဲ ချဲ့ထွင်သည်။
      Read-only profile က ၎င်း၏ banner ကို explorer အပါအဝင်
      နေရာတိုင်းတွင် ပြသည်။
- [ ] **SQL Studio (Phase 3)** — query tab များ၊ driver အလိုက်
      highlighting၊ `Ctrl/Cmd+Enter` (အားလုံး / ရွေးချယ်မှု /
      statement)၊ parameter များ၊ result grid + chart၊ history
      နှင့် သိမ်းထားသော query များ။ Confirm မပါသော destructive
      statement ကို ငြင်းပယ်သည်။ Query cancel က session ကို
      သုံးနိုင်ဆဲ ချန်ထားသည်။
- [ ] **Schema Designer (Phase 4)** — throwaway schema တစ်ခု
      ဖွင့်ပါ၊ column တစ်ခုနှင့် FK တစ်ခုကို visually ထည့်/အမည်ပြောင်း
      ပါ။ ထုတ်လုပ်ထားသော DDL preview က apply က execute
      လုပ်သည်နှင့် ကိုက်ညီသည်။ Read-only profile က apply
      မလုပ်နိုင်ပါ။ ERD pan/zoom + PNG/SVG export က dark mode
      တွင် ဖတ်နိုင်သည် (အထက်က ERD export ကိုကြည့်ပါ)။
- [ ] **Schema diff + Migration Studio (Phase 5–6)** — throwaway
      schema နှစ်ခုကို diff လုပ်ပါ။ ထုတ်လုပ်ထားသော up/down
      migration file များတွင် checksum များနှင့် reversal မလုံခြုံ
      သောနေရာတွင် ရိုးသားသော TODO comment များ ပါဝင်သည်။ Apply
      အတွက် typed confirm လိုအပ်ပြီး read-only target ပေါ်တွင်
      ငြင်းပယ်သည်။ Tamper လုပ်ထားသော migration file တစ်ခုက
      run မလုပ်ဘဲ validation မအောင်မြင်ပါ။
- [ ] **Data Studio / Performance / Data Engineering / Testing
      (Phase 7–10)** — မိတ္တူပေါ်တွင် import/export round-trip၊
      performance panel က တကယ့် metric များ သို့မဟုတ် ရိုးသားသော
      မရနိုင်သော အခြေအနေကို render လုပ်သည်၊ pipeline dry-run
      က write တစ်ခုခုမတိုင်ခင် sample + count များကို ပြသည်၊
      Testing Studio suite တစ်ခုက export လုပ်နိုင်သော report
      ဖြင့် pass/fail/skip/error report လုပ်သည်။ SELECT မဟုတ်သော
      test assertion ကို ငြင်းပယ်ပြီး ဘယ်တော့မှ မ run ပါ။
- [ ] **Backup & Restore + verify (Phase 11)** — throwaway
      database တစ်ခု၏ backup တစ်ခု ဖန်တီးပါ (compressed၊
      passphrase ဖြင့် encrypted)။ Catalogue/history က ၎င်းကို
      manifest ဖြင့် စာရင်းပြုသည်။ **Verify** က checksum/
      integrity နှင့် ရွေးချယ်နိုင်သော restore test ကို
      အောင်မြင်သည်။ Backup ၏ မိတ္တူတစ်ခုကို ပျက်စီးစေခြင်းက
      verify ကို မအောင်မြင်စေသည်။ Scratch target ထဲသို့သာ
      restore လုပ်ပါ၊ typed confirm မပါဘဲ မူရင်းအပေါ်သို့
      ဘယ်တော့မှ မဟုတ်ပါ။
- [ ] **Projects (Phase 12)** — project folder တစ်ခု ဖန်တီး/ဖွင့်ပါ။
      `project.json` ထဲတွင် connection *reference* များသာ
      ပါဝင်သည် (password မရှိ — canary password အတွက် folder ကို
      grep လုပ်ပါ)။ Dev/staging/prod environment ပြောင်းခြင်းက
      credential များ မယိုစိမ့်ဘဲ studio များကို ပြန်ညွှန်သည်။
      Pipeline/test များ သန့်ရှင်းစွာ export နှင့် ပြန် import
      ဖြစ်သည်။
- [ ] **`dbes` CLI (Phase 13)** — တကယ့် terminal ထဲတွင် —
      `dbes version`၊ `dbes connection list --json`၊
      `dbes schema diff --profile-a A --profile-b B --fail-on-diff`
      (drift တွင် exit 1)၊ `dbes migration validate --dir …`၊
      `dbes backup create` + `dbes backup verify --restore-test`
      (passphrase ကို `--passphrase-env` မှတစ်ဆင့်၊ argv မှဘယ်တော့မှ
      မဟုတ်) နှင့် `dbes test run --suite tests/suite.json`
      (မအောင်မြင်လျှင် exit 1)။ `--yes` မပါသော overwrite က
      exit 3 ဖြင့် ငြင်းပယ်သည်။ Deprecated `dbqb` alias binary
      က command အတူတူ run သည်။
- [ ] **Edition & Audit Export (Phase 15၊ open-core)** — licence
      မရှိဘဲ — Settings > Edition & Licence က Community ပြသည်၊
      audit log ကို အပြည့်အဝ ဖတ်နိုင်သည်၊ Compliance Export က
      count များနှင့် upsell တစ်ခုကို ပြသည်၊ `dbes audit verify`
      က log ကို မထိဘဲ exit 3 ဖြင့် ထွက်သည်။ Trial licence
      တစ်ခုဖြင့် (docs/EDITIONS.md §9) — ၎င်းကို import လုပ်ပါ၊
      hash chain ကို verify လုပ်ပါ၊ bundle တစ်ခု export လုပ်ပါ၊
      daily/weekly schedule တစ်ခု enable လုပ်ပါ၊ ထို့နောက်
      licence ကို ဖယ်ရှားပြီး app က feature သို့မဟုတ် data
      တစ်ခုမျှ မပိတ်ဘဲ Community သို့ ပြန်လာကြောင်း အတည်ပြုပါ။
- မျှော်လင့်ချက် — studio တိုင်းက light နှင့် dark တွင် အလွတ်/
  အမည်းရောင် screen မရှိဘဲ ပွင့်သည်၊ ကျဉ်းသော အကျယ်တွင်
  စာသားသည် white-on-white သို့မဟုတ် ထပ်နေခြင်း မရှိပါ၊ write
  လမ်းကြောင်းတိုင်းက database တစ်ခုကို မထိခင် ၎င်း၏
  preview/confirm ကို ပြသည်။

## Report လုပ်နည်း

မအောင်မြင်မှုတစ်ခုစီအတွက် issue/report တစ်ခု တင်ပါ၊ ပါဝင်သည်မှာ —

```text
Version / asset file:
OS + version + arch (+ display scaling, Linux တွင် Wayland/X11):
Checklist အပိုင်း + အရာ:
ပြန်ဖြစ်အောင် လုပ်ရန် အဆင့်များ:
မျှော်လင့်ချက်:
တကယ်:
Screenshot/video (password အစစ်, hostname သို့မဟုတ် customer data မရှိ):
app.db canary စစ်ဆေးမှု ပြီးပြီလား? (yes/no)
```

အောင်မြင်မှုများလည်း အရေးကြီးသည် — "vX.Y.Z checklist: Windows 11 +
Ubuntu 24.04 အားလုံး အောင်မြင်၊ macOS မစမ်းရသေး" ဟု report လုပ်ပါ၊
ထို့ကြောင့် coverage သည် ယူဆထားခြင်းထက် ရှင်းလင်းသည်။
