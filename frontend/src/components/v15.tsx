// v1.5 + Phase 7: CSV/XLSX/JSON import wizard, ERD graph, schema compare.
import { EmptyState, LoadingState } from './State';
import { useEffect, useMemo, useRef, useState } from 'react';
import { Icon, type IconName } from './Icon';
import {
  api, errorMessage, onProgress,
  type CSVColumnMapping, type CSVPreview, type ERDResult,
  type ImportCSVResult, type ImportPlanPreview, type Profile, type ProgressEvent,
  type SchemaCompareResult, type SessionInfo, type TableInfo,
} from '../lib/api';
import { ModalShell } from './modals';
import { copyText } from './editing';

// ---------------------------------------------------------------- CSV import

interface MapRow extends CSVColumnMapping { skip: boolean }

const TRANSFORM_SUGGESTIONS = [
  'trim', 'trim|upper', 'trim|lower', 'trim|title', 'collapse-space',
  'trim|null-if-empty', 'null-if:N/A', 'default:unknown',
  'replace:MM=>Myanmar', 'date:date', 'date:datetime', 'date:iso',
  'round:2', 'abs',
];

// Backend type vocabulary for CSV mapping/inference.
const TYPE_SUGGESTIONS = ['text', 'int', 'float', 'bool', 'date'];

export function CsvImportModal({
  sessionId, readOnly, tables, defaultTable, onClose, onImported,
}: {
  sessionId: string;
  readOnly: boolean;
  tables: TableInfo[];
  defaultTable: string;
  onClose: () => void;
  onImported: (table: string) => void;
}) {
  const [filePath, setFilePath] = useState('');
  const [sheet, setSheet] = useState('');
  const [preview, setPreview] = useState<CSVPreview | null>(null);
  const [hasHeader, setHasHeader] = useState(true);
  const [targetMode, setTargetMode] = useState<'existing' | 'create'>('create');
  const [existingTable, setExistingTable] = useState(defaultTable || tables[0]?.name || '');
  const [newTable, setNewTable] = useState('');
  const [mapping, setMapping] = useState<MapRow[]>([]);
  const [existingColumns, setExistingColumns] = useState<string[]>([]);
  const [conflictMode, setConflictMode] = useState<'skip' | 'abort'>('skip');
  const [emptyAsNull, setEmptyAsNull] = useState(true);
  const [busy, setBusy] = useState(false);
  const [running, setRunning] = useState(false);
  const [progress, setProgress] = useState<ProgressEvent | null>(null);
  const [result, setResult] = useState<ImportCSVResult | null>(null);
  const [removeDuplicates, setRemoveDuplicates] = useState(false);
  const [duplicateColumns, setDuplicateColumns] = useState('');
  const [plan, setPlan] = useState<ImportPlanPreview | null>(null);
  const [planBusy, setPlanBusy] = useState(false);
  const [error, setError] = useState('');
  const jobRef = useRef('');

  useEffect(() => onProgress('import:progress', (e) => {
    if (e.jobId === jobRef.current) setProgress(e);
  }), []);

  useEffect(() => {
    if (targetMode !== 'existing' || !existingTable) { setExistingColumns([]); return; }
    let live = true;
    void api.DescribeTable(sessionId, existingTable)
      .then((d) => { if (live) setExistingColumns(d.columns.map((c) => c.name)); })
      .catch(() => { if (live) setExistingColumns([]); });
    return () => { live = false; };
  }, [sessionId, targetMode, existingTable]);

  const applyPreview = (path: string, pv: CSVPreview) => {
    setFilePath(path);
    setPreview(pv);
    setHasHeader(pv.hasHeader);
    setMapping(pv.headers.map((h, i) => ({
      source: h, target: h, type: pv.inferredTypes[i] ?? 'text', skip: false, transform: '',
    })));
    setPlan(null);
    const base = (path.split(/[\\/]/).pop() ?? 'imported')
      .replace(/\.(csv|tsv|xlsx|json|ndjson|jsonl|parquet)$/i, '').replace(/[^A-Za-z0-9_]+/g, '_').replace(/^(\d)/, '_$1');
    setNewTable((cur) => cur || base || 'imported');
    setResult(null);
    setProgress(null);
  };

  const pick = async () => {
    setBusy(true); setError('');
    try {
      const path = await api.PickImportFile();
      if (!path) return; // cancelled
      const pv = await api.PreviewImport(path, '', '');
      setSheet(pv.sheetNames?.[0] ?? '');
      applyPreview(path, pv);
    } catch (e) { setError(errorMessage(e)); } finally { setBusy(false); }
  };

  const target = targetMode === 'create' ? newTable.trim() : existingTable;
  const activeMapping = mapping.filter((m) => !m.skip);
  const problems: string[] = [];
  if (preview) {
    if (!target) problems.push('Target table name is empty');
    if (targetMode === 'create' && tables.some((t) => t.name === target)) {
      problems.push(`Table "${target}" already exists — pick it as an existing target instead`);
    }
    if (activeMapping.length === 0) problems.push('All columns are skipped');
    const seen = new Set<string>();
    for (const m of activeMapping) {
      if (!m.target.trim()) problems.push(`Column "${m.source}" has an empty target name`);
      if (seen.has(m.target.trim().toLowerCase())) problems.push(`Duplicate target column "${m.target}"`);
      seen.add(m.target.trim().toLowerCase());
      if (targetMode === 'create' && !m.type.trim()) problems.push(`Column "${m.source}" has no type`);
    }
    if (readOnly) problems.push('This connection is read-only — import is disabled');
  }

  const buildRequest = (jobId: string) => ({
    jobId, filePath, table: target, createTable: targetMode === 'create',
    hasHeader: preview && (preview.format === 'json' || preview.format === 'parquet') ? true : hasHeader,
    conflictMode, emptyAsNull, format: preview?.format ?? '', sheet,
    removeDuplicates,
    duplicateColumns: duplicateColumns.split(',').map((s) => s.trim()).filter(Boolean),
    // Empty target = skip this source column (backend contract).
    mapping: mapping.map((m) => ({
      source: m.source, target: m.skip ? '' : m.target.trim(),
      type: m.type.trim(), transform: (m.transform ?? '').trim(),
    })),
  });

  const previewPlan = async () => {
    if (!preview || problems.length > 0) return;
    setPlanBusy(true); setError('');
    try {
      setPlan(await api.PreviewImportPlan(sessionId, buildRequest('plan-preview')));
    } catch (e) { setError(errorMessage(e)); } finally { setPlanBusy(false); }
  };

  const start = async () => {
    if (!preview || problems.length > 0) return;
    const jobId = `import-${Date.now()}`;
    jobRef.current = jobId;
    setRunning(true); setError(''); setResult(null); setProgress(null);
    try {
      const res = await api.ImportData(sessionId, buildRequest(jobId));
      setResult(res);
      onImported(target);
    } catch (e) { setError(errorMessage(e)); } finally { setRunning(false); }
  };

  const pct = preview && progress && preview.totalRows > 0
    ? Math.min(100, Math.round((progress.rows / preview.totalRows) * 100)) : null;

  return (
    <ModalShell
      title="Import data (CSV / Excel / JSON / Parquet)"
      onClose={onClose}
      footer={(
        <>
          {running ? (
            <button className="btn danger" onClick={() => void api.CancelJob(jobRef.current).catch(() => {})}>
              <Icon name="stop" size={12} /> Cancel import
            </button>
          ) : (
            <button className="btn" onClick={onClose}>{result ? 'Done' : 'Close'}</button>
          )}
          <span className="sp" />
          {preview && !result && (
            <button
              className="btn" disabled={running || planBusy || problems.length > 0}
              title={problems[0] ?? 'Dry-run mapping, transforms, type conversion and duplicate removal — writes nothing'}
              onClick={() => void previewPlan()}
            >
              <Icon name="eye" size={14} /> {planBusy ? 'Checking…' : 'Preview plan (dry run)'}
            </button>
          )}
          {preview && !result && (
            <button
              className="btn primary" disabled={running || problems.length > 0}
              title={problems[0] ?? 'Start import'} onClick={() => void start()}
            >
              {running ? 'Importing…' : `Import into ${target || '…'}`}
            </button>
          )}
        </>
      )}
    >
      <div className="toolbar" style={{ marginBottom: 8 }}>
        <button className="btn" disabled={busy || running} onClick={() => void pick()}><Icon name="file" size={15} /> Pick import file…</button>
        {filePath && <span className="meta" style={{ overflowWrap: 'anywhere' }}>{filePath}</span>}
      </div>
      {readOnly && <div className="warn-banner"><Icon name="lock" size={14} /> Read-only connection — you can preview, but importing is disabled.</div>}
      {error && <div className="error-box" role="alert">{error}</div>}
      {!preview && <p className="hint">Choose a CSV, Excel (.xlsx), JSON or Parquet file — you will review the preview, column mapping, transforms and a dry-run plan here before importing. JSON nested values import as JSON text; JSON/Parquet null stays NULL. SQL dumps use Restore backup (statement preview + typed confirm).</p>}

      {preview && (
        <>
          <p className="meta">
            {preview.totalRows.toLocaleString()} rows · {preview.headers.length} columns · {(preview.format || 'csv').toUpperCase()}
          </p>
          {preview.sheetNames && preview.sheetNames.length > 1 && (
            <div className="field">
              <label htmlFor="import-sheet">Excel sheet</label>
              <select id="import-sheet" value={sheet} disabled={running || busy}
                onChange={(e) => {
                  const next = e.target.value;
                  setSheet(next);
                  setBusy(true); setError('');
                  void api.PreviewImport(filePath, preview.format, next)
                    .then((pv) => applyPreview(filePath, pv))
                    .catch((err) => setError(errorMessage(err)))
                    .finally(() => setBusy(false));
                }}>
                {preview.sheetNames.map((name) => <option key={name} value={name}>{name}</option>)}
              </select>
            </div>
          )}
          {preview.note && <p className="hint">{preview.note}</p>}
          {preview.format !== 'json' && preview.format !== 'parquet' && (
          <label className="switch">
            <input type="checkbox" checked={hasHeader} disabled={running}
              onChange={(e) => {
                const next = e.target.checked;
                setHasHeader(next);
                // Backend mapping sources are header names, or column1..N
                // when there is no header — rename to match the toggle.
                setMapping((cur) => cur.map((m, i) => ({
                  ...m,
                  source: next ? (preview.hasHeader ? preview.headers[i] : preview.rows[0]?.[i] ?? m.source)
                    : `column${i + 1}`,
                })));
              }} />
            First row is a header
          </label>
          )}
          <div className="gridwrap" style={{ maxHeight: 180, overflowY: 'auto' }}>
            <table aria-label="Import preview">
              <thead><tr>{preview.headers.map((h, i) => (
                <th key={i}>{h} <span className="meta">({preview.inferredTypes[i] ?? 'text'})</span></th>
              ))}</tr></thead>
              <tbody>
                {preview.rows.slice(0, 8).map((row, i) => (
                  <tr key={i}>{preview.headers.map((_, j) => (
                    <td key={j}>{row[j] === '' || row[j] == null
                      ? <span className="null">{emptyAsNull ? 'NULL' : '(empty)'}</span> : row[j]}</td>
                  ))}</tr>
                ))}
              </tbody>
            </table>
          </div>

          <h4 className="section-h">TARGET TABLE</h4>
          <div className="toolbar" role="radiogroup" aria-label="Target table mode">
            <label className="switch" style={{ margin: 0 }}>
              <input type="radio" name="csv-target" checked={targetMode === 'create'}
                onChange={() => setTargetMode('create')} /> Create new table
            </label>
            <label className="switch" style={{ margin: 0 }}>
              <input type="radio" name="csv-target" checked={targetMode === 'existing'}
                onChange={() => setTargetMode('existing')} /> Existing table
            </label>
          </div>
          {targetMode === 'create' ? (
            <div className="field">
              <label htmlFor="csv-new-table">New table name</label>
              <input id="csv-new-table" value={newTable} disabled={running}
                onChange={(e) => setNewTable(e.target.value)} placeholder="customers" />
            </div>
          ) : (
            <div className="field">
              <label htmlFor="csv-existing-table">Existing table</label>
              <select id="csv-existing-table" value={existingTable} disabled={running}
                onChange={(e) => setExistingTable(e.target.value)}>
                {tables.filter((t) => t.type !== 'view').map((t) => (
                  <option key={t.name} value={t.name}>{t.name}</option>
                ))}
              </select>
            </div>
          )}

          <h4 className="section-h">COLUMN MAPPING</h4>
          <datalist id="csv-types">{TYPE_SUGGESTIONS.map((t) => <option key={t} value={t} />)}</datalist>
          <datalist id="csv-transforms">{TRANSFORM_SUGGESTIONS.map((t) => <option key={t} value={t} />)}</datalist>
          <p className="hint">Transforms run before type conversion, pipe-separated: trim, upper, lower, title, collapse-space, null-if-empty, null-if:&lt;value&gt;, default:&lt;value&gt;, replace:&lt;old&gt;=&gt;&lt;new&gt;, prefix:/suffix:, date:date|datetime|iso, round:&lt;places&gt;, abs. NULL stays NULL except default:. Slash dates read day-first (17/12/2026) — check the dry-run sample.</p>
          {existingColumns.length > 0 && (
            <datalist id="csv-existing-cols">{existingColumns.map((c) => <option key={c} value={c} />)}</datalist>
          )}
          <div className="gridwrap">
            <table aria-label="Column mapping">
              <thead><tr><th>Source column</th><th aria-hidden="true"><Icon name="arrow-right" size={13} /></th><th>Target column</th><th>Type</th><th>Transform</th><th>Skip</th></tr></thead>
              <tbody>
                {mapping.map((m, i) => (
                  <tr key={`${m.source}-${i}`} className={m.skip ? 'map-skip' : undefined}>
                    <td>{m.source}</td><td aria-hidden="true"><Icon name="arrow-right" size={13} /></td>
                    <td>
                      <input aria-label={`Target column for ${m.source}`} value={m.target} disabled={m.skip || running}
                        list={targetMode === 'existing' ? 'csv-existing-cols' : undefined}
                        onChange={(e) => setMapping((cur) => cur.map((x, j) => (j === i ? { ...x, target: e.target.value } : x)))} />
                    </td>
                    <td>
                      <input aria-label={`Type for ${m.source}`} value={m.type} disabled={m.skip || running}
                        list="csv-types" style={{ width: 110 }}
                        onChange={(e) => setMapping((cur) => cur.map((x, j) => (j === i ? { ...x, type: e.target.value } : x)))} />
                    </td>
                    <td>
                      <input aria-label={`Transform for ${m.source}`} value={m.transform ?? ''} disabled={m.skip || running}
                        list="csv-transforms" style={{ width: 150 }} placeholder="trim|upper"
                        onChange={(e) => { setPlan(null); setMapping((cur) => cur.map((x, j) => (j === i ? { ...x, transform: e.target.value } : x))); }} />
                    </td>
                    <td>
                      <input type="checkbox" aria-label={`Skip column ${m.source}`} checked={m.skip} disabled={running}
                        onChange={(e) => setMapping((cur) => cur.map((x, j) => (j === i ? { ...x, skip: e.target.checked } : x)))} />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          <div className="form-grid">
            <div className="field">
              <label htmlFor="csv-conflict">On conflict / bad row</label>
              <select id="csv-conflict" value={conflictMode} disabled={running}
                onChange={(e) => setConflictMode(e.target.value as 'skip' | 'abort')}>
                <option value="skip">Skip the row, keep importing</option>
                <option value="abort">Abort the whole import</option>
              </select>
            </div>
            <label className="switch" style={{ alignSelf: 'end' }}>
              <input type="checkbox" checked={emptyAsNull} disabled={running}
                onChange={(e) => setEmptyAsNull(e.target.checked)} />
              Empty cells become NULL
            </label>
            <label className="switch" style={{ alignSelf: 'end' }}>
              <input type="checkbox" checked={removeDuplicates} disabled={running}
                onChange={(e) => { setRemoveDuplicates(e.target.checked); setPlan(null); }} />
              Remove duplicate rows (first wins)
            </label>
            <div className="field">
              <label htmlFor="csv-dup-cols">Duplicate key columns (blank = all mapped)</label>
              <input id="csv-dup-cols" value={duplicateColumns} disabled={running || !removeDuplicates}
                placeholder="id, email"
                onChange={(e) => { setDuplicateColumns(e.target.value); setPlan(null); }} />
            </div>
          </div>
          {plan && (
            <div aria-live="polite">
              <div className={plan.errorCount > 0 ? 'warn-banner' : 'notice-box'} style={{ marginTop: 12 }}>
                <Icon name={plan.errorCount > 0 ? 'warn' : 'check'} size={14} className={plan.errorCount > 0 ? 'warn' : 'ok'} />{' '}
                Dry run ({plan.format.toUpperCase()}): {plan.validRows.toLocaleString()} valid
                of {plan.scannedRows.toLocaleString()} scanned
                {plan.duplicatesRemoved > 0 && <> · {plan.duplicatesRemoved.toLocaleString()} duplicates would be removed</>}
                {plan.errorCount > 0 && <> · {plan.errorCount.toLocaleString()} row error(s)</>}
                {' '}— nothing was written.
              </div>
              {plan.notes.map((n) => <p key={n} className="hint">{n}</p>)}
              {plan.sample.length > 0 && (
                <div className="gridwrap" style={{ maxHeight: 180, overflowY: 'auto' }}>
                  <table aria-label="Transformed sample">
                    <thead><tr>{plan.columns.map((c) => <th key={c}>{c}</th>)}</tr></thead>
                    <tbody>
                      {plan.sample.map((row, i) => (
                        <tr key={i}>{row.map((v, j) => (
                          <td key={j}>{plan.sampleNulls[i]?.[j]
                            ? <span className="null">NULL</span> : v}</td>
                        ))}</tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
              {plan.errors.length > 0 && (
                <div className="gridwrap" style={{ maxHeight: 160, overflowY: 'auto' }}>
                  <table aria-label="Dry-run row errors">
                    <thead><tr><th>Row</th><th>Error</th></tr></thead>
                    <tbody>
                      {plan.errors.slice(0, 50).map((e, i) => (
                        <tr key={i}><td>{e.row}</td><td style={{ whiteSpace: 'normal' }}>{e.message}</td></tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          )}
          {problems.length > 0 && !running && (
            <div className="warn-banner" role="alert">{problems.map((p) => <div key={p}><Icon name="warn" size={14} className="warn" /> {p}</div>)}</div>
          )}
        </>
      )}

      {(running || progress) && !result && (
        <div aria-live="polite">
          <div className="progress-track" role="progressbar"
            aria-valuenow={pct ?? undefined} aria-valuemin={0} aria-valuemax={100} aria-label="Import progress">
            <div className={progress?.done ? 'progress-fill done' : pct == null ? 'progress-fill indeterminate' : 'progress-fill'}
              style={pct != null && !progress?.done ? { width: `${pct}%` } : undefined} />
          </div>
          <p className="meta" style={{ marginTop: 6 }}>
            {progress
              ? `${progress.rows.toLocaleString()}${preview ? ` / ${preview.totalRows.toLocaleString()}` : ''} rows${pct != null ? ` · ${pct}%` : ''}${progress.error ? ` · ${progress.error}` : progress.done ? ' · done' : ' · importing…'}`
              : 'Starting…'}
          </p>
        </div>
      )}

      {result && (
        <div aria-live="polite">
          <div className={result.rowsInserted === 0 && result.errors.length > 0 ? 'warn-banner' : 'notice-box'} style={{ marginTop: 12 }}>
            {result.rowsInserted === 0 && result.errors.length > 0
              ? <><Icon name="warn" size={15} className="warn" /> Import aborted — nothing was inserted into <b>{target}</b> (rolled back).</>
              : <><Icon name="check" size={14} className="ok" /> Imported into <b>{target}</b>: {result.rowsInserted.toLocaleString()} inserted</>}
            {result.rowsSkipped > 0 && <> · {result.rowsSkipped.toLocaleString()} skipped</>}
            {(result.duplicatesRemoved ?? 0) > 0 && <> · {(result.duplicatesRemoved ?? 0).toLocaleString()} duplicates removed</>}
            {result.errors.length > 0 && <> · {result.errors.length.toLocaleString()} error(s)</>}
          </div>
          {result.errors.length > 0 && (
            <div className="gridwrap" style={{ maxHeight: 200, overflowY: 'auto' }}>
              <table aria-label="Import errors">
                <thead><tr><th>Row</th><th>Error</th></tr></thead>
                <tbody>
                  {result.errors.slice(0, 50).map((e, i) => (
                    <tr key={i}><td>{e.row}</td><td style={{ whiteSpace: 'normal' }}>{e.message}</td></tr>
                  ))}
                </tbody>
              </table>
              {result.errors.length > 50 && (
                <p className="hint" style={{ padding: 8 }}>…and {(result.errors.length - 50).toLocaleString()} more</p>
              )}
            </div>
          )}
        </div>
      )}
    </ModalShell>
  );
}

// --------------------------------------------------------------------- ERD

const NODE_W = 232;
const COL_H = 17;
const HEAD_H = 30;
const MAX_COLS = 8;
const MAX_NODES = 300;

interface ErdNode {
  name: string; type: string; x: number; y: number; h: number;
  columns: ERDResult['tables'][number]['columns'];
  fkCols: Set<string>; totalCols: number;
}

function layoutErd(erd: ERDResult): { nodes: ErdNode[]; edges: { from: string; to: string; label: string }[]; w: number; h: number } {
  const tables = erd.tables.slice(0, MAX_NODES);
  const names = new Set(tables.map((t) => t.name));
  const edges = tables.flatMap((t) => (t.foreignKeys ?? [])
    .filter((fk) => names.has(fk.toTable))
    .map((fk) => ({ from: t.name, to: fk.toTable, label: `${fk.fromColumn} -> ${fk.toColumn}` })));
  // Layer = longest FK chain to a referenced table (referenced tables left).
  // Iterate to a fixpoint; the pass cap breaks FK cycles.
  const depth = new Map(tables.map((t) => [t.name, 0]));
  for (let pass = 0; pass < tables.length; pass += 1) {
    let changed = false;
    for (const e of edges) {
      if (e.from === e.to) continue;
      const want = (depth.get(e.to) ?? 0) + 1;
      if (want > (depth.get(e.from) ?? 0) && want <= tables.length) {
        depth.set(e.from, want); changed = true;
      }
    }
    if (!changed) break;
  }
  const layers = new Map<number, typeof tables>();
  for (const t of tables) {
    const d = depth.get(t.name) ?? 0;
    layers.set(d, [...(layers.get(d) ?? []), t]);
  }
  const nodes: ErdNode[] = [];
  let maxY = 0;
  for (const [d, layer] of [...layers.entries()].sort((a, b) => a[0] - b[0])) {
    let y = 16;
    for (const t of [...layer].sort((a, b) => a.name.localeCompare(b.name))) {
      const shown = Math.min(t.columns.length, MAX_COLS);
      const h = HEAD_H + shown * COL_H + (t.columns.length > MAX_COLS ? COL_H : 6);
      nodes.push({
        name: t.name, type: t.type, x: 16 + d * (NODE_W + 72), y, h,
        columns: t.columns.slice(0, MAX_COLS),
        fkCols: new Set((t.foreignKeys ?? []).map((fk) => fk.fromColumn)),
        totalCols: t.columns.length,
      });
      y += h + 22;
    }
    maxY = Math.max(maxY, y);
  }
  const w = 32 + ((Math.max(0, ...layers.keys()) + 1) * (NODE_W + 72));
  return { nodes, edges, w, h: maxY + 16 };
}

export function ErdView({
  session, onOpenTable,
}: {
  session: SessionInfo | null;
  onOpenTable: (table: string) => void;
}) {
  const [erd, setErd] = useState<ERDResult | null>(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  const [query, setQuery] = useState('');
  const [view, setView] = useState({ x: 0, y: 0, k: 1 });
  const dragRef = useRef<{ sx: number; sy: number; vx: number; vy: number; moved: boolean } | null>(null);
  const pointersRef = useRef(new Map<number, { x: number; y: number }>());
  const pinchRef = useRef<{ dist: number; k: number } | null>(null);
  const svgRef = useRef<SVGSVGElement | null>(null);
  useEffect(() => {
    const el = svgRef.current;
    if (!el) return undefined;
    const onWheel = (e: WheelEvent) => {
      e.preventDefault();
      setView((v) => ({ ...v, k: Math.min(2.5, Math.max(0.15, v.k * (e.deltaY < 0 ? 1.1 : 0.9))) }));
    };
    el.addEventListener('wheel', onWheel, { passive: false });
    return () => el.removeEventListener('wheel', onWheel);
  }, [erd]);

  const load = () => {
    if (!session) return;
    setLoading(true); setError('');
    void api.GetERD(session.id)
      .then((r) => { setErd(r); setView({ x: 0, y: 0, k: 1 }); })
      .catch((e) => setError(errorMessage(e)))
      .finally(() => setLoading(false));
  };
  // Reload when the live session changes.
  const sessionId = session?.id ?? '';
  useEffect(() => { setErd(null); if (sessionId) load(); /* eslint-disable-next-line react-hooks/exhaustive-deps */ }, [sessionId]);

  const layout = useMemo(() => (erd ? layoutErd(erd) : null), [erd]);
  const byName = useMemo(() => new Map((layout?.nodes ?? []).map((n) => [n.name, n])), [layout]);
  const q = query.trim().toLowerCase();
  const matches = (name: string) => !q || name.toLowerCase().includes(q);
  const zoom = (factor: number) => setView((v) => ({ ...v, k: Math.min(2.5, Math.max(0.15, v.k * factor)) }));

  if (!session) return <p className="hint big">Connect to a database first — the ERD shows the table and foreign-key graph of the connected database.</p>;
  return (
    <section aria-label="Entity relationship diagram">
      <div className="toolbar">
        <span className="name">ERD — {session.profileName}</span>
        <span className="meta">
          {erd ? `${erd.tables.length} tables · ${layout?.edges.length ?? 0} foreign keys · read-only, click a table to open it` : ''}
        </span>
        <input className="search" placeholder="Highlight table…" value={query}
          aria-label="Highlight table in ERD" onChange={(e) => setQuery(e.target.value)} />
        <button className="btn" aria-label="Zoom out" onClick={() => zoom(0.8)}><Icon name="minus" size={14} /></button>
        <span className="meta" aria-live="polite">{Math.round(view.k * 100)}%</span>
        <button className="btn" aria-label="Zoom in" onClick={() => zoom(1.25)}><Icon name="plus" size={14} /></button>
        <button className="btn" onClick={() => setView({ x: 0, y: 0, k: 1 })}>Reset view</button>
        <button className="btn" disabled={loading} onClick={load}>{loading ? 'Loading…' : <><Icon name="refresh" size={14} /> Reload</>}</button>
        <button className="btn" disabled={!erd} title="Export ERD as SVG file" onClick={() => {
          const dark = document.documentElement.dataset.theme !== 'light'
            && document.documentElement.dataset.theme !== 'solarized-light';
          void api.ExportERD(session.id, dark)
            .then((r) => api.SaveTextFile(r.filename, r.svg))
            .catch((e) => setError(errorMessage(e)));
        }}><Icon name="download" size={15} /> SVG</button>
        <button className="btn" disabled={!erd} title="Copy ERD SVG to clipboard" onClick={() => {
          const dark = document.documentElement.dataset.theme !== 'light'
            && document.documentElement.dataset.theme !== 'solarized-light';
          void api.ExportERD(session.id, dark)
            .then((r) => navigator.clipboard.writeText(r.svg))
            .catch((e) => setError(errorMessage(e)));
        }}>Copy SVG</button>
        <button className="btn" disabled={!erd} title="Export ERD as PNG image" onClick={() => {
          const dark = document.documentElement.dataset.theme !== 'light'
            && document.documentElement.dataset.theme !== 'solarized-light';
          void api.ExportERD(session.id, dark).then((r) => {
            const img = new Image();
            img.onload = () => {
              const canvas = document.createElement('canvas');
              canvas.width = r.width * 2; canvas.height = r.height * 2;
              const ctx = canvas.getContext('2d');
              if (!ctx) return;
              ctx.scale(2, 2); ctx.drawImage(img, 0, 0);
              canvas.toBlob((blob) => {
                if (!blob) return;
                const a = document.createElement('a');
                a.href = URL.createObjectURL(blob);
                a.download = 'erd-diagram.png';
                a.click();
                URL.revokeObjectURL(a.href);
              }, 'image/png');
            };
            img.src = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(r.svg);
          }).catch((e) => setError(errorMessage(e)));
        }}><Icon name="download" size={15} /> PNG</button>
      </div>
      {error && <div className="error-box" role="alert">{error}</div>}
      {erd && (erd.truncated || erd.tables.length > MAX_NODES) && (
        <div className="warn-banner">
          Showing {Math.min(MAX_NODES, erd.tables.length)} of {erd.totalTables ?? erd.tables.length} tables
          {erd.truncated ? ' (backend cap)' : ''} to keep the graph responsive.
        </div>
      )}
      {layout && (
        <div className="erd-wrap">
          <svg
            ref={svgRef}
            className="erd-svg" role="group" aria-label={`ERD graph with ${layout.nodes.length} tables`}
            onPointerDown={(e) => {
              pointersRef.current.set(e.pointerId, { x: e.clientX, y: e.clientY });
              (e.currentTarget as SVGSVGElement).setPointerCapture(e.pointerId);
              if (pointersRef.current.size === 2) {
                const [a, b] = [...pointersRef.current.values()];
                pinchRef.current = { dist: Math.hypot(a.x - b.x, a.y - b.y), k: view.k };
                dragRef.current = null;
              } else {
                dragRef.current = { sx: e.clientX, sy: e.clientY, vx: view.x, vy: view.y, moved: false };
              }
            }}
            onPointerMove={(e) => {
              if (pointersRef.current.has(e.pointerId)) {
                pointersRef.current.set(e.pointerId, { x: e.clientX, y: e.clientY });
              }
              if (pinchRef.current && pointersRef.current.size === 2) {
                const [a, b] = [...pointersRef.current.values()];
                const dist = Math.hypot(a.x - b.x, a.y - b.y);
                if (dist > 0) {
                  const k = Math.min(2.5, Math.max(0.15, pinchRef.current.k * (dist / pinchRef.current.dist)));
                  setView((v) => ({ ...v, k }));
                }
                return;
              }
              const d = dragRef.current;
              if (!d) return;
              const dx = e.clientX - d.sx; const dy = e.clientY - d.sy;
              if (Math.abs(dx) + Math.abs(dy) > 4) d.moved = true;
              if (d.moved) setView((v) => ({ ...v, x: d.vx + dx, y: d.vy + dy }));
            }}
            onPointerUp={(e) => {
              pointersRef.current.delete(e.pointerId);
              if (pointersRef.current.size < 2) pinchRef.current = null;
              window.setTimeout(() => { dragRef.current = null; }, 0);
            }}
            onPointerCancel={(e) => {
              pointersRef.current.delete(e.pointerId);
              pinchRef.current = null;
              dragRef.current = null;
            }}
          >
            <defs>
              <marker id="erd-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
                <path d="M0,0 L10,5 L0,10 z" className="erd-arrowhead" />
              </marker>
            </defs>
            <g transform={`translate(${view.x},${view.y}) scale(${view.k})`}>
              {layout.edges.map((e, i) => {
                const a = byName.get(e.from); const b = byName.get(e.to);
                if (!a || !b) return null;
                const x1 = a.x; const y1 = a.y + a.h / 2;
                const x2 = b.x + NODE_W; const y2 = b.y + b.h / 2;
                const bend = Math.max(40, Math.abs(x1 - x2) / 2);
                const dim = q && !matches(e.from) && !matches(e.to);
                return (
                  <g key={i} className={dim ? 'erd-edge dim' : 'erd-edge'}>
                    <path d={`M${x1},${y1} C${x1 - bend},${y1} ${x2 + bend},${y2} ${x2},${y2}`} markerEnd="url(#erd-arrow)" />
                    <text x={(x1 + x2) / 2} y={(y1 + y2) / 2 - 4} textAnchor="middle" className="erd-edge-label">{e.label}</text>
                  </g>
                );
              })}
              {layout.nodes.map((n) => (
                <g
                  key={n.name}
                  className={`erd-node${q && matches(n.name) ? ' hit' : ''}${q && !matches(n.name) ? ' dim' : ''}`}
                  transform={`translate(${n.x},${n.y})`}
                  role="button" tabIndex={0}
                  onClick={() => { if (!dragRef.current?.moved) onOpenTable(n.name); }}
                  onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); onOpenTable(n.name); } }}
                >
                  <title>{`Open table ${n.name}`}</title>
                  <rect width={NODE_W} height={n.h} rx={8} className="erd-node-box" />
                  <rect width={NODE_W} height={HEAD_H} rx={8} className="erd-node-head" />
                  <text x={10} y={20} className="erd-node-title">
                    {n.name.length > 26 ? `${n.name.slice(0, 25)}…` : n.name}{n.type === 'view' ? ' (view)' : ''}
                  </text>
                  {n.columns.map((c, i) => (
                    <text key={c.name} x={10} y={HEAD_H + 14 + i * COL_H} className="erd-col">
                      {c.pk ? 'PK ' : n.fkCols.has(c.name) ? 'FK ' : '   '}{c.name}
                      <tspan className="erd-col-type"> {c.type}{c.notNull ? ' · NN' : ''}</tspan>
                    </text>
                  ))}
                  {n.totalCols > MAX_COLS && (
                    <text x={10} y={HEAD_H + 14 + MAX_COLS * COL_H} className="erd-col-type">
                      +{n.totalCols - MAX_COLS} more columns…
                    </text>
                  )}
                </g>
              ))}
            </g>
          </svg>
        </div>
      )}
      {loading && !erd && <LoadingState skeleton label="Loading schema…" />}
      {erd && erd.tables.length === 0 && <EmptyState compact icon="table" title="No tables yet" hint="Create your first table in the Schema Designer, or import a data file." />}
    </section>
  );
}

// ------------------------------------------------------------ Schema compare
// Direction (backend contract): A = source, B = target. The diff and the
// migration preview describe what B needs to match A. "Added" = in A,
// missing in B (migration creates it); "removed" = in B, not in A (drop
// is a comment only). The SQL is preview-only and never executed here.

function DiffGroup({ title, kind, lines }: { title: string; kind: 'added' | 'removed' | 'changed'; lines: string[] }) {
  if (lines.length === 0) return null;
  const icon: IconName = kind === 'added' ? 'plus' : kind === 'removed' ? 'minus' : 'compare';
  return (
    <div className="diff-group">
      <span className="meta">{title}</span>
      {lines.map((line, i) => (
        <div key={i} className={`diff-item diff-${kind}`}>
          <span aria-hidden="true"><Icon name={icon} size={13} /></span> {line}<span className="sr-only"> ({kind})</span>
        </div>
      ))}
    </div>
  );
}

export function CompareView({
  profiles, session, onError,
}: {
  profiles: Profile[];
  session: SessionInfo | null;
  onError: (msg: string) => void;
}) {
  const [aId, setAId] = useState(0);
  const [bId, setBId] = useState(0);
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<SchemaCompareResult | null>(null);
  const [compared, setCompared] = useState('');
  const [copied, setCopied] = useState(false);
  // Sessions this view opened itself (not the app's main session); closed
  // on unmount so compare never leaks connections.
  const extraSessions = useRef<string[]>([]);

  useEffect(() => () => {
    for (const id of extraSessions.current) void api.Disconnect(id).catch(() => {});
    extraSessions.current = [];
  }, []);

  // Sensible defaults once profiles/session are known.
  useEffect(() => {
    if (aId === 0 && profiles.length > 0) {
      setAId(session?.profileId ?? profiles[0].id);
    }
    if (bId === 0 && profiles.length > 1) {
      const a = session?.profileId ?? profiles[0].id;
      setBId(profiles.find((p) => p.id !== a)?.id ?? profiles[0].id);
    }
  }, [profiles, session, aId, bId]);

  const ensure = async (profileId: number): Promise<string> => {
    if (session?.profileId === profileId) return session.id;
    const sess = await api.ConnectProfile(profileId);
    extraSessions.current.push(sess.id);
    return sess.id;
  };

  const run = async () => {
    if (!aId || !bId) return;
    setBusy(true); setCopied(false);
    try {
      const sa = await ensure(aId);
      const sb = await ensure(bId);
      setResult(await api.CompareSchemas(sa, sb));
      const name = (id: number) => profiles.find((p) => p.id === id)?.name ?? `#${id}`;
      setCompared(`A ${name(aId)} to B ${name(bId)}`);
    } catch (e) {
      onError(errorMessage(e));
    } finally { setBusy(false); }
  };

  const profileSelect = (label: string, value: number, set: (n: number) => void) => (
    <div className="field" style={{ flex: 1, minWidth: 200 }}>
      <label>{label}</label>
      <select value={value} onChange={(e) => set(Number(e.target.value))} aria-label={label}>
        {profiles.map((p) => (
          <option key={p.id} value={p.id}>
            {p.name} ({p.driver}){session?.profileId === p.id ? ' · connected' : ''}{p.sshEnabled ? ' · SSH' : ''}
          </option>
        ))}
      </select>
    </div>
  );

  const fkLine = (fk: { fromColumn: string; toTable: string; toColumn: string; onDelete: string; onUpdate: string }) =>
    `${fk.fromColumn} -> ${fk.toTable}.${fk.toColumn} (on delete ${fk.onDelete}, on update ${fk.onUpdate})`;

  return (
    <section aria-label="Schema compare">
      <div className="toolbar"><span className="name">Schema compare</span>
        <span className="meta">What B needs to match A: added in A, missing in B · removed in B, not in A · changed</span>
      </div>
      <div className="warn-banner" role="note">
        <Icon name="eye" size={15} /> <b>Preview only</b> — the migration SQL below is <b>never auto-applied</b>.
        Review it, then run it yourself in the SQL tab if you decide to.
        Destructive drops are comments only.
      </div>
      {profiles.length === 0 && <p className="hint">Add profiles first — comparing schemas needs two connections.</p>}
      <div className="toolbar" style={{ alignItems: 'flex-end' }}>
        {profileSelect('A — source (desired schema)', aId, setAId)}
        <span aria-hidden="true" style={{ paddingBottom: 10 }}><Icon name="arrow-right" size={15} /></span>
        {profileSelect('B — target (to be changed)', bId, setBId)}
        <button className="btn primary" disabled={busy || !aId || !bId} onClick={() => void run()}>
          {busy ? 'Comparing…' : 'Compare'}
        </button>
      </div>
      {aId !== 0 && aId === bId && (
        <p className="hint">Same profile on both sides — the diff will be empty. Pick a different B to see changes.</p>
      )}
      {result && (
        <>
          <p className="meta" aria-live="polite" style={{ marginBottom: 8 }}>
            {compared}: {result.sourceTables} tables in A · {result.targetTables} in B ·{' '}
            <span className="diff-added-text">{result.tablesAdded.length} added</span> ·{' '}
            <span className="diff-removed-text">{result.tablesRemoved.length} removed</span> ·{' '}
            <span className="diff-changed-text">{result.tablesChanged.length} changed</span>
          </p>
          {result.tablesAdded.length === 0 && result.tablesRemoved.length === 0
            && result.tablesChanged.length === 0 && (
            <p className="hint"><Icon name="check" size={14} className="ok" /> No differences — B already matches A.</p>
          )}
          {result.tablesAdded.map((name) => (
            <div key={`add-${name}`} className="diff-table diff-added">
              <span aria-hidden="true"><Icon name="plus" size={13} /></span> <b>{name}</b>
              <span className="meta"> — in A, missing in B (migration creates it)</span>
            </div>
          ))}
          {result.tablesRemoved.map((name) => (
            <div key={`rm-${name}`} className="diff-table diff-removed">
              <span aria-hidden="true"><Icon name="minus" size={13} /></span> <b>{name}</b>
              <span className="meta"> — in B, not in A (drop is commented out)</span>
            </div>
          ))}
          {result.tablesChanged.map((t) => (
            <details key={t.name} className="diff-table diff-changed" open>
              <summary><span aria-hidden="true">~</span> <b>{t.name}</b><span className="sr-only"> (changed)</span></summary>
              <DiffGroup title="Columns added (in A, missing in B)" kind="added"
                lines={(t.columnsAdded ?? []).map((c) => `${c.name} ${c.type}${c.notNull ? ' NOT NULL' : ''}`)} />
              <DiffGroup title="Columns removed (in B, not in A)" kind="removed"
                lines={(t.columnsRemoved ?? []).map((c) => `${c.name} ${c.type}`)} />
              <DiffGroup title="Columns changed" kind="changed"
                lines={(t.columnsChanged ?? []).map((c) =>
                  `${c.name}: B ${c.targetType}${c.targetNotNull ? ' NOT NULL' : ''} to A ${c.sourceType}${c.sourceNotNull ? ' NOT NULL' : ''}`)} />
              <DiffGroup title="Indexes added" kind="added"
                lines={(t.indexesAdded ?? []).map((i) => `${i.name}${i.unique ? ' (unique)' : ''} (${i.columns.join(', ')})`)} />
              <DiffGroup title="Indexes removed" kind="removed"
                lines={(t.indexesRemoved ?? []).map((i) => `${i.name} (${i.columns.join(', ')})`)} />
              <DiffGroup title="Foreign keys added" kind="added"
                lines={(t.foreignKeysAdded ?? []).map(fkLine)} />
              <DiffGroup title="Foreign keys removed" kind="removed"
                lines={(t.foreignKeysRemoved ?? []).map(fkLine)} />
            </details>
          ))}
          <h4 className="section-h">MIGRATION SQL PREVIEW (B to A)</h4>
          <div className="toolbar" style={{ marginBottom: 6 }}>
            <button className="btn" disabled={!result.migrationSql}
              onClick={() => void copyText(result.migrationSql).then((ok) => setCopied(ok))}>
              {copied ? <><Icon name="check" size={13} /> Copied</> : <><Icon name="copy" size={13} /> Copy SQL</>}
            </button>
            <span className="meta">Preview only — not executed.</span>
          </div>
          <pre className="stmt-sql block codegen" aria-label="Migration SQL preview">
            {result.migrationSql || '-- No migration needed.'}
          </pre>
        </>
      )}
    </section>
  );
}
