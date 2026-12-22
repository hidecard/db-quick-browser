// Phase 7 UI: table designer/DDL editor, restore wizard, index
// advisor and update-check surfaces. Every mutation goes through
// backend-generated SQL preview + confirm; the UI never sends raw DDL.
import { useEffect, useRef, useState } from 'react';
import { Icon } from './Icon';
import {
  api, errorMessage, onProgress, DESIGNER_TYPES, emptyDesignerColumn,
  type DDLPreview, type DDLRequest, type DesignerColumn, type IndexAnalysis,
  type IndexSuggestion, type ProgressEvent, type RestorePreview,
  type RestoreResult, type TableDetail, type TableInfo, type UpdateInfo,
} from '../lib/api';
import { ModalShell } from './modals';
import { copyText } from './editing';

const FK_ACTIONS = ['', 'NO ACTION', 'RESTRICT', 'CASCADE', 'SET NULL', 'SET DEFAULT'];

function ColumnEditor({
  column, driver, tables, onChange, onRemove,
}: {
  column: DesignerColumn;
  driver: string;
  tables: TableInfo[];
  onChange(c: DesignerColumn): void;
  onRemove?: () => void;
}) {
  const set = (patch: Partial<DesignerColumn>) => onChange({ ...column, ...patch });
  const types = DESIGNER_TYPES[driver] ?? DESIGNER_TYPES.sqlite;
  return (
    <div className="designer-col">
      <div className="form-grid designer-grid">
        <div className="field">
          <label htmlFor="fld-phase7-1">Column name</label>
          <input id="fld-phase7-1" value={column.name} placeholder="email" spellCheck={false}
            onChange={(e) => set({ name: e.target.value })} />
        </div>
        <div className="field">
          <label htmlFor="fld-phase7-2">Type</label>
          <select id="fld-phase7-2" value={types.includes(column.type) ? column.type : types[0]}
            onChange={(e) => set({ type: e.target.value })}>
            {types.map((t) => <option key={t} value={t}>{t}</option>)}
          </select>
        </div>
        <div className="field">
          <label htmlFor="fld-phase7-3">Length</label>
          <input id="fld-phase7-3" type="number" min={0} value={column.length || ''}
            placeholder="255" onChange={(e) => set({ length: Number(e.target.value) || 0 })} />
        </div>
        <div className="field">
          <label>Precision / scale</label>
          <div className="inline-fields">
            <input type="number" min={0} value={column.precision || ''} placeholder="12"
              aria-label="Precision" onChange={(e) => set({ precision: Number(e.target.value) || 0 })} />
            <input type="number" min={0} value={column.scale || ''} placeholder="2"
              aria-label="Scale" onChange={(e) => set({ scale: Number(e.target.value) || 0 })} />
          </div>
        </div>
        <div className="field">
          <label htmlFor="fld-phase7-4">Default (literal)</label>
          <input id="fld-phase7-4" value={column.hasDefault ? column.defaultValue : ''}
            placeholder="blank = no default" spellCheck={false}
            onChange={(e) => set({ defaultValue: e.target.value, hasDefault: e.target.value !== '' })} />
        </div>
        <div className="field">
          <label htmlFor="fld-phase7-5">References table</label>
          <select id="fld-phase7-5" value={column.refTable} onChange={(e) => set({ refTable: e.target.value })}>
            <option value="">— no foreign key —</option>
            {tables.filter((t) => t.type !== 'view').map((t) => (
              <option key={t.name} value={t.name}>{t.name}</option>
            ))}
          </select>
        </div>
        {column.refTable && (
          <>
            <div className="field">
              <label htmlFor="fld-phase7-6">References column</label>
              <input id="fld-phase7-6" value={column.refColumn} placeholder="id" spellCheck={false}
                onChange={(e) => set({ refColumn: e.target.value })} />
            </div>
            <div className="field">
              <label htmlFor="fld-phase7-7">On delete</label>
              <select id="fld-phase7-7" value={column.onDelete} onChange={(e) => set({ onDelete: e.target.value })}>
                {FK_ACTIONS.map((a) => <option key={a} value={a}>{a || 'Default'}</option>)}
              </select>
            </div>
            <div className="field">
              <label htmlFor="fld-phase7-8">On update</label>
              <select id="fld-phase7-8" value={column.onUpdate} onChange={(e) => set({ onUpdate: e.target.value })}>
                {FK_ACTIONS.map((a) => <option key={a} value={a}>{a || 'Default'}</option>)}
              </select>
            </div>
          </>
        )}
      </div>
      <div className="toolbar designer-checks">
        <label className="switch"><input type="checkbox" checked={column.nullable}
          onChange={(e) => set({ nullable: e.target.checked })} /> Nullable</label>
        <label className="switch"><input type="checkbox" checked={column.primaryKey}
          onChange={(e) => set({ primaryKey: e.target.checked, nullable: e.target.checked ? false : column.nullable })} /> Primary key</label>
        <label className="switch"><input type="checkbox" checked={column.autoIncrement}
          onChange={(e) => set({ autoIncrement: e.target.checked, primaryKey: e.target.checked ? true : column.primaryKey })} /> Auto-increment</label>
        <label className="switch"><input type="checkbox" checked={column.unique}
          onChange={(e) => set({ unique: e.target.checked })} /> Unique</label>
        <span className="sp" />
        {onRemove && <button className="btn small danger" onClick={onRemove}>Remove column</button>}
      </div>
    </div>
  );
}

export function DesignerModal({
  sessionId, driver, tables, detail, readOnly, onClose, onApplied,
}: {
  sessionId: string;
  driver: string;
  tables: TableInfo[];
  detail: TableDetail | null;
  readOnly: boolean;
  onClose(): void;
  onApplied(table: string): void;
}) {
  const [action, setAction] = useState(detail ? 'add_column' : 'create_table');
  const [table, setTable] = useState(detail?.table.name ?? '');
  const [newName, setNewName] = useState('');
  const [columns, setColumns] = useState<DesignerColumn[]>([
    { ...emptyDesignerColumn(), name: 'id', type: driver === 'sqlite' ? 'INTEGER' : 'BIGINT', nullable: false, primaryKey: true, autoIncrement: true },
    { ...emptyDesignerColumn(), name: 'name', type: 'TEXT', nullable: false },
  ]);
  const [column, setColumn] = useState<DesignerColumn>(emptyDesignerColumn());
  const [existingColumn, setExistingColumn] = useState(detail?.columns[0]?.name ?? '');
  const [indexName, setIndexName] = useState('');
  const [indexColumns, setIndexColumns] = useState<string[]>([]);
  const [unique, setUnique] = useState(false);
  const [fk, setFk] = useState({ name: '', column: '', refTable: '', refColumn: 'id', onDelete: '', onUpdate: '' });
  const [preview, setPreview] = useState<DDLPreview | null>(null);
  const [confirmText, setConfirmText] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [done, setDone] = useState('');

  const invalidate = () => { setPreview(null); setConfirmText(''); setDone(''); };
  const buildRequest = (): DDLRequest => ({
    action, table: table.trim(), newName: newName.trim(), columns,
    column: action === 'drop_column' || action === 'rename_column'
      ? { ...emptyDesignerColumn(), name: existingColumn }
      : column,
    indexName: indexName.trim(), indexColumns, unique,
    foreignKey: fk, confirmText,
  });

  const doPreview = async () => {
    setBusy(true); setError('');
    try {
      setPreview(await api.PreviewDDL(sessionId, buildRequest()));
    } catch (e) { setError(errorMessage(e)); } finally { setBusy(false); }
  };
  const doApply = async () => {
    setBusy(true); setError('');
    try {
      const result = await api.ApplyDDL(sessionId, buildRequest());
      setDone(`Applied ${result.statements} statement(s) to ${result.table} in ${result.durationMs} ms`);
      onApplied(result.table);
    } catch (e) { setError(errorMessage(e)); } finally { setBusy(false); }
  };

  const detailColumns = detail && detail.table.name === table ? detail.columns : [];
  const canPreview = Boolean(table.trim()) && !busy && (
    action === 'create_table' ? columns.length > 0 && columns.every((c) => c.name.trim())
    : action === 'add_column' ? Boolean(column.name.trim())
    : action === 'drop_column' ? Boolean(existingColumn)
    : action === 'rename_column' ? Boolean(existingColumn && newName.trim())
    : action === 'rename_table' ? Boolean(newName.trim())
    : action === 'add_index' ? indexColumns.length > 0
    : action === 'drop_index' ? Boolean(indexName.trim())
    : action === 'add_foreign_key' ? Boolean(fk.column.trim() && fk.refTable.trim() && fk.refColumn.trim())
    : true);
  return (
    <ModalShell title="Table designer" onClose={onClose} danger={Boolean(preview?.destructive)}
      footer={(
        <>
          <button className="btn" onClick={onClose}>{done ? 'Done' : 'Close'}</button>
          <span className="sp" />
          <button className="btn" disabled={!canPreview}
            title={canPreview ? 'Preview generated SQL' : 'Fill in the required fields first'}
            onClick={() => void doPreview()}>
            {busy ? 'Working…' : 'Preview SQL'}
          </button>
          <button className="btn primary" disabled={busy || readOnly || !preview || Boolean(done) ||
            (Boolean(preview?.confirmText) && confirmText !== preview?.confirmText)}
            title={readOnly ? 'Read-only connection' : !preview ? 'Preview the SQL first' : 'Apply'}
            onClick={() => void doApply()}>
            Apply change
          </button>
        </>
      )}>
      {readOnly && <div className="warn-banner"><Icon name="lock" size={14} /> Read-only connection — you can preview DDL, but applying is disabled.</div>}
      {error && <div className="error-box" role="alert">{error}</div>}
      {done && <div className="notice-box">{done}</div>}
      <div className="form-grid">
        <div className="field">
          <label htmlFor="fld-phase7-9">Operation</label>
          <select id="fld-phase7-9" value={action} onChange={(e) => { setAction(e.target.value); invalidate(); }}>
            <option value="create_table">Create table</option>
            <option value="add_column">Add column</option>
            <option value="drop_column">Drop column</option>
            <option value="rename_column">Rename column</option>
            <option value="rename_table">Rename table</option>
            <option value="add_index">Add index</option>
            <option value="drop_index">Drop index</option>
            <option value="add_foreign_key">Add foreign key</option>
          </select>
        </div>
        <div className="field">
          <label>{action === 'create_table' ? 'New table name' : 'Table'}</label>
          {action === 'create_table' ? (
            <input value={table} placeholder="orders" spellCheck={false}
              onChange={(e) => { setTable(e.target.value); invalidate(); }} />
          ) : (
            <select value={table} onChange={(e) => { setTable(e.target.value); invalidate(); }}>
              <option value="">— pick a table —</option>
              {tables.filter((t) => t.type !== 'view').map((t) => (
                <option key={t.name} value={t.name}>{t.name}</option>
              ))}
            </select>
          )}
        </div>
      </div>

      {action === 'create_table' && (
        <>
          <h4 className="section-h">COLUMNS</h4>
          {columns.map((col, i) => (
            <ColumnEditor key={i} column={col} driver={driver} tables={tables}
              onChange={(next) => { setColumns((cur) => cur.map((c, j) => (j === i ? next : c))); invalidate(); }}
              onRemove={columns.length > 1 ? () => { setColumns((cur) => cur.filter((_, j) => j !== i)); invalidate(); } : undefined} />
          ))}
          <button className="btn" onClick={() => { setColumns((cur) => [...cur, emptyDesignerColumn()]); invalidate(); }}>
            <Icon name="plus" size={14} /> Add column
          </button>
        </>
      )}
      {action === 'add_column' && (
        <ColumnEditor column={column} driver={driver} tables={tables}
          onChange={(next) => { setColumn(next); invalidate(); }} />
      )}
      {(action === 'drop_column' || action === 'rename_column') && (
        <div className="form-grid">
          <div className="field">
            <label>Column</label>
            {detailColumns.length > 0 ? (
              <select value={existingColumn} onChange={(e) => { setExistingColumn(e.target.value); invalidate(); }}>
                {detailColumns.map((c) => <option key={c.name} value={c.name}>{c.name} ({c.type})</option>)}
              </select>
            ) : (
              <input value={existingColumn} spellCheck={false}
                onChange={(e) => { setExistingColumn(e.target.value); invalidate(); }} />
            )}
          </div>
          {action === 'rename_column' && (
            <div className="field">
              <label htmlFor="fld-phase7-10">New column name</label>
              <input id="fld-phase7-10" value={newName} spellCheck={false}
                onChange={(e) => { setNewName(e.target.value); invalidate(); }} />
            </div>
          )}
        </div>
      )}
      {action === 'rename_table' && (
        <div className="field">
          <label htmlFor="fld-phase7-11">New table name</label>
          <input id="fld-phase7-11" value={newName} spellCheck={false}
            onChange={(e) => { setNewName(e.target.value); invalidate(); }} />
        </div>
      )}
      {action === 'add_index' && (
        <>
          <div className="field">
            <label>Index columns</label>
            <div className="toolbar">
              {(detailColumns.length > 0 ? detailColumns.map((c) => c.name) : indexColumns).map((name) => (
                <label key={name} className="switch">
                  <input type="checkbox" checked={indexColumns.includes(name)}
                    onChange={(e) => {
                      setIndexColumns((cur) => e.target.checked ? [...cur, name] : cur.filter((c) => c !== name));
                      invalidate();
                    }} /> {name}
                </label>
              ))}
              {detailColumns.length === 0 && <span className="hint">Open the table first to pick columns, or type them below.</span>}
            </div>
            <input value={indexColumns.join(', ')} placeholder="city, status" spellCheck={false}
              aria-label="Index columns comma separated"
              onChange={(e) => { setIndexColumns(e.target.value.split(',').map((x) => x.trim()).filter(Boolean)); invalidate(); }} />
          </div>
          <div className="form-grid">
            <div className="field">
              <label htmlFor="fld-phase7-12">Index name (blank = auto)</label>
              <input id="fld-phase7-12" value={indexName} spellCheck={false}
                onChange={(e) => { setIndexName(e.target.value); invalidate(); }} />
            </div>
            <label className="switch" style={{ alignSelf: 'end' }}>
              <input type="checkbox" checked={unique}
                onChange={(e) => { setUnique(e.target.checked); invalidate(); }} /> Unique index
            </label>
          </div>
        </>
      )}
      {action === 'drop_index' && (
        <div className="field">
          <label>Index</label>
          {detail && detail.table.name === table && detail.indexes.length > 0 ? (
            <select value={indexName} onChange={(e) => { setIndexName(e.target.value); invalidate(); }}>
              <option value="">— pick an index —</option>
              {detail.indexes.map((ix) => (
                <option key={ix.name} value={ix.name}>{ix.name} ({ix.columns.join(', ')}){ix.unique ? ' unique' : ''}</option>
              ))}
            </select>
          ) : (
            <input value={indexName} spellCheck={false} placeholder="idx_users_city"
              onChange={(e) => { setIndexName(e.target.value); invalidate(); }} />
          )}
        </div>
      )}
      {action === 'add_foreign_key' && (
        <div className="form-grid">
          <div className="field"><label htmlFor="fld-phase7-13">Column</label>
            <input id="fld-phase7-13" value={fk.column} spellCheck={false} placeholder="user_id"
              onChange={(e) => { setFk({ ...fk, column: e.target.value }); invalidate(); }} /></div>
          <div className="field"><label htmlFor="fld-phase7-14">References table</label>
            <select id="fld-phase7-14" value={fk.refTable} onChange={(e) => { setFk({ ...fk, refTable: e.target.value }); invalidate(); }}>
              <option value="">— pick —</option>
              {tables.filter((t) => t.type !== 'view').map((t) => <option key={t.name} value={t.name}>{t.name}</option>)}
            </select></div>
          <div className="field"><label htmlFor="fld-phase7-15">References column</label>
            <input id="fld-phase7-15" value={fk.refColumn} spellCheck={false}
              onChange={(e) => { setFk({ ...fk, refColumn: e.target.value }); invalidate(); }} /></div>
          <div className="field"><label htmlFor="fld-phase7-16">Constraint name (blank = auto)</label>
            <input id="fld-phase7-16" value={fk.name} spellCheck={false}
              onChange={(e) => { setFk({ ...fk, name: e.target.value }); invalidate(); }} /></div>
          <div className="field"><label htmlFor="fld-phase7-17">On delete</label>
            <select id="fld-phase7-17" value={fk.onDelete} onChange={(e) => { setFk({ ...fk, onDelete: e.target.value }); invalidate(); }}>
              {FK_ACTIONS.map((a) => <option key={a} value={a}>{a || 'Default'}</option>)}
            </select></div>
          <div className="field"><label htmlFor="fld-phase7-18">On update</label>
            <select id="fld-phase7-18" value={fk.onUpdate} onChange={(e) => { setFk({ ...fk, onUpdate: e.target.value }); invalidate(); }}>
              {FK_ACTIONS.map((a) => <option key={a} value={a}>{a || 'Default'}</option>)}
            </select></div>
        </div>
      )}

      {preview && (
        <div className="phase7-preview">
          <h4 className="section-h">SQL PREVIEW {preview.transactional ? '(transactional)' : '(MySQL: DDL implicitly commits)'}</h4>
          {preview.warnings.map((w) => <div key={w} className="warn-banner"><Icon name="warn" size={14} className="warn" /> {w}</div>)}
          <pre className="stmt-sql block">{preview.statements.join('\n')}</pre>
          {preview.confirmText && (
            <div className="field">
              <label htmlFor="fld-phase7-19">Type <b>{preview.confirmText}</b> to confirm this destructive change</label>
              <input id="fld-phase7-19" value={confirmText} spellCheck={false} autoComplete="off"
                onChange={(e) => setConfirmText(e.target.value)} />
            </div>
          )}
        </div>
      )}
      <p className="hint">Defaults are literal values (or CURRENT_TIMESTAMP). The backend generates and re-validates the SQL — raw DDL text is never executed from the UI.</p>
    </ModalShell>
  );
}

// ------------------------------------------------------------------ Restore

const fmtBytes = (n: number): string =>
  n >= 1_048_576 ? `${(n / 1_048_576).toFixed(1)} MB`
    : n >= 1024 ? `${(n / 1024).toFixed(1)} KB` : `${n} B`;

export function RestoreModal({
  sessionId, profileName, readOnly, isProd, onClose, onRestored,
}: {
  sessionId: string;
  profileName: string;
  readOnly: boolean;
  isProd: boolean;
  onClose(): void;
  onRestored(): void;
}) {
  const [filePath, setFilePath] = useState('');
  const [preview, setPreview] = useState<RestorePreview | null>(null);
  const [confirmText, setConfirmText] = useState('');
  const [extraConfirm, setExtraConfirm] = useState(false);
  const [busy, setBusy] = useState(false);
  const [running, setRunning] = useState(false);
  const [progress, setProgress] = useState<ProgressEvent | null>(null);
  const [result, setResult] = useState<RestoreResult | null>(null);
  const [error, setError] = useState('');
  const jobRef = useRef('');

  useEffect(() => onProgress('restore:progress', (e) => {
    if (e.jobId === jobRef.current) setProgress(e);
  }), []);

  const pick = async () => {
    setBusy(true); setError('');
    try {
      const path = await api.PickRestoreFile();
      if (!path) return;
      setFilePath(path);
      setPreview(await api.PreviewRestore(sessionId, path));
      setResult(null); setConfirmText(''); setExtraConfirm(false);
    } catch (e) { setError(errorMessage(e)); } finally { setBusy(false); }
  };
  const previewTyped = async () => {
    if (!filePath.trim()) return;
    setBusy(true); setError('');
    try {
      setPreview(await api.PreviewRestore(sessionId, filePath.trim()));
      setResult(null);
    } catch (e) { setError(errorMessage(e)); } finally { setBusy(false); }
  };
  const start = async () => {
    const jobId = `restore-${Date.now()}`;
    jobRef.current = jobId;
    setRunning(true); setError(''); setResult(null); setProgress(null);
    try {
      const res = await api.RestoreDatabase(sessionId, {
        jobId, filePath: filePath.trim(), confirmText, extraConfirm,
      });
      setResult(res);
      if (!res.error) onRestored();
    } catch (e) { setError(errorMessage(e)); } finally { setRunning(false); }
  };
  const canRun = Boolean(preview) && !running && !readOnly &&
    confirmText === profileName &&
    (!preview?.requiresExtraConfirm || extraConfirm);

  return (
    <ModalShell title={`Restore — ${profileName}`} onClose={onClose} danger
      footer={(
        <>
          {running ? (
            <button className="btn danger" onClick={() => void api.CancelJob(jobRef.current).catch(() => {})}>
              <Icon name="stop" size={12} /> Cancel restore
            </button>
          ) : (
            <button className="btn" onClick={onClose}>{result && !result.error ? 'Done' : 'Close'}</button>
          )}
          <span className="sp" />
          {preview && !(result && !result.error) && (
            <button className="btn danger" disabled={!canRun}
              title={readOnly ? 'Read-only connection — restore disabled'
                : confirmText !== profileName ? `Type ${profileName} to confirm` : 'Run restore'}
              onClick={() => void start()}>
              {running ? 'Restoring…' : 'Restore now'}
            </button>
          )}
        </>
      )}>
      <div className="warn-banner">
        <Icon name="warn" size={15} className="warn" /> Restore <b>overwrites</b> data in <b>{profileName}</b>. Preview first — nothing runs until you type the profile name and confirm.
      </div>
      {readOnly && <div className="error-box" role="alert"><Icon name="lock" size={14} /> This connection is read-only — restore is disabled. Turn off read-only in the profile first if you really mean to overwrite it.</div>}
      {isProd && !readOnly && <div className="warn-banner"><Icon name="warn" size={15} className="warn" /> Production-labelled target — extra confirmation is required below.</div>}
      {error && <div className="error-box" role="alert">{error}</div>}
      <div className="toolbar" style={{ marginBottom: 8 }}>
        <button className="btn" disabled={busy || running} onClick={() => void pick()}><Icon name="file" size={15} /> Pick backup file…</button>
        <span className="hint">.sql dump (app backup, mysqldump, pg_dump, SQLite .dump) or SQLite .db backup</span>
      </div>
      <div className="field">
        <label htmlFor="fld-phase7-20">Backup file path</label>
        <div className="inline-fields">
          <input id="fld-phase7-20" value={filePath} spellCheck={false} placeholder="~/Downloads/backup.sql"
            onChange={(e) => { setFilePath(e.target.value); setPreview(null); }} />
          <button className="btn" disabled={busy || running || !filePath.trim()} onClick={() => void previewTyped()}>
            Preview
          </button>
        </div>
      </div>
      {preview && (
        <div className="phase7-preview">
          <p className="meta">
            {fmtBytes(preview.bytes)} · {preview.statementCount.toLocaleString()} statement(s) ·{' '}
            {preview.kinds.join(' · ')}
          </p>
          <p className="meta">Tables affected: {preview.tables.join(', ') || '—'}</p>
          {preview.warnings.map((w) => <div key={w} className="warn-banner"><Icon name="warn" size={14} className="warn" /> {w}</div>)}
          {preview.destructivePreview.length > 0 && (
            <>
              <h4 className="section-h">DESTRUCTIVE STATEMENTS ({preview.destructiveCount})</h4>
              <pre className="stmt-sql block">{preview.destructivePreview.join('\n')}</pre>
            </>
          )}
          <div className="field">
            <label htmlFor="fld-phase7-21">Type the target profile name <b>{profileName}</b> to confirm</label>
            <input id="fld-phase7-21" value={confirmText} spellCheck={false} autoComplete="off"
              onChange={(e) => setConfirmText(e.target.value)} />
          </div>
          {preview.requiresExtraConfirm && (
            <label className="switch">
              <input type="checkbox" checked={extraConfirm}
                onChange={(e) => setExtraConfirm(e.target.checked)} />
              I understand this target is {preview.targetProduction ? 'production-labelled' : 'read-only'} and restore will overwrite its data
            </label>
          )}
        </div>
      )}
      {(running || progress) && !result && (
        <div aria-live="polite">
          <div className="progress-track" role="progressbar" aria-label="Progress" aria-valuetext={progress?.done ? 'Done' : 'Working'}>
            <div className={progress?.done ? 'progress-fill done' : 'progress-fill indeterminate'} />
          </div>
          <p className="meta" style={{ marginTop: 6 }}>
            {progress ? `${progress.rows.toLocaleString()} / ${progress.bytes.toLocaleString()} statements` : 'Starting…'}
          </p>
        </div>
      )}
      {result && (
        <div className={result.error ? 'error-box' : 'notice-box'} aria-live="polite">
          {result.error
            ? <><Icon name="x" size={14} className="danger" /> Restore stopped after {result.executed}/{result.total} statements: {result.error}</>
            : <><Icon name="check" size={14} className="ok" /> Restore complete: {result.executed}/{result.total} statements in {(result.durationMs / 1000).toFixed(1)}s</>}
        </div>
      )}
    </ModalShell>
  );
}

// ------------------------------------------------------------- Index advisor

export function SuggestionCard({
  suggestion, sessionId, readOnly, onApplied,
}: {
  suggestion: IndexSuggestion;
  sessionId: string;
  readOnly: boolean;
  onApplied(): void;
}) {
  const [preview, setPreview] = useState<DDLPreview | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [done, setDone] = useState(false);
  const [copied, setCopied] = useState(false);
  const request = (): DDLRequest => ({
    action: 'add_index', table: suggestion.table, newName: '', columns: [],
    column: emptyDesignerColumn(), indexName: suggestion.indexName,
    indexColumns: suggestion.columns, unique: false,
    foreignKey: { name: '', column: '', refTable: '', refColumn: '', onDelete: '', onUpdate: '' },
    confirmText: '',
  });
  return (
    <div className="card suggestion-card">
      <div className="toolbar">
        <b>{suggestion.existing ? 'Already indexed' : `Suggested index: ${suggestion.indexName}`}</b>
        <span className="badge">{suggestion.table} ({suggestion.columns.join(', ')})</span>
        {suggestion.scanRows > 0 && <span className="meta">~{Math.round(suggestion.scanRows).toLocaleString()} rows scanned</span>}
      </div>
      <p>{suggestion.reason}</p>
      <p className="meta">{suggestion.benefit}</p>
      <pre className="stmt-sql block">{suggestion.sql}</pre>
      {error && <div className="error-box" role="alert">{error}</div>}
      {done && <div className="notice-box"><Icon name="check" size={14} className="ok" /> Index created — re-run EXPLAIN to verify the plan changed.</div>}
      {preview && !done && (
        <div className="warn-banner">Preview confirmed by backend: <code>{preview.statements.join(' ')}</code></div>
      )}
      <div className="toolbar">
        <button className="btn small" onClick={() => void copyText(suggestion.sql).then((ok) => {
          setCopied(ok); window.setTimeout(() => setCopied(false), 1600);
        })}>{copied ? <>Copied <Icon name="check" size={13} /></> : 'Copy SQL'}</button>
        {!suggestion.existing && !done && (
          preview ? (
            <button className="btn small primary" disabled={busy || readOnly}
              title={readOnly ? 'Read-only connection' : 'Create this index'}
              onClick={() => void (async () => {
                setBusy(true); setError('');
                try {
                  await api.ApplyDDL(sessionId, request());
                  setDone(true); onApplied();
                } catch (e) { setError(errorMessage(e)); } finally { setBusy(false); }
              })()}>
              {busy ? 'Creating…' : 'Create index'}
            </button>
          ) : (
            <button className="btn small" disabled={busy || readOnly}
              title={readOnly ? 'Read-only connection' : 'Preview via table designer'}
              onClick={() => void (async () => {
                setBusy(true); setError('');
                try { setPreview(await api.PreviewDDL(sessionId, request())); }
                catch (e) { setError(errorMessage(e)); } finally { setBusy(false); }
              })()}>
              Preview &amp; create…
            </button>
          )
        )}
      </div>
    </div>
  );
}

export function IndexAdvisorModal({
  sessionId, table, readOnly, onClose, onApplied,
}: {
  sessionId: string;
  table: string;
  readOnly: boolean;
  onClose(): void;
  onApplied(): void;
}) {
  const [analysis, setAnalysis] = useState<IndexAnalysis | null>(null);
  const [error, setError] = useState('');
  const load = () => {
    setError('');
    void api.AnalyzeIndexes(sessionId, table)
      .then(setAnalysis)
      .catch((e) => setError(errorMessage(e)));
  };
  useEffect(load, [sessionId, table]);
  return (
    <ModalShell title={`Index advisor — ${table}`} onClose={onClose}
      footer={<><span className="sp" /><button className="btn primary" onClick={onClose}>Close</button></>}>
      {error && <div className="error-box" role="alert">{error}</div>}
      {!analysis && !error && <p className="hint">Analyzing indexes…</p>}
      {analysis && (
        <>
          {analysis.notes.map((n) => <p key={n} className="hint">{n}</p>)}
          <h4 className="section-h">EXISTING INDEXES ({analysis.indexes.length})</h4>
          {analysis.indexes.length === 0 && <p className="hint">No indexes on this table.</p>}
          {analysis.indexes.length > 0 && (
            <div className="gridwrap">
              <table aria-label="Existing indexes">
                <thead><tr><th>Name</th><th>Columns</th><th>Unique</th><th>Scans</th><th>Notes</th></tr></thead>
                <tbody>
                  {analysis.indexes.map((ix) => (
                    <tr key={ix.name}>
                      <td>{ix.name}</td><td>{ix.columns.join(', ')}</td>
                      <td>{ix.unique ? 'yes' : 'no'}</td>
                      <td>{ix.hasScans ? ix.scans.toLocaleString() : 'n/a'}</td>
                      <td style={{ whiteSpace: 'normal' }}>
                        {ix.unused && <span className="badge notedit">possibly unused</span>}
                        {ix.duplicate && <span className="badge notedit">duplicate/redundant</span>}
                        {ix.note && <div className="meta">{ix.note}</div>}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          <h4 className="section-h">SUGGESTIONS ({analysis.suggestions.length})</h4>
          {analysis.suggestions.length === 0 && (
            <p className="hint">No missing FK indexes found. Run EXPLAIN on a slow query for plan-based suggestions.</p>
          )}
          {analysis.suggestions.map((s) => (
            <SuggestionCard key={s.indexName} suggestion={s} sessionId={sessionId}
              readOnly={readOnly} onApplied={() => { onApplied(); load(); }} />
          ))}
        </>
      )}
    </ModalShell>
  );
}

// ------------------------------------------------------------------- Updates

export function UpdateBanner({ info, onDismiss }: { info: UpdateInfo; onDismiss(): void }) {
  if (!info.updateAvailable) return null;
  return (
    <div className="update-banner" role="status">
      <span>
        <Icon name="upload" size={15} /> <b>Database Engineering Studio {info.latestVersion}</b> is available (you have {info.currentVersion}).
      </span>
      <a href={info.downloadUrl || info.releaseUrl} target="_blank" rel="noreferrer">
        View release &amp; download
      </a>
      <button className="btn small" onClick={onDismiss} aria-label="Dismiss update notice"><Icon name="x" size={14} /></button>
    </div>
  );
}

export function UpdateSettingsSection() {
  const [info, setInfo] = useState<UpdateInfo | null>(null);
  const [version, setVersion] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  useEffect(() => {
    void api.GetAppVersion().then(setVersion).catch(() => {});
  }, []);
  return (
    <div className="phase7-settings">
      <h4 className="section-h">ABOUT &amp; UPDATES</h4>
      <p className="meta">Database Engineering Studio {version || '…'} · English interface</p>
      <div className="toolbar">
        <button className="btn" disabled={busy} onClick={() => void (async () => {
          setBusy(true); setError('');
          try { setInfo(await api.CheckForUpdates(true)); }
          catch (e) { setError(errorMessage(e)); } finally { setBusy(false); }
        })()}>
          {busy ? 'Checking…' : 'Check for updates'}
        </button>
        {info?.updateAvailable && (
          <a className="btn primary" href={info.downloadUrl} target="_blank" rel="noreferrer">
            Download {info.latestVersion}
          </a>
        )}
      </div>
      {error && <div className="error-box" role="alert">{error}</div>}
      {info && <p className="hint">{info.message}</p>}
      <p className="hint">
        Update checks ask GitHub for the latest release at most once a day.
        Nothing is downloaded or installed automatically, and no usage data is sent.
      </p>
    </div>
  );
}
