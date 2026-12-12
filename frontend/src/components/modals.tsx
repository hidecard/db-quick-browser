// Phase 4 modals: export (progress+cancel), backup, code generation,
// column stats popover, settings, shortcuts help.
import { useEffect, useRef, useState } from 'react';
import {
  api, errorMessage, onProgress,
  type BackupResult, type ColumnStats, type ExportRequest, type ExportResult,
  type PageRequest, type ProgressEvent, type Settings,
} from '../lib/api';
import { copyText } from './editing';

export function ModalShell({
  title, onClose, children, footer, danger,
}: {
  title: string;
  onClose: () => void;
  children: React.ReactNode;
  footer?: React.ReactNode;
  danger?: boolean;
}) {
  // Focus trap-ish: focus the first control on open, keep Tab inside the
  // modal, and restore focus to the opener on close. Esc is handled by App.
  const boxRef = useRef<HTMLDivElement | null>(null);
  useEffect(() => {
    const opener = document.activeElement as HTMLElement | null;
    const box = boxRef.current;
    const focusables = () => [...(box?.querySelectorAll<HTMLElement>(
      'button:not(:disabled), input:not(:disabled), select:not(:disabled), textarea:not(:disabled), [tabindex]:not([tabindex="-1"])',
    ) ?? [])].filter((el) => el.offsetParent !== null);
    focusables()[0]?.focus();
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Tab' || !box) return;
      const items = focusables();
      if (items.length === 0) return;
      const first = items[0]; const last = items[items.length - 1];
      if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
      else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
    };
    document.addEventListener('keydown', onKey, true);
    return () => {
      document.removeEventListener('keydown', onKey, true);
      opener?.focus?.();
    };
  }, []);
  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div ref={boxRef} role="dialog" aria-modal="true" aria-label={title}
        className={danger ? 'modal danger' : 'modal'} onClick={(e) => e.stopPropagation()}>
        <div className="drawer-head">
          <span>{title}</span>
          <button className="btn small" onClick={onClose} title="Close (Esc)" aria-label="Close dialog">✕</button>
        </div>
        <div className="modal-body">{children}</div>
        {footer && <div className="drawer-foot">{footer}</div>}
      </div>
    </div>
  );
}

const fmtBytes = (n: number): string =>
  n >= 1_048_576 ? `${(n / 1_048_576).toFixed(1)} MB`
    : n >= 1024 ? `${(n / 1024).toFixed(1)} KB` : `${n} B`;

function ProgressBar({ progress }: { progress: ProgressEvent | null }) {
  // Total is unknown while streaming; show rows/bytes written and an
  // indeterminate bar until done.
  return (
    <div>
      <div className="progress-track">
        <div className={progress?.done ? 'progress-fill done' : 'progress-fill indeterminate'} />
      </div>
      <p className="meta" style={{ marginTop: 6 }}>
        {progress
          ? `${progress.rows.toLocaleString()} rows · ${fmtBytes(progress.bytes)}${progress.done ? ' · done' : ' · writing…'}`
          : 'Starting…'}
      </p>
    </div>
  );
}

// --- Export ---

export interface ExportContext {
  table: string;
  page?: PageRequest; // current grid page request (page/filtered scopes)
  sql?: string; // query scope SQL (from SQL view)
  defaultScope: 'page' | 'filtered' | 'query';
}

export function ExportModal({
  sessionId, ctx, onClose,
}: {
  sessionId: string;
  ctx: ExportContext;
  onClose: () => void;
}) {
  const [format, setFormat] = useState('csv');
  const [scope, setScope] = useState<string>(ctx.defaultScope);
  const [filePath, setFilePath] = useState('');
  const [running, setRunning] = useState(false);
  const [progress, setProgress] = useState<ProgressEvent | null>(null);
  const [result, setResult] = useState<ExportResult | null>(null);
  const [error, setError] = useState('');
  const jobRef = useRef('');

  useEffect(() => onProgress('export:progress', (e) => {
    if (e.jobId === jobRef.current) setProgress(e);
  }), []);

  const start = async () => {
    const jobId = `export-${Date.now()}`;
    jobRef.current = jobId;
    setRunning(true);
    setError('');
    setResult(null);
    setProgress(null);
    const req: ExportRequest = {
      jobId, format, scope,
      table: scope === 'query' ? '' : ctx.table,
      page: scope === 'query' ? undefined : ctx.page,
      sql: scope === 'query' ? ctx.sql ?? '' : '',
      filePath: filePath.trim(),
    };
    try {
      setResult(await api.ExportData(sessionId, req));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setRunning(false);
    }
  };

  return (
    <ModalShell
      title={`Export${ctx.table && scope !== 'query' ? ` — ${ctx.table}` : ' — query result'}`}
      onClose={onClose}
      footer={(
        <>
          {running ? (
            <button className="btn danger" onClick={() => void api.CancelJob(jobRef.current).catch(() => {})}>
              ■ Cancel export
            </button>
          ) : (
            <button className="btn" onClick={onClose}>Close</button>
          )}
          <span className="sp" />
          <button className="btn primary" disabled={running} onClick={() => void start()}>
            {running ? 'Exporting…' : '⬇ Start export'}
          </button>
        </>
      )}
    >
      {error && <div className="error-box">{error}</div>}
      {result && (
        <div className="notice-box">
          ✓ Exported {result.rows.toLocaleString()} rows ({fmtBytes(result.bytes)}, {result.format}) to <code>{result.filePath}</code>
        </div>
      )}
      <div className="form-grid">
        <div className="field">
          <label>Format</label>
          <select value={format} disabled={running} onChange={(e) => setFormat(e.target.value)}>
            <option value="csv">CSV</option>
            <option value="xlsx">Excel (.xlsx)</option>
            <option value="json">JSON (array)</option>
            <option value="ndjson">JSON Lines (.ndjson)</option>
            <option value="sql">SQL INSERT</option>
          </select>
        </div>
        <div className="field">
          <label>Scope</label>
          <select value={scope} disabled={running} onChange={(e) => setScope(e.target.value)}>
            <option value="page" disabled={!ctx.page}>Current page</option>
            <option value="filtered" disabled={!ctx.page}>Filtered (all matching rows)</option>
            <option value="query" disabled={!ctx.sql}>Query result</option>
          </select>
        </div>
      </div>
      {scope === 'query' && ctx.sql && <pre className="stmt-sql block">{ctx.sql}</pre>}
      <div className="field">
        <label>File path (blank = backend save dialog / default location)</label>
        <input value={filePath} disabled={running} placeholder={`~/Downloads/export.${format}`} spellCheck={false}
          onChange={(e) => setFilePath(e.target.value)} />
      </div>
      <p className="hint">Streaming export — rows are written by the backend, not loaded into the UI. CSV cells starting with = + - @ are escaped.</p>
      {(running || progress) && <ProgressBar progress={progress} />}
    </ModalShell>
  );
}

// --- Backup ---

export function BackupModal({
  sessionId, profileName, onClose,
}: {
  sessionId: string;
  profileName: string;
  onClose: () => void;
}) {
  const [phase, setPhase] = useState<'confirm' | 'running' | 'done'>('confirm');
  const [progress, setProgress] = useState<ProgressEvent | null>(null);
  const [result, setResult] = useState<BackupResult | null>(null);
  const [error, setError] = useState('');
  const jobRef = useRef('');

  useEffect(() => onProgress('backup:progress', (e) => {
    if (e.jobId === jobRef.current) setProgress(e);
  }), []);

  const start = async () => {
    const jobId = `backup-${Date.now()}`;
    jobRef.current = jobId;
    setPhase('running');
    setError('');
    try {
      setResult(await api.BackupDatabase(sessionId, jobId));
      setPhase('done');
    } catch (e) {
      setError(errorMessage(e));
      setPhase('confirm');
    }
  };

  return (
    <ModalShell
      title={`Backup — ${profileName}`}
      onClose={onClose}
      footer={(
        <>
          {phase === 'running' ? (
            <button className="btn danger" onClick={() => void api.CancelJob(jobRef.current).catch(() => {})}>
              ■ Cancel backup
            </button>
          ) : (
            <button className="btn" onClick={onClose}>Close</button>
          )}
          <span className="sp" />
          {phase !== 'done' && (
            <button className="btn primary" disabled={phase === 'running'} onClick={() => void start()}>
              {phase === 'running' ? 'Backing up…' : '💾 Start backup'}
            </button>
          )}
        </>
      )}
    >
      {error && <div className="error-box">{error}</div>}
      {result && phase === 'done' && (
        <div className="notice-box">
          ✓ Backup complete: {result.tables} tables · {result.rows.toLocaleString()} rows · {fmtBytes(result.bytes)}<br />
          <code>{result.filePath}</code>
        </div>
      )}
      <div className="warn-banner">
        Restore is available from the toolbar / command palette. It always
        previews the dump first and requires typing the profile name, so a
        backup can never overwrite a database by accident.
      </div>
      <p className="hint">
        SQLite uses a consistent VACUUM INTO copy; MySQL/PostgreSQL stream a
        schema + data SQL dump (CREATE TABLE + INSERT batches) from the backend.
      </p>
      {(phase === 'running' || progress) && <ProgressBar progress={progress} />}
    </ModalShell>
  );
}

// --- Code generation ---

const CODEGEN_TARGETS = [
  { id: 'laravel', label: 'Laravel Model' },
  { id: 'go', label: 'Go struct' },
  { id: 'typescript', label: 'TypeScript' },
];

export function CodegenModal({
  sessionId, table, onClose,
}: {
  sessionId: string;
  table: string;
  onClose: () => void;
}) {
  const [target, setTarget] = useState('laravel');
  const [code, setCode] = useState('');
  const [error, setError] = useState('');
  const [copied, setCopied] = useState(false);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    let alive = true;
    setLoading(true);
    setError('');
    void api.GenerateCode(sessionId, table, target)
      .then((c) => { if (alive) setCode(c); })
      .catch((e) => { if (alive) setError(errorMessage(e)); })
      .finally(() => { if (alive) setLoading(false); });
    return () => { alive = false; };
  }, [sessionId, table, target]);

  return (
    <ModalShell
      title={`Generate code — ${table}`}
      onClose={onClose}
      footer={(
        <>
          <button className="btn" onClick={onClose}>Close</button>
          <span className="sp" />
          <button
            className="btn primary" disabled={!code}
            onClick={() => void copyText(code).then((ok) => {
              setCopied(ok);
              window.setTimeout(() => setCopied(false), 1600);
            })}
          >
            {copied ? 'Copied ✓' : 'Copy code'}
          </button>
        </>
      )}
    >
      <div className="toolbar" style={{ marginBottom: 10 }}>
        {CODEGEN_TARGETS.map((t) => (
          <button key={t.id} className={target === t.id ? 'btn small primary' : 'btn small'}
            onClick={() => setTarget(t.id)}>
            {t.label}
          </button>
        ))}
      </div>
      {error && <div className="error-box">{error}</div>}
      {loading ? <p className="hint">Generating…</p> : <pre className="stmt-sql block codegen">{code}</pre>}
    </ModalShell>
  );
}

// --- Column stats popover ---

export function ColumnStatsPopover({
  sessionId, table, column, onClose,
}: {
  sessionId: string;
  table: string;
  column: string;
  onClose: () => void;
}) {
  const [stats, setStats] = useState<ColumnStats | null>(null);
  const [error, setError] = useState('');

  useEffect(() => {
    let alive = true;
    void api.ColumnStats(sessionId, table, column)
      .then((s) => { if (alive) setStats(s); })
      .catch((e) => { if (alive) setError(errorMessage(e)); });
    return () => { alive = false; };
  }, [sessionId, table, column]);

  return (
    <ModalShell title={`Column stats — ${table}.${column}`} onClose={onClose}
      footer={<><span className="sp" /><button className="btn primary" onClick={onClose}>Close</button></>}>
      {error && <div className="error-box">{error}</div>}
      {!stats && !error && <p className="hint">Computing stats (on-demand query)…</p>}
      {stats && (
        <>
          {stats.cached && <span className="badge">cached</span>}
          <table className="stats-table">
            <tbody>
              <tr><td>Total rows</td><td>{stats.totalRows.toLocaleString()}</td></tr>
              <tr><td>NULL</td><td>{stats.nullCount.toLocaleString()} ({stats.nullPercent}%)</td></tr>
              <tr><td>Distinct</td><td>{stats.distinctCount.toLocaleString()}</td></tr>
              <tr><td>Min</td><td>{stats.min || '—'}</td></tr>
              <tr><td>Max</td><td>{stats.max || '—'}</td></tr>
              <tr><td>Longest text</td><td>{stats.maxLength.toLocaleString()} chars</td></tr>
            </tbody>
          </table>
          {stats.fullScanHint && <div className="warn-banner" style={{ marginTop: 10 }}>⚠ Large table — computing these stats scanned the whole table and may be slow on bigger data.</div>}
        </>
      )}
    </ModalShell>
  );
}

// --- Settings ---

export function SettingsModal({
  settings, isProd, onSave, onClose, aiSection, updateSection,
}: {
  settings: Settings;
  isProd: boolean;
  onSave(s: Settings): void;
  onClose(): void;
  /** Phase 6 AI settings (own Save button; injected to avoid import cycle). */
  aiSection?: React.ReactNode;
  /** Phase 7 About/update check (injected to avoid import cycle). */
  updateSection?: React.ReactNode;
}) {
  const [draft, setDraft] = useState<Settings>({ ...settings });
  const [query, setQuery] = useState('');
  const q = query.trim().toLowerCase();
  const show = (label: string) => !q || label.toLowerCase().includes(q);
  const set = (patch: Partial<Settings>) => setDraft((d) => ({ ...d, ...patch }));
  const num = (v: string, fallback: number) => {
    const n = Number(v);
    return Number.isFinite(n) && n > 0 ? n : fallback;
  };

  return (
    <ModalShell
      title="Settings"
      onClose={onClose}
      footer={(
        <>
          <button className="btn" onClick={onClose}>Cancel</button>
          <span className="sp" />
          <button className="btn primary" onClick={() => { onSave(isProd ? { ...draft, confirmBeforeDelete: true } : draft); onClose(); }}>Save settings</button>
        </>
      )}
    >
      <input className="search settings-search" placeholder="🔍 Search settings…"
        aria-label="Search settings" value={query}
        onChange={(e) => setQuery(e.target.value)} />
      {show('appearance theme grid font') && <h4 className="settings-section-h">Appearance</h4>}
      <div className="form-grid">
        {show('theme appearance dark light') && (
        <div className="field">
          <label>Theme</label>
          <select value={draft.theme} onChange={(e) => set({ theme: e.target.value })}>
            <option value="system">System</option>
            <option value="dark">Dark</option>
            <option value="light">Light</option>
            <option value="dracula">Dracula</option>
            <option value="nord">Nord</option>
            <option value="solarized-dark">Solarized Dark</option>
            <option value="solarized-light">Solarized Light</option>
          </select>
        </div>
        )}
        {show('default page size rows grid') && (
        <div className="field">
          <label>Default page size</label>
          <select value={draft.defaultPageSize} onChange={(e) => set({ defaultPageSize: Number(e.target.value) })}>
            <option value={100}>100 / page</option>
            <option value={500}>500 / page</option>
            <option value={1000}>1000 / page</option>
          </select>
        </div>
        )}
        {show('query timeout seconds') && (
        <div className="field">
          <label>Query timeout (seconds)</label>
          <input type="number" min={1} value={draft.queryTimeoutSec}
            onChange={(e) => set({ queryTimeoutSec: num(e.target.value, draft.queryTimeoutSec) })} />
        </div>
        )}
        {show('result cap rows limit') && (
        <div className="field">
          <label>Result cap (rows)</label>
          <input type="number" min={100} step={100} value={draft.resultCap}
            onChange={(e) => set({ resultCap: num(e.target.value, draft.resultCap) })} />
        </div>
        )}
        {show('grid font size appearance') && (
        <div className="field">
          <label>Grid font size (px)</label>
          <input type="number" min={10} max={24} step={1} value={draft.gridFontSize}
            onChange={(e) => set({ gridFontSize: num(e.target.value, draft.gridFontSize) })} />
        </div>
        )}
      </div>
      {show('query editor safety delete confirm') && <h4 className="settings-section-h">Query &amp; safety</h4>}
      {show('confirm before delete safety') && (
      <label className="switch">
        <input
          type="checkbox"
          checked={isProd ? true : draft.confirmBeforeDelete}
          disabled={isProd}
          onChange={(e) => set({ confirmBeforeDelete: e.target.checked })}
        />
        Confirm before delete (SQL preview)
        <span className="meta">
          {isProd
            ? 'Production profile — cannot be turned off'
            : 'OFF skips the preview modal for grid deletes on non-prod profiles'}
        </span>
      </label>
      )}
      {show('updates check automatically about') && <h4 className="settings-section-h">Updates</h4>}
      {show('check for updates automatically') && (
      <label className="switch">
        <input type="checkbox" checked={draft.checkForUpdates ?? true}
          onChange={(e) => set({ checkForUpdates: e.target.checked })} />
        Check for updates automatically (at most once a day)
        <span className="meta">Asks GitHub for the latest release; never downloads or installs automatically</span>
      </label>
      )}
      {show('editor vim keybindings') && <h4 className="settings-section-h">Editor</h4>}
      {show('vim keybindings editor') && (
      <label className="switch">
        <input type="checkbox" checked={draft.vimMode ?? false}
          onChange={(e) => set({ vimMode: e.target.checked })} />
        Vim keybindings in SQL editor
        <span className="meta">Normal/insert/visual modes via CodeMirror Vim; Ctrl+Enter still runs</span>
      </label>
      )}
      {q && !['theme','page','timeout','cap','font','delete','update','vim','appearance','query','editor','safety']
        .some((k) => k.includes(q) || q.includes(k)) && (
        <p className="hint">No settings match “{query}” — try “theme”, “timeout” or “vim”.</p>
      )}
      <p className="hint">
        History and saved queries are stored locally only (app.db on this machine).
        Avoid pasting secrets into SQL — history keeps what you ran.
      </p>
      {aiSection}
      {updateSection}
    </ModalShell>
  );
}

// --- Shortcuts help ---

const SHORTCUTS: [string, string][] = [
  ['Ctrl+K', 'Command palette (tables, columns, saved queries, actions)'],
  ['Ctrl+Shift+F', 'Global search — find a value in every table (Explore)'],
  ['Ctrl+T', 'New query tab'],
  ['Ctrl+W', 'Close current query tab (browser may intercept outside Wails)'],
  ['Ctrl+Enter', 'Run statement under cursor (or selection)'],
  ['Ctrl+S', 'Save current query'],
  ['Ctrl+Z', 'Undo pending grid change (not yet applied)'],
  ['F5', 'Refresh schema (table list)'],
  ['Esc', 'Close top modal / drawer / palette'],
  ['?', 'This shortcuts help'],
  ['← ↑ ↓ →', 'Move between grid cells (when a cell is focused)'],
  ['Enter', 'Edit focused grid cell (or view row when read-only)'],
  ['i / Esc (Vim mode)', 'Insert / normal mode in SQL editor (Settings → Vim keybindings)'],
];

export function ShortcutsModal({ onClose }: { onClose: () => void }) {
  return (
    <ModalShell title="Keyboard shortcuts" onClose={onClose}
      footer={<><span className="sp" /><button className="btn primary" onClick={onClose}>Close</button></>}>
      <table className="stats-table">
        <tbody>
          {SHORTCUTS.map(([key, desc]) => (
            <tr key={key}><td><kbd className="kbd-key">{key}</kbd></td><td>{desc}</td></tr>
          ))}
        </tbody>
      </table>
      <p className="hint" style={{ marginTop: 10 }}>
        Note: in a plain browser Ctrl+T / Ctrl+W / F5 may be handled by the
        browser itself; inside the Wails desktop window they reach the app.
      </p>
    </ModalShell>
  );
}
