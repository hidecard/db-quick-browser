// Plugin manager (Settings section): list installed declarative
import { LoadingState } from './State';
// plugins, enable/disable, install from folder/.zip, remove, open
// the plugins folder. Plugins are JSON manifests only — no code
// runs — and the copy here says so, because that is the trust
// decision the user is making when installing one.
import { useCallback, useEffect, useState } from 'react';
import { Icon } from './Icon';
import { api, errorMessage, type PluginInfo } from '../lib/api';

const TYPE_LABEL: Record<string, string> = {
  exporter: 'Exporter',
  faker: 'Faker locale',
  theme: 'Theme',
};

function pluginDetail(p: PluginInfo): string {
  if (p.type === 'exporter') return `${p.format ?? ''} template · .${p.extension ?? ''} files`;
  if (p.type === 'faker') return `${p.localeName ? `${p.localeName} · ` : ''}${p.locale ?? ''}`;
  if (p.type === 'theme') return `${p.dark ? 'Dark' : 'Light'} base · ${Object.keys(p.tokens ?? {}).length} colour tokens`;
  return '';
}

export function PluginManagerSection({
  onPluginsChanged,
}: {
  /** Called after install/enable/disable/remove so theme options refresh. */
  onPluginsChanged?: () => void;
}) {
  const [dir, setDir] = useState('');
  const [plugins, setPlugins] = useState<PluginInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [sourcePath, setSourcePath] = useState('');
  const [busy, setBusy] = useState(false);
  const [confirmRemove, setConfirmRemove] = useState('');

  const refresh = useCallback(async () => {
    try {
      const list = await api.ListPlugins();
      setDir(list.dir);
      setPlugins(list.plugins ?? []);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { void refresh(); }, [refresh]);

  const act = async (fn: () => Promise<string>) => {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      const message = await fn();
      if (message) setNotice(message);
      await refresh();
      onPluginsChanged?.();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  const install = (path: string) => act(async () => {
    const info = await api.InstallPlugin(path.trim());
    setSourcePath('');
    return `Installed ${info.name} ${info.version} (${TYPE_LABEL[info.type] ?? info.type})`;
  });

  const pick = async (kind: 'zip' | 'folder') => {
    setError('');
    try {
      const path = kind === 'zip' ? await api.PickPluginZip() : await api.PickPluginFolder();
      if (path) {
        setSourcePath(path);
        await install(path);
      }
    } catch (e) {
      setError(errorMessage(e));
    }
  };

  return (
    <div className="plugin-manager">
      <h4 className="settings-section-h">Plugins</h4>
      <p className="hint">
        Plugins are declarative JSON manifests only — exporter templates, faker
        locales and theme colours. No plugin code ever runs, and plugins get no
        network or file access. Sample plugins ship in <code>examples/plugins/</code>.
      </p>
      {error && <div className="error-box" role="alert">{error}</div>}
      {notice && (
        <div className="notice-box">
          <Icon name="check" size={14} className="ok" /> {notice}
        </div>
      )}

      <div className="field">
        <label htmlFor="fld-plugin-source">Install from folder or .zip</label>
        <div className="plugin-install-row">
          <input
            id="fld-plugin-source" value={sourcePath} spellCheck={false}
            placeholder="Path to plugin folder or .zip (contains manifest.json)"
            onChange={(e) => setSourcePath(e.target.value)}
          />
          <button className="btn" disabled={busy || !sourcePath.trim()}
            onClick={() => void install(sourcePath)}>
            <Icon name="package" size={14} /> Install
          </button>
        </div>
        <div className="toolbar wrap" style={{ marginTop: 6 }}>
          <button className="btn small" disabled={busy} onClick={() => void pick('zip')}>
            <Icon name="folder" size={13} /> Choose .zip…
          </button>
          <button className="btn small" disabled={busy} onClick={() => void pick('folder')}>
            <Icon name="folder" size={13} /> Choose folder…
          </button>
          <span className="sp" />
          <button className="btn small" disabled={busy}
            onClick={() => void act(async () => `Plugins folder: ${await api.OpenPluginsFolder()}`)}>
            <Icon name="folder" size={13} /> Open plugins folder
          </button>
        </div>
        {dir && <p className="meta plugin-dir" title={dir}>{dir}</p>}
      </div>

      {loading && <LoadingState label="Loading plugins…" />}
      {!loading && plugins.length === 0 && (
        <p className="hint">
          No plugins installed yet. Install a sample from <code>examples/plugins/</code> —
          an XML or Markdown exporter, the Thai faker locale, or the Midnight Teal theme.
        </p>
      )}
      <div className="plugin-list">
        {plugins.map((p) => (
          <div key={p.id} className={`plugin-card${p.error ? ' broken' : ''}${!p.enabled ? ' disabled' : ''}`}>
            <div className="plugin-card-head">
              <span className="plugin-name">{p.name}</span>
              {p.type && <span className="badge">{TYPE_LABEL[p.type] ?? p.type}</span>}
              {p.version && <span className="meta">v{p.version}</span>}
              <span className="sp" />
              {!p.error && (
                <label className="switch plugin-switch">
                  <input
                    type="checkbox" checked={p.enabled} disabled={busy}
                    aria-label={`Enable ${p.name}`}
                    onChange={(e) => void act(async () => {
                      await api.SetPluginEnabled(p.id, e.target.checked);
                      return e.target.checked
                        ? `${p.name} enabled`
                        : `${p.name} disabled — it disappears from export, fake data and themes`;
                    })}
                  />
                  {p.enabled ? 'Enabled' : 'Disabled'}
                </label>
              )}
            </div>
            {(p.description || p.author) && (
              <p className="plugin-desc">
                {p.description}
                {p.author && <span className="meta"> — by {p.author}</span>}
              </p>
            )}
            {pluginDetail(p) && <p className="meta">{pluginDetail(p)} · id <code>{p.id}</code></p>}
            {p.error && (
              <div className="error-box" role="alert">
                <Icon name="warn" size={14} /> This plugin is not loaded: {p.error}
              </div>
            )}
            <div className="toolbar" style={{ marginBottom: 0 }}>
              <span className="sp" />
              {confirmRemove === p.id ? (
                <>
                  <span className="meta">Remove {p.name}?</span>
                  <button className="btn small danger" disabled={busy}
                    onClick={() => void act(async () => {
                      await api.RemovePlugin(p.id);
                      setConfirmRemove('');
                      return `Removed ${p.name}`;
                    })}>
                    <Icon name="trash" size={13} /> Remove
                  </button>
                  <button className="btn small" disabled={busy}
                    onClick={() => setConfirmRemove('')}>Keep</button>
                </>
              ) : (
                <button className="btn small" disabled={busy}
                  onClick={() => setConfirmRemove(p.id)}>
                  <Icon name="trash" size={13} /> Remove
                </button>
              )}
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}
