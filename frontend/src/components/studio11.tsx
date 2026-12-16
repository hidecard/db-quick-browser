// Studio Phase 11: Backup & Restore studio (docs/STUDIO_SPEC.md
// §4.13). Catalogue/history, full + table backup, gzip, AES-256-GCM
// passphrase encryption (passphrase never stored — scheduled jobs
// therefore cannot encrypt, stated in the UI), checksum + integrity
// verification, restore test into scratch SQLite, manifest
// comparison, restore preview, restore into session (typed confirm,
// read-only refused by the backend), restore to a new SQLite file,
// scheduled jobs (app-open only) and retention policies.
// A backup is "verified" only after verification actually passed.
import { useCallback, useEffect, useState } from 'react';
import { Icon } from './Icon';
import {
  api, errorMessage,
  type BackupComparison, type BackupEntry, type BackupJob,
  type BackupVerifyResult, type Profile, type RestorePreview,
  type RetentionPreview, type SessionInfo, type TableInfo,
} from '../lib/api';

function fmtBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}

function statusPill(status: string) {
  const cls = status === 'verified' ? 'pill local'
    : status === 'failed' ? 'pill prod' : 'pill stage';
  return <span className={cls}>{status.toUpperCase()}</span>;
}

export function BackupStudioView({ profiles, session, tables, onError, onNotice }: {
  profiles: Profile[];
  session: SessionInfo | null;
  tables: TableInfo[];
  onError: (msg: string) => void;
  onNotice: (msg: string) => void;
}) {
  const [backups, setBackups] = useState<BackupEntry[]>([]);
  const [jobs, setJobs] = useState<BackupJob[]>([]);
  const [busy, setBusy] = useState(false);
  // Create form
  const [scope, setScope] = useState('full');
  const [table, setTable] = useState('');
  const [destDir, setDestDir] = useState('');
  const [compress, setCompress] = useState(true);
  const [encrypt, setEncrypt] = useState(false);
  const [passphrase, setPassphrase] = useState('');
  // Selected backup actions
  const [selectedId, setSelectedId] = useState(0);
  const [actionPass, setActionPass] = useState('');
  const [verify, setVerify] = useState<BackupVerifyResult | null>(null);
  const [preview, setPreview] = useState<RestorePreview | null>(null);
  const [confirmText, setConfirmText] = useState('');
  const [extraConfirm, setExtraConfirm] = useState(false);
  const [newDbPath, setNewDbPath] = useState('');
  const [compareId, setCompareId] = useState(0);
  const [comparison, setComparison] = useState<BackupComparison | null>(null);
  // Job form
  const [jobName, setJobName] = useState('');
  const [jobProfile, setJobProfile] = useState(0);
  const [jobFolder, setJobFolder] = useState('');
  const [jobFreq, setJobFreq] = useState('daily');
  const [jobTime, setJobTime] = useState('02:00');
  const [jobKeepN, setJobKeepN] = useState(7);
  const [jobKeepDays, setJobKeepDays] = useState(30);
  const [retention, setRetention] = useState<RetentionPreview | null>(null);
  const [retentionConfirm, setRetentionConfirm] = useState('');

  const refresh = useCallback(async () => {
    try {
      const [list, jobList] = await Promise.all([api.ListBackups(), api.ListBackupJobs()]);
      setBackups(list);
      setJobs(jobList);
      if (list.length > 0) setSelectedId((cur) => cur || list[0].id);
    } catch (err) {
      onError(errorMessage(err));
    }
  }, [onError]);

  useEffect(() => { void refresh(); }, [refresh]);

  const selected = backups.find((b) => b.id === selectedId) ?? null;
  const baseTables = tables.filter((t) => t.type !== 'view');

  const run = async (fn: () => Promise<void>) => {
    setBusy(true);
    try { await fn(); } catch (err) { onError(errorMessage(err)); }
    finally { setBusy(false); }
  };

  const create = () => run(async () => {
    if (!session) { onError('Connect first to create a backup'); return; }
    const entry = await api.CreateBackup(session.id, {
      scope, table: scope === 'table' ? table : '', destDir,
      compress, encrypt, passphrase: encrypt ? passphrase : undefined,
    });
    setPassphrase('');
    onNotice(`Backup created: ${entry.filePath} (${entry.tables.length} tables, ${entry.totalRows} rows) — status unverified until Verify passes`);
    setSelectedId(entry.id);
    await refresh();
  });

  const doVerify = (restoreTest: boolean) => run(async () => {
    if (!selected) return;
    const result = await api.VerifyBackup(selected.id, actionPass, restoreTest);
    setVerify(result);
    onNotice(result.passed ? `Verified: ${result.detail}` : `Verification failed: ${result.detail}`);
    await refresh();
  });

  const doPreview = () => run(async () => {
    if (!selected || !session) { onError('Connect first for a restore preview'); return; }
    setPreview(await api.PreviewBackupRestore(session.id, selected.id));
  });

  const doRestore = () => run(async () => {
    if (!selected || !session) return;
    const res = await api.RestoreBackupIntoSession(
      session.id, selected.id, actionPass, confirmText, extraConfirm);
    if (res.error) { onError(res.error); return; }
    setConfirmText('');
    onNotice(`Restored ${res.executed}/${res.total} tables/statements from backup`);
  });

  const doRestoreNew = () => run(async () => {
    if (!selected) return;
    const base = newDbPath.split('/').pop() ?? '';
    const res = await api.RestoreBackupToNewDB(selected.id, actionPass, newDbPath, confirmText || base);
    if (res.error) { onError(res.error); return; }
    onNotice(`Restored to new database: ${res.filePath}`);
  });

  const doDelete = () => run(async () => {
    if (!selected) return;
    await api.DeleteBackup(selected.id, confirmText);
    setConfirmText('');
    setSelectedId(0);
    onNotice('Backup deleted (file, manifest and catalogue entry)');
    await refresh();
  });

  const doCompare = () => run(async () => {
    if (!selected || !compareId) return;
    setComparison(await api.CompareBackups(selected.id, compareId));
  });

  const saveJob = () => run(async () => {
    const job = await api.SaveBackupJob({
      id: 0, name: jobName || 'backup-job',
      profileId: jobProfile || session?.profileId || profiles[0]?.id || 0,
      scope: 'full', table: '', folder: jobFolder, frequency: jobFreq,
      timeOfDay: jobTime, weekday: 1, compress: true,
      keepN: jobKeepN, keepDays: jobKeepDays, enabled: true,
      lastRunAt: '', lastStatus: '', nextRunAt: '', createdAt: '',
    });
    onNotice(`Backup job saved — next run ${new Date(job.nextRunAt).toLocaleString()} (app-open scheduler)`);
    await refresh();
  });

  return (
    <section className="tools-view" aria-label="Backup and Restore">
      <div className="home-head">
        <div>
          <h2>Backup &amp; Restore</h2>
          <p className="hint">
            Catalogue, verification and restore tests. A backup is only
            labelled <strong>verified</strong> after its SHA-256 checksum
            and integrity check pass (plus a restore test into a scratch
            database for SQLite). Encryption is AES-256-GCM with an
            Argon2id-derived key; the passphrase is never stored, so
            scheduled jobs cannot encrypt. SQL dumps for MySQL/PostgreSQL/
            Oracle state their fidelity limits in the manifest — use the
            server&apos;s own dump tool for production-grade backups.
          </p>
        </div>
        <button className="btn" onClick={() => void refresh()} disabled={busy}>
          <Icon name="refresh" size={15} /> Refresh
        </button>
      </div>

      <div className="card">
        <h3><Icon name="archive" size={16} /> Create backup</h3>
        {!session && <p className="hint">Connect to a database first — backups are taken from the connected session.</p>}
        <div className="form-grid" style={{ display: 'flex', gap: 12, flexWrap: 'wrap' }}>
          <div className="field" style={{ flex: '1 1 160px' }}>
            <label htmlFor="bk-scope">Scope</label>
            <select id="bk-scope" value={scope} onChange={(e) => setScope(e.target.value)}>
              <option value="full">Full database</option>
              <option value="table">Single table (SQL dump)</option>
            </select>
          </div>
          {scope === 'table' && (
            <div className="field" style={{ flex: '1 1 160px' }}>
              <label htmlFor="bk-table">Table</label>
              <select id="bk-table" value={table} onChange={(e) => setTable(e.target.value)}>
                <option value="">Choose a table…</option>
                {baseTables.map((t) => <option key={t.name} value={t.name}>{t.name}</option>)}
              </select>
            </div>
          )}
          <div className="field" style={{ flex: '2 1 240px' }}>
            <label htmlFor="bk-dir">Backup folder</label>
            <div style={{ display: 'flex', gap: 8 }}>
              <input id="bk-dir" value={destDir} placeholder="~/Backups"
                onChange={(e) => setDestDir(e.target.value)} />
              <button type="button" className="btn" onClick={() => void run(async () => {
                const dir = await api.PickBackupFolder();
                if (dir) setDestDir(dir);
              })}>Browse…</button>
            </div>
          </div>
        </div>
        <div style={{ display: 'flex', gap: 18, flexWrap: 'wrap', alignItems: 'center' }}>
          <label className="hint">
            <input type="checkbox" checked={compress} onChange={(e) => setCompress(e.target.checked)} />
            {' '}Compress (gzip)
          </label>
          <label className="hint">
            <input type="checkbox" checked={encrypt} onChange={(e) => setEncrypt(e.target.checked)} />
            {' '}Encrypt (AES-256-GCM)
          </label>
          {encrypt && (
            <div className="field" style={{ flex: '1 1 220px', margin: 0 }}>
              <label htmlFor="bk-pass">Passphrase (8+ chars, never stored)</label>
              <input id="bk-pass" type="password" autoComplete="new-password"
                value={passphrase} onChange={(e) => setPassphrase(e.target.value)} />
            </div>
          )}
          <button className="btn primary" disabled={busy || !session || !destDir
            || (scope === 'table' && !table) || (encrypt && passphrase.length < 8)}
            onClick={create}>
            <Icon name="save" size={15} /> Create backup
          </button>
        </div>
        <p className="hint">
          SQLite full backup = consistent database-file copy; other drivers
          and table scope = SQL dump. A manifest sidecar
          (<code>.manifest.json</code>) records tables, row counts and checksums.
        </p>
      </div>

      <h3 className="tools-group">Backup catalogue &amp; history</h3>
      {backups.length === 0 ? (
        <p className="hint">No catalogue backups yet. Create one above — it starts as UNVERIFIED.</p>
      ) : (
        <div className="conn-cards">
          {backups.map((b) => (
            <article key={b.id} className={b.id === selectedId ? 'conn-card on' : 'conn-card'}>
              <div className="conn-card-top">
                <Icon name="archive" size={18} />
                <div className="conn-card-name">
                  <h3>{b.filePath.split('/').pop()}</h3>
                  <span className="hint">{b.profileName} · {b.driver} · {b.scope}{b.table ? ` (${b.table})` : ''}</span>
                </div>
                {statusPill(b.status)}
              </div>
              <p className="hint">
                {new Date(b.createdAt).toLocaleString()} · {fmtBytes(b.bytes)} ·{' '}
                {b.tables.length} tables · {b.totalRows.toLocaleString()} rows
                {b.compressed ? ' · gzip' : ''}{b.encrypted ? ' · encrypted' : ''}
                {b.jobId ? ' · scheduled job' : ''}
                {!b.fileExists ? ' · FILE MISSING' : ''}
              </p>
              <p className="hint" title={b.sha256}>SHA-256 {b.sha256.slice(0, 16)}…</p>
              {b.verifyDetail && <p className="hint">{b.verifyDetail}</p>}
              <div className="conn-card-actions">
                <button className="btn" aria-pressed={b.id === selectedId}
                  onClick={() => { setSelectedId(b.id); setVerify(null); setPreview(null); setComparison(null); }}>
                  Select
                </button>
              </div>
            </article>
          ))}
        </div>
      )}

      {selected && (
        <div className="card" aria-label="Selected backup actions">
          <h3><Icon name="shield" size={16} /> {selected.filePath.split('/').pop()}</h3>
          <p className="hint">
            {selected.tables.map((t) => `${t.name} (${t.rows.toLocaleString()} rows)`).join(' · ') || 'No tables recorded'}
          </p>
          <div className="form-grid" style={{ display: 'flex', gap: 12, flexWrap: 'wrap' }}>
            {selected.encrypted && (
              <div className="field" style={{ flex: '1 1 220px' }}>
                <label htmlFor="bk-action-pass">Backup passphrase</label>
                <input id="bk-action-pass" type="password" autoComplete="current-password"
                  value={actionPass} onChange={(e) => setActionPass(e.target.value)} />
              </div>
            )}
            <div className="field" style={{ flex: '1 1 220px' }}>
              <label htmlFor="bk-confirm">
                Typed confirm (profile name to restore, DELETE to delete,
                new file name for restore-to-new)
              </label>
              <input id="bk-confirm" value={confirmText}
                placeholder={session?.profileName ?? 'DELETE'}
                onChange={(e) => setConfirmText(e.target.value)} />
            </div>
            <div className="field" style={{ flex: '1 1 220px' }}>
              <label htmlFor="bk-newdb">Restore to new SQLite file (path)</label>
              <input id="bk-newdb" value={newDbPath} placeholder="~/Backups/restored.db"
                onChange={(e) => setNewDbPath(e.target.value)} />
            </div>
            <div className="field" style={{ flex: '1 1 200px' }}>
              <label htmlFor="bk-compare">Compare manifest with</label>
              <select id="bk-compare" value={compareId}
                onChange={(e) => setCompareId(Number(e.target.value))}>
                <option value={0}>Choose another backup…</option>
                {backups.filter((b) => b.id !== selected.id).map((b) => (
                  <option key={b.id} value={b.id}>{b.filePath.split('/').pop()}</option>
                ))}
              </select>
            </div>
          </div>
          <label className="hint">
            <input type="checkbox" checked={extraConfirm}
              onChange={(e) => setExtraConfirm(e.target.checked)} />
            {' '}Extra confirmation (production-labelled or read-only target —
            read-only is still refused by the backend)
          </label>
          <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', marginTop: 10 }}>
            <button className="btn" disabled={busy} onClick={() => doVerify(false)}>
              <Icon name="check" size={14} /> Verify checksum + integrity
            </button>
            <button className="btn" disabled={busy} onClick={() => doVerify(true)}>
              <Icon name="flask" size={14} /> Verify + restore test
            </button>
            <button className="btn" disabled={busy || !session} onClick={doPreview}>
              <Icon name="eye" size={14} /> Restore preview
            </button>
            <button className="btn danger" disabled={busy || !session} onClick={doRestore}>
              <Icon name="undo" size={14} /> Restore into session
            </button>
            <button className="btn" disabled={busy || !newDbPath} onClick={doRestoreNew}>
              <Icon name="database" size={14} /> Restore to new DB
            </button>
            <button className="btn" disabled={busy || !compareId} onClick={doCompare}>
              <Icon name="compare" size={14} /> Compare
            </button>
            <button className="btn danger" disabled={busy} onClick={doDelete}>
              <Icon name="trash" size={14} /> Delete backup
            </button>
          </div>

          {verify && (
            <div role="status" style={{ marginTop: 12 }}>
              <p className="hint"><strong>{verify.passed ? 'Verification passed' : 'Verification FAILED'}</strong>
                {' '}· restore test: {verify.restoreTest} · {verify.detail}</p>
              <ul className="bottom-list">
                {verify.checks.map((c) => <li key={c}><code>{c}</code></li>)}
              </ul>
            </div>
          )}
          {preview && (
            <div role="status" style={{ marginTop: 12 }}>
              <p className="hint"><strong>Restore preview</strong> into {preview.targetProfile}
                {preview.targetReadOnly ? ' (read-only — restore will be refused)' : ''}
                {preview.targetProduction ? ' (PRODUCTION)' : ''}:
                {' '}{preview.destructiveCount} table(s) replaced.</p>
              <ul className="bottom-list">
                {preview.destructivePreview.map((d) => <li key={d}>{d}</li>)}
                {preview.warnings.map((w) => <li key={w} className="bottom-error">{w}</li>)}
              </ul>
            </div>
          )}
          {comparison && (
            <div role="status" style={{ marginTop: 12 }}>
              <p className="hint"><strong>Manifest comparison</strong> {comparison.aName} → {comparison.bName}:
                {' '}{comparison.added} added · {comparison.removed} removed ·{' '}
                {comparison.changed} row-count changed · {comparison.same} same. {comparison.note}</p>
              <ul className="bottom-list">
                {comparison.rows.map((r) => (
                  <li key={r.table}><code>{r.table}</code> {r.change}: {r.rowsA.toLocaleString()} → {r.rowsB.toLocaleString()} rows
                    {r.delta !== 0 ? ` (${r.delta > 0 ? '+' : ''}${r.delta.toLocaleString()})` : ''}</li>
                ))}
              </ul>
            </div>
          )}
        </div>
      )}

      <h3 className="tools-group">Scheduled backup jobs &amp; retention</h3>
      <p className="hint">
        Jobs run only while the app is open (no daemon); a missed run fires
        once on next launch. Jobs compress but never encrypt — passphrases
        are not stored. Retention keeps the newest N <em>or</em> backups
        younger than D days (0 disables a rule), applied after each run.
      </p>
      <div className="card">
        <div className="form-grid" style={{ display: 'flex', gap: 12, flexWrap: 'wrap' }}>
          <div className="field" style={{ flex: '1 1 160px' }}>
            <label htmlFor="job-name">Job name</label>
            <input id="job-name" value={jobName} placeholder="nightly"
              onChange={(e) => setJobName(e.target.value)} />
          </div>
          <div className="field" style={{ flex: '1 1 180px' }}>
            <label htmlFor="job-profile">Connection profile</label>
            <select id="job-profile" value={jobProfile}
              onChange={(e) => setJobProfile(Number(e.target.value))}>
              <option value={0}>{session ? `Connected (${session.profileName})` : 'Choose a profile…'}</option>
              {profiles.map((p) => <option key={p.id} value={p.id}>{p.name} ({p.driver})</option>)}
            </select>
          </div>
          <div className="field" style={{ flex: '2 1 220px' }}>
            <label htmlFor="job-folder">Backup folder</label>
            <input id="job-folder" value={jobFolder} placeholder="~/Backups"
              onChange={(e) => setJobFolder(e.target.value)} />
          </div>
          <div className="field" style={{ flex: '1 1 130px' }}>
            <label htmlFor="job-freq">Frequency</label>
            <select id="job-freq" value={jobFreq} onChange={(e) => setJobFreq(e.target.value)}>
              <option value="hourly">Hourly</option>
              <option value="daily">Daily</option>
              <option value="weekly">Weekly</option>
            </select>
          </div>
          <div className="field" style={{ flex: '1 1 110px' }}>
            <label htmlFor="job-time">Time (HH:MM)</label>
            <input id="job-time" value={jobTime} onChange={(e) => setJobTime(e.target.value)} />
          </div>
          <div className="field" style={{ flex: '1 1 110px' }}>
            <label htmlFor="job-keepn">Keep newest N</label>
            <input id="job-keepn" type="number" min={0} value={jobKeepN}
              onChange={(e) => setJobKeepN(Number(e.target.value))} />
          </div>
          <div className="field" style={{ flex: '1 1 110px' }}>
            <label htmlFor="job-keepdays">Keep days</label>
            <input id="job-keepdays" type="number" min={0} value={jobKeepDays}
              onChange={(e) => setJobKeepDays(Number(e.target.value))} />
          </div>
        </div>
        <button className="btn primary" disabled={busy || !jobFolder} onClick={saveJob}>
          <Icon name="calendar-clock" size={15} /> Save backup job
        </button>
      </div>

      {jobs.length === 0 ? (
        <p className="hint">No scheduled backup jobs yet.</p>
      ) : (
        <div className="conn-cards">
          {jobs.map((job) => (
            <article key={job.id} className="conn-card">
              <div className="conn-card-top">
                <Icon name="calendar-clock" size={18} />
                <div className="conn-card-name">
                  <h3>{job.name}</h3>
                  <span className="hint">{job.frequency} {job.timeOfDay} · {job.folder}</span>
                </div>
                <span className={job.enabled ? 'pill local' : 'pill stage'}>
                  {job.enabled ? 'ENABLED' : 'DISABLED'}
                </span>
              </div>
              <p className="hint">
                Retention: keep newest {job.keepN} or {job.keepDays} days ·
                next {job.nextRunAt ? new Date(job.nextRunAt).toLocaleString() : '—'}
                {job.lastStatus ? ` · last: ${job.lastStatus}` : ''}
              </p>
              <div className="conn-card-actions">
                <button className="btn" disabled={busy} onClick={() => void run(async () => {
                  const entry = await api.RunBackupJobNow(job.id);
                  onNotice(`Job ran: ${entry.filePath}`);
                  await refresh();
                })}>Run now</button>
                <button className="btn" disabled={busy} onClick={() => void run(async () => {
                  setRetention(await api.PreviewRetention(job.id));
                })}>Retention preview</button>
                <button className="btn danger" disabled={busy} onClick={() => void run(async () => {
                  await api.DeleteBackupJob(job.id);
                  onNotice('Backup job deleted (existing backups kept)');
                  await refresh();
                })}>Delete job</button>
              </div>
            </article>
          ))}
        </div>
      )}

      {retention && (
        <div className="card" role="status">
          <h3>Retention preview (job {retention.jobId})</h3>
          <p className="hint">{retention.note}</p>
          <p className="hint">Keep {retention.keep.length} · delete {retention.delete.length}</p>
          <ul className="bottom-list">
            {retention.delete.map((b) => (
              <li key={b.id} className="bottom-error">Delete {b.filePath.split('/').pop()} ({new Date(b.createdAt).toLocaleString()})</li>
            ))}
          </ul>
          <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'end' }}>
            <div className="field" style={{ flex: '1 1 200px', margin: 0 }}>
              <label htmlFor="ret-confirm">Type DELETE to apply retention now</label>
              <input id="ret-confirm" value={retentionConfirm}
                onChange={(e) => setRetentionConfirm(e.target.value)} />
            </div>
            <button className="btn danger" disabled={busy || retention.delete.length === 0}
              onClick={() => void run(async () => {
                const deleted = await api.ApplyRetentionNow(retention.jobId, retentionConfirm);
                setRetentionConfirm('');
                setRetention(null);
                onNotice(`Retention applied: ${deleted} backup(s) deleted`);
                await refresh();
              })}>Apply retention</button>
          </div>
        </div>
      )}
    </section>
  );
}
