// Studio Phases 9+10: Data Engineering pipelines (§4.11) and
// Testing Studio (§4.12). Pipelines: source (connection table or
// CSV/JSON/Parquet/SQL-dump file) -> column mapping -> transforms ->
// validation -> preview (dry run) -> confirm -> batched run with
// pause-between-batches/cancel, history, per-batch errors and
// explicit retry. Testing: suites (schema/constraint/duplicate/
// null/integrity/SQL-assertion/migration), seed profiles with
// preview+confirm insert, run reports with HTML/JSON export.
// Read-only targets are refused by the backend; SQL assertions are
// classifier-gated read-only; migration tests use scratch SQLite.
import { useCallback, useEffect, useRef, useState } from 'react';
import { Icon } from './Icon';
import {
  api, errorMessage,
  type FakePreview, type Pipeline, type PipelinePreview, type PipelineRun,
  type Profile, type SeedProfile, type SessionInfo, type TestCase,
  type TestReport, type TestSuite,
} from '../lib/api';

interface ViewProps {
  profiles: Profile[];
  session: SessionInfo | null;
  onError: (msg: string) => void;
  onNotice: (msg: string) => void;
  onOpenTool?: (tool: string) => void;
}

const blankPipeline = (): Pipeline => ({
  name: '', description: '',
  source: { kind: 'table', table: '' },
  target: { kind: 'table', table: '' },
  mappings: [{ source: '', target: '', transform: '', type: 'text' }],
  validations: [],
  cleaning: { trim: true, collapseSpace: false, dedupe: false, dedupeColumns: [] },
  batchSize: 500, onValidationError: 'skip',
});

const blankSuite = (): TestSuite => ({
  name: '', description: '', tests: [
    { name: 'row count assertion', kind: 'sql', enabled: true, sql: 'SELECT COUNT(*) > 0 FROM users', expect: 'truthy' },
  ], seeds: [],
});

function statusBadge(status: string) {
  return <span className={`badge status-${status}`}>{status}</span>;
}

export function DataEngineeringView({ profiles, session, onError, onNotice, onOpenTool }: ViewProps) {
  const [pipelines, setPipelines] = useState<Pipeline[]>([]);
  const [runs, setRuns] = useState<PipelineRun[]>([]);
  const [draft, setDraft] = useState<Pipeline>(blankPipeline());
  const [preview, setPreview] = useState<PipelinePreview | null>(null);
  const [confirmed, setConfirmed] = useState(false);
  const [busy, setBusy] = useState(false);
  const [running, setRunning] = useState(false);
  const [paused, setPaused] = useState(false);
  const [progress, setProgress] = useState('');
  const [projectDir, setProjectDir] = useState('');
  const [importPath, setImportPath] = useState('');
  const jobRef = useRef('pipeline-ui');

  const refresh = useCallback(async () => {
    try {
      const [list, history] = await Promise.all([api.ListPipelines(), api.ListPipelineRuns(0)]);
      setPipelines(list);
      setRuns(history);
    } catch (err) { onError(errorMessage(err)); }
  }, [onError]);

  useEffect(() => { void refresh(); }, [refresh]);
  useEffect(() => {
    const off = window.runtime?.EventsOn?.('pipeline:progress', (...data: unknown[]) => {
      const e = data[0] as { rows?: number; bytes?: number; done?: boolean } | undefined;
      if (e) setProgress(e.done ? 'Finished' : `Inserted ${e.rows ?? 0} of ${e.bytes ?? 0} rows…`);
    });
    return () => { if (typeof off === 'function') off(); };
  }, []);

  const run = async (fn: () => Promise<void>) => {
    setBusy(true);
    try { await fn(); } catch (err) { onError(errorMessage(err)); }
    finally { setBusy(false); }
  };

  const edit = (p: Pipeline) => {
    setDraft({ ...p, mappings: p.mappings.map(m => ({ ...m })),
      validations: (p.validations ?? []).map(v => ({ ...v })),
      cleaning: { ...p.cleaning } });
    setPreview(null); setConfirmed(false);
  };

  const save = () => run(async () => {
    const saved = await api.SavePipeline(draft);
    setDraft(saved);
    onNotice(`Pipeline "${saved.name}" saved`);
    await refresh();
  });

  const doPreview = () => run(async () => {
    const result = await api.PreviewPipeline(draft, session?.id ?? '', session?.id ?? '');
    setPreview(result);
    setConfirmed(false);
  });

  const doRun = async () => {
    setRunning(true); setPaused(false); setProgress('Starting…');
    try {
      const result = await api.RunPipeline(jobRef.current, draft, session?.id ?? '', session?.id ?? '', confirmed);
      onNotice(`Pipeline "${result.pipeline}" ${result.status}: inserted ${result.inserted}, skipped ${result.skipped}`);
      setPreview(null); setConfirmed(false);
      await refresh();
    } catch (err) { onError(errorMessage(err)); }
    finally { setRunning(false); setProgress(''); }
  };

  const togglePause = async () => {
    try {
      await api.PausePipeline(jobRef.current, !paused);
      setPaused(!paused);
      setProgress(!paused ? 'Paused between batches' : 'Resumed');
    } catch (err) { onError(errorMessage(err)); }
  };

  const retry = (runId: number, batchIndex: number) => run(async () => {
    if (!window.confirm('Retry this failed batch now? Only this batch is re-inserted; nothing is auto-retried.')) return;
    const updated = await api.RetryPipelineBatch(runId, batchIndex, session?.id ?? '', true);
    onNotice(`Retry finished: run is now ${updated.status}, inserted ${updated.inserted} total`);
    await refresh();
  });

  const setMapping = (i: number, patch: Partial<Pipeline['mappings'][number]>) =>
    setDraft(d => ({ ...d, mappings: d.mappings.map((m, j) => j === i ? { ...m, ...patch } : m) }));
  const setValidation = (i: number, patch: Partial<NonNullable<Pipeline['validations']>[number]>) =>
    setDraft(d => ({ ...d, validations: (d.validations ?? []).map((v, j) => j === i ? { ...v, ...patch } : v) }));

  return (
    <section className="tools-view" aria-label="Data Engineering">
      <div className="home-head">
        <div>
          <h2>Data Engineering</h2>
          <p className="hint">Pipelines: source (connection table or CSV / JSON / Parquet / SQL-dump file)
            → column mapping → transforms → validation → preview → target. Writes are batched,
            structured inserts after a confirm preview; read-only targets are refused and failed
            batches are only retried when you ask.{session ? ` Connected: ${session.profileName}${session.readOnly ? ' (read-only)' : ''}.` : ' Connect a connection for table sources/targets.'}</p>
        </div>
        <button className="btn" onClick={() => edit(blankPipeline())}>
          <Icon name="plus" size={15} /> New pipeline
        </button>
      </div>

      <h3 className="tools-group">Saved pipelines</h3>
      {pipelines.length === 0
        ? <p className="hint">No pipelines saved yet. Define one below and save it.</p>
        : <div className="conn-cards">{pipelines.map(p => (
          <article key={p.id} className="conn-card">
            <div className="conn-card-top"><span className="conn-card-name">{p.name}</span>
              <span className="badge">{p.source.kind} → {p.target.kind}</span></div>
            <p className="hint">{p.description || `${p.source.table || p.source.filePath} → ${p.target.table || p.target.filePath}`}</p>
            <p className="hint">{p.mappings.length} mapping(s) · batch {p.batchSize} · on invalid: {p.onValidationError}</p>
            <div className="conn-card-actions">
              <button className="btn" onClick={() => edit(p)}><Icon name="edit" size={14} /> Edit</button>
              <button className="btn danger" disabled={busy} onClick={() => run(async () => {
                if (!window.confirm(`Delete pipeline "${p.name}"? Run history stays.`)) return;
                await api.DeletePipeline(p.id ?? 0); await refresh();
              })}>Delete</button>
            </div>
          </article>))}</div>}

      <h3 className="tools-group">Pipeline editor</h3>
      <div className="card">
        <div className="form-grid">
          <div className="field"><label htmlFor="pipe-name">Name</label>
            <input id="pipe-name" value={draft.name} onChange={e => setDraft({ ...draft, name: e.target.value })} /></div>
          <div className="field"><label htmlFor="pipe-desc">Description</label>
            <input id="pipe-desc" value={draft.description ?? ''} onChange={e => setDraft({ ...draft, description: e.target.value })} /></div>
          <div className="field"><label htmlFor="pipe-batch">Batch size (rows per transaction)</label>
            <input id="pipe-batch" type="number" min={1} value={draft.batchSize}
              onChange={e => setDraft({ ...draft, batchSize: Number(e.target.value) || 500 })} /></div>
          <div className="field"><label htmlFor="pipe-onerror">On validation error</label>
            <select id="pipe-onerror" value={draft.onValidationError}
              onChange={e => setDraft({ ...draft, onValidationError: e.target.value })}>
              <option value="skip">Skip invalid rows (reported)</option>
              <option value="fail">Fail the run, write nothing</option>
            </select></div>
        </div>

        <div className="form-grid">
          <fieldset className="field"><legend>Source</legend>
            <label htmlFor="src-kind">Kind</label>
            <select id="src-kind" value={draft.source.kind}
              onChange={e => setDraft({ ...draft, source: { ...draft.source, kind: e.target.value } })}>
              <option value="table">Connection table</option>
              <option value="file">Data file</option>
            </select>
            {draft.source.kind === 'table'
              ? <><label htmlFor="src-table">Source table (connected session)</label>
                <input id="src-table" value={draft.source.table ?? ''}
                  onChange={e => setDraft({ ...draft, source: { ...draft.source, table: e.target.value } })} /></>
              : <><label htmlFor="src-file">Source file (CSV, JSON, Parquet, SQL dump)</label>
                <input id="src-file" value={draft.source.filePath ?? ''}
                  onChange={e => setDraft({ ...draft, source: { ...draft.source, filePath: e.target.value } })} />
                <button className="btn" type="button" onClick={() => run(async () => {
                  const path = await api.PickPipelineFile();
                  if (path) setDraft(d => ({ ...d, source: { ...d.source, filePath: path } }));
                })}>Choose file…</button></>}
          </fieldset>
          <fieldset className="field"><legend>Target</legend>
            <label htmlFor="tgt-kind">Kind</label>
            <select id="tgt-kind" value={draft.target.kind}
              onChange={e => setDraft({ ...draft, target: { ...draft.target, kind: e.target.value } })}>
              <option value="table">Connection table</option>
              <option value="file">CSV / JSON file</option>
            </select>
            {draft.target.kind === 'table'
              ? <><label htmlFor="tgt-table">Target table (connected session{session?.readOnly ? ', read-only — writes refused' : ''})</label>
                <input id="tgt-table" value={draft.target.table ?? ''}
                  onChange={e => setDraft({ ...draft, target: { ...draft.target, table: e.target.value } })} /></>
              : <><label htmlFor="tgt-file">Target file path (.csv or .json)</label>
                <input id="tgt-file" value={draft.target.filePath ?? ''}
                  onChange={e => setDraft({ ...draft, target: { ...draft.target, filePath: e.target.value } })} /></>}
          </fieldset>
        </div>

        <h4>Column mapping</h4>
        <p className="hint">Transforms use the Data Studio vocabulary, e.g. <code>trim | title</code>,
          <code> null-if-empty</code>, <code>date:iso</code>, <code>round:2</code>.</p>
        {draft.mappings.map((m, i) => (
          <div className="form-grid" key={i}>
            <div className="field"><label htmlFor={`map-src-${i}`}>Source column</label>
              <input id={`map-src-${i}`} value={m.source} onChange={e => setMapping(i, { source: e.target.value })} /></div>
            <div className="field"><label htmlFor={`map-tgt-${i}`}>Target column</label>
              <input id={`map-tgt-${i}`} value={m.target} onChange={e => setMapping(i, { target: e.target.value })} /></div>
            <div className="field"><label htmlFor={`map-transform-${i}`}>Transform chain</label>
              <input id={`map-transform-${i}`} value={m.transform ?? ''} placeholder="trim | upper"
                onChange={e => setMapping(i, { transform: e.target.value })} /></div>
            <div className="field"><label htmlFor={`map-type-${i}`}>Target type</label>
              <select id={`map-type-${i}`} value={m.type || 'text'} onChange={e => setMapping(i, { type: e.target.value })}>
                {['text', 'int', 'real', 'bool', 'date'].map(t => <option key={t} value={t}>{t}</option>)}
              </select></div>
            <div className="field"><label>Remove</label>
              <button className="btn" type="button" disabled={draft.mappings.length === 1}
                onClick={() => setDraft(d => ({ ...d, mappings: d.mappings.filter((_, j) => j !== i) }))}>Remove mapping</button></div>
          </div>))}
        <button className="btn" type="button" onClick={() =>
          setDraft(d => ({ ...d, mappings: [...d.mappings, { source: '', target: '', transform: '', type: 'text' }] }))}>
          <Icon name="plus" size={14} /> Add mapping</button>

        <h4>Validation rules</h4>
        {(draft.validations ?? []).map((v, i) => (
          <div className="form-grid" key={i}>
            <div className="field"><label htmlFor={`val-col-${i}`}>Target column</label>
              <input id={`val-col-${i}`} value={v.column} onChange={e => setValidation(i, { column: e.target.value })} /></div>
            <div className="field"><label htmlFor={`val-kind-${i}`}>Rule</label>
              <select id={`val-kind-${i}`} value={v.kind} onChange={e => setValidation(i, { kind: e.target.value })}>
                {['required', 'unique', 'regex', 'range', 'length', 'enum', 'type'].map(k =>
                  <option key={k} value={k}>{k}</option>)}
              </select></div>
            <div className="field"><label htmlFor={`val-param-${i}`}>Parameter (regex, min..max, list, type)</label>
              <input id={`val-param-${i}`} value={v.param ?? ''} onChange={e => setValidation(i, { param: e.target.value })} /></div>
            <div className="field"><label>Remove</label>
              <button className="btn" type="button" onClick={() =>
                setDraft(d => ({ ...d, validations: (d.validations ?? []).filter((_, j) => j !== i) }))}>Remove rule</button></div>
          </div>))}
        <button className="btn" type="button" onClick={() =>
          setDraft(d => ({ ...d, validations: [...(d.validations ?? []), { column: '', kind: 'required', param: '' }] }))}>
          <Icon name="plus" size={14} /> Add validation rule</button>

        <h4>Data cleaning</h4>
        <div className="form-grid">
          <label className="field"><input type="checkbox" checked={draft.cleaning.trim}
            onChange={e => setDraft({ ...draft, cleaning: { ...draft.cleaning, trim: e.target.checked } })} /> Trim whitespace</label>
          <label className="field"><input type="checkbox" checked={draft.cleaning.collapseSpace}
            onChange={e => setDraft({ ...draft, cleaning: { ...draft.cleaning, collapseSpace: e.target.checked } })} /> Collapse inner whitespace</label>
          <label className="field"><input type="checkbox" checked={draft.cleaning.dedupe}
            onChange={e => setDraft({ ...draft, cleaning: { ...draft.cleaning, dedupe: e.target.checked } })} /> Remove duplicates</label>
          <div className="field"><label htmlFor="clean-fill">Fill NULL / empty with</label>
            <input id="clean-fill" value={draft.cleaning.nullFill ?? ''}
              onChange={e => setDraft({ ...draft, cleaning: { ...draft.cleaning, nullFill: e.target.value } })} /></div>
          <div className="field"><label htmlFor="clean-dedupe-cols">Duplicate key columns (comma list, empty = whole row)</label>
            <input id="clean-dedupe-cols" value={(draft.cleaning.dedupeColumns ?? []).join(', ')}
              onChange={e => setDraft({ ...draft, cleaning: { ...draft.cleaning,
                dedupeColumns: e.target.value.split(',').map(s => s.trim()).filter(Boolean) } })} /></div>
        </div>

        <div className="conn-card-actions">
          <button className="btn" disabled={busy || running} onClick={save}>
            <Icon name="save" size={14} /> Save pipeline</button>
          <button className="btn" disabled={busy || running} onClick={doPreview}>
            <Icon name="eye" size={14} /> Preview (dry run)</button>
        </div>

        <div className="form-grid">
          <div className="field"><label htmlFor="pipe-project">Project folder (export to pipelines/)</label>
            <input id="pipe-project" value={projectDir} onChange={e => setProjectDir(e.target.value)} /></div>
          <div className="field"><label>Export</label>
            <button className="btn" type="button" disabled={!projectDir || busy} onClick={() => run(async () => {
              const path = await api.ExportPipelineToProject(projectDir, draft);
              onNotice(`Pipeline exported to ${path}`);
            })}>Export to project</button></div>
          <div className="field"><label htmlFor="pipe-import">Import pipeline JSON path</label>
            <input id="pipe-import" value={importPath} onChange={e => setImportPath(e.target.value)} /></div>
          <div className="field"><label>Import</label>
            <button className="btn" type="button" disabled={!importPath || busy} onClick={() => run(async () => {
              const imported = await api.ImportPipelineFromProject(importPath);
              edit(imported); await refresh();
              onNotice(`Imported pipeline "${imported.name}"`);
            })}>Import</button></div>
        </div>
      </div>

      {preview && (
        <div className="card" aria-label="Pipeline preview">
          <h3>Preview — nothing written yet</h3>
          <p className="hint">Scanned {preview.scanned} · valid {preview.valid} · invalid {preview.invalid} ·
            duplicates removed {preview.duplicates}{preview.note ? ` · ${preview.note}` : ''}</p>
          <p><code>{preview.insertSql}</code></p>
          {preview.rows.length > 0 && (
            <div className="table-scroll"><table className="mini-table">
              <thead><tr>{preview.targetColumns.map(c => <th key={c}>{c}</th>)}</tr></thead>
              <tbody>{preview.rows.map((row, i) =>
                <tr key={i}>{row.map((cell, j) => <td key={j}>{cell}</td>)}</tr>)}</tbody>
            </table></div>)}
          {preview.typeMapping.length > 0 && (
            <div className="table-scroll"><table className="mini-table">
              <thead><tr><th>Source</th><th>Source type</th><th>Target</th><th>Target type</th><th>Note</th></tr></thead>
              <tbody>{preview.typeMapping.map((t, i) => (
                <tr key={i}><td>{t.sourceColumn}</td><td>{t.sourceType}</td><td>{t.targetColumn}</td>
                  <td>{t.targetType}</td><td>{t.note}</td></tr>))}</tbody>
            </table></div>)}
          {preview.errors.length > 0 && (
            <ul className="bottom-list">{preview.errors.slice(0, 20).map((e, i) =>
              <li key={i} className="bottom-error">Row {e.row}{e.column ? ` · ${e.column}` : ''}: {e.message}</li>)}</ul>)}
          <label className="field"><input type="checkbox" checked={confirmed}
            onChange={e => setConfirmed(e.target.checked)} />
            {' '}I reviewed the preview — run this pipeline and write to the target</label>
          <div className="conn-card-actions">
            <button className="btn primary" disabled={!confirmed || running} onClick={() => void doRun()}>
              <Icon name="play" size={14} /> Run pipeline</button>
            {running && <>
              <button className="btn" onClick={() => void togglePause()}>{paused ? 'Resume' : 'Pause between batches'}</button>
              <button className="btn danger" onClick={() => void api.CancelJob(jobRef.current)}>Cancel</button>
            </>}
          </div>
          {progress && <p className="hint" role="status">{progress}</p>}
        </div>)}

      <h3 className="tools-group">Execution history</h3>
      {runs.length === 0
        ? <p className="hint">No runs yet.</p>
        : runs.map(r => (
          <article key={r.id} className="card">
            <div className="conn-card-top"><span className="conn-card-name">{r.pipeline}</span>{statusBadge(r.status)}</div>
            <p className="hint">{new Date(r.startedAt).toLocaleString()} · scanned {r.scanned} · inserted {r.inserted} ·
              skipped {r.skipped} · duplicates {r.duplicates} · {r.durationMs} ms</p>
            {r.error && <p className="hint bottom-error">{r.error}</p>}
            <ul className="bottom-list">{r.batches.map(b => (
              <li key={b.index}>Batch {b.index + 1}: {b.status} — {b.inserted}/{b.rows} inserted
                {b.error ? ` · ${b.error}` : ''}
                {b.status === 'failed' && r.id != null && (
                  <button className="btn" disabled={busy} style={{ marginLeft: 8 }}
                    onClick={() => retry(r.id ?? 0, b.index)}>Retry failed batch</button>)}
              </li>))}</ul>
          </article>))}

      {onOpenTool && <>
        <h3 className="tools-group">More data tools</h3>
        <div className="conn-cards">
          {([
            ['power', 'compare', 'Data diff & sync', 'Compare tables or query results, sync with preview.'],
            ['power', 'mask', 'Anonymize copy', 'Mask names, emails and phones into a safe copy.'],
            ['crossdb', 'layers', 'Cross-database', 'Join data across two connections or files.'],
            ['files', 'package', 'Data files', 'Parquet, CSV and JSON queried like tables.'],
          ] as const).map(([tool, icon, label, desc]) => (
            <button key={label} type="button" className="tool-card" onClick={() => onOpenTool(tool)}>
              <Icon name={icon} size={20} /><span className="tool-card-name">{label}</span>
              <span className="hint">{desc}</span>
            </button>))}
        </div></>}
      <p className="hint">{profiles.length} saved connection(s). Table sources/targets use the connected session.</p>
    </section>
  );
}

const TEST_KINDS = ['schema', 'constraint', 'duplicates', 'nulls', 'integrity', 'sql', 'migration'];

export function TestingView({ profiles, session, onError, onNotice, onOpenTool }: ViewProps) {
  const [suites, setSuites] = useState<TestSuite[]>([]);
  const [reports, setReports] = useState<TestReport[]>([]);
  const [draft, setDraft] = useState<TestSuite>(blankSuite());
  const [report, setReport] = useState<TestReport | null>(null);
  const [busy, setBusy] = useState(false);
  const [projectDir, setProjectDir] = useState('');
  const [importPath, setImportPath] = useState('');
  const [seedPreview, setSeedPreview] = useState<FakePreview | null>(null);
  const [seedConfirmed, setSeedConfirmed] = useState(false);
  const [activeSeed, setActiveSeed] = useState<SeedProfile | null>(null);

  const refresh = useCallback(async () => {
    try {
      const [list, history] = await Promise.all([api.ListTestSuites(), api.ListTestReports(0)]);
      setSuites(list);
      setReports(history);
    } catch (err) { onError(errorMessage(err)); }
  }, [onError]);

  useEffect(() => { void refresh(); }, [refresh]);

  const run = async (fn: () => Promise<void>) => {
    setBusy(true);
    try { await fn(); } catch (err) { onError(errorMessage(err)); }
    finally { setBusy(false); }
  };

  const edit = (s: TestSuite) => {
    setDraft({ ...s, tests: s.tests.map(t => ({ ...t })), seeds: (s.seeds ?? []).map(x => ({ ...x })) });
    setReport(null);
  };

  const setTest = (i: number, patch: Partial<TestCase>) =>
    setDraft(d => ({ ...d, tests: d.tests.map((t, j) => j === i ? { ...t, ...patch } : t) }));
  const setSeed = (i: number, patch: Partial<SeedProfile>) =>
    setDraft(d => ({ ...d, seeds: (d.seeds ?? []).map((s, j) => j === i ? { ...s, ...patch } : s) }));

  const exportReport = (r: TestReport, format: string) => run(async () => {
    const text = await api.ExportTestReport(r, format);
    const path = await api.SaveTextFile(`test-report-${r.suite}.${format}`, text);
    onNotice(`Report saved to ${path}`);
  });

  return (
    <section className="tools-view" aria-label="Testing Studio">
      <div className="home-head">
        <div>
          <h2>Testing Studio</h2>
          <p className="hint">Test suites run read-only: schema, constraint/FK, duplicate, null and
            integrity checks, custom SQL assertions (single SELECT only — anything else is refused,
            never executed) and migration tests on scratch SQLite. Seed data is deterministic with
            Myanmar names; insert needs preview + confirm. CI: <code>dbes test run --suite tests/suite.json</code>.
            {session ? ` Connected: ${session.profileName}${session.readOnly ? ' (read-only)' : ''}.` : ' Connect a connection to run database tests.'}</p>
        </div>
        <button className="btn" onClick={() => edit(blankSuite())}>
          <Icon name="plus" size={15} /> New suite</button>
      </div>

      <h3 className="tools-group">Saved suites</h3>
      {suites.length === 0
        ? <p className="hint">No suites saved yet. Define one below and save it.</p>
        : <div className="conn-cards">{suites.map(s => (
          <article key={s.id} className="conn-card">
            <div className="conn-card-top"><span className="conn-card-name">{s.name}</span>
              <span className="badge">{s.tests.length} test(s)</span></div>
            <p className="hint">{s.description || s.profile || 'No description'}</p>
            <div className="conn-card-actions">
              <button className="btn" onClick={() => edit(s)}><Icon name="edit" size={14} /> Edit</button>
              <button className="btn danger" disabled={busy} onClick={() => run(async () => {
                if (!window.confirm(`Delete suite "${s.name}"? Reports stay.`)) return;
                await api.DeleteTestSuite(s.id ?? 0); await refresh();
              })}>Delete</button>
            </div>
          </article>))}</div>}

      <h3 className="tools-group">Suite editor</h3>
      <div className="card">
        <div className="form-grid">
          <div className="field"><label htmlFor="suite-name">Name</label>
            <input id="suite-name" value={draft.name} onChange={e => setDraft({ ...draft, name: e.target.value })} /></div>
          <div className="field"><label htmlFor="suite-desc">Description</label>
            <input id="suite-desc" value={draft.description ?? ''}
              onChange={e => setDraft({ ...draft, description: e.target.value })} /></div>
        </div>

        <h4>Tests</h4>
        {draft.tests.map((t, i) => (
          <div className="card" key={i}>
            <div className="form-grid">
              <label className="field"><input type="checkbox" checked={t.enabled}
                onChange={e => setTest(i, { enabled: e.target.checked })} /> Enabled</label>
              <div className="field"><label htmlFor={`test-name-${i}`}>Test name</label>
                <input id={`test-name-${i}`} value={t.name} onChange={e => setTest(i, { name: e.target.value })} /></div>
              <div className="field"><label htmlFor={`test-kind-${i}`}>Kind</label>
                <select id={`test-kind-${i}`} value={t.kind} onChange={e => setTest(i, { kind: e.target.value })}>
                  {TEST_KINDS.map(k => <option key={k} value={k}>{k}</option>)}
                </select></div>
              {t.kind !== 'sql' && t.kind !== 'migration' && <>
                <div className="field"><label htmlFor={`test-table-${i}`}>Table</label>
                  <input id={`test-table-${i}`} value={t.table ?? ''} onChange={e => setTest(i, { table: e.target.value })} /></div>
                <div className="field"><label htmlFor={`test-cols-${i}`}>Columns (comma list; schema may use name:TYPE)</label>
                  <input id={`test-cols-${i}`} value={(t.columns ?? []).join(', ')}
                    onChange={e => setTest(i, { columns: e.target.value.split(',').map(s => s.trim()).filter(Boolean) })} /></div>
              </>}
              {t.kind === 'integrity' && <>
                <div className="field"><label htmlFor={`test-min-${i}`}>Min rows</label>
                  <input id={`test-min-${i}`} type="number" value={t.minRows ?? 0}
                    onChange={e => setTest(i, { minRows: Number(e.target.value) || 0 })} /></div>
                <div className="field"><label htmlFor={`test-max-${i}`}>Max rows (0 = unbounded)</label>
                  <input id={`test-max-${i}`} type="number" value={t.maxRows ?? 0}
                    onChange={e => setTest(i, { maxRows: Number(e.target.value) || 0 })} /></div>
              </>}
              <div className="field"><label>Remove</label>
                <button className="btn" type="button"
                  onClick={() => setDraft(d => ({ ...d, tests: d.tests.filter((_, j) => j !== i) }))}>Remove test</button></div>
            </div>
            {(t.kind === 'sql' || t.kind === 'migration') && (
              <div className="field"><label htmlFor={`test-sql-${i}`}>
                {t.kind === 'sql' ? 'SQL assertion (single read-only SELECT)' : 'Migration up SQL (scratch SQLite only)'}</label>
                <textarea id={`test-sql-${i}`} rows={3} value={t.sql ?? ''}
                  onChange={e => setTest(i, { sql: e.target.value })} /></div>)}
            {t.kind === 'sql' && (
              <div className="field"><label htmlFor={`test-expect-${i}`}>Expect (truthy, no-error, rows=N, rows&gt;=N, scalar=value)</label>
                <input id={`test-expect-${i}`} value={t.expect ?? 'truthy'}
                  onChange={e => setTest(i, { expect: e.target.value })} /></div>)}
            {t.kind === 'migration' && (
              <div className="field"><label htmlFor={`test-down-${i}`}>Migration down SQL</label>
                <textarea id={`test-down-${i}`} rows={2} value={t.downSql ?? ''}
                  onChange={e => setTest(i, { downSql: e.target.value })} /></div>)}
          </div>))}
        <button className="btn" type="button" onClick={() =>
          setDraft(d => ({ ...d, tests: [...d.tests, { name: 'new test', kind: 'schema', enabled: true, table: '', columns: [] }] }))}>
          <Icon name="plus" size={14} /> Add test</button>

        <h4>Seed / test data profiles</h4>
        {(draft.seeds ?? []).map((seed, i) => (
          <div className="form-grid" key={i}>
            <div className="field"><label htmlFor={`seed-name-${i}`}>Profile name</label>
              <input id={`seed-name-${i}`} value={seed.name} onChange={e => setSeed(i, { name: e.target.value })} /></div>
            <div className="field"><label htmlFor={`seed-table-${i}`}>Table</label>
              <input id={`seed-table-${i}`} value={seed.table} onChange={e => setSeed(i, { table: e.target.value })} /></div>
            <div className="field"><label htmlFor={`seed-count-${i}`}>Rows</label>
              <input id={`seed-count-${i}`} type="number" min={1} value={seed.count}
                onChange={e => setSeed(i, { count: Number(e.target.value) || 1 })} /></div>
            <div className="field"><label htmlFor={`seed-seed-${i}`}>Deterministic seed</label>
              <input id={`seed-seed-${i}`} type="number" value={seed.seed}
                onChange={e => setSeed(i, { seed: Number(e.target.value) || 0 })} /></div>
            <div className="field"><label>Preview</label>
              <button className="btn" type="button" disabled={busy || !session} onClick={() => run(async () => {
                setActiveSeed(seed);
                setSeedConfirmed(false);
                setSeedPreview(await api.PreviewSeed(session?.id ?? '', seed));
              })}>Preview seed rows</button></div>
            <div className="field"><label>Remove</label>
              <button className="btn" type="button" onClick={() =>
                setDraft(d => ({ ...d, seeds: (d.seeds ?? []).filter((_, j) => j !== i) }))}>Remove profile</button></div>
          </div>))}
        <button className="btn" type="button" onClick={() =>
          setDraft(d => ({ ...d, seeds: [...(d.seeds ?? []), { name: 'sample data', table: '', count: 20, seed: 42 }] }))}>
          <Icon name="plus" size={14} /> Add seed profile</button>

        {seedPreview && activeSeed && (
          <div className="card" aria-label="Seed preview">
            <h4>Seed preview — {activeSeed.name} into {seedPreview.table} (nothing inserted yet)</h4>
            <div className="table-scroll"><table className="mini-table">
              <thead><tr>{seedPreview.columns.map(c => <th key={c}>{c}</th>)}</tr></thead>
              <tbody>{seedPreview.rows.map((row, i) =>
                <tr key={i}>{row.map((cell, j) => <td key={j}>{cell}</td>)}</tr>)}</tbody>
            </table></div>
            <label className="field"><input type="checkbox" checked={seedConfirmed}
              onChange={e => setSeedConfirmed(e.target.checked)} />
              {' '}Insert {activeSeed.count} deterministic seed row(s) into {activeSeed.table}</label>
            <button className="btn primary" disabled={!seedConfirmed || busy || !session || session.readOnly}
              onClick={() => run(async () => {
                const result = await api.InsertSeed(session?.id ?? '', activeSeed, seedConfirmed);
                onNotice(`Inserted ${result.inserted} seed row(s) into ${activeSeed.table}`);
                setSeedPreview(null); setSeedConfirmed(false);
              })}>Insert seed rows</button>
            {session?.readOnly && <p className="hint">Connected session is read-only — seed insert is refused.</p>}
          </div>)}

        <div className="conn-card-actions">
          <button className="btn" disabled={busy} onClick={() => run(async () => {
            const saved = await api.SaveTestSuite(draft);
            setDraft(saved);
            onNotice(`Suite "${saved.name}" saved`);
            await refresh();
          })}><Icon name="save" size={14} /> Save suite</button>
          <button className="btn primary" disabled={busy} onClick={() => run(async () => {
            const result = await api.RunTestSuite(session?.id ?? '', draft);
            setReport(result);
            onNotice(`Suite "${result.suite}": ${result.passed} passed, ${result.failed} failed, ${result.skipped} skipped, ${result.errors} errors`);
            await refresh();
          })}><Icon name="play" size={14} /> Run suite</button>
        </div>

        <div className="form-grid">
          <div className="field"><label htmlFor="suite-project">Project folder (export to tests/)</label>
            <input id="suite-project" value={projectDir} onChange={e => setProjectDir(e.target.value)} /></div>
          <div className="field"><label>Export</label>
            <button className="btn" type="button" disabled={!projectDir || busy} onClick={() => run(async () => {
              const path = await api.ExportTestSuiteToProject(projectDir, draft);
              onNotice(`Suite exported to ${path} — run it in CI with dbes test run --suite ${path}`);
            })}>Export to project</button></div>
          <div className="field"><label htmlFor="suite-import">Import suite JSON path</label>
            <input id="suite-import" value={importPath} onChange={e => setImportPath(e.target.value)} /></div>
          <div className="field"><label>Import</label>
            <button className="btn" type="button" disabled={!importPath || busy} onClick={() => run(async () => {
              const imported = await api.ImportTestSuiteFromProject(importPath);
              edit(imported); await refresh();
              onNotice(`Imported suite "${imported.name}"`);
            })}>Import</button></div>
        </div>
      </div>

      {report && (
        <div className="card" aria-label="Test report">
          <h3>Report — {report.suite}</h3>
          <p className="hint">Passed {report.passed} · failed {report.failed} · skipped {report.skipped} ·
            errors {report.errors} · {report.durationMs} ms{report.profile ? ` · ${report.profile}` : ''}</p>
          <div className="table-scroll"><table className="mini-table">
            <thead><tr><th>Status</th><th>Test</th><th>Kind</th><th>Detail</th><th>Time</th></tr></thead>
            <tbody>{report.results.map((r, i) => (
              <tr key={i}><td>{statusBadge(r.status)}</td><td>{r.name}</td><td>{r.kind}</td>
                <td>{r.detail}</td><td>{r.durationMs} ms</td></tr>))}</tbody>
          </table></div>
          <div className="conn-card-actions">
            <button className="btn" disabled={busy} onClick={() => exportReport(report, 'html')}>Export HTML report</button>
            <button className="btn" disabled={busy} onClick={() => exportReport(report, 'json')}>Export JSON report</button>
          </div>
        </div>)}

      <h3 className="tools-group">Run history</h3>
      {reports.length === 0
        ? <p className="hint">No suite runs yet.</p>
        : reports.map(r => (
          <article key={r.id} className="card">
            <div className="conn-card-top"><span className="conn-card-name">{r.suite}</span>
              <span className="badge">{r.passed} pass · {r.failed} fail · {r.skipped} skip · {r.errors} error</span></div>
            <p className="hint">{new Date(r.startedAt).toLocaleString()} · {r.durationMs} ms{r.profile ? ` · ${r.profile}` : ''}</p>
            <div className="conn-card-actions">
              <button className="btn" onClick={() => setReport(r)}>View report</button>
              <button className="btn" disabled={busy} onClick={() => exportReport(r, 'html')}>HTML</button>
              <button className="btn" disabled={busy} onClick={() => exportReport(r, 'json')}>JSON</button>
            </div>
          </article>))}

      {onOpenTool && <>
        <h3 className="tools-group">More checks</h3>
        <div className="conn-cards">
          <button type="button" className="tool-card" onClick={() => onOpenTool('quality')}>
            <Icon name="check" size={20} /><span className="tool-card-name">Data quality checks</span>
            <span className="hint">Duplicates, orphan keys, NULLs, bad emails and phones.</span>
          </button>
          <button type="button" className="tool-card" onClick={() => onOpenTool('users')}>
            <Icon name="users" size={20} /><span className="tool-card-name">Users &amp; grants</span>
            <span className="hint">Verify who can do what on this server.</span>
          </button>
        </div></>}
      <p className="hint">{profiles.length} saved connection(s).</p>
    </section>
  );
}
