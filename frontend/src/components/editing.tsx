// Phase 3 safe-editing UI pieces: inline cell editor, long-text / insert /
import { EmptyState, LoadingState } from './State';
// row-detail drawers, SQL preview + destructive-confirm modals, filter
// builder, referenced-by modal, change bar and audit list. App.tsx owns
// the state and the API calls; these components are presentational.
import { useEffect, useRef, useState } from 'react';
import { Icon } from './Icon';
import {
  type AuditEntry, type Cell, type CellChange, type CellValue,
  type ChangePreview, type ChangeSet, type ClassifyResult,
  type ColumnInfo, type Filter, type FKInfo, type KeyValue, type ReferencedBy,
  type TableDetail,
} from '../lib/api';
import { useFocusTrap } from '../lib/focusTrap';
import { FkPreview } from './fkPreview';

// --- shared helpers ---

export interface PendingEntry {
  id: string;
  table: string;
  change: CellChange;
  original: CellValue;
}

export const cellValueOf = (cell: Cell): CellValue => ({
  isNull: cell.kind === 'null',
  value: cell.kind === 'null' ? '' : cell.value,
});

export const valuesEqual = (a: CellValue, b: CellValue): boolean =>
  a.isNull === b.isNull && (a.isNull || a.value === b.value);

/** Key identifying a page row, built from detail.keyColumns. */
export function keyOf(detail: TableDetail, row: Cell[]): KeyValue[] {
  return detail.keyColumns.map((name) => {
    const idx = detail.columns.findIndex((c) => c.name === name);
    const cell = idx >= 0 ? row[idx] : undefined;
    return { column: name, value: cell ? cellValueOf(cell) : { isNull: true, value: '' } };
  });
}

export const keySig = (key: KeyValue[]): string =>
  key.map((k) => `${k.column}=${k.value.isNull ? 'NULL' : k.value.value}`).join('&');

export const pendingId = (table: string, key: KeyValue[], column: string): string =>
  `${table}|${keySig(key)}|${column}`;

export type EditorKind = 'text' | 'number' | 'bool' | 'date' | 'datetime' | 'long';

export function editorKind(column: ColumnInfo, cell: Cell): EditorKind {
  if (cell.kind === 'json' || (cell.value?.length ?? 0) > 200) return 'long';
  const type = column.type.toUpperCase();
  if (cell.kind === 'bool' || /BOOL/.test(type)) return 'bool';
  if (/INT|REAL|FLOAT|DOUBLE|DECIMAL|NUMERIC/.test(type) || cell.kind === 'int' || cell.kind === 'float' || cell.kind === 'decimal') return 'number';
  if (/TIMESTAMP|DATETIME/.test(type)) return 'datetime';
  if (/DATE/.test(type) || cell.kind === 'date') return 'date';
  if (/JSON/.test(type)) return 'long';
  return 'text';
}

export async function copyText(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    const ta = document.createElement('textarea');
    ta.value = text;
    ta.style.position = 'fixed';
    ta.style.opacity = '0';
    document.body.appendChild(ta);
    ta.select();
    let ok = false;
    try {
      ok = document.execCommand('copy');
    } catch {
      ok = false;
    }
    document.body.removeChild(ta);
    return ok;
  }
}

export const OPERATORS: { value: string; label: string }[] = [
  { value: 'eq', label: '=' },
  { value: 'ne', label: '!=' },
  { value: 'gt', label: '>' },
  { value: 'gte', label: '>=' },
  { value: 'lt', label: '<' },
  { value: 'lte', label: '<=' },
  { value: 'like', label: 'LIKE' },
  { value: 'isnull', label: 'IS NULL' },
  { value: 'notnull', label: 'IS NOT NULL' },
  { value: 'in', label: 'IN' },
  { value: 'between', label: 'BETWEEN' },
];

export function filterLabel(f: Filter): string {
  const op = OPERATORS.find((o) => o.value === f.operator)?.label ?? f.operator;
  if (f.operator === 'isnull' || f.operator === 'notnull') return `${f.column} ${op}`;
  if (f.operator === 'between') return `${f.column} BETWEEN ${f.value} AND ${f.value2 ?? ''}`;
  if (f.operator === 'in') return `${f.column} IN (${f.value})`;
  return `${f.column} ${op} ${f.value}`;
}

// --- inline cell editor ---

export function InlineCellEditor({
  column, kind, initial, onCommit, onCancel,
}: {
  column: ColumnInfo;
  kind: EditorKind;
  initial: CellValue;
  onCommit: (v: CellValue) => void;
  onCancel: () => void;
}) {
  const [isNull, setIsNull] = useState(initial.isNull);
  const [value, setValue] = useState(
    kind === 'datetime' ? initial.value.replace(' ', 'T').slice(0, 16)
      : kind === 'date' ? initial.value.slice(0, 10)
        : initial.value,
  );
  const doneRef = useRef(false);
  const inputRef = useRef<HTMLInputElement | HTMLSelectElement | null>(null);

  useEffect(() => {
    inputRef.current?.focus();
    if (inputRef.current instanceof HTMLInputElement) inputRef.current.select();
  }, []);

  const commit = () => {
    if (doneRef.current) return;
    doneRef.current = true;
    const out = kind === 'datetime' && value ? value.replace('T', ' ') + (value.length === 16 ? ':00' : '') : value;
    onCommit({ isNull, value: isNull ? '' : out });
  };
  const cancel = () => {
    if (doneRef.current) return;
    doneRef.current = true;
    onCancel();
  };

  return (
    <span className="cell-editor" onDoubleClick={(e) => e.stopPropagation()}>
      {kind === 'bool' ? (
        <select
          ref={(el) => { inputRef.current = el; }}
          value={value === 'true' || value === '1' || value === 't' ? 'true' : 'false'}
          disabled={isNull}
          onChange={(e) => setValue(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') commit();
            if (e.key === 'Escape') cancel();
          }}
          onBlur={commit}
        >
          <option value="true">true</option>
          <option value="false">false</option>
        </select>
      ) : (
        <input
          ref={(el) => { inputRef.current = el; }}
          type={kind === 'number' ? 'number' : kind === 'date' ? 'date' : kind === 'datetime' ? 'datetime-local' : 'text'}
          step={kind === 'number' ? 'any' : undefined}
          value={value}
          disabled={isNull}
          placeholder={isNull ? 'NULL' : column.name}
          onChange={(e) => setValue(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') commit();
            if (e.key === 'Escape') cancel();
          }}
          onBlur={commit}
        />
      )}
      <button
        type="button"
        className={isNull ? 'null-toggle on' : 'null-toggle'}
        title={column.notNull ? 'Column is NOT NULL' : 'Set NULL'}
        disabled={column.notNull}
        onMouseDown={(e) => e.preventDefault()}
        onClick={() => setIsNull((v) => !v)}
      >
        NULL
      </button>
      <button
        type="button" className="null-toggle ok" title="Keep as pending change (Enter)"
        onMouseDown={(e) => e.preventDefault()}
        onClick={commit}
      >
        <Icon name="check" size={14} />
      </button>
    </span>
  );
}

// --- drawers / modals shell ---

function Drawer({
  title, onClose, children, footer,
}: {
  title: string;
  onClose: () => void;
  children: React.ReactNode;
  footer?: React.ReactNode;
}) {
  const boxRef = useRef<HTMLElement | null>(null);
  useFocusTrap(boxRef);
  return (
    <div className="drawer-backdrop" onClick={onClose}>
      <aside ref={boxRef} className="drawer" role="dialog" aria-modal="true" aria-label={title}
        onClick={(e) => e.stopPropagation()}>
        <div className="drawer-head">
          <span>{title}</span>
          <button className="btn small" onClick={onClose} title="Close (Esc)" aria-label="Close dialog"><Icon name="x" size={14} /></button>
        </div>
        <div className="drawer-body">{children}</div>
        {footer && <div className="drawer-foot">{footer}</div>}
      </aside>
    </div>
  );
}

function Modal({
  title, danger, onClose, children, footer,
}: {
  title: string;
  danger?: boolean;
  onClose: () => void;
  children: React.ReactNode;
  footer?: React.ReactNode;
}) {
  const boxRef = useRef<HTMLDivElement | null>(null);
  useFocusTrap(boxRef);
  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div ref={boxRef} className={danger ? 'modal danger' : 'modal'} role="dialog" aria-modal="true"
        aria-label={title} onClick={(e) => e.stopPropagation()}>
        <div className="drawer-head">
          <span>{title}</span>
          <button className="btn small" onClick={onClose} title="Close (Esc)" aria-label="Close dialog"><Icon name="x" size={14} /></button>
        </div>
        <div className="modal-body">{children}</div>
        {footer && <div className="drawer-foot">{footer}</div>}
      </div>
    </div>
  );
}

// --- long text / JSON editor ---

export function LongTextDrawer({
  column, initial, onSave, onCancel,
}: {
  column: ColumnInfo;
  initial: CellValue;
  onSave: (v: CellValue) => void;
  onCancel: () => void;
}) {
  const [isNull, setIsNull] = useState(initial.isNull);
  const [value, setValue] = useState(initial.value);
  const [err, setErr] = useState('');
  const isJson = /JSON/i.test(column.type);

  const save = () => {
    if (!isNull && isJson && value.trim()) {
      try {
        JSON.parse(value);
      } catch (e) {
        setErr(`Invalid JSON: ${e instanceof Error ? e.message : String(e)}`);
        return;
      }
    }
    onSave({ isNull, value: isNull ? '' : value });
  };

  return (
    <Drawer
      title={`Edit ${column.name} (${column.type})`}
      onClose={onCancel}
      footer={(
        <>
          <button className="btn" onClick={onCancel}>Cancel</button>
          <span className="sp" />
          <button className="btn primary" onClick={save}>Keep as pending change</button>
        </>
      )}
    >
      {err && <div className="error-box" role="alert">{err}</div>}
      <label className="switch">
        <input
          type="checkbox" checked={isNull} disabled={column.notNull}
          onChange={(e) => setIsNull(e.target.checked)}
        />
        Set NULL{column.notNull ? ' (column is NOT NULL)' : ''}
      </label>
      <textarea
        className="long-editor" aria-label="Cell value editor" rows={16} value={value} disabled={isNull}
        spellCheck={false} autoFocus
        onChange={(e) => setValue(e.target.value)}
      />
      <p className="hint">{value.length.toLocaleString()} chars · saved to pending changes only — nothing runs until you Apply.</p>
    </Drawer>
  );
}

// --- change bar ---

export function ChangeBar({
  count, busy, onDiscard, onApply,
}: {
  count: number;
  busy: boolean;
  onDiscard: () => void;
  onApply: () => void;
}) {
  return (
    <div className="change-bar">
      <span className="badge pend"><Icon name="dot" size={10} /> {count} pending change{count === 1 ? '' : 's'}</span>
      <span className="meta">Ctrl+Z undo · not saved to DB yet</span>
      <span className="sp" />
      <button className="btn danger" disabled={busy} onClick={onDiscard}>Discard</button>
      <button className="btn primary" disabled={busy} onClick={onApply}>Preview SQL &amp; save</button>
    </div>
  );
}

// --- SQL preview modal ---

export function PreviewModal({
  preview, cs, busy, error, onConfirm, onCancel,
}: {
  preview: ChangePreview;
  cs: ChangeSet;
  busy: boolean;
  error: string;
  onConfirm: () => void;
  onCancel: () => void;
}) {
  const hasDelete = cs.deletes.length > 0;
  return (
    <Modal
      title={`Preview — ${preview.statements.length} statement(s) on ${cs.table}`}
      danger={hasDelete}
      onClose={onCancel}
      footer={(
        <>
          <button className="btn" disabled={busy} onClick={onCancel}>Cancel</button>
          <span className="sp" />
          <span className="meta">expected affected: {preview.totalExpected}</span>
          <button
            className={hasDelete ? 'btn danger-solid' : 'btn primary'}
            disabled={busy || preview.statements.length === 0}
            onClick={onConfirm}
          >
            {busy ? 'Applying…' : hasDelete ? `Delete ${cs.deletes.length} row(s) — confirm` : 'Confirm apply'}
          </button>
        </>
      )}
    >
      {hasDelete && (
        <div className="banner">
          <Icon name="dot" size={13} className="danger" /> <b>{cs.deletes.length} row(s) will be permanently deleted</b> from {cs.table}. This cannot be undone.
        </div>
      )}
      {preview.warnings.map((w, i) => (
        <div key={i} className="warn-banner">{w}</div>
      ))}
      {error && <div className="error-box" role="alert">{error}</div>}
      {preview.statements.length === 0 && <p className="hint">No statements.</p>}
      {preview.statements.map((st, i) => (
        <div key={i} className="stmt">
          <span className={`pill stmt-${st.kind}`}>{st.kind.toUpperCase()}</span>
          <code className="stmt-sql">{st.sql}</code>
          {st.params.length > 0 && (
            <div className="stmt-params">
              {st.params.map((param, j) => (
                <span key={j} className="param-chip" title={`parameter ${j + 1}`}>?{j + 1} = {param}</span>
              ))}
            </div>
          )}
        </div>
      ))}
      <p className="hint">Values are bound as parameters (?), never pasted into SQL. Password-like values are masked above.</p>
    </Modal>
  );
}

// --- insert / duplicate form drawer ---

interface FieldState {
  value: string;
  isNull: boolean;
  touched: boolean;
}

export function InsertDrawer({
  detail, initial, duplicate, busy, onSubmit, onCancel,
}: {
  detail: TableDetail;
  /** Prefilled values (duplicate); PK columns are left out by the caller. */
  initial: Record<string, CellValue> | null;
  duplicate: boolean;
  busy: boolean;
  onSubmit: (values: KeyValue[]) => void;
  onCancel: () => void;
}) {
  const [fields, setFields] = useState<Record<string, FieldState>>(() => {
    const out: Record<string, FieldState> = {};
    for (const col of detail.columns) {
      const pre = initial?.[col.name];
      out[col.name] = pre
        ? { value: pre.value, isNull: pre.isNull, touched: true }
        : { value: '', isNull: false, touched: false };
    }
    return out;
  });
  const [err, setErr] = useState('');

  const set = (name: string, patch: Partial<FieldState>) =>
    setFields((f) => ({ ...f, [name]: { ...f[name], ...patch, touched: true } }));

  const submit = () => {
    const values: KeyValue[] = [];
    const problems: string[] = [];
    for (const col of detail.columns) {
      const f = fields[col.name];
      const required = col.notNull && !col.hasDefault && !col.pk;
      if (f.isNull) {
        if (col.notNull) problems.push(`${col.name} is NOT NULL`);
        else values.push({ column: col.name, value: { isNull: true, value: '' } });
        continue;
      }
      if (f.value === '' && !f.touched && (col.hasDefault || col.pk)) {
        continue; // let the DB default / auto-increment fill it
      }
      if (f.value === '' && required) {
        problems.push(`${col.name} is required (NOT NULL, no default)`);
        continue;
      }
      if (f.value !== '' && /INT|REAL|FLOAT|DOUBLE|DECIMAL|NUMERIC/i.test(col.type)
        && Number.isNaN(Number(f.value))) {
        problems.push(`${col.name} must be a number`);
        continue;
      }
      values.push({ column: col.name, value: { isNull: false, value: f.value } });
    }
    if (problems.length > 0) {
      setErr(problems.join('\n'));
      return;
    }
    setErr('');
    onSubmit(values);
  };

  return (
    <Drawer
      title={`${duplicate ? 'Duplicate row' : 'Insert row'} — ${detail.table.name}`}
      onClose={onCancel}
      footer={(
        <>
          <button className="btn" disabled={busy} onClick={onCancel}>Cancel</button>
          <span className="sp" />
          <button className="btn primary" disabled={busy} onClick={submit}>Preview SQL…</button>
        </>
      )}
    >
      {err && <div className="error-box" role="alert">{err}</div>}
      {detail.columns.map((col) => {
        const f = fields[col.name];
        const kind = editorKind(col, { kind: 'text', value: f.value });
        const required = col.notNull && !col.hasDefault && !col.pk;
        const placeholder = col.pk
          ? 'leave empty for auto'
          : col.hasDefault
            ? `default: ${col.defaultValue ?? ''} (leave empty to use it)`
            : required
              ? 'required'
              : col.type;
        return (
          <div className="field" key={col.name}>
            <label>
              {col.name}{col.pk ? <> <Icon name="key" size={12} /></> : ''} <span className="meta">{col.type}{col.notNull ? ' NOT NULL' : ''}{required ? ' · required' : ''}</span>
            </label>
            <div className="url-row">
              {kind === 'bool' ? (
                <select
                  value={f.value === 'true' || f.value === '1' ? 'true' : f.value === '' ? '' : 'false'}
                  disabled={f.isNull}
                  onChange={(e) => set(col.name, { value: e.target.value })}
                >
                  <option value="">(default / empty)</option>
                  <option value="true">true</option>
                  <option value="false">false</option>
                </select>
              ) : kind === 'long' ? (
                <textarea
                  className="long-editor small" rows={4} value={f.value}
                  disabled={f.isNull} placeholder={placeholder} spellCheck={false}
                  onChange={(e) => set(col.name, { value: e.target.value })}
                />
              ) : (
                <input
                  type={kind === 'number' ? 'number' : kind === 'date' ? 'date' : kind === 'datetime' ? 'datetime-local' : 'text'}
                  step={kind === 'number' ? 'any' : undefined}
                  value={kind === 'datetime' ? f.value.replace(' ', 'T').slice(0, 16) : f.value}
                  disabled={f.isNull} placeholder={placeholder}
                  onChange={(e) => set(col.name, {
                    value: kind === 'datetime' && e.target.value
                      ? e.target.value.replace('T', ' ') + ':00'
                      : e.target.value,
                  })}
                />
              )}
              <button
                type="button"
                className={f.isNull ? 'null-toggle on tall' : 'null-toggle tall'}
                title={col.notNull ? 'Column is NOT NULL' : 'Insert NULL'}
                disabled={col.notNull}
                onClick={() => set(col.name, { isNull: !f.isNull })}
              >
                NULL
              </button>
            </div>
          </div>
        );
      })}
      <p className="hint">Empty + untouched fields with a default (or PK) are omitted so the database fills them. You will preview the SQL before anything runs.</p>
    </Drawer>
  );
}

// --- row detail drawer ---

export function RowDetailDrawer({
  table, columns, row, loading, error, onCopyInsert, onEditJson, onClose,
  sessionId = '', foreignKeys = [], onJumpFk,
}: {
  table: string;
  columns: ColumnInfo[];
  row: Cell[];
  loading: boolean;
  error: string;
  onCopyInsert: () => Promise<string>;
  /** FK hover preview + jump inside the drawer (v0.8.0). */
  sessionId?: string;
  foreignKeys?: FKInfo[];
  onJumpFk?: (fk: FKInfo, value: string) => void;
  /** Open the JSON editor for a column; applying creates a pending change. */
  onEditJson?: (column: ColumnInfo, cell: Cell) => void;
  onClose: () => void;
}) {
  const [copied, setCopied] = useState('');
  const flash = (label: string) => {
    setCopied(label);
    window.setTimeout(() => setCopied(''), 1600);
  };
  const hasBytes = row.some((c) => c.kind === 'bytes');

  const copyField = async (col: ColumnInfo, cell: Cell) => {
    if (await copyText(cell.kind === 'null' ? '' : cell.value)) flash(col.name);
  };
  const copyJson = async () => {
    const obj: Record<string, string | null> = {};
    columns.forEach((col, i) => {
      obj[col.name] = row[i]?.kind === 'null' ? null : row[i]?.value ?? '';
    });
    if (await copyText(JSON.stringify(obj, null, 2))) flash('json');
  };
  const copyInsert = async () => {
    try {
      const sql = await onCopyInsert();
      if (await copyText(sql)) flash('insert');
    } catch {
      flash('insert-error');
    }
  };

  const pretty = (cell: Cell): string => {
    if (cell.kind === 'json') {
      try {
        return JSON.stringify(JSON.parse(cell.value), null, 2);
      } catch {
        return cell.value;
      }
    }
    return cell.value;
  };

  return (
    <Drawer
      title={`Row detail — ${table}`}
      onClose={onClose}
      footer={(
        <>
          <button className="btn" onClick={() => void copyJson()}>
            {copied === 'json' ? <>Copied <Icon name="check" size={13} /></> : 'Copy row JSON'}
          </button>
          <button className="btn" onClick={() => void copyInsert()}>
            {copied === 'insert' ? <>Copied <Icon name="check" size={13} /></> : copied === 'insert-error' ? 'Copy failed' : 'Copy as INSERT'}
          </button>
          <span className="sp" />
          <button className="btn primary" onClick={onClose}>Close</button>
        </>
      )}
    >
      {loading && <LoadingState label="Loading full row…" />}
      {error && <div className="warn-banner">{error}</div>}
      {hasBytes && (
        <div className="warn-banner">
          <Icon name="warn" size={15} className="warn" /> This row has BLOB/bytes cells — copied JSON / INSERT uses their preview text and will not reproduce the binary data.
        </div>
      )}
      {columns.map((col, i) => {
        const cell = row[i] ?? { kind: 'null', value: '' };
        return (
          <div className="detail-field" key={col.name}>
            <div className="detail-head">
              <span><b>{col.name}</b>{col.pk ? <> <Icon name="key" size={12} /></> : ''} <span className="meta">{col.type}</span></span>
              <span>
                {onEditJson && (cell.kind === 'json' || /JSON/i.test(col.type)) && (
                  <button
                    className="btn small" style={{ marginRight: 6 }}
                    title="Edit JSON (applies as a pending change)"
                    onClick={() => onEditJson(col, cell)}
                  >
                    <Icon name="edit" size={14} /> Edit JSON
                  </button>
                )}
                <button className="btn small" onClick={() => void copyField(col, cell)}>
                  {copied === col.name ? <>Copied <Icon name="check" size={13} /></> : 'Copy'}
                </button>
              </span>
            </div>
            {(() => {
              const fk = foreignKeys.find((f) => f.fromColumn === col.name);
              const body = cell.kind === 'null'
                ? <span className="null">NULL</span>
                : cell.kind === 'bytes'
                  ? <span className="blob">{cell.preview}… ({cell.size} B)</span>
                  : <pre className="detail-value">{pretty(cell)}</pre>;
              if (!fk || cell.kind === 'null' || !sessionId) return body;
              return (
                <FkPreview sessionId={sessionId} fk={fk} value={cell.value}>
                  <span className="fk" tabIndex={0}
                    aria-label={`${col.name} references ${fk.toTable}.${fk.toColumn} = ${cell.value}; hover or focus for a parent-row preview`}>
                    {body}
                  </span>
                  {onJumpFk && (
                    <button type="button" className="btn small fk-drawer-jump"
                      aria-label={`Open ${fk.toTable} where ${fk.toColumn} = ${cell.value}`}
                      onClick={() => onJumpFk(fk, cell.value)}>
                      Open {fk.toTable} <Icon name="arrow-up-right" size={12} />
                    </button>
                  )}
                </FkPreview>
              );
            })()}
          </div>
        );
      })}
    </Drawer>
  );
}

// --- referenced-by modal ---

export function ReferencedByModal({
  table, loading, items, error, onPick, onClose,
}: {
  table: string;
  loading: boolean;
  items: ReferencedBy[];
  error: string;
  onPick: (item: ReferencedBy) => void;
  onClose: () => void;
}) {
  return (
    <Modal title={`Referenced by — ${table}`} onClose={onClose}>
      {loading && <LoadingState label="Looking for referencing rows…" />}
      {error && <div className="error-box" role="alert">{error}</div>}
      {!loading && !error && items.length === 0 && (
        <p className="hint">No other table references this row.</p>
      )}
      {items.map((item) => (
        <button
          key={`${item.fromTable}.${item.fromColumn}`}
          className="refby-row"
          disabled={item.count === 0}
          onClick={() => onPick(item)}
          title={item.count === 0 ? 'No rows' : `Open ${item.fromTable} filtered by ${item.fromColumn}`}
        >
          <span><b>{item.fromTable}</b>.<span className="fk">{item.fromColumn}</span> <Icon name="arrow-right" size={12} /> {table}.{item.toColumn}</span>
          <span className="badge">{item.count.toLocaleString()} row{item.count === 1 ? '' : 's'} <Icon name="arrow-up-right" size={11} /></span>
        </button>
      ))}
    </Modal>
  );
}

// --- destructive SQL confirm ---

export function ClassifyModal({
  classify, sql, onConfirm, onCancel,
}: {
  classify: ClassifyResult;
  sql: string;
  onConfirm: () => void;
  onCancel: () => void;
}) {
  const [typed, setTyped] = useState('');
  const typeName = classify.needsConfirm === 'type-name';
  const expected = classify.targetTable || 'CONFIRM';
  const canRun = !typeName || typed === expected;
  return (
    <Modal
      title={typeName ? 'Destructive statement' : 'No WHERE clause'}
      danger
      onClose={onCancel}
      footer={(
        <>
          <button className="btn" onClick={onCancel}>Cancel</button>
          <span className="sp" />
          <button className="btn danger-solid" disabled={!canRun} onClick={onConfirm}>
            Run anyway
          </button>
        </>
      )}
    >
      <div className="banner">{classify.message || 'This statement can change or delete many rows.'}</div>
      <pre className="stmt-sql block">{sql}</pre>
      {typeName && (
        <div className="field">
          <label htmlFor="fld-editing-1">Type <b>{expected}</b> to enable Run</label>
          <input id="fld-editing-1"
            value={typed} autoFocus spellCheck={false} autoComplete="off"
            placeholder={expected}
            onChange={(e) => setTyped(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && canRun) onConfirm();
            }}
          />
        </div>
      )}
    </Modal>
  );
}

// --- filter builder ---

interface DraftRow {
  column: string;
  operator: string;
  value: string;
  value2: string;
}

export function FilterBuilder({
  columns, applied, onApply, onClose,
}: {
  columns: ColumnInfo[];
  applied: Filter[];
  onApply: (filters: Filter[]) => void;
  onClose: () => void;
}) {
  const [rows, setRows] = useState<DraftRow[]>(() =>
    applied.length > 0
      ? applied.map((f) => ({ column: f.column, operator: f.operator, value: f.value, value2: f.value2 ?? '' }))
      : [{ column: columns[0]?.name ?? '', operator: 'eq', value: '', value2: '' }],
  );

  // FK jump / chip removal changes `applied` from outside — resync draft.
  const appliedKey = JSON.stringify(applied);
  const lastKey = useRef(appliedKey);
  useEffect(() => {
    if (lastKey.current !== appliedKey) {
      lastKey.current = appliedKey;
      const parsed = JSON.parse(appliedKey) as Filter[];
      setRows(parsed.length > 0
        ? parsed.map((f) => ({ column: f.column, operator: f.operator, value: f.value, value2: f.value2 ?? '' }))
        : [{ column: columns[0]?.name ?? '', operator: 'eq', value: '', value2: '' }]);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [appliedKey]);

  const set = (i: number, patch: Partial<DraftRow>) =>
    setRows((r) => r.map((row, j) => (j === i ? { ...row, ...patch } : row)));

  const apply = () => {
    const filters: Filter[] = rows
      .filter((r) => r.column && (r.operator === 'isnull' || r.operator === 'notnull' || (r.value !== '' && (r.operator !== 'between' || r.value2 !== ''))))
      .map((r) => ({
        column: r.column,
        operator: r.operator,
        value: r.value,
        ...(r.operator === 'between' ? { value2: r.value2 } : {}),
      }));
    onApply(filters);
  };

  return (
    <div className="filter-panel">
      {rows.map((row, i) => (
        <div className="filter-row" key={i}>
          <select aria-label="Filter column" value={row.column} onChange={(e) => set(i, { column: e.target.value })}>
            {columns.map((c) => (
              <option key={c.name} value={c.name}>{c.name}</option>
            ))}
          </select>
          <select aria-label="Filter operator" value={row.operator} onChange={(e) => set(i, { operator: e.target.value })}>
            {OPERATORS.map((o) => (
              <option key={o.value} value={o.value}>{o.label}</option>
            ))}
          </select>
          {row.operator !== 'isnull' && row.operator !== 'notnull' && (
            <input
              value={row.value}
              aria-label="Filter value" placeholder={row.operator === 'in' ? '1, 2, 3' : row.operator === 'like' ? '%text%' : 'value'}
              onChange={(e) => set(i, { value: e.target.value })}
              onKeyDown={(e) => {
                if (e.key === 'Enter') apply();
              }}
            />
          )}
          {row.operator === 'between' && (
            <>
              <span className="meta">AND</span>
              <input
                value={row.value2} aria-label="Filter upper bound" placeholder="upper bound"
                onChange={(e) => set(i, { value2: e.target.value })}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') apply();
                }}
              />
            </>
          )}
          <button
            className="btn small" title="Remove filter"
            onClick={() => setRows((r) => (r.length > 1 ? r.filter((_, j) => j !== i) : r))}
          >
            <Icon name="x" size={13} />
          </button>
        </div>
      ))}
      <div className="filter-actions">
        <button
          className="btn small"
          onClick={() => setRows((r) => [...r, { column: columns[0]?.name ?? '', operator: 'eq', value: '', value2: '' }])}
        >
          <Icon name="plus" size={14} /> Add filter
        </button>
        <span className="sp" />
        <button className="btn small" onClick={() => onApply([])}>Clear all</button>
        <button className="btn small" onClick={onClose}>Close</button>
        <button className="btn small primary" onClick={apply}>Apply filters</button>
      </div>
      <p className="hint">Filters become parameterized SQL on the backend — values are never pasted into the query.</p>
    </div>
  );
}

// --- audit list ---

export function AuditList({
  entries, loading, onRefresh,
}: {
  entries: AuditEntry[];
  loading: boolean;
  onRefresh: () => void;
}) {
  return (
    <div className="card">
      <div className="toolbar" style={{ marginBottom: 6 }}>
        <h3 style={{ margin: 0 }}>Audit log — applied changes</h3>
        <span className="sp" />
        <button className="btn small" disabled={loading} onClick={onRefresh}>
          {loading ? 'Loading…' : <><Icon name="refresh" size={14} /> Refresh</>}
        </button>
      </div>
      <p className="hint">Every Apply through the grid is recorded locally (profile, table, kind, affected rows).</p>
      {entries.length === 0 && !loading && <EmptyState compact icon="history" title="No applied changes yet" hint="Edits you preview and save will be recorded here." />}
      {entries.map((e) => (
        <details key={e.id} className="audit-row">
          <summary>
            <span className={`pill stmt-${e.kind}`}>{e.kind.toUpperCase()}</span>
            <span><b>{e.table}</b> · {e.profileName}</span>
            <span className="meta">
              {e.affected} affected · {Number.isNaN(Date.parse(e.createdAt)) ? e.createdAt : new Date(e.createdAt).toLocaleString()}
            </span>
          </summary>
          <pre className="stmt-sql block">{e.sqlPreview}</pre>
        </details>
      ))}
    </div>
  );
}
