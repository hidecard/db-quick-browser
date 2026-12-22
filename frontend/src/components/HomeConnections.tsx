import type { Dispatch, SetStateAction } from 'react';
import { EmptyState } from './State';
import { driverLabel, emptyProfile, isNoSQL, normalizeProfile, profileSummary, type Tab } from '../lib/profile';
import { isWails, type AuditEntry, type PoolStatus, type Profile, type SecretStoreInfo, type SessionInfo, type TableInfo } from '../lib/api';
import { DriverIcon, Icon } from './Icon';
import { ColorPill } from './profilePills';
import { Dashboard } from './studio';

export interface HomeConnectionsProps {
  tab: Tab;
  profiles: Profile[];
  session: SessionInfo | null;
  tables: TableInfo[];
  audit: AuditEntry[];
  history: import('../lib/api').HistoryEntry[];
  appVersion: string;
  secretInfo: SecretStoreInfo | null;
  busy: boolean;
  setForm: Dispatch<SetStateAction<Profile>>;
  changeTab: (next: Tab) => void;
  setProjectInitialPath: Dispatch<SetStateAction<string>>;
  setShowImport: Dispatch<SetStateAction<boolean>>;
  setCompareOpened: Dispatch<SetStateAction<boolean>>;
  connect: (profile: Profile, opts?: { table?: string; tab?: Tab }) => Promise<SessionInfo | null>;
  toggleFavourite: (profile: Profile) => Promise<void>;
  openExplore: (section: string, presetProfileId?: number) => void;
  connSearch: string;
  setConnSearch: Dispatch<SetStateAction<string>>;
  groupFilter: string;
  setGroupFilter: Dispatch<SetStateAction<string>>;
  connFavOnly: boolean;
  setConnFavOnly: Dispatch<SetStateAction<boolean>>;
  poolStatus: PoolStatus | null;
  duplicateConnection: (profile: Profile) => Promise<void>;
  testConnectionCard: (profile: Profile) => Promise<void>;
  manualReconnect: () => void;
  refreshPool: () => Promise<void>;
}

// Moved verbatim from App.tsx (monolith split); UI/behaviour unchanged.
export function HomeConnections(props: HomeConnectionsProps) {
  const { tab, profiles, session, tables, audit, history, appVersion, secretInfo, busy, setForm, changeTab, setProjectInitialPath, setShowImport, setCompareOpened, connect, toggleFavourite, openExplore, connSearch, setConnSearch, groupFilter, setGroupFilter, connFavOnly, setConnFavOnly, poolStatus, duplicateConnection, testConnectionCard, manualReconnect, refreshPool } = props;
  return (
    <>
          {tab === 'home' && (
            <Dashboard
              profiles={profiles} session={session} tables={tables}
              audit={audit} history={history} appVersion={appVersion}
              secretBackend={secretInfo ? `Password storage: ${secretInfo.backend}` : ''}
              isMock={!isWails()} busy={busy}
              driverLabel={driverLabel} profileSummary={profileSummary}
              colorPill={(prof) => <ColorPill profile={prof} />}
              onNewConnection={() => { setForm(emptyProfile()); changeTab('conn'); }}
              onNewSql={() => { changeTab('sql'); window.dispatchEvent(new CustomEvent('dbqb:new-query-tab')); }}
              onOpenProject={() => changeTab('projects')}
              onOpenRecentProject={(path) => { setProjectInitialPath(path); changeTab('projects'); }}
              onCreateErd={() => changeTab('erd')}
              onImport={() => setShowImport(true)}
              onCompare={() => { setCompareOpened(true); changeTab('compare'); }}
              onConnect={(prof, target) => void connect(prof, target ? { tab: target } : undefined)}
              onEdit={(prof) => { setForm(normalizeProfile(prof)); changeTab('conn'); }}
              onToggleFavourite={(prof) => void toggleFavourite(prof)}
              onOpenConnections={() => changeTab('connections')}
              onOpenActivity={() => changeTab('activity')}
              onOpenPerformance={() => openExplore('perf')}
              onOpenDataFile={() => openExplore('files')}
            />
          )}

          {tab === 'connections' && (
            <section className="tools-view" aria-label="Connections">
              <div className="home-head">
                <div>
                  <h2>Connections</h2>
                  <p className="hint">Connection manager — favourites, duplicate, test with last-result tracking, pool status and reconnect. Passwords stay in the OS keyring; read-only profiles are locked at the database session level.</p>
                </div>
                <button className="btn primary" onClick={() => { setForm(emptyProfile()); changeTab('conn'); }}>
                  <Icon name="plus" size={15} /> New connection
                </button>
              </div>
              {profiles.length === 0 ? (
                <div className="empty-state">
                  <div className="empty-icon" aria-hidden="true"><Icon name="database" size={40} /></div>
                  <h2>No connections yet</h2>
                  <p>Add SQLite, MySQL, PostgreSQL, SQL Server, Oracle, Redis or MongoDB — passwords stay in the OS keyring.</p>
                  <button className="btn primary" onClick={() => changeTab('conn')}><Icon name="plus" size={15} /> Add your first connection</button>
                </div>
              ) : (
                <>
                  <div className="conn-filters" role="search" aria-label="Filter connections">
                    <input className="search" placeholder="Search name, host, database, group…"
                      aria-label="Search connections" value={connSearch}
                      onChange={(e) => setConnSearch(e.target.value)} />
                    <select className="search" aria-label="Filter by group" value={groupFilter}
                      onChange={(e) => setGroupFilter(e.target.value)}>
                      <option value="">All groups</option>
                      <option value="__favourites">Favourites</option>
                      {[...new Set(profiles.map((prof) => prof.group).filter(Boolean))].map((g) => (
                        <option key={g} value={g}>{g}</option>
                      ))}
                    </select>
                    <button type="button" className={connFavOnly ? 'btn primary' : 'btn'}
                      aria-pressed={connFavOnly} onClick={() => setConnFavOnly((v) => !v)}>
                      <Icon name="star" size={14} /> Favourites only
                    </button>
                  </div>
                  {(() => {
                    const q = connSearch.trim().toLowerCase();
                    const shown = [...profiles]
                      .sort((a, b) => Number(b.favourite) - Number(a.favourite)
                        || (b.lastUsedAt || '').localeCompare(a.lastUsedAt || '')
                        || a.name.localeCompare(b.name))
                      .filter((prof) => (!connFavOnly || prof.favourite)
                        && (!groupFilter || (groupFilter === '__favourites'
                          ? prof.favourite : prof.group === groupFilter))
                        && (!q || [prof.name, prof.host, prof.database, prof.group, prof.driver, prof.username]
                          .join(' ').toLowerCase().includes(q)));
                    if (shown.length === 0) {
                      return <EmptyState compact icon="search" title="No connection matches" hint="Try a different search, or clear the filters to see every connection." action={<button type="button" className="btn primary" onClick={() => { setConnSearch(''); setGroupFilter(''); setConnFavOnly(false); }}>Clear filters</button>} />;
                    }
                    return (
                      <div className="conn-cards">
                        {shown.map((prof) => {
                          const active = session?.profileId === prof.id;
                          return (
                            <article key={prof.id} className={active ? 'conn-card on' : 'conn-card'}>
                              <div className="conn-card-top">
                                <DriverIcon driver={prof.driver} />
                                <div className="conn-card-name">
                                  <h3>{prof.name}</h3>
                                  <span className="hint">{driverLabel(prof.driver)}{prof.group ? ` · ${prof.group}` : ''}</span>
                                </div>
                                <ColorPill profile={prof} />
                                <button type="button"
                                  className={prof.favourite ? 'icon-btn fav-on' : 'icon-btn'}
                                  aria-pressed={prof.favourite}
                                  aria-label={`${prof.favourite ? 'Remove favourite' : 'Mark favourite'} ${prof.name}`}
                                  title={prof.favourite ? 'Favourite — click to remove' : 'Mark as favourite'}
                                  onClick={() => void toggleFavourite(prof)}>
                                  <Icon name="star" size={16} />
                                </button>
                              </div>
                              <p className="conn-card-meta" title={profileSummary(prof)}>{profileSummary(prof)}</p>
                              <p className="hint">
                                {active ? 'Connected now' : prof.lastUsedAt ? `Last used ${new Date(prof.lastUsedAt).toLocaleString()}` : 'Not used yet'}
                                {prof.readOnly ? ' · read-only' : ''}
                                {` · timeouts connect ${prof.connectTimeoutSec}s / query ${prof.queryTimeoutSec}s`}
                              </p>
                              {prof.lastTestAt && (
                                <p className={prof.lastTestOk ? 'hint' : 'hint conn-test-failed'}>
                                  {prof.lastTestOk
                                    ? `Last test OK · ${new Date(prof.lastTestAt).toLocaleString()}`
                                    : `Last test failed · ${new Date(prof.lastTestAt).toLocaleString()}${prof.lastTestError ? ` · ${prof.lastTestError}` : ''}`}
                                </p>
                              )}
                              {active && poolStatus && (
                                <p className="hint" title={poolStatus.note}>
                                  Pool: {poolStatus.supported
                                    ? `${poolStatus.open} open · ${poolStatus.inUse} in use · ${poolStatus.idle} idle${poolStatus.waitCount > 0 ? ` · waited ${poolStatus.waitCount}× (${poolStatus.waitDurationMs} ms)` : ' · no waits'}`
                                    : 'n/a'}
                                </p>
                              )}
                              <div className="conn-card-actions">
                                <button className="btn primary" disabled={busy} aria-busy={busy} onClick={() => void connect(prof)}>
                                  <Icon name="zap" size={14} /> Open
                                </button>
                                {!isNoSQL(prof.driver) && (
                                  <button className="btn" disabled={busy} onClick={() => void connect(prof, { tab: 'sql' })}>
                                    <Icon name="code" size={14} /> SQL
                                  </button>
                                )}
                                <button className="btn" onClick={() => { setForm(normalizeProfile(prof)); changeTab('conn'); }}>
                                  <Icon name="edit" size={14} /> Edit
                                </button>
                                <button className="btn" onClick={() => void duplicateConnection(prof)}
                                  title="Duplicate this connection (password copied in the keyring, never shown)">
                                  <Icon name="copy" size={14} /> Duplicate
                                </button>
                                <button className="btn" disabled={busy} aria-busy={busy} onClick={() => void testConnectionCard(prof)}>
                                  <Icon name="check" size={14} /> Test
                                </button>
                                {active && (
                                  <>
                                    <button className="btn" onClick={manualReconnect}
                                      title="Reconnect this session (open transactions roll back)">
                                      <Icon name="refresh" size={14} /> Reconnect
                                    </button>
                                    <button className="btn" onClick={() => void refreshPool()}>
                                      <Icon name="gauge" size={14} /> Pool
                                    </button>
                                  </>
                                )}
                              </div>
                            </article>
                          );
                        })}
                      </div>
                    );
                  })()}
                </>
              )}
            </section>
          )}
    </>
  );
}
