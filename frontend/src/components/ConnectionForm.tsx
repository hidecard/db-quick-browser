import type { Dispatch, SetStateAction, ReactNode } from 'react';
import { defaultPort, driverLabel, isNoSQL, isSqlServer, profileSummary, type Tab } from '../lib/profile';
import { type AuditEntry, type Profile, type SSHKeyInfo, type SecretStoreInfo, type SessionInfo, type Settings } from '../lib/api';
import { DriverIcon, Icon } from './Icon';
import { AuditList } from './editing';
import { ColorPill, DriverPill, SshPill } from './profilePills';

export interface ConnectionFormProps {
  tab: Tab;
  secretInfo: SecretStoreInfo | null;
  form: Profile;
  urlInput: string;
  setUrlInput: Dispatch<SetStateAction<string>>;
  fillFromURL: () => Promise<void>;
  busy: boolean;
  urlNote: string;
  formTouched: boolean;
  setForm: Dispatch<SetStateAction<Profile>>;
  setDriver: (driver: string) => void;
  remote: boolean;
  browseSQLite: () => Promise<void>;
  connect: (profile: Profile, opts?: { table?: string; tab?: Tab }) => Promise<SessionInfo | null>;
  setUrlNote: Dispatch<SetStateAction<string>>;
  tlsField: ReactNode;
  caField: ReactNode;
  profiles: Profile[];
  sshKeyInfo: SSHKeyInfo | null;
  clearSshKeyPassphrase: () => Promise<void>;
  sshProblems: () => string[];
  settings: Settings;
  saveSettings: (next: Settings) => void;
  setColor: (color: string) => void;
  testConnection: () => Promise<void>;
  saveProfile: () => Promise<void>;
  resetForm: () => void;
  groupFilter: string;
  editProfile: (p: Profile) => void;
  deleteProfile: (p: Profile) => Promise<void>;
  audit: AuditEntry[];
  auditLoading: boolean;
  refreshAudit: () => Promise<void>;
}

// Moved verbatim from App.tsx (monolith split); UI/behaviour unchanged.
export function ConnectionForm(props: ConnectionFormProps) {
  const { tab, secretInfo, form, urlInput, setUrlInput, fillFromURL, busy, urlNote, formTouched, setForm, setDriver, remote, browseSQLite, connect, setUrlNote, tlsField, caField, profiles, sshKeyInfo, clearSshKeyPassphrase, sshProblems, settings, saveSettings, setColor, testConnection, saveProfile, resetForm, groupFilter, editProfile, deleteProfile, audit, auditLoading, refreshAudit } = props;
  return (
    <>
          {tab === 'conn' && (
            <section>
              {secretInfo && secretInfo.backend !== 'keyring' && (
                <div className="warn-banner">
                  <Icon name="warn" size={16} className="warn" /> <b>Password storage: {secretInfo.backend}</b>
                  {' — '}
                  {secretInfo.warning ?? 'The OS keyring is unavailable, so passwords cannot be stored in it right now.'}
                </div>
              )}

              <div className="card">
                <h3>{form.id ? 'Edit profile' : 'New connection'} ({driverLabel(form.driver)})</h3>
                <p>
                  SQLite, MySQL, PostgreSQL, SQL Server and Oracle open as SQL sessions.
                  Redis and MongoDB open in their Explore browsers (no SQL session).
                  Passwords are stored only in the OS keyring — never inside the profile.
                  You can also drop a .db file onto the window to open it right away.
                </p>

                <div className="field">
                  <label htmlFor="fld-app-3">Paste a connection URL (mysql://… · postgres://… · oracle://…)</label>
                  <div className="url-row">
                    <input id="fld-app-3"
                      value={urlInput} placeholder="mysql://user:password@host:3306/database"
                      autoComplete="off" spellCheck={false}
                      onChange={(e) => setUrlInput(e.target.value)}
                      onKeyDown={(e) => {
                        if (e.key === 'Enter') void fillFromURL();
                      }}
                    />
                    <button className="btn" disabled={busy || !urlInput.trim()} onClick={() => void fillFromURL()}>
                      Fill from URL
                    </button>
                  </div>
                  {urlNote && <p className="url-note">{urlNote}</p>}
                </div>

                <div className="form-grid">
                  <div className="field">
                    <label htmlFor="fld-app-4">Name</label>
                    <input id="fld-app-4" value={form.name} placeholder="atuthin-local"
                      aria-required="true"
                      aria-invalid={formTouched && !form.name.trim() ? true : undefined}
                      aria-describedby={formTouched && !form.name.trim() ? 'err-name' : undefined}
                      onChange={(e) => setForm({ ...form, name: e.target.value })} />
                    {formTouched && !form.name.trim() && <p className="field-error" id="err-name" role="alert">Name is required.</p>}
                  </div>
                  <div className="field">
                    <label htmlFor="fld-app-5">Database type</label>
                    <select id="fld-app-5" value={form.driver} onChange={(e) => setDriver(e.target.value)}>
                      <option value="sqlite">SQLite file</option>
                      <option value="mysql">MySQL</option>
                      <option value="postgres">PostgreSQL</option>
                      <option value="sqlserver">SQL Server</option>
                      <option value="oracle">Oracle</option>
                      <option value="redis">Redis (Explore browser)</option>
                      <option value="mongodb">MongoDB (Explore browser)</option>
                    </select>
                    <p className="hint">
                      {form.driver === 'redis' || form.driver === 'mongodb'
                        ? 'Opens in Explore — keys/documents, no SQL session.'
                        : form.driver === 'sqlite'
                          ? 'A local .db file. No server needed.'
                          : 'Opens as a SQL session: grid, SQL runner, ERD.'}
                    </p>
                  </div>
                </div>

                {!remote && (
                  <div className="field">
                    <label htmlFor="fld-app-6">SQLite file path</label>
                    <div className="url-row">
                      <input id="fld-app-6" value={form.path} placeholder="/path/to/database.db"
                        aria-required="true"
                        aria-invalid={formTouched && !form.path.trim() ? true : undefined}
                        aria-describedby={formTouched && !form.path.trim() ? 'err-path' : undefined}
                        onChange={(e) => setForm({ ...form, path: e.target.value })} />
                      <button className="btn" disabled={busy} onClick={() => void browseSQLite()}>
                        Browse…
                      </button>
                    </div>
                    {formTouched && !form.path.trim() && <p className="field-error" id="err-path" role="alert">SQLite file path is required.</p>}
                  </div>
                )}

                {remote && (
                  <>
                    <div className="form-grid">
                      <div className="field">
                        <label htmlFor="fld-app-7">Host</label>
                        <input id="fld-app-7" value={form.host} placeholder="db.example.com" autoComplete="off"
                          aria-required="true"
                          aria-invalid={formTouched && !form.host.trim() ? true : undefined}
                          aria-describedby={formTouched && !form.host.trim() ? 'err-host' : undefined}
                          onChange={(e) => setForm({ ...form, host: e.target.value })} />
                        {formTouched && !form.host.trim() && <p className="field-error" id="err-host" role="alert">Host is required.</p>}
                      </div>
                      <div className="field">
                        <label htmlFor="fld-app-8">Port</label>
                        <input id="fld-app-8"
                          type="number" min={1} max={65535}
                          value={form.port || ''} placeholder={String(defaultPort(form.driver))}
                          onChange={(e) => setForm({ ...form, port: Number(e.target.value) || 0 })}
                        />
                        <p className="hint">Default {defaultPort(form.driver)} for {driverLabel(form.driver)}.</p>
                      </div>
                    </div>
                    <div className="form-grid">
                      <div className="field">
                        <label htmlFor="fld-app-9">{form.driver === 'redis' ? 'Redis DB index' : form.driver === 'mongodb' ? 'MongoDB database' : form.driver === 'oracle' ? 'Service name' : 'Database'}</label>
                        <input id="fld-app-9"
                          value={form.database}
                          placeholder={form.driver === 'redis' ? '0' : form.driver === 'mongodb' ? 'atuthin' : form.driver === 'oracle' ? 'FREEPDB1' : 'easyzay'}
                          inputMode={form.driver === 'redis' ? 'numeric' : undefined}
                          autoComplete="off"
                          onChange={(e) => setForm({ ...form, database: e.target.value })} />
                        <p className="hint">
                          {form.driver === 'redis'
                            ? 'Numeric index, usually 0–15.'
                            : form.driver === 'mongodb'
                              ? 'Database name; also used as the auth source.'
                              : form.driver === 'oracle'
                                ? 'Service name (e.g. FREEPDB1), or sid:ORCL for a SID connection.'
                                : 'Database to open on connect.'}
                        </p>
                      </div>
                      <div className="field">
                        <label htmlFor="fld-app-10">Username{form.driver === 'redis' ? ' (optional, ACL user)' : ''}</label>
                        <input id="fld-app-10" value={form.username} placeholder="app_user" autoComplete="off"
                          onChange={(e) => setForm({ ...form, username: e.target.value })} />
                      </div>
                    </div>
                    <div className="field">
                      <label htmlFor="fld-app-11">Password</label>
                      <input id="fld-app-11"
                        type="password" autoComplete="new-password"
                        value={form.password ?? ''}
                        placeholder={form.hasPassword ? '•••••• (saved — blank keeps existing)' : 'Password'}
                        onChange={(e) => {
                          // A typed password overrides any URL-parsed one.
                          setForm({ ...form, password: e.target.value, draftToken: '' });
                          if (e.target.value) setUrlNote('');
                        }}
                      />
                      <p className="hint">Stored only in the OS keyring.</p>
                    </div>

                    <details className="advanced-box">
                      <summary>Advanced — TLS, schema, timeouts{isSqlServer(form.driver) ? ', SSH tunnel' : ''}</summary>
                      <div className="form-grid">
                        {(form.driver === 'postgres' || form.driver === 'sqlserver' || form.driver === 'oracle') && (
                          <div className="field">
                            <label htmlFor="fld-app-12">{form.driver === 'oracle' ? 'Owner (schema)' : 'Schema'}</label>
                            <input id="fld-app-12" value={form.schema}
                              placeholder={form.driver === 'sqlserver' ? 'dbo' : form.driver === 'oracle' ? 'login user' : 'public'}
                              autoComplete="off"
                              onChange={(e) => setForm({ ...form, schema: e.target.value })} />
                            <p className="hint">{form.driver === 'oracle'
                              ? 'Owner whose tables are browsed. Blank = your login user.'
                              : `Default ${form.driver === 'sqlserver' ? 'dbo' : 'public'}.`}</p>
                          </div>
                        )}
                        {tlsField}
                      </div>
                      {caField}
                      <div className="form-grid">
                        <div className="field">
                          <label htmlFor="fld-app-13">Connect timeout (seconds)</label>
                          <input id="fld-app-13" type="number" min={1} max={120} value={form.connectTimeoutSec || ''}
                            placeholder="5"
                            onChange={(e) => setForm({ ...form, connectTimeoutSec: Number(e.target.value) || 0 })} />
                        </div>
                        <div className="field">
                          <label htmlFor="fld-app-14">Query timeout (seconds)</label>
                          <input id="fld-app-14" type="number" min={1} max={3600} value={form.queryTimeoutSec || ''}
                            placeholder="30"
                            onChange={(e) => setForm({ ...form, queryTimeoutSec: Number(e.target.value) || 0 })} />
                        </div>
                      </div>
                      {isNoSQL(form.driver) && (
                        <p className="hint">SSH tunnel is not available for Redis/MongoDB profiles yet — connect directly or through your own tunnel.</p>
                      )}
                    {isSqlServer(form.driver) && (<>
                    <label className="switch">
                      <input
                        type="checkbox" checked={form.sshEnabled}
                        onChange={(e) => setForm({ ...form, sshEnabled: e.target.checked })}
                      />
                      <Icon name="lock-key" size={15} /> <b>SSH tunnel</b>
                      <span className="meta">Reach the database through an SSH server (bastion / jump host)</span>
                    </label>
                    {form.sshEnabled && (
                      <div className="ssh-box">
                        <div className="form-grid">
                          <div className="field">
                            <label htmlFor="ssh-host">SSH host *</label>
                            <input id="ssh-host" value={form.sshHost} placeholder="bastion.example.com"
                              autoComplete="off" aria-required="true"
                              onChange={(e) => setForm({ ...form, sshHost: e.target.value })} />
                          </div>
                          <div className="field">
                            <label htmlFor="ssh-port">SSH port</label>
                            <input id="ssh-port" type="number" min={1} max={65535}
                              value={form.sshPort || ''} placeholder="22"
                              onChange={(e) => setForm({ ...form, sshPort: Number(e.target.value) || 0 })} />
                          </div>
                        </div>
                        <div className="form-grid">
                          <div className="field">
                            <label htmlFor="ssh-user">SSH user *</label>
                            <input id="ssh-user" value={form.sshUser} placeholder="deploy"
                              autoComplete="off" aria-required="true"
                              onChange={(e) => setForm({ ...form, sshUser: e.target.value })} />
                          </div>
                          <div className="field">
                            <label htmlFor="ssh-key">Private key path</label>
                            <input id="ssh-key" value={form.sshKeyPath} placeholder="~/.ssh/id_ed25519 (blank = SSH agent)"
                              autoComplete="off" spellCheck={false}
                              onChange={(e) => setForm({ ...form, sshKeyPath: e.target.value })} />
                          </div>
                        </div>
                        <div className="form-grid">
                          <div className="field">
                            <label htmlFor="ssh-password">SSH password</label>
                            <input id="ssh-password" type="password" autoComplete="new-password"
                              value={form.sshPassword ?? ''}
                              placeholder={form.sshHasPassword ? '•••••• (saved — blank keeps existing)' : 'Only if no key / agent'}
                              onChange={(e) => setForm({ ...form, sshPassword: e.target.value })} />
                          </div>
                          <div className="field">
                            <label htmlFor="ssh-hostkey">Host-key policy</label>
                            <select id="ssh-hostkey" value={form.sshHostKeyPolicy || 'strict'}
                              onChange={(e) => setForm({ ...form, sshHostKeyPolicy: e.target.value as Profile['sshHostKeyPolicy'] })}>
                              <option value="strict">Strict — verify against known_hosts (recommended)</option>
                              <option value="accept-new">Accept new — trust the key on first use, reject if it changes later</option>
                            </select>
                          </div>
                        </div>
                        {sshKeyInfo && form.sshKeyPath.trim() && (
                          <p className="hint" role="status">
                            <Icon name={sshKeyInfo.encrypted ? 'lock-key' : sshKeyInfo.valid ? 'check' : 'warn'} size={13} />{' '}
                            {sshKeyInfo.message}
                          </p>
                        )}
                        {(sshKeyInfo?.encrypted || form.sshHasKeyPassphrase) && (
                          <div className="field">
                            <label htmlFor="ssh-key-passphrase">SSH key passphrase</label>
                            <div className="url-row">
                              <input id="ssh-key-passphrase" type="password" autoComplete="new-password"
                                value={form.sshKeyPassphrase ?? ''}
                                placeholder={form.sshHasKeyPassphrase ? '•••••• (saved — blank keeps existing)' : 'Passphrase for this private key'}
                                aria-describedby="ssh-key-passphrase-hint"
                                onChange={(e) => setForm({ ...form, sshKeyPassphrase: e.target.value, sshClearKeyPassphrase: false })} />
                              {(form.sshHasKeyPassphrase || (form.sshKeyPassphrase ?? '')) && (
                                <button type="button" className="btn" disabled={busy}
                                  onClick={() => void clearSshKeyPassphrase()}
                                  title={form.sshHasKeyPassphrase ? 'Delete the stored key passphrase from the OS keyring' : 'Clear the typed passphrase'}>
                                  Clear passphrase
                                </button>
                              )}
                            </div>
                            <p className="hint" id="ssh-key-passphrase-hint">
                              This key is passphrase-protected. The passphrase is stored only in the OS keyring
                              and is never shown again — leave blank to keep the saved one.
                            </p>
                          </div>
                        )}
                        <p className="hint">
                          {form.sshHostKeyPolicy === 'accept-new'
                            ? 'Accept-new: first connection trusts whatever key the server presents (TOFU) — a changed key later is rejected. Use strict with a known_hosts entry for production bastions.'
                            : 'Strict: the server key must already be in ~/.ssh/known_hosts; unknown or changed keys fail the connection.'}
                          {' '}The SSH password is stored only in the OS keyring. The database host/port must be the address as reached from inside the tunnel.
                        </p>
                        {sshProblems().length > 0 && (
                          <div className="warn-banner" role="alert">
                            {sshProblems().map((x) => <div key={x}><Icon name="warn" size={14} className="warn" /> {x}</div>)}
                          </div>
                        )}
                      </div>
                    )}
                    </>)}
                    </details>
                  </>
                )}

                <div className="form-grid">
                  <div className="field">
                    <label htmlFor="fld-app-15">Group</label>
                    <div className="inline-fields">
                      <input id="fld-app-15" value={form.group} placeholder="Local / Staging / Prod / custom…"
                        list="conn-groups"
                        onChange={(e) => setForm({ ...form, group: e.target.value })} />
                      <datalist id="conn-groups">
                        <option value="Local" /><option value="Staging" /><option value="Prod" />
                        {[...new Set(profiles.map((p) => p.group).filter(Boolean))].map((g) => (
                          <option key={g} value={g} />
                        ))}
                      </datalist>
                      <input type="color" aria-label="Group color" title="Group color"
                        value={settings.groupColors?.[form.group] ?? '#0f766e'}
                        disabled={!form.group}
                        onChange={(e) => saveSettings({ ...settings, groupColors: { ...settings.groupColors, [form.group]: e.target.value } })} />
                    </div>
                  </div>
                  <div className="field">
                    <label htmlFor="fld-app-16">Color label</label>
                    <select id="fld-app-16" value={form.color} onChange={(e) => setColor(e.target.value)}>
                      <option value="local">Local</option>
                      <option value="staging">Staging</option>
                      <option value="prod">Production</option>
                    </select>
                  </div>
                </div>

                {!isNoSQL(form.driver) && (
                  <div className="field">
                    <label>Read replicas</label>
                    {profiles.filter((p) => p.driver === form.driver && p.id !== form.id).length === 0 ? (
                      <p className="hint">Save another {driverLabel(form.driver)} profile first, then link it here: reads (grid, SELECT, export, EXPLAIN) will run on the replica, writes always on this primary.</p>
                    ) : (
                      <>
                        <div className="replica-list">
                          {profiles.filter((p) => p.driver === form.driver && p.id !== form.id).map((p) => (
                            <label key={p.id} className="switch">
                              <input
                                type="checkbox"
                                checked={(form.replicaProfileIds ?? []).includes(p.id)}
                                onChange={(e) => setForm({
                                  ...form,
                                  replicaProfileIds: e.target.checked
                                    ? [...(form.replicaProfileIds ?? []), p.id]
                                    : (form.replicaProfileIds ?? []).filter((id) => id !== p.id),
                                })}
                              />
                              <DriverIcon driver={p.driver} size={14} /> {p.name}
                              <span className="meta">{profileSummary(p)}</span>
                            </label>
                          ))}
                        </div>
                        <p className="hint">First reachable replica wins; if it is down, reads fall back to this primary with a notice. Replica lag is yours to watch — results are badged with where they ran.</p>
                      </>
                    )}
                  </div>
                )}

                <label className="switch">
                  <input
                    type="checkbox" checked={form.readOnly}
                    disabled={form.color === 'prod'}
                    onChange={(e) => setForm({ ...form, readOnly: e.target.checked })}
                  />
                  <Icon name="lock" size={15} /> <b>Read-Only</b>
                  <span className="meta">
                    {form.color === 'prod'
                      ? 'Production = read-only'
                      : 'When ON, writes are completely blocked (database session-level lock)'}
                  </span>
                </label>
                <div className="toolbar">
                  <button className="btn" disabled={busy} onClick={() => void testConnection()}><Icon name="check" size={15} /> Test Connection</button>
                  <button className="btn primary" disabled={busy} onClick={() => void saveProfile()}>Save profile</button>
                  {form.id !== 0 && (
                    <button className="btn" onClick={resetForm}>New</button>
                  )}
                </div>
              </div>

              <div className="card">
                <h3>Saved profiles</h3>
                {profiles.length === 0 && <p className="hint">No profiles yet. Fill in the form above to create your first connection.</p>}
                {profiles.filter((p) => !groupFilter || (groupFilter === '__favourites' ? p.favourite : p.group === groupFilter)).map((p) => (
                  <div key={p.id} className="profile-row">
                    <span className="profile-main">
                      <DriverIcon driver={p.driver} /> <b>{p.name}</b>
                      <span className="meta">
                        {p.group ? `${p.group} · ` : ''}{profileSummary(p)}
                      </span>
                    </span>
                    <DriverPill driver={p.driver} />
                    <SshPill profile={p} />
                    <ColorPill profile={p} />
                    <button className="btn" disabled={busy} onClick={() => void connect(p)}
                      title={isNoSQL(p.driver) ? `Open in Explore (${driverLabel(p.driver)} browser)` : 'Connect'}>
                      {isNoSQL(p.driver) ? 'Explore' : 'Connect'}</button>
                    <button className="btn" onClick={() => editProfile(p)}>Edit</button>
                    <button className="btn danger" onClick={() => void deleteProfile(p)}>Delete</button>
                  </div>
                ))}
                <p className="hint" style={{ marginTop: 10 }}>
                  Color labels: <span className="pill local">LOCAL</span> green{' '}
                  <span className="pill stage">STAGING</span> yellow{' '}
                  <span className="pill prod">PROD · RO</span> red — so you can tell at a glance which database you are in.
                </p>
              </div>

              <AuditList entries={audit} loading={auditLoading} onRefresh={() => void refreshAudit()} />
            </section>
          )}
    </>
  );
}
