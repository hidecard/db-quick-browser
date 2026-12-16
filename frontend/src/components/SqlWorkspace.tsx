// Multi-tab SQL scratchpad: CodeMirror editor per active tab, run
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
import {
  api, errorMessage, isConnectionLost,
  type ClassifyResult, type ExplainResult, type IndexSuggestion, type HistoryEntry, type Profile, type QueryTab,
  type SavedQuery, type SessionInfo, type StatementResult, type TableInfo,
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

function StatementView({
  stmt, onExport, onExplain,
}: {
  stmt: StatementResult;
  onExport(sql: string): void;
  onExplain(sql: string): void;
}) {
  const [view, setView] = useState<'grid' | 'chart'>('grid');
  const r = stmt.result;
  const canChart = Boolean(r && r.columns.length > 0 && numericColumns(r.columns, r.rows).length > 0);
  return (
    <div className={stmt.error ? 'stmt-result error' : 'stmt-result'}>
      <div className="toolbar" style={{ marginBottom: 6 }}>
        <span className="badge">#{stmt.index + 1}</span>
        <code className="stmt-sql stmt-preview">{stmt.sql.replace(/\s+/g, ' ').trim().slice(0, 100)}</code>
        <span className="sp" />
        {r && (
          <span className="meta">
            {r.kind} · {r.durationMs} ms ·{' '}
            {r.routedTo && r.routedTo !== 'primary' && (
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
            <button className={view === 'grid' ? 'btn small primary' : 'btn small'} onClick={() => setView('grid')}>Grid</button>
            <button className={view === 'chart' ? 'btn small primary' : 'btn small'} onClick={() => setView('chart')}>Chart</button>
          </>
        )}
        {r && r.columns.length > 0 && (
          <button className="btn small" onClick={() => onExport(stmt.sql)}><Icon name="download" size={15} /> Export</button>
        )}
        <button className="btn small" onClick={() => onExplain(stmt.sql)} title="Explain plan for this statement">
          <Icon name="search" size={15} /> Explain
        </button>
      </div>
      {stmt.error && <div className="error-box"><Icon name="x" size={14} className="danger" /> Statement {stmt.index + 1} failed: {stmt.error}</div>}
      {r && r.columns.length > 0 && (view === 'chart' && canChart ? (
        <ResultChart columns={r.columns} rows={r.rows} />
      ) : (
        <div className="gridwrap">
          <table>
            <thead><tr>{r.columns.map((c, j) => <th key={j}>{c}</th>)}</tr></thead>
            <tbody>
              {r.rows.map((row, i) => (
                <tr key={i}>{row.map((cell, j) => <td key={j}><CellText cell={cell} /></td>)}</tr>
              ))}
            </tbody>
          </table>
        </div>
      ))}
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
  const [showDiff, setShowDiff] = useState(false);
  const editorRef = useRef<SqlEditorHandle | null>(null);
  const restoredRef = useRef(false);
  const persistTimer = useRef<number | undefined>(undefined);
  const pendingRunRef = useRef<string>('');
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
  }, []);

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

  const execute = useCallback(async (sess: SessionInfo, tab: QueryTab, sqlText: string) => {
    setRunningId(tab.id);
    propsRef.current.onError('');
    try {
      const out = await api.RunQueryTab(sess.id, tab.id, sqlText);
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
    }
  }, [refreshHistory, historyQuery, appendRun]);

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
            setClassifyState({ classify, sql: span.sql });
            return;
          }
        }
      }
    } catch (e) {
      propsRef.current.onError(`Could not classify statement, not running it: ${errorMessage(e)}`);
      return;
    }
    await execute(sess, tab, sqlText);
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

  if (!active) return <p className="hint">Loading query tabs…</p>;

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
                  {profiles.find((p) => p.id === t.profileId)?.name ?? '—'}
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

      <div className="toolbar">
        <label className="meta">Profile
          <select
            className="pagesize" value={active.profileId}
            onChange={(e) => updateTab(active.id, { profileId: Number(e.target.value) })}
            title="This tab runs against this profile (reconnects on run if needed — one live session at a time)"
          >
            <option value={0}>(current session)</option>
            {profiles.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
          </select>
        </label>
        <span className="meta">
          {session
            ? `live: ${session.profileName}${active.profileId && active.profileId !== session.profileId ? ' — running this tab will reconnect' : ''}`
            : 'not connected'}
        </span>
        <span className="sp" />
        <button className="btn" disabled={explainState?.busy} onClick={() => void explainCurrent(false)}
          title="Explain plan for the selected / current statement (does not execute it)">
          <Icon name="search" size={15} /> Explain
        </button>
        <button className="btn" aria-pressed={showDiff}
          onClick={() => setShowDiff((v) => !v)}
          title="Diff this query result against another SELECT (added = source only)">
          <Icon name="compare" size={15} /> Diff results
        </button>
        <button className="btn" onClick={() => void openAI()}
          title="Ask AI for SQL (schema names/types only — never row data)">
          <Icon name="sparkles" size={15} /> Ask AI
        </button>
        <button className="btn" disabled={!active.sql.trim()}
          title="Format SQL and show lint warnings (Explore, Format & lint)"
          aria-label="Format SQL"
          onClick={() => void api.FormatAndLint(active.sql).then((r) => {
            updateTab(active.id, { sql: r.formatted });
            props.onNotice(r.warnings.length
              ? `Formatted · ${r.warnings.length} lint warning${r.warnings.length === 1 ? '' : 's'}: ${r.warnings.map((w) => w.rule).join(', ')}`
              : 'Formatted · no lint warnings');
          }).catch((e) => props.onError(errorMessage(e)))}>
          <Icon name="sparkles" size={15} /> Format
        </button>
        <button className="btn" disabled={running} onClick={() => void run(editorRef.current?.getSelection() || '')}
          title="Run selected text">
          <Icon name="play" size={13} /> Selected
        </button>
        <button className="btn" disabled={running} onClick={() => void runStatementUnderCursor()}
          title="Run statement under cursor (Ctrl+Enter)">
          <Icon name="play" size={13} /> Statement
        </button>
        <button className="btn primary run-btn" disabled={running} onClick={() => void run(active.sql)}
          title="Run all statements (Ctrl+Enter runs the statement under the cursor)">
          <Icon name="play" size={14} /> Run all <span className="kbd-key">Ctrl ↵</span>
        </button>
        {running && (
          <button className="btn danger" onClick={() => void api.CancelQuery(active.id).catch(() => {})}>
            <Icon name="stop" size={12} /> Cancel
          </button>
        )}
      </div>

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
        Ctrl+Enter run · Ctrl+S save · Ctrl+T new tab · Ctrl+Shift+F search all tables · tabs auto-restore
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
            <div className="error-box">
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

      <Suspense fallback={<p className="hint" role="status">Loading query workspace…</p>}>
        <WorkspacePanel
          profileId={active.profileId || session?.profileId || 0}
          currentSql={active.sql}
          onInsert={insertSql}
          onRun={(sql) => void run(sql)}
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
          {filteredSaved.length === 0 && <p className="hint">No saved queries.</p>}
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
          {history.length === 0 && <p className="hint">No history matches.</p>}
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

      {classifyState && (
        <ClassifyModal
          classify={classifyState.classify}
          sql={classifyState.sql}
          onConfirm={() => {
            const sqlText = pendingRunRef.current;
            setClassifyState(null);
            const sess = propsRef.current.session;
            const tab = tabs.find((t) => t.id === activeId) ?? tabs[0];
            if (sess && tab) void execute(sess, tab, sqlText);
          }}
          onCancel={() => setClassifyState(null)}
        />
      )}
    </section>
  );
}
