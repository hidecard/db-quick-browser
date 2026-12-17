# Plugins — ကြေညာချက်သက်သက် exporter၊ faker နှင့် theme manifest များ

*[English](PLUGINS.md) · [အသုံးပြုသူ လမ်းညွှန်](USER_GUIDE.my.md) · [နမူနာများ](../examples/plugins/)*

Database Engineering Studio plugin များသည် **JSON ကြေညာချက်သက်သက်** ဖြစ်သည်။
Plugin တစ်ခုသည် `manifest.json` ဖိုင်တစ်ခုတည်းဖြစ်ပြီး run ရမည့်
code မရှိပါ။ အမျိုးအစား သုံးမျိုးရှိသည် —

| အမျိုးအစား | ထည့်ပေးသည်မှာ | ပေါ်သည့်နေရာ |
| --- | --- | --- |
| `exporter` | Template အခြေခံ export format (XML၊ HTML၊ Markdown၊ SQL variant၊ JSON variant) | Export dialog ၏ format စာရင်း |
| `faker` | Fake-data locale (အမည်၊ မြို့၊ ဖုန်း/လိပ်စာ pattern၊ စကားလုံးစာရင်း) | Fake-data generator ၏ locale ရွေးချယ်မှု |
| `theme` | Built-in dark/light theme အပေါ် ထပ်တင်သည့် အရောင် token များ | Settings ၏ theme ရွေးချယ်မှု |

Disable လုပ်ထားသော plugin များသည် နေရာသုံးခုလုံးမှ ချက်ချင်း
ပျောက်သွားသည်။

## လုံခြုံရေး နယ်နိမိတ်

Plugin တစ်ခု install လုပ်ခြင်းကို ယုံကြည်ရအောင် လုပ်ပေးသည့်
ကတိကဝတ်မှာ အောက်ပါအတိုင်းဖြစ်သည် —

- **Code လုံးဝ မ run ပါ။** Script၊ binary၊ WASM၊ expression မရှိပါ။
  Manifest ထဲက မည်သည့်အရာကိုမျှ execute/evaluate မလုပ်ပါ။ App က
  အောက်ပါ ပုံသေ data ပုံစံများကိုသာ အဓိပ္ပာယ်ဖော်သည်။
- **Network မရှိ၊ ဖိုင် ဖတ်ခွင့်မရှိ။** Manifest က URL သို့မဟုတ်
  app က fetch/read လုပ်မည့် path ကို သတ်မှတ်၍ မရပါ။ ဖတ်သော
  ဖိုင်မှာ `manifest.json` တစ်ခုတည်းဖြစ်သည်။
- **Install မလုပ်ခင်နှင့် load လုပ်တိုင်းတွင် စစ်ဆေးသည်။** မသိသော
  field၊ မသိသော placeholder/token၊ အရွယ်အစား ကျော်လွန်သော
  manifest (256 KiB)၊ template (တစ်ခုလျှင် 32 KiB)၊ စကားလုံးစာရင်း
  များကို တိကျသော error ဖြင့် ပယ်ချသည်။ စစ်ဆေးမှု မအောင်သော
  plugin ကို manager တွင် error နှင့်အတူ ပြပြီး လုံးဝ မသုံးပါ။
- **Escaping သည် app ၏ တာဝန်ဖြစ်သည်။** Exporter တန်ဖိုးများကို
  ကြေညာထားသော format အလိုက် escape လုပ်သည် (XML/HTML entity၊
  Markdown pipe/newline၊ JSON string content၊ SQL quote နှစ်ထပ်)။
  ထို့ကြောင့် cell data သည် ၎င်းရောက်ရှိနေသော markup/string
  အပြင်သို့ ထွက်၍ မရပါ။ `{{valueJson}}` နှင့် `{{valueSql}}` ကို
  app က ထုတ်လုပ်ပေးပြီး data ကို တိုက်ရိုက် မယူပါ။
- **Theme တန်ဖိုးများသည် အရောင်သက်သက်သာ** (`#rrggbb`၊
  `rgba(...)`) ဖြစ်ပြီး သိရှိထားသော အရောင် token allowlist
  အတွင်းသာ ဖြစ်သည်။ `url()`၊ `var()`၊ CSS injection မရပါ။
- **Faker pattern များသည် regex မဟုတ်ဘဲ DSL အသေးစားဖြစ်သည်** —
  `#` ဂဏန်း၊ `@` စာလုံး၊ `{given}`/`{family}`/`{city}`/
  `{company}`/`{word}`/`{number}`။ Backtracking မရှိ၊ execute
  လုပ်စရာလည်း မရှိပါ။
- **Install လုပ်ရာတွင် `manifest.json` ကိုသာ**
  `app.db` ဘေးရှိ `plugins/<id>/` ထဲသို့ ကူးယူသည်။ Zip install
  များကို path traversal (zip-slip — `../`၊ absolute path၊ drive
  letter၊ backslash)၊ symlink၊ entry အရေအတွက် (16)၊ ဖြည်ပြီး
  အရွယ်အစား (1 MiB) တို့အတွက် မည်သည့်အရာမျှ မရေးခင် စစ်ဆေးသည်။
  ရှိပြီးသား id အပေါ် install လုပ်ခြင်းကို ပယ်ချသည် — အဟောင်းကို
  အရင် ဖယ်ရှားပါ။
- Enable/disable အခြေအနေကို `plugins/state.json` တွင် သိမ်းသည်။

Plugin တစ်ခုသည် *လှည့်ဖြားသော output* ထုတ်နိုင်သေးသည် (column
အမည်မှား တပ်ထားသော template၊ ဖတ်ရခက်သော contrast ရှိသည့် theme) —
မယုံကြည်ရသူများထံမှ manifest များကို config ဖိုင်များကဲ့သို့
စစ်ဆေးပါ။ သို့သော် code မ run နိုင်၊ သင့်ဖိုင်များကို မဖတ်နိုင်၊
network မဆက်နိုင်၊ data ကို မပြောင်းနိုင်ပါ — exporter က သင်
export လုပ်သော row များကိုသာ ပုံစံချသည်၊ faker locale က သင်
run သော fake-data generator ကိုသာ ကျွေးသည်၊ theme က အရောင်သာ
သတ်မှတ်သည်။

## Install လုပ်နည်း

Settings → Plugins (သို့မဟုတ် Ctrl+K → Plugins) —

1. **Folder သို့မဟုတ် .zip မှ install** — path ရွေး/ရိုက်ပါ။
   Folder တွင် `manifest.json` ရှိရမည်။ Zip တွင် root သို့မဟုတ်
   အပေါ်ဆုံး folder တစ်ခုအတွင်း ရှိရမည်။
2. သို့မဟုတ် folder ကို plugins directory ထဲသို့ ကိုယ်တိုင် ကူးပြီး
   Settings ကို ပြန်ဖွင့်ပါ (**Open plugins folder** က နေရာကို
   ပြသည်။ `app.db` ဘေးတွင် ရှိသည်)။ Folder အမည်သည် manifest
   `id` နှင့် တူရမည်။
3. Toggle ဖြင့် enable/disable လုပ်ပါ။ Remove ခလုတ်ဖြင့်
   ဖယ်ရှားပါ (အရင် မေးသည်)။

Plugin များသည် desktop app တွင်သာ အကျုံးဝင်သည်။ `dbes` CLI
(`dbqb` သည် deprecated alias ဖြစ်သည်) နှင့် scheduled export
များသည် built-in format/locale များသာ ဆက်သုံးသည်။

နမူနာများကို [`examples/plugins/`](../examples/plugins/) တွင်
ထည့်ထားသည် — `xml-exporter`၊ `markdown-exporter`၊ `thai-faker`
(th-TH) နှင့် `midnight-teal-theme`။

## Manifest schema

```json
{
  "id": "xml-exporter",
  "name": "XML Exporter",
  "version": "1.0.0",
  "type": "exporter",
  "author": "Your name",
  "description": "Optional, shown in the manager.",
  "exporter": { }
}
```

- `id` — စာလုံးအသေး၊ ဂဏန်း၊ hyphen၊ 2–64 လုံး၊ install folder
  အမည်နှင့် တူရမည်။
- `name`၊ `author` — လိုအပ်သည်၊ ≤ 80 လုံး။
- `version` — `MAJOR.MINOR.PATCH` ( `-suffix` ထည့်နိုင်သည်)။
- `type` — `exporter` | `faker` | `theme`၊ ကိုက်ညီသော object
  တစ်ခုတည်းသာ ပါရမည်။

### Exporter

```json
"exporter": {
  "format": "xml",
  "extension": "xml",
  "header": "<rows table=\"{{table}}\">\n",
  "row": "  <row>{{#each}}<field name=\"{{name}}\">{{value}}</field>{{/each}}</row>\n",
  "footer": "</rows>\n",
  "rowSeparator": ""
}
```

- `format` — `xml` | `html` | `markdown` | `sql` | `json`၊
  အစားထိုးတန်ဖိုးများအပေါ် သုံးမည့် escaping ကို ရွေးသည်။
- `extension` — output ဖိုင် extension၊ စာလုံးအသေး/ဂဏန်း 1–10 လုံး။
- `row` လိုအပ်သည်။ `header`/`footer` ဗလာ ထားနိုင်သည်။
  `rowSeparator` သည် row များကြားတွင်သာ ရေးသော literal text
  ဖြစ်သည် (ဥပမာ JSON array အတွက် `",\n"`)။

Placeholder များ (အပြည့်အစုံ — အခြားမည်သည့်အရာမဆို စစ်ဆေးမှု
error ဖြစ်သည်) —

| Placeholder | အဓိပ္ပာယ် |
| --- | --- |
| `{{table}}` | Table အမည်၊ format အလိုက် escape လုပ်ထားသည် |
| `{{tableSql}}` | Dialect-quote လုပ်ထားသော identifier အဖြစ် table အမည် |
| `{{rowNumber}}` | Header တွင် 0၊ row တွင် 1 မှစ၊ footer တွင် စုစုပေါင်း row |
| `{{columnCount}}` | Column အရေအတွက် |
| `{{col:<name>}}` | အမည်တပ် column ၏ တန်ဖိုး၊ escape လုပ်ပြီး (header/footer တွင် ဗလာ) |
| `{{colJson:<name>}}` | Typed JSON တန်ဖိုးအဖြစ် အမည်တပ် column |
| `{{colSql:<name>}}` | Dialect-escape လုပ်သော SQL literal အဖြစ် အမည်တပ် column |
| `{{#each}}…{{/each}}` | Column တိုင်းအတွက် body ကို ထပ်လုပ်သည် |
| `{{#each sep=", "}}…{{/each}}` | Literal separator ဖြင့် ဆက်ထားသည် |
| `{{name}}` / `{{nameSql}}` | `#each` အတွင်း — column အမည် (escape/quote လုပ်ပြီး) |
| `{{value}}` | `#each` အတွင်း — တန်ဖိုး text၊ format အလိုက် escape |
| `{{valueJson}}` | `#each` အတွင်း — typed JSON တန်ဖိုး (NULL → `null`) |
| `{{valueSql}}` | `#each` အတွင်း — SQL literal (NULL → `NULL`) |
| `{{index}}` | `#each` အတွင်း — 1 မှစသော column index |

စည်းမျဉ်း — `#each` အတွင်းအတွင်း မရပါ (template တစ်ခုတွင်
အများဆုံး 8 block)။ Export လုပ်သော table/query တွင် မရှိသော
`{{col:<name>}}` သည် ဖိုင် မဖန်တီးခင် export ကို column အမည်
ဖော်ပြပြီး ရပ်တန့်စေသည်။ NULL ကို ဗလာ text၊ JSON `null`၊
SQL `NULL` အဖြစ် ပြသည်။

### Faker

```json
"faker": {
  "locale": "th-TH",
  "localeName": "Thai (Thailand)",
  "givenNames": ["Somchai", "Malee"],
  "familyNames": ["Jaidee"],
  "cities": ["Bangkok", "Phuket"],
  "companyWords": ["Siam"],
  "companyKinds": ["Trading"],
  "words": ["river", "lotus"],
  "phonePattern": "08#-###-####",
  "addressPattern": "{number} {word} Road, {city}",
  "namePattern": "{given} {family}"
}
```

- `locale` — `xx` သို့မဟုတ် `xx-YY` (ဥပမာ `th-TH`)။ Built-in
  locale မှာ မြန်မာ `my-MM` ဖြစ်သည်။ Plugin locale သည် enable
  လုပ်ထားသော faker plugin များကြားတွင် တစ်ခုတည်း ဖြစ်ရမည်၊
  မဟုတ်ပါက generation က ရှင်းလင်းချက်ဖြင့် ပယ်ချမည်။
- `givenNames` နှင့် `cities` လိုအပ်သည်။ အခြားစာရင်းများသည်
  built-in စာရင်းများသို့ ပြန်သွားသည်။ စာရင်းတစ်ခုလျှင် entry
  ≤ 500၊ entry တစ်ခုလျှင် ≤ 100 လုံး။
- Pattern (≤ 200 လုံး) — `#` ကျပန်း ဂဏန်း၊ `@` ကျပန်း စာလုံးအသေး၊
  `{given}` `{family}` `{city}` `{company}` `{word}` `{number}`
  (1–999)။ ကျန်အားလုံးသည် literal text ဖြစ်သည်။ Unique
  phone/address column များအတွက် row sequence ကို `#` နေရာများတွင်
  ရေးသည် (နေရာ မလုံလောက်ပါက နောက်တွင် ဆက်သည်)။
- Email များကို အမည်မှ ထုတ်ယူသည် (ASCII ဖြစ်ပါက)။ Latin
  မဟုတ်သော အမည်များသည် email မှန်ကန်စေရန် စကားလုံးစာရင်းသို့
  ပြန်သွားသည်။
- Address column များ (အမည်တွင် `address` ပါသော) သည် ရှိပါက
  `addressPattern` ကို သုံးသည်။

### Theme

```json
"theme": {
  "dark": true,
  "tokens": { "bg": "#06202a", "accent-bright": "#22d3ee" }
}
```

- `dark` က token များ ထပ်တင်မည့် built-in base (dark/light) ကို
  ရွေးသည်။ မဖော်ပြသော token များသည် base တန်ဖိုးများ
  ဆက်ရှိနေသည်။
- Token key များသည် `--` မပါသော CSS အရောင် token အမည်များ
  ဖြစ်ပြီး allowlist အတွင်းသာ ဖြစ်သည် — `bg`၊ `bg-deep`၊
  `surface`၊ `surface-2`၊ `hover`၊ `border`၊ `border-soft`၊
  `text`၊ `text-2`၊ `text-3`၊ `muted`၊ `muted-2`၊ `accent`၊
  `accent-bright`၊ `accent-soft-bg`၊ `accent-soft-text`၊
  `on-accent-soft`၊ `driver-bg`၊ `ok`၊ `ok-bg`၊ `ok-text`၊
  `warn`၊ `warn-bg`၊ `warn-deep`၊ `warn-text`၊ `danger-solid`၊
  `danger`၊ `danger-bg`၊ `danger-bright`၊ `danger-deep`၊
  `danger-soft`၊ `danger-text`၊ `pk`၊ `fk`၊ `fk-bright`၊ `null`၊
  `blob`၊ `row-hover`၊ `change-bg`၊ `shadow`၊ `editor-bg`၊
  `editor-active`၊ `editor-selection`၊ `cm-keyword`၊ `cm-number`၊
  `cm-operator`၊ `cm-string`၊ `cm-type`။
- တန်ဖိုးများ — `#rgb`၊ `#rgba`၊ `#rrggbb`၊ `#rrggbbaa`၊
  `rgb(r, g, b)` သို့မဟုတ် `rgba(r, g, b, a)`၊ component ≤ 255။
  အခြား မည်သည့်အရာမျှ မရပါ။
- Theme ကို Settings → Theme တွင် ရွေးပါ။ Plugin ကို နောက်ပိုင်း
  disable/remove လုပ်ပါက display သည် system base သို့ ပြန်သွားပြီး
  သိမ်းထားသော ရွေးချယ်မှုကို ဆက်ထားသည်။ ပြန် enable လုပ်ပါက
  ပြန်ရသည်။ Contrast ကို ကိုယ်တိုင် စစ်ပါ — app က စာသားအရောင်ကို
  ပြန်မညှိပေးပါ။
