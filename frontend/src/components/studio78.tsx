// Database Engineering Studio Phases 7+8 UI pieces: bulk row editing
// (Data Studio) and the Performance Analyzer panels (bottlenecks,
// explain box, index drill-down). Recommendations are evidence +
// copy-only SQL — nothing here executes DDL automatically.
import { useState } from 'react';
import { Icon } from './Icon';
import {
  api, errorMessage,
  type CellValue, type ColumnInfo, type ExplainAdvice,
  type IndexAnalysis, type PerfAnalysis, type PerfBottleneck,
} from '../lib/api';
import { ModalShell } from './modals';
import { copyText } from './editing';
import { ExplainPanel } from './phase6';

// ------------------------------------------------------------------
// Phase 7: bulk edit selected rows. Values become pending changes in
// the grid (SQL preview -> confirm -> transaction -> affected-row
// verification), exactly like inline cell edits — never direct SQL.
// ------------------------------------------------------------------
export function BulkEditModal({
  table, columns, selectedCount, onApply, onClose,
}: {
  table: string;
  columns: ColumnInfo[];
  selectedCount: number;
  onApply(column: ColumnInfo, value: CellValue): void;
  onClose(): void;
}) {
  const editable = columns.filter((c) => !c.pk);
  const [columnName, setColumnName] = useState(editable[0]?.name ?? '');
  const [value, setValue] = useState('');
  const [setNull, setSetNull] = useState(false);
  const column = editable.find((c) => c.name === columnName);
  return (
    <ModalShell
      title={`Bulk edit ${selectedCount} selected row${selectedCount === 1 ? '' : 's'} — ${table}`}
      onClose={onClose}
      footer={(
        <>
          <button className="btn" onClick={onClose}>Cancel</button>
          <span className="sp" />
          <button
            className="btn primary" disabled={!column}
            onClick={() => {
              if (column) onApply(column, { isNull: setNull, value: setNull ? '' : value });
            }}
          >
            Stage {selectedCount} pending change{selectedCount === 1 ? '' : 's'}
          </button>
        </>
      )}
    >
      <p className="hint">
        The same value is staged as a pending change on every selected row.
        Nothing runs yet: review the SQL preview, confirm, and the apply
        runs in one transaction with affected-row verification.
      </p>
      <div className="form-grid">
        <div className="field">
          <label htmlFor="bulk-column">Column</label>
          <select id="bulk-column" value={columnName}
            onChange={(e) => setColumnName(e.target.value)}>
            {editable.map((c) => (
              <option key={c.name} value={c.name}>{c.name} ({c.type})</option>
            ))}
          </select>
        </div>
        <div className="field">
          <label htmlFor="bulk-value">New value</label>
          <input id="bulk-value" value={value} disabled={setNull}
            onChange={(e) => setValue(e.target.value)}
            placeholder={column ? `value for ${column.name}` : ''} />
        </div>
      </div>
      <label className="switch">
        <input type="checkbox" checked={setNull}
          onChange={(e) => setSetNull(e.target.checked)} />
        Set NULL instead
      </label>
      {column?.notNull && setNull && (
        <div className="warn-banner" role="alert">
          <Icon name="warn" size={14} className="warn" /> {column.name} is NOT NULL —
          the apply will fail and roll back. Pick a value instead.
        </div>
      )}
    </ModalShell>
  );
}

// ------------------------------------------------------------------
// Phase 8: bottleneck list (evidence-ranked, copy-only SQL).
// ------------------------------------------------------------------
export function BottleneckList({ items, onNotice }: {
  items: PerfBottleneck[];
  onNotice(msg: string): void;
}) {
  if (items.length === 0) {
    return (
      <p className="hint">
        No bottlenecks from the measured data — either the database is
        healthy, or this driver does not report the signals above
        (see the capability list). Nothing is guessed.
      </p>
    );
  }
  return (
    <ol className="bottleneck-list">
      {items.map((b) => (
        <li key={b.id} className={`bottleneck sev-${b.severity}`}>
          <div className="toolbar wrap" style={{ margin: 0 }}>
            <span className={`badge sev-badge-${b.severity}`}>{b.severity}</span>
            <strong>{b.title}</strong>
            {b.table && <span className="badge">{b.table}</span>}
          </div>
          <p className="meta" style={{ margin: '4px 0' }}>
            <strong>Evidence:</strong> {b.evidence}
          </p>
          <p className="meta" style={{ margin: '4px 0' }}>{b.recommendation}</p>
          {b.sql && (
            <div className="toolbar wrap" style={{ margin: '4px 0 0' }}>
              <code className="stmt-sql stmt-preview">{b.sql}</code>
              <button
                className="btn small"
                onClick={() => void copyText(b.sql ?? '')
                  .then((ok) => onNotice(ok
                    ? 'Recommendation SQL copied — review it before running; nothing was executed.'
                    : 'Copy failed — select the SQL text manually.'))}
              >
                <Icon name="copy" size={13} /> Copy SQL (review first)
              </button>
            </div>
          )}
        </li>
      ))}
    </ol>
  );
}

// ------------------------------------------------------------------
// Phase 8: explain box inside Performance (plan tree + cost bars +
// seq-scan analysis + copy-only index recommendations).
// ------------------------------------------------------------------
export function PerfExplainBox({ sessionId, onNotice }: {
  sessionId: string;
  onNotice(msg: string): void;
}) {
  const [sql, setSql] = useState('');
  const [analyze, setAnalyze] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [advice, setAdvice] = useState<ExplainAdvice | null>(null);

  const run = async (nextAnalyze: boolean) => {
    if (!sql.trim()) { setError('Write a SELECT statement to explain first.'); return; }
    setBusy(true); setError('');
    try {
      setAdvice(await api.ExplainWithAdvice(sessionId, sql, nextAnalyze));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div>
      <div className="field">
        <label htmlFor="perf-explain-sql">Statement to explain (SELECT)</label>
        <textarea
          id="perf-explain-sql" rows={3} value={sql} spellCheck={false}
          placeholder="SELECT * FROM orders WHERE city = 'Yangon'"
          onChange={(e) => setSql(e.target.value)}
        />
      </div>
      <div className="toolbar wrap">
        <button className="btn primary" disabled={busy} onClick={() => void run(analyze)}>
          <Icon name="gauge" size={14} /> {busy ? 'Explaining…' : 'Explain'}
        </button>
        <label className="switch" style={{ margin: 0 }}
          title="EXPLAIN ANALYZE actually executes the query (PostgreSQL/MySQL; SQLite/Oracle fall back to the estimated plan)">
          <input type="checkbox" checked={analyze}
            onChange={(e) => setAnalyze(e.target.checked)} />
          Analyze — actually executes the query
        </label>
      </div>
      {error && <div className="error-box" role="alert">{error}</div>}
      {advice && (
        <>
          <ExplainPanel
            result={advice.explain}
            analyze={analyze}
            busy={busy}
            onToggleAnalyze={(next) => { setAnalyze(next); void run(next); }}
            onClose={() => setAdvice(null)}
          />
          <p className="meta">
            Plan: {advice.analysis.nodeCount} nodes
            {advice.analysis.costliest && <> · costliest {advice.analysis.costliest} (cost {advice.analysis.maxCost.toFixed(2)})</>}
            {advice.analysis.totalActualMs > 0 && <> · actual {advice.analysis.totalActualMs.toFixed(2)} ms</>}
            {' '}· {advice.analysis.seqScans.length} sequential/full scan{advice.analysis.seqScans.length === 1 ? '' : 's'}
          </p>
          {advice.analysis.notes.map((n) => <p key={n} className="hint">{n}</p>)}
          <BottleneckList items={advice.analysis.bottlenecks} onNotice={onNotice} />
        </>
      )}
    </div>
  );
}

// ------------------------------------------------------------------
// Phase 8: per-table index drill-down (usage where the catalog
// reports it, duplicate/redundant flags, copy-only suggestions).
// ------------------------------------------------------------------
export function IndexDrilldown({ sessionId, table, onNotice }: {
  sessionId: string;
  table: string;
  onNotice(msg: string): void;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [analysis, setAnalysis] = useState<IndexAnalysis | null>(null);

  const load = async () => {
    setBusy(true); setError('');
    try {
      setAnalysis(await api.AnalyzeIndexes(sessionId, table));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  if (!analysis && !busy && !error) {
    return (
      <button className="btn small" onClick={() => void load()}
        title={`Index usage, duplicates and suggestions for ${table}`}>
        <Icon name="zap" size={13} /> Indexes
      </button>
    );
  }
  return (
    <div className="index-drilldown">
      {busy && <p className="hint" role="status">Reading index catalog for {table}…</p>}
      {error && <div className="error-box" role="alert">{error}</div>}
      {analysis && (
        <>
          {analysis.indexes.length === 0 && (
            <p className="hint">No indexes on {table}.</p>
          )}
          {analysis.indexes.length > 0 && (
            <div className="table-scroll"><table className="mini-table">
              <thead><tr><th>Index</th><th>Columns</th><th>Scans</th><th>Flags</th></tr></thead>
              <tbody>
                {analysis.indexes.map((ix) => (
                  <tr key={ix.name}>
                    <td>{ix.name}{ix.unique ? ' (unique)' : ''}</td>
                    <td>{ix.columns.join(', ')}</td>
                    <td>{ix.hasScans ? ix.scans.toLocaleString() : 'n/a'}</td>
                    <td>
                      {ix.unused && <span className="badge notedit">unused</span>}{' '}
                      {ix.duplicate && <span className="badge notedit">duplicate/redundant</span>}
                      {ix.note && <div className="meta">{ix.note}</div>}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table></div>
          )}
          {analysis.notes.map((n) => <p key={n} className="hint">{n}</p>)}
          {analysis.suggestions.map((s) => (
            <div key={s.indexName} className="toolbar wrap">
              <span className="meta">{s.reason} {s.benefit}</span>
              <code className="stmt-sql stmt-preview">{s.sql}</code>
              <button className="btn small"
                onClick={() => void copyText(s.sql)
                  .then((ok) => onNotice(ok
                    ? 'Index SQL copied — review it before running; nothing was created.'
                    : 'Copy failed — select the SQL text manually.'))}>
                <Icon name="copy" size={13} /> Copy SQL (review first)
              </button>
            </div>
          ))}
        </>
      )}
    </div>
  );
}

// ------------------------------------------------------------------
// Phase 8: analyzer header sections (query-time stats + capability
// subset) rendered above the existing dashboard cards.
// ------------------------------------------------------------------
export function PerfAnalysisSections({ analysis, onNotice }: {
  analysis: PerfAnalysis;
  onNotice(msg: string): void;
}) {
  const q = analysis.queryStats;
  return (
    <>
      <h4 className="section-h">BOTTLENECKS — RANKED BY EVIDENCE</h4>
      <p className="hint">
        Recommendations only, each with the measured numbers behind it.
        Suggested SQL is copy-only for your review — this app never
        creates an index automatically.
      </p>
      <BottleneckList items={analysis.bottlenecks} onNotice={onNotice} />

      <h4 className="section-h">QUERY EXECUTION TIME ({q.source.toUpperCase()})</h4>
      <div className="stat-cards">
        <div className="stat-card"><span className="stat-num">{q.count.toLocaleString()}</span><span className="meta">queries recorded</span></div>
        <div className="stat-card"><span className="stat-num">{Math.round(q.avgMs)} ms</span><span className="meta">average</span></div>
        <div className="stat-card"><span className="stat-num">{Math.round(q.p95Ms)} ms</span><span className="meta">p95</span></div>
        <div className="stat-card"><span className="stat-num">{Math.round(q.maxMs).toLocaleString()} ms</span><span className="meta">slowest</span></div>
        <div className="stat-card"><span className="stat-num">{q.errors}</span><span className="meta">errors</span></div>
      </div>
      {q.slowestSql && <p className="meta">Slowest: <code className="stmt-sql stmt-preview">{q.slowestSql}</code></p>}
      <p className="hint">{q.note}</p>

      <h4 className="section-h">WHAT THIS DRIVER REPORTS</h4>
      <ul className="capability-list">
        {analysis.capabilities.map((c) => <li key={c}>{c}</li>)}
      </ul>
    </>
  );
}
