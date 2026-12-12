// Phase 8 power tools UI: data diff + sync, migration generator,
// anonymize copy, scheduled export, history analytics, bookmarks.
// Mutations only run from backend preview + explicit confirm.
import { Suspense, lazy, useEffect, useRef, useState } from 'react';
import { Icon, type IconName } from './Icon';
import {
  api, errorMessage, type AnonymizePreview, type DataDiffResult,
  type ExportSchedule, type HistoryAnalytics, type MigrationResult,
  type Profile, type RowBookmark, type ScheduleRun, type SessionInfo,
  type SyncPreview, type TableInfo,
} from '../lib/api';
import { copyText } from './editing';
const QueryDiffView = lazy(() => import('./v080').then((m) => ({ default: m.QueryDiffView })));

function useSessions(_profiles: Profile[], session: SessionInfo | null) {
  const extra = useRef<string[]>([]);
  useEffect(() => () => {
    for (const id of extra.current) void api.Disconnect(id).catch(() => {});
    extra.current = [];
  }, []);
  const ensure = async (profileId: number): Promise<string> => {
    if (session?.profileId === profileId) return session.id;
    const sess = await api.ConnectProfile(profileId);
    extra.current.push(sess.id);
    return sess.id;
  };
  return ensure;
}

function ProfilePicker({ label, profiles, value, onChange }: {
  label: string; profiles: Profile[]; value: number; onChange(id: number): void;
}) {
  return (
    <div className="field">
      <label>{label}</label>
      <select aria-label={label} value={value} onChange={(e) => onChange(Number(e.target.value))}>
        <option value={0}>Choose connection…</option>
        {profiles.map((p) => (
          <option key={p.id} value={p.id}>{p.name}{p.readOnly ? ' (read-only)' : ''}</option>
        ))}
      </select>
    </div>
  );
}

const cellText = (c?: { kind: string; value: string }) =>
  !c ? '' : c.kind === 'null' ? 'NULL' : c.value;

export function PowerView({ profiles, session, tables, currentTable, dark, onError, onOpenTable }: {
  profiles: Profile[];
  session: SessionInfo | null;
  tables: TableInfo[];
  currentTable: string;
  dark: boolean;
  onError(msg: string): void;
  onOpenTable(table: string): void;
}) {
  const ensure = useSessions(profiles, session);
  const [section, setSection] = useState('diff');
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState('');
  const fail = (e: unknown) => onError(errorMessage(e));
  const run = async (fn: () => Promise<void>) => {
    setBusy(true); setNotice('');
    try { await fn(); } catch (e) { fail(e); } finally { setBusy(false); }
  };

  // Data diff
  const [srcId, setSrcId] = useState(0);
  const [tgtId, setTgtId] = useState(0);
  const [diffTable, setDiffTable] = useState('');
  const [diff, setDiff] = useState<DataDiffResult | null>(null);
  const [diffFilter, setDiffFilter] = useState('all');
  const [sync, setSync] = useState<SyncPreview | null>(null);
  useEffect(() => {
    if (!srcId && profiles.length) setSrcId(session?.profileId ?? profiles[0].id);
    if (!tgtId && profiles.length > 1) setTgtId(profiles.find((p) => p.id !== (session?.profileId ?? profiles[0].id))?.id ?? 0);
    if (!diffTable && currentTable) setDiffTable(currentTable);
  }, [profiles, session, currentTable, srcId, tgtId, diffTable]);

  const diffReq = async () => ({
    sourceSession: await ensure(srcId), sourceTable: diffTable,
    targetSession: await ensure(tgtId), targetTable: diffTable, limit: 50000,
  });

  // Migration
  const [migFormat, setMigFormat] = useState('laravel');
  const [migName, setMigName] = useState('schema_sync');
  const [migration, setMigration] = useState<MigrationResult | null>(null);

  // Anonymize
  const [anonTarget, setAnonTarget] = useState('');
  const [anonPreview, setAnonPreview] = useState<AnonymizePreview | null>(null);
  const [anonSeed, setAnonSeed] = useState(42);
  const anonReq = async () => ({
    sourceSession: await ensure(srcId), sourceTable: diffTable,
    targetSession: await ensure(tgtId), targetTable: anonTarget || `${diffTable}_anon`,
    createTable: true, rules: anonPreview?.rules ?? [], seed: anonSeed, limit: 50000, jobId: '',
  });

  // Schedules
  const [schedules, setSchedules] = useState<ExportSchedule[]>([]);
  const [schedRuns, setSchedRuns] = useState<ScheduleRun[]>([]);
  const [sched, setSched] = useState<ExportSchedule>({
    id: 0, name: '', profileId: 0, table: '', query: '', format: 'csv', folder: '',
    frequency: 'daily', timeOfDay: '02:00', weekday: 1, enabled: true,
    lastRunAt: '', lastStatus: '', nextRunAt: '', createdAt: '',
  });
  const loadSchedules = () => { void api.ListSchedules().then(setSchedules).catch(fail); };
  useEffect(loadSchedules, []);

  // Analytics + bookmarks
  const [analytics, setAnalytics] = useState<HistoryAnalytics | null>(null);
  const [bookmarks, setBookmarks] = useState<RowBookmark[]>([]);
  const loadBookmarks = () => {
    if (session) void api.ListBookmarks(session.profileId).then(setBookmarks).catch(() => {});
  };
  useEffect(loadBookmarks, [session]);

  const sections: [string, string, IconName][] = [
    ['diff', 'Data diff', 'compare'], ['migration', 'Migration', 'dna'], ['anonymize', 'Anonymize', 'mask'],
    ['schedules', 'Scheduled export', 'calendar-clock'], ['analytics', 'History analytics', 'chart-bar'], ['bookmarks', 'Bookmarks', 'bookmark'],
    ['querydiff', 'Query diff', 'compare'],
  ];
  const maxDay = Math.max(1, ...(analytics?.perDay.map((d) => d.runs) ?? [1]));

  return (
    <div className="power-view">
      <div className="toolbar wrap" role="tablist" aria-label="Power tools">
        {sections.map(([id, label, icon]) => (
          <button key={id} role="tab" aria-selected={section === id}
            className={section === id ? 'btn small primary' : 'btn small'}
            onClick={() => setSection(id)}><Icon name={icon} size={14} /> {label}</button>
        ))}
      </div>
      {notice && <div className="banner ok" role="status">{notice}</div>}

      {(section === 'diff' || section === 'migration' || section === 'anonymize') && (
        <div className="form-grid power-pickers">
          <ProfilePicker label="Source connection (A)" profiles={profiles} value={srcId} onChange={setSrcId} />
          <ProfilePicker label="Target connection (B)" profiles={profiles} value={tgtId} onChange={setTgtId} />
          <div className="field">
            <label htmlFor="fld-phase8-1">Table</label>
            <input id="fld-phase8-1" list="power-tables" value={diffTable} placeholder="users"
              onChange={(e) => setDiffTable(e.target.value)} />
            <datalist id="power-tables">
              {tables.map((t) => <option key={t.name} value={t.name} />)}
            </datalist>
          </div>
        </div>
      )}

      {section === 'diff' && (
        <section className="card">
          <h3>Data diff — same table, two connections</h3>
          <p className="muted">PK-based row diff (added = in source only). Scans up to 50,000 rows per side; truncation is reported honestly.</p>
          <div className="toolbar wrap">
            <button className="btn primary" disabled={busy || !srcId || !tgtId || !diffTable}
              onClick={() => run(async () => { setSync(null); setDiff(await api.DataDiff(await diffReq())); })}>
              Compare rows</button>
            {diff && <>
              <select aria-label="Filter change type" value={diffFilter} onChange={(e) => setDiffFilter(e.target.value)}>
                <option value="all">All changes</option><option value="added">Added</option>
                <option value="changed">Changed</option><option value="removed">Removed</option>
              </select>
              <button className="btn" onClick={() => run(async () => {
                const csv = ['kind,key,changes', ...diff.rows.map((r) =>
                  [r.kind, r.key.map((k) => `${k.column}=${k.value.value}`).join(' '),
                   (r.changes ?? []).map((c) => `${c.column}: ${cellText(c.old)} -> ${cellText(c.new)}`).join('; ')].join(','))].join('\n');
                const path = await api.SaveTextFile(`${diffTable}-diff.csv`, csv);
                if (path) setNotice(`Diff exported to ${path}`);
              })}>Export diff CSV</button>
              <button className="btn" disabled={busy} onClick={() => run(async () =>
                setSync(await api.PreviewDataSync(await diffReq())))}>Preview sync SQL</button>
            </>}
          </div>
          {diff && (
            <>
              <p><strong>+{diff.added} added · ~{diff.changed} changed · -{diff.removed} removed</strong>
                {' '}· {diff.unchanged} unchanged · scanned {diff.sourceScanned}/{diff.targetScanned}
                {diff.truncated && <> · <Icon name="warn" size={12} className="warn" /> truncated at limit</>} · {diff.durationMs} ms</p>
              <div className="table-scroll"><table className="mini-table">
                <thead><tr><th>Kind</th><th>Key</th><th>Changes / row</th></tr></thead>
                <tbody>
                  {diff.rows.filter((r) => diffFilter === 'all' || r.kind === diffFilter).slice(0, 200).map((r, i) => (
                    <tr key={i}><td><span className={`diff-kind ${r.kind}`}>{r.kind}</span></td>
                      <td>{r.key.map((k) => `${k.column}=${k.value.value}`).join(', ')}</td>
                      <td>{r.changes?.length
                        ? r.changes.map((c) => `${c.column}: ${cellText(c.old)} -> ${cellText(c.new)}`).join('; ')
                        : (r.row ?? []).map(cellText).join(' | ')}</td></tr>
                  ))}
                </tbody></table></div>
            </>
          )}
          {sync && (
            <div className="sync-preview">
              <h4>Sync SQL preview — {sync.inserts} insert · {sync.updates} update · {sync.deletes} delete</h4>
              <pre className="sql-preview">{sync.statements.join('\n')}</pre>
              <button className="btn danger" disabled={busy} onClick={() => {
                if (!window.confirm('Apply sync to the TARGET connection? This writes to target.')) return;
                void run(async () => {
                  const res = await api.ApplyDataSync(sync.token);
                  setSync(null); setNotice(`Sync applied: ${res.applied} statements (audit-logged).`);
                });
              }}>Apply sync to target</button>
            </div>
          )}
        </section>
      )}

      {section === 'querydiff' && (
        <Suspense fallback={<p className="hint" role="status">Loading query diff…</p>}>
          <QueryDiffView profiles={profiles} session={session} />
        </Suspense>
      )}

      {section === 'migration' && (
        <section className="card">
          <h3>Migration generator — from schema compare</h3>
          <p className="muted">Generates files only; never auto-applies. Down migrations are best-effort with TODO comments where reversal is not safe.</p>
          <div className="form-grid">
            <div className="field"><label htmlFor="fld-phase8-2">Format</label>
              <select id="fld-phase8-2" value={migFormat} onChange={(e) => setMigFormat(e.target.value)}>
                <option value="laravel">Laravel migration (PHP)</option>
                <option value="sql">Plain SQL</option>
                <option value="goose">Goose (up/down)</option>
                <option value="golang-migrate">golang-migrate (up/down files)</option>
              </select></div>
            <div className="field"><label htmlFor="fld-phase8-3">Name</label>
              <input id="fld-phase8-3" value={migName} onChange={(e) => setMigName(e.target.value)} /></div>
          </div>
          <button className="btn primary" disabled={busy || !srcId || !tgtId}
            onClick={() => run(async () => setMigration(await api.GenerateMigration({
              sessionA: await ensure(srcId), sessionB: await ensure(tgtId), format: migFormat, name: migName })))}>
            Generate migration</button>
          {migration?.notes.map((n) => <p key={n} className="muted">{n}</p>)}
          {migration?.files.map((f) => (
            <div key={f.filename}>
              <div className="toolbar wrap"><strong>{f.filename}</strong>
                <button className="btn small" onClick={() => void copyText(f.content)}>Copy</button>
                <button className="btn small" onClick={() => run(async () => {
                  const path = await api.SaveTextFile(f.filename, f.content);
                  if (path) setNotice(`Saved ${path}`);
                })}>Save file…</button></div>
              <pre className="sql-preview">{f.content}</pre>
            </div>
          ))}
        </section>
      )}

      {section === 'anonymize' && (
        <section className="card">
          <h3>Anonymize copy — safe test data</h3>
          <p className="muted">Copies source table to target with masking (Myanmar-aware names/phones). Same source value always maps to the same fake value (seed), so FK consistency is preserved.</p>
          <div className="form-grid">
            <div className="field"><label htmlFor="fld-phase8-4">Target table</label>
              <input id="fld-phase8-4" value={anonTarget} placeholder={`${diffTable || 'table'}_anon`}
                onChange={(e) => setAnonTarget(e.target.value)} /></div>
            <div className="field"><label htmlFor="fld-phase8-5">Seed</label>
              <input id="fld-phase8-5" type="number" value={anonSeed} onChange={(e) => setAnonSeed(Number(e.target.value) || 0)} /></div>
          </div>
          <div className="toolbar wrap">
            <button className="btn" disabled={busy || !srcId || !diffTable}
              onClick={() => run(async () => setAnonPreview(await api.PreviewAnonymize(await anonReq())))}>
              Preview masking</button>
            <button className="btn primary" disabled={busy || !anonPreview}
              onClick={() => {
                if (!window.confirm('Copy anonymized rows to the TARGET connection?')) return;
                void run(async () => {
                  const res = await api.ApplyAnonymize(await anonReq());
                  setNotice(`Anonymized copy done: ${res.copied} rows (audit-logged).`);
                });
              }}>Copy to target</button>
          </div>
          {anonPreview && (
            <>
              <div className="form-grid">
                {anonPreview.rules.map((r, i) => (
                  <div className="field" key={r.column}><label>{r.column}</label>
                    <select aria-label={`Anonymize rule for ${r.column}`} value={r.rule} onChange={(e) => {
                      const rules = anonPreview.rules.map((x, j) => j === i ? { ...x, rule: e.target.value } : x);
                      setAnonPreview({ ...anonPreview, rules });
                    }}>
                      {['keep', 'name', 'email', 'phone', 'address', 'hash', 'null', 'fake-text'].map((rule) =>
                        <option key={rule} value={rule}>{rule}</option>)}
                    </select></div>
                ))}
              </div>
              <div className="table-scroll"><table className="mini-table">
                <thead><tr>{anonPreview.columns.map((c) => <th key={c}>{c}</th>)}</tr></thead>
                <tbody>{anonPreview.after.map((row, i) => (
                  <tr key={i}>{row.map((v, j) => <td key={j}>{v}</td>)}</tr>))}</tbody>
              </table></div>
              <p className="muted">Preview shows masked target values. Re-preview after changing rules.</p>
            </>
          )}
        </section>
      )}

      {section === 'schedules' && (
        <section className="card">
          <h3>Scheduled export</h3>
          <p className="muted">Runs while the app is open (no background daemon when closed — a missed run fires once on next launch). Filename: {'{table}_{date}_{time}'}.</p>
          <div className="form-grid">
            <div className="field"><label htmlFor="fld-phase8-6">Name</label>
              <input id="fld-phase8-6" value={sched.name} onChange={(e) => setSched({ ...sched, name: e.target.value })} /></div>
            <ProfilePicker label="Connection" profiles={profiles} value={sched.profileId}
              onChange={(id) => setSched({ ...sched, profileId: id })} />
            <div className="field"><label htmlFor="fld-phase8-7">Table (or query below)</label>
              <input id="fld-phase8-7" list="power-tables" value={sched.table} onChange={(e) => setSched({ ...sched, table: e.target.value })} /></div>
            <div className="field"><label htmlFor="fld-phase8-8">Query (optional)</label>
              <input id="fld-phase8-8" value={sched.query} placeholder="SELECT …" onChange={(e) => setSched({ ...sched, query: e.target.value })} /></div>
            <div className="field"><label htmlFor="fld-phase8-9">Format</label>
              <select id="fld-phase8-9" value={sched.format} onChange={(e) => setSched({ ...sched, format: e.target.value })}>
                <option value="csv">CSV</option><option value="json">JSON</option>
                <option value="xlsx">Excel</option><option value="sql">SQL dump</option>
              </select></div>
            <div className="field"><label htmlFor="fld-phase8-10">Folder</label>
              <div className="inline-fields">
                <input id="fld-phase8-10" value={sched.folder} onChange={(e) => setSched({ ...sched, folder: e.target.value })} />
                <button className="btn small" onClick={() => run(async () => {
                  const folder = await api.PickExportFolder();
                  if (folder) setSched((s) => ({ ...s, folder }));
                })}>Browse…</button>
              </div></div>
            <div className="field"><label htmlFor="fld-phase8-11">Frequency</label>
              <select id="fld-phase8-11" value={sched.frequency} onChange={(e) => setSched({ ...sched, frequency: e.target.value })}>
                <option value="hourly">Hourly</option><option value="daily">Daily</option><option value="weekly">Weekly</option>
              </select></div>
            <div className="field"><label htmlFor="fld-phase8-12">Time (HH:MM)</label>
              <input id="fld-phase8-12" value={sched.timeOfDay} onChange={(e) => setSched({ ...sched, timeOfDay: e.target.value })} /></div>
            {sched.frequency === 'weekly' && (
              <div className="field"><label htmlFor="fld-phase8-13">Weekday</label>
                <select id="fld-phase8-13" value={sched.weekday} onChange={(e) => setSched({ ...sched, weekday: Number(e.target.value) })}>
                  {['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'].map((d, i) =>
                    <option key={d} value={i}>{d}</option>)}
                </select></div>
            )}
            <label className="check-field"><input type="checkbox" checked={sched.enabled}
              onChange={(e) => setSched({ ...sched, enabled: e.target.checked })} /> Enabled</label>
          </div>
          <button className="btn primary" disabled={busy || !sched.profileId || !sched.folder}
            onClick={() => run(async () => {
              await api.SaveSchedule({ ...sched, name: sched.name || `${sched.table} export` });
              setSched({ ...sched, id: 0, name: '' }); loadSchedules(); setNotice('Schedule saved.');
            })}>Save schedule</button>
          <div className="table-scroll"><table className="mini-table">
            <thead><tr><th>Name</th><th>When</th><th>Next run</th><th>Last</th><th></th></tr></thead>
            <tbody>{schedules.map((sc) => (
              <tr key={sc.id}><td>{sc.name} ({sc.format})</td>
                <td>{sc.frequency} {sc.timeOfDay}{sc.enabled ? '' : ' · disabled'}</td>
                <td>{sc.nextRunAt ? new Date(sc.nextRunAt).toLocaleString() : ''}</td>
                <td>{sc.lastStatus || '—'}</td>
                <td><div className="toolbar wrap">
                  <button className="btn small" disabled={busy} onClick={() => run(async () => {
                    const r = await api.RunScheduleNow(sc.id);
                    setNotice(r.status === 'ok' ? `Exported to ${r.path}` : `Failed: ${r.detail}`);
                    loadSchedules();
                  })}>Run now</button>
                  <button className="btn small" onClick={() => run(async () =>
                    setSchedRuns(await api.ListScheduleRuns(sc.id)))}>History</button>
                  <button className="btn small" onClick={() => setSched(sc)}>Edit</button>
                  <button className="btn small danger" onClick={() => run(async () => {
                    await api.DeleteSchedule(sc.id); loadSchedules();
                  })}>Delete</button>
                </div></td></tr>
            ))}</tbody></table></div>
          {schedRuns.length > 0 && <ul className="run-list">
            {schedRuns.map((r) => <li key={r.id}>{new Date(r.startedAt).toLocaleString()} — {r.status} — {r.detail}</li>)}
          </ul>}
        </section>
      )}

      {section === 'analytics' && (
        <section className="card">
          <h3>Query history analytics</h3>
          <p className="muted">From local history only — no telemetry leaves this machine.</p>
          <div className="toolbar wrap">
            <button className="btn primary" disabled={busy}
              onClick={() => run(async () => setAnalytics(await api.HistoryAnalytics()))}>Load analytics</button>
            <button className="btn danger" disabled={busy} onClick={() => {
              if (!window.confirm('Clear all query history?')) return;
              void run(async () => { await api.ClearHistory(); setAnalytics(null); setNotice('History cleared.'); });
            }}>Clear history</button>
          </div>
          {analytics && (
            <>
              <p><strong>{analytics.totalRuns} runs · {analytics.totalErrors} errors</strong></p>
              <div className="day-chart" aria-label="Runs per day">
                {analytics.perDay.map((d) => (
                  <div key={d.day} className="day-bar" title={`${d.day}: ${d.runs} runs`}>
                    <div className="day-fill" style={{ height: `${Math.max(4, (d.runs / maxDay) * 80)}px` }} />
                    <span>{d.day.slice(5)}</span>
                  </div>
                ))}
              </div>
              <h4>Most run</h4>
              <div className="table-scroll"><table className="mini-table">
                <thead><tr><th>Query</th><th>Runs</th><th>Avg ms</th><th>Max ms</th></tr></thead>
                <tbody>{analytics.mostRun.map((q, i) => (
                  <tr key={i}><td className="mono">{q.sql.slice(0, 120)}</td><td>{q.runs}</td><td>{q.avgMs}</td><td>{q.maxMs}</td></tr>))}</tbody>
              </table></div>
              <h4>Slowest</h4>
              <div className="table-scroll"><table className="mini-table">
                <thead><tr><th>Query</th><th>Runs</th><th>Avg ms</th><th>Max ms</th></tr></thead>
                <tbody>{analytics.slowest.map((q, i) => (
                  <tr key={i}><td className="mono">{q.sql.slice(0, 120)}</td><td>{q.runs}</td><td>{q.avgMs}</td><td>{q.maxMs}</td></tr>))}</tbody>
              </table></div>
            </>
          )}
        </section>
      )}

      {section === 'bookmarks' && (
        <section className="card">
          <h3>Row bookmarks</h3>
          <p className="muted">Bookmark rows from the grid (bookmark icon on a row). Jump opens the table — use grid search/filter to land on the key.</p>
          {!session && <p className="muted">Connect a profile to see its bookmarks.</p>}
          <div className="table-scroll"><table className="mini-table">
            <thead><tr><th>Table</th><th>Key</th><th>Label</th><th></th></tr></thead>
            <tbody>{bookmarks.map((b) => (
              <tr key={b.id}><td>{b.table}</td>
                <td>{b.key.map((k) => `${k.column}=${k.value.value}`).join(', ')}</td>
                <td>{b.label}</td>
                <td><div className="toolbar wrap">
                  <button className="btn small" onClick={() => onOpenTable(b.table)}>Jump</button>
                  <button className="btn small danger" onClick={() => run(async () => {
                    await api.DeleteBookmark(b.id); loadBookmarks();
                  })}>Delete</button>
                </div></td></tr>
            ))}</tbody></table></div>
          <p className="muted">ERD export (PNG/SVG) lives on the ERD tab. Theme: {dark ? 'dark' : 'light'} export background follows Settings theme.</p>
        </section>
      )}
    </div>
  );
}
