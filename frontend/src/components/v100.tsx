// v0.10 Explore section: cross-database reads — SQLite ATTACH
// (schema-qualified browsing/query, attached files read-only)
// and federated in-memory joins between two profiles with an
// honest row cap, progress, cancel and CSV/JSON export.
import { useCallback, useEffect, useState } from 'react';
import { Icon } from './Icon';
import {
  api, errorMessage, onProgress,
  type AttachedDB, type Cell, type FederatedJoinRequest,
  type FederatedJoinResult, type Profile, type QueryResult,
  type SessionInfo, type TableInfo,
} from '../lib/api';

function ErrBox({ error }: { error: string }) {
  if (!error) return null;
  return <div className="error-box" role="alert">{error}</div>;
}

function CellText({ cell }: { cell: Cell }) {
  if (cell.kind === 'null') return <span className="null">NULL</span>;
  return <span>{cell.preview ?? cell.value}</span>;
}

function ResultTable({ columns, rows }: { columns: string[]; rows: Cell[][] }) {
  if (columns.length === 0) return <p className="hint">No columns.</p>;
  return (
    <div className="table-scroll">
      <table className="mini-table">
        <thead>
          <tr>{columns.map((c, i) => <th key={i}>{c}</th>)}</tr>
        </thead>
        <tbody>
          {rows.map((row, i) => (
            <tr key={i}>
              {row.map((cell, j) => <td key={j}><CellText cell={cell} /></td>)}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

const sqlProfiles = (profiles: Profile[]): Profile[] =>
  profiles.filter((p) => p.driver !== 'redis' && p.driver !== 'mongodb');

export function CrossDbSection({ profiles, session, onNotice, onError }: {
  profiles: Profile[];
  session: SessionInfo | null;
  onNotice(msg: string): void;
  onError(msg: string): void;
}) {
  const [attached, setAttached] = useState<AttachedDB[]>([]);
  const [aliasTables, setAliasTables] = useState<Record<string, TableInfo[]>>({});
  const [path, setPath] = useState('');
  const [alias, setAlias] = useState('aux');
  const [crossSql, setCrossSql] = useState(
    'SELECT * FROM main.users JOIN aux.users ON aux.users.id = main.users.id LIMIT 20');
  const [crossResult, setCrossResult] = useState<QueryResult | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const candidates = sqlProfiles(profiles);
  const [leftId, setLeftId] = useState(0);
  const [rightId, setRightId] = useState(0);
  const [leftTable, setLeftTable] = useState('users');
  const [rightTable, setRightTable] = useState('users');
  const [leftSql, setLeftSql] = useState('');
  const [rightSql, setRightSql] = useState('');
  const [leftKey, setLeftKey] = useState('id');
  const [rightKey, setRightKey] = useState('id');
  const [joinType, setJoinType] = useState('inner');
  const [cap, setCap] = useState(10000);
  const [joinResult, setJoinResult] = useState<FederatedJoinResult | null>(null);
  const [joinBusy, setJoinBusy] = useState(false);
  const [progress, setProgress] = useState('');

  useEffect(() => {
    if (!leftId && candidates[0]) setLeftId(session?.profileId || candidates[0].id);
    if (!rightId && candidates[0]) setRightId(candidates[0].id);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [candidates.length, session?.profileId]);

  const refreshAttached = useCallback(async () => {
    if (!session || session.driver !== 'sqlite') return;
    try {
      const list = await api.CrossListAttached(session.id);
      setAttached(list);
      const tables: Record<string, TableInfo[]> = {};
      for (const item of list) {
        tables[item.alias] = await api.CrossListTables(session.id, item.alias);
      }
      setAliasTables(tables);
    } catch (e) {
      setError(errorMessage(e));
    }
  }, [session]);

  useEffect(() => { void refreshAttached(); }, [refreshAttached]);

  const run = async (fn: () => Promise<void>) => {
    setBusy(true);
    setError('');
    try {
      await fn();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  const attach = () => {
    if (!session) return;
    void run(async () => {
      setAttached(await api.CrossAttach(session.id, path.trim(), alias.trim()));
      setPath('');
      await refreshAttached();
      onNotice(`Attached ${alias.trim()} (read-only)`);
    });
  };

  const detach = (name: string) => {
    if (!session) return;
    void run(async () => {
      setAttached(await api.CrossDetach(session.id, name));
      await refreshAttached();
    });
  };

  const runCross = () => {
    if (!session) return;
    void run(async () => {
      setCrossResult(await api.CrossRunQuery(session.id, crossSql));
    });
  };

  const joinRequest = (): FederatedJoinRequest => ({
    left: { profileId: leftId, table: leftTable.trim(), sql: leftSql.trim() },
    right: { profileId: rightId, table: rightTable.trim(), sql: rightSql.trim() },
    leftKey: leftKey.trim(), rightKey: rightKey.trim(),
    joinType, cap, jobId: 'crossdb-join',
  });

  const runJoin = async () => {
    setJoinBusy(true);
    setError('');
    setProgress('Fetching left side…');
    const off = onProgress('crossdb:progress', (e) => {
      if (e.done) setProgress('');
      else if (e.rows > 0) setProgress(`Fetched ${e.rows} rows so far…`);
    });
    try {
      setJoinResult(await api.FederatedJoin(joinRequest()));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      off();
      setJoinBusy(false);
      setProgress('');
    }
  };

  const exportJoin = async (format: string) => {
    setJoinBusy(true);
    setError('');
    try {
      const text = await api.CrossExportJoin(joinRequest(), format);
      const saved = await api.SaveTextFile(`federated-join.${format}`, text);
      if (saved) onNotice(`Join exported to ${saved}`);
    } catch (e) {
      onError(errorMessage(e));
    } finally {
      setJoinBusy(false);
    }
  };

  const sideFields = (
    label: string, id: number, setId: (n: number) => void,
    table: string, setTable: (s: string) => void,
    sql: string, setSql: (s: string) => void,
    key: string, setKey: (s: string) => void,
  ) => (
    <fieldset className="cross-side">
      <legend>{label}</legend>
      <div className="field">
        <label>{label} profile</label>
        <select value={id} onChange={(e) => setId(Number(e.target.value))}>
          {candidates.map((p) => (
            <option key={p.id} value={p.id}>{p.name} ({p.driver})</option>
          ))}
        </select>
      </div>
      <div className="field">
        <label>{label} table</label>
        <input value={table} onChange={(e) => setTable(e.target.value)}
          placeholder="users" autoComplete="off" />
      </div>
      <div className="field">
        <label>{label} SELECT (optional, overrides table)</label>
        <input value={sql} onChange={(e) => setSql(e.target.value)}
          placeholder="SELECT id, name FROM users WHERE …" autoComplete="off" />
      </div>
      <div className="field">
        <label>{label} key column</label>
        <input value={key} onChange={(e) => setKey(e.target.value)}
          placeholder="id" autoComplete="off" />
      </div>
    </fieldset>
  );

  return (
    <section className="card">
      <h3>Cross-database</h3>
      <p className="muted">
        Attach extra SQLite files to this session (always read-only) and query
        across schemas, or join a table/SELECT from two profiles in memory.
        Everything here is read-only.
      </p>
      <ErrBox error={error} />

      <h4>Attached SQLite files</h4>
      {!session && <p className="hint">Connect a SQLite profile to attach files.</p>}
      {session && session.driver !== 'sqlite' && (
        <p className="hint">
          ATTACH needs a SQLite session (current: {session.driver}).
          The federated join below works across any profiles.
        </p>
      )}
      {session?.driver === 'sqlite' && (
        <>
          {attached.length === 0 && <p className="hint">No files attached yet.</p>}
          {attached.map((item) => (
            <div key={item.alias} className="profile-row">
              <span className="profile-main">
                <b>{item.alias}</b>
                <span className="meta">{item.path} · read-only</span>
                <span className="meta">
                  {(aliasTables[item.alias] ?? [])
                    .map((t) => `${item.alias}.${t.name}`).join(', ') || 'no tables'}
                </span>
              </span>
              <button className="btn" disabled={busy} onClick={() => detach(item.alias)}>
                Detach
              </button>
            </div>
          ))}
          <div className="form-grid">
            <div className="field">
              <label htmlFor="cross-path">SQLite file path</label>
              <input id="cross-path" value={path} placeholder="/path/to/archive.db"
                autoComplete="off" onChange={(e) => setPath(e.target.value)} />
            </div>
            <div className="field">
              <label htmlFor="cross-alias">Alias</label>
              <input id="cross-alias" value={alias} placeholder="aux"
                autoComplete="off" onChange={(e) => setAlias(e.target.value)} />
            </div>
          </div>
          <button className="btn" disabled={busy || !path.trim() || !alias.trim()}
            onClick={attach}>
            <Icon name="plus" size={14} /> Attach (read-only)
          </button>
          <div className="field" style={{ marginTop: 12 }}>
            <label htmlFor="cross-sql">Cross-schema SELECT</label>
            <textarea id="cross-sql" rows={3} value={crossSql}
              onChange={(e) => setCrossSql(e.target.value)} spellCheck={false} />
          </div>
          <button className="btn primary" disabled={busy} onClick={runCross}>
            {busy ? 'Running…' : 'Run cross query'}
          </button>
          {crossResult && (
            <>
              <p className="meta">
                {crossResult.rowsReturned} rows · {crossResult.durationMs} ms
                {crossResult.truncated ? ' · truncated' : ''}
              </p>
              <ResultTable columns={crossResult.columns} rows={crossResult.rows} />
            </>
          )}
        </>
      )}

      <h4 style={{ marginTop: 20 }}>Federated join (two profiles)</h4>
      <p className="muted">
        Fetches each side (table or SELECT) up to the row cap and hash-joins
        in memory. A side over the cap is an error, never a partial join.
      </p>
      <div className="cross-grid">
        {sideFields('Left', leftId, setLeftId, leftTable, setLeftTable,
          leftSql, setLeftSql, leftKey, setLeftKey)}
        {sideFields('Right', rightId, setRightId, rightTable, setRightTable,
          rightSql, setRightSql, rightKey, setRightKey)}
      </div>
      <div className="form-grid">
        <div className="field">
          <label htmlFor="join-type">Join type</label>
          <select id="join-type" value={joinType}
            onChange={(e) => setJoinType(e.target.value)}>
            <option value="inner">Inner</option>
            <option value="left">Left</option>
          </select>
        </div>
        <div className="field">
          <label htmlFor="join-cap">Row cap per side (max 50000)</label>
          <input id="join-cap" type="number" min={1} max={50000} value={cap}
            onChange={(e) => setCap(Number(e.target.value) || 10000)} />
        </div>
      </div>
      <div className="toolbar">
        <button className="btn primary" disabled={joinBusy || !leftId || !rightId}
          onClick={() => void runJoin()}>
          {joinBusy ? 'Joining…' : 'Run federated join'}
        </button>
        {joinBusy && (
          <button className="btn" onClick={() => void api.CancelJob('crossdb-join')}>
            Cancel
          </button>
        )}
        <button className="btn" disabled={joinBusy || !joinResult}
          onClick={() => void exportJoin('csv')}>
          <Icon name="download" size={14} /> Export CSV
        </button>
        <button className="btn" disabled={joinBusy || !joinResult}
          onClick={() => void exportJoin('json')}>
          <Icon name="download" size={14} /> Export JSON
        </button>
      </div>
      {progress && <p className="hint" role="status">{progress}</p>}
      {joinResult && (
        <>
          <p className="meta">
            Left {joinResult.leftRows} rows · right {joinResult.rightRows} rows ·{' '}
            {joinResult.rows.length} joined · {joinResult.durationMs} ms
            {joinResult.truncated ? ' · truncated at cap' : ''}
          </p>
          {joinResult.note && <p className="warn-banner">{joinResult.note}</p>}
          <ResultTable columns={joinResult.columns} rows={joinResult.rows} />
        </>
      )}
    </section>
  );
}
