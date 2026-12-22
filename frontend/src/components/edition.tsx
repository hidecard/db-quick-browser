import { useEffect, useRef, useState } from 'react';
import { api, errorMessage, type EditionStatus } from '../lib/api';
import { Icon } from './Icon';

// Phase 15 open-core foundation: Settings > Edition.
// Community is free MIT forever, including everything in v1.0.0.
// A licence unlocks Professional modules (first: Audit Export &
// Compliance, Activity History); a
// missing/invalid/expired licence falls back to Community and never
// locks existing features or data. Verification is offline.
export function LicenseSettingsSection() {
  const [status, setStatus] = useState<EditionStatus | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const fileRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    void api.GetEditionStatus().then(setStatus).catch(() => {
      setStatus({ edition: 'community', licensed: false, keyConfigured: false });
    });
  }, []);

  const editionLabel = !status
    ? '…'
    : status.edition === 'professional'
      ? 'Professional'
      : status.edition === 'team'
        ? 'Team'
        : 'Community';

  return (
    <div className="edition-settings">
      <h4 className="section-h">EDITION &amp; LICENCE</h4>
      <p className="meta">
        <span className={status?.licensed ? 'pill local' : 'pill local'}>
          <Icon name="shield" size={12} /> {editionLabel} edition
        </span>
        {status?.licensed && status.licensee ? ` · ${status.licensee}` : ''}
        {status?.licensed && status.seats ? ` · ${status.seats} seat${status.seats === 1 ? '' : 's'}` : ''}
        {status?.licensed && status.expiresAt
          ? ` · expires ${status.expiresAt.slice(0, 10)}`
          : ''}
      </p>
      <p className="hint">
        Community edition is free and open source (MIT) — everything in
        v1.0.0 stays free forever, with no licence required. A licence
        file only unlocks Professional modules. Verification is
        fully offline: nothing is sent anywhere, and an invalid or
        expired licence simply returns you to Community — your data and
        existing features are never locked.
      </p>
      <p className="hint">
        <Icon name="shield" size={12} /> First Professional feature:{' '}
        <strong>Audit Export &amp; Compliance</strong> — hash-chain
        verification, filtered compliance export (HTML/CSV/JSON +
        manifest) and scheduled evidence exports, in{' '}
        <strong>Activity History &gt; Compliance Export</strong>. The
        audit log itself stays free in Community.
      </p>
      {status && !status.keyConfigured && !status.licensed && (
        <p className="hint">
          This build has no licence signing key configured yet, so it
          runs as Community edition.
        </p>
      )}
      {status?.message && <p className="hint">{status.message}</p>}
      {error && <div className="error-box" role="alert">{error}</div>}
      <div className="toolbar">
        <input
          ref={fileRef}
          type="file"
          accept=".json,application/json"
          aria-label="Licence file"
          style={{ display: 'none' }}
          onChange={(e) => {
            const file = e.target.files?.[0];
            e.target.value = '';
            if (!file) return;
            setBusy(true);
            setError('');
            void file.text()
              .then((content) => api.ImportLicense(content))
              .then(setStatus)
              .catch((err) => setError(errorMessage(err)))
              .finally(() => setBusy(false));
          }}
        />
        <button className="btn" disabled={busy} onClick={() => fileRef.current?.click()}>
          <Icon name="upload" size={14} /> Import licence file…
        </button>
        {(status?.licensed || status?.licenseId) && (
          <button
            className="btn"
            disabled={busy}
            onClick={() => {
              setBusy(true);
              setError('');
              void api.RemoveLicense()
                .then(setStatus)
                .catch((err) => setError(errorMessage(err)))
                .finally(() => setBusy(false));
            }}
          >
            Remove licence
          </button>
        )}
      </div>
    </div>
  );
}
