import { useCallback, useEffect, useState } from 'react';
import {
  api, errorMessage,
  type AuditChainVerification, type AuditExportFilter,
  type AuditExportPolicy, type AuditExportPreview,
  type AuditExportResult, type AuditExportStatus,
} from '../lib/api';
import { Icon } from './Icon';

// Audit Export & Compliance (Professional feature "audit-export").
// The audit log and its hash chain are Community/MIT and always
// readable below; only compliance export, chain verification and
// scheduled exports need a Professional licence. Status and preview
// counts are licence-free, so Community users still see their counts.

function downloadFile(name: string, content: string) {
  const type = name.endsWith('.html')
    ? 'text/html;charset=utf-8'
    : name.endsWith('.json')
      ? 'application/json;charset=utf-8'
      : name.endsWith('.csv')
        ? 'text/csv;charset=utf-8'
        : 'text/plain;charset=utf-8';
  const url = URL.createObjectURL(new Blob([content], { type }));
  const a = document.createElement('a');
  a.href = url;
  a.download = name;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}

function CountsLine({ status }: { status: AuditExportStatus }) {
  return (
    <p className="meta" role="status">
      {status.totalEntries.toLocaleString()} audit entries ·{' '}
      {status.chainedEntries.toLocaleString()} hash-chained ·{' '}
      {status.preChainEntries.toLocaleString()} pre-chain (predate the
      chain, cannot be verified)
      {status.truncated
        ? ' · log exceeds the export cap; only the first entries are counted'
        : ''}
    </p>
  );
}

export function AuditExportPanel({
  onNotice,
}: {
  onNotice?: (message: string) => void;
}) {
  const [status, setStatus] = useState<AuditExportStatus | null>(null);
  const [filter, setFilter] = useState<AuditExportFilter>({});
  const [preview, setPreview] = useState<AuditExportPreview | null>(null);
  const [redactLiterals, setRedactLiterals] = useState(true);
  const [verification, setVerification] =
    useState<AuditChainVerification | null>(null);
  const [exported, setExported] = useState<AuditExportResult | null>(null);
  const [policy, setPolicy] = useState<AuditExportPolicy | null>(null);
  const [busy, setBusy] = useState('');
  const [error, setError] = useState('');
  const [policySaved, setPolicySaved] = useState(false);

  const load = useCallback(async () => {
    try {
      const [s, p] = await Promise.all([
        api.GetAuditExportStatus(),
        api.GetAuditExportPolicy(),
      ]);
      setStatus(s);
      setPolicy(p);
      setRedactLiterals(p.redactLiterals);
    } catch (err) {
      setError(errorMessage(err));
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const run = async (key: string, fn: () => Promise<void>) => {
    setBusy(key);
    setError('');
    try {
      await fn();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy('');
    }
  };

  const cleanFilter = (): AuditExportFilter => ({
    ...(filter.from ? { from: filter.from } : {}),
    ...(filter.to ? { to: filter.to } : {}),
    ...(filter.profileName?.trim()
      ? { profileName: filter.profileName.trim() }
      : {}),
    ...(filter.actor?.trim() ? { actor: filter.actor.trim() } : {}),
    ...(filter.kind?.trim() ? { kind: filter.kind.trim() } : {}),
  });

  const entitled = status?.entitled ?? false;

  return (
    <div className="card audit-export" aria-label="Compliance Export">
      <div className="toolbar" style={{ marginBottom: 4 }}>
        <span className="name" style={{ fontSize: 16 }}>
          Compliance Export
        </span>
        <span className="pill driver" style={{ marginLeft: 0 }}>
          <Icon name="shield" size={12} /> Professional
        </span>
        {status && (
          <span className="meta">
            {entitled
              ? 'Licensed — export and verification are available.'
              : 'Community edition — counts are free; export needs a licence.'}
          </span>
        )}
      </div>

      {!status && !error && <p className="hint" role="status">Loading audit export status…</p>}
      {status && <CountsLine status={status} />}
      {status && status.chainMessage && (
        <p className="hint">{status.chainMessage}</p>
      )}
      {error && <div className="error-box" role="alert">{error}</div>}

      {status && !entitled && (
        <>
          <p className="hint">
            Audit Export &amp; Compliance is the first Professional
            feature. Every audit entry is hash-chained to the previous
            one, so tampering or gaps can be detected. With a
            Professional licence you can:
          </p>
          <ul className="hint" style={{ margin: '4px 0 10px', paddingLeft: 20 }}>
            <li>Verify the hash chain (tamper / gap detection).</li>
            <li>
              Export a compliance bundle — HTML report, CSV and JSON
              plus a manifest with per-file hashes — filtered by date,
              profile, actor and kind, with secret redaction always on
              and optional SQL-literal redaction.
            </li>
            <li>
              Schedule daily or weekly evidence exports with retention
              pruning, written locally while the app is open.
            </li>
          </ul>
          <p className="hint">
            Import a Professional licence in Settings &gt; Edition
            &amp; Licence to unlock it. Your existing audit log below
            stays fully readable for free — nothing you already have is
            gated.
          </p>
          <div className="toolbar">
            <button
              className="btn"
              disabled={busy !== ''}
              onClick={() =>
                void run('preview', async () => {
                  setPreview(await api.PreviewAuditExport(cleanFilter()));
                })
              }
            >
              <Icon name="search" size={14} /> Preview export counts
            </button>
            {preview && (
              <span className="meta" role="status">
                {preview.matchingEntries.toLocaleString()} of{' '}
                {preview.totalEntries.toLocaleString()} entries would be
                exported ({preview.chainedEntries.toLocaleString()}{' '}
                chained, {preview.preChainEntries.toLocaleString()}{' '}
                pre-chain).
              </span>
            )}
          </div>
        </>
      )}

      {status && entitled && (
        <>
          <div className="form-grid">
            <div className="field">
              <label htmlFor="audit-from">From date</label>
              <input
                id="audit-from"
                type="date"
                value={filter.from ?? ''}
                onChange={(e) =>
                  setFilter((f) => ({ ...f, from: e.target.value }))
                }
              />
            </div>
            <div className="field">
              <label htmlFor="audit-to">To date</label>
              <input
                id="audit-to"
                type="date"
                value={filter.to ?? ''}
                onChange={(e) =>
                  setFilter((f) => ({ ...f, to: e.target.value }))
                }
              />
            </div>
            <div className="field">
              <label htmlFor="audit-profile">Profile name</label>
              <input
                id="audit-profile"
                type="text"
                placeholder="Any profile"
                value={filter.profileName ?? ''}
                onChange={(e) =>
                  setFilter((f) => ({ ...f, profileName: e.target.value }))
                }
              />
            </div>
            <div className="field">
              <label htmlFor="audit-actor">Actor</label>
              <input
                id="audit-actor"
                type="text"
                placeholder="Any actor"
                value={filter.actor ?? ''}
                onChange={(e) =>
                  setFilter((f) => ({ ...f, actor: e.target.value }))
                }
              />
            </div>
            <div className="field">
              <label htmlFor="audit-kind">Kind</label>
              <input
                id="audit-kind"
                type="text"
                placeholder="Any kind (e.g. update, ddl, restore)"
                value={filter.kind ?? ''}
                onChange={(e) =>
                  setFilter((f) => ({ ...f, kind: e.target.value }))
                }
              />
            </div>
            <div className="field">
              <label htmlFor="audit-redact">Redaction</label>
              <label
                className="switch"
                htmlFor="audit-redact"
                style={{ margin: '6px 0' }}
              >
                <input
                  id="audit-redact"
                  type="checkbox"
                  checked={redactLiterals}
                  onChange={(e) => setRedactLiterals(e.target.checked)}
                />
                Redact SQL literals (secrets are always redacted)
              </label>
            </div>
          </div>

          <div className="toolbar">
            <button
              className="btn"
              disabled={busy !== ''}
              onClick={() =>
                void run('preview', async () => {
                  setPreview(await api.PreviewAuditExport(cleanFilter()));
                })
              }
            >
              <Icon name="search" size={14} /> Preview counts
            </button>
            <button
              className="btn primary"
              disabled={busy !== ''}
              onClick={() =>
                void run('export', async () => {
                  const result = await api.ExportAuditCompliance(
                    cleanFilter(),
                    redactLiterals,
                  );
                  setExported(result);
                  for (const file of result.files) {
                    downloadFile(file.name, file.content);
                  }
                  onNotice?.(
                    `Compliance export downloaded: ${result.files.length} files, ${result.entryCount} entries.`,
                  );
                })
              }
            >
              <Icon name="download" size={14} /> Export compliance bundle
            </button>
            <button
              className="btn"
              disabled={busy !== ''}
              onClick={() =>
                void run('verify', async () => {
                  setVerification(await api.VerifyAuditChain());
                })
              }
            >
              <Icon name="shield" size={14} /> Verify hash chain
            </button>
            {busy && <span className="meta" role="status">Working…</span>}
          </div>

          {preview && (
            <p className="meta" role="status">
              Preview: {preview.matchingEntries.toLocaleString()} of{' '}
              {preview.totalEntries.toLocaleString()} entries match (
              {preview.chainedEntries.toLocaleString()} chained,{' '}
              {preview.preChainEntries.toLocaleString()} pre-chain)
              {preview.truncated ? ' — truncated at the export cap' : ''}.
            </p>
          )}
          {verification && (
            <div
              className={verification.valid ? 'notice-box' : 'error-box'}
              role="status"
            >
              <Icon name={verification.valid ? 'check' : 'warn'} size={14} />{' '}
              {verification.valid
                ? 'Hash chain valid.'
                : verification.brokenEntryId
                  ? `Hash chain broken at entry #${verification.brokenEntryId}.`
                  : 'Nothing verifiable yet.'}{' '}
              {verification.message} ({verification.chained.toLocaleString()}{' '}
              chained, {verification.preChain.toLocaleString()} pre-chain,{' '}
              {verification.total.toLocaleString()} total
              {verification.truncated ? ', truncated at the export cap' : ''})
            </div>
          )}
          {exported && (
            <p className="meta" role="status">
              Exported {exported.entryCount.toLocaleString()} entries in{' '}
              {exported.files.length} files (
              {exported.files.map((f) => f.name).join(', ')}). Manifest
              hash: <code style={{ overflowWrap: 'anywhere' }}>{exported.manifestHash}</code>.{' '}
              {exported.chainMessage}
            </p>
          )}

          {policy && (
            <>
              <h4 className="section-h">SCHEDULED EXPORT</h4>
              <p className="hint">
                Writes a full compliance bundle to the local{' '}
                <code>audit-exports</code> folder on launch when due
                (only while the app is open), and prunes folders older
                than the retention period.
                {policy.lastRunAt
                  ? ` Last run: ${new Date(policy.lastRunAt).toLocaleString()}.`
                  : ' It has not run yet.'}
              </p>
              <div className="form-grid">
                <div className="field">
                  <label htmlFor="audit-policy-enabled">Schedule</label>
                  <label
                    className="switch"
                    htmlFor="audit-policy-enabled"
                    style={{ margin: '6px 0' }}
                  >
                    <input
                      id="audit-policy-enabled"
                      type="checkbox"
                      checked={policy.enabled}
                      onChange={(e) => {
                        setPolicy({ ...policy, enabled: e.target.checked });
                        setPolicySaved(false);
                      }}
                    />
                    Enable scheduled exports
                  </label>
                </div>
                <div className="field">
                  <label htmlFor="audit-policy-frequency">Frequency</label>
                  <select
                    id="audit-policy-frequency"
                    value={policy.frequency}
                    onChange={(e) => {
                      setPolicy({ ...policy, frequency: e.target.value });
                      setPolicySaved(false);
                    }}
                  >
                    <option value="daily">Daily</option>
                    <option value="weekly">Weekly</option>
                  </select>
                </div>
                <div className="field">
                  <label htmlFor="audit-policy-retention">
                    Retention (days, 0 = keep forever)
                  </label>
                  <input
                    id="audit-policy-retention"
                    type="number"
                    min={0}
                    max={3650}
                    value={policy.retentionDays}
                    onChange={(e) => {
                      setPolicy({
                        ...policy,
                        retentionDays: Number(e.target.value),
                      });
                      setPolicySaved(false);
                    }}
                  />
                </div>
                <div className="field">
                  <label htmlFor="audit-policy-redact">Redaction</label>
                  <label
                    className="switch"
                    htmlFor="audit-policy-redact"
                    style={{ margin: '6px 0' }}
                  >
                    <input
                      id="audit-policy-redact"
                      type="checkbox"
                      checked={policy.redactLiterals}
                      onChange={(e) => {
                        setPolicy({
                          ...policy,
                          redactLiterals: e.target.checked,
                        });
                        setPolicySaved(false);
                      }}
                    />
                    Redact SQL literals in scheduled exports
                  </label>
                </div>
              </div>
              <div className="toolbar">
                <button
                  className="btn"
                  disabled={busy !== ''}
                  onClick={() =>
                    void run('policy', async () => {
                      setPolicy(await api.SetAuditExportPolicy(policy));
                      setPolicySaved(true);
                    })
                  }
                >
                  <Icon name="save" size={14} /> Save schedule
                </button>
                {policySaved && (
                  <span className="meta" role="status">Schedule saved.</span>
                )}
              </div>
            </>
          )}
        </>
      )}
    </div>
  );
}
