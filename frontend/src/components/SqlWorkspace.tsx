// Multi-tab SQL scratchpad: CodeMirror editor per active tab, run
import { EmptyState, LoadingState } from './State';
// all/selected/statement-under-cursor, per-statement results with
// grid/chart toggle, cancel, saved queries panel, history search.
//
// Session binding: the app keeps ONE live session (existing App state).
// Each query tab stores profileId; running a tab whose profile differs
// from the live session reconnects to that profile first (disconnecting
// the previous session). The tab header shows its bound profile so the
// switch is never silent.
import { Suspense, lazy, useCallback, useEffect, useRef, useState } from 'react';
import { Icon } from './Icon';
import { MoreMenu } from './MoreMenu';
import {
  api, errorMessage, isConnectionLost,
  type ClassifyResult, type ExplainResult, type IndexSuggestion, type HistoryEntry, type ParamValue,
  type Profile, type QueryParameter, type QueryTab, type SavedQuery, type SessionInfo,
  type StatementResult, type TableInfo, type TxState,
} from '../lib/api';
import SqlEditor, { jsIndexToRuneOffset, type SqlEditorHandle } from './SqlEditor';
import { ResultChart, numericColumns } from './Chart';
import { ClassifyModal } from './editing';
const AIPanel = lazy(() => import('./phase6').then((m) => ({ default: m.AIPanel })));
const ExplainPanel = lazy(() => import('./phase6').then((m) => ({ default: m.ExplainPanel })));
const SuggestionCard = lazy(() => import('./phase7').then((m) => ({ default: m.SuggestionCard })));
const QueryDiffView = lazy(() => import('./v080').then((m) => ({ default: m.QueryDiffView })));
const WorkspacePanel = lazy(() => import('./groupc').then((m) => ({ default: m.WorkspacePanel })));

const DEFAULT_SQL =
  "-- Orders per day\nSELECT date(created_at) AS day, COUNT(*) AS orders, SUM(total) AS revenue\nFROM orders\nGROUP BY day ORDER BY day DESC LIMIT 7;";

let tabSeq = 0;
let runSeq = 0;
/** One execution's results, kept as its own result tab (newest last,
 *  capped per query tab) so runs can be compared without re-running. */
interface ResultRun {
  id: string;
  label: string;
  at: string;
  statements: StatementResult[];
}
const MAX_RESULT_RUNS = 10;
const newTab = (profileId: number, sql = ''): QueryTab => ({
  id: `tab-${Date.now()}-${++tabSeq}`,
  title: `Query ${tabSeq}`,
  sql,
  profileId,
});

function CellText({ cell }: { cell: { kind: string; value: string; preview?: string; size?: number } }) {
  if (cell.kind === 'null') return <span className="null">NULL</span>;
  if (cell.kind === 'bytes') return <span className="blob">{cell.preview}… ({cell.size} B)</span>;
  return <span title={cell.preview ? cell.value : undefined}>{cell.preview ?? cell.value}</span>;
}

const RESULT_PAGE_SIZE = 50;

function StatementView({
  stmt, onExport, onExplain,
}: {
  stmt: StatementResult;
  onExport(sql: string): void;
  onExplain(sql: string): void;
}) {
  const [view, setView] = useState<'grid' | 'chart'>('grid');
  const [sortCol, setSortCol] = useState(-1);
  const [sortDesc, setSortDesc] = useState(false);
  const [filter, setFilter] = useState('');
  const [page, setPage] = useState(0);
  const [hidden, setHidden] = useState<Record<number, boolean>>({});
  const [copied, setCopied] = useState('');
  const r = stmt.result;
  const canChart = Boolean(r && r.columns.length > 0 && numericColumns(r.columns, r.rows).length > 0);

  const copyText = async (text: string, label: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(label);
      window.setTimeout(() => setCopied(''), 1600);
    } catch { /* clipboard unavailable */ }
  };

  const visibleCols = r ? r.columns.map((_, j) => j).filter((j) => !hidden[j]) : [];
  let rows = r ? [...r.rows] : [];
  if (filter.trim()) {
    const q = filter.trim().toLowerCase();
    rows = rows.filter((row) => row.some((c) => c.value.toLowerCase().includes(q)));
  }
  if (sortCol >= 0) {
    rows.sort((a, b) => {
      const av = a[sortCol]?.value ?? '';
      const bv = b[sortCol]?.value ?? '';
      const an = Number(av); const bn = Number(bv);
      const cmp = av !== '' && bv !== '' && !Number.isNaN(an) && !Number.isNaN(bn)
        ? an - bn
        : av.localeCompare(bv, undefined, { numeric: true });
      return sortDesc ? -cmp : cmp;
    });
  }
  const pageCount = Math.max(1, Math.ceil(rows.length / RESULT_PAGE_SIZE));
  const safePage = Math.min(page, pageCount - 1);
  const pageRows = rows.slice(safePage * RESULT_PAGE_SIZE, (safePage + 1) * RESULT_PAGE_SIZE);

  return (
    <div className={stmt.error ? 'stmt-result error' : 'stmt-result'}>
      <div className="toolbar" style={{ marginBottom: 6 }}>
        <span className="badge result-grid-badge">Result Grid #{stmt.index + 1}</span>
        <code className="stmt-sql stmt-preview">{stmt.sql.replace(/\s+/g, ' ').trim().slice(0, 100)}</code>
        <span className="sp" />
        {r && (
          <span className="meta">
            {r.kind} · {r.durationMs} ms ·{' '}
            {r.routedTo === 'transaction' && (
              <span className="pill stage" title="Ran inside this tab's open transaction">transaction</span>
            )}
            {r.routedTo && r.routedTo !== 'primary' && r.routedTo !== 'transaction' && (
              <span className="pill replica" title={r.routingNote ?? 'This read ran on the replica'}>
                {r.routedTo.replace('replica:', 'replica · ')}
              </span>
            )}
            {r.routingNote && <span title={r.routingNote}>replica fallback · </span>}
            {r.columns.length > 0
              ? `${r.rowsReturned} rows${r.truncated ? ' (truncated)' : ''}`
              : `${r.rowsAffected} affected`}
          </span>
        )}
        {canChart && (
          <>
            <button aria-pressed={view === 'grid'} className={view === 'grid' ? 'btn small primary' : 'btn small'} onClick={() => setView('grid')}>Grid</button>
            <button aria-pressed={view === 'chart'} className={view === 'chart' ? 'btn small primary' : 'btn small'} onClick={() => setView('chart')}>Chart</button>
          </>
        )}
        {r && r.columns.length > 0 && (
          <button className="btn small" onClick={() => onExport(stmt.sql)}><Icon name="download" size={15} /> Export</button>
        )}
        <button className="btn small" onClick={() => onExplain(stmt.sql)} title="Explain plan for this statement">
          <Icon name="search" size={15} /> Explain
        </button>
      </div>
      {stmt.error && <div className="error-box" role="alert"><Icon name="x" size={14} className="danger" /> Statement {stmt.index + 1} failed: {stmt.error}</div>}
      {r && r.columns.length > 0 && view === 'grid' && (
        <div className="toolbar result-tools" style={{ marginBottom: 6 }}>
          <input className="search" placeholder="Filter result rows…"
            aria-label="Filter result rows" value={filter}
            onChange={(e) => { setFilter(e.target.value); setPage(0); }} />
          <details className="col-vis">
            <summary className="btn small">Columns</summary>
            <div className="col-vis-menu">
              {r.columns.map((c, j) => (
                <label key={j} className="check-label">
                  <input type="checkbox" checked={!hidden[j]}
                    onChange={(e) => setHidden((cur) => ({ ...cur, [j]: !e.target.checked }))} />
                  {c}
                </label>
              ))}
            </div>
          </details>
          <span className="meta">
            {rows.length} row(s){filter ? ' after filter' : ''}
            {copied ? ` · copied ${copied}` : ' · click a cell to copy it'}
          </span>
          <span className="sp" />
          <button type="button" className="btn small" disabled={safePage <= 0}
            onClick={() => setPage(safePage - 1)}>Prev</button>
          <span className="meta">Page {safePage + 1} / {pageCount}</span>
          <button type="button" className="btn small" disabled={safePage >= pageCount - 1}
            onClick={() => setPage(safePage + 1)}>Next</button>
        </div>
      )}
      {r && r.columns.length > 0 && (view === 'chart' && canChart ? (
        <ResultChart columns={r.columns} rows={r.rows} />
      ) : (
        <div className="gridwrap">
          <table>
            <thead><tr>
              {visibleCols.map((j) => (
                <th key={j}>
                  <button type="button" className="th-sort"
                    aria-label={`Sort by ${r.columns[j]}`}
                    title="Sort result rows"
                    onClick={() => {
                      if (sortCol === j) setSortDesc((v) => !v);
                      else { setSortCol(j); setSortDesc(false); }
                      setPage(0);
                    }}>
                    {r.columns[j]}
                    {sortCol === j && <Icon name={sortDesc ? 'arrow-down' : 'arrow-up'} size={11} />}
                  </button>
                </th>
              ))}
              <th aria-label="Row actions" />
            </tr></thead>
            <tbody>
              {pageRows.map((row, i) => (
                <tr key={safePage * RESULT_PAGE_SIZE + i}>
                  {visibleCols.map((j) => (
                    <td key={j}>
                      <button type="button" className="cell-copy"
                        title="Copy cell value"
                        aria-label={`Copy cell ${r.columns[j]} row ${safePage * RESULT_PAGE_SIZE + i + 1}`}
                        onClick={() => void copyText(row[j]?.kind === 'null' ? '' : row[j]?.value ?? '', 'cell')}>
                        <CellText cell={row[j]} />
                      </button>
                    </td>
                  ))}
                  <td>
                    <button type="button" className="btn small" title="Copy row (tab-separated)"
                      aria-label={`Copy row ${safePage * RESULT_PAGE_SIZE + i + 1}`}
                      onClick={() => void copyText(
                        visibleCols.map((j) => (row[j]?.kind === 'null' ? '' : row[j]?.value ?? '')).join('\t'),
                        'row')}>
                      <Icon name="copy" size={13} />
                    </button>
                  </td>
                </tr>
              ))}
              {pageRows.length === 0 && (
                <tr><td colSpan={visibleCols.length + 1} className="hint">No rows match.</td></tr>
              )}
            </tbody>
          </table>
        </div>
      ))}
      {r && r.columns.length > 0 && (
        <p className="hint" style={{ marginTop: 4 }}>
          Result grid is read-only here — edit rows in Data Studio, where every change
          goes through the structured preview → confirm → transaction flow.
        </p>
      )}
      {r && r.columns.length === 0 && !stmt.error && (
        <p className="hint"><Icon name="check" size={14} className="ok" /> {r.rowsAffected} row(s) affected</p>
      )}
    </div>
  );
}

export interface SqlWorkspaceProps {
  session: SessionInfo | null;
  profiles: Profile[];
  tables: TableInfo[];
  columnsByTable: Record<string, string[]>;
  savedQueries: SavedQuery[];
  dark: boolean;
  vimMode?: boolean;
  onEnsureSession(profileId: number): Promise<SessionInfo | null>;
  onSavedChanged(): void;
  onSchemaChanged(sess: SessionInfo): void;
  onExportQuery(sql: string): void;
  onActivate(): void;
  onError(msg: string): void;
  onNotice(msg: string): void;
  /** Connection dropped mid-run: App shows the reconnect banner. */
  onConnLost?(msg: string): void;
}

export default function SqlWorkspace(props: SqlWorkspaceProps) {
  const { session, profiles, tables, columnsByTable, savedQueries, dark, vimMode } = props;
  const [tabs, setTabs] = useState<QueryTab[]>([]);
  const [activeId, setActiveId] = useState('');
  const [runs, setRuns] = useState<Record<string, ResultRun[]>>({});
  const [activeRun, setActiveRun] = useState<Record<string, string>>({});
  const [runningId, setRunningId] = useState('');
  const [history, setHistory] = useState<HistoryEntry[]>([]);
  const [historyQuery, setHistoryQuery] = useState('');
  const [savedSearch, setSavedSearch] = useState('');
  const [saveName, setSaveName] = useState('');
  const [renamingId, setRenamingId] = useState('');
  const [classifyState, setClassifyState] = useState<{ classify: ClassifyResult; sql: string } | null>(null);
  const [explainState, setExplainState] = useState<{
    tabId: string; sql: string; analyze: boolean; busy: boolean;
    result: ExplainResult | null; error: string;
    suggestions: IndexSuggestion[]; sessionId: string; readOnly: boolean;
  } | null>(null);
  const [showAI, setShowAI] = useState(false);
  // Studio Phase 3: per-tab transaction state + parameter prompt.
  const [txByTab, setTxByTab] = useState<Record<string, TxState>>({});
  const [txBusy, setTxBusy] = useState(false);
  const [paramPrompt, setParamPrompt] = useState<{
    sql: string;
    params: QueryParameter[];
    values: Record<string, { value: string; type: string; isNull: boolean }>;
  } | null>(null);
  const [showDiff, setShowDiff] = useState(false);
  const editorRef = useRef<SqlEditorHandle | null>(null);
  const restoredRef = useRef(false);
  const persistTimer = useRef<number | undefined>(undefined);
  const pendingRunRef = useRef<string>('');
  const pendingParamsRef = useRef<ParamValue[]>([]);
  const propsRef = useRef(props);
  propsRef.current = props;

  const active = tabs.find((t) => t.id === activeId) ?? tabs[0];
  const activeProfile = profiles.find((p) => p.id === active?.profileId);
  const driver = activeProfile?.driver ?? session?.driver ?? 'sqlite';
  const running = runningId !== '' && runningId === active?.id;

  // Restore tabs once.
  useEffect(() => {
    void (async () => {
      let restored: QueryTab[] = [];
      try {
        restored = await api.GetQueryTabs();
      } catch {
        restored = [];
      }
      if (!restored || restored.length === 0) {
        restored = [newTab(propsRef.current.session?.profileId ?? 0, DEFAULT_SQL)];
      }
      tabSeq = Math.max(tabSeq, restored.length);
      setTabs(restored);
      setActiveId(restored[0].id);
      restoredRef.current = true;
    })();
  }, []);

  // Persist tabs debounced on edit.
  useEffect(() => {
    if (!restoredRef.current || tabs.length === 0) return;
    window.clearTimeout(persistTimer.current);
    persistTimer.current = window.setTimeout(() => {
      void api.SaveQueryTabs(tabs).catch(() => { /* best-effort */ });
    }, 500);
  }, [tabs]);

  const refreshHistory = useCallback(async (q: string) => {
    try {
      setHistory(await api.SearchHistory(q, 50));
    } catch {
      try { setHistory(await api.ListHistory(50)); } catch { /* best-effort */ }
    }
  }, []);

  useEffect(() => { void refreshHistory(''); }, [refreshHistory]);

  useEffect(() => {
    const t = window.setTimeout(() => void refreshHistory(historyQuery), 250);
    return () => window.clearTimeout(t);
  }, [historyQuery, refreshHistory]);

  const updateTab = useCallback((id: string, patch: Partial<QueryTab>) => {
    setTabs((cur) => cur.map((t) => (t.id === id ? { ...t, ...patch } : t)));
  }, []);

  const addTab = useCallback((sql = '') => {
    const tab = newTab(propsRef.current.session?.profileId ?? 0, sql);
    setTabs((cur) => [...cur, tab]);
    setActiveId(tab.id);
    propsRef.current.onActivate();
    return tab;
  }, []);

  const closeTab = useCallback((id: string) => {
    const tx = txByTab[id];
    if (tx?.active) {
      const ok = window.confirm(
        `This tab has an open transaction on ${tx.profileName} (${tx.statements} statement(s)). ` +
        'Closing the tab rolls it back. Continue?');
      if (!ok) return;
      void api.RollbackTransaction(tx.sessionId, id).catch(() => { /* auto-rollback on disconnect covers it */ });
      setTxByTab((cur) => {
        const next = { ...cur };
        delete next[id];
        return next;
      });
    }
    setTabs((cur) => {
      const idx = cur.findIndex((t) => t.id === id);
      const next = cur.filter((t) => t.id !== id);
      if (next.length === 0) {
        const fresh = newTab(propsRef.current.session?.profileId ?? 0, '');
        setActiveId(fresh.id);
        return [fresh];
      }
      setActiveId((curActive) =>
        curActive === id ? next[Math.min(idx, next.length - 1)].id : curActive);
      return next;
    });
    setRuns((cur) => {
      const next = { ...cur };
      delete next[id];
      return next;
    });
    setActiveRun((cur) => {
      const next = { ...cur };
      delete next[id];
      return next;
    });
  }, [txByTab]);

  const insertSql = useCallback((sql: string) => {
    propsRef.current.onActivate();
    setTabs((cur) => {
      const tab = cur.find((t) => t.id === activeId) ?? cur[0];
      if (!tab) return cur;
      if (!tab.sql.trim()) {
        return cur.map((t) => (t.id === tab.id ? { ...t, sql } : t));
      }
      // Append in a new tab would lose context; insert at cursor instead.
      window.setTimeout(() => editorRef.current?.insertAtCursor('\n' + sql), 0);
      return cur;
    });
  }, [activeId]);

  const saveCurrent = useCallback(async (nameOverride?: string) => {
    const tab = tabs.find((t) => t.id === activeId) ?? tabs[0];
    if (!tab || !tab.sql.trim()) {
      propsRef.current.onError('Nothing to save — the query tab is empty');
      return;
    }
    const derived = tab.sql.split('\n').map((l) => l.replace(/^--\s*/, '').trim()).find(Boolean)?.slice(0, 48) ?? tab.title;
    const name = (nameOverride ?? saveName).trim() || derived;
    try {
      await api.SaveSavedQuery({
        id: 0, name, sql: tab.sql,
        profileId: tab.profileId || propsRef.current.session?.profileId || 0,
        createdAt: '',
      });
      setSaveName('');
      propsRef.current.onSavedChanged();
      propsRef.current.onNotice(`Saved query: ${name}`);
    } catch (e) {
      propsRef.current.onError(errorMessage(e));
    }
  }, [tabs, activeId, saveName]);

  // Global shortcut events dispatched by App.
  useEffect(() => {
    const onNew = (e: Event) => addTab(String((e as CustomEvent).detail ?? ''));
    const onClose = () => { if (activeId) closeTab(activeId); };
    const onSave = () => { propsRef.current.onActivate(); void saveCurrent(); };
    const onInsert = (e: Event) => insertSql(String((e as CustomEvent).detail ?? ''));
    window.addEventListener('dbqb:new-query-tab', onNew);
    window.addEventListener('dbqb:close-query-tab', onClose);
    window.addEventListener('dbqb:save-query', onSave);
    window.addEventListener('dbqb:insert-sql', onInsert);
    return () => {
      window.removeEventListener('dbqb:new-query-tab', onNew);
      window.removeEventListener('dbqb:close-query-tab', onClose);
      window.removeEventListener('dbqb:save-query', onSave);
      window.removeEventListener('dbqb:insert-sql', onInsert);
    };
  }, [addTab, closeTab, saveCurrent, insertSql, activeId]);

  const appendRun = useCallback((tabId: string, statements: StatementResult[]) => {
    const run: ResultRun = {
      id: `run-${Date.now()}-${++runSeq}`,
      label: `Run ${runSeq}`,
      at: new Date().toLocaleTimeString(),
      statements,
    };
    setRuns((cur) => ({
      ...cur,
      [tabId]: [...(cur[tabId] ?? []), run].slice(-MAX_RESULT_RUNS),
    }));
    setActiveRun((cur) => ({ ...cur, [tabId]: run.id }));
  }, []);

  const refreshTx = useCallback(async (sess: SessionInfo | null, tabId: string) => {
    if (!sess || !tabId) return;
    try {
      const state = await api.GetTransactionState(sess.id, tabId);
      setTxByTab((cur) => ({ ...cur, [tabId]: state }));
    } catch { /* session gone: state cleared by session effect */ }
  }, []);

  const execute = useCallback(async (
    sess: SessionInfo, tab: QueryTab, sqlText: string, params: ParamValue[] = [],
  ) => {
    setRunningId(tab.id);
    propsRef.current.onError('');
    try {
      const out = await api.RunQueryTabParams(sess.id, tab.id, sqlText, params, tab.timeoutSec ?? 0);
      // Backend error statements carry a zero QueryResult (null slices).
      const normalized = (out ?? []).map((stmt) => ({
        ...stmt,
        error: stmt.error ?? '',
        result: stmt.result
          ? { ...stmt.result, columns: stmt.result.columns ?? [], rows: stmt.result.rows ?? [] }
          : null,
      }));
      for (const stmt of normalized) {
        if (stmt.error && isConnectionLost(stmt.error)) {
          propsRef.current.onConnLost?.(stmt.error);
          const verb = stmt.sql.replace(/^\s*(--[^\n]*\n\s*)*/,'').trimStart().split(/\s+/)[0]?.toLowerCase();
          if (['insert','update','delete','drop','alter','truncate','create','replace','merge'].includes(verb)) {
            stmt.error += ' — Connection lost during this write: the result is unknown and it was NOT retried automatically. Reconnect and verify before running it again.';
          }
        }
      }
      appendRun(tab.id, normalized);
      propsRef.current.onSchemaChanged(sess);
    } catch (e) {
      if (isConnectionLost(e)) propsRef.current.onConnLost?.(errorMessage(e));
      appendRun(tab.id, [{ index: 0, sql: sqlText, result: null, error: errorMessage(e) }]);
    } finally {
      setRunningId('');
      void refreshHistory(historyQuery);
      void refreshTx(sess, tab.id);
    }
  }, [refreshHistory, historyQuery, appendRun, refreshTx]);

  /** Live session for the active tab, reconnecting to its profile if needed. */
  const ensureSessionForTab = useCallback(async (tab: QueryTab): Promise<SessionInfo | null> => {
    let sess = propsRef.current.session;
    if (!sess || (tab.profileId !== 0 && sess.profileId !== tab.profileId)) {
      const targetId = tab.profileId || sess?.profileId || 0;
      if (!targetId) {
        propsRef.current.onError('Connect to a database first (Connections tab).');
        return null;
      }
      sess = await propsRef.current.onEnsureSession(targetId);
      if (!sess) return null; // App already reported the connect error
    }
    if (tab.profileId === 0) updateTab(tab.id, { profileId: sess.profileId });
    return sess;
  }, [updateTab]);

  const run = useCallback(async (sqlText: string) => {
    const tab = tabs.find((t) => t.id === activeId) ?? tabs[0];
    if (!tab) return;
    if (!sqlText.trim()) {
      propsRef.current.onError('Nothing to run — write some SQL first');
      return;
    }
    const sess = await ensureSessionForTab(tab);
    if (!sess) return;
    // Safety classify each statement; confirm before destructive ones.
    // Read-only sessions skip the modal — backend rejection is the message.
    try {
      let spans: { sql: string }[] = [{ sql: sqlText }];
      try {
        const split = await api.SplitSQL(sess.id, sqlText);
        if (split && split.length > 0) spans = split;
      } catch { /* fall back to whole text */ }
      if (!sess.readOnly) {
        for (const span of spans) {
          const classify = await api.ClassifyQuery(sess.id, span.sql);
          if (classify.needsConfirm) {
            pendingRunRef.current = sqlText;
            pendingParamsRef.current = [];
            setClassifyState({ classify, sql: span.sql });
            return;
          }
        }
      }
    } catch (e) {
      propsRef.current.onError(`Could not classify statement, not running it: ${errorMessage(e)}`);
      return;
    }
    await maybePromptParams(sess, tab, sqlText);
  }, [tabs, activeId, execute, ensureSessionForTab]);

  /** Prompt for :name / ? parameters, then execute with bound values.
   *  Values bind as driver arguments — never interpolated. */
  const maybePromptParams = useCallback(async (
    sess: SessionInfo, tab: QueryTab, sqlText: string, presetParams?: ParamValue[],
  ) => {
    if (presetParams) {
      await execute(sess, tab, sqlText, presetParams);
      return;
    }
    let detected: QueryParameter[] = [];
    try {
      detected = await api.DetectStatementParameters(sqlText);
    } catch { detected = []; }
    if (!detected || detected.length === 0) {
      await execute(sess, tab, sqlText);
      return;
    }
    const values: Record<string, { value: string; type: string; isNull: boolean }> = {};
    for (const param of detected) {
      values[param.name] = { value: param.defaultValue ?? '', type: param.type || 'text', isNull: false };
    }
    setParamPrompt({ sql: sqlText, params: detected, values });
  }, [execute]);

  /** Preset run with declared parameter types (groupc WorkspacePanel). */
  const runWithParams = useCallback(async (sqlText: string, params: ParamValue[]) => {
    const tab = tabs.find((t) => t.id === activeId) ?? tabs[0];
    if (!tab) return;
    const sess = await ensureSessionForTab(tab);
    if (!sess) return;
    if (!sess.readOnly) {
      try {
        const split = await api.SplitSQL(sess.id, sqlText);
        for (const span of split ?? [{ sql: sqlText }]) {
          const classify = await api.ClassifyQuery(sess.id, span.sql);
          if (classify.needsConfirm) {
            pendingRunRef.current = sqlText;
            pendingParamsRef.current = params;
            setClassifyState({ classify, sql: span.sql });
            return;
          }
        }
      } catch (e) {
        propsRef.current.onError(`Could not classify statement, not running it: ${errorMessage(e)}`);
        return;
      }
    }
    await execute(sess, tab, sqlText, params);
  }, [tabs, activeId, execute, ensureSessionForTab]);

  /** Selected text, else the statement under the cursor, else whole tab. */
  const currentStatement = useCallback(async (): Promise<string> => {
    const tab = tabs.find((t) => t.id === activeId) ?? tabs[0];
    if (!tab) return '';
    const selection = editorRef.current?.getSelection() ?? '';
    if (selection.trim()) return selection;
    const sess = propsRef.current.session;
    const { doc, index } = editorRef.current?.getCursor() ?? { doc: tab.sql, index: tab.sql.length };
    if (sess) {
      try {
        const spans = await api.SplitSQL(sess.id, doc);
        if (spans && spans.length > 0) {
          // Backend spans are rune offsets; convert cursor JS index -> runes.
          const cursorRunes = jsIndexToRuneOffset(doc, index);
          const span = spans.find((s) => cursorRunes >= s.start && cursorRunes <= s.end)
            ?? spans[spans.length - 1];
          return span.sql;
        }
      } catch { /* fall through to whole tab */ }
    }
    return doc;
  }, [tabs, activeId]);

  const runStatementUnderCursor = useCallback(async () => {
    await run(await currentStatement());
  }, [run, currentStatement]);

  const explainCurrent = useCallback(async (analyze: boolean, sqlOverride?: string) => {
    const tab = tabs.find((t) => t.id === activeId) ?? tabs[0];
    if (!tab) return;
    const sqlText = sqlOverride ?? (await currentStatement());
    if (!sqlText.trim()) {
      propsRef.current.onError('Nothing to explain — write some SQL first');
      return;
    }
    const sess = await ensureSessionForTab(tab);
    if (!sess) return;
    setExplainState((cur) => ({
      tabId: tab.id, sql: sqlText, analyze, busy: true,
      result: cur?.tabId === tab.id ? cur.result : null, error: '',
      suggestions: cur?.tabId === tab.id ? cur.suggestions : [],
      sessionId: sess.id, readOnly: sess.readOnly,
    }));
    try {
      const advice = await api.ExplainWithAdvice(sess.id, sqlText, analyze);
      setExplainState({
        tabId: tab.id, sql: sqlText, analyze, busy: false,
        result: { ...advice.explain, warnings: advice.explain.warnings ?? [] },
        suggestions: advice.suggestions ?? [],
        sessionId: sess.id, readOnly: sess.readOnly, error: '',
      });
    } catch (e) {
      setExplainState({
        tabId: tab.id, sql: sqlText, analyze, busy: false,
        result: null, suggestions: [], sessionId: sess.id,
        readOnly: sess.readOnly, error: errorMessage(e),
      });
    }
  }, [tabs, activeId, currentStatement, ensureSessionForTab]);

  const openAI = useCallback(async () => {
    const tab = tabs.find((t) => t.id === activeId) ?? tabs[0];
    if (!tab) return;
    propsRef.current.onActivate();
    const sess = await ensureSessionForTab(tab);
    if (sess) setShowAI(true);
  }, [tabs, activeId, ensureSessionForTab]);

  // Ctrl+Enter outside the editor (App dispatches; editor handles its own).
  // Palette actions for explain / AI arrive the same way.
  useEffect(() => {
    const onRun = () => void runStatementUnderCursor();
    const onExplain = () => { propsRef.current.onActivate(); void explainCurrent(false); };
    const onAI = () => void openAI();
    window.addEventListener('dbqb:run-statement', onRun);
    window.addEventListener('dbqb:explain-query', onExplain);
    window.addEventListener('dbqb:ask-ai', onAI);
    return () => {
      window.removeEventListener('dbqb:run-statement', onRun);
      window.removeEventListener('dbqb:explain-query', onExplain);
      window.removeEventListener('dbqb:ask-ai', onAI);
    };
  }, [runStatementUnderCursor, explainCurrent, openAI]);

  // Transaction state follows the active tab + live session; a
  // reconnect/disconnect auto-rolls-back backend-side, so re-read it
  // whenever either changes (never show another tab's state).
  const activeTabId = active?.id ?? '';
  const liveSessionId = session?.id ?? '';
  useEffect(() => {
    if (!activeTabId) return;
    if (!liveSessionId) {
      setTxByTab((cur) => {
        if (!cur[activeTabId]?.active) return cur;
        const next = { ...cur };
        delete next[activeTabId];
        return next;
      });
      return;
    }
    void refreshTx(session, activeTabId);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [activeTabId, liveSessionId]);

  const txAction = useCallback(async (action: 'begin' | 'commit' | 'rollback') => {
    const tab = tabs.find((t) => t.id === activeId) ?? tabs[0];
    if (!tab) return;
    setTxBusy(true);
    try {
      const sess = await ensureSessionForTab(tab);
      if (!sess) return;
      const state = action === 'begin'
        ? await api.BeginTransaction(sess.id, tab.id)
        : action === 'commit'
          ? await api.CommitTransaction(sess.id, tab.id)
          : await api.RollbackTransaction(sess.id, tab.id);
      setTxByTab((cur) => ({ ...cur, [tab.id]: state }));
      propsRef.current.onNotice(
        action === 'begin'
          ? `Transaction started on ${state.profileName} — statements in this tab run inside it`
          : action === 'commit'
            ? `Transaction committed on ${state.profileName}`
            : `Transaction rolled back on ${state.profileName}`);
      propsRef.current.onSchemaChanged(sess);
    } catch (e) {
      propsRef.current.onError(errorMessage(e));
      const sess = propsRef.current.session;
      if (sess) void refreshTx(sess, tab.id);
    } finally {
      setTxBusy(false);
    }
  }, [tabs, activeId, ensureSessionForTab, refreshTx]);

  if (!active) return <LoadingState skeleton label="Loading query tabs…" />;

  const tabRuns = runs[active.id] ?? [];
  const activeRunId = activeRun[active.id] ?? tabRuns[tabRuns.length - 1]?.id ?? '';
  const tabResults = tabRuns.find((r) => r.id === activeRunId)?.statements ?? [];
  const failedAt = tabResults.findIndex((r) => r.error);
  const filteredSaved = savedQueries.filter((q) =>
    !savedSearch.trim()
    || q.name.toLowerCase().includes(savedSearch.toLowerCase())
    || q.sql.toLowerCase().includes(savedSearch.toLowerCase()));

  return (
    <section>
      <div className="query-tabs-wrap">
      <div className="query-tabs" role="toolbar" aria-label="Query tabs (arrow keys move)"
        onKeyDown={(e) => {
          if (!['ArrowRight', 'ArrowLeft', 'Home', 'End'].includes(e.key)) return;
          const items = [...e.currentTarget.querySelectorAll<HTMLElement>('[data-query-tab]')];
          const idx = items.indexOf(document.activeElement as HTMLElement);
          if (idx < 0) return;
          e.preventDefault();
          const next = e.key === 'Home' ? 0
            : e.key === 'End' ? items.length - 1
            : (idx + (e.key === 'ArrowRight' ? 1 : -1) + items.length) % items.length;
          items[next].focus(); items[next].click();
        }}>
        {tabs.map((t) => (
          <div
            key={t.id}
            className={t.id === active.id ? 'query-tab on' : 'query-tab'}
            title={`${t.title} · ${profiles.find((p) => p.id === t.profileId)?.name ?? 'no profile bound'}`}
          >
            {renamingId === t.id ? (
              <input
                className="tab-rename" defaultValue={t.title} autoFocus aria-label="Rename query tab"
                onBlur={(e) => { updateTab(t.id, { title: e.target.value.trim() || t.title }); setRenamingId(''); }}
                onKeyDown={(e) => { if (e.key === 'Enter') (e.target as HTMLInputElement).blur(); }}
              />
            ) : (
              <button type="button" data-query-tab="" aria-current={t.id === active.id ? 'true' : undefined}
                tabIndex={t.id === active.id ? 0 : -1}
                className="query-tab-main"
                aria-label={`${t.title} query tab`}
                onClick={() => setActiveId(t.id)}
                onDoubleClick={() => setRenamingId(t.id)}
                onKeyDown={(e) => { if (e.key === 'F2') { e.preventDefault(); setRenamingId(t.id); } }}
                title="Double-click or F2 to rename">
                <span>{t.title}</span>
                <span className="meta">
                  {profiles.find((p) => p.id === t.profileId)?.name ?? 'unbound'}
                  {profiles.find((p) => p.id === t.profileId)?.readOnly && (
                    <> <Icon name="lock" size={10} /> RO</>
                  )}
                  {txByTab[t.id]?.active && (
                    <span className="pill stage" title="Open transaction in this tab">TX</span>
                  )}
                </span>
              </button>
            )}
            <button
              className="tab-close" title="Close tab (Ctrl+W)" aria-label={`Close query tab ${t.title}`}
              onClick={() => closeTab(t.id)}
            ><Icon name="x" size={14} /></button>
          </div>
        ))}
      </div>
        <button className="btn small" onClick={() => addTab()} title="New query tab (Ctrl+T)"><Icon name="plus" size={14} /> Tab</button>
      </div>

      <div className="toolbar sql-toolbar" role="toolbar" aria-label="SQL editor toolbar">
        <span className="toolbar-group-label">Connection</span>
        <label className="meta">
          <select
            className="pagesize" value={active.profileId}
            onChange={(e) => {
              if (txByTab[active.id]?.active) {
                props.onError('Commit or roll back this tab\'s open transaction before rebinding it to another connection');
                return;
              }
              updateTab(active.id, { profileId: Number(e.target.value) });
            }}
            title="This tab is bound to one connection; switching tabs never retargets it. Running reconnects to the bound profile if needed (one live session at a time)."
          >
            <option value={0}>(bind on first run)</option>
            {profiles.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}{p.readOnly ? ' (read-only)' : ''} · {p.color === 'prod' ? 'PROD' : p.color === 'staging' ? 'STAGING' : 'LOCAL'}
              </option>
            ))}
          </select>
        </label>
        {activeProfile?.readOnly && (
          <span className="pill prod" title="Read-only connection — writes and write transactions are refused">
            <Icon name="lock" size={11} /> READ-ONLY
          </span>
        )}
        <span className="meta">
          {session
            ? `live: ${session.profileName}${active.profileId && active.profileId !== session.profileId ? ' — running this tab reconnects to its bound connection' : ''}`
            : 'not connected'}
        </span>
        <label className="meta" title="Per-tab statement timeout in seconds (0 = profile/settings default; capped by the profile timeout)">
          Timeout (s)
          <input type="number" min={0} max={3600} className="timeout-input"
            aria-label="Per-tab query timeout seconds"
            value={active.timeoutSec ?? ''}
            placeholder={String(activeProfile?.queryTimeoutSec ?? 30)}
            onChange={(e) => updateTab(active.id, {
              timeoutSec: Math.max(0, Math.min(3600, Number(e.target.value) || 0)),
            })} />
        </label>
        <span className="sp" />
        <span className="toolbar-group-label">Execute</span>
        <button className="btn" disabled={explainState?.busy} onClick={() => void explainCurrent(false)}
          title="Explain plan for the selected / current statement (does not execute it)">
          <Icon name="search" size={15} /> Explain
        </button>
        <MoreMenu groups={[
          { label: 'Run', items: [
            { label: 'Run selected text', icon: 'play', disabled: running, action: () => void run(editorRef.current?.getSelection() || '') },
            { label: 'Run statement under cursor', icon: 'play', hint: 'Ctrl+Enter', disabled: running, action: () => void runStatementUnderCursor() },
          ] },
          { label: 'Help write SQL', items: [
            { label: 'Format SQL', icon: 'sparkles', disabled: !active.sql.trim(),
              action: () => void api.FormatAndLint(active.sql).then((r) => {
                updateTab(active.id, { sql: r.formatted });
                props.onNotice(r.warnings.length
                  ? `Formatted \u00b7 ${r.warnings.length} lint warning${r.warnings.length === 1 ? '' : 's'}: ${r.warnings.map((w) => w.rule).join(', ')}`
                  : 'Formatted \u00b7 no lint warnings');
              }).catch((e) => props.onError(errorMessage(e))) },
            { label: 'Ask AI for SQL', icon: 'sparkles', hint: 'schema only', action: () => void openAI() },
            { label: showDiff ? 'Hide result diff' : 'Diff results', icon: 'compare', checked: showDiff,
              action: () => setShowDiff((v) => !v) },
          ] },
          { label: 'Transaction', items: [
            { label: 'Begin transaction', icon: 'layers',
              disabled: txBusy || running || Boolean(activeProfile?.readOnly) || Boolean(txByTab[active.id]?.active),
              reason: activeProfile?.readOnly ? 'Read-only connection' : txByTab[active.id]?.active ? 'Already open' : undefined,
              action: () => void txAction('begin') },
          ] },
        ]} />
        <button className="btn primary run-btn" disabled={running} onClick={() => void run(active.sql)}
          title="Run all statements (Ctrl+Enter runs the statement under the cursor)">
          <Icon name="play" size={14} /> Run all <span className="kbd-key">Ctrl Enter</span>
        </button>
        {running && (
          <button className="btn danger" onClick={() => void api.CancelQuery(active.id).catch(() => {})}>
            <Icon name="stop" size={12} /> Cancel
          </button>
        )}
      </div>

      {txByTab[active.id]?.active && (
      <div className="toolbar tx-bar" aria-label="Transaction controls">
        <span className="meta"><Icon name="layers" size={14} /> Transaction</span>
        {txByTab[active.id]?.active ? (
          <>
            <span className="pill stage" role="status">
              OPEN on {txByTab[active.id].profileName} · {txByTab[active.id].statements} statement(s)
              {txByTab[active.id].startedAt
                ? ` · since ${new Date(txByTab[active.id].startedAt ?? '').toLocaleTimeString()}` : ''}
            </span>
            <button type="button" className="btn small primary" disabled={txBusy || running}
              onClick={() => void txAction('commit')}>
              <Icon name="check" size={14} /> Commit
            </button>
            <button type="button" className="btn small danger" disabled={txBusy || running}
              onClick={() => void txAction('rollback')}>
              <Icon name="undo" size={14} /> Rollback
            </button>
          </>
        ) : null}
        <span className="hint tx-note">
          {activeProfile?.readOnly
            ? 'Read-only connection: write transactions are refused (backend + session lock).'
            : (txByTab[active.id]?.note
              ?? 'Statements run inside the transaction until commit/rollback; closing the tab, disconnecting or reconnecting rolls back.')}
        </span>
      </div>
      )}

      {showDiff && (
        <div style={{ marginBottom: 12 }}>
          <Suspense fallback={<p className="hint" role="status">Loading query diff…</p>}>
            <QueryDiffView
              key={`${active.id}:${active.profileId}`}
              profiles={profiles}
              session={session}
              initialProfileId={active.profileId || session?.profileId || 0}
              initialSql={active.sql}
              resultColumns={tabResults.find((r) => r.result?.columns.length)?.result?.columns ?? []}
            />
          </Suspense>
        </div>
      )}

      <SqlEditor
        ref={editorRef}
        value={active.sql}
        onChange={(sql) => updateTab(active.id, { sql })}
        onRun={() => void runStatementUnderCursor()}
        driver={driver}
        dark={dark}
        vimMode={vimMode}
        schema={columnsByTable}
        tables={tables.map((t) => t.name)}
      />
      <p className="hint" style={{ marginTop: 6 }}>
        Ctrl+Enter run · Ctrl+S save · Ctrl+T new tab · Ctrl+F find/replace · Ctrl+/ comment · fold gutter · :name / ? parameters prompt and bind · tabs auto-restore
      </p>

      {tabRuns.length > 0 && (
        <div style={{ marginTop: 12 }}>
          <div className="result-tabs" role="tablist" aria-label="Result tabs">
            <span className="meta">Results:</span>
            {tabRuns.map((r) => {
              const rows = r.statements.reduce((n, st) => n + (st.result?.rowsReturned ?? 0), 0);
              const ms = r.statements.reduce((n, st) => n + (st.result?.durationMs ?? 0), 0);
              const failed = r.statements.some((st) => st.error);
              return (
                <span key={r.id} className={r.id === activeRunId ? 'result-tab on' : 'result-tab'}>
                  <button type="button" role="tab" aria-selected={r.id === activeRunId}
                    title={`${r.at} · ${r.statements.length} statement(s) · ${rows} rows · ${ms} ms${failed ? ' · failed' : ''}`}
                    onClick={() => setActiveRun((cur) => ({ ...cur, [active.id]: r.id }))}>
                    {failed ? <Icon name="x" size={11} className="danger" /> : null}
                    {r.label} <span className="meta">{r.at} · {ms} ms</span>
                  </button>
                  <button type="button" aria-label={`Close ${r.label}`}
                    onClick={() => {
                      setRuns((cur) => ({
                        ...cur,
                        [active.id]: (cur[active.id] ?? []).filter((x) => x.id !== r.id),
                      }));
                      setActiveRun((cur) => {
                        if (cur[active.id] !== r.id) return cur;
                        const rest = tabRuns.filter((x) => x.id !== r.id);
                        return { ...cur, [active.id]: rest[rest.length - 1]?.id ?? '' };
                      });
                    }}>
                    <Icon name="x" size={11} />
                  </button>
                </span>
              );
            })}
            {tabRuns.length > 1 && (
              <button className="btn small" onClick={() => {
                setRuns((cur) => ({ ...cur, [active.id]: tabRuns.slice(-1) }));
              }}>Keep latest only</button>
            )}
          </div>
        </div>
      )}
      {tabResults.length > 0 && (
        <div style={{ marginTop: 12 }}>
          {failedAt >= 0 && tabResults.length > 1 && (
            <div className="warn-banner">
              <Icon name="warn" size={15} className="warn" /> Stopped on error at statement {failedAt + 1} — later statements were not run.
            </div>
          )}
          {tabResults.map((stmt) => (
            <StatementView
              key={`${active.id}-${stmt.index}-${stmt.sql.slice(0, 40)}`}
              stmt={stmt}
              onExport={props.onExportQuery}
              onExplain={(sql) => void explainCurrent(false, sql)}
            />
          ))}
        </div>
      )}

      {explainState && explainState.tabId === active.id && (
        <div style={{ marginTop: 12 }}>
          {explainState.error && (
            <div className="error-box" role="alert">
              <Icon name="x" size={14} className="danger" /> Explain failed: {explainState.error}
              <button className="btn small" style={{ marginLeft: 10 }} onClick={() => setExplainState(null)}><Icon name="x" size={14} /></button>
            </div>
          )}
          {explainState.busy && !explainState.result && <p className="hint">Explaining…</p>}
          {explainState.result && (
            <ExplainPanel
              result={explainState.result}
              analyze={explainState.analyze}
              busy={explainState.busy}
              onToggleAnalyze={(next) => void explainCurrent(next, explainState.sql)}
              onClose={() => setExplainState(null)}
            />
          )}
          {explainState.result && explainState.suggestions.length > 0 && (
            <div style={{ marginTop: 10 }}>
              <h3 className="section-h">INDEX ADVISOR</h3>
              {explainState.suggestions.map((suggestion) => (
                <Suspense key={suggestion.indexName} fallback={null}><SuggestionCard suggestion={suggestion}
                  sessionId={explainState.sessionId} readOnly={explainState.readOnly}
                  onApplied={() => propsRef.current.onNotice(`Index ${suggestion.indexName} created`)} /></Suspense>
              ))}
            </div>
          )}
        </div>
      )}

      <Suspense fallback={<LoadingState skeleton label="Loading query workspace…" />}>
        <WorkspacePanel
          profileId={active.profileId || session?.profileId || 0}
          currentSql={active.sql}
          onInsert={insertSql}
          onRun={(sql) => void run(sql)}
          onRunParams={(sql, params) => void runWithParams(sql, params)}
          getSessionId={async () => {
            const sess = await ensureSessionForTab(active);
            return sess?.id ?? null;
          }}
          onError={props.onError}
          onNotice={props.onNotice}
        />
      </Suspense>

      <div className="sql-panels">
        <div className="card">
          <h3>Saved queries</h3>
          <div className="url-row" style={{ marginBottom: 8 }}>
            <input value={saveName} placeholder="Name for current tab query…" aria-label="Name for current tab query"
              onChange={(e) => setSaveName(e.target.value)}
              onKeyDown={(e) => { if (e.key === 'Enter') void saveCurrent(); }} />
            <button className="btn" onClick={() => void saveCurrent()}><Icon name="save" size={15} /> Save current</button>
          </div>
          <input className="search" style={{ width: '100%', marginBottom: 8 }}
            placeholder="Search saved…" aria-label="Search saved queries" value={savedSearch}
            onChange={(e) => setSavedSearch(e.target.value)} />
          {filteredSaved.length === 0 && <EmptyState compact icon="save" title="No saved queries" hint="Save the current query and it will appear here for one-click reuse." />}
          {filteredSaved.map((q) => (
            <div key={q.id} className="history-row" title={q.sql}>
              <button
                className="btn small" title={q.pinned ? 'Unpin' : 'Pin'} aria-label={`${q.pinned ? 'Unpin' : 'Pin'} saved query ${q.name}`} aria-pressed={q.pinned}
                onClick={() => void api.SaveSavedQuery({ ...q, pinned: !q.pinned })
                  .then(() => props.onSavedChanged())
                  .catch((e) => props.onError(errorMessage(e)))}
              >{q.pinned ? <Icon name="pin" size={14} /> : <Icon name="map-pin" size={14} />}</button>
              <button type="button" className="saved-main" title="Insert saved query into the editor" onClick={() => insertSql(q.sql)}>
                <b>{q.name}</b>
                <code>{q.sql.replace(/\s+/g, ' ').slice(0, 70)}</code>
              </button>
              <button
                className="btn small danger" title="Delete saved query" aria-label={`Delete saved query ${q.name}`}
                onClick={() => void api.DeleteSavedQuery(q.id)
                  .then(() => props.onSavedChanged())
                  .catch((e) => props.onError(errorMessage(e)))}
              ><Icon name="trash" size={14} /></button>
            </div>
          ))}
        </div>

        <div className="card">
          <h3>History</h3>
          <input className="search" style={{ width: '100%', marginBottom: 8 }}
            placeholder="Search history…" aria-label="Search history" value={historyQuery}
            onChange={(e) => setHistoryQuery(e.target.value)} />
          {history.length === 0 && <EmptyState compact icon="history" title="No history matches" hint="Queries you run on this connection will appear here." />}
          {history.map((h) => (
            <button type="button" key={h.id} className="history-row" onClick={() => insertSql(h.sql)}
              title={h.error || `Insert into editor · ${h.createdAt}`}>
              <span className={h.success ? 'ok' : 'fail'} aria-hidden="true">{h.success ? <Icon name="check" size={13} className="ok" /> : <Icon name="x" size={13} className="danger" />}</span>
              <code>{h.sql.replace(/\s+/g, ' ').slice(0, 80)}</code>
              <span className="meta">{h.kind} · {h.durationMs} ms</span>
            </button>
          ))}
        </div>
      </div>

      {showAI && session && (
        <Suspense fallback={null}><AIPanel
          sessionId={session.id}
          onInsert={(sql) => insertSql(sql)}
          onRun={(sql) => void run(sql)}
          onClose={() => setShowAI(false)}
        /></Suspense>
      )}

      {paramPrompt && (
        <div className="modal-backdrop" role="presentation"
          onClick={(e) => { if (e.target === e.currentTarget) setParamPrompt(null); }}>
          <div className="modal" role="dialog" aria-modal="true" style={{ padding: 16 }}
            aria-label="Query parameters">
            <h3>Query parameters — {activeProfile?.name ?? session?.profileName ?? 'bound connection'}
              {activeProfile?.readOnly ? ' (read-only)' : ''}</h3>
            <p className="hint">
              Values bind as driver parameters — they are never interpolated into the
              SQL text, and never written to history or the audit log.
            </p>
            {paramPrompt.params.map((param) => {
              const entry = paramPrompt.values[param.name];
              const setEntry = (patch: Partial<{ value: string; type: string; isNull: boolean }>) =>
                setParamPrompt((cur) => cur && ({
                  ...cur,
                  values: { ...cur.values, [param.name]: { ...cur.values[param.name], ...patch } },
                }));
              return (
                <div key={param.name} className="param-row">
                  <label htmlFor={`param-${param.name}`}>
                    <code>{param.name.startsWith('?') ? param.name : `:${param.name}`}</code>
                  </label>
                  <select aria-label={`Type of parameter ${param.name}`} value={entry.type}
                    onChange={(e) => setEntry({ type: e.target.value })}>
                    <option value="text">text</option>
                    <option value="number">number</option>
                    <option value="bool">bool</option>
                    <option value="date">date</option>
                  </select>
                  <input id={`param-${param.name}`} value={entry.value} disabled={entry.isNull}
                    placeholder={entry.type === 'date' ? 'YYYY-MM-DD' : 'value'}
                    onChange={(e) => setEntry({ value: e.target.value })} />
                  <label className="check-label">
                    <input type="checkbox" checked={entry.isNull}
                      onChange={(e) => setEntry({ isNull: e.target.checked })} /> NULL
                  </label>
                </div>
              );
            })}
            <div className="toolbar" style={{ marginTop: 12 }}>
              <span className="sp" />
              <button type="button" className="btn" onClick={() => setParamPrompt(null)}>Cancel</button>
              <button type="button" className="btn primary" onClick={() => {
                const prompt = paramPrompt;
                setParamPrompt(null);
                void (async () => {
                  const sess = await ensureSessionForTab(active);
                  if (!sess) return;
                  const params: ParamValue[] = prompt.params.map((param) => {
                    const entry = prompt.values[param.name];
                    const positional = param.name.startsWith('?');
                    return {
                      name: positional ? param.name : param.name,
                      position: positional ? Number(param.name.slice(1)) : 0,
                      type: entry.type, value: entry.value, isNull: entry.isNull,
                    };
                  });
                  await execute(sess, active, prompt.sql, params);
                })();
              }}>
                <Icon name="play" size={13} /> Run with bound parameters
              </button>
            </div>
          </div>
        </div>
      )}

      {classifyState && (
        <ClassifyModal
          classify={classifyState.classify}
          sql={classifyState.sql}
          onConfirm={() => {
            const sqlText = pendingRunRef.current;
            const presetParams = pendingParamsRef.current;
            setClassifyState(null);
            const tab = tabs.find((t) => t.id === activeId) ?? tabs[0];
            if (tab) {
              void (async () => {
                const sess = await ensureSessionForTab(tab);
                if (!sess) return;
                if (presetParams.length > 0) await execute(sess, tab, sqlText, presetParams);
                else await maybePromptParams(sess, tab, sqlText);
              })();
            }
          }}
          onCancel={() => setClassifyState(null)}
        />
      )}
    </section>
  );
}
