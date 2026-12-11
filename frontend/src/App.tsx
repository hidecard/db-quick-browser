import { useCallback, useEffect, useRef, useState } from 'react';
import {
  api, errorMessage, isWails,
  type Cell, type HistoryEntry, type Page, type Profile,
  type QueryResult, type SessionInfo, type TableDetail, type TableInfo,
} from './lib/api';

type Tab = 'grid' | 'sql' | 'conn';

const emptyProfile = (): Profile => ({
  id: 0, name: '', driver: 'sqlite', path: '', host: '', port: 0,
  database: '', username: '', group: '', color: 'local', readOnly: false,
  connectTimeoutSec: 5, queryTimeoutSec: 30, createdAt: '', updatedAt: '',
});

function CellView({ cell, isFK }: { cell: Cell; isFK: boolean }) {
  if (cell.kind === 'null') return <span className="null">NULL</span>;
  if (cell.kind === 'bytes') {
    return <span className="blob" title={`${cell.size ?? 0} bytes`}>{cell.preview}… ({cell.size} B)</span>;
  }
  const text = cell.preview ?? cell.value;
  if (isFK) return <span className="fk" title="Foreign key">{text} ↗</span>;
  return <span title={cell.preview ? cell.value : undefined}>{text}</span>;
}

export default function App() {
  const [tab, setTab] = useState<Tab>('grid');
  const [profiles, setProfiles] = useState<Profile[]>([]);
  const [session, setSession] = useState<SessionInfo | null>(null);
  const [tables, setTables] = useState<TableInfo[]>([]);
  const [detail, setDetail] = useState<TableDetail | null>(null);
  const [page, setPage] = useState<Page | null>(null);
  const [pageNum, setPageNum] = useState(1);
  const [pageSize, setPageSize] = useState(100);
  const [search, setSearch] = useState('');
  const [sortColumn, setSortColumn] = useState('');
  const [sortDesc, setSortDesc] = useState(false);
  const [sql, setSql] = useState(
    "-- နေ့အလိုက် order အရေအတွက်\nSELECT date(created_at) AS day, COUNT(*) AS orders\nFROM orders\nGROUP BY day ORDER BY day DESC LIMIT 7;",
  );
  const [result, setResult] = useState<QueryResult | null>(null);
  const [history, setHistory] = useState<HistoryEntry[]>([]);
  const [form, setForm] = useState<Profile>(emptyProfile());
  const [notice, setNotice] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const searchTimer = useRef<number | undefined>(undefined);

  const readOnly = session?.readOnly ?? false;

  const refreshProfiles = useCallback(async () => {
    try {
      setProfiles(await api.ListProfiles());
    } catch (e) {
      setError(errorMessage(e));
    }
  }, []);

  const refreshHistory = useCallback(async () => {
    try {
      setHistory(await api.ListHistory(50));
    } catch {
      // history is best-effort in the UI
    }
  }, []);

  useEffect(() => {
    void refreshProfiles();
    void refreshHistory();
  }, [refreshProfiles, refreshHistory]);

  const loadPage = useCallback(
    async (
      sess: SessionInfo, table: string, p: number, size: number,
      term: string, sort: string, desc: boolean,
    ) => {
      const data = await api.FetchPage(sess.id, {
        table, page: p, pageSize: size, sortColumn: sort, sortDesc: desc,
        search: term, filters: [],
      });
      setPage(data);
      setPageNum(p);
    },
    [],
  );

  const openTable = useCallback(
    async (sess: SessionInfo, table: string) => {
      setError('');
      const d = await api.DescribeTable(sess.id, table);
      setDetail(d);
      setSearch('');
      setSortColumn('');
      setSortDesc(false);
      await loadPage(sess, table, 1, pageSize, '', '', false);
    },
    [loadPage, pageSize],
  );

  const connect = async (profile: Profile) => {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      if (session) await api.Disconnect(session.id);
      const sess = await api.ConnectProfile(profile.id);
      setSession(sess);
      const list = await api.ListTables(sess.id);
      setTables(list);
      setNotice(`Connected: ${sess.profileName} · SQLite ${sess.serverVersion}${sess.readOnly ? ' · read-only' : ''}`);
      if (list.length > 0) {
        await openTable(sess, list[0].name);
        setTab('grid');
      }
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  const onSearch = (term: string) => {
    setSearch(term);
    window.clearTimeout(searchTimer.current);
    searchTimer.current = window.setTimeout(() => {
      if (session && detail) {
        void loadPage(session, detail.table.name, 1, pageSize, term, sortColumn, sortDesc)
          .catch((e) => setError(errorMessage(e)));
      }
    }, 300);
  };

  const onSort = (column: string) => {
    if (!session || !detail) return;
    const desc = sortColumn === column ? !sortDesc : false;
    setSortColumn(column);
    setSortDesc(desc);
    void loadPage(session, detail.table.name, 1, pageSize, search, column, desc)
      .catch((e) => setError(errorMessage(e)));
  };

  const runQuery = async () => {
    if (!session) {
      setError('အရင် connection တစ်ခု ချိတ်ပါ (Connections tab)');
      return;
    }
    setBusy(true);
    setError('');
    try {
      setResult(await api.RunQuery(session.id, sql));
      // DDL may have changed the schema; refresh the table list.
      setTables(await api.ListTables(session.id));
    } catch (e) {
      setResult(null);
      setError(errorMessage(e));
    } finally {
      setBusy(false);
      void refreshHistory();
    }
  };

  const testConnection = async () => {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      const r = await api.TestConnection(form);
      setNotice(`✓ ${r.message}${r.readOnly ? ' · read-only' : ''}`);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  const saveProfile = async () => {
    setBusy(true);
    setError('');
    try {
      const saved = await api.SaveProfile({
        ...form,
        color: form.readOnly ? 'prod' : 'local',
      });
      setForm(saved);
      setNotice(`Saved profile: ${saved.name}`);
      await refreshProfiles();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  const fkColumns = new Set(detail?.foreignKeys.map((fk) => fk.fromColumn) ?? []);

  return (
    <div className="win">
      <header className="titlebar">
        <span className="dot" style={{ background: '#f87171' }} />
        <span className="dot" style={{ background: '#fbbf24' }} />
        <span className="dot" style={{ background: '#34d399' }} />
        <span className="t">DB Quick-Browser</span>
        {!isWails() && <span className="mock-badge">browser mock · sample data</span>}
        <span className="kbd">Ctrl+K ရှာရန်</span>
      </header>

      <nav className="tabs">
        <button className={tab === 'grid' ? 'tab on' : 'tab'} onClick={() => setTab('grid')}>▦ Data Grid</button>
        <button className={tab === 'sql' ? 'tab on' : 'tab'} onClick={() => setTab('sql')}>&lt;/&gt; SQL Runner</button>
        <button className={tab === 'conn' ? 'tab on' : 'tab'} onClick={() => setTab('conn')}>⚡ Connections</button>
      </nav>

      <div className="body">
        <aside className="side">
          <h4>CONNECTIONS</h4>
          {profiles.length === 0 && <p className="hint">Profile မရှိသေးဘူး — Connections tab မှာ ထည့်ပါ</p>}
          {profiles.map((p) => (
            <div
              key={p.id}
              className={session?.profileId === p.id ? 'conn on' : 'conn'}
              onClick={() => void connect(p)}
              title={p.path}
            >
              🗄 {p.name}
              <span className={p.readOnly ? 'pill prod' : 'pill local'}>
                {p.readOnly ? 'PROD · RO' : 'LOCAL'}
              </span>
            </div>
          ))}
          <h4>TABLES</h4>
          {!session && <p className="hint">Connection ရွေးပြီး ချိတ်ပါ</p>}
          {tables.map((t) => (
            <div
              key={t.name}
              className={detail?.table.name === t.name ? 'tbl on' : 'tbl'}
              onClick={() => session && void openTable(session, t.name).catch((e) => setError(errorMessage(e)))}
            >
              {t.name}
              <span>{t.type === 'view' ? 'view' : t.rowEstimate >= 0 ? t.rowEstimate.toLocaleString() : '—'}</span>
            </div>
          ))}
        </aside>

        <main className="main">
          {readOnly && (
            <div className="banner">
              🔒 <b>Read-Only — {session?.profileName}</b> · ဒီ connection မှာ ပြင်/ဖျက် လုံးဝ လုပ်လို့မရပါ (DB session level lock)
            </div>
          )}
          {error && <div className="error-box">{error}</div>}
          {notice && <div className="notice-box">{notice}</div>}

          {tab === 'grid' && (
            <section>
              {!detail || !page ? (
                <p className="hint big">
                  {session ? 'ဘယ်ဘက်က table တစ်ခု ရွေးပါ' : 'အရင် connection တစ်ခု ချိတ်ပါ — sidebar က profile ကို နှိပ်ပါ'}
                </p>
              ) : (
                <>
                  <div className="toolbar">
                    <span className="name">{detail.table.name}</span>
                    <span className="meta">
                      SQLite · page {page.page} · {page.rows.length} rows
                      {detail.indexes.length > 0 && ` · ${detail.indexes.length} indexes`}
                    </span>
                    <input
                      className="search" placeholder="🔍 Quick search…"
                      value={search} onChange={(e) => onSearch(e.target.value)}
                    />
                    <button className="btn" disabled={readOnly} title={readOnly ? 'Read-only connection' : 'Phase 3 မှာ ပါမယ်'}>
                      ＋ Row
                    </button>
                    <button className="btn" disabled title="Phase 4 မှာ ပါမယ်">⬇ Export</button>
                  </div>
                  <div className="gridwrap">
                    <table>
                      <thead>
                        <tr>
                          {page.columns.map((c) => (
                            <th key={c.name} onClick={() => onSort(c.name)} title={`${c.type}${c.notNull ? ' NOT NULL' : ''} — sort လုပ်ရန် နှိပ်ပါ`}>
                              {c.name}{c.pk ? ' 🔑' : ''}{fkColumns.has(c.name) ? ' ↗' : ''}
                              {sortColumn === c.name ? (sortDesc ? ' ▼' : ' ▲') : ''}
                            </th>
                          ))}
                        </tr>
                      </thead>
                      <tbody>
                        {page.rows.map((row, i) => (
                          <tr key={i}>
                            {row.map((cell, j) => (
                              <td key={j} className={page.columns[j]?.pk ? 'pk' : ''}>
                                <CellView cell={cell} isFK={fkColumns.has(page.columns[j]?.name ?? '')} />
                              </td>
                            ))}
                          </tr>
                        ))}
                        {page.rows.length === 0 && (
                          <tr><td colSpan={page.columns.length} className="hint">Row မရှိဘူး</td></tr>
                        )}
                      </tbody>
                    </table>
                  </div>
                  <div className="foot">
                    <button
                      className="btn" disabled={pageNum <= 1}
                      onClick={() => session && void loadPage(session, detail.table.name, pageNum - 1, pageSize, search, sortColumn, sortDesc)}
                    >‹ Prev</button>
                    <span>Page {pageNum}</span>
                    <button
                      className="btn" disabled={!page.hasMore}
                      onClick={() => session && void loadPage(session, detail.table.name, pageNum + 1, pageSize, search, sortColumn, sortDesc)}
                    >Next ›</button>
                    <select
                      className="pagesize" value={pageSize}
                      onChange={(e) => {
                        const size = Number(e.target.value);
                        setPageSize(size);
                        if (session) void loadPage(session, detail.table.name, 1, size, search, sortColumn, sortDesc);
                      }}
                    >
                      <option value={100}>100 / page</option>
                      <option value={500}>500 / page</option>
                      <option value={1000}>1000 / page</option>
                    </select>
                    <span className="sp" />
                    <span>{page.durationMs} ms · hasMore {page.hasMore ? '✓' : '✗'}</span>
                  </div>
                </>
              )}
            </section>
          )}

          {tab === 'sql' && (
            <section>
              <div className="toolbar">
                <span className="name">Query</span>
                <span className="meta">{session ? `${session.profileName} · SQLite ${session.serverVersion}` : 'not connected'}</span>
                <span className="sp" />
                <button className="btn primary" disabled={busy} onClick={() => void runQuery()}>
                  ▶ Run&nbsp; Ctrl+Enter
                </button>
              </div>
              <textarea
                className="sql-editor" value={sql} spellCheck={false} rows={7}
                onChange={(e) => setSql(e.target.value)}
                onKeyDown={(e) => {
                  if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
                    e.preventDefault();
                    void runQuery();
                  }
                }}
              />
              {result && (
                <>
                  <div className="telemetry">
                    <span>⏱ <b>{result.durationMs} ms</b></span>
                    <span>Kind <b>{result.kind}</b></span>
                    {result.columns.length > 0
                      ? <span>Rows <b>{result.rowsReturned}</b>{result.truncated && ' (truncated at 10,000)'}</span>
                      : <span>Affected <b>{result.rowsAffected}</b></span>}
                    <span>Status <b>✓ success</b></span>
                  </div>
                  {result.columns.length > 0 && (
                    <div className="gridwrap">
                      <table>
                        <thead>
                          <tr>{result.columns.map((c) => <th key={c}>{c}</th>)}</tr>
                        </thead>
                        <tbody>
                          {result.rows.map((row, i) => (
                            <tr key={i}>
                              {row.map((cell, j) => (
                                <td key={j}><CellView cell={cell} isFK={false} /></td>
                              ))}
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                  )}
                </>
              )}
              <h4 className="section-h">HISTORY (နှိပ်ရင် editor ထဲ ပြန်ထည့်မယ်)</h4>
              {history.length === 0 && <p className="hint">History မရှိသေးဘူး</p>}
              {history.map((h) => (
                <div key={h.id} className="history-row" onClick={() => setSql(h.sql)} title={h.error || h.createdAt}>
                  <span className={h.success ? 'ok' : 'fail'}>{h.success ? '✓' : '✗'}</span>
                  <code>{h.sql.replace(/\s+/g, ' ').slice(0, 90)}</code>
                  <span className="meta">{h.kind} · {h.durationMs} ms</span>
                </div>
              ))}
            </section>
          )}

          {tab === 'conn' && (
            <section>
              <div className="card">
                <h3>{form.id ? 'Profile ပြင်ရန်' : 'Connection အသစ်'} (SQLite)</h3>
                <p>Phase 1 က SQLite file ပဲ ပါတယ်။ MySQL/PostgreSQL + password keyring က Phase 2 မှာ ပါမယ်။</p>
                <div className="row2">
                  <div className="field">
                    <label>နာမည်</label>
                    <input value={form.name} placeholder="atuthin-local"
                      onChange={(e) => setForm({ ...form, name: e.target.value })} />
                  </div>
                  <div className="field">
                    <label>Driver</label>
                    <select value={form.driver} onChange={(e) => setForm({ ...form, driver: e.target.value })}>
                      <option value="sqlite">SQLite file</option>
                      <option value="mysql" disabled>MySQL (Phase 2)</option>
                      <option value="postgres" disabled>PostgreSQL (Phase 2)</option>
                    </select>
                  </div>
                </div>
                <div className="field">
                  <label>SQLite file path</label>
                  <input value={form.path} placeholder="/path/to/database.db"
                    onChange={(e) => setForm({ ...form, path: e.target.value })} />
                </div>
                <label className="switch">
                  <input
                    type="checkbox" checked={form.readOnly}
                    onChange={(e) => setForm({ ...form, readOnly: e.target.checked })}
                  />
                  🔒 <b>Read-Only</b>
                  <span className="meta">Production ဆိုရင် ON ထားပါ — DB file ကိုယ်တိုင် write ငြင်းမယ် (mode=ro)</span>
                </label>
                <div className="toolbar">
                  <button className="btn" disabled={busy} onClick={() => void testConnection()}>✓ Test Connection</button>
                  <button className="btn primary" disabled={busy} onClick={() => void saveProfile()}>သိမ်းမယ်</button>
                  {form.id !== 0 && (
                    <button className="btn" onClick={() => setForm(emptyProfile())}>အသစ်</button>
                  )}
                </div>
              </div>

              <div className="card">
                <h3>Saved profiles</h3>
                {profiles.length === 0 && <p className="hint">Profile မရှိသေးဘူး</p>}
                {profiles.map((p) => (
                  <div key={p.id} className="profile-row">
                    <span>🗄 <b>{p.name}</b> <span className="meta">{p.path}</span></span>
                    <span className={p.readOnly ? 'pill prod' : 'pill local'}>
                      {p.readOnly ? 'PROD · RO' : 'LOCAL'}
                    </span>
                    <button className="btn" disabled={busy} onClick={() => void connect(p)}>Connect</button>
                    <button className="btn" onClick={() => setForm(p)}>Edit</button>
                    <button
                      className="btn danger"
                      onClick={() => void api.DeleteProfile(p.id).then(refreshProfiles).catch((e) => setError(errorMessage(e)))}
                    >Delete</button>
                  </div>
                ))}
                <p className="hint" style={{ marginTop: 10 }}>
                  အရောင် label: <span className="pill local">LOCAL</span> အစိမ်း{' '}
                  <span className="pill stage">STAGING</span> အဝါ{' '}
                  <span className="pill prod">PROD · RO</span> အနီ — ဘယ် DB ထဲရောက်နေလဲ တစ်ချက်ကြည့်ရုံနဲ့ သိအောင်။
                </p>
              </div>
            </section>
          )}
        </main>
      </div>
    </div>
  );
}
