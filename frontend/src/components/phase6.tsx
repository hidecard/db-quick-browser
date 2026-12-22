// Phase 6 UI: explain-plan tree, JSON tree editor, fake-data generator
// modal, AI assistant panel + settings. Backend contract lives in
// lib/api.ts (Phase 6 section); these components only call `api`.
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Icon } from './Icon';
import {
  api, errorMessage, onFakeProgress, FAKE_GENERATORS,
  type AIResponse, type AISettings, type ExplainNode, type ExplainResult,
  type FakeColumnPlan, type FakePreview, type FakeResult, type ValidateJSONResult,
} from '../lib/api';
import { ModalShell } from './modals';
import { copyText } from './editing';
import { useFocusTrap } from '../lib/focusTrap';

// ---------------------------------------------------------------- Explain

function maxCost(node: ExplainNode | null): number {
  if (!node) return 0;
  return Math.max(node.cost, ...node.children.map(maxCost));
}

function ExplainNodeView({ node, depth, peak }: { node: ExplainNode; depth: number; peak: number }) {
  const pct = peak > 0 ? Math.max(2, Math.round((node.cost / peak) * 100)) : 0;
  return (
    <div className="explain-node" style={{ marginLeft: depth * 18 }}>
      <div className={node.warning ? 'explain-row warn' : 'explain-row'}>
        <span className="explain-type">{node.warning ? <Icon name="warn" size={13} className="warn" /> : null} {node.nodeType || node.label}</span>
        {node.label && node.label !== node.nodeType && <span className="explain-label">{node.label}</span>}
        {node.table && <span className="badge">{node.table}</span>}
        <span className="sp" />
        {node.cost > 0 && (
          <span className="explain-cost" title={`cost ${node.cost}`}>
            <span className="explain-bar"><span style={{ width: `${pct}%` }} /></span>
            {node.cost.toFixed(2)}
          </span>
        )}
        {node.rows > 0 && <span className="meta">rows {Math.round(node.rows).toLocaleString()}</span>}
        {node.actualMs > 0 && <span className="meta">{node.actualMs.toFixed(2)} ms actual</span>}
      </div>
      {node.detail && <div className="explain-detail">{node.detail}</div>}
      {(node.children ?? []).map((child) => (
        <ExplainNodeView key={child.id || child.label} node={child} depth={depth + 1} peak={peak} />
      ))}
    </div>
  );
}

export function ExplainPanel({
  result, analyze, busy, onToggleAnalyze, onClose,
}: {
  result: ExplainResult;
  /** Current toggle state (may differ from result.analyze on SQLite fallback). */
  analyze: boolean;
  busy: boolean;
  onToggleAnalyze(next: boolean): void;
  onClose(): void;
}) {
  const [showRaw, setShowRaw] = useState(false);
  const peak = useMemo(() => maxCost(result.root), [result.root]);
  return (
    <div className="card explain-panel">
      <div className="toolbar" style={{ marginBottom: 6 }}>
        <h3 style={{ margin: 0 }}>Explain plan</h3>
        <span className="badge">{result.dialect}</span>
        {result.analyze
          ? <span className="badge pend">ANALYZE · executed</span>
          : <span className="badge">estimated</span>}
        <span className="meta">{result.durationMs} ms</span>
        <span className="sp" />
        <label className="switch explain-analyze" title="EXPLAIN ANALYZE actually executes the query (SELECT only)">
          <input
            type="checkbox" checked={analyze} disabled={busy}
            onChange={(e) => onToggleAnalyze(e.target.checked)}
          />
          Analyze — actually executes the query
        </label>
        <button className={showRaw ? 'btn small primary' : 'btn small'} onClick={() => setShowRaw((v) => !v)}>
          Raw
        </button>
        <button className="btn small" onClick={onClose} title="Close explain panel" aria-label="Close explain panel"><Icon name="x" size={14} /></button>
      </div>
      <code className="stmt-sql stmt-preview" title={result.sql}>
        {result.sql.replace(/\s+/g, ' ').trim().slice(0, 140)}
      </code>
      {(result.warnings ?? []).map((w, i) => (
        <div key={i} className="warn-banner" style={{ marginTop: 8 }}><Icon name="warn" size={14} className="warn" /> {w}</div>
      ))}
      {busy && <p className="hint">Explaining…</p>}
      {showRaw ? (
        <pre className="stmt-sql block explain-raw">{result.raw || '(no raw plan returned)'}</pre>
      ) : result.root ? (
        <div className="explain-tree">
          <ExplainNodeView node={result.root} depth={0} peak={peak} />
        </div>
      ) : (
        <p className="hint">No plan tree returned — see Raw.</p>
      )}
      <p className="hint"><Icon name="warn" size={13} className="warn" /> = sequential / full table scan. Cost bar is relative to the most expensive node.</p>
    </div>
  );
}

// ---------------------------------------------------------------- JSON editor
// Pure helpers (exported for testability): paths are (string|number)[].

export type JsonPath = (string | number)[];
export type JsonValue = null | boolean | number | string | JsonValue[] | { [k: string]: JsonValue };

export function parseJson(text: string): { ok: true; value: JsonValue } | { ok: false; error: string; position: number } {
  try {
    return { ok: true, value: JSON.parse(text) as JsonValue };
  } catch (e) {
    const message = e instanceof Error ? e.message : String(e);
    const m = message.match(/position (\d+)/i);
    return { ok: false, error: message, position: m ? Number(m[1]) : 0 };
  }
}

const cloneJson = (v: JsonValue): JsonValue => JSON.parse(JSON.stringify(v)) as JsonValue;

export function setPath(root: JsonValue, path: JsonPath, value: JsonValue): JsonValue {
  if (path.length === 0) return cloneJson(value);
  const next = cloneJson(root);
  let cur: JsonValue = next;
  for (let i = 0; i < path.length - 1; i++) {
    cur = (cur as Record<string, JsonValue>)[path[i] as string];
    if (cur === null || typeof cur !== 'object') return next;
  }
  (cur as Record<string, JsonValue>)[path[path.length - 1] as string] = cloneJson(value);
  return next;
}

export function deletePath(root: JsonValue, path: JsonPath): JsonValue {
  if (path.length === 0) return root;
  const next = cloneJson(root);
  let cur: JsonValue = next;
  for (let i = 0; i < path.length - 1; i++) {
    cur = (cur as Record<string, JsonValue>)[path[i] as string];
    if (cur === null || typeof cur !== 'object') return next;
  }
  const last = path[path.length - 1];
  if (Array.isArray(cur) && typeof last === 'number') cur.splice(last, 1);
  else delete (cur as Record<string, JsonValue>)[last as string];
  return next;
}

/** Add a key to the object at `path` (no-op if key exists / not an object). */
export function addKey(root: JsonValue, path: JsonPath, key: string, value: JsonValue = ''): JsonValue {
  const target = getPath(root, path);
  if (!target || typeof target !== 'object' || Array.isArray(target) || key in target) return root;
  return setPath(root, [...path, key], value);
}

/** Append an item to the array at `path`. */
export function addItem(root: JsonValue, path: JsonPath, value: JsonValue = ''): JsonValue {
  const target = getPath(root, path);
  if (!Array.isArray(target)) return root;
  return setPath(root, path, [...target, value]);
}

export function getPath(root: JsonValue, path: JsonPath): JsonValue | undefined {
  let cur: JsonValue | undefined = root;
  for (const seg of path) {
    if (cur === null || typeof cur !== 'object') return undefined;
    cur = (cur as Record<string, JsonValue>)[seg as string];
  }
  return cur;
}

const pathLabel = (path: JsonPath): string =>
  path.length === 0 ? '$' : '$' + path.map((s) => (typeof s === 'number' ? `[${s}]` : `.${s}`)).join('');

/** Paths whose leaf value / presence differs between a and b. */
export function diffPaths(a: JsonValue, b: JsonValue, path: JsonPath = []): string[] {
  if (JSON.stringify(a) === JSON.stringify(b)) return [];
  const bothObjects = a !== null && b !== null && typeof a === 'object' && typeof b === 'object'
    && Array.isArray(a) === Array.isArray(b);
  if (!bothObjects) return [pathLabel(path)];
  const keys = new Set([
    ...Object.keys(a as object), ...Object.keys(b as object),
  ]);
  const out: string[] = [];
  for (const k of keys) {
    const seg: string | number = Array.isArray(a) ? Number(k) : k;
    const av = (a as Record<string, JsonValue>)[k];
    const bv = (b as Record<string, JsonValue>)[k];
    if (av === undefined || bv === undefined) out.push(pathLabel([...path, seg]));
    else out.push(...diffPaths(av, bv, [...path, seg]));
  }
  return out;
}

const jsonType = (v: JsonValue): string =>
  v === null ? 'null' : Array.isArray(v) ? 'array' : typeof v;

function JsonLeafEditor({
  value, onChange,
}: {
  value: JsonValue;
  onChange(v: JsonValue): void;
}) {
  const type = jsonType(value);
  const convert = (next: string) => {
    if (next === type) return;
    if (next === 'null') onChange(null);
    else if (next === 'bool') onChange(value === 'true' || value === true);
    else if (next === 'number') onChange(Number(value) || 0);
    else if (next === 'object') onChange({});
    else if (next === 'array') onChange([]);
    else onChange(value === null ? '' : String(value));
  };
  return (
    <span className="json-leaf">
      {type === 'bool' || type === 'boolean' ? (
        <select value={String(value)} onChange={(e) => onChange(e.target.value === 'true')}>
          <option value="true">true</option>
          <option value="false">false</option>
        </select>
      ) : type === 'null' ? (
        <span className="null">null</span>
      ) : (
        <input
          type={type === 'number' ? 'number' : 'text'} step={type === 'number' ? 'any' : undefined}
          value={String(value)} spellCheck={false}
          onChange={(e) => onChange(type === 'number' ? (e.target.value === '' ? 0 : Number(e.target.value)) : e.target.value)}
        />
      )}
      <select
        className="json-type-select" title="Change type" aria-label="Change value type"
        value={type === 'boolean' ? 'bool' : type}
        onChange={(e) => convert(e.target.value)}
      >
        <option value="string">string</option>
        <option value="number">number</option>
        <option value="bool">bool</option>
        <option value="null">null</option>
        <option value="object">object</option>
        <option value="array">array</option>
      </select>
    </span>
  );
}

function JsonNodeView({
  name, value, path, root, expanded, onToggle, onRootChange,
}: {
  name: string;
  value: JsonValue;
  path: JsonPath;
  root: JsonValue;
  expanded: Set<string>;
  onToggle(key: string): void;
  onRootChange(next: JsonValue): void;
}) {
  const [newKey, setNewKey] = useState('');
  const key = JSON.stringify(path);
  const isContainer = value !== null && typeof value === 'object';
  const open = expanded.has(key);
  const entries: [string | number, JsonValue][] = isContainer
    ? (Array.isArray(value)
      ? value.map((v, i): [number, JsonValue] => [i, v])
      : Object.entries(value as Record<string, JsonValue>))
    : [];
  return (
    <div className="json-node">
      <div className="json-row">
        {isContainer ? (
          <button className="json-toggle" onClick={() => onToggle(key)} aria-label={open ? 'Collapse' : 'Expand'}>
            {open ? <Icon name="chevron-down" size={14} /> : <Icon name="chevron-right" size={14} />}
          </button>
        ) : <span className="json-toggle-spacer" />}
        <span className="json-key">{name}</span>
        <span className={`json-badge json-${jsonType(value)}`}>{jsonType(value)}</span>
        {isContainer ? (
          <span className="meta">
            {Array.isArray(value) ? `[${entries.length}]` : `{${entries.length}}`}
            {!open && entries.length > 0 ? ' …' : ''}
          </span>
        ) : (
          <JsonLeafEditor value={value} onChange={(v) => onRootChange(setPath(root, path, v))} />
        )}
        {path.length > 0 && (
          <button
            className="btn small danger json-remove" title={`Remove ${pathLabel(path)}`}
            onClick={() => onRootChange(deletePath(root, path))}
          ><Icon name="x" size={14} /></button>
        )}
      </div>
      {isContainer && open && (
        <div className="json-children">
          {entries.map(([seg, child]) => (
            <JsonNodeView
              key={String(seg)} name={String(seg)} value={child}
              path={[...path, seg]} root={root} expanded={expanded}
              onToggle={onToggle} onRootChange={onRootChange}
            />
          ))}
          {Array.isArray(value) ? (
            <button className="btn small" onClick={() => onRootChange(addItem(root, path, ''))}>
              <Icon name="plus" size={14} /> Add item
            </button>
          ) : (
            <span className="json-addkey">
              <input
                value={newKey} placeholder="new key…" spellCheck={false}
                onChange={(e) => setNewKey(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && newKey.trim()) {
                    onRootChange(addKey(root, path, newKey.trim(), ''));
                    setNewKey('');
                  }
                }}
              />
              <button
                className="btn small" disabled={!newKey.trim()}
                onClick={() => { onRootChange(addKey(root, path, newKey.trim(), '')); setNewKey(''); }}
              ><Icon name="plus" size={14} /> Add key</button>
            </span>
          )}
        </div>
      )}
    </div>
  );
}

export function JsonEditor({
  initialText, applyLabel = 'Apply', onApply, onCancel,
}: {
  initialText: string;
  applyLabel?: string;
  onApply(newJsonText: string): void;
  onCancel?: () => void;
}) {
  const initial = useMemo(() => parseJson(initialText.trim() ? initialText : '{}'), [initialText]);
  const [mode, setMode] = useState<'tree' | 'raw'>(initial.ok ? 'tree' : 'raw');
  const [root, setRoot] = useState<JsonValue>(initial.ok ? initial.value : {});
  const [rawText, setRawText] = useState(initialText);
  const [validation, setValidation] = useState<ValidateJSONResult | null>(null);
  const [expanded, setExpanded] = useState<Set<string>>(() => new Set(['[]']));
  const original = initial.ok ? initial.value : null;

  // Debounced backend validation of the raw text.
  useEffect(() => {
    if (mode !== 'raw') return undefined;
    const t = window.setTimeout(() => {
      void api.ValidateJSON(rawText).then(setValidation).catch(() => {
        const p = parseJson(rawText);
        setValidation(p.ok
          ? { valid: true, error: '', position: 0, formatted: JSON.stringify(p.value, null, 2), minified: JSON.stringify(p.value), size: rawText.length }
          : { valid: false, error: p.error, position: p.position, formatted: '', minified: '', size: rawText.length });
      });
    }, 300);
    return () => window.clearTimeout(t);
  }, [mode, rawText]);

  const currentText = mode === 'tree' ? JSON.stringify(root, null, 2) : rawText;
  const parsedCurrent = mode === 'tree' ? { ok: true as const, value: root } : parseJson(rawText);
  const changed = original !== null && parsedCurrent.ok ? diffPaths(original, parsedCurrent.value) : [];
  const invalid = mode === 'raw' && validation !== null && !validation.valid;

  const switchMode = (next: 'tree' | 'raw') => {
    if (next === mode) return;
    if (next === 'raw') {
      setRawText(JSON.stringify(root, null, 2));
      setMode('raw');
    } else {
      const p = parseJson(rawText);
      if (!p.ok) return; // stay raw; validation box explains
      setRoot(p.value);
      setExpanded(new Set(['[]']));
      setMode('tree');
    }
  };

  const formatRaw = (minify: boolean) => {
    const p = parseJson(rawText);
    if (p.ok) setRawText(minify ? JSON.stringify(p.value) : JSON.stringify(p.value, null, 2));
  };

  return (
    <div className="json-editor">
      <div className="toolbar" style={{ marginBottom: 8 }}>
        <button className={mode === 'tree' ? 'btn small primary' : 'btn small'} onClick={() => switchMode('tree')}>Tree</button>
        <button className={mode === 'raw' ? 'btn small primary' : 'btn small'} onClick={() => switchMode('raw')}>Raw</button>
        {mode === 'raw' && (
          <>
            <button className="btn small" disabled={invalid} onClick={() => formatRaw(false)}>Format</button>
            <button className="btn small" disabled={invalid} onClick={() => formatRaw(true)}>Minify</button>
          </>
        )}
        <span className="sp" />
        <span className="meta">{new TextEncoder().encode(currentText).length.toLocaleString()} bytes</span>
      </div>

      {mode === 'tree' ? (
        <div className="json-tree">
          <JsonNodeView
            name="$" value={root} path={[]} root={root} expanded={expanded}
            onToggle={(k) => setExpanded((cur) => {
              const next = new Set(cur);
              if (next.has(k)) next.delete(k); else next.add(k);
              return next;
            })}
            onRootChange={setRoot}
          />
        </div>
      ) : (
        <>
          <textarea
            className="long-editor" rows={14} value={rawText} spellCheck={false}
            onChange={(e) => setRawText(e.target.value)}
          />
          {validation && (validation.valid ? (
            <p className="hint"><Icon name="check" size={14} className="ok" /> Valid JSON · {validation.size.toLocaleString()} bytes</p>
          ) : (
            <div className="error-box" role="alert">
              <Icon name="x" size={14} className="danger" /> {validation.error}
              {validation.position > 0 ? ` (position ${validation.position})` : ''}
            </div>
          ))}
        </>
      )}

      <div className="json-diff">
        {original === null ? (
          <span className="meta">Original value was not valid JSON — no diff available.</span>
        ) : changed.length === 0 ? (
          <span className="meta">No changes vs original.</span>
        ) : (
          <span className="meta">
            {changed.length} changed path{changed.length === 1 ? '' : 's'}: {changed.slice(0, 20).join(', ')}
            {changed.length > 20 ? ` … +${changed.length - 20} more` : ''}
          </span>
        )}
      </div>

      <div className="toolbar" style={{ marginTop: 10, marginBottom: 0 }}>
        {onCancel && <button className="btn" onClick={onCancel}>Cancel</button>}
        <span className="sp" />
        <button
          className="btn primary" disabled={!parsedCurrent.ok}
          title={parsedCurrent.ok ? applyLabel : 'Fix the JSON first'}
          onClick={() => { if (parsedCurrent.ok) onApply(JSON.stringify(parsedCurrent.value, null, 2)); }}
        >
          {applyLabel}
        </button>
      </div>
    </div>
  );
}

// ---------------------------------------------------------------- Fake data

export function FakeDataModal({
  sessionId, table, readOnly, onClose, onGenerated,
}: {
  sessionId: string;
  table: string;
  readOnly: boolean;
  onClose(): void;
  onGenerated?(result: FakeResult): void;
}) {
  const [count, setCount] = useState(100);
  const [seed, setSeed] = useState(42);
  const [locale, setLocale] = useState('');
  const localeRef = useRef('');
  const [fakerPlugins, setFakerPlugins] = useState<{ locale: string; label: string }[]>([]);
  const [plans, setPlans] = useState<FakeColumnPlan[]>([]);
  const [preview, setPreview] = useState<FakePreview | null>(null);
  const [previewBusy, setPreviewBusy] = useState(false);
  const [running, setRunning] = useState(false);
  const [progress, setProgress] = useState<{ done: number; total: number } | null>(null);
  const [result, setResult] = useState<FakeResult | null>(null);
  const [error, setError] = useState('');
  const plansRef = useRef<FakeColumnPlan[]>([]);
  plansRef.current = plans;
  const countRef = useRef(count);
  countRef.current = count;
  const previewSeq = useRef(0);

  useEffect(() => onFakeProgress((e) => setProgress(e)), []);

  // Enabled faker-plugin locales join the locale picker; disabled
  // ones disappear (the backend also refuses them).
  useEffect(() => {
    let alive = true;
    void api.ListPlugins()
      .then((list) => {
        if (!alive) return;
        const seen = new Set<string>();
        const options: { locale: string; label: string }[] = [];
        for (const p of list.plugins ?? []) {
          if (p.type === 'faker' && p.enabled && !p.error && p.locale
            && !seen.has(p.locale)) {
            seen.add(p.locale);
            options.push({
              locale: p.locale,
              label: `${p.localeName ? `${p.localeName} (${p.locale})` : p.locale} — ${p.name}`,
            });
          }
        }
        setFakerPlugins(options);
      })
      .catch(() => { /* built-in locale still works */ });
    return () => { alive = false; };
  }, []);

  const runPreview = useCallback(async (nextPlans: FakeColumnPlan[], nextSeed: number) => {
    const seq = ++previewSeq.current;
    setPreviewBusy(true);
    try {
      const pv = await api.PreviewFakeRows({
        sessionId, table,
        count: Math.min(10, Math.max(1, countRef.current || 10)),
        seed: nextSeed, columns: nextPlans,
        locale: localeRef.current || undefined,
      });
      if (seq !== previewSeq.current) return;
      setPreview({ ...pv, columns: pv.columns ?? [], plans: pv.plans ?? [], rows: pv.rows ?? [] });
      // Adopt resolved plans (FK -> fk, PK/blob -> skip) without clobbering
      // enum values the user typed.
      setPlans((cur) => (pv.plans ?? []).map((p) => ({
        ...p,
        enumValues: p.enumValues ?? cur.find((c) => c.column === p.column)?.enumValues,
      })));
      setError('');
    } catch (e) {
      if (seq === previewSeq.current) setError(errorMessage(e));
    } finally {
      if (seq === previewSeq.current) setPreviewBusy(false);
    }
  }, [sessionId, table]);

  // Initial preview (inferred plans) + debounced re-preview on seed change.
  useEffect(() => { void runPreview([], seed); /* eslint-disable-next-line react-hooks/exhaustive-deps */ }, [sessionId, table]);
  const seedTimer = useRef<number | undefined>(undefined);
  const onSeed = (v: number) => {
    setSeed(v);
    window.clearTimeout(seedTimer.current);
    seedTimer.current = window.setTimeout(() => void runPreview(plansRef.current, v), 400);
  };

  const setPlan = (column: string, patch: Partial<FakeColumnPlan>) => {
    const next = plansRef.current.map((p) => (p.column === column ? { ...p, ...patch } : p));
    setPlans(next);
    void runPreview(next, seed);
  };

  const countValid = Number.isInteger(count) && count >= 1 && count <= 100000;

  const generate = async () => {
    if (!countValid || readOnly) return;
    setRunning(true);
    setError('');
    setResult(null);
    setProgress({ done: 0, total: count });
    try {
      const res = await api.GenerateFakeRows({
        sessionId, table, count, seed, columns: plansRef.current,
        locale: localeRef.current || undefined,
      });
      setResult(res);
      onGenerated?.(res);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setRunning(false);
    }
  };

  const pct = progress && progress.total > 0
    ? Math.min(100, Math.round((progress.done / progress.total) * 100)) : 0;

  return (
    <ModalShell
      title={`Generate fake data — ${table}`}
      onClose={onClose}
      footer={(
        <>
          {running ? (
            <button className="btn danger" onClick={() => void api.CancelFakeGeneration().catch(() => {})}>
              <Icon name="stop" size={12} /> Cancel generation
            </button>
          ) : (
            <button className="btn" onClick={onClose}>Close</button>
          )}
          <span className="sp" />
          <button
            className="btn primary" disabled={running || readOnly || !countValid || !preview}
            title={readOnly ? 'Read-only connection — generation is disabled' : !countValid ? 'Count must be 1–100,000' : 'Insert generated rows in one transaction'}
            onClick={() => void generate()}
          >
            {running ? 'Generating…' : `Generate ${countValid ? count.toLocaleString() : ''} rows`}
          </button>
        </>
      )}
    >
      {readOnly && (
        <div className="warn-banner">
          <Icon name="lock" size={14} /> This connection is read-only — you can preview generated rows, but inserting is disabled.
        </div>
      )}
      {error && <div className="error-box" role="alert">{error}</div>}
      {result && (
        <div className="notice-box">
          <Icon name="check" size={14} className="ok" /> Inserted {result.inserted.toLocaleString()} fake rows into {table} in {result.durationMs.toLocaleString()} ms.
        </div>
      )}
      <div className="form-grid">
        <div className="field">
          <label htmlFor="fld-phase6-1">Rows to insert (1–100,000)</label>
          <input id="fld-phase6-1"
            type="number" min={1} max={100000} step={1} value={count} disabled={running}
            onChange={(e) => {
              const v = Number(e.target.value);
              setCount(v);
              if (v >= 1 && v < 10) {
                window.clearTimeout(seedTimer.current);
                seedTimer.current = window.setTimeout(
                  () => void runPreview(plansRef.current, seed), 400);
              }
            }}
          />
          {!countValid && <p className="hint" style={{ color: 'var(--danger-bright)' }}>Count must be between 1 and 100,000.</p>}
        </div>
        <div className="field">
          <label htmlFor="fld-phase6-2">Seed (same seed = same rows)</label>
          <input id="fld-phase6-2"
            type="number" step={1} value={seed} disabled={running}
            onChange={(e) => onSeed(Number(e.target.value) || 0)}
          />
        </div>
        <div className="field">
          <label htmlFor="fld-fake-locale">Locale</label>
          <select id="fld-fake-locale" value={locale} disabled={running}
            onChange={(e) => {
              setLocale(e.target.value);
              localeRef.current = e.target.value;
              void runPreview(plansRef.current, seed);
            }}>
            <option value="">Myanmar (built-in, my-MM)</option>
            {fakerPlugins.map((o) => (
              <option key={o.locale} value={o.locale}>{o.label}</option>
            ))}
          </select>
        </div>
      </div>

      <h4 className="section-h">COLUMN GENERATORS {previewBusy ? '· previewing…' : ''}</h4>
      {plans.length === 0 && !error && <p className="hint">Resolving column plans…</p>}
      {plans.map((plan) => (
        <div className="fake-plan-row" key={plan.column}>
          <span className="fake-plan-col">{plan.column}</span>
          <select
            value={plan.generator} disabled={running}
            aria-label={`Generator for ${plan.column}`}
            onChange={(e) => setPlan(plan.column, { generator: e.target.value })}
          >
            {FAKE_GENERATORS.map((g) => <option key={g} value={g}>{g}</option>)}
          </select>
          {plan.generator === 'enum' && (
            <input
              className="fake-enum-input" placeholder="values, comma separated (blank = sample existing)"
              defaultValue={(plan.enumValues ?? []).join(', ')} disabled={running}
              onBlur={(e) => setPlan(plan.column, {
                enumValues: e.target.value.split(',').map((s) => s.trim()).filter(Boolean),
              })}
            />
          )}
          {plan.generator === 'fk' && <span className="meta">samples real parent keys</span>}
          {plan.generator === 'skip' && <span className="meta">left to DB default / auto-increment</span>}
        </div>
      ))}

      {preview && preview.rows.length > 0 && (
        <>
          <h4 className="section-h">PREVIEW — FIRST {preview.rows.length} ROWS</h4>
          <div className="gridwrap fake-preview">
            <table>
              <thead><tr>{preview.columns.map((c) => <th key={c}>{c}</th>)}</tr></thead>
              <tbody>
                {preview.rows.map((row, i) => (
                  <tr key={i}>
                    {row.map((v, j) => (
                      <td key={j}>{v === '' ? <span className="null">—</span> : v}</td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
      <p className="hint" style={{ marginTop: 8 }}>
        Inserts run in one transaction — cancelling rolls everything back. FK columns
        sample existing parent keys; PK / BLOB columns are skipped.
      </p>
      {(running || progress) && (
        <div>
          <div className="progress-track" role="progressbar" aria-label="Generation progress" aria-valuemin={0} aria-valuemax={100} aria-valuenow={result ? 100 : pct}>
            <div className="progress-fill" style={{ width: `${result ? 100 : pct}%` }} />
          </div>
          <p className="meta" style={{ marginTop: 6 }}>
            {progress ? `${progress.done.toLocaleString()} / ${progress.total.toLocaleString()} rows (${result ? 100 : pct}%)` : 'Starting…'}
          </p>
        </div>
      )}
    </ModalShell>
  );
}

// ---------------------------------------------------------------- AI assistant

export function AISettingsSection({ onSaved }: { onSaved?(s: AISettings): void }) {
  const [settings, setSettings] = useState<AISettings | null>(null);
  const [baseUrl, setBaseUrl] = useState('');
  const [model, setModel] = useState('');
  const [apiKey, setApiKey] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [savedNote, setSavedNote] = useState('');

  useEffect(() => {
    let alive = true;
    void api.GetAISettings()
      .then((s) => {
        if (!alive) return;
        setSettings(s); setBaseUrl(s.baseUrl); setModel(s.model);
      })
      .catch((e) => { if (alive) setError(errorMessage(e)); });
    return () => { alive = false; };
  }, []);

  const save = async () => {
    setBusy(true); setError(''); setSavedNote('');
    try {
      const saved = await api.SaveAISettings({ baseUrl: baseUrl.trim(), model: model.trim(), apiKey });
      setSettings(saved); setBaseUrl(saved.baseUrl); setModel(saved.model); setApiKey('');
      setSavedNote('AI settings saved');
      onSaved?.(saved);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="ai-settings">
      <h4 className="section-h">AI ASSISTANT (OPENAI-COMPATIBLE)</h4>
      {error && <div className="error-box" role="alert">{error}</div>}
      {savedNote && <div className="notice-box">{savedNote}</div>}
      <div className="field">
        <label htmlFor="fld-phase6-3">Base URL</label>
        <input id="fld-phase6-3"
          value={baseUrl} spellCheck={false} placeholder="https://api.openai.com/v1"
          onChange={(e) => setBaseUrl(e.target.value)}
        />
      </div>
      <div className="form-grid">
        <div className="field">
          <label htmlFor="fld-phase6-4">Model (required)</label>
          <input id="fld-phase6-4"
            value={model} spellCheck={false} placeholder="gpt-4o-mini"
            onChange={(e) => setModel(e.target.value)}
          />
        </div>
        <div className="field">
          <label htmlFor="fld-phase6-5">API key</label>
          <input id="fld-phase6-5"
            type="password" value={apiKey} autoComplete="off"
            placeholder={settings?.hasKey ? '•••• saved' : 'sk-… (blank = keep existing)'}
            onChange={(e) => setApiKey(e.target.value)}
          />
        </div>
      </div>
      <div className="toolbar" style={{ marginBottom: 0 }}>
        <span className="meta">
          Key is stored in the OS keyring, never returned to the UI. Works with
          Ollama / LM Studio local endpoints (e.g. http://localhost:11434/v1).
        </span>
        <span className="sp" />
        <button className="btn" disabled={busy || !settings} onClick={() => void save()}>
          {busy ? 'Saving…' : 'Save AI settings'}
        </button>
      </div>
    </div>
  );
}

export function AIPanel({
  sessionId, onInsert, onRun, onClose,
}: {
  sessionId: string;
  /** Insert SQL into the current query tab. */
  onInsert(sql: string): void;
  /** Run SQL — must go through the caller's destructive-guard path. */
  onRun(sql: string): void;
  onClose(): void;
}) {
  const [question, setQuestion] = useState('');
  const [settings, setSettings] = useState<AISettings | null>(null);
  const [showSettings, setShowSettings] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [answer, setAnswer] = useState<AIResponse | null>(null);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    let alive = true;
    void api.GetAISettings()
      .then((s) => { if (alive) { setSettings(s); if (!s.model) setShowSettings(true); } })
      .catch((e) => { if (alive) setError(errorMessage(e)); });
    return () => { alive = false; };
  }, []);

  // Esc closes this modal (App's Esc chain doesn't know about it — it is
  // owned by SqlWorkspace).
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') onClose(); };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  const ask = async () => {
    if (!question.trim() || busy) return;
    setBusy(true); setError(''); setAnswer(null);
    try {
      setAnswer(await api.AskAI({ sessionId, question: question.trim() }));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <ModalShell
      title="Ask AI for SQL"
      onClose={onClose}
      footer={(
        <>
          <button className="btn" onClick={() => setShowSettings((v) => !v)}>
            {showSettings ? 'Hide AI settings' : <><Icon name="gear" size={15} /> AI settings</>}
          </button>
          <span className="sp" />
          <button className="btn" onClick={onClose}>Close</button>
          <button className="btn primary" disabled={busy || !question.trim()} onClick={() => void ask()}>
            {busy ? 'Asking…' : 'Ask'}
          </button>
        </>
      )}
    >
      <div className="warn-banner ai-disclosure">
        Sent to provider: table/column names+types and your question. Never row data.
        <div className="meta" style={{ marginTop: 4 }}>
          {settings
            ? <>Endpoint: <code>{settings.baseUrl}</code> · model: <code>{settings.model || '(not set — open AI settings)'}</code></>
            : 'Loading AI settings…'}
        </div>
      </div>
      {error && <div className="error-box" role="alert">{error}</div>}
      <div className="field">
        <label htmlFor="fld-phase6-6">Question</label>
        <textarea id="fld-phase6-6"
          className="long-editor" rows={3} autoFocus value={question}
          placeholder="e.g. top 10 customers by total order revenue this month"
          onChange={(e) => setQuestion(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) { e.preventDefault(); void ask(); }
          }}
        />
        <p className="hint">Ctrl+Enter to ask. The returned SQL is never run automatically.</p>
      </div>
      {answer && (
        <div className="ai-answer">
          <div className="toolbar" style={{ marginBottom: 4 }}>
            <b>Suggested SQL</b>
            {answer.model && <span className="badge">{answer.model}</span>}
            <span className="sp" />
            <button className="btn small" onClick={() => { onInsert(answer.sql); onClose(); }}>
              Insert into editor
            </button>
            <button
              className="btn small"
              onClick={() => void copyText(answer.sql).then((ok) => {
                setCopied(ok);
                window.setTimeout(() => setCopied(false), 1600);
              })}
            >
              {copied ? <>Copied <Icon name="check" size={13} /></> : 'Copy'}
            </button>
            <button className="btn small primary" onClick={() => { onRun(answer.sql); onClose(); }}>
              <Icon name="play" size={13} /> Run
            </button>
          </div>
          <pre className="stmt-sql block">{answer.sql}</pre>
          {answer.explanation && <p className="hint">{answer.explanation}</p>}
          <p className="hint">Run goes through the same destructive-statement confirmation as typed SQL.</p>
        </div>
      )}
      {showSettings && <AISettingsSection onSaved={setSettings} />}
    </ModalShell>
  );
}

// ---------------------------------------------------------------- JSON drawer
// Edit path for JSON columns (grid double-click / row-detail Edit). Apply
// only creates a pending change via the caller's onSave — never a direct
// write; the grid Apply flow previews + confirms as usual.

export function JsonEditDrawer({
  columnName, columnType, notNull, initial, onSave, onCancel,
}: {
  columnName: string;
  columnType: string;
  notNull: boolean;
  initial: { isNull: boolean; value: string };
  onSave(v: { isNull: boolean; value: string }): void;
  onCancel(): void;
}) {
  const [isNull, setIsNull] = useState(initial.isNull);
  const boxRef = useRef<HTMLElement | null>(null);
  useFocusTrap(boxRef);
  return (
    <div className="drawer-backdrop" onClick={onCancel}>
      <aside ref={boxRef} className="drawer json-drawer" role="dialog" aria-modal="true"
        aria-label={`Edit ${columnName}`} onClick={(e) => e.stopPropagation()}>
        <div className="drawer-head">
          <span>Edit {columnName} ({columnType})</span>
          <button className="btn small" onClick={onCancel} title="Close (Esc)" aria-label="Close dialog"><Icon name="x" size={14} /></button>
        </div>
        <div className="drawer-body">
          <label className="switch">
            <input
              type="checkbox" checked={isNull} disabled={notNull}
              onChange={(e) => setIsNull(e.target.checked)}
            />
            Set NULL{notNull ? ' (column is NOT NULL)' : ''}
          </label>
          {isNull ? (
            <p className="hint">Value will be set to NULL as a pending change.</p>
          ) : (
            <JsonEditor
              initialText={initial.isNull || !initial.value.trim() ? '{}' : initial.value}
              applyLabel="Keep as pending change"
              onApply={(text) => onSave({ isNull: false, value: text })}
              onCancel={onCancel}
            />
          )}
          <p className="hint">Saved to pending changes only — nothing runs until you Apply.</p>
        </div>
        {isNull && (
          <div className="drawer-foot">
            <button className="btn" onClick={onCancel}>Cancel</button>
            <span className="sp" />
            <button className="btn primary" onClick={() => onSave({ isNull: true, value: '' })}>
              Keep as pending change
            </button>
          </div>
        )}
      </aside>
    </div>
  );
}
