import { useCallback, useEffect, useRef, useState } from 'react';
import {
  api, errorMessage, isWails,
  type Cell, type HistoryEntry, type Page, type Profile,
  type QueryResult, type SecretStoreInfo, type SessionInfo,
  type TableDetail, type TableInfo, type UIState,
} from './lib/api';

type Tab = 'grid' | 'sql' | 'conn';

const emptyProfile = (): Profile => ({
  id: 0, name: '', driver: 'sqlite', path: '', host: '', port: 0,
  database: '', username: '', schema: '', tlsMode: '', tlsCaPath: '',
  secretRef: '', hasPassword: false, password: '', draftToken: '',
  group: '', color: 'local', readOnly: false,
  connectTimeoutSec: 5, queryTimeoutSec: 30,
  createdAt: '', updatedAt: '', lastUsedAt: '',
});

const isRemote = (driver: string): boolean => driver === 'mysql' || driver === 'postgres';
const defaultPort = (driver: string): number => (driver === 'mysql' ? 3306 : driver === 'postgres' ? 5432 : 0);

function driverLabel(driver: string): string {
  if (driver === 'mysql') return 'MySQL';
  if (driver === 'postgres') return 'PostgreSQL';
  return 'SQLite';
}

function driverShort(driver: string): string {
  if (driver === 'mysql') return 'MySQL';
  if (driver === 'postgres') return 'PG';
  return 'SQLite';
}

function driverIcon(driver: string): string {
  if (driver === 'mysql') return '🐬';
  if (driver === 'postgres') return '🐘';
  return '🗄';
}

function profileSummary(p: Profile): string {
  if (!isRemote(p.driver)) return p.path;
  const auth = p.username ? `${p.username}@` : '';
  const schema = p.driver === 'postgres' && p.schema && p.schema !== 'public' ? ` · schema ${p.schema}` : '';
  return `${auth}${p.host}:${p.port || defaultPort(p.driver)}/${p.database}${schema}`;
}

function ColorPill({ profile }: { profile: Profile }) {
  const cls = profile.color === 'prod' ? 'pill prod' : profile.color === 'staging' ? 'pill stage' : 'pill local';
  const label = profile.color === 'prod' ? 'PROD' : profile.color === 'staging' ? 'STAGING' : 'LOCAL';
  return <span className={cls}>{label}{profile.readOnly ? ' · RO' : ''}</span>;
}

function DriverPill({ driver }: { driver: string }) {
  return <span className="pill driver">{driverShort(driver)}</span>;
}

function fileBaseName(path: string): string {
  const file = path.split(/[\\/]/).pop() ?? path;
  return file.replace(/\.(db|sqlite|sqlite3)$/i, '');
}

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
  const [urlInput, setUrlInput] = useState('');
  const [urlNote, setUrlNote] = useState('');
  const [secretInfo, setSecretInfo] = useState<SecretStoreInfo | null>(null);
  const [highlightId, setHighlightId] = useState<number | null>(null);
  const [notice, setNotice] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const searchTimer = useRef<number | undefined>(undefined);
  // Last persisted UI state; merged into on every connect/table/tab change.
  const uiRef = useRef<UIState>({ profileId: 0, table: '', tab: 'grid' });
  // Don't persist (and clobber the saved state) before restore has run.
  const restoredRef = useRef(false);

  const readOnly = session?.readOnly ?? false;

  const persistUI = useCallback((partial: Partial<UIState>) => {
    uiRef.current = { ...uiRef.current, ...partial };
    if (!restoredRef.current) return;
    void api.SetUIState({ ...uiRef.current }).catch(() => {
      // UI-state persistence is best-effort
    });
  }, []);

  const changeTab = useCallback(
    (next: Tab) => {
      setTab(next);
      persistUI({ tab: next });
    },
    [persistUI],
  );

  const refreshProfiles = useCallback(async (silent = false): Promise<Profile[]> => {
    try {
      const list = await api.ListProfiles();
      setProfiles(list);
      return list;
    } catch (e) {
      if (!silent) setError(errorMessage(e));
      return [];
    }
  }, []);

  const refreshHistory = useCallback(async () => {
    try {
      setHistory(await api.ListHistory(50));
    } catch {
      // history is best-effort in the UI
    }
  }, []);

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
      persistUI({ table });
    },
    [loadPage, pageSize, persistUI],
  );

  const connect = useCallback(
    async (profile: Profile, opts?: { table?: string; tab?: Tab }): Promise<boolean> => {
      setBusy(true);
      setError('');
      setNotice('');
      setHighlightId(null);
      try {
        if (session) await api.Disconnect(session.id);
        const sess = await api.ConnectProfile(profile.id);
        setSession(sess);
        const list = await api.ListTables(sess.id);
        setTables(list);
        setNotice(
          `Connected: ${sess.profileName} · ${driverLabel(sess.driver)} ${sess.serverVersion}` +
            `${sess.readOnly ? ' · read-only' : ''}`,
        );
        persistUI({ profileId: profile.id, table: '' });
        // Backend bumps lastUsedAt; re-list so the sidebar is recent-first.
        void refreshProfiles(true);
        const target = opts?.table && list.some((t) => t.name === opts.table)
          ? opts.table
          : list[0]?.name;
        if (target) {
          await openTable(sess, target);
          const nextTab = opts?.tab ?? 'grid';
          setTab(nextTab);
          persistUI({ tab: nextTab });
        } else {
          setDetail(null);
          setPage(null);
        }
        return true;
      } catch (e) {
        setError(errorMessage(e));
        return false;
      } finally {
        setBusy(false);
      }
    },
    [session, openTable, persistUI, refreshProfiles],
  );

  // Initial load + session restore. SQLite auto-reconnects and reopens the
  // saved table; remote profiles never auto-connect (they may need network
  // / VPN and hit production) — highlight and let the user click.
  useEffect(() => {
    void (async () => {
      void refreshHistory();
      void api.SecretStoreInfo().then(setSecretInfo).catch(() => {
        // older backend without the method: no banner
      });
      const list = await refreshProfiles();
      let ui: UIState | null = null;
      try {
        ui = await api.GetUIState();
      } catch {
        ui = null;
      }
      const savedTab: Tab = ui?.tab === 'sql' || ui?.tab === 'conn' ? ui.tab : 'grid';
      uiRef.current = {
        profileId: ui?.profileId ?? 0,
        table: ui?.table ?? '',
        tab: savedTab,
      };
      restoredRef.current = true;
      const profile = ui ? list.find((p) => p.id === ui.profileId) : undefined;
      if (!ui || !profile) return;
      setTab(savedTab);
      if (profile.driver === 'sqlite') {
        const ok = await connect(profile, { table: ui.table, tab: savedTab });
        if (!ok) setHighlightId(profile.id);
      } else {
        setHighlightId(profile.id);
        setNotice(`Last session: ${profile.name} — click to reconnect`);
      }
    })();
    // Runs once on mount; connect/refresh closures capture initial state,
    // which is what restore wants (no session yet).
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Drag & drop: Wails emits "file-drop" with string[] paths. The handler
  // lives in a ref so we subscribe exactly once but always see fresh state.
  const dropHandlerRef = useRef<(paths: string[]) => void>(() => {});
  dropHandlerRef.current = (paths: string[]) => {
    const path = paths.find((p) => /\.(db|sqlite|sqlite3)$/i.test(p));
    if (!path) {
      setError('Drop a SQLite file (.db, .sqlite, .sqlite3) to open it');
      return;
    }
    void (async () => {
      try {
        let profile = profiles.find((p) => p.driver === 'sqlite' && p.path === path);
        if (!profile) {
          let name = fileBaseName(path) || 'sqlite-db';
          if (profiles.some((p) => p.name === name)) {
            let n = 2;
            while (profiles.some((p) => p.name === `${name}-${n}`)) n += 1;
            name = `${name}-${n}`;
          }
          profile = await api.SaveProfile({ ...emptyProfile(), name, driver: 'sqlite', path });
          await refreshProfiles(true);
        }
        await connect(profile);
      } catch (e) {
        setError(errorMessage(e));
      }
    })();
  };

  useEffect(() => {
    const prevent = (e: DragEvent) => e.preventDefault();
    window.addEventListener('dragover', prevent);
    window.addEventListener('drop', prevent);
    const off = window.runtime?.EventsOn?.('file-drop', (...data: unknown[]) => {
      const paths = Array.isArray(data[0]) ? data[0].filter((x): x is string => typeof x === 'string') : [];
      dropHandlerRef.current(paths);
    });
    return () => {
      window.removeEventListener('dragover', prevent);
      window.removeEventListener('drop', prevent);
      if (typeof off === 'function') off();
    };
  }, []);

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

  // --- Connection form ---

  const setDriver = (driver: string) => {
    setForm((f) => ({
      ...f,
      driver,
      port: isRemote(driver) ? defaultPort(driver) : f.port,
      tlsMode: isRemote(driver) && !f.tlsMode ? 'preferred' : f.tlsMode,
      schema: driver === 'postgres' && !f.schema ? 'public' : f.schema,
    }));
  };

  const setColor = (color: string) => {
    setForm((f) => ({ ...f, color, readOnly: color === 'prod' ? true : f.readOnly }));
  };

  const resetForm = () => {
    setForm(emptyProfile());
    setUrlInput('');
    setUrlNote('');
  };

  const editProfile = (p: Profile) => {
    setForm({
      ...p,
      password: '',
      draftToken: '',
      tlsMode: isRemote(p.driver) && !p.tlsMode ? 'preferred' : p.tlsMode,
      schema: p.driver === 'postgres' && !p.schema ? 'public' : p.schema,
    });
    setUrlInput('');
    setUrlNote('');
    changeTab('conn');
  };

  const browseSQLite = async () => {
    setError('');
    try {
      const path = await api.PickSQLiteFile();
      if (!path) return; // user cancelled
      setForm((f) => ({ ...f, path, name: f.name || fileBaseName(path) }));
    } catch (e) {
      setError(errorMessage(e));
    }
  };

  const fillFromURL = async () => {
    if (!urlInput.trim()) return;
    setBusy(true);
    setError('');
    try {
      const draft = await api.ParseConnectionURL(urlInput.trim());
      const d = draft.profile;
      setForm((f) => ({
        ...f,
        ...d,
        id: f.id,
        name: d.name || f.name,
        group: d.group || f.group,
        // Keep the existing saved password when editing and the URL had
        // none; a URL password arrives via draftToken, never in the form.
        hasPassword: f.id !== 0 && !draft.passwordSet ? f.hasPassword : d.hasPassword,
        secretRef: f.id !== 0 && !draft.passwordSet ? f.secretRef : d.secretRef,
        createdAt: f.id !== 0 ? f.createdAt : d.createdAt,
        lastUsedAt: f.id !== 0 ? f.lastUsedAt : d.lastUsedAt,
        password: '',
        draftToken: draft.draftToken,
        port: d.port || defaultPort(d.driver),
        tlsMode: isRemote(d.driver) && !d.tlsMode ? 'preferred' : d.tlsMode,
        schema: d.driver === 'postgres' && !d.schema ? 'public' : d.schema,
        readOnly: d.color === 'prod' ? true : d.readOnly,
      }));
      setUrlNote(
        draft.passwordSet
          ? '🔑 URL ထဲက password ကို Save လုပ်ရင် OS keyring ထဲ သိမ်းမယ်'
          : 'URL ထဲမှာ password မပါဘူး — လိုရင် အောက်မှာ ရိုက်ထည့်ပါ',
      );
      setUrlInput(''); // the pasted URL contains the password; don't keep it
    } catch (e) {
      setError(`Connection URL ဖတ်မရဘူး: ${errorMessage(e)}`);
    } finally {
      setBusy(false);
    }
  };

  const testConnection = async () => {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      const r = await api.TestConnection(form);
      const summary = r.serverVersion
        ? `${driverLabel(form.driver)} ${r.serverVersion} · ${r.durationMs} ms`
        : r.message;
      setNotice(`✓ ${summary}${r.readOnly ? ' · read-only' : ''}`);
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
        readOnly: form.color === 'prod' ? true : form.readOnly,
      });
      setForm({ ...saved, password: '', draftToken: '' });
      setUrlInput('');
      setUrlNote('');
      setNotice(`Saved profile: ${saved.name}`);
      await refreshProfiles();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  const deleteProfile = async (p: Profile) => {
    try {
      await api.DeleteProfile(p.id);
      if (form.id === p.id) resetForm();
      if (highlightId === p.id) setHighlightId(null);
      await refreshProfiles();
    } catch (e) {
      setError(errorMessage(e));
    }
  };

  const fkColumns = new Set(detail?.foreignKeys.map((fk) => fk.fromColumn) ?? []);
  const remote = isRemote(form.driver);

  const tlsField = (
    <div className="field">
      <label>TLS</label>
      <select
        value={form.tlsMode || 'preferred'}
        onChange={(e) => setForm({ ...form, tlsMode: e.target.value as Profile['tlsMode'] })}
      >
        <option value="disable">Disable</option>
        <option value="preferred">Preferred (TLS if server supports it)</option>
        <option value="required">Required (verify with CA)</option>
      </select>
    </div>
  );

  const caField = form.tlsMode === 'required' && (
    <div className="field">
      <label>CA certificate path</label>
      <input
        value={form.tlsCaPath} placeholder="/path/to/ca.pem (blank = system CA)"
        onChange={(e) => setForm({ ...form, tlsCaPath: e.target.value })}
      />
    </div>
  );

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
        <button className={tab === 'grid' ? 'tab on' : 'tab'} onClick={() => changeTab('grid')}>▦ Data Grid</button>
        <button className={tab === 'sql' ? 'tab on' : 'tab'} onClick={() => changeTab('sql')}>&lt;/&gt; SQL Runner</button>
        <button className={tab === 'conn' ? 'tab on' : 'tab'} onClick={() => changeTab('conn')}>⚡ Connections</button>
      </nav>

      <div className="body">
        <aside className="side">
          <h4>CONNECTIONS</h4>
          {profiles.length === 0 && <p className="hint">Profile မရှိသေးဘူး — Connections tab မှာ ထည့်ပါ</p>}
          {profiles.map((p) => (
            <div
              key={p.id}
              className={
                session?.profileId === p.id
                  ? 'conn on'
                  : highlightId === p.id
                    ? 'conn highlight'
                    : 'conn'
              }
              onClick={() => void connect(p)}
              title={profileSummary(p)}
            >
              <span>{driverIcon(p.driver)}</span>
              <span className="conn-name">
                {p.name}
                {p.group && <span className="conn-group">{p.group}</span>}
              </span>
              <span className="conn-pills">
                <DriverPill driver={p.driver} />
                <ColorPill profile={p} />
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
                  {session ? 'ဘယ်ဘက်က table တစ်ခု ရွေးပါ' : 'အရင် connection တစ်ခု ချိတ်ပါ — sidebar က profile ကို နှိပ်ပါ၊ ဒါမှမဟုတ် .db file ကို ဒီ window ထဲ drop လုပ်ပါ'}
                </p>
              ) : (
                <>
                  <div className="toolbar">
                    <span className="name">{detail.table.name}</span>
                    <span className="meta">
                      {session ? `${driverLabel(session.driver)} ${session.serverVersion} · ` : ''}
                      page {page.page} · {page.rows.length} rows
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
                <span className="meta">
                  {session ? `${session.profileName} · ${driverLabel(session.driver)} ${session.serverVersion}` : 'not connected'}
                </span>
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
              {secretInfo && secretInfo.backend !== 'keyring' && (
                <div className="warn-banner">
                  ⚠ <b>Password storage: {secretInfo.backend}</b>
                  {' — '}
                  {secretInfo.warning ?? 'OS keyring မရလို့ password တွေကို keyring ထဲ သိမ်းလို့မရသေးဘူး။'}
                </div>
              )}

              <div className="card">
                <h3>{form.id ? 'Profile ပြင်ရန်' : 'Connection အသစ်'} ({driverLabel(form.driver)})</h3>
                <p>
                  SQLite file ဒါမှမဟုတ် MySQL / PostgreSQL server ချိတ်လို့ရတယ်။
                  Password ကို OS keyring ထဲမှာပဲ သိမ်းတယ် — profile ထဲမှာ မသိမ်းဘူး။
                  .db file ကို window ထဲ drop လုပ်ရင်လည်း တန်းဖွင့်ပေးမယ်။
                </p>

                <div className="field">
                  <label>Connection URL paste ရန် (mysql://… · postgres://…)</label>
                  <div className="url-row">
                    <input
                      value={urlInput} placeholder="mysql://user:password@host:3306/database"
                      autoComplete="off" spellCheck={false}
                      onChange={(e) => setUrlInput(e.target.value)}
                      onKeyDown={(e) => {
                        if (e.key === 'Enter') void fillFromURL();
                      }}
                    />
                    <button className="btn" disabled={busy || !urlInput.trim()} onClick={() => void fillFromURL()}>
                      Fill from URL
                    </button>
                  </div>
                  {urlNote && <p className="url-note">{urlNote}</p>}
                </div>

                <div className="form-grid">
                  <div className="field">
                    <label>နာမည်</label>
                    <input value={form.name} placeholder="atuthin-local"
                      onChange={(e) => setForm({ ...form, name: e.target.value })} />
                  </div>
                  <div className="field">
                    <label>Driver</label>
                    <select value={form.driver} onChange={(e) => setDriver(e.target.value)}>
                      <option value="sqlite">SQLite file</option>
                      <option value="mysql">MySQL</option>
                      <option value="postgres">PostgreSQL</option>
                    </select>
                  </div>
                </div>

                {!remote && (
                  <div className="field">
                    <label>SQLite file path</label>
                    <div className="url-row">
                      <input value={form.path} placeholder="/path/to/database.db"
                        onChange={(e) => setForm({ ...form, path: e.target.value })} />
                      <button className="btn" disabled={busy} onClick={() => void browseSQLite()}>
                        Browse…
                      </button>
                    </div>
                  </div>
                )}

                {remote && (
                  <>
                    <div className="form-grid">
                      <div className="field">
                        <label>Host</label>
                        <input value={form.host} placeholder="db.example.com" autoComplete="off"
                          onChange={(e) => setForm({ ...form, host: e.target.value })} />
                      </div>
                      <div className="field">
                        <label>Port</label>
                        <input
                          type="number" min={1} max={65535}
                          value={form.port || ''} placeholder={String(defaultPort(form.driver))}
                          onChange={(e) => setForm({ ...form, port: Number(e.target.value) || 0 })}
                        />
                      </div>
                    </div>
                    <div className="form-grid">
                      <div className="field">
                        <label>Database</label>
                        <input value={form.database} placeholder="easyzay" autoComplete="off"
                          onChange={(e) => setForm({ ...form, database: e.target.value })} />
                      </div>
                      <div className="field">
                        <label>Username</label>
                        <input value={form.username} placeholder="app_user" autoComplete="off"
                          onChange={(e) => setForm({ ...form, username: e.target.value })} />
                      </div>
                    </div>
                    <div className="form-grid">
                      <div className="field">
                        <label>Password</label>
                        <input
                          type="password" autoComplete="new-password"
                          value={form.password ?? ''}
                          placeholder={form.hasPassword ? '•••••• (saved — blank keeps existing)' : 'Password'}
                          onChange={(e) => {
                            // A typed password overrides any URL-parsed one.
                            setForm({ ...form, password: e.target.value, draftToken: '' });
                            if (e.target.value) setUrlNote('');
                          }}
                        />
                      </div>
                      {form.driver === 'postgres' ? (
                        <div className="field">
                          <label>Schema</label>
                          <input value={form.schema} placeholder="public" autoComplete="off"
                            onChange={(e) => setForm({ ...form, schema: e.target.value })} />
                        </div>
                      ) : (
                        tlsField
                      )}
                    </div>
                    {form.driver === 'postgres' && (
                      <div className="form-grid">
                        {tlsField}
                        {caField}
                      </div>
                    )}
                    {form.driver === 'mysql' && caField}
                  </>
                )}

                <div className="form-grid">
                  <div className="field">
                    <label>Group</label>
                    <input value={form.group} placeholder="EasyZay / AtuThin…"
                      onChange={(e) => setForm({ ...form, group: e.target.value })} />
                  </div>
                  <div className="field">
                    <label>အရောင် label</label>
                    <select value={form.color} onChange={(e) => setColor(e.target.value)}>
                      <option value="local">🟢 Local</option>
                      <option value="staging">🟡 Staging</option>
                      <option value="prod">🔴 Production</option>
                    </select>
                  </div>
                </div>

                <label className="switch">
                  <input
                    type="checkbox" checked={form.readOnly}
                    disabled={form.color === 'prod'}
                    onChange={(e) => setForm({ ...form, readOnly: e.target.checked })}
                  />
                  🔒 <b>Read-Only</b>
                  <span className="meta">
                    {form.color === 'prod'
                      ? 'Production = read-only'
                      : 'ON ဆိုရင် write လုံးဝ မရပါ (DB session level lock)'}
                  </span>
                </label>
                <div className="toolbar">
                  <button className="btn" disabled={busy} onClick={() => void testConnection()}>✓ Test Connection</button>
                  <button className="btn primary" disabled={busy} onClick={() => void saveProfile()}>သိမ်းမယ်</button>
                  {form.id !== 0 && (
                    <button className="btn" onClick={resetForm}>အသစ်</button>
                  )}
                </div>
              </div>

              <div className="card">
                <h3>Saved profiles</h3>
                {profiles.length === 0 && <p className="hint">Profile မရှိသေးဘူး</p>}
                {profiles.map((p) => (
                  <div key={p.id} className="profile-row">
                    <span className="profile-main">
                      {driverIcon(p.driver)} <b>{p.name}</b>
                      <span className="meta">
                        {p.group ? `${p.group} · ` : ''}{profileSummary(p)}
                      </span>
                    </span>
                    <DriverPill driver={p.driver} />
                    <ColorPill profile={p} />
                    <button className="btn" disabled={busy} onClick={() => void connect(p)}>Connect</button>
                    <button className="btn" onClick={() => editProfile(p)}>Edit</button>
                    <button className="btn danger" onClick={() => void deleteProfile(p)}>Delete</button>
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
