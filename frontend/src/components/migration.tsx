// Studio Phases 5/6: Schema Comparison Studio + Migration Studio
import { EmptyState } from './State';
// (docs/STUDIO_SPEC.md §4.7-§4.8). Workflow: compare -> review diff
// (ignore changes) -> generate -> preview up/down -> validate ->
// checkpoint -> typed confirm -> execute -> verify -> history.
// Execution gates are enforced by the backend; the UI mirrors them
// (read-only target and production confirm are visible, not hidden).
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Icon } from './Icon';
import {
  api, errorMessage,
  type CompareSide, type DriverSupport, type MigrationPlan,
  type MigrationRun, type MigrationValidation, type PlannedChange,
  type Profile, type SavedComparison, type SavedMigration,
  type SchemaSnapshotMeta, type SessionInfo, type StudioCompareResult,
} from '../lib/api';
import { copyText } from './editing';

const STEPS = ['Compare', 'Review diff', 'Generate', 'Preview', 'Validate',
  'Checkpoint', 'Confirm', 'Execute', 'Verify', 'History'];

function envPill(env: string) {
  const cls = env === 'prod' ? 'pill prod' : env === 'staging' ? 'pill stage' : 'pill local';
  const label = env === 'prod' ? 'PROD' : env === 'staging' ? 'STAGING'
    : env === 'snapshot' ? 'SNAPSHOT' : 'LOCAL';
  return <span className={cls}>{label}</span>;
}

function signOf(change: PlannedChange): { sign: string; cls: string; label: string } {
  if (change.kind.endsWith('-added')) return { sign: '+', cls: 'diff-added', label: 'added' };
  if (change.kind.endsWith('-removed')) return { sign: '−', cls: 'diff-removed', label: 'removed' };
  return { sign: '~', cls: 'diff-changed', label: 'modified' };
}

export function MigrationStudioView({ profiles, session, onError }: {
  profiles: Profile[];
  session: SessionInfo | null;
  onError: (msg: string) => void;
}) {
  const [sourceProfile, setSourceProfile] = useState(0);
  const [targetProfile, setTargetProfile] = useState(0);
  const [sourceKind, setSourceKind] = useState<'session' | 'snapshot'>('session');
  const [targetKind, setTargetKind] = useState<'session' | 'snapshot'>('session');
  const [sourceSnap, setSourceSnap] = useState(0);
  const [targetSnap, setTargetSnap] = useState(0);
  const [snapshots, setSnapshots] = useState<SchemaSnapshotMeta[]>([]);
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<StudioCompareResult | null>(null);
  const [ignored, setIgnored] = useState<string[]>([]);
  const [filter, setFilter] = useState('all');
  const [step, setStep] = useState(0);
  const [planName, setPlanName] = useState('');
  const [plan, setPlan] = useState<MigrationPlan | null>(null);
  const [planTab, setPlanTab] = useState<'up' | 'down'>('up');
  const [saved, setSaved] = useState<SavedMigration | null>(null);
  const [migrations, setMigrations] = useState<SavedMigration[]>([]);
  const [comparisons, setComparisons] = useState<SavedComparison[]>([]);
  const [runs, setRuns] = useState<MigrationRun[]>([]);
  const [matrix, setMatrix] = useState<DriverSupport[]>([]);
  const [validation, setValidation] = useState<MigrationValidation | null>(null);
  const [checkpoint, setCheckpoint] = useState(true);
  const [confirmText, setConfirmText] = useState('');
  const [lastRun, setLastRun] = useState<MigrationRun | null>(null);
  const [exportFolder, setExportFolder] = useState('');
  const [notice, setNotice] = useState('');
  const extraSessions = useRef<string[]>([]);
  const sessionByProfile = useRef<Map<number, string>>(new Map());

  useEffect(() => () => {
    for (const id of extraSessions.current) void api.Disconnect(id).catch(() => {});
    extraSessions.current = [];
  }, []);

  const refreshLists = useCallback(async () => {
    try {
      const [migs, cmps, allRuns, support, snaps] = await Promise.all([
        api.ListMigrations(), api.ListComparisons(), api.ListMigrationRuns(0),
        api.DriverSupportMatrix(), api.ListSchemaSnapshots(0),
      ]);
      setMigrations(migs); setComparisons(cmps); setRuns(allRuns);
      setMatrix(support); setSnapshots(snaps);
    } catch (e) { onError(errorMessage(e)); }
  }, [onError]);

  useEffect(() => { void refreshLists(); }, [refreshLists]);

  // Defaults: local/dev source, staging target when available.
  useEffect(() => {
    if (!sourceProfile && profiles.length) {
      const local = profiles.find((p) => p.color === 'local') ?? profiles[0];
      setSourceProfile(session?.profileId ?? local.id);
    }
    if (!targetProfile && profiles.length > 1) {
      const staging = profiles.find((p) => p.color === 'staging' && !p.readOnly);
      const other = profiles.find((p) => p.id !== (session?.profileId ?? profiles[0].id));
      setTargetProfile((staging ?? other ?? profiles[1]).id);
    }
  }, [profiles, session, sourceProfile, targetProfile]);

  const ensureSession = async (profileId: number): Promise<string> => {
    if (session?.profileId === profileId) return session.id;
    const known = sessionByProfile.current.get(profileId);
    if (known) return known;
    const sess = await api.ConnectProfile(profileId);
    extraSessions.current.push(sess.id);
    sessionByProfile.current.set(profileId, sess.id);
    return sess.id;
  };

  const side = async (kind: 'session' | 'snapshot', profileId: number, snapId: number): Promise<CompareSide> =>
    kind === 'snapshot'
      ? { kind, id: String(snapId) }
      : { kind, id: await ensureSession(profileId) };

  const run = async (fn: () => Promise<void>) => {
    setBusy(true); setNotice('');
    try { await fn(); } catch (e) { onError(errorMessage(e)); }
    finally { setBusy(false); }
  };

  const doCompare = (nextIgnored: string[]) => run(async () => {
    const req = {
      source: await side(sourceKind, sourceProfile, sourceSnap),
      target: await side(targetKind, targetProfile, targetSnap),
      ignored: nextIgnored,
    };
    setResult(await api.CompareStudio(req));
    setPlan(null); setSaved(null); setValidation(null); setLastRun(null);
    setStep(1);
  });

  const toggleIgnore = (key: string) => {
    const next = ignored.includes(key) ? ignored.filter((k) => k !== key) : [...ignored, key];
    setIgnored(next);
    void doCompare(next);
  };

  const preset = (kind: 'dev-prod' | 'local-remote' | 'snapshots') => {
    if (kind === 'snapshots') {
      setSourceKind('snapshot'); setTargetKind('snapshot');
      if (snapshots.length >= 2) { setSourceSnap(snapshots[1].id); setTargetSnap(snapshots[0].id); }
      setNotice(snapshots.length >= 2
        ? 'Snapshot A (older, desired) vs snapshot B (newer, target).'
        : 'Capture at least two schema snapshots first (Compare & snapshots).');
      return;
    }
    setSourceKind('session'); setTargetKind('session');
    const local = profiles.find((p) => p.color === 'local');
    const prod = profiles.find((p) => p.color === 'prod');
    const remote = profiles.find((p) => p.color !== 'local' && !p.readOnly)
      ?? profiles.find((p) => p.color !== 'local');
    if (local) setSourceProfile(local.id);
    const target = kind === 'dev-prod' ? prod : remote;
    if (target) setTargetProfile(target.id);
    setNotice(kind === 'dev-prod'
      ? 'Dev vs Prod preset: local source (desired) against production target. Production execution needs typed confirmation; a read-only prod profile is refused by the backend.'
      : 'Local vs Remote preset: local source (desired) against the first writable remote target.');
  };

  const generate = () => run(async () => {
    const req = {
      source: await side(sourceKind, sourceProfile, sourceSnap),
      target: await side(targetKind, targetProfile, targetSnap),
      ignored, name: planName,
    };
    setPlan(await api.GenerateMigrationPlan(req));
    setStep(3);
  });

  const savePlan = () => run(async () => {
    const req = {
      source: await side(sourceKind, sourceProfile, sourceSnap),
      target: await side(targetKind, targetProfile, targetSnap),
      ignored, name: planName,
    };
    const mig = await api.SaveMigrationPlan(req);
    setSaved(mig);
    setNotice(`Saved migration ${mig.version} (checksum ${mig.checksum.slice(0, 12)}…).`);
    setStep(4);
    await refreshLists();
  });

  const targetProfileObj = profiles.find((p) => p.id === targetProfile);
  const executeProfile = targetKind === 'session' ? targetProfileObj : undefined;

  const validate = () => run(async () => {
    if (!saved || !executeProfile) return;
    const sessionId = await ensureSession(executeProfile.id);
    setValidation(await api.ValidateMigration(saved.id, sessionId));
    setStep(5);
  });

  const execute = (direction: 'up' | 'down') => run(async () => {
    if (!saved || !executeProfile) return;
    const sessionId = await ensureSession(executeProfile.id);
    const migRun = await api.ExecuteMigration({
      migrationId: saved.id, sessionId, direction,
      confirmText, checkpoint,
    });
    setLastRun(migRun);
    setStep(migRun.status === 'failed' ? 7 : 9);
    setConfirmText('');
    await refreshLists();
    const refreshed = await api.GetMigration(saved.id).catch(() => null);
    if (refreshed) setSaved(refreshed);
  });

  const grouped = useMemo(() => {
    const groups = new Map<string, PlannedChange[]>();
    for (const c of result?.changes ?? []) {
      if (filter !== 'all' && !c.kind.startsWith(filter)) continue;
      const key = c.table || '(routines)';
      groups.set(key, [...(groups.get(key) ?? []), c]);
    }
    return [...groups.entries()];
  }, [result, filter]);

  const sidePicker = (
    label: string, kind: 'session' | 'snapshot', setKind: (k: 'session' | 'snapshot') => void,
    profileId: number, setProfileId: (n: number) => void,
    snapId: number, setSnapId: (n: number) => void,
  ) => {
    const profile = profiles.find((p) => p.id === profileId);
    return (
      <div className="field mig-side">
        <label>{label} {kind === 'session' && profile ? envPill(profile.color) : envPill('snapshot')}
          {kind === 'session' && profile?.readOnly && <span className="pill stage">READ-ONLY</span>}
        </label>
        <div className="mig-side-row">
          <select value={kind} aria-label={`${label} kind`}
            onChange={(e) => setKind(e.target.value as 'session' | 'snapshot')}>
            <option value="session">Connection</option>
            <option value="snapshot">Snapshot</option>
          </select>
          {kind === 'session' ? (
            <select value={profileId} aria-label={label}
              onChange={(e) => setProfileId(Number(e.target.value))}>
              {profiles.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name} ({p.driver}){p.readOnly ? ' · read-only' : ''}
                </option>
              ))}
            </select>
          ) : (
            <select value={snapId} aria-label={`${label} snapshot`}
              onChange={(e) => setSnapId(Number(e.target.value))}>
              <option value={0}>Choose snapshot…</option>
              {snapshots.map((s) => (
                <option key={s.id} value={s.id}>{s.name} · {s.profileName} · {s.createdAt.slice(0, 10)}</option>
              ))}
            </select>
          )}
        </div>
      </div>
    );
  };

  return (
    <section aria-label="Migration Studio" className="mig-studio">
      <div className="toolbar">
        <span className="name">Schema Comparison &amp; Migration Studio</span>
        <span className="meta">Source = desired schema · Target = what changes</span>
      </div>
      <ol className="mig-steps" aria-label="Migration workflow steps">
        {STEPS.map((label, i) => (
          <li key={label} className={i === step ? 'on' : i < step ? 'done' : ''}
            aria-current={i === step ? 'step' : undefined}>
            <span className="mig-step-num">{i + 1}</span> {label}
          </li>
        ))}
      </ol>
      {notice && <p className="hint" role="status">{notice}</p>}

      <h2 className="section-h">1 · COMPARE</h2>
      <div className="toolbar" role="group" aria-label="Comparison presets">
        <button type="button" className="btn" onClick={() => preset('dev-prod')}>Dev vs Prod</button>
        <button type="button" className="btn" onClick={() => preset('local-remote')}>Local vs Remote</button>
        <button type="button" className="btn" onClick={() => preset('snapshots')}>Snapshot A vs B</button>
      </div>
      <div className="mig-sides">
        {sidePicker('Source (desired)', sourceKind, setSourceKind, sourceProfile, setSourceProfile, sourceSnap, setSourceSnap)}
        <span aria-hidden="true" className="mig-arrow"><Icon name="arrow-right" size={16} /></span>
        {sidePicker('Target (to change)', targetKind, setTargetKind, targetProfile, setTargetProfile, targetSnap, setTargetSnap)}
        <button type="button" className="btn primary" disabled={busy || profiles.length === 0}
          onClick={() => void doCompare(ignored)}>
          {busy ? 'Working…' : 'Compare schemas'}
        </button>
      </div>
      {profiles.length === 0 && <p className="hint">Add connection profiles first — comparison needs two sides.</p>}

      {result && (
        <>
          <h2 className="section-h">2 · REVIEW DIFF</h2>
          <p className="meta" aria-live="polite">
            {result.sourceLabel} {envPill(result.sourceEnv)} → {result.targetLabel} {envPill(result.targetEnv)}
            {' '}· {result.diff.sourceTables} tables in source · {result.diff.targetTables} in target
            {' '}· <span className="diff-added-text">+{result.changes.filter((c) => c.kind.endsWith('-added')).length} added</span>
            {' '}· <span className="diff-removed-text">−{result.changes.filter((c) => c.kind.endsWith('-removed')).length} removed</span>
            {' '}· <span className="diff-changed-text">~{result.changes.filter((c) => c.kind.endsWith('-changed')).length} modified</span>
            {ignored.length > 0 && <> · {ignored.length} ignored</>}
            {result.targetReadOnly && <> · <b>target is read-only: execution will be refused</b></>}
          </p>
          <p className="hint">{result.routinesNote}</p>
          <div className="toolbar">
            <label className="meta" htmlFor="mig-filter">Filter</label>
            <select id="mig-filter" value={filter} onChange={(e) => setFilter(e.target.value)}>
              <option value="all">All changes</option>
              <option value="table">Tables / views</option>
              <option value="col">Columns</option>
              <option value="idx">Indexes</option>
              <option value="fk">Foreign keys</option>
              <option value="view">Views</option>
              <option value="routine">Routines</option>
            </select>
            <button type="button" className="btn" disabled={busy}
              onClick={() => void run(async () => {
                const name = `${result.sourceLabel} vs ${result.targetLabel}`;
                await api.SaveComparison(name, {
                  source: await side(sourceKind, sourceProfile, sourceSnap),
                  target: await side(targetKind, targetProfile, targetSnap),
                  ignored,
                });
                setNotice(`Saved comparison “${name}”.`);
                await refreshLists();
              })}>
              <Icon name="save" size={13} /> Save comparison
            </button>
            <button type="button" className="btn" disabled={busy}
              onClick={() => void run(async () => {
                const report = await api.ComparisonReportHTML({
                  source: await side(sourceKind, sourceProfile, sourceSnap),
                  target: await side(targetKind, targetProfile, targetSnap),
                  ignored,
                });
                const path = await api.SaveTextFile(report.filename, report.html);
                setNotice(`HTML report saved to ${path}. For PDF, open it and print → Save as PDF.`);
              })}>
              <Icon name="download" size={13} /> Export HTML report (PDF via print)
            </button>
          </div>
          {result.changes.length === 0 && ignored.length === 0 && (
            <p className="hint"><Icon name="check" size={14} className="ok" /> No differences — the target already matches the source.</p>
          )}
          {grouped.map(([table, changes]) => (
            <div key={table} className="diff-table">
              <b>{table}</b>
              {changes.map((c) => {
                const s = signOf(c);
                return (
                  <div key={c.key} className={`diff-item ${s.cls} mig-change`}>
                    <span aria-hidden="true"><b>{s.sign}</b></span>
                    <span className="mig-change-summary">{c.summary}
                      <span className="sr-only"> ({s.label})</span>
                      {c.destructive && <span className="pill prod">DESTRUCTIVE</span>}
                      {c.manual && <span className="pill stage">MANUAL</span>}
                      {!c.reversible && !c.manual && <span className="pill stage">IRREVERSIBLE</span>}
                      {c.warnings.map((w) => <span key={w} className="meta"> — {w}</span>)}
                      {c.manual && <span className="meta"> — {c.irreversibleReason}</span>}
                    </span>
                    <label className="meta mig-ignore">
                      <input type="checkbox" checked={ignored.includes(c.key)}
                        onChange={() => toggleIgnore(c.key)} /> ignore
                    </label>
                  </div>
                );
              })}
            </div>
          ))}
          {ignored.length > 0 && (
            <p className="meta">Ignored: {ignored.join(', ')}{' '}
              <button type="button" className="btn" onClick={() => { setIgnored([]); void doCompare([]); }}>
                Clear ignores
              </button>
            </p>
          )}

          <h2 className="section-h">3 · GENERATE MIGRATION</h2>
          <div className="toolbar">
            <div className="field" style={{ flex: 1, minWidth: 220 }}>
              <label htmlFor="mig-name">Migration name</label>
              <input id="mig-name" value={planName} placeholder="e.g. add orders and phone"
                onChange={(e) => setPlanName(e.target.value)} />
            </div>
            <button type="button" className="btn" disabled={busy || result.changes.length === 0}
              onClick={() => void generate()}>
              <Icon name="branch" size={13} /> Generate plan
            </button>
            <button type="button" className="btn primary" disabled={busy || result.changes.length === 0}
              onClick={() => void savePlan()}>
              <Icon name="save" size={13} /> Generate &amp; save versioned migration
            </button>
          </div>
        </>
      )}

      {plan && (
        <>
          <h2 className="section-h">4 · PREVIEW SQL</h2>
          <p className="meta">
            {plan.version} · target driver {plan.targetDriver} · checksum SHA-256{' '}
            <code>{plan.checksum.slice(0, 16)}…</code>
            {plan.destructive && <> · <b>destructive changes included</b></>}
            {plan.irreversible && <> · <b>contains manual/irreversible changes</b></>}
          </p>
          {plan.warnings.map((w) => (
            <div key={w} className="warn-banner" role="note"><Icon name="warn" size={14} /> {w}</div>
          ))}
          <div className="toolbar" role="group" aria-label="Migration SQL direction">
            <button type="button" aria-pressed={planTab === 'up'}
              className={planTab === 'up' ? 'btn primary' : 'btn'} onClick={() => setPlanTab('up')}>Up</button>
            <button type="button" aria-pressed={planTab === 'down'}
              className={planTab === 'down' ? 'btn primary' : 'btn'} onClick={() => setPlanTab('down')}>Down (rollback)</button>
            <button type="button" className="btn"
              onClick={() => void copyText(planTab === 'up' ? plan.upSql : plan.downSql)}>
              <Icon name="copy" size={13} /> Copy SQL
            </button>
          </div>
          <pre className="stmt-sql block codegen" tabIndex={0} aria-label={`${planTab} migration SQL`}>
            {planTab === 'up' ? plan.upSql : plan.downSql}
          </pre>
        </>
      )}

      {saved && (
        <>
          <h2 className="section-h">5–8 · VALIDATE, CHECKPOINT, CONFIRM, EXECUTE</h2>
          <p className="meta">
            Saved <b>{saved.version}</b> · status {saved.status} · checksum{' '}
            <code>{saved.checksum.slice(0, 16)}…</code>
            {saved.destructive && <> · destructive</>}
            {saved.irreversible && <> · manual/irreversible parts</>}
          </p>
          <div className="toolbar">
            <div className="field" style={{ flex: 1, minWidth: 200 }}>
              <label htmlFor="mig-export-folder">Export folder (versioned up/down files)</label>
              <input id="mig-export-folder" value={exportFolder} placeholder="~/migrations"
                onChange={(e) => setExportFolder(e.target.value)} />
            </div>
            <button type="button" className="btn" disabled={busy || !exportFolder}
              onClick={() => void run(async () => {
                const out = await api.ExportMigrationFiles(saved.id, exportFolder);
                setNotice(`Exported ${out.files.length} files to ${out.folder}.`);
              })}>
              <Icon name="download" size={13} /> Export files
            </button>
            <button type="button" className="btn" disabled={busy || !executeProfile}
              onClick={() => void validate()}>
              <Icon name="shield" size={13} /> Validate
            </button>
          </div>
          {!executeProfile && (
            <p className="hint">Execution needs a live target connection — switch the target side from snapshot to a connection.</p>
          )}
          {validation && (
            <div className={validation.ok ? 'hint' : 'warn-banner'} role="status">
              <b>{validation.ok ? 'Validation passed.' : 'Validation failed — execution refused.'}</b>{' '}
              Checksum {validation.checksumOk ? 'OK' : 'MISMATCH'} · DDL support: {validation.support} — {validation.supportNote}
              {validation.errors.map((e) => <div key={e}>{e}</div>)}
              {validation.warnings.map((w) => <div key={w}>{w}</div>)}
            </div>
          )}
          <label className="meta mig-checkpoint">
            <input type="checkbox" checked={checkpoint}
              onChange={(e) => setCheckpoint(e.target.checked)} />{' '}
            Checkpoint before executing (schema snapshot; SQLite file backup where applicable)
          </label>
          <div className="toolbar">
            <div className="field" style={{ flex: 1, minWidth: 240 }}>
              <label htmlFor="mig-confirm">
                Type the target profile name to confirm
                {executeProfile?.color === 'prod' && <> — <b>PRODUCTION target</b></>}
                {executeProfile?.readOnly && <> — <b>read-only: backend will refuse</b></>}
              </label>
              <input id="mig-confirm" value={confirmText}
                placeholder={executeProfile?.name ?? ''}
                onChange={(e) => setConfirmText(e.target.value)} />
            </div>
            <button type="button" className="btn primary"
              disabled={busy || !executeProfile || confirmText !== executeProfile.name}
              onClick={() => void execute('up')}>
              <Icon name="play" size={13} /> Execute migration
            </button>
            <button type="button" className="btn"
              disabled={busy || !executeProfile || confirmText !== executeProfile.name || saved.status !== 'applied'}
              title={saved.status !== 'applied' ? 'Rollback is available after a successful apply' : undefined}
              onClick={() => void execute('down')}>
              <Icon name="undo" size={13} /> Roll back (down)
            </button>
          </div>
        </>
      )}

      {lastRun && (
        <>
          <h2 className="section-h">9 · VERIFY &amp; EXECUTION LOG</h2>
          <p className="meta" aria-live="polite">
            <b>{lastRun.status}</b> · {lastRun.version} ({lastRun.direction}) on {lastRun.profileName}
            {' '}· {lastRun.transactional ? 'transactional DDL' : 'implicit-commit DDL'}
            {lastRun.checkpoint && <> · checkpoint: {lastRun.checkpoint}</>}
          </p>
          {lastRun.verify && <p className="hint">{lastRun.verify}</p>}
          {lastRun.error && (
            <div className="warn-banner" role="alert">
              <Icon name="warn" size={14} /> Failed: {lastRun.error}
              {lastRun.recovery && <div><b>Recovery:</b> {lastRun.recovery}</div>}
            </div>
          )}
          <div className="mig-log" tabIndex={0} aria-label="Execution log">
            {lastRun.log.map((entry) => (
              <div key={entry.index} className={`mig-log-row mig-log-${entry.status}`}>
                <span>{entry.index}. [{entry.status}]</span>
                <code>{entry.sql}</code>
                {entry.error && <span className="meta">{entry.error}</span>}
              </div>
            ))}
          </div>
        </>
      )}

      <h2 className="section-h">DRIVER DDL-TRANSACTION SUPPORT</h2>
      <table className="mig-matrix">
        <thead><tr><th>Driver</th><th>Mode</th><th>What it means for rollback</th></tr></thead>
        <tbody>
          {matrix.map((row) => (
            <tr key={row.driver}>
              <td>{row.label}</td><td>{row.mode}</td><td>{row.note}</td>
            </tr>
          ))}
        </tbody>
      </table>

      <h2 className="section-h">10 · HISTORY</h2>
      {migrations.length === 0 && <EmptyState compact icon="branch" title="No saved migrations yet" hint="Compare two schemas and generate a migration — it will be saved here with its checksum." />}
      {migrations.map((m) => (
        <div key={m.id} className="diff-table mig-history-row">
          <span>
            <b>{m.version}</b> <span className="meta">{m.sourceLabel} → {m.targetLabel} · {m.targetDriver} · {m.status}
            {m.destructive ? ' · destructive' : ''}{m.irreversible ? ' · manual/irreversible' : ''}</span>
          </span>
          <button type="button" className="btn" onClick={() => { setSaved(m); setStep(4); }}>
            Open
          </button>
          <button type="button" className="btn" aria-label={`Delete migration ${m.version}`}
            onClick={() => void run(async () => {
              await api.DeleteMigration(m.id);
              if (saved?.id === m.id) setSaved(null);
              await refreshLists();
            })}>
            <Icon name="trash" size={13} />
          </button>
        </div>
      ))}
      {comparisons.length > 0 && (
        <>
          <p className="meta">Saved comparisons</p>
          {comparisons.map((c) => (
            <div key={c.id} className="diff-table mig-history-row">
              <span><b>{c.name}</b> <span className="meta">{c.sourceLabel} {envPill(c.sourceEnv)} → {c.targetLabel} {envPill(c.targetEnv)} · {c.createdAt.slice(0, 10)}</span></span>
              <button type="button" className="btn" aria-label={`Delete comparison ${c.name}`}
                onClick={() => void run(async () => {
                  await api.DeleteComparison(c.id);
                  await refreshLists();
                })}>
                <Icon name="trash" size={13} />
              </button>
            </div>
          ))}
        </>
      )}
      {runs.length > 0 && (
        <>
          <p className="meta">Execution runs</p>
          {runs.slice(0, 20).map((r) => (
            <div key={r.id} className="diff-table mig-history-row">
              <span>
                <b>{r.status}</b> <span className="meta">{r.version} ({r.direction}) on {r.profileName} · {r.startedAt.slice(0, 16).replace('T', ' ')}
                {r.verify ? ` · ${r.verify}` : ''}{r.error ? ` · ${r.error}` : ''}</span>
              </span>
              <button type="button" className="btn" onClick={() => setLastRun(r)}>Log</button>
            </div>
          ))}
        </>
      )}
    </section>
  );
}
