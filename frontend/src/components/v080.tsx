// v0.8.0 frontend: query-result diff and the visual query builder.
// Both are code-split (lazy) from App / Power / Explore / SQL runner.
// Diff direction is labelled everywhere: added = in SOURCE only,
// removed = in TARGET only, changed old=target new=source.
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Icon } from './Icon';
import {
  api, errorMessage,
  type Cell, type Profile, type QBCondition, type QBValue,
  type QueryBuilderRequest, type QueryBuilderResult, type QueryDiffResult,
  type QueryResult, type SessionInfo, type TableDetail, type TableInfo,
} from '../lib/api';
import { copyText } from './editing';

const cellText = (c?: Cell): string => (!c ? '' : c.kind === 'null' ? 'NULL' : (c.preview ?? c.value));

function download(filename: string, content: string, mime: string): void {
  const url = URL.createObjectURL(new Blob([content], { type: mime }));
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 4000);
}

/** Extra sessions for cross-connection work; disconnected on unmount.
 * The live App session is reused when the profile matches. */
function useExtraSessions(session: SessionInfo | null) {
  const extra = useRef<string[]>([]);
  useEffect(() => () => {
    for (const id of extra.current) void api.Disconnect(id).catch(() => {});
    extra.current = [];
  }, []);
  return useCallback(async (profileId: number): Promise<string> => {
    if (session?.profileId === profileId) return session.id;
    const sess = await api.ConnectProfile(profileId);
    extra.current.push(sess.id);
    return sess.id;
  }, [session]);
}

const sqlProfiles = (profiles: Profile[]): Profile[] =>
  profiles.filter((p) => p.driver !== 'redis' && p.driver !== 'mongodb');

// ---------------------------------------------------------------- diff

export function QueryDiffView({
  profiles, session, initialProfileId = 0, initialSql = '', resultColumns = [],
}: {
  profiles: Profile[];
  session: SessionInfo | null;
  initialProfileId?: number;
  initialSql?: string;
  /** Columns of the current SQL result, for the key-column picker. */
  resultColumns?: string[];
}) {
  const ensure = useExtraSessions(session);
  const candidates = useMemo(() => sqlProfiles(profiles), [profiles]);
  const fallbackId = initialProfileId || session?.profileId || candidates[0]?.id || 0;
  const [srcId, setSrcId] = useState(fallbackId);
  const [tgtId, setTgtId] = useState(fallbackId);
  const sample = 'SELECT id, name, city, status FROM users ORDER BY id;';
  const [srcSql, setSrcSql] = useState(initialSql || sample);
  const [tgtSql, setTgtSql] = useState(
    initialSql || "SELECT id, name, city, status FROM users WHERE status = 'active' ORDER BY id;",
  );
  const [keyText, setKeyText] = useState('id');
  const [limit, setLimit] = useState(50000);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [result, setResult] = useState<QueryDiffResult | null>(null);
  const [filter, setFilter] = useState('all');

  useEffect(() => {
    if (!srcId && fallbackId) setSrcId(fallbackId);
    if (!tgtId && fallbackId) setTgtId(fallbackId);
  }, [fallbackId, srcId, tgtId]);

  const keyColumns = keyText.split(',').map((x) => x.trim()).filter(Boolean);
  const knownColumns = useMemo(() => {
    const cols = result ? result.columns : resultColumns;
    return [...new Set(cols)];
  }, [result, resultColumns]);

  const toggleKey = (col: string) => {
    const next = keyColumns.includes(col)
      ? keyColumns.filter((k) => k !== col)
      : [...keyColumns, col];
    setKeyText(next.join(', '));
  };

  const run = async () => {
    setBusy(true);
    setError('');
    try {
      const [sourceSession, targetSession] = [await ensure(srcId), await ensure(tgtId)];
      setResult(await api.DiffQueryResults({
        sourceSession, sourceSql: srcSql, targetSession, targetSql: tgtSql,
        keyColumns, limit,
      }));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  const exportCsv = () => {
    if (!result) return;
    const esc = (v: string) => (/[",\n]/.test(v) ? '"' + v.replace(/"/g, '""') + '"' : v);
    const lines = [
      ['kind', ...result.keyColumns.map((k) => `key_${k}`), ...result.columns, 'changes'].map(esc).join(','),
      ...result.rows.map((r) => [
        r.kind,
        ...r.key.map((k) => k.value.value),
        ...result.columns.map((_, i) => cellText(r.row?.[i])),
        (r.changes ?? []).map((c) => `${c.column}: ${cellText(c.old)} -> ${cellText(c.new)}`).join('; '),
      ].map(esc).join(',')),
    ];
    download('query-diff.csv', lines.join('\n'), 'text/csv');
  };

  const kindLabel = (kind: string): string =>
    kind === 'added' ? 'added (source only)'
      : kind === 'removed' ? 'removed (target only)' : 'changed';

  return (
    <section className="card qdiff">
      <h3><Icon name="compare" size={15} /> Query result diff</h3>
      <p className="muted">
        Compare two SELECT results (same or different connections) by key columns.
        <b> Added = in source only</b>, removed = in target only; changed cells show
        target <Icon name="arrow-right" size={11} /> source. Both sides must be a single SELECT.
      </p>
      <div className="qdiff-sides">
        {([
          ['Source', srcId, setSrcId, srcSql, setSrcSql],
          ['Target', tgtId, setTgtId, tgtSql, setTgtSql],
        ] as const).map(([label, id, setId, sql, setSql]) => (
          <div className="field" key={label}>
            <label htmlFor={`qdiff-${label.toLowerCase()}-profile`}>{label} connection</label>
            <select id={`qdiff-${label.toLowerCase()}-profile`} value={id}
              onChange={(e) => setId(Number(e.target.value))}>
              <option value={0}>Choose connection…</option>
              {candidates.map((p) => (
                <option key={p.id} value={p.id}>{p.name}{p.readOnly ? ' (read-only)' : ''}</option>
              ))}
            </select>
            <label htmlFor={`qdiff-${label.toLowerCase()}-sql`} style={{ marginTop: 8 }}>
              {label} SELECT
            </label>
            <textarea id={`qdiff-${label.toLowerCase()}-sql`} className="sql-editor qdiff-sql"
              rows={4} value={sql} spellCheck={false}
              onChange={(e) => setSql(e.target.value)} />
          </div>
        ))}
      </div>
      <div className="form-grid">
        <div className="field">
          <label htmlFor="qdiff-keys">Key columns (comma-separated, unique per side)</label>
          <input id="qdiff-keys" value={keyText} placeholder="id"
            onChange={(e) => setKeyText(e.target.value)} />
          {knownColumns.length > 0 && (
            <div className="qb-chips" role="group" aria-label="Pick key columns from result columns">
              {knownColumns.map((col) => (
                <button type="button" key={col}
                  className={keyColumns.includes(col) ? 'btn small primary' : 'btn small'}
                  aria-pressed={keyColumns.includes(col)}
                  onClick={() => toggleKey(col)}>{col}</button>
              ))}
            </div>
          )}
        </div>
        <div className="field">
          <label htmlFor="qdiff-limit">Row scan limit per side</label>
          <input id="qdiff-limit" type="number" min={1} max={500000} value={limit || ''}
            onChange={(e) => setLimit(Number(e.target.value) || 0)} />
          <p className="hint">0 uses the backend default (50,000).</p>
        </div>
      </div>
      <div className="toolbar wrap">
        <button className="btn primary" disabled={busy || !srcId || !tgtId || !keyColumns.length}
          onClick={() => void run()}>
          <Icon name="play" size={13} /> {busy ? 'Diffing…' : 'Run diff'}
        </button>
        {result && (
          <>
            <select aria-label="Filter change type" value={filter}
              onChange={(e) => setFilter(e.target.value)}>
              <option value="all">All changes</option>
              <option value="added">Added (source only)</option>
              <option value="changed">Changed</option>
              <option value="removed">Removed (target only)</option>
            </select>
            <button className="btn" onClick={exportCsv}>
              <Icon name="download" size={14} /> Export CSV
            </button>
            <button className="btn"
              onClick={() => download('query-diff.json', JSON.stringify(result, null, 2), 'application/json')}>
              <Icon name="download" size={14} /> Export JSON
            </button>
          </>
        )}
      </div>
      {error && <div className="error-box" role="alert">{error}</div>}
      {result && (
        <>
          <div className="stat-cards" role="status">
            <div className="stat-card"><span className="stat-num">+{result.added}</span>
              <span>added (source only)</span></div>
            <div className="stat-card"><span className="stat-num">-{result.removed}</span>
              <span>removed (target only)</span></div>
            <div className="stat-card"><span className="stat-num">~{result.changed}</span>
              <span>changed</span></div>
            <div className="stat-card"><span className="stat-num">{result.unchanged}</span>
              <span>unchanged</span></div>
            <div className="stat-card"><span className="stat-num">
              {result.sourceScanned}/{result.targetScanned}</span>
              <span>scanned source/target · {result.durationMs} ms</span></div>
          </div>
          {result.truncated && (
            <div className="warn-banner" role="alert">
              <Icon name="warn" size={14} className="warn" /> A side hit the scan limit —
              counts cover scanned rows only. Raise the limit for a full diff.
            </div>
          )}
          <div className="table-scroll">
            <table className="mini-table qdiff-table">
              <thead><tr>
                <th>Kind</th><th>Key</th>
                {result.columns.map((c) => <th key={c}>{c}</th>)}
              </tr></thead>
              <tbody>
                {result.rows.filter((r) => filter === 'all' || r.kind === filter)
                  .slice(0, 200).map((r, i) => {
                    const changedCols = new Map((r.changes ?? []).map((c) => [c.column, c]));
                    return (
                      <tr key={i} className={`qdiff-row ${r.kind}`}>
                        <td><span className={`diff-kind ${r.kind}`}>{kindLabel(r.kind)}</span></td>
                        <td>{r.key.map((k) => `${k.column}=${k.value.value}`).join(', ')}</td>
                        {result.columns.map((col, j) => {
                          const ch = changedCols.get(col);
                          return (
                            <td key={col} className={ch ? 'qdiff-cell-changed' : undefined}>
                              {ch ? (
                                <><s>{cellText(ch.old)}</s>{' '}
                                  <Icon name="arrow-right" size={11} /> <b>{cellText(ch.new)}</b></>
                              ) : cellText(r.row?.[j])}
                            </td>
                          );
                        })}
                      </tr>
                    );
                  })}
                {result.rows.length === 0 && (
                  <tr><td colSpan={result.columns.length + 2} className="hint">
                    No differences — both results match on the key columns.
                  </td></tr>
                )}
              </tbody>
            </table>
          </div>
          {result.rows.length > 200 && (
            <p className="hint">Showing the first 200 of {result.rows.length} differing rows — export for the full list.</p>
          )}
        </>
      )}
    </section>
  );
}

// ------------------------------------------------------------- builder

interface JoinCfg { type: string; leftRef: string; operator: string; rightRef: string }
interface CanvasTable {
  name: string;
  alias: string;
  detail: TableDetail | null;
  selected: string[];
  aggregates: Record<string, string>;
  aliases: Record<string, string>;
  join: JoinCfg | null;
}
interface Cond {
  id: number; ref: string; aggregate: string; operator: string;
  value: string; value2: string; values: string; connector: string;
}
interface OrderTerm { id: number; ref: string; aggregate: string; desc: boolean }

const OPERATORS: [string, string][] = [
  ['eq', '='], ['ne', '<>'], ['gt', '>'], ['gte', '>='], ['lt', '<'], ['lte', '<='],
  ['like', 'LIKE'], ['ilike', 'ILIKE'], ['contains', 'contains'], ['startswith', 'starts with'],
  ['isnull', 'IS NULL'], ['notnull', 'IS NOT NULL'], ['in', 'IN (…)'], ['between', 'BETWEEN'],
];
const AGGREGATES = ['', 'count', 'sum', 'avg', 'min', 'max', 'count-distinct'];
const JOIN_TYPES = ['inner', 'left', 'right', 'full', 'cross'];

let condSeq = 0;
const newCond = (ref: string): Cond => ({
  id: ++condSeq, ref, aggregate: '', operator: 'eq',
  value: '', value2: '', values: '', connector: 'and',
});

function inferValue(raw: string): QBValue {
  const v = raw.trim();
  if (/^-?\d+(\.\d+)?$/.test(v)) return { kind: 'number', value: v };
  if (/^(true|false)$/i.test(v)) return { kind: 'bool', value: v.toLowerCase() };
  if (/^null$/i.test(v)) return { kind: 'null', value: '' };
  return { kind: 'text', value: raw };
}

const splitRef = (ref: string): { table: string; column: string } => {
  const dot = ref.indexOf('.');
  return dot < 0 ? { table: '', column: ref } : { table: ref.slice(0, dot), column: ref.slice(dot + 1) };
};

export function QueryBuilderView({
  session, tables, currentTable, onOpenSql, onSavedChanged, onError, onNotice,
}: {
  session: SessionInfo | null;
  tables: TableInfo[];
  currentTable: string;
  onOpenSql(sql: string): void;
  onSavedChanged(): void;
  onError(msg: string): void;
  onNotice(msg: string): void;
}) {
  const [canvas, setCanvas] = useState<CanvasTable[]>([]);
  const [paletteSearch, setPaletteSearch] = useState('');
  const [distinct, setDistinct] = useState(false);
  const [where, setWhere] = useState<Cond[]>([]);
  const [having, setHaving] = useState<Cond[]>([]);
  const [groupBy, setGroupBy] = useState<string[]>([]);
  const [groupPick, setGroupPick] = useState('');
  const [orderBy, setOrderBy] = useState<OrderTerm[]>([]);
  const [limit, setLimit] = useState(100);
  const [offset, setOffset] = useState(0);
  const [built, setBuilt] = useState<QueryBuilderResult | null>(null);
  const [buildError, setBuildError] = useState('');
  const [showParams, setShowParams] = useState(false);
  const [runResult, setRunResult] = useState<QueryResult | null>(null);
  const [runError, setRunError] = useState('');
  const [busy, setBusy] = useState(false);
  const [saveName, setSaveName] = useState('');
  const [dragOver, setDragOver] = useState(false);
  const buildSeq = useRef(0);
  const seededFor = useRef('');

  const refs = useMemo(() => canvas.flatMap((t) =>
    (t.detail?.columns ?? []).map((c) => `${t.alias}.${c.name}`)), [canvas]);
  const firstRef = refs[0] ?? '';

  const addTable = useCallback(async (name: string) => {
    if (!session) { onError('Connect to a database first to use the visual query builder'); return; }
    let detail: TableDetail | null = null;
    try {
      detail = await api.DescribeTable(session.id, name);
    } catch (e) {
      onError(errorMessage(e));
      return;
    }
    setCanvas((cur) => {
      let alias = name;
      let n = 2;
      while (cur.some((t) => t.alias === alias)) alias = `${name}_${n++}`;
      let join: JoinCfg | null = null;
      if (cur.length > 0 && detail) {
        // Auto-suggest the JOIN from FK metadata, either direction.
        const newFk = detail.foreignKeys.find((fk) => cur.some((t) => t.name === fk.toTable));
        const existingFk = cur.flatMap((t) => (t.detail?.foreignKeys ?? [])
          .filter((fk) => fk.toTable === name)
          .map((fk) => ({ from: t, fk })))[0];
        if (newFk) {
          const target = cur.find((t) => t.name === newFk.toTable) as CanvasTable;
          join = { type: 'inner', leftRef: `${alias}.${newFk.fromColumn}`, operator: '=', rightRef: `${target.alias}.${newFk.toColumn}` };
        } else if (existingFk) {
          join = { type: 'inner', leftRef: `${existingFk.from.alias}.${existingFk.fk.fromColumn}`, operator: '=', rightRef: `${alias}.${existingFk.fk.toColumn}` };
        } else {
          const mainPk = cur[0].detail?.columns.find((c) => c.pk)?.name ?? cur[0].detail?.columns[0]?.name ?? 'id';
          const newPk = detail.columns.find((c) => c.pk)?.name ?? detail.columns[0]?.name ?? 'id';
          join = { type: 'inner', leftRef: `${cur[0].alias}.${mainPk}`, operator: '=', rightRef: `${alias}.${newPk}` };
        }
      }
      return [...cur, {
        name, alias, detail,
        selected: detail ? detail.columns.map((c) => c.name) : [],
        aggregates: {}, aliases: {}, join,
      }];
    });
  }, [session, onError]);

  // Seed the canvas with the current (or first) table once per session.
  useEffect(() => {
    if (!session || tables.length === 0) return;
    if (seededFor.current === session.id) return;
    seededFor.current = session.id;
    setCanvas([]);
    const seed = tables.some((t) => t.name === currentTable) ? currentTable : tables[0].name;
    void addTable(seed);
  }, [session, tables, currentTable, addTable]);

  const removeTable = (alias: string) => {
    setCanvas((cur) => {
      const next = cur.filter((t) => t.alias !== alias)
        .map((t, i) => (i === 0 ? { ...t, join: null } : t));
      return next;
    });
    const gone = (ref: string) => splitRef(ref).table === alias;
    setWhere((cur) => cur.filter((c) => !gone(c.ref)));
    setHaving((cur) => cur.filter((c) => !gone(c.ref)));
    setGroupBy((cur) => cur.filter((r) => !gone(r)));
    setOrderBy((cur) => cur.filter((o) => !gone(o.ref)));
  };

  const patchTable = (alias: string, patch: Partial<CanvasTable>) =>
    setCanvas((cur) => cur.map((t) => (t.alias === alias ? { ...t, ...patch } : t)));

  const request = useMemo((): QueryBuilderRequest | null => {
    if (canvas.length === 0) return null;
    const main = canvas[0];
    const seenCols = new Map<string, number>();
    for (const t of canvas) for (const c of t.selected) seenCols.set(c, (seenCols.get(c) ?? 0) + 1);
    const cond = (c: Cond): QBCondition => {
      const { table, column } = splitRef(c.ref);
      return {
        table, column, aggregate: c.aggregate, operator: c.operator,
        value: inferValue(c.value), value2: inferValue(c.value2),
        values: c.values.split(',').map((v) => inferValue(v)).filter((v) => v.value !== '' || v.kind === 'null'),
        connector: c.connector,
      };
    };
    return {
      dialect: session?.driver === 'postgres' ? 'postgres' : session?.driver ?? 'sqlite',
      schema: '', table: main.name,
      tableAlias: main.alias === main.name ? '' : main.alias,
      distinct,
      columns: canvas.flatMap((t) => t.selected.map((col) => ({
        table: t.alias, column: col,
        alias: t.aliases[col] || ((seenCols.get(col) ?? 0) > 1 ? `${t.alias}_${col}` : ''),
        aggregate: t.aggregates[col] ?? '',
      }))),
      joins: canvas.slice(1).map((t) => {
        const left = splitRef(t.join?.leftRef ?? '');
        const right = splitRef(t.join?.rightRef ?? '');
        return {
          type: t.join?.type ?? 'inner', schema: '', table: t.name,
          alias: t.alias === t.name ? '' : t.alias,
          leftTable: left.table, leftColumn: left.column,
          operator: t.join?.operator ?? '=',
          rightTable: right.table, rightColumn: right.column,
        };
      }),
      where: where.filter((c) => c.ref).map(cond),
      groupBy: groupBy.map((ref) => ({ ...splitRef(ref), alias: '', aggregate: '' })),
      having: having.filter((c) => c.ref).map(cond),
      orderBy: orderBy.filter((o) => o.ref).map((o) => ({ ...splitRef(o.ref), aggregate: o.aggregate, desc: o.desc })),
      limit, offset,
    };
  }, [canvas, distinct, where, having, groupBy, orderBy, limit, offset, session]);

  // Debounced SQL preview through the backend builder.
  useEffect(() => {
    if (!request) { setBuilt(null); return undefined; }
    const seq = ++buildSeq.current;
    const t = window.setTimeout(() => {
      const call = session
        ? api.BuildVisualQueryForSession(session.id, request)
        : api.BuildVisualQuery(request);
      void call
        .then((r) => { if (buildSeq.current === seq) { setBuilt(r); setBuildError(''); } })
        .catch((e) => { if (buildSeq.current === seq) { setBuilt(null); setBuildError(errorMessage(e)); } });
    }, 300);
    return () => window.clearTimeout(t);
  }, [request, session]);

  const run = async () => {
    if (!session || !built) return;
    setBusy(true);
    setRunError('');
    try {
      // Read-only guard: only a SELECT the classifier accepts may run.
      const cls = await api.ClassifyQuery(session.id, built.sql);
      if (cls.kind !== 'select') throw new Error('Only SELECT queries can run from the builder');
      setRunResult(await api.RunQuery(session.id, built.sql));
    } catch (e) {
      setRunError(errorMessage(e));
      setRunResult(null);
    } finally {
      setBusy(false);
    }
  };

  const save = async () => {
    if (!built) return;
    const name = saveName.trim()
      || `Builder: ${canvas.map((t) => t.name).join(' + ')}`;
    try {
      await api.SaveSavedQuery({
        id: 0, name, sql: built.sql,
        profileId: session?.profileId ?? 0, createdAt: '',
      });
      setSaveName('');
      onSavedChanged();
      onNotice(`Saved query: ${name}`);
    } catch (e) {
      onError(errorMessage(e));
    }
  };

  const condEditor = (
    label: string, list: Cond[], setList: (next: Cond[]) => void, withAggregate: boolean,
  ) => (
    <div className="qb-clause">
      <div className="toolbar wrap" style={{ marginBottom: 6 }}>
        <h4 className="section-h" style={{ margin: 0 }}>{label}</h4>
        <span className="sp" />
        <button type="button" className="btn small" disabled={!firstRef}
          onClick={() => setList([...list, newCond(firstRef)])}>
          <Icon name="plus" size={13} /> Add {label} condition
        </button>
      </div>
      {list.length === 0 && <p className="hint">No {label} conditions.</p>}
      {list.map((c, i) => {
        const patch = (p: Partial<Cond>) =>
          setList(list.map((x) => (x.id === c.id ? { ...x, ...p } : x)));
        const noValue = c.operator === 'isnull' || c.operator === 'notnull';
        return (
          <div className="qb-cond" key={c.id}>
            {i > 0 ? (
              <select aria-label={`${label} connector ${i + 1}`} value={c.connector}
                onChange={(e) => patch({ connector: e.target.value })}>
                <option value="and">AND</option><option value="or">OR</option>
              </select>
            ) : <span className="qb-cond-first">{label}</span>}
            {withAggregate && (
              <select aria-label={`${label} aggregate ${i + 1}`} value={c.aggregate}
                onChange={(e) => patch({ aggregate: e.target.value })}>
                {AGGREGATES.map((a) => <option key={a} value={a}>{a || 'no aggregate'}</option>)}
              </select>
            )}
            <select aria-label={`${label} column ${i + 1}`} value={c.ref}
              onChange={(e) => patch({ ref: e.target.value })}>
              {refs.map((r) => <option key={r} value={r}>{r}</option>)}
            </select>
            <select aria-label={`${label} operator ${i + 1}`} value={c.operator}
              onChange={(e) => patch({ operator: e.target.value })}>
              {OPERATORS.map(([v, l]) => <option key={v} value={v}>{l}</option>)}
            </select>
            {!noValue && c.operator !== 'in' && (
              <input aria-label={`${label} value ${i + 1}`} value={c.value} placeholder="value"
                onChange={(e) => patch({ value: e.target.value })} />
            )}
            {c.operator === 'between' && (
              <input aria-label={`${label} upper value ${i + 1}`} value={c.value2} placeholder="and value"
                onChange={(e) => patch({ value2: e.target.value })} />
            )}
            {c.operator === 'in' && (
              <input aria-label={`${label} values ${i + 1}`} value={c.values}
                placeholder="a, b, c" onChange={(e) => patch({ values: e.target.value })} />
            )}
            <button type="button" className="btn small danger"
              aria-label={`Remove ${label} condition ${i + 1}`}
              onClick={() => setList(list.filter((x) => x.id !== c.id))}>
              <Icon name="x" size={13} />
            </button>
          </div>
        );
      })}
    </div>
  );

  if (!session) {
    return (
      <section className="card">
        <h3><Icon name="sliders" size={15} /> Visual query builder</h3>
        <p className="muted">Connect to a SQL database first — the builder reads its schema,
          suggests JOINs from foreign keys, and generates SELECT SQL for you.</p>
      </section>
    );
  }

  const palette = tables.filter((t) =>
    !paletteSearch.trim() || t.name.toLowerCase().includes(paletteSearch.toLowerCase()));

  return (
    <section className="card qb">
      <div className="toolbar wrap">
        <h3 style={{ margin: 0 }}><Icon name="sliders" size={15} /> Visual query builder</h3>
        <span className="meta">{session.profileName} · drag tables onto the canvas or use Add</span>
        <span className="sp" />
        <label className="switch" style={{ margin: 0 }}>
          <input type="checkbox" checked={distinct}
            onChange={(e) => setDistinct(e.target.checked)} /> DISTINCT
        </label>
      </div>

      <div className="qb-layout">
        <div className="qb-palette" aria-label="Table palette">
          <input className="search" placeholder="Filter tables…" aria-label="Filter tables"
            value={paletteSearch} onChange={(e) => setPaletteSearch(e.target.value)} />
          <ul className="qb-palette-list">
            {palette.map((t) => (
              <li key={t.name} draggable
                onDragStart={(e) => {
                  e.dataTransfer.setData('text/plain', t.name);
                  e.dataTransfer.effectAllowed = 'copy';
                }}>
                <span className="qb-palette-name">
                  <Icon name="table" size={13} /> {t.name}
                  <span className="meta"> {t.type}</span>
                </span>
                <button type="button" className="btn small"
                  aria-label={`Add table ${t.name} to the builder canvas`}
                  onClick={() => void addTable(t.name)}>
                  <Icon name="plus" size={13} /> Add
                </button>
              </li>
            ))}
            {palette.length === 0 && <li className="hint">No table matches.</li>}
          </ul>
        </div>

        <div
          className={dragOver ? 'qb-canvas drag-over' : 'qb-canvas'}
          aria-label="Builder canvas — drop tables here"
          onDragOver={(e) => { e.preventDefault(); setDragOver(true); }}
          onDragLeave={() => setDragOver(false)}
          onDrop={(e) => {
            e.preventDefault();
            setDragOver(false);
            const name = e.dataTransfer.getData('text/plain');
            if (name) void addTable(name);
          }}
        >
          {canvas.length === 0 && (
            <p className="hint">Canvas is empty — add a table from the palette (drag, or the Add button).</p>
          )}
          {canvas.map((t, ti) => (
            <article className="qb-table" key={t.alias} aria-label={`Table ${t.name}`}>
              <header>
                <b>{t.name}</b>
                {t.alias !== t.name && <span className="meta"> as {t.alias}</span>}
                <span className="badge">{ti === 0 ? 'FROM' : 'JOIN'}</span>
                <span className="sp" />
                <button type="button" className="btn small danger"
                  aria-label={`Remove table ${t.alias} from the canvas`}
                  onClick={() => removeTable(t.alias)}>
                  <Icon name="x" size={13} />
                </button>
              </header>
              {ti > 0 && t.join && (
                <div className="qb-join">
                  <select aria-label={`Join type for ${t.alias}`} value={t.join.type}
                    onChange={(e) => patchTable(t.alias, { join: { ...t.join as JoinCfg, type: e.target.value } })}>
                    {JOIN_TYPES.map((j) => <option key={j} value={j}>{j.toUpperCase()} JOIN</option>)}
                  </select>
                  {t.join.type !== 'cross' && (
                    <>
                      <select aria-label={`Join left column for ${t.alias}`} value={t.join.leftRef}
                        onChange={(e) => patchTable(t.alias, { join: { ...t.join as JoinCfg, leftRef: e.target.value } })}>
                        {refs.map((r) => <option key={r} value={r}>{r}</option>)}
                      </select>
                      <select aria-label={`Join operator for ${t.alias}`} value={t.join.operator}
                        onChange={(e) => patchTable(t.alias, { join: { ...t.join as JoinCfg, operator: e.target.value } })}>
                        {['=', '<>', '<', '>', '<=', '>='].map((op) => <option key={op} value={op}>{op}</option>)}
                      </select>
                      <select aria-label={`Join right column for ${t.alias}`} value={t.join.rightRef}
                        onChange={(e) => patchTable(t.alias, { join: { ...t.join as JoinCfg, rightRef: e.target.value } })}>
                        {refs.map((r) => <option key={r} value={r}>{r}</option>)}
                      </select>
                    </>
                  )}
                  <p className="hint">Suggested from foreign-key metadata — adjust if needed.</p>
                </div>
              )}
              <ul className="qb-cols">
                {(t.detail?.columns ?? []).map((col) => {
                  const checked = t.selected.includes(col.name);
                  return (
                    <li key={col.name}>
                      <label className="qb-col-check">
                        <input type="checkbox" checked={checked}
                          aria-label={`Select ${t.alias}.${col.name}`}
                          onChange={(e) => patchTable(t.alias, {
                            selected: e.target.checked
                              ? [...t.selected, col.name]
                              : t.selected.filter((c) => c !== col.name),
                          })} />
                        <span>{col.name}{col.pk ? <> <Icon name="key" size={11} /></> : ''}</span>
                        <span className="meta">{col.type}</span>
                      </label>
                      {checked && (
                        <span className="qb-col-opts">
                          <select aria-label={`Aggregate for ${t.alias}.${col.name}`}
                            value={t.aggregates[col.name] ?? ''}
                            onChange={(e) => patchTable(t.alias, {
                              aggregates: { ...t.aggregates, [col.name]: e.target.value },
                            })}>
                            {AGGREGATES.map((a) => <option key={a} value={a}>{a || '—'}</option>)}
                          </select>
                          <input aria-label={`Alias for ${t.alias}.${col.name}`}
                            placeholder="alias" value={t.aliases[col.name] ?? ''}
                            onChange={(e) => patchTable(t.alias, {
                              aliases: { ...t.aliases, [col.name]: e.target.value },
                            })} />
                        </span>
                      )}
                    </li>
                  );
                })}
              </ul>
            </article>
          ))}
        </div>
      </div>

      {condEditor('WHERE', where, setWhere, false)}

      <div className="qb-clause">
        <h4 className="section-h" style={{ marginTop: 0 }}>GROUP BY</h4>
        <div className="qb-cond">
          <select aria-label="Group by column to add" value={groupPick || firstRef}
            onChange={(e) => setGroupPick(e.target.value)}>
            {refs.map((r) => <option key={r} value={r}>{r}</option>)}
          </select>
          <button type="button" className="btn small" disabled={!firstRef}
            onClick={() => {
              const ref = groupPick || firstRef;
              if (ref && !groupBy.includes(ref)) setGroupBy([...groupBy, ref]);
            }}>
            <Icon name="plus" size={13} /> Add GROUP BY
          </button>
          {groupBy.map((ref) => (
            <span className="badge qb-chip" key={ref}>{ref}
              <button type="button" aria-label={`Remove group by ${ref}`}
                onClick={() => setGroupBy(groupBy.filter((r) => r !== ref))}>
                <Icon name="x" size={11} />
              </button>
            </span>
          ))}
        </div>
      </div>

      {condEditor('HAVING', having, setHaving, true)}

      <div className="qb-clause">
        <div className="toolbar wrap" style={{ marginBottom: 6 }}>
          <h4 className="section-h" style={{ margin: 0 }}>ORDER BY</h4>
          <span className="sp" />
          <button type="button" className="btn small" disabled={!firstRef}
            onClick={() => setOrderBy([...orderBy, { id: ++condSeq, ref: firstRef, aggregate: '', desc: false }])}>
            <Icon name="plus" size={13} /> Add ORDER BY
          </button>
        </div>
        {orderBy.map((o, i) => {
          const patch = (p: Partial<OrderTerm>) =>
            setOrderBy(orderBy.map((x) => (x.id === o.id ? { ...x, ...p } : x)));
          return (
            <div className="qb-cond" key={o.id}>
              <select aria-label={`Order by aggregate ${i + 1}`} value={o.aggregate}
                onChange={(e) => patch({ aggregate: e.target.value })}>
                {AGGREGATES.map((a) => <option key={a} value={a}>{a || 'no aggregate'}</option>)}
              </select>
              <select aria-label={`Order by column ${i + 1}`} value={o.ref}
                onChange={(e) => patch({ ref: e.target.value })}>
                {refs.map((r) => <option key={r} value={r}>{r}</option>)}
              </select>
              <label className="switch" style={{ margin: 0 }}>
                <input type="checkbox" checked={o.desc}
                  onChange={(e) => patch({ desc: e.target.checked })} /> DESC
              </label>
              <button type="button" className="btn small danger"
                aria-label={`Remove order by ${i + 1}`}
                onClick={() => setOrderBy(orderBy.filter((x) => x.id !== o.id))}>
                <Icon name="x" size={13} />
              </button>
            </div>
          );
        })}
      </div>

      <div className="form-grid qb-limit">
        <div className="field">
          <label htmlFor="qb-limit">LIMIT (0 = none)</label>
          <input id="qb-limit" type="number" min={0} value={limit || ''}
            onChange={(e) => setLimit(Math.max(0, Number(e.target.value) || 0))} />
        </div>
        <div className="field">
          <label htmlFor="qb-offset">OFFSET</label>
          <input id="qb-offset" type="number" min={0} value={offset || ''}
            onChange={(e) => setOffset(Math.max(0, Number(e.target.value) || 0))} />
        </div>
      </div>

      <h4 className="section-h">GENERATED SQL{built ? ` (${built.dialect})` : ''}</h4>
      {buildError && <div className="error-box" role="alert">{buildError}</div>}
      {built && (
        <>
          <pre className="sql-preview" aria-label="Generated SQL">{built.sql}</pre>
          <label className="switch">
            <input type="checkbox" checked={showParams}
              onChange={(e) => setShowParams(e.target.checked)} />
            Show parameterized SQL + parameters
          </label>
          {showParams && (
            <>
              <pre className="sql-preview" aria-label="Parameterized SQL">{built.parameterizedSql}</pre>
              <p className="hint">
                Parameters: {built.params.length
                  ? built.params.map((p) => `${p.kind}:${p.value}`).join(' · ')
                  : 'none'}
              </p>
            </>
          )}
        </>
      )}
      <div className="toolbar wrap">
        <button type="button" className="btn primary" disabled={!built || busy}
          onClick={() => void run()}>
          <Icon name="play" size={13} /> {busy ? 'Running…' : 'Run (read-only)'}
        </button>
        <button type="button" className="btn" disabled={!built}
          onClick={() => built && onOpenSql(built.sql)}>
          <Icon name="code" size={14} /> Open in SQL Runner
        </button>
        <button type="button" className="btn" disabled={!built}
          onClick={() => { if (built) void copyText(built.sql).then(() => onNotice('SQL copied')); }}>
          <Icon name="copy" size={14} /> Copy SQL
        </button>
        <span className="qb-save">
          <input aria-label="Name for saved builder query" placeholder="Save as… (name)"
            value={saveName} onChange={(e) => setSaveName(e.target.value)} />
          <button type="button" className="btn" disabled={!built} onClick={() => void save()}>
            <Icon name="save" size={14} /> Save query
          </button>
        </span>
      </div>
      {runError && <div className="error-box" role="alert">{runError}</div>}
      {runResult && (
        <>
          <p className="hint" role="status">
            {runResult.rowsReturned} row{runResult.rowsReturned === 1 ? '' : 's'} · {runResult.durationMs} ms
            {runResult.truncated ? ' · truncated' : ''}
          </p>
          <div className="gridwrap">
            <table>
              <thead><tr>{runResult.columns.map((c, j) => <th key={j}>{c}</th>)}</tr></thead>
              <tbody>
                {runResult.rows.map((row, i) => (
                  <tr key={i}>{row.map((cell, j) => (
                    <td key={j}>{cell.kind === 'null'
                      ? <span className="null">NULL</span> : cellText(cell)}</td>
                  ))}</tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
    </section>
  );
}
