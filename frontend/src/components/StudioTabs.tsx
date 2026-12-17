import type { Dispatch, SetStateAction } from 'react';
import { Suspense } from 'react';
import { type Tab } from '../lib/profile';
import { type AuditEntry, type Profile, type SessionInfo, type TableInfo } from '../lib/api';
import { Icon, type IconName } from './Icon';
import { AuditList } from './editing';
import { AuditExportPanel, BackupStudioView, DataEngineeringView, MigrationStudioView, ProjectsView, TestingView } from './lazyViews';

export interface StudioTabsProps {
  tab: Tab;
  profiles: Profile[];
  session: SessionInfo | null;
  setError: Dispatch<SetStateAction<string>>;
  setNotice: Dispatch<SetStateAction<string>>;
  projectInitialPath: string;
  migrationOpened: boolean;
  changeTab: (next: Tab) => void;
  openExplore: (section: string, presetProfileId?: number) => void;
  tables: TableInfo[];
  history: import('../lib/api').HistoryEntry[];
  audit: AuditEntry[];
  refreshAudit: () => Promise<void>;
  refreshHistory: () => Promise<void>;
  auditLoading: boolean;
  setCompareOpened: Dispatch<SetStateAction<boolean>>;
}

// Moved verbatim from App.tsx (monolith split); UI/behaviour unchanged.
export function StudioTabs(props: StudioTabsProps) {
  const { tab, profiles, session, setError, setNotice, projectInitialPath, migrationOpened, changeTab, openExplore, tables, history, audit, refreshAudit, refreshHistory, auditLoading, setCompareOpened } = props;
  return (
    <>
          {tab === 'projects' && (
            <Suspense fallback={<p className="hint" role="status">Loading Projects…</p>}>
              <ProjectsView profiles={profiles} session={session}
                onError={setError} onNotice={setNotice}
                initialPath={projectInitialPath} />
            </Suspense>
          )}

          {migrationOpened && (
            <div style={{ display: tab === 'migration' ? 'block' : 'none' }}>
              <Suspense fallback={<p className="hint" role="status">Loading Migration Studio…</p>}>
                <MigrationStudioView profiles={profiles} session={session} onError={setError} />
              </Suspense>
            </div>
          )}

          {tab === 'dataeng' && (
            <Suspense fallback={<p className="hint" role="status">Loading Data Engineering…</p>}>
              <DataEngineeringView profiles={profiles} session={session}
                onError={setError} onNotice={setNotice}
                onOpenTool={(tool) => { if (tool === 'power') changeTab('power'); else openExplore(tool); }} />
            </Suspense>
          )}

          {tab === 'testing' && (
            <Suspense fallback={<p className="hint" role="status">Loading Testing Studio…</p>}>
              <TestingView profiles={profiles} session={session}
                onError={setError} onNotice={setNotice}
                onOpenTool={(tool) => openExplore(tool)} />
            </Suspense>
          )}

          {tab === 'backup' && (
            <Suspense fallback={<p className="hint" role="status">Loading Backup &amp; Restore studio…</p>}>
              <BackupStudioView profiles={profiles} session={session} tables={tables}
                onError={setError} onNotice={setNotice} />
            </Suspense>
          )}

          {tab === 'activity' && (
            <section className="tools-view" aria-label="Activity History">
              <div className="home-head">
                <div>
                  <h2>Activity History</h2>
                  <p className="hint">Unified timeline over the query-history and audit stores (mutations, DDL, import, restore, backup, pipeline runs and seed inserts are audit-logged).</p>
                </div>
                <button className="btn" onClick={() => { void refreshAudit(); void refreshHistory(); }}>
                  <Icon name="refresh" size={15} /> Refresh
                </button>
              </div>
              <h3 className="tools-group">Recent queries</h3>
              {history.length === 0
                ? <p className="hint">No queries recorded yet.</p>
                : <ul className="bottom-list">{history.slice(0, 30).map((h) => (
                    <li key={h.id} className={h.success ? '' : 'bottom-error'}>
                      <span className="hint">{new Date(h.createdAt).toLocaleString()}</span>{' '}
                      <code>{h.sql.replace(/\s+/g, ' ').slice(0, 140)}</code>{' '}
                      <span className="hint">{h.durationMs} ms{h.success ? '' : ` · ${h.error ?? 'failed'}`}</span>
                    </li>))}</ul>}
              <h3 className="tools-group">Compliance export (Professional)</h3>
              <Suspense fallback={<p className="hint" role="status">Loading Compliance Export…</p>}>
                <AuditExportPanel onNotice={setNotice} />
              </Suspense>
              <h3 className="tools-group">Audit log (mutations, DDL, import, restore)</h3>
              <AuditList entries={audit} loading={auditLoading} onRefresh={() => void refreshAudit()} />
            </section>
          )}

          {tab === 'tools' && (
            <section className="tools-view" aria-label="Tools">
              <div className="home-head">
                <div>
                  <h2>Tools</h2>
                  <p className="hint">Every tool in one place — pick a job. Writes always go through SQL preview and confirm.</p>
                </div>
              </div>
              <h3 className="tools-group">Studios</h3>
              <div className="conn-cards">
                {([
                  ['connections', 'database', 'Connections', 'Add, edit, group and favourite connection profiles.'],
                  ['projects', 'folder', 'Projects', 'Git-friendly project folders: schema, migrations, queries.'],
                  ['builder', 'sliders', 'Query Builder', 'Build queries visually, preview the SQL.'],
                  ['dataeng', 'shuffle', 'Data Engineering', 'Pipelines: map, transform, validate, batch-load.'],
                  ['testing', 'flask', 'Testing', 'Schema, integrity and SQL assertion suites.'],
                  ['activity', 'activity', 'Activity History', 'Query history, audit log and compliance export.'],
                ] as [Tab, IconName, string, string][]).map(([id, icon, label, desc]) => (
                  <button key={id} type="button" className="tool-card" onClick={() => changeTab(id)}>
                    <Icon name={icon} size={20} /><span className="tool-card-name">{label}</span><span className="hint">{desc}</span>
                  </button>
                ))}
              </div>
              <h3 className="tools-group">Find &amp; check</h3>
              <div className="conn-cards">
                {([
                  ['search', 'search', 'Global search', 'Search every table at once (Ctrl+Shift+F).'],
                  ['quality', 'check', 'Data quality', 'Duplicates, orphan keys, bad emails and phones.'],
                  ['perf', 'chart-line', 'Performance', 'Sizes, slow queries, health and growth.'],
                  ['users', 'users', 'Users & grants', 'Who can do what on this server.'],
                ] as [string, IconName, string, string][]).map(([id, icon, label, desc]) => (
                  <button key={id} type="button" className="tool-card" onClick={() => openExplore(id)}>
                    <Icon name={icon} size={20} /><span className="tool-card-name">{label}</span><span className="hint">{desc}</span>
                  </button>
                ))}
              </div>
              <h3 className="tools-group">Move &amp; compare data</h3>
              <div className="conn-cards">
                <button type="button" className="tool-card" onClick={() => changeTab('power')}>
                  <Icon name="compare" size={20} /><span className="tool-card-name">Data diff &amp; sync</span><span className="hint">Compare tables or query results, sync with preview.</span>
                </button>
                <button type="button" className="tool-card" onClick={() => changeTab('power')}>
                  <Icon name="mask" size={20} /><span className="tool-card-name">Anonymize copy</span><span className="hint">Mask names, emails and phones into a safe copy.</span>
                </button>
                <button type="button" className="tool-card" onClick={() => changeTab('power')}>
                  <Icon name="calendar-clock" size={20} /><span className="tool-card-name">Scheduled export</span><span className="hint">Hourly, daily or weekly exports while the app is open.</span>
                </button>
                <button type="button" className="tool-card" onClick={() => openExplore('crossdb')}>
                  <Icon name="layers" size={20} /><span className="tool-card-name">Cross-database</span><span className="hint">Join data across two connections or files.</span>
                </button>
              </div>
              <h3 className="tools-group">Design &amp; document</h3>
              <div className="conn-cards">
                <button type="button" className="tool-card" onClick={() => changeTab('erd')}>
                  <Icon name="hexagon" size={20} /><span className="tool-card-name">Schema Designer</span><span className="hint">Draft tables and relationships on a canvas, preview SQL, then apply.</span>
                </button>
                <button type="button" className="tool-card" onClick={() => { setCompareOpened(true); changeTab('compare'); }}>
                  <Icon name="compare" size={20} /><span className="tool-card-name">Compare &amp; snapshots</span><span className="hint">Schema diff, snapshots and migration preview.</span>
                </button>
                <button type="button" className="tool-card" onClick={() => openExplore('docs')}>
                  <Icon name="file" size={20} /><span className="tool-card-name">Schema docs</span><span className="hint">Markdown or HTML documentation for this database.</span>
                </button>
                <button type="button" className="tool-card" onClick={() => openExplore('notebook')}>
                  <Icon name="notebook" size={20} /><span className="tool-card-name">Notebook</span><span className="hint">SQL, notes and charts in one page.</span>
                </button>
              </div>
              <h3 className="tools-group">Other databases &amp; files</h3>
              <div className="conn-cards">
                <button type="button" className="tool-card" onClick={() => openExplore('redis')}>
                  <Icon name="layers" size={20} /><span className="tool-card-name">Redis</span><span className="hint">Browse keys, types and TTLs.</span>
                </button>
                <button type="button" className="tool-card" onClick={() => openExplore('mongo')}>
                  <Icon name="leaf" size={20} /><span className="tool-card-name">MongoDB</span><span className="hint">Collections and documents.</span>
                </button>
                <button type="button" className="tool-card" onClick={() => openExplore('files')}>
                  <Icon name="package" size={20} /><span className="tool-card-name">Data files</span><span className="hint">Parquet, CSV and JSON as tables.</span>
                </button>
                <button type="button" className="tool-card" onClick={() => openExplore('git')}>
                  <Icon name="git" size={20} /><span className="tool-card-name">Git sync</span><span className="hint">Sync saved queries with a Git repository.</span>
                </button>
              </div>
            </section>
          )}
    </>
  );
}
