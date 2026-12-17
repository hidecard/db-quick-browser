/* Database Engineering Studio web demo (formerly DB Quick-Browser): sql.js (SQLite/WASM, MIT) over an
   in-memory sample shop database. Demo subset only — no server,
   no real database connections. Engine loads from cdnjs pinned
   1.10.3 with SRI (see index.html); failure shows the fallback. */
(function () {
  "use strict";

  /* ---------- EN/MY (shares the site's dbqb-lang choice) ---------- */
  var MY = {
    nav_features: "လုပ်ဆောင်ချက်များ",
    nav_download: "ဒေါင်းလုဒ်",
    nav_security: "လုံခြုံရေး",
    title: "Web demo — သင့် browser ထဲက SQLite",
    subset: "<strong>Demo အပိုင်းသေးလေးပါ၊ desktop app မဟုတ်ပါ။</strong> ဒီစာမျက်နှာက WebAssembly အဖြစ် compile လုပ်ထားတဲ့ SQLite (<a href=\"https://sql.js.org/\">sql.js</a>, MIT) ကို မြန်မာဆန်တဲ့ နမူနာ ဆိုင် database သေးသေးလေး (<code>users</code>, <code>products</code>, <code>orders</code>) ပေါ်မှာ သင့် browser ထဲမှာပဲ run ပါတယ်။ Server ဆီ ဘာမှ မပို့သလို database အစစ်တွေနဲ့လည်း ချိတ်ဆက်လို့ မရပါ။ Desktop app မှာ MySQL/PostgreSQL/SQL Server/Oracle/Redis/MongoDB၊ SQL preview ပါတဲ့ လုံခြုံတဲ့ ပြင်ဆင်မှု၊ backup နဲ့ နောက်ထပ် အများကြီး ပါပါတယ် — <a href=\"../#download\">ဒီမှာ ဒေါင်းလုဒ်လုပ်ပါ</a>။",
    loading: "SQLite (WebAssembly) ကို load လုပ်နေပါတယ်…",
    fb_title: "Demo engine ကို load လုပ်လို့ မရပါ။",
    fb_body: "sql.js ကို cdnjs CDN ကနေ load လုပ်ပါတယ် (pinned version + Subresource Integrity hash)။ သင့် network သို့မဟုတ် browser က ပိတ်ထားတာ ဖြစ်နိုင်ပါတယ်။ Connection စစ်ပြီး reload လုပ်ပါ၊ ဒါမှမဟုတ် desktop app ကို ဒေါင်းလုဒ်လုပ်ပါ — သူက CDN လုံးဝ မလိုပါ။",
    fb_dl: "Database Engineering Studio ကို ဒေါင်းလုဒ်လုပ်ရန်",
    tables: "Table များ",
    reset: "နမူနာ data ကို reset လုပ်ရန်",
    reset_hint: "INSERT / UPDATE / DELETE တွေက in-memory copy ပေါ်မှာပဲ run ပါတယ်။ Reset က မူလနမူနာကို ပြန်ထားပေးပါတယ်။",
    runner: "SQL runner",
    runner_hint: "In-memory copy ပေါ်မှာ SELECT, WITH, INSERT, UPDATE, DELETE ခွင့်ပြုပါတယ်။ DDL (DROP/ALTER/CREATE), PRAGMA နဲ့ ATTACH ကို ငြင်းပါတယ် — Reset ကိုပဲ သုံးပါ။",
    sql_label: "SQL",
    run: "Run (Ctrl+Enter)",
    footer: "Database Engineering Studio · MIT License · Demo engine: sql.js (MIT) via cdnjs, pinned + SRI",
    back: "Product site သို့ ပြန်သွားရန်"
  };
  var MSG = {
    en: {
      ready: "Ready — sample database loaded in memory.",
      rows: function (n, ms) { return n + " row(s) · " + ms + " ms"; },
      affected: function (n, ms) { return n + " row(s) affected · " + ms + " ms"; },
      refused: "Refused: only SELECT / WITH / INSERT / UPDATE / DELETE are allowed in the demo.",
      empty: "Enter a SQL statement first.",
      reset: "Sample data reset.",
      error: "Error: "
    },
    my: {
      ready: "အသင့်ဖြစ်ပါပြီ — နမူနာ database ကို memory ထဲ load လုပ်ပြီးပါပြီ။",
      rows: function (n, ms) { return "row " + n + " ခု · " + ms + " ms"; },
      affected: function (n, ms) { return "row " + n + " ခု ထိခိုက်ပါတယ် · " + ms + " ms"; },
      refused: "ငြင်းပါတယ် — demo မှာ SELECT / WITH / INSERT / UPDATE / DELETE ပဲ ခွင့်ပြုပါတယ်။",
      empty: "SQL statement အရင် ထည့်ပါ။",
      reset: "နမူနာ data ကို reset လုပ်ပြီးပါပြီ။",
      error: "အမှား: "
    }
  };
  var lang = "en";
  var nodes = Array.prototype.slice.call(document.querySelectorAll("[data-i18n]"));
  var EN = {};
  nodes.forEach(function (el) { EN[el.getAttribute("data-i18n")] = el.innerHTML; });
  function applyLang(next) {
    lang = next === "my" ? "my" : "en";
    nodes.forEach(function (el) {
      var key = el.getAttribute("data-i18n");
      el.innerHTML = lang === "my" && MY[key] ? MY[key] : EN[key];
    });
    document.documentElement.lang = lang;
    document.getElementById("lang-en").classList.toggle("on", lang !== "my");
    document.getElementById("lang-my").classList.toggle("on", lang === "my");
    try { localStorage.setItem("dbqb-lang", lang); } catch (e) { /* private mode */ }
  }
  document.getElementById("lang-en").addEventListener("click", function () { applyLang("en"); });
  document.getElementById("lang-my").addEventListener("click", function () { applyLang("my"); });
  try { if (localStorage.getItem("dbqb-lang") === "my") applyLang("my"); } catch (e) { /* ignore */ }

  /* ---------- Sample database (Myanmar-flavoured shop) ---------- */
  var SEED = [
    "CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL, city TEXT NOT NULL, joined TEXT NOT NULL);",
    "CREATE TABLE products (id INTEGER PRIMARY KEY, name TEXT NOT NULL, category TEXT NOT NULL, price_mmk INTEGER NOT NULL, stock INTEGER NOT NULL);",
    "CREATE TABLE orders (id INTEGER PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id), product_id INTEGER NOT NULL REFERENCES products(id), qty INTEGER NOT NULL, total_mmk INTEGER NOT NULL, status TEXT NOT NULL, ordered_on TEXT NOT NULL);",
    "INSERT INTO users VALUES " +
      "(1,'Aung Khant','Yangon','2025-01-14'),(2,'Thiri Nanda','Mandalay','2025-02-03')," +
      "(3,'Min Thu','Naypyidaw','2025-03-21'),(4,'Ei Mon','Bago','2025-04-09')," +
      "(5,'Kaung Htet','Taunggyi','2025-05-17'),(6,'May Zin','Mawlamyine','2025-06-28')," +
      "(7,'Htet Aung','Yangon','2025-08-11'),(8,'Nilar Win','Mandalay','2025-09-30');",
    "INSERT INTO products VALUES " +
      "(1,'Shan noodles (pack)','Food',3500,120),(2,'Tea leaf salad kit','Food',6500,64)," +
      "(3,'Longyi — cotton','Clothing',18000,45),(4,'Thanaka powder 100g','Beauty',4500,200)," +
      "(5,'Myanmar coffee beans 500g','Drink',15000,80),(6,'Palm sugar 1kg','Food',5200,95)," +
      "(7,'Bamboo basket','Home',9000,30),(8,'Green tea 250g','Drink',7000,150);",
    "INSERT INTO orders VALUES " +
      "(1,1,5,2,30000,'delivered','2026-11-02'),(2,2,3,1,18000,'delivered','2026-11-05')," +
      "(3,1,1,10,35000,'delivered','2026-11-09'),(4,3,4,4,18000,'shipped','2026-11-15')," +
      "(5,4,2,3,19500,'delivered','2026-11-18'),(6,5,8,2,14000,'pending','2026-11-22')," +
      "(7,6,6,5,26000,'shipped','2026-11-25'),(8,7,7,1,9000,'pending','2026-12-01')," +
      "(9,8,5,1,15000,'delivered','2026-12-04'),(10,2,1,6,21000,'pending','2026-12-08');"
  ].join("\n");

  var EXAMPLES = [
    ["Top customers", "SELECT u.name, u.city, COUNT(o.id) AS orders, SUM(o.total_mmk) AS spent_mmk\nFROM users u JOIN orders o ON o.user_id = u.id\nGROUP BY u.id ORDER BY spent_mmk DESC;"],
    ["Sales by city", "SELECT u.city, SUM(o.total_mmk) AS revenue_mmk\nFROM orders o JOIN users u ON u.id = o.user_id\nGROUP BY u.city ORDER BY revenue_mmk DESC;"],
    ["Low stock", "SELECT name, category, stock FROM products WHERE stock < 50 ORDER BY stock;"],
    ["Add a customer", "INSERT INTO users (name, city, joined) VALUES ('Su Myat', 'Pathein', '2026-12-13');"],
    ["Mark shipped", "UPDATE orders SET status = 'shipped' WHERE status = 'pending';"]
  ];

  var db = null;
  var currentTable = "users";
  var $ = function (id) { return document.getElementById(id); };

  function esc(v) {
    if (v === null || v === undefined) return "<em>NULL</em>";
    return String(v).replace(/[&<>"']/g, function (c) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c];
    });
  }
  function renderTable(tableEl, columns, values) {
    var html = "<thead><tr>" + columns.map(function (c) { return "<th>" + esc(c) + "</th>"; }).join("") + "</tr></thead><tbody>";
    values.forEach(function (row) {
      html += "<tr>" + row.map(function (v) { return "<td>" + esc(v) + "</td>"; }).join("") + "</tr>";
    });
    tableEl.innerHTML = html + "</tbody>";
  }
  function query(sql) {
    var res = db.exec(sql);
    return res.length ? res[0] : { columns: [], values: [] };
  }
  function refreshTables() {
    var names = query("SELECT name FROM sqlite_master WHERE type='table' ORDER BY name").values
      .map(function (r) { return r[0]; });
    $("table-list").innerHTML = "";
    names.forEach(function (name) {
      var count = query('SELECT COUNT(*) FROM "' + name + '"').values[0][0];
      var btn = document.createElement("button");
      btn.type = "button";
      btn.className = name === currentTable ? "on" : "";
      btn.innerHTML = "<span>" + esc(name) + "</span><span class=\"count\">" + count + "</span>";
      btn.addEventListener("click", function () { currentTable = name; refreshTables(); showTable(); });
      $("table-list").appendChild(btn);
    });
  }
  function showTable() {
    var r = query('SELECT * FROM "' + currentTable + '" LIMIT 100');
    $("grid-title").textContent = currentTable;
    renderTable($("grid"), r.columns, r.values);
  }
  function seed() {
    if (db) db.close();
    db = new SQL.Database();
    db.run(SEED);
    currentTable = "users";
    refreshTables();
    showTable();
  }

  /* Allowlist check: strip strings/comments, then every statement
     must start with SELECT/WITH/INSERT/UPDATE/DELETE. */
  function allowed(sql) {
    var stripped = sql
      .replace(/--[^\n]*/g, " ")
      .replace(/\/\*[\s\S]*?\*\//g, " ")
      .replace(/'(?:[^']|'')*'/g, "''")
      .replace(/"(?:[^"]|"")*"/g, '""');
    var stmts = stripped.split(";").map(function (s) { return s.trim(); }).filter(Boolean);
    if (!stmts.length) return false;
    return stmts.every(function (s) {
      return /^(SELECT|WITH|INSERT|UPDATE|DELETE)\b/i.test(s);
    });
  }

  function runSql() {
    var sql = $("sql").value.trim();
    var status = $("run-status");
    if (!sql) { status.textContent = MSG[lang].empty; return; }
    if (!allowed(sql)) { status.textContent = MSG[lang].refused; return; }
    var t0 = performance.now();
    try {
      var res = db.exec(sql);
      var ms = Math.max(1, Math.round(performance.now() - t0));
      var last = res.length ? res[res.length - 1] : null;
      if (last && last.columns.length) {
        renderTable($("result"), last.columns, last.values);
        status.textContent = MSG[lang].rows(last.values.length, ms);
      } else {
        $("result").innerHTML = "";
        status.textContent = MSG[lang].affected(db.getRowsModified(), ms);
      }
      refreshTables();
      showTable();
    } catch (e) {
      status.textContent = MSG[lang].error + e.message;
    }
  }

  var SQL = null;
  function fail() {
    $("demo-status").hidden = true;
    $("demo-fallback").hidden = false;
  }
  if (typeof initSqlJs !== "function") {
    fail();
    return;
  }
  initSqlJs({
    locateFile: function (file) {
      return "https://cdnjs.cloudflare.com/ajax/libs/sql.js/1.10.3/" + file;
    }
  }).then(function (sql) {
    SQL = sql;
    seed();
    var ex = $("examples");
    EXAMPLES.forEach(function (pair) {
      var b = document.createElement("button");
      b.type = "button";
      b.textContent = pair[0];
      b.addEventListener("click", function () { $("sql").value = pair[1]; runSql(); });
      ex.appendChild(b);
    });
    $("run-btn").addEventListener("click", runSql);
    $("sql").addEventListener("keydown", function (e) {
      if ((e.ctrlKey || e.metaKey) && e.key === "Enter") runSql();
    });
    $("reset-btn").addEventListener("click", function () {
      seed();
      $("result").innerHTML = "";
      $("run-status").textContent = MSG[lang].reset;
    });
    $("demo-app").hidden = false;
    $("demo-status").textContent = MSG[lang].ready;
    runSql();
  }).catch(fail);
})();
