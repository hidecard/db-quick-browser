// Phase 9 Explore tab: global search, data quality, schema docs,
// notebook, SQL format/lint, geo map, vector similarity, saved-query
// Git sync, Redis + MongoDB browsers, data-file query, performance
// dashboard and users/grants. SQL sections need a live session;
// Redis/Mongo/data-files work from profiles alone. Every mutation is
// confirm-gated and disabled on read-only profiles (backend enforces
// both again).
import { Suspense, lazy, useCallback, useEffect, useRef, useState } from 'react';
import { Icon } from './Icon';
import {
  api, errorMessage,
  type Cell, type DataFileResult, type FormatLintResult, type GeoPreview,
  type GitSyncResult, type GitSyncStatus, type GlobalSearchResult,
  type MongoCollectionInfo, type MongoFindResult, type Notebook,
  type NotebookCell, type PerfAnalysis, type PerfStats, type Profile, type QualityReport,
  type QueryResult, type RedisKeyDetail, type RedisScanResult,
  type SchemaDoc, type SessionInfo, type TableInfo, type UsersGrantsResult,
  type VectorSimilarityResult,
} from '../lib/api';
import { ResultChart, numericColumns } from './Chart';
import { copyText } from './editing';
import { EXPLORE_SECTIONS } from './exploreSections';
import { IndexDrilldown, PerfAnalysisSections, PerfExplainBox } from './studio78';
const QueryDiffView = lazy(() => import('./v080').then((m) => ({ default: m.QueryDiffView })));
const CrossDbSection = lazy(() => import('./v100').then((m) => ({ default: m.CrossDbSection })));


export interface ExploreProps {
  profiles: Profile[];
  session: SessionInfo | null;
  tables: TableInfo[];
  currentTable: string;
  section: string;
  onSection(section: string): void;
  /** Profile to preselect in Redis/Mongo (sidebar click); 0 = none. */
  presetProfileId: number;
  onOpenTable(table: string, search: string): void;
  onDataFile(result: DataFileResult): void;
  onGoConnections(): void;
  onNotice(msg: string): void;
  onError(msg: string): void;
}

/** Busy + inline error state; errors keep the backend message and add
 *  a next-step hint so the user knows what to do about it. */
function useRun() {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const run = useCallback(async (fn: () => Promise<void>, hint?: string) => {
    setBusy(true);
    setError('');
    try {
      await fn();
    } catch (e) {
      setError(errorMessage(e) + (hint ? ` — ${hint}` : ''));
    } finally {
      setBusy(false);
    }
  }, []);
  return { busy, error, setError, run };
}

function ErrBox({ error }: { error: string }) {
  if (!error) return null;
  return <div className="error-box" role="alert">{error}</div>;
}

function BusyNote({ busy, label }: { busy: boolean; label: string }) {
  if (!busy) return null;
  return <p className="hint" role="status"><span className="spinner" aria-hidden="true" /> {label}</p>;
}

function ConnectFirst({ what, onGoConnections }: { what: string; onGoConnections(): void }) {
  return (
    <div className="empty-state compact">
      <h2>Connect first</h2>
      <p>{what} needs a live SQL connection. Pick a connection in the sidebar, or add one in Connections.</p>
      <div className="empty-actions">
        <button className="btn primary" onClick={onGoConnections}>Go to Connections</button>
      </div>
    </div>
  );
}

async function saveText(filename: string, content: string, onNotice: (m: string) => void) {
  const path = await api.SaveTextFile(filename, content);
  if (path) onNotice(`Saved ${path}`);
}

function TablePicker({ tables, value, onChange, label = 'Table' }: {
  tables: TableInfo[]; value: string; onChange(v: string): void; label?: string;
}) {
  return (
    <div className="field">
      <label>{label}</label>
      <select aria-label={label} value={value} onChange={(e) => onChange(e.target.value)}>
        <option value="">Choose table…</option>
        {tables.map((t) => (
          <option key={t.name} value={t.name}>{t.name}{t.type === 'view' ? ' (view)' : ''}</option>
        ))}
      </select>
    </div>
  );
}

/** Column names for a table, fetched on demand (DescribeTable). */
function useColumns(session: SessionInfo | null, table: string): string[] {
  const [cols, setCols] = useState<string[]>([]);
  useEffect(() => {
    let alive = true;
    if (!session || !table) { setCols([]); return undefined; }
    void api.DescribeTable(session.id, table)
      .then((d) => { if (alive) setCols(d.columns.map((c) => `${c.name} (${c.type})`)); })
      .catch(() => { if (alive) setCols([]); });
    return () => { alive = false; };
  }, [session, table]);
  return cols;
}

function ColumnPicker({ session, table, value, onChange, suggest, label = 'Column' }: {
  session: SessionInfo | null; table: string; value: string;
  onChange(v: string): void; suggest: RegExp; label?: string;
}) {
  const cols = useColumns(session, table);
  const names = cols.map((c) => c.replace(/ \(.*\)$/, ''));
  const suggested = names.filter((n, i) => suggest.test(n) || suggest.test(cols[i]));
  useEffect(() => {
    if (!value && suggested.length > 0) onChange(suggested[0]);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [table, cols.length]);
  return (
    <div className="field">
      <label>{label}{suggested.length > 0 ? ` — suggested: ${suggested.join(', ')}` : ''}</label>
      <input list={`cols-${label}`} value={value} placeholder="column name" aria-label={label}
        onChange={(e) => onChange(e.target.value)} />
      <datalist id={`cols-${label}`}>
        {names.map((n) => <option key={n} value={n} />)}
      </datalist>
    </div>
  );
}

const keyText = (key: { column: string; value: { isNull: boolean; value: string } }[]) =>
  key.map((k) => `${k.column}=${k.value.isNull ? 'NULL' : k.value.value}`).join(', ');

const fmtBytes = (n: number): string => {
  if (n < 0) return 'n/a';
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  if (n < 1024 * 1024 * 1024) return `${(n / 1024 / 1024).toFixed(1)} MB`;
  return `${(n / 1024 / 1024 / 1024).toFixed(2)} GB`;
};

const fmtUptime = (sec: number): string => {
  if (sec < 0) return 'n/a';
  const d = Math.floor(sec / 86400);
  const h = Math.floor((sec % 86400) / 3600);
  const m = Math.floor((sec % 3600) / 60);
  return d > 0 ? `${d}d ${h}h` : h > 0 ? `${h}h ${m}m` : `${m}m`;
};

// --- Global search ---

function SearchSection(props: ExploreProps) {
  const { session, onOpenTable, onGoConnections } = props;
  const { busy, error, run } = useRun();
  const [term, setTerm] = useState('');
  const [limit, setLimit] = useState(20);
  const [result, setResult] = useState<GlobalSearchResult | null>(null);
  if (!session) return <ConnectFirst what="Global search" onGoConnections={onGoConnections} />;
  const search = () => run(async () => {
    setResult(await api.GlobalSearch({
      sessionId: session.id, term: term.trim(), limitPerTable: limit, jobId: '',
    }));
  }, 'check the connection is still live, then try again');
  return (
    <section className="card">
      <h3>Global search — find a value in every table</h3>
      <p className="muted">Searches text columns across all tables (views skipped). Click a hit to open its table with the grid search prefilled.</p>
      <div className="toolbar wrap" style={{ marginTop: 10 }}>
        <input className="search" autoFocus placeholder="Search all tables… (Ctrl+Shift+F)"
          aria-label="Global search term" value={term}
          onChange={(e) => setTerm(e.target.value)}
          onKeyDown={(e) => { if (e.key === 'Enter' && term.trim()) void search(); }} />
        <select aria-label="Hits per table" value={limit} onChange={(e) => setLimit(Number(e.target.value))}>
          <option value={10}>10 / table</option>
          <option value={20}>20 / table</option>
          <option value={50}>50 / table</option>
          <option value={100}>100 / table</option>
        </select>
        <button className="btn primary" disabled={busy || !term.trim()} onClick={() => void search()}>
          {busy ? 'Searching…' : 'Search'}
        </button>
      </div>
      <ErrBox error={error} />
      <BusyNote busy={busy} label="Scanning text columns…" />
      {result && (
        <>
          <p><strong>{result.totalHits} hit{result.totalHits === 1 ? '' : 's'}</strong>
            {' '}in {result.tables.length} table{result.tables.length === 1 ? '' : 's'}
            {' '}· scanned {result.tablesScanned} tables / {result.columnsScanned} text columns
            {result.tablesSkipped > 0 && ` · ${result.tablesSkipped} tables skipped (cap)`}
            {result.truncated && <> · <Icon name="warn" size={12} className="warn" /> truncated at cap</>} · {result.durationMs} ms</p>
          {result.note && <p className="muted">{result.note}</p>}
          {result.tables.length === 0 && <p className="hint">No matches for “{result.term}”.</p>}
          {result.tables.map((t) => (
            <div key={t.table} className="explore-group">
              <h4>{t.table} <span className="meta">{t.hits.length} hit{t.hits.length === 1 ? '' : 's'}{t.truncated ? <> · <Icon name="warn" size={12} className="warn" /> more exist (per-table cap)</> : ''}</span></h4>
              <div className="table-scroll"><table className="mini-table">
                <thead><tr><th>Column</th><th>Row</th><th>Value</th><th /></tr></thead>
                <tbody>
                  {t.hits.map((h, i) => (
                    <tr key={i}>
                      <td>{h.column}</td>
                      <td>{h.rowKey.length ? keyText(h.rowKey) : '—'}</td>
                      <td className="wrap-cell">{h.value}</td>
                      <td><button className="btn small" title={`Open ${t.table} filtered by “${result.term}”`}
                        onClick={() => onOpenTable(t.table, result.term)}>Open table</button></td>
                    </tr>
                  ))}
                </tbody>
              </table></div>
            </div>
          ))}
        </>
      )}
    </section>
  );
}

// --- Data quality ---

function QualitySection(props: ExploreProps) {
  const { session, tables, currentTable, onGoConnections, onNotice } = props;
  const { busy, error, run } = useRun();
  const [table, setTable] = useState(currentTable);
  const [report, setReport] = useState<QualityReport | null>(null);
  useEffect(() => { if (!table && currentTable) setTable(currentTable); }, [currentTable, table]);
  if (!session) return <ConnectFirst what="Data quality checks" onGoConnections={onGoConnections} />;
  const invalidTotal = report?.columns.reduce(
    (n, c) => n + (c.invalidCount > 0 ? c.invalidCount : 0), 0) ?? 0;
  const orphanTotal = report?.orphans.reduce((n, o) => n + o.orphans, 0) ?? 0;
  return (
    <section className="card">
      <h3>Data quality — duplicates, orphans, NULLs, bad emails/phones</h3>
      <p className="muted">Read-only scan of one table. Nothing is changed; use the report to decide what to fix.</p>
      <div className="form-grid">
        <TablePicker tables={tables} value={table} onChange={setTable} />
      </div>
      <div className="toolbar wrap">
        <button className="btn primary" disabled={busy || !table}
          onClick={() => run(async () => setReport(await api.RunQualityChecks(session.id, table)),
            'pick a table that exists in this connection')}>
          {busy ? 'Checking…' : 'Run checks'}</button>
        {report && (<>
          <button className="btn" disabled={busy} onClick={() => run(async () =>
            saveText(`${report.table}-quality.json`, await api.ExportQualityReport(report, 'json'), onNotice))}>
            Export JSON</button>
          <button className="btn" disabled={busy} onClick={() => run(async () =>
            saveText(`${report.table}-quality.csv`, await api.ExportQualityReport(report, 'csv'), onNotice))}>
            Export CSV</button>
        </>)}
      </div>
      <ErrBox error={error} />
      <BusyNote busy={busy} label="Scanning table…" />
      {report && (
        <>
          <div className="stat-cards">
            <div className="stat-card"><span className="stat-num">{report.rowCount.toLocaleString()}</span><span className="meta">rows in {report.table}</span></div>
            <div className="stat-card"><span className="stat-num">{report.duplicateGroups}</span><span className="meta">duplicate groups ({report.duplicateRows} extra rows)</span></div>
            <div className="stat-card"><span className="stat-num">{orphanTotal}</span><span className="meta">orphan FK rows</span></div>
            <div className="stat-card"><span className="stat-num">{invalidTotal}</span><span className="meta">invalid email/phone values</span></div>
          </div>
          <p className="muted">{report.method} · {report.durationMs} ms</p>
          <div className="table-scroll"><table className="mini-table">
            <thead><tr><th>Column</th><th>Type</th><th>NULL</th><th>Empty</th><th>Invalid</th><th>Flags</th></tr></thead>
            <tbody>
              {report.columns.map((c) => (
                <tr key={c.column}>
                  <td>{c.column}{c.notNull ? ' · NOT NULL' : ''}</td>
                  <td>{c.type}</td>
                  <td>{c.nullCount.toLocaleString()} ({c.nullPct}%)</td>
                  <td>{c.emptyCount.toLocaleString()}</td>
                  <td>{c.patternKind
                    ? `${c.invalidCount} ${c.patternKind} (of ${c.sampledCount} sampled)`
                    : '—'}</td>
                  <td>{c.flags.length
                    ? c.flags.map((f) => <span key={f} className="badge notedit" style={{ marginRight: 4 }}>{f}</span>)
                    : '—'}</td>
                </tr>
              ))}
            </tbody>
          </table></div>
          {report.orphans.length > 0 && (
            <>
              <h4 className="section-h">FOREIGN-KEY ORPHANS</h4>
              <div className="table-scroll"><table className="mini-table">
                <thead><tr><th>Column</th><th>References</th><th>Orphans</th><th>Checked</th></tr></thead>
                <tbody>
                  {report.orphans.map((o, i) => (
                    <tr key={i}><td>{o.fromColumn}</td><td>{o.toTable}.{o.toColumn}</td>
                      <td>{o.orphans.toLocaleString()}</td><td>{o.checked.toLocaleString()}</td></tr>
                  ))}
                </tbody>
              </table></div>
            </>
          )}
        </>
      )}
    </section>
  );
}

// --- Schema docs ---

function DocsSection(props: ExploreProps) {
  const { session, onGoConnections, onNotice } = props;
  const { busy, error, run } = useRun();
  const [format, setFormat] = useState('md');
  const [doc, setDoc] = useState<SchemaDoc | null>(null);
  if (!session) return <ConnectFirst what="Schema documentation" onGoConnections={onGoConnections} />;
  return (
    <section className="card">
      <h3>Schema documentation</h3>
      <p className="muted">Generate a shareable document of every table, column, index and foreign key. HTML is self-contained (ERD diagram embedded).</p>
      <div className="form-grid">
        <div className="field"><label htmlFor="fld-phase9-1">Format</label>
          <select id="fld-phase9-1" value={format} onChange={(e) => setFormat(e.target.value)}>
            <option value="md">Markdown (.md)</option>
            <option value="html">HTML (.html)</option>
          </select></div>
      </div>
      <div className="toolbar wrap">
        <button className="btn primary" disabled={busy}
          onClick={() => run(async () => setDoc(await api.GenerateSchemaDoc(session.id, format)),
            'check the connection is still live')}>
          {busy ? 'Generating…' : 'Generate'}</button>
        {doc && (<>
          <button className="btn" disabled={busy}
            onClick={() => run(async () => saveText(doc.filename, doc.content, onNotice))}>
            Save {doc.filename}…</button>
          <button className="btn" onClick={() => { void copyText(doc.content); onNotice('Schema doc copied to clipboard'); }}>
            Copy</button>
        </>)}
      </div>
      <ErrBox error={error} />
      <BusyNote busy={busy} label="Reading schema…" />
      {doc && (
        <>
          <p><strong>{doc.filename}</strong> · {doc.tableCount} tables · {(doc.content.length / 1024).toFixed(1)} KB</p>
          <pre className="sql-preview">{doc.content.slice(0, 4000)}{doc.content.length > 4000 ? '\n… (preview excerpt — save the file for the full document)' : ''}</pre>
        </>
      )}
    </section>
  );
}

// --- Notebook ---

interface CellOutput { columns: string[]; rows: Cell[][]; error: string; ms: number }

let cellSeq = 0;
const newCell = (kind: string): NotebookCell => ({
  id: `cell-${Date.now()}-${++cellSeq}`,
  kind,
  source: kind === 'markdown' ? '## Notes\nWrite **markdown** here.'
    : kind === 'chart' ? 'SELECT city, COUNT(*) AS users FROM users GROUP BY city;'
      : 'SELECT * FROM users LIMIT 10;',
  chartType: kind === 'chart' ? 'bar' : undefined,
});

/** Minimal, escape-first markdown (headings, bold, code, lists). */
function renderMarkdown(src: string): string {
  const esc = src.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
  return esc.split('\n').map((line) => {
    const inline = line
      .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
      .replace(/`([^`]+)`/g, '<code>$1</code>');
    if (/^#{1,3}\s/.test(line)) {
      const level = Math.min(3, line.match(/^#+/)?.[0].length ?? 1) + 2;
      return `<h${level}>${inline.replace(/^#{1,3}\s/, '')}</h${level}>`;
    }
    if (/^[-*]\s/.test(line)) return `<li>${inline.replace(/^[-*]\s/, '')}</li>`;
    return line.trim() ? `<p>${inline}</p>` : '';
  }).join('');
}

function PieChart({ columns, rows }: { columns: string[]; rows: Cell[][] }) {
  const numeric = numericColumns(columns, rows);
  if (numeric.length === 0 || rows.length === 0) {
    return <p className="hint">Pie chart needs a label column and a numeric column.</p>;
  }
  const y = numeric[0];
  const x = columns.findIndex((_, j) => j !== y);
  const slices = rows.slice(0, 12)
    .map((r) => ({ label: x >= 0 ? r[x]?.value ?? '' : '', value: Math.max(0, Number(r[y]?.value ?? 0) || 0) }))
    .filter((s) => s.value > 0);
  const total = slices.reduce((n, s) => n + s.value, 0);
  if (total <= 0) return <p className="hint">Pie chart needs positive values.</p>;
  const colors = ['#0f766e', '#2563eb', '#d97706', '#dc2626', '#7c3aed', '#0891b2',
    '#65a30d', '#db2777', '#4f46e5', '#ea580c', '#0d9488', '#9333ea'];
  let angle = -Math.PI / 2;
  const R = 90;
  const paths = slices.map((s, i) => {
    const sweep = (s.value / total) * Math.PI * 2;
    const a0 = angle; const a1 = angle + sweep; angle = a1;
    const large = sweep > Math.PI ? 1 : 0;
    const x0 = 100 + R * Math.cos(a0); const y0 = 100 + R * Math.sin(a0);
    const x1 = 100 + R * Math.cos(a1); const y1 = 100 + R * Math.sin(a1);
    const d = slices.length === 1
      ? `M 100 10 A ${R} ${R} 0 1 1 99.9 10 Z`
      : `M 100 100 L ${x0.toFixed(1)} ${y0.toFixed(1)} A ${R} ${R} 0 ${large} 1 ${x1.toFixed(1)} ${y1.toFixed(1)} Z`;
    return <path key={i} d={d} fill={colors[i % colors.length]} stroke="var(--surface)" strokeWidth="1.5">
      <title>{s.label}: {s.value.toLocaleString()} ({Math.round((s.value / total) * 100)}%)</title>
    </path>;
  });
  return (
    <div className="pie-wrap">
      <svg viewBox="0 0 200 200" className="pie-svg" role="img" aria-label="Pie chart">{paths}</svg>
      <ul className="pie-legend">
        {slices.map((s, i) => (
          <li key={i}><span className="pie-dot" style={{ background: colors[i % colors.length] }} />
            {s.label} · {s.value.toLocaleString()} ({Math.round((s.value / total) * 100)}%)</li>
        ))}
      </ul>
    </div>
  );
}

function ResultTable({ out }: { out: CellOutput }) {
  if (out.error) return <div className="error-box" role="alert">{out.error}</div>;
  if (out.columns.length === 0) return <p className="hint">Done — no result rows.</p>;
  return (
    <div className="table-scroll"><table className="mini-table">
      <thead><tr>{out.columns.map((c) => <th key={c}>{c}</th>)}</tr></thead>
      <tbody>
        {out.rows.slice(0, 100).map((row, i) => (
          <tr key={i}>{row.map((c, j) => (
            <td key={j}>{c.kind === 'null' ? <span className="null">NULL</span> : c.value}</td>
          ))}</tr>
        ))}
      </tbody>
    </table>
    {out.rows.length > 100 && <p className="hint">Showing first 100 of {out.rows.length} rows.</p>}
    </div>
  );
}

function NotebookSection(props: ExploreProps) {
  const { session, onGoConnections, onNotice } = props;
  const { busy, error, run } = useRun();
  // Draft autosave: an unsaved notebook survives a crash/restart via
  // localStorage and is restored on open, marked unsaved until the
  // user saves it to a .dbqnb file.
  const [draft] = useState<{ title: string; cells: NotebookCell[]; path: string } | null>(() => {
    try {
      const raw = window.localStorage.getItem('dbqb:notebook-draft');
      if (!raw) return null;
      const parsed = JSON.parse(raw) as { title: string; cells: NotebookCell[]; path: string };
      return parsed.cells?.length ? parsed : null;
    } catch { return null; }
  });
  const [title, setTitle] = useState(draft?.title ?? 'Untitled notebook');
  const [cells, setCells] = useState<NotebookCell[]>(
    () => draft?.cells ?? [newCell('markdown'), newCell('sql'), newCell('chart')]);
  const [outputs, setOutputs] = useState<Record<string, CellOutput>>({});
  const [runningId, setRunningId] = useState('');
  const [path, setPath] = useState(draft?.path ?? '');
  const [dirty, setDirty] = useState(Boolean(draft));
  const savedSnapshot = useRef('');
  useEffect(() => {
    const snapshot = JSON.stringify({ title, cells, path });
    if (snapshot === savedSnapshot.current) { setDirty(false); return; }
    setDirty(true);
    const t = window.setTimeout(() => {
      try { window.localStorage.setItem('dbqb:notebook-draft', snapshot); } catch { /* full/blocked */ }
    }, 400);
    return () => window.clearTimeout(t);
  }, [title, cells, path]);
  // Warn before closing the window with unsaved notebook changes.
  useEffect(() => {
    if (!dirty) return undefined;
    const onBeforeUnload = (e: BeforeUnloadEvent) => { e.preventDefault(); };
    window.addEventListener('beforeunload', onBeforeUnload);
    return () => window.removeEventListener('beforeunload', onBeforeUnload);
  }, [dirty]);
  const markSaved = () => {
    savedSnapshot.current = JSON.stringify({ title, cells, path });
    setDirty(false);
    try { window.localStorage.removeItem('dbqb:notebook-draft'); } catch { /* ignore */ }
  };

  const notebook = (): Notebook => ({ version: 1, title: title.trim() || 'Untitled notebook', cells });

  const runCell = useCallback(async (cell: NotebookCell, current: NotebookCell[]): Promise<CellOutput> => {
    if (cell.kind === 'markdown') return { columns: [], rows: [], error: '', ms: 0 };
    if (!session) return { columns: [], rows: [], error: 'Connect first — notebook SQL runs on the live session.', ms: 0 };
    const sql = cell.source.trim();
    if (!sql && cell.kind === 'chart') {
      // Chart with no own query renders the last SQL cell result above it.
      const idx = current.findIndex((c) => c.id === cell.id);
      for (let i = idx - 1; i >= 0; i -= 1) {
        if (current[i].kind === 'sql') {
          const prev = await runCell(current[i], current);
          setOutputs((o) => ({ ...o, [current[i].id]: prev }));
          return prev;
        }
      }
      return { columns: [], rows: [], error: 'No SQL above this chart cell — add a query or write one in this cell.', ms: 0 };
    }
    try {
      const r: QueryResult = await api.RunQuery(session.id, sql);
      return { columns: r.columns, rows: r.rows, error: '', ms: r.durationMs };
    } catch (e) {
      return { columns: [], rows: [], error: errorMessage(e), ms: 0 };
    }
  }, [session]);

  const runOne = (cell: NotebookCell) => run(async () => {
    setRunningId(cell.id);
    const out = await runCell(cell, cells);
    setOutputs((o) => ({ ...o, [cell.id]: out }));
    setRunningId('');
  });

  const runAll = () => run(async () => {
    for (const cell of cells) {
      setRunningId(cell.id);
      const out = await runCell(cell, cells);
      setOutputs((o) => ({ ...o, [cell.id]: out }));
    }
    setRunningId('');
    onNotice('Notebook run finished');
  });

  const move = (i: number, dir: -1 | 1) => {
    const j = i + dir;
    if (j < 0 || j >= cells.length) return;
    const next = [...cells];
    [next[i], next[j]] = [next[j], next[i]];
    setCells(next);
  };

  return (
    <section className="card">
      <h3>SQL notebook (.dbqnb){dirty && <span className="notebook-dirty" role="status"> · unsaved changes (draft auto-saved on this machine)</span>}</h3>
      <p className="muted">Mix markdown, SQL and chart cells. SQL runs on the live session{session ? ` (${session.profileName})` : ' — connect first to run cells'}; a chart cell with an empty query charts the SQL result above it.</p>
      {!session && (
        <p className="warn-banner">No live SQL session — you can still write, save and load notebooks. <button className="btn small" onClick={onGoConnections}>Go to Connections</button></p>
      )}
      <div className="form-grid">
        <div className="field"><label htmlFor="fld-phase9-2">Title</label>
          <input id="fld-phase9-2" value={title} onChange={(e) => setTitle(e.target.value)} /></div>
        <div className="field"><label htmlFor="fld-phase9-3">File path (.dbqnb)</label>
          <div className="url-row">
            <input id="fld-phase9-3" value={path} placeholder="/path/to/notebook.dbqnb" spellCheck={false}
              onChange={(e) => setPath(e.target.value)} />
            <button className="btn" disabled={busy} title="Pick a notebook file (All files)"
              onClick={() => run(async () => {
                const picked = await api.PickImportFile();
                if (picked) setPath(picked);
              })}>Browse…</button>
          </div>
        </div>
      </div>
      <div className="toolbar wrap">
        <button className="btn primary" disabled={busy} onClick={() => void runAll()}>
          {busy ? 'Running…' : <><Icon name="play" size={13} /> Run all</>}</button>
        <button className="btn" disabled={busy} onClick={() => run(async () => {
          if (path.trim()) {
            const saved = await api.SaveNotebookFile(path.trim(), notebook());
            markSaved();
            onNotice(`Notebook saved to ${saved || path.trim()}`);
          } else {
            await saveText(`${(title.trim() || 'notebook').replace(/[^\w-]+/g, '-').toLowerCase()}.dbqnb`,
              JSON.stringify(notebook(), null, 2), onNotice);
            markSaved();
          }
        }, 'enter a writable .dbqnb path, or leave it blank to use the save dialog')}>Save notebook</button>
        <button className="btn" disabled={busy || !path.trim()} title="Load the .dbqnb at the path above"
          onClick={() => run(async () => {
            const nb = await api.LoadNotebookFile(path.trim());
            setTitle(nb.title || 'Untitled notebook');
            setCells(nb.cells?.length ? nb.cells : [newCell('sql')]);
            setOutputs({});
            savedSnapshot.current = JSON.stringify({ title: nb.title || 'Untitled notebook', cells: nb.cells?.length ? nb.cells : cells, path: path.trim() });
            setDirty(false);
            onNotice(`Loaded notebook “${nb.title}” (${nb.cells?.length ?? 0} cells)`);
          }, 'check the path points to a .dbqnb file saved by this app')}>Load</button>
        <button className="btn" disabled={busy} onClick={() => run(async () => {
          const results = cells.map((c) => ({
            cellId: c.id,
            columns: outputs[c.id]?.columns ?? [],
            rows: outputs[c.id]?.rows ?? [],
            error: outputs[c.id]?.error || undefined,
          }));
          const html = await api.ExportNotebookHTML(notebook(), results);
          await saveText(`${(title.trim() || 'notebook').replace(/[^\w-]+/g, '-').toLowerCase()}.html`, html, onNotice);
        })}>Export HTML</button>
        <span className="sp" />
        <button className="btn small" onClick={() => setCells([...cells, newCell('sql')])}><Icon name="plus" size={14} /> SQL cell</button>
        <button className="btn small" onClick={() => setCells([...cells, newCell('markdown')])}><Icon name="plus" size={14} /> Markdown</button>
        <button className="btn small" onClick={() => setCells([...cells, newCell('chart')])}><Icon name="plus" size={14} /> Chart</button>
      </div>
      <ErrBox error={error} />
      {cells.map((cell, i) => {
        const out = outputs[cell.id];
        return (
          <div key={cell.id} className="notebook-cell">
            <div className="toolbar wrap" style={{ marginBottom: 6 }}>
              <span className="badge">{cell.kind}</span>
              {cell.kind === 'chart' && (
                <select aria-label="Chart type" value={cell.chartType || 'bar'}
                  onChange={(e) => setCells(cells.map((c) => c.id === cell.id ? { ...c, chartType: e.target.value } : c))}>
                  <option value="bar">Bar</option>
                  <option value="line">Line</option>
                  <option value="pie">Pie</option>
                </select>
              )}
              <span className="sp" />
              <button className="btn small" title="Move cell up" aria-label="Move cell up"
                disabled={i === 0} onClick={() => move(i, -1)}><Icon name="arrow-up" size={14} /></button>
              <button className="btn small" title="Move cell down" aria-label="Move cell down"
                disabled={i === cells.length - 1} onClick={() => move(i, 1)}><Icon name="arrow-down" size={14} /></button>
              {cell.kind !== 'markdown' && (
                <button className="btn small primary" disabled={busy}
                  onClick={() => void runOne(cell)}>
                  {runningId === cell.id ? 'Running…' : <><Icon name="play" size={13} /> Run cell</>}</button>
              )}
              <button className="btn small danger" title="Remove cell" aria-label="Remove cell"
                onClick={() => setCells(cells.filter((c) => c.id !== cell.id))}><Icon name="x" size={14} /></button>
            </div>
            <textarea className="sql-editor" rows={cell.kind === 'markdown' ? 3 : 4}
              aria-label={`${cell.kind} cell source`} spellCheck={false}
              placeholder={cell.kind === 'chart' ? 'SQL for the chart — or leave empty to chart the SQL cell above' : undefined}
              value={cell.source}
              onChange={(e) => setCells(cells.map((c) => c.id === cell.id ? { ...c, source: e.target.value } : c))} />
            {cell.kind === 'markdown' && (
              <div className="markdown-preview"
                dangerouslySetInnerHTML={{ __html: renderMarkdown(cell.source) }} />
            )}
            {out && cell.kind === 'sql' && (
              <>{out.ms > 0 && <p className="meta">{out.rows.length} rows · {out.ms} ms</p>}<ResultTable out={out} /></>
            )}
            {out && cell.kind === 'chart' && (
              out.error
                ? <div className="error-box" role="alert">{out.error}</div>
                : (cell.chartType || 'bar') === 'pie'
                  ? <PieChart columns={out.columns} rows={out.rows} />
                  : <ResultChart columns={out.columns} rows={out.rows}
                      initialKind={(cell.chartType as 'bar' | 'line') || 'bar'} />
            )}
          </div>
        );
      })}
      {cells.length === 0 && <p className="hint">No cells yet — add a SQL, markdown or chart cell above.</p>}
    </section>
  );
}

// --- Formatter / linter ---

function FormatSection(props: ExploreProps) {
  const { onNotice } = props;
  const { busy, error, run } = useRun();
  const [sql, setSql] = useState('select * from users where city = \'Yangon\' order by name');
  const [result, setResult] = useState<FormatLintResult | null>(null);
  return (
    <section className="card">
      <h3>SQL formatter &amp; linter</h3>
      <p className="muted">Formats SQL and flags risky patterns (SELECT *, DELETE/UPDATE without WHERE, DROP TABLE, missing LIMIT). Works without a connection; the SQL Runner toolbar has the same Format button.</p>
      <textarea className="sql-editor" rows={6} aria-label="SQL to format" spellCheck={false}
        value={sql} onChange={(e) => setSql(e.target.value)} />
      <div className="toolbar wrap" style={{ marginTop: 10 }}>
        <button className="btn primary" disabled={busy || !sql.trim()}
          onClick={() => run(async () => setResult(await api.FormatAndLint(sql)))}>
          {busy ? 'Formatting…' : <><Icon name="sparkles" size={15} /> Format & lint</>}</button>
        {result && (<>
          <button className="btn" onClick={() => { setSql(result.formatted); onNotice('Formatted SQL applied'); }}>
            Use formatted</button>
          <button className="btn" onClick={() => { void copyText(result.formatted); onNotice('Formatted SQL copied'); }}>
            Copy formatted</button>
        </>)}
      </div>
      <ErrBox error={error} />
      {result && (
        <>
          {result.warnings.length === 0
            ? <p className="notice-box"><Icon name="check" size={14} className="ok" /> No lint warnings.</p>
            : (
              <ul className="lint-list">
                {result.warnings.map((w, i) => (
                  <li key={i}>
                    <span className={`lint-sev ${w.severity}`}>{w.severity}</span>
                    <strong>{w.rule}</strong> — {w.message}
                    {w.position >= 0 && <span className="meta"> (position {w.position})</span>}
                  </li>
                ))}
              </ul>
            )}
          <pre className="sql-preview">{result.formatted}</pre>
        </>
      )}
    </section>
  );
}

// --- Geo map ---

function GeoMap({ preview }: { preview: GeoPreview }) {
  const W = 720; const H = 420; const PAD = 28;
  const bbox = preview.bbox;
  if (!bbox || preview.rows.length === 0) {
    return <p className="hint">No geometries to draw — check the column holds WKT/GeoJSON text (or PostGIS geometry).</p>;
  }
  const spanX = Math.max(bbox.maxX - bbox.minX, 1e-9);
  const spanY = Math.max(bbox.maxY - bbox.minY, 1e-9);
  const scale = Math.min((W - PAD * 2) / spanX, (H - PAD * 2) / spanY);
  const px = (x: number) => PAD + (x - bbox.minX) * scale;
  const py = (y: number) => H - PAD - (y - bbox.minY) * scale;
  const ringPath = (ring: { x: number; y: number }[], close: boolean) =>
    ring.map((p, i) => `${i === 0 ? 'M' : 'L'} ${px(p.x).toFixed(1)} ${py(p.y).toFixed(1)}`).join(' ') + (close ? ' Z' : '');
  const counts = new Map<string, number>();
  for (const r of preview.rows) counts.set(r.geometry.type, (counts.get(r.geometry.type) ?? 0) + 1);
  return (
    <>
      <div className="geo-wrap">
        <svg viewBox={`0 0 ${W} ${H}`} className="geo-svg" role="img"
          aria-label={`Map of ${preview.table}.${preview.column}`}>
          <rect x="0" y="0" width={W} height={H} fill="var(--surface-2)" />
          {preview.rows.map((row, ri) => {
            const g = row.geometry;
            const label = `${g.type}${row.rowKey.length ? ' · ' + keyText(row.rowKey) : ''} · ${row.raw}`;
            if (g.type === 'Point' || g.type === 'MultiPoint') {
              return (
                <g key={ri}>
                  {g.rings.flat().map((p, pi) => (
                    <circle key={pi} cx={px(p.x)} cy={py(p.y)} r="5"
                      fill="var(--accent)" stroke="var(--surface)" strokeWidth="1.5">
                      <title>{label}</title>
                    </circle>
                  ))}
                </g>
              );
            }
            const isPoly = g.type.includes('Polygon');
            return (
              <path key={ri}
                d={g.rings.map((ring) => ringPath(ring, isPoly)).join(' ')}
                fill={isPoly ? 'var(--accent-soft-bg)' : 'none'}
                fillRule="evenodd"
                stroke="var(--accent)" strokeWidth="2" strokeLinejoin="round">
                <title>{label}</title>
              </path>
            );
          })}
        </svg>
      </div>
      <p className="meta">
        {[...counts.entries()].map(([t, n]) => `${n} ${t}`).join(' · ')}
        {' '}· bbox [{bbox.minX.toFixed(4)}, {bbox.minY.toFixed(4)}] – [{bbox.maxX.toFixed(4)}, {bbox.maxY.toFixed(4)}]
        {' '}· scanned {preview.scanned}, skipped {preview.skipped} unparseable
      </p>
      <p className="muted">{preview.method}</p>
    </>
  );
}

function GeoSection(props: ExploreProps) {
  const { session, tables, currentTable, onGoConnections } = props;
  const { busy, error, run } = useRun();
  const [table, setTable] = useState(currentTable);
  const [column, setColumn] = useState('');
  const [limit, setLimit] = useState(500);
  const [preview, setPreview] = useState<GeoPreview | null>(null);
  useEffect(() => { if (!table && currentTable) setTable(currentTable); }, [currentTable, table]);
  if (!session) return <ConnectFirst what="The geo map" onGoConnections={onGoConnections} />;
  return (
    <section className="card">
      <h3>Geo map — offline SVG, no tiles</h3>
      <p className="muted">Draws WKT / GeoJSON text (or PostGIS geometry) from a column as points, lines and polygons, scaled to the data bounding box.</p>
      <div className="form-grid">
        <TablePicker tables={tables} value={table} onChange={(v) => { setTable(v); setColumn(''); }} />
        <ColumnPicker session={session} table={table} value={column} onChange={setColumn}
          suggest={/geo|geom|location|point|wkt|coord|lat|lng|lon/i} label="Geometry column" />
        <div className="field"><label htmlFor="fld-phase9-4">Row limit</label>
          <input id="fld-phase9-4" type="number" min={1} max={5000} value={limit}
            onChange={(e) => setLimit(Number(e.target.value) || 500)} /></div>
      </div>
      <button className="btn primary" disabled={busy || !table || !column.trim()}
        onClick={() => run(async () =>
          setPreview(await api.GetGeoPreview(session.id, table, column.trim(), limit)),
          'pick a column containing WKT/GeoJSON text or PostGIS geometry')}>
        {busy ? 'Loading…' : 'Draw map'}</button>
      <ErrBox error={error} />
      <BusyNote busy={busy} label="Parsing geometries…" />
      {preview && <GeoMap preview={preview} />}
    </section>
  );
}

// --- Vector similarity ---

function VectorSection(props: ExploreProps) {
  const { session, tables, currentTable, onGoConnections } = props;
  const { busy, error, run } = useRun();
  const [table, setTable] = useState(currentTable);
  const [column, setColumn] = useState('');
  const [queryVector, setQueryVector] = useState('');
  const [referenceKey, setReferenceKey] = useState('');
  const [metric, setMetric] = useState('cosine');
  const [limit, setLimit] = useState(20);
  const [result, setResult] = useState<VectorSimilarityResult | null>(null);
  useEffect(() => { if (!table && currentTable) setTable(currentTable); }, [currentTable, table]);
  if (!session) return <ConnectFirst what="Vector similarity search" onGoConnections={onGoConnections} />;
  const parseKey = () => referenceKey.split(',').map((part) => {
    const [col, ...rest] = part.split('=');
    return { column: (col ?? '').trim(), value: { isNull: false, value: rest.join('=').trim() } };
  }).filter((k) => k.column && k.value.value);
  return (
    <section className="card">
      <h3>Vector similarity (pgvector-style)</h3>
      <p className="muted">Rank rows by distance to a query vector, or to the vector of a reference row. Lower distance = closer. At most 5,000 rows are scanned.</p>
      <div className="form-grid">
        <TablePicker tables={tables} value={table} onChange={(v) => { setTable(v); setColumn(''); }} />
        <ColumnPicker session={session} table={table} value={column} onChange={setColumn}
          suggest={/vector|embedding|vec/i} label="Vector column" />
        <div className="field"><label htmlFor="fld-phase9-5">Metric</label>
          <select id="fld-phase9-5" value={metric} onChange={(e) => setMetric(e.target.value)}>
            <option value="cosine">Cosine distance</option>
            <option value="l2">Euclidean (L2)</option>
          </select></div>
        <div className="field"><label htmlFor="fld-phase9-6">Results</label>
          <input id="fld-phase9-6" type="number" min={1} max={200} value={limit}
            onChange={(e) => setLimit(Number(e.target.value) || 20)} /></div>
      </div>
      <div className="field"><label htmlFor="fld-phase9-7">Query vector — or leave blank and use a reference row below</label>
        <textarea id="fld-phase9-7" className="sql-editor" rows={2} spellCheck={false}
          placeholder="[0.12, -0.03, 0.42, …]" value={queryVector}
          onChange={(e) => setQueryVector(e.target.value)} /></div>
      <div className="field"><label htmlFor="fld-phase9-8">Reference row key (e.g. id=5)</label>
        <input id="fld-phase9-8" value={referenceKey} placeholder="id=5" spellCheck={false}
          onChange={(e) => setReferenceKey(e.target.value)} /></div>
      <button className="btn primary"
        disabled={busy || !table || !column.trim() || (!queryVector.trim() && !referenceKey.trim())}
        onClick={() => run(async () => setResult(await api.VectorSimilarity({
          sessionId: session.id, table, column: column.trim(),
          queryVector: queryVector.trim(),
          referenceKey: queryVector.trim() ? [] : parseKey(),
          metric, limit,
        })), 'the vector dimension must match the column; check the reference key exists')}>
        {busy ? 'Ranking…' : 'Find similar rows'}</button>
      <ErrBox error={error} />
      <BusyNote busy={busy} label="Scanning vectors…" />
      {result && (
        <>
          <p><strong>{result.matches.length} matches</strong> · {result.metric} · {result.dimensions} dimensions
            {' '}· scanned {result.rowsScanned} rows, skipped {result.skipped}
            {result.truncated && <> · <Icon name="warn" size={12} className="warn" /> scan truncated at cap</>} · {result.durationMs} ms</p>
          <p className="muted">{result.method}</p>
          <div className="table-scroll"><table className="mini-table">
            <thead><tr><th>#</th><th>Row</th><th>Distance</th><th>Vector preview</th></tr></thead>
            <tbody>
              {result.matches.map((m, i) => (
                <tr key={i}><td>{i + 1}</td><td>{m.rowKey.length ? keyText(m.rowKey) : '—'}</td>
                  <td>{m.distance.toFixed(4)}</td><td className="mono wrap-cell">{m.preview}</td></tr>
              ))}
            </tbody>
          </table></div>
        </>
      )}
    </section>
  );
}

// --- Git sync (saved queries) ---

function GitSection(props: ExploreProps) {
  const { onNotice } = props;
  const { busy, error, run } = useRun();
  const [dir, setDir] = useState('');
  const [remote, setRemote] = useState('');
  const [message, setMessage] = useState('Update saved queries');
  const [status, setStatus] = useState<GitSyncStatus | null>(null);
  const [last, setLast] = useState<GitSyncResult | null>(null);
  const after = async (r: GitSyncResult) => {
    setLast(r);
    onNotice(r.message);
    if (dir.trim()) setStatus(await api.GitSyncStatus(dir.trim()));
  };
  const confirmRun = (what: string, fn: () => Promise<GitSyncResult>) => {
    if (!window.confirm(`${what}\n\nFolder: ${dir.trim()}\nThis never force-pushes or force-pulls.`)) return;
    void run(async () => after(await fn()),
      'check the folder is a git repo with a reachable remote, and resolve conflicts in git first');
  };
  return (
    <section className="card">
      <h3>Saved-query Git sync</h3>
      <p className="muted">Keep saved queries as .sql files in a git folder: export, commit + push, pull on another machine, import. Pulls are fast-forward only and pushes are never forced — conflicts are reported, not overwritten.</p>
      <div className="field"><label htmlFor="fld-phase9-9">Sync folder</label>
        <div className="url-row">
          <input id="fld-phase9-9" value={dir} placeholder="/path/to/saved-queries" spellCheck={false}
            onChange={(e) => setDir(e.target.value)} />
          <button className="btn" disabled={busy} title="Pick the sync folder"
            onClick={() => run(async () => {
              const picked = await api.PickExportFolder();
              if (picked) setDir(picked);
            })}>Browse…</button>
        </div>
      </div>
      <div className="form-grid">
        <div className="field"><label htmlFor="fld-phase9-10">Remote URL (for Init)</label>
          <input id="fld-phase9-10" value={remote} placeholder="git@github.com:you/saved-queries.git" spellCheck={false}
            onChange={(e) => setRemote(e.target.value)} /></div>
        <div className="field"><label htmlFor="fld-phase9-11">Commit message (for Push)</label>
          <input id="fld-phase9-11" value={message} onChange={(e) => setMessage(e.target.value)} /></div>
      </div>
      <div className="toolbar wrap">
        <button className="btn" disabled={busy || !dir.trim()}
          onClick={() => run(async () => setStatus(await api.GitSyncStatus(dir.trim())),
            'check the folder exists')}>{busy ? 'Working…' : 'Status'}</button>
        <button className="btn" disabled={busy || !dir.trim()}
          onClick={() => confirmRun('Initialize a git repo in this folder?',
            () => api.GitSyncInit(dir.trim(), remote.trim()))}>Init repo</button>
        <button className="btn" disabled={busy || !dir.trim()}
          onClick={() => run(async () => after(await api.ExportSavedQueriesToDir(dir.trim())),
            'check the folder is writable')}>Export saved queries</button>
        <button className="btn" disabled={busy || !dir.trim()}
          onClick={() => confirmRun('Import .sql files from this folder into saved queries?',
            () => api.ImportSavedQueriesFromDir(dir.trim()))}>Import saved queries</button>
        <button className="btn" disabled={busy || !dir.trim()}
          onClick={() => confirmRun('Pull latest from the remote (fast-forward only)?',
            () => api.GitSyncPull(dir.trim()))}>Pull</button>
        <button className="btn primary" disabled={busy || !dir.trim()}
          onClick={() => confirmRun('Commit changes and push to the remote (never forced)?',
            () => api.GitSyncPush(dir.trim(), message.trim()))}>Commit + push</button>
      </div>
      <ErrBox error={error} />
      <BusyNote busy={busy} label="Running git…" />
      {status && (
        <div className="stat-cards">
          <div className="stat-card"><span className="stat-num">{status.isRepo ? status.branch || 'repo' : 'not a repo'}</span>
            <span className="meta">{status.remote || 'no remote'}</span></div>
          <div className="stat-card"><span className="stat-num">{status.sqlFiles}</span><span className="meta">.sql files</span></div>
          <div className="stat-card"><span className="stat-num">{status.dirty ? 'dirty' : 'clean'}</span>
            <span className="meta">{status.changedFiles.length} changed file{status.changedFiles.length === 1 ? '' : 's'}</span></div>
          <div className="stat-card"><span className="stat-num"><Icon name="arrow-up" size={14} />{status.ahead} <Icon name="arrow-down" size={14} />{status.behind}</span>
            <span className="meta">ahead / behind remote</span></div>
        </div>
      )}
      {status?.detail && <p className="muted">{status.detail}</p>}
      {status && status.changedFiles.length > 0 && (
        <ul className="run-list">{status.changedFiles.map((f) => <li key={f} className="mono">{f}</li>)}</ul>
      )}
      {last && (
        <>
          <p className="notice-box">{last.message}{last.count > 0 ? ` (${last.count} file${last.count === 1 ? '' : 's'})` : ''}</p>
          {last.files.length > 0 && (
            <ul className="run-list">{last.files.map((f) => <li key={f} className="mono">{f}</li>)}</ul>
          )}
        </>
      )}
    </section>
  );
}

// --- Redis browser ---

function NoSqlProfilePicker({ profiles, driver, value, onChange }: {
  profiles: Profile[]; driver: string; value: number; onChange(id: number): void;
}) {
  const options = profiles.filter((p) => p.driver === driver);
  const selected = options.find((p) => p.id === value);
  return (
    <div className="field">
      <label htmlFor="fld-phase9-12">{driver === 'redis' ? 'Redis profile' : 'MongoDB profile'}
        {selected?.readOnly && <> <span className="badge notedit"><Icon name="lock" size={12} /> read-only — mutations disabled</span></>}
      </label>
      <select id="fld-phase9-12" value={value} onChange={(e) => onChange(Number(e.target.value))}>
        <option value={0}>Choose profile…</option>
        {options.map((p) => (
          <option key={p.id} value={p.id}>{p.name} · {p.host}:{p.port}{p.readOnly ? ' (read-only)' : ''}</option>
        ))}
      </select>
      {options.length === 0 && (
        <p className="hint">No {driver} profiles yet — add one in the Connections tab (driver: {driver === 'redis' ? 'Redis' : 'MongoDB'}).</p>
      )}
    </div>
  );
}

function RedisSection(props: ExploreProps) {
  const { profiles, presetProfileId, onNotice } = props;
  const { busy, error, run } = useRun();
  const [profileId, setProfileId] = useState(0);
  const [pattern, setPattern] = useState('*');
  const [scan, setScan] = useState<RedisScanResult | null>(null);
  const [cursor, setCursor] = useState(0);
  const [detail, setDetail] = useState<RedisKeyDetail | null>(null);
  const [editValue, setEditValue] = useState('');
  const [newKey, setNewKey] = useState('');
  const [newValue, setNewValue] = useState('');
  const [ttl, setTtl] = useState(3600);
  const profile = profiles.find((p) => p.id === profileId);
  const readOnly = Boolean(profile?.readOnly);

  useEffect(() => {
    const preset = profiles.find((p) => p.id === presetProfileId && p.driver === 'redis');
    if (preset) setProfileId(preset.id);
    else if (!profileId) {
      const first = profiles.find((p) => p.driver === 'redis');
      if (first) setProfileId(first.id);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [presetProfileId, profiles.length]);

  const doScan = (fromCursor: number) => run(async () => {
    const r = await api.RedisScan(profileId, pattern.trim() || '*', fromCursor, 100);
    setScan(r);
    setCursor(r.nextCursor);
  }, 'check the Redis profile host/port and that the server is reachable');

  const openKey = (key: string) => run(async () => {
    const d = await api.RedisGetKey(profileId, key);
    setDetail(d);
    setEditValue(d.type === 'string' ? d.value : '');
    if (d.ttlSeconds > 0) setTtl(d.ttlSeconds);
  }, 'the key may have expired — scan again');

  const mutate = (what: string, fn: () => Promise<{ message: string }>, after?: () => Promise<void>) => {
    if (!window.confirm(`${what}\n\nProfile: ${profile?.name ?? ''}${readOnly ? '\n(This profile is read-only — the backend will refuse.)' : ''}`)) return;
    void run(async () => {
      const r = await fn();
      onNotice(r.message);
      if (after) await after();
    }, readOnly ? 'this profile is read-only; edit the profile to allow writes' : 'check the connection and try again');
  };

  return (
    <section className="card">
      <h3>Redis browser</h3>
      <p className="muted">SCAN keys by pattern (cursor paging — never KEYS *), inspect values by type, and set/delete/TTL with confirmation. Works without a SQL session.</p>
      <div className="form-grid">
        <NoSqlProfilePicker profiles={profiles} driver="redis" value={profileId}
          onChange={(id) => { setProfileId(id); setScan(null); setDetail(null); }} />
        <div className="field"><label htmlFor="fld-phase9-13">Key pattern</label>
          <input id="fld-phase9-13" value={pattern} placeholder="user:*" spellCheck={false}
            onChange={(e) => setPattern(e.target.value)}
            onKeyDown={(e) => { if (e.key === 'Enter' && profileId) void doScan(0); }} /></div>
      </div>
      <div className="toolbar wrap">
        <button className="btn primary" disabled={busy || !profileId} onClick={() => void doScan(0)}>
          {busy ? 'Scanning…' : 'Scan keys'}</button>
        {scan && cursor !== 0 && (
          <button className="btn" disabled={busy} onClick={() => void doScan(cursor)}>
            Next page (cursor {cursor})</button>
        )}
        {scan && <span className="meta">{scan.keys.length} keys this page · database {scan.database}
          {cursor === 0 ? ' · scan complete' : ' · more pages available'}</span>}
      </div>
      <ErrBox error={error} />
      <BusyNote busy={busy} label="Talking to Redis…" />
      {scan && scan.keys.length === 0 && <p className="hint">No keys match “{scan.pattern}”.</p>}
      {scan && scan.keys.length > 0 && (
        <div className="table-scroll"><table className="mini-table">
          <thead><tr><th>Key</th><th>Type</th><th>TTL</th><th /></tr></thead>
          <tbody>
            {scan.keys.map((k) => (
              <tr key={k.key} className={detail?.key === k.key ? 'row-on' : undefined}>
                <td className="mono wrap-cell">{k.key}</td>
                <td><span className="badge">{k.type}</span></td>
                <td>{k.ttlSeconds === -1 ? 'no expiry' : k.ttlSeconds === -2 ? 'gone' : `${k.ttlSeconds}s`}</td>
                <td><button className="btn small" onClick={() => void openKey(k.key)}>Open</button></td>
              </tr>
            ))}
          </tbody>
        </table></div>
      )}
      {detail && (
        <div className="explore-group">
          <h4 className="mono">{detail.key} <span className="badge">{detail.type}</span>{' '}
            <span className="meta">
              {detail.exists
                ? `size ${detail.size < 0 ? 'n/a' : detail.size} · TTL ${detail.ttlSeconds === -1 ? 'no expiry' : `${detail.ttlSeconds}s`}${detail.truncated ? ' · value truncated' : ''}`
                : 'does not exist'}
            </span></h4>
          {detail.note && <p className="muted">{detail.note}</p>}
          {detail.type === 'string' && detail.exists && (
            <textarea className="sql-editor" rows={4} aria-label="String value" spellCheck={false}
              value={editValue} disabled={readOnly}
              onChange={(e) => setEditValue(e.target.value)} />
          )}
          {detail.entries.length > 0 && (
            <div className="table-scroll"><table className="mini-table">
              <thead><tr><th>{detail.type === 'hash' ? 'Field' : detail.type === 'zset' ? 'Member' : '#'}</th>
                <th>Value</th>{detail.type === 'zset' && <th>Score</th>}</tr></thead>
              <tbody>
                {detail.entries.map((e, i) => (
                  <tr key={i}><td className="mono">{e.field || i}</td>
                    <td className="mono wrap-cell">{e.value}</td>
                    {detail.type === 'zset' && <td>{e.score}</td>}</tr>
                ))}
              </tbody>
            </table></div>
          )}
          <div className="toolbar wrap" style={{ marginTop: 10 }}>
            {detail.type === 'string' && detail.exists && (
              <button className="btn" disabled={busy || readOnly}
                title={readOnly ? 'Read-only profile' : 'Overwrite this string value'}
                onClick={() => mutate(`Set ${detail.key} to the edited value?`,
                  () => api.RedisSetString(profileId, detail.key, editValue, true),
                  async () => { await openKey(detail.key); })}>
                Set string</button>
            )}
            <label className="meta">TTL seconds
              <input type="number" min={1} value={ttl} disabled={readOnly}
                style={{ width: 90, marginLeft: 6 }}
                onChange={(e) => setTtl(Number(e.target.value) || 0)} />
            </label>
            <button className="btn" disabled={busy || readOnly || !detail.exists || ttl <= 0}
              title={readOnly ? 'Read-only profile' : 'Set expiry for this key'}
              onClick={() => mutate(`Set TTL of ${detail.key} to ${ttl} seconds?`,
                () => api.RedisSetTTL(profileId, detail.key, ttl, true),
                async () => { await openKey(detail.key); })}>
              Set TTL</button>
            <button className="btn danger" disabled={busy || readOnly || !detail.exists}
              title={readOnly ? 'Read-only profile' : 'Delete this key permanently'}
              onClick={() => mutate(`Delete key ${detail.key}? This cannot be undone.`,
                () => api.RedisDeleteKey(profileId, detail.key, true),
                async () => { setDetail(null); await doScan(0); })}>
              Delete key</button>
          </div>
        </div>
      )}
      <div className="explore-group">
        <h4>New string key</h4>
        <div className="form-grid">
          <div className="field"><label htmlFor="fld-phase9-14">Key</label>
            <input id="fld-phase9-14" value={newKey} placeholder="cache:example" spellCheck={false} disabled={readOnly}
              onChange={(e) => setNewKey(e.target.value)} /></div>
          <div className="field"><label htmlFor="fld-phase9-15">Value</label>
            <input id="fld-phase9-15" value={newValue} placeholder="value" disabled={readOnly}
              onChange={(e) => setNewValue(e.target.value)} /></div>
        </div>
        <button className="btn" disabled={busy || readOnly || !profileId || !newKey.trim()}
          title={readOnly ? 'Read-only profile' : 'Create or overwrite this string key'}
          onClick={() => mutate(`Set ${newKey.trim()}?`,
            () => api.RedisSetString(profileId, newKey.trim(), newValue, true),
            async () => { setNewKey(''); setNewValue(''); await doScan(0); })}>
          Set new key</button>
      </div>
    </section>
  );
}

// --- MongoDB browser ---

function MongoSection(props: ExploreProps) {
  const { profiles, presetProfileId, onNotice } = props;
  const { busy, error, run } = useRun();
  const [profileId, setProfileId] = useState(0);
  const [collections, setCollections] = useState<MongoCollectionInfo[]>([]);
  const [collection, setCollection] = useState('');
  const [filter, setFilter] = useState('{}');
  const [limit, setLimit] = useState(50);
  const [found, setFound] = useState<MongoFindResult | null>(null);
  const [insertDoc, setInsertDoc] = useState('{\n  "name": "New document"\n}');
  const [editId, setEditId] = useState('');
  const [editDoc, setEditDoc] = useState('');
  const profile = profiles.find((p) => p.id === profileId);
  const readOnly = Boolean(profile?.readOnly);

  useEffect(() => {
    const preset = profiles.find((p) => p.id === presetProfileId && p.driver === 'mongodb');
    if (preset) setProfileId(preset.id);
    else if (!profileId) {
      const first = profiles.find((p) => p.driver === 'mongodb');
      if (first) setProfileId(first.id);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [presetProfileId, profiles.length]);

  const loadCollections = useCallback((id: number) => {
    if (!id) return;
    void run(async () => {
      const list = await api.MongoListCollections(id);
      setCollections(list);
      if (list.length && !list.some((c) => c.name === collection)) setCollection(list[0].name);
    }, 'check the MongoDB profile host/port/database and that the server is reachable');
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => { loadCollections(profileId); }, [profileId, loadCollections]);

  const find = () => run(async () => {
    setFound(await api.MongoFind(profileId, collection, filter.trim() || '{}', limit));
  }, 'the filter must be valid JSON, e.g. {"city": "Yangon"}');

  const mutate = (what: string, fn: () => Promise<{ message: string }>) => {
    if (!window.confirm(`${what}\n\nProfile: ${profile?.name ?? ''} · collection: ${collection}${readOnly ? '\n(This profile is read-only — the backend will refuse.)' : ''}`)) return;
    void run(async () => {
      const r = await fn();
      onNotice(r.message);
      setEditId('');
      await find();
      loadCollections(profileId);
    }, readOnly ? 'this profile is read-only; edit the profile to allow writes' : 'documents must be valid JSON');
  };

  const docId = (raw: string): string => {
    try {
      const doc = JSON.parse(raw) as Record<string, unknown>;
      return doc._id === undefined ? '' : JSON.stringify(doc._id);
    } catch { return ''; }
  };
  const pretty = (raw: string): string => {
    try { return JSON.stringify(JSON.parse(raw), null, 2); } catch { return raw; }
  };

  return (
    <section className="card">
      <h3>MongoDB browser</h3>
      <p className="muted">Browse collections, find documents with a JSON filter, and insert/update/delete with confirmation. Works without a SQL session.</p>
      <div className="form-grid">
        <NoSqlProfilePicker profiles={profiles} driver="mongodb" value={profileId}
          onChange={(id) => { setProfileId(id); setFound(null); setCollections([]); }} />
        <div className="field"><label htmlFor="fld-phase9-16">Collection</label>
          <select id="fld-phase9-16" value={collection} onChange={(e) => { setCollection(e.target.value); setFound(null); }}>
            <option value="">Choose collection…</option>
            {collections.map((c) => (
              <option key={c.name} value={c.name}>
                {c.name} · {c.type}{c.estimatedDocs >= 0 ? ` · ~${c.estimatedDocs.toLocaleString()} docs` : ''}
              </option>
            ))}
          </select>
        </div>
      </div>
      {collections.length > 0 && (
        <div className="toolbar wrap">
          {collections.map((c) => (
            <button key={c.name} className={collection === c.name ? 'btn small primary' : 'btn small'}
              onClick={() => { setCollection(c.name); setFound(null); }}>
              {c.name}{c.estimatedDocs >= 0 ? ` (${c.estimatedDocs.toLocaleString()})` : ''}
            </button>
          ))}
          <button className="btn small" disabled={busy || !profileId}
            onClick={() => loadCollections(profileId)} title="Reload collection list"><Icon name="refresh" size={14} /> Refresh</button>
        </div>
      )}
      <div className="form-grid">
        <div className="field"><label htmlFor="fld-phase9-17">Filter (JSON)</label>
          <input id="fld-phase9-17" value={filter} placeholder='{"city": "Yangon"}' spellCheck={false}
            onChange={(e) => setFilter(e.target.value)}
            onKeyDown={(e) => { if (e.key === 'Enter' && collection) void find(); }} /></div>
        <div className="field"><label htmlFor="fld-phase9-18">Limit (1–200)</label>
          <input id="fld-phase9-18" type="number" min={1} max={200} value={limit}
            onChange={(e) => setLimit(Number(e.target.value) || 50)} /></div>
      </div>
      <button className="btn primary" disabled={busy || !profileId || !collection} onClick={() => void find()}>
        {busy ? 'Finding…' : 'Find documents'}</button>
      <ErrBox error={error} />
      <BusyNote busy={busy} label="Talking to MongoDB…" />
      {found && (
        <>
          <p><strong>{found.documents.length} shown</strong>
            {found.count >= 0 ? ` of ${found.count.toLocaleString()} matching` : ''}
            {found.truncated && <> · <Icon name="warn" size={12} className="warn" /> more match than the limit</>}</p>
          {found.documents.length === 0 && <p className="hint">No documents match this filter.</p>}
          {found.documents.map((raw, i) => {
            const id = docId(raw);
            return (
              <div key={i} className="mongo-doc">
                <pre className="sql-preview">{pretty(raw)}</pre>
                <div className="toolbar wrap" style={{ marginTop: 6 }}>
                  <button className="btn small" disabled={readOnly || !id}
                    title={readOnly ? 'Read-only profile' : 'Edit this document (update by _id)'}
                    onClick={() => { setEditId(id); setEditDoc(pretty(raw)); }}>Edit</button>
                  <button className="btn small danger" disabled={busy || readOnly || !id}
                    title={readOnly ? 'Read-only profile' : 'Delete this document permanently'}
                    onClick={() => mutate(`Delete document ${id} from ${collection}? This cannot be undone.`,
                      () => api.MongoDeleteDocument(profileId, collection, id, true))}>
                    Delete</button>
                  <button className="btn small" onClick={() => { void copyText(pretty(raw)); onNotice('Document copied'); }}>
                    Copy JSON</button>
                </div>
              </div>
            );
          })}
        </>
      )}
      {editId && (
        <div className="explore-group">
          <h4>Edit document <span className="mono">{editId}</span></h4>
          <textarea className="sql-editor" rows={7} aria-label="Document JSON" spellCheck={false}
            value={editDoc} disabled={readOnly} onChange={(e) => setEditDoc(e.target.value)} />
          <div className="toolbar wrap" style={{ marginTop: 8 }}>
            <button className="btn primary" disabled={busy || readOnly}
              onClick={() => mutate(`Update document ${editId} in ${collection}?`,
                () => api.MongoUpdateDocument(profileId, collection, editId, editDoc, true))}>
              Save update</button>
            <button className="btn" onClick={() => setEditId('')}>Cancel</button>
          </div>
        </div>
      )}
      <div className="explore-group">
        <h4>Insert document</h4>
        <textarea className="sql-editor" rows={4} aria-label="New document JSON" spellCheck={false}
          value={insertDoc} disabled={readOnly} onChange={(e) => setInsertDoc(e.target.value)} />
        <button className="btn" style={{ marginTop: 8 }}
          disabled={busy || readOnly || !profileId || !collection}
          title={readOnly ? 'Read-only profile' : 'Insert this JSON document'}
          onClick={() => mutate(`Insert this document into ${collection}?`,
            () => api.MongoInsertDocument(profileId, collection, insertDoc, true))}>
          Insert document</button>
      </div>
    </section>
  );
}

// --- Data files ---

function FilesSection(props: ExploreProps) {
  const { onDataFile } = props;
  const { busy, error, run } = useRun();
  const [path, setPath] = useState('');
  const [result, setResult] = useState<DataFileResult | null>(null);
  return (
    <section className="card">
      <h3>Query a data file — Parquet, CSV, JSON</h3>
      <p className="muted">
        The file is imported into a temporary <strong>read-only</strong> SQLite database and opened
        like any table, so you can browse, search and run SQL on it. The original file is never
        modified; re-opening creates a fresh import (up to 500,000 rows).
      </p>
      <div className="field"><label htmlFor="fld-phase9-19">Data file</label>
        <div className="url-row">
          <input id="fld-phase9-19" value={path} placeholder="/path/to/sales.parquet · data.csv · export.json"
            spellCheck={false} onChange={(e) => setPath(e.target.value)} />
          <button className="btn" disabled={busy} title="Pick a Parquet/CSV/JSON file"
            onClick={() => run(async () => {
              const picked = await api.PickDataFile();
              if (picked) setPath(picked);
            })}>Browse…</button>
        </div>
      </div>
      <button className="btn primary" disabled={busy || !path.trim()}
        onClick={() => run(async () => {
          const r = await api.OpenDataFile(path.trim());
          setResult(r);
          onDataFile(r);
        }, 'check the file exists and is Parquet, CSV/TSV or JSON/NDJSON')}>
        {busy ? 'Importing…' : 'Open & query'}</button>
      <ErrBox error={error} />
      <BusyNote busy={busy} label="Importing file into temporary SQLite…" />
      {result && (
        <div className="explore-group">
          <p><strong>{result.table}</strong> · {result.format} · {result.rowCount.toLocaleString()} rows
            {result.truncated && <> · <Icon name="warn" size={12} className="warn" /> truncated at the 500,000-row cap</>}</p>
          <p className="muted">{result.note}</p>
          <div className="table-scroll"><table className="mini-table">
            <thead><tr><th>Column</th><th>Imported type</th></tr></thead>
            <tbody>
              {result.columns.map((c) => <tr key={c.name}><td>{c.name}</td><td>{c.type}</td></tr>)}
            </tbody>
          </table></div>
          <p className="meta">Temporary database: <span className="mono">{result.tempDbPath}</span> —
            deleting the “{result.profile.name}” profile leaves the temp file for the OS to clean up.</p>
        </div>
      )}
    </section>
  );
}

// --- Performance + monitoring + health ---

/** Inline SVG line chart for size history (no chart library, theme
 * tokens only, scales to the card width at 390px). */
function SizeChart({ points, label }: {
  points: { at: string; bytes: number }[]; label: string;
}) {
  const valid = points.filter((p) => p.bytes >= 0);
  if (valid.length < 2) {
    return <p className="hint">Not enough size snapshots yet — viewing this
      dashboard records one (throttled to every 10 minutes), and scheduled
      snapshots run for connected sessions while the app is open.</p>;
  }
  const w = 640; const h = 160; const pad = 8;
  const min = Math.min(...valid.map((p) => p.bytes));
  const max = Math.max(...valid.map((p) => p.bytes));
  const span = Math.max(1, max - min);
  const xy = valid.map((p, i) => [
    pad + (i / (valid.length - 1)) * (w - pad * 2),
    h - pad - ((p.bytes - min) / span) * (h - pad * 2),
  ] as const);
  const first = valid[0]; const last = valid[valid.length - 1];
  const delta = last.bytes - first.bytes;
  const pct = first.bytes > 0 ? (delta / first.bytes) * 100 : 0;
  return (
    <div className="size-chart">
      <svg viewBox={`0 0 ${w} ${h}`} role="img" className="size-chart-svg"
        aria-label={`${label}: ${fmtBytes(first.bytes)} to ${fmtBytes(last.bytes)} across ${valid.length} snapshots`}>
        <polyline fill="none" stroke="var(--accent)" strokeWidth="2.5"
          points={xy.map(([x, y]) => `${x},${y}`).join(' ')} />
        {xy.map(([x, y], i) => (
          <circle key={i} cx={x} cy={y} r="3.5" fill="var(--accent)">
            <title>{valid[i].at}: {fmtBytes(valid[i].bytes)}</title>
          </circle>
        ))}
      </svg>
      <div className="toolbar wrap" style={{ margin: 0 }}>
        <span className="meta">{first.at.slice(0, 10)} · {fmtBytes(first.bytes)}</span>
        <span className="sp" />
        <span className="meta">
          {delta >= 0 ? '+' : ''}{fmtBytes(delta)} ({pct >= 0 ? '+' : ''}{pct.toFixed(1)}%)
          {' '}over {valid.length} snapshots
        </span>
        <span className="sp" />
        <span className="meta">{last.at.slice(0, 10)} · {fmtBytes(last.bytes)}</span>
      </div>
    </div>
  );
}

function PerfSection(props: ExploreProps) {
  const { session, onGoConnections, onNotice } = props;
  const { busy, error, run } = useRun();
  const [stats, setStats] = useState<PerfStats | null>(null);
  const [analysis, setAnalysis] = useState<PerfAnalysis | null>(null);
  const [auto, setAuto] = useState(false);
  const [threshold, setThreshold] = useState('');
  const [growthTable, setGrowthTable] = useState('');
  const load = useCallback(() => {
    if (!session) return;
    void run(async () => {
      const next = await api.GetPerfAnalysis(session.id);
      setAnalysis(next);
      setStats(next.stats);
      setThreshold(String(next.stats.longQueryThresholdSec));
    }, 'check the connection is still live');
  }, [session, run]);
  useEffect(() => { load(); }, [load]);
  useEffect(() => {
    if (!auto) return undefined;
    const t = window.setInterval(load, 15000);
    return () => window.clearInterval(t);
  }, [auto, load]);
  if (!session) return <ConnectFirst what="The performance dashboard" onGoConnections={onGoConnections} />;
  const maxSize = Math.max(1, ...(stats?.tableSizes.map((t) => Math.max(0, t.sizeBytes)) ?? [1]));
  const overThreshold = (stats?.longRunning ?? [])
    .filter((q) => q.durationSec >= (stats?.longQueryThresholdSec ?? 30));
  const historyTables = [...new Set(
    (stats?.sizeHistory ?? []).flatMap((p) => p.tables.map((t) => t.table)))].sort();
  const activeGrowthTable = historyTables.includes(growthTable)
    ? growthTable : (historyTables[0] ?? '');
  const saveThreshold = () => run(async () => {
    const value = Math.max(1, Math.min(86400, Math.round(Number(threshold)) || 30));
    const settings = await api.GetSettings();
    await api.SaveSettings({ ...settings, longQueryThresholdSec: value });
    onNotice(`Long-query warning threshold saved: ${value}s`);
    load();
  }, 'saving the threshold needs app storage');
  return (
    <section className="card">
      <h3><Icon name="gauge" size={16} /> Performance Analyzer</h3>
      <p className="muted">Server size, connections, cache, slowest and currently
        running queries, size history and a transparent health score, plus
        evidence-ranked bottlenecks and an explain box. Anything the server
        does not report shows as n/a — never guessed. Read-only: nothing
        here changes the server, and index SQL is copy-only for your review.</p>
      <div className="toolbar wrap">
        <button className="btn primary" disabled={busy} onClick={load}>
          {busy ? 'Loading…' : <><Icon name="refresh" size={14} /> Refresh</>}</button>
        <label className="switch" style={{ margin: 0 }}>
          <input type="checkbox" checked={auto} onChange={(e) => setAuto(e.target.checked)} />
          Auto-refresh every 15s
        </label>
        <label className="field inline-field">
          <span className="meta">Warn after (seconds)</span>
          <input type="number" min={1} max={86400} value={threshold}
            aria-label="Long-query warning threshold in seconds"
            onChange={(e) => setThreshold(e.target.value)} />
        </label>
        <button className="btn" disabled={busy || !threshold} onClick={saveThreshold}>
          <Icon name="save" size={14} /> Save threshold</button>
        {stats && <span className="meta">{stats.driver} {stats.serverVersion} · {stats.database} · {stats.durationMs} ms</span>}
      </div>
      <ErrBox error={error} />
      <BusyNote busy={busy && !stats} label="Collecting stats…" />
      {stats && (
        <>
          {overThreshold.length > 0 && (
            <div className="warn-banner" role="alert">
              <Icon name="warn" size={15} /> {overThreshold.length}{' '}
              {overThreshold.length === 1 ? 'query has' : 'queries have'} been
              running longer than the {stats.longQueryThresholdSec}s threshold
              (longest {Math.round(Math.max(...overThreshold.map((q) => q.durationSec)))}s).
              This view is read-only — it never kills queries.
            </div>
          )}
          <div className="stat-cards">
            <div className="stat-card"><span className="stat-num">{fmtBytes(stats.databaseSizeBytes)}</span><span className="meta">database size</span></div>
            <div className="stat-card"><span className="stat-num">{stats.activeConnections < 0 ? 'n/a' : stats.activeConnections}</span><span className="meta">active connections{stats.pool.serverMaxConns > 0 ? ` of ${stats.pool.serverMaxConns} max` : ''}</span></div>
            <div className="stat-card"><span className="stat-num">{fmtUptime(stats.uptimeSec)}</span><span className="meta">server uptime</span></div>
            <div className="stat-card"><span className="stat-num">{stats.cacheHitRatio < 0 ? 'n/a' : `${Math.round(stats.cacheHitRatio * 1000) / 10}%`}</span><span className="meta">cache hit ratio</span></div>
            <div className="stat-card">
              <span className="stat-num">{stats.pool.open} open · {stats.pool.inUse} in use · {stats.pool.idle} idle</span>
              <span className="meta">this app&apos;s pool{stats.pool.waitCount > 0 ? ` · waited ${stats.pool.waitCount}× (${stats.pool.waitDurationMs} ms)` : ' · no waits'}</span>
            </div>
            <div className="stat-card">
              <span className="stat-num">{stats.deadlocks.available ? stats.deadlocks.count : 'n/a'}</span>
              <span className="meta">deadlocks{stats.deadlocks.available ? ` (${stats.deadlocks.source})` : ''}</span>
            </div>
          </div>
          {stats.pool.note && <p className="muted">{stats.pool.note}</p>}
          {stats.deadlocks.note && <p className="muted">{stats.deadlocks.note}</p>}
          {stats.notes.map((n) => <p key={n} className="muted">{n}</p>)}
          {analysis && <PerfAnalysisSections analysis={analysis} onNotice={onNotice} />}

          <h4 className="section-h">EXPLAIN A QUERY</h4>
          <PerfExplainBox sessionId={session.id} onNotice={onNotice} />

          <h4 className="section-h">HEALTH{stats.health.score >= 0 ? ` — ${stats.health.score}/100` : ' — NOT ENOUGH MEASURED DATA'}</h4>
          <div className="health-grid">
            {stats.health.categories.map((c) => (
              <div key={c.id} className={`health-card health-${c.status}`}>
                <div className="toolbar wrap" style={{ margin: 0 }}>
                  <strong>{c.label}</strong>
                  <span className="sp" />
                  <span className="health-score">{c.score < 0 ? 'n/a' : `${c.score}/100`}</span>
                </div>
                <ul className="health-evidence">
                  {c.evidence.map((e) => <li key={e}>{e}</li>)}
                </ul>
              </div>
            ))}
          </div>
          <details className="advanced-box">
            <summary>How the health score is calculated</summary>
            <p className="muted">{stats.health.formula}</p>
          </details>

          <h4 className="section-h">RUNNING QUERIES</h4>
          {stats.longRunning.length === 0 && (
            <p className="hint">No other queries are running on this database
              right now (or this server does not expose them — see notes above).</p>
          )}
          {stats.longRunning.length > 0 && (
            <div className="table-scroll"><table className="mini-table">
              <thead><tr><th>Running</th><th>User</th><th>State</th><th>Query</th><th>Wait</th></tr></thead>
              <tbody>
                {stats.longRunning.map((q) => (
                  <tr key={q.id} className={q.durationSec >= stats.longQueryThresholdSec ? 'row-warn' : ''}>
                    <td>{q.durationSec >= stats.longQueryThresholdSec
                      ? <><Icon name="warn" size={13} /> {Math.round(q.durationSec)}s</>
                      : `${Math.round(q.durationSec)}s`}</td>
                    <td>{q.user || '—'}</td>
                    <td>{q.state || '—'}</td>
                    <td className="mono wrap-cell">{q.sql || '—'}</td>
                    <td>{q.waitEvent || '—'}</td>
                  </tr>
                ))}
              </tbody>
            </table></div>
          )}

          <h4 className="section-h">SIZE HISTORY</h4>
          {stats.snapshotNote && <p className="muted">{stats.snapshotNote}</p>}
          <SizeChart label="Database size history"
            points={stats.sizeHistory.map((p) => ({ at: p.capturedAt, bytes: p.databaseSizeBytes }))} />
          {historyTables.length > 0 && (
            <>
              <div className="toolbar wrap">
                <label className="field inline-field">
                  <span className="meta">Table growth</span>
                  <select aria-label="Table for growth chart" value={activeGrowthTable}
                    onChange={(e) => setGrowthTable(e.target.value)}>
                    {historyTables.map((t) => <option key={t} value={t}>{t}</option>)}
                  </select>
                </label>
              </div>
              <SizeChart label={`Table ${activeGrowthTable} size history`}
                points={stats.sizeHistory.map((p) => ({
                  at: p.capturedAt,
                  bytes: p.tables.find((t) => t.table === activeGrowthTable)?.sizeBytes ?? -1,
                }))} />
            </>
          )}

          <h4 className="section-h">LARGEST TABLES</h4>
          {stats.tableSizes.length === 0 && <p className="hint">No table sizes reported by this server.</p>}
          {stats.tableSizes.length > 0 && (
            <div className="table-scroll"><table className="mini-table">
              <thead><tr><th>Table</th><th>Rows</th><th>Size</th><th>Indexes</th><th><span className="sr-only">Size bar</span></th><th>Drill-down</th></tr></thead>
              <tbody>
                {stats.tableSizes.map((t) => (
                  <tr key={t.table}>
                    <td>{t.table}</td>
                    <td>{t.rows < 0 ? 'n/a' : t.rows.toLocaleString()}</td>
                    <td>{fmtBytes(t.sizeBytes)}</td>
                    <td>{t.indexBytes < 0 ? 'n/a' : fmtBytes(t.indexBytes)}</td>
                    <td className="bar-cell">
                      <span className="size-bar" style={{ width: `${Math.max(2, (Math.max(0, t.sizeBytes) / maxSize) * 100)}%` }} />
                    </td>
                    <td><IndexDrilldown sessionId={session.id} table={t.table} onNotice={onNotice} /></td>
                  </tr>
                ))}
              </tbody>
            </table></div>
          )}
          <h4 className="section-h">SLOWEST QUERIES</h4>
          {stats.slowQueries.length === 0 && <p className="hint">No slow-query data available yet — run some queries first.</p>}
          {stats.slowQueries.length > 0 && (
            <div className="table-scroll"><table className="mini-table">
              <thead><tr><th>Query</th><th>Calls</th><th>Avg</th><th>Total</th><th>Source</th></tr></thead>
              <tbody>
                {stats.slowQueries.map((q, i) => (
                  <tr key={i}>
                    <td className="mono wrap-cell">{q.sql}</td>
                    <td>{q.calls < 0 ? 'n/a' : q.calls.toLocaleString()}</td>
                    <td>{Math.round(q.avgMs)} ms</td>
                    <td>{Math.round(q.totalMs).toLocaleString()} ms</td>
                    <td>{q.source}</td>
                  </tr>
                ))}
              </tbody>
            </table></div>
          )}
        </>
      )}
    </section>
  );
}

// --- Users & grants ---

function UsersSection(props: ExploreProps) {
  const { session, onGoConnections } = props;
  const { busy, error, run } = useRun();
  const [result, setResult] = useState<UsersGrantsResult | null>(null);
  const load = useCallback(() => {
    if (!session) return;
    void run(async () => setResult(await api.ListUsersGrants(session.id)),
      'listing users may need admin privileges on this server');
  }, [session, run]);
  useEffect(() => { load(); }, [load]);
  if (!session) return <ConnectFirst what="The users & grants viewer" onGoConnections={onGoConnections} />;
  return (
    <section className="card">
      <h3>Users &amp; grants</h3>
      <p className="muted">Read-only view of database users, roles and privileges. Nothing here can be changed.</p>
      <button className="btn" disabled={busy} onClick={load}>{busy ? 'Loading…' : <><Icon name="refresh" size={14} /> Refresh</>}</button>
      <ErrBox error={error} />
      <BusyNote busy={busy && !result} label="Reading users…" />
      {result && !result.supported && <p className="warn-banner">{result.note}</p>}
      {result?.supported && (
        <>
          {result.note && <p className="muted">{result.note}</p>}
          {result.users.length === 0 && <p className="hint">No users reported.</p>}
          {result.users.length > 0 && (
            <div className="table-scroll"><table className="mini-table">
              <thead><tr><th>User</th><th>Host</th><th>Roles</th><th>Grants</th></tr></thead>
              <tbody>
                {result.users.map((u, i) => (
                  <tr key={i}>
                    <td><strong>{u.name}</strong></td>
                    <td>{u.host || '—'}</td>
                    <td>{u.roles.length ? u.roles.join(', ') : '—'}</td>
                    <td className="wrap-cell">{u.grants.length ? u.grants.join(' · ') : '—'}</td>
                  </tr>
                ))}
              </tbody>
            </table></div>
          )}
        </>
      )}
    </section>
  );
}

// --- Explore root ---

export default function ExploreView(props: ExploreProps) {
  const { section, onSection } = props;
  const active = EXPLORE_SECTIONS.some(([id]) => id === section) ? section : 'search';
  return (
    <div className="power-view explore-view">
      <div className="toolbar wrap" role="tablist" aria-label="Explore tools">
        {EXPLORE_SECTIONS.map(([id, label, icon]) => (
          <button key={id} role="tab" aria-selected={active === id}
            className={active === id ? 'btn small primary' : 'btn small'}
            onClick={() => onSection(id)}><Icon name={icon} size={14} /> {label}</button>
        ))}
      </div>
      {active === 'search' && <SearchSection {...props} />}
      {active === 'quality' && <QualitySection {...props} />}
      {active === 'docs' && <DocsSection {...props} />}
      {active === 'notebook' && <NotebookSection {...props} />}
      {active === 'format' && <FormatSection {...props} />}
      {active === 'geo' && <GeoSection {...props} />}
      {active === 'vector' && <VectorSection {...props} />}
      {active === 'git' && <GitSection {...props} />}
      {active === 'redis' && <RedisSection {...props} />}
      {active === 'mongo' && <MongoSection {...props} />}
      {active === 'files' && <FilesSection {...props} />}
      {active === 'perf' && <PerfSection {...props} />}
      {active === 'users' && <UsersSection {...props} />}
      {active === 'crossdb' && (
        <Suspense fallback={<p className="hint" role="status">Loading cross-database…</p>}>
          <CrossDbSection profiles={props.profiles} session={props.session}
            onNotice={props.onNotice} onError={props.onError} />
        </Suspense>
      )}
      {active === 'querydiff' && (
        <Suspense fallback={<p className="hint" role="status">Loading query diff…</p>}>
          <QueryDiffView profiles={props.profiles} session={props.session} />
        </Suspense>
      )}
    </div>
  );
}
