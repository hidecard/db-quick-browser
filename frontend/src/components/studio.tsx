// Database Engineering Studio shell components (Phase 1, docs/STUDIO_SPEC.md
// §2-§4.1): 13-item studio sidebar, menu bar, workspace tabs, inspector,
// bottom panel, dashboard and honest hub/placeholder screens. These frame
// the existing views — no engine feature is reimplemented here.
import { useEffect, useRef, useState } from 'react';
import { Icon, DriverIcon, type IconName } from './Icon';
import {
  api,
  type AuditEntry, type HistoryEntry, type ObjectProperties, type Page,
  type PoolStatus, type Profile, type RecentProject, type SessionInfo,
  type TableDetail, type TableInfo,
} from '../lib/api';

export type StudioTab =
  | 'home' | 'grid' | 'sql' | 'conn' | 'erd' | 'compare' | 'power'
  | 'explore' | 'builder' | 'tools'
  | 'connections' | 'projects' | 'migration' | 'dataeng' | 'testing'
  | 'backup' | 'activity';

export const TAB_LABELS: Record<StudioTab, string> = {
  home: 'Overview', connections: 'Connections', projects: 'Projects',
  sql: 'SQL Studio', erd: 'Schema Designer', builder: 'Query Builder',
  migration: 'Migration Studio', grid: 'Data Studio', explore: 'Explore',
  dataeng: 'Data Engineering', testing: 'Testing', backup: 'Backup & Restore',
  activity: 'Activity History', conn: 'Connection', compare: 'Compare & snapshots',
  power: 'Data tools', tools: 'All tools',
};

export const TAB_ICONS: Record<StudioTab, IconName> = {
  home: 'home', connections: 'database', projects: 'folder', sql: 'code',
  erd: 'hexagon', builder: 'sliders', migration: 'branch', grid: 'grid',
  explore: 'gauge', dataeng: 'shuffle', testing: 'flask', backup: 'archive',
  activity: 'activity', conn: 'database', compare: 'compare',
  power: 'tools', tools: 'tools',
};

/** The 13 primary studio destinations (spec §2.2). `primary` items stay in
 *  the 390px bottom bar; the rest live behind its More sheet. */
export const STUDIO_NAV: { id: StudioTab; label: string; icon: IconName; primary?: boolean }[] = [
  { id: 'home', label: 'Overview', icon: 'home', primary: true },
  { id: 'connections', label: 'Connections', icon: 'database', primary: true },
  { id: 'projects', label: 'Projects', icon: 'folder' },
  { id: 'sql', label: 'SQL Studio', icon: 'code', primary: true },
  { id: 'erd', label: 'Schema Designer', icon: 'hexagon' },
  { id: 'builder', label: 'Query Builder', icon: 'sliders' },
  { id: 'migration', label: 'Migration Studio', icon: 'branch' },
  { id: 'grid', label: 'Data Studio', icon: 'grid', primary: true },
  { id: 'explore', label: 'Performance', icon: 'gauge' },
  { id: 'dataeng', label: 'Data Engineering', icon: 'shuffle' },
  { id: 'testing', label: 'Testing', icon: 'flask' },
  { id: 'backup', label: 'Backup & Restore', icon: 'archive' },
  { id: 'activity', label: 'Activity History', icon: 'activity' },
];

/** Which sidebar item lights up for each workspace tab. Performance routes
 *  to Explore (perf section by default from the sidebar); other Explore
 *  sections keep Performance lit only while perf is the section. */
export function navActiveFor(tab: StudioTab, exploreSection: string): StudioTab | '' {
  if (tab === 'conn') return 'connections';
  if (tab === 'compare') return 'migration';
  if (tab === 'power') return 'dataeng';
  if (tab === 'tools') return '';
  if (tab === 'explore') return exploreSection === 'perf' ? 'explore' : '';
  return tab;
}

export function StudioSidebar({ tab, exploreSection, collapsed, onNavigate, onSettings }: {
  tab: StudioTab;
  exploreSection: string;
  collapsed: boolean;
  onNavigate: (id: StudioTab) => void;
  onSettings: () => void;
}) {
  const [moreOpen, setMoreOpen] = useState(false);
  const active = navActiveFor(tab, exploreSection);
  const go = (id: StudioTab) => { setMoreOpen(false); onNavigate(id); };
  return (
    <nav className={collapsed ? 'rail studio-nav collapsed' : 'rail studio-nav'} aria-label="Studio"
      onKeyDown={(e) => {
        if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(e.key)) return;
        const items = [...e.currentTarget.querySelectorAll<HTMLElement>('.rail-item:not(.nav-more)')];
        const idx = items.indexOf(document.activeElement as HTMLElement);
        if (idx < 0) return;
        e.preventDefault();
        const next = e.key === 'Home' ? 0
          : e.key === 'End' ? items.length - 1
          : (idx + (e.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length;
        items[next].focus();
      }}>
      {STUDIO_NAV.map(({ id, label, icon, primary }) => (
        <button key={id} type="button"
          className={`rail-item${active === id ? ' on' : ''}${primary ? ' nav-primary' : ' nav-secondary'}`}
          aria-current={active === id ? 'page' : undefined} title={label} aria-label={label}
          onClick={() => go(id)}>
          <Icon name={icon} size={18} /><span className="rail-label">{label}</span>
        </button>
      ))}
      <button type="button" className="rail-item nav-more" title="More studios" aria-label="More studios"
        aria-expanded={moreOpen} onClick={() => setMoreOpen((v) => !v)}>
        <Icon name="menu" size={18} /><span className="rail-label">More</span>
      </button>
      <span className="sp" />
      <button type="button" className="rail-item nav-settings" title="Settings" aria-label="Settings" onClick={onSettings}>
        <Icon name="gear" size={18} /><span className="rail-label">Settings</span>
      </button>
      {moreOpen && (
        <div className="nav-sheet" role="menu" aria-label="All studios">
          {STUDIO_NAV.filter((n) => !n.primary).map(({ id, label, icon }) => (
            <button key={id} type="button" role="menuitem"
              className={active === id ? 'nav-sheet-item on' : 'nav-sheet-item'}
              onClick={() => go(id)}>
              <Icon name={icon} size={17} /> {label}
            </button>
          ))}
          <button type="button" role="menuitem" className="nav-sheet-item"
            onClick={() => { setMoreOpen(false); onSettings(); }}>
            <Icon name="gear" size={17} /> Settings
          </button>
        </div>
      )}
    </nav>
  );
}

// --- Menu bar ---------------------------------------------------------------

export interface MenuItem {
  label: string;
  hint?: string;
  disabled?: boolean;
  /** Why the item is disabled — shown as tooltip + suffix, never a dead item. */
  reason?: string;
  action?: () => void;
}
export interface MenuDef { label: string; items: MenuItem[] }

export function MenuBar({ menus }: { menus: MenuDef[] }) {
  const [open, setOpen] = useState<string>('');
  const [compactOpen, setCompactOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open && !compactOpen) return undefined;
    const onDoc = (e: MouseEvent) => {
      if (!ref.current?.contains(e.target as Node)) { setOpen(''); setCompactOpen(false); }
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') { setOpen(''); setCompactOpen(false); }
    };
    document.addEventListener('mousedown', onDoc);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('mousedown', onDoc);
      document.removeEventListener('keydown', onKey);
    };
  }, [open, compactOpen]);

  const item = (it: MenuItem, key: string) => (
    <button key={key} type="button" role="menuitem" className="menu-item"
      disabled={it.disabled}
      title={it.disabled && it.reason ? it.reason : undefined}
      onClick={() => { setOpen(''); setCompactOpen(false); it.action?.(); }}>
      <span className="menu-item-label">{it.label}
        {it.disabled && it.reason && <span className="menu-item-reason"> — {it.reason}</span>}
      </span>
      {it.hint && <span className="menu-item-hint">{it.hint}</span>}
    </button>
  );

  return (
    <div className="menubar-wrap" ref={ref}>
      <div className="menubar" role="menubar" aria-label="Application menu">
        {menus.map((m) => (
          <div key={m.label} className="menu-root">
            <button type="button" role="menuitem" className={open === m.label ? 'menu-top on' : 'menu-top'}
              aria-haspopup="menu" aria-expanded={open === m.label}
              onClick={() => setOpen(open === m.label ? '' : m.label)}
              onMouseEnter={() => { if (open) setOpen(m.label); }}>
              {m.label}
            </button>
            {open === m.label && (
              <div className="menu-drop" role="menu" aria-label={m.label}>
                {m.items.map((it, i) => item(it, `${m.label}-${i}`))}
              </div>
            )}
          </div>
        ))}
      </div>
      <button type="button" className="btn small menu-compact" aria-haspopup="menu"
        aria-expanded={compactOpen} onClick={() => setCompactOpen((v) => !v)}>
        <Icon name="menu" size={15} /> Menu
      </button>
      {compactOpen && (
        <div className="menu-drop menu-drop-compact" role="menu" aria-label="Application menu">
          {menus.map((m) => (
            <div key={m.label}>
              <p className="menu-group">{m.label}</p>
              {m.items.map((it, i) => item(it, `c-${m.label}-${i}`))}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

// --- Workspace tabs -----------------------------------------------------------

export function WorkspaceTabs({ tabs, active, sessionName, readOnly, dirty, onSelect, onClose, onReorder }: {
  tabs: StudioTab[];
  active: StudioTab;
  sessionName: string;
  readOnly: boolean;
  dirty: Partial<Record<StudioTab, boolean>>;
  onSelect: (t: StudioTab) => void;
  onClose: (t: StudioTab) => void;
  onReorder: (from: StudioTab, to: StudioTab) => void;
}) {
  const [drag, setDrag] = useState<StudioTab | ''>('');
  return (
    <nav className="ws-tabs" aria-label="Workspace">
    <div className="ws-tablist">
      {tabs.map((t) => (
        <div key={t} className={t === active ? 'ws-tab on' : 'ws-tab'}
          draggable
          onDragStart={() => setDrag(t)}
          onDragOver={(e) => e.preventDefault()}
          onDrop={(e) => { e.preventDefault(); if (drag && drag !== t) onReorder(drag, t); setDrag(''); }}
          onAuxClick={(e) => { if (e.button === 1) onClose(t); }}
          title={`${TAB_LABELS[t]}${sessionName ? ` · ${sessionName}` : ''}${readOnly ? ' · read-only' : ''} — drag to reorder, middle-click to close`}>
          <button type="button" aria-current={t === active ? 'page' : undefined} className="ws-tab-main"
            onClick={() => onSelect(t)}>
            <Icon name={TAB_ICONS[t]} size={14} />
            <span className="ws-tab-label">{TAB_LABELS[t]}</span>
            {sessionName && t !== 'home' && t !== 'projects' && (
              <span className="ws-tab-conn">
                <span className="status-dot on" aria-hidden="true" />
                <span className="ws-tab-conn-name">{sessionName}</span>
                {readOnly && <Icon name="lock" size={11} />}
              </span>
            )}
            {dirty[t] && <span className="ws-tab-dirty" aria-label="unsaved changes" title="Unsaved changes" />}
          </button>
          {tabs.length > 1 && (
            <button type="button" className="ws-tab-close" aria-label={`Close ${TAB_LABELS[t]} tab`}
              onClick={() => onClose(t)}>
              <Icon name="x" size={12} />
            </button>
          )}
        </div>
      ))}
    </div>
    </nav>
  );
}

// --- Inspector ----------------------------------------------------------------

export function Inspector({ session, profile, detail, tableCount, pool, objectProps, onClose, onOpenErd, onDesigner, onOpenData, onReconnect, onRefreshPool }: {
  session: SessionInfo | null;
  profile: Profile | undefined;
  detail: TableDetail | null;
  tableCount: number;
  pool?: PoolStatus | null;
  objectProps?: ObjectProperties | null;
  onClose: () => void;
  onOpenErd: () => void;
  onDesigner: () => void;
  onOpenData: () => void;
  onReconnect?: () => void;
  onRefreshPool?: () => void;
}) {
  return (
    <aside className="inspector" aria-label="Inspector">
      <div className="inspector-head">
        <h2>Inspector</h2>
        <button type="button" className="icon-btn" aria-label="Close inspector" onClick={onClose}>
          <Icon name="x" size={15} />
        </button>
      </div>
      {!session && (
        <>
          <p className="hint">No active connection. Connect from Overview or Connections and the selected connection / table properties will appear here.</p>
          <h3>Getting started</h3>
          <ol className="inspector-steps">
            <li>Connect — add a profile (passwords stay in the OS keyring).</li>
            <li>Explore — tables appear in the explorer tree.</li>
            <li>Query / design — SQL Studio, Schema Designer, Data Studio.</li>
          </ol>
        </>
      )}
      {session && (
        <>
          <h3>Connection</h3>
          <dl className="inspector-dl">
            <div><dt>Name</dt><dd>{session.profileName}</dd></div>
            <div><dt>Driver</dt><dd>{session.driver} {session.serverVersion}</dd></div>
            <div><dt>Access</dt><dd>{session.readOnly ? 'READ-ONLY (session-locked)' : 'Read-write'}</dd></div>
            {profile && <div><dt>Environment</dt><dd>{profile.color === 'prod' ? 'PROD' : profile.color === 'staging' ? 'STAGING' : 'LOCAL'}{profile.group ? ` · ${profile.group}` : ''}</dd></div>}
            {session.replicaName && <div><dt>Reads route to</dt><dd>{session.replicaName}</dd></div>}
            <div><dt>Objects</dt><dd>{tableCount} tables / views</dd></div>
            {profile && (
              <div><dt>Timeouts</dt><dd>connect {profile.connectTimeoutSec}s · query {profile.queryTimeoutSec}s</dd></div>
            )}
            <div><dt>Pool</dt><dd>
              {pool?.supported
                ? `${pool.open} open · ${pool.inUse} in use · ${pool.idle} idle${pool.waitCount > 0 ? ` · waited ${pool.waitCount}× (${pool.waitDurationMs} ms)` : ' · no waits'}`
                : 'n/a'}
            </dd></div>
          </dl>
          {pool?.note && <p className="hint">{pool.note}</p>}
          <div className="inspector-actions">
            {onReconnect && (
              <button type="button" className="btn small" onClick={onReconnect}>
                <Icon name="refresh" size={14} /> Reconnect
              </button>
            )}
            {onRefreshPool && (
              <button type="button" className="btn small" onClick={onRefreshPool}>
                <Icon name="gauge" size={14} /> Pool status
              </button>
            )}
          </div>
        </>
      )}
      {session && detail && (
        <>
          <h3>Table — {detail.table.name}</h3>
          <dl className="inspector-dl">
            <div><dt>Type</dt><dd>{detail.table.type}</dd></div>
            <div><dt>Rows (est.)</dt><dd>{detail.table.rowEstimate >= 0 ? detail.table.rowEstimate.toLocaleString() : 'n/a'}</dd></div>
            <div><dt>Size</dt><dd>
              {objectProps && objectProps.detail.table.name === detail.table.name
                ? (objectProps.sizeBytes >= 0
                  ? `${(objectProps.sizeBytes / 1024).toLocaleString(undefined, { maximumFractionDigits: 1 })} KiB`
                  : 'n/a')
                : '…'}
            </dd></div>
            <div><dt>Editable</dt><dd>{detail.editable ? `Yes — key: ${detail.keyColumns.join(', ') || 'PK'}` : `No — ${detail.editReason ?? 'no key'}`}</dd></div>
          </dl>
          <h3>Columns ({detail.columns.length})</h3>
          <ul className="inspector-cols">
            {detail.columns.map((c) => {
              const fk = detail.foreignKeys.find((f) => f.fromColumn === c.name);
              return (
                <li key={c.name}>
                  <span className="inspector-col-name">{c.name}</span>
                  <span className="hint">
                    {c.type}{c.pk ? ' · PK' : ''}{fk ? ` · FK → ${fk.toTable}.${fk.toColumn}` : ''}
                    {c.notNull ? ' · NOT NULL' : ''}{c.hasDefault ? ` · default ${c.defaultValue ?? ''}` : ''}
                  </span>
                </li>
              );
            })}
          </ul>
          {detail.indexes.length > 0 && (
            <>
              <h3>Indexes ({detail.indexes.length})</h3>
              <ul className="inspector-cols">
                {detail.indexes.map((ix) => (
                  <li key={ix.name}><span className="inspector-col-name">{ix.name}</span>
                    <span className="hint">{ix.unique ? 'unique · ' : ''}{ix.columns.join(', ')}</span></li>
                ))}
              </ul>
            </>
          )}
          {detail.foreignKeys.length > 0 && (
            <>
              <h3>Foreign keys ({detail.foreignKeys.length})</h3>
              <ul className="inspector-cols">
                {detail.foreignKeys.map((fk, i) => (
                  <li key={i}><span className="inspector-col-name">{fk.fromColumn}</span>
                    <span className="hint">→ {fk.toTable}.{fk.toColumn}</span></li>
                ))}
              </ul>
            </>
          )}
          <div className="inspector-actions">
            <button type="button" className="btn small" onClick={onOpenData}><Icon name="grid" size={14} /> Open data</button>
            <button type="button" className="btn small" onClick={onOpenErd}><Icon name="hexagon" size={14} /> Schema Designer</button>
            <button type="button" className="btn small" disabled={session.readOnly}
              title={session.readOnly ? 'Read-only connection — designer is disabled' : undefined}
              onClick={onDesigner}><Icon name="tools" size={14} /> Table designer</button>
          </div>
        </>
      )}
      {session && !detail && (
        <p className="hint">Select a table in the explorer to inspect its columns, indexes and foreign keys here.</p>
      )}
    </aside>
  );
}

// --- Bottom panel -------------------------------------------------------------

export interface StudioMessage { time: string; kind: 'notice' | 'error'; text: string }

export function BottomPanel({ open, tab, onTab, onToggle, messages, audit, history, page, detailName }: {
  open: boolean;
  tab: 'results' | 'messages' | 'logs' | 'history';
  onTab: (t: 'results' | 'messages' | 'logs' | 'history') => void;
  onToggle: () => void;
  messages: StudioMessage[];
  audit: AuditEntry[];
  history: HistoryEntry[];
  page: Page | null;
  detailName: string;
}) {
  const tabs = [
    ['results', 'Results'], ['messages', 'Messages'], ['logs', 'Logs'], ['history', 'History'],
  ] as const;
  return (
    <section className={open ? 'bottom-panel open' : 'bottom-panel'} aria-label="Bottom panel">
      <div className="bottom-head">
        <div className="bottom-tabs" role="tablist" aria-label="Bottom panel tabs">
          {tabs.map(([id, label]) => (
            <button key={id} type="button" role="tab" aria-selected={tab === id}
              className={tab === id && open ? 'bottom-tab on' : 'bottom-tab'}
              onClick={() => { onTab(id); if (!open) onToggle(); }}>
              {label}
              {id === 'messages' && messages.length > 0 && <span className="bottom-count">{messages.length}</span>}
            </button>
          ))}
        </div>
        <span className="sp" />
        <button type="button" className="icon-btn" aria-label={open ? 'Collapse bottom panel (Ctrl+J)' : 'Expand bottom panel (Ctrl+J)'}
          aria-expanded={open} onClick={onToggle}>
          <Icon name={open ? 'chevron-down' : 'chevron-up'} size={15} />
        </button>
      </div>
      {open && (
        <div className="bottom-body">
          {tab === 'results' && (
            page
              ? <p className="hint">{detailName}: page {page.page}, {page.rows.length} rows
                  {page.hasMore ? ' (more available)' : ''} · {page.durationMs} ms.
                  SQL results stay in the SQL Studio tab (spec §2.1 default).</p>
              : <p className="hint">No grid result yet — open a table in Data Studio, or run a query in SQL Studio (results appear in that tab).</p>
          )}
          {tab === 'messages' && (
            messages.length === 0
              ? <p className="hint">No messages this session. Connection, job and update notices land here.</p>
              : <ul className="bottom-list">{messages.map((m, i) => (
                  <li key={i} className={m.kind === 'error' ? 'bottom-error' : ''}>
                    <span className="hint">{m.time}</span> {m.text}
                  </li>))}</ul>
          )}
          {tab === 'logs' && (
            audit.length === 0
              ? <p className="hint">No audit entries yet. Mutations, DDL, imports and restores are logged here (audit log).</p>
              : <ul className="bottom-list">{audit.slice(0, 30).map((a) => (
                  <li key={a.id}><span className="hint">{new Date(a.createdAt).toLocaleString()}</span>{' '}
                    <b>{a.kind}</b> {a.table} · {a.profileName} · {a.affected} row(s)</li>))}</ul>
          )}
          {tab === 'history' && (
            history.length === 0
              ? <p className="hint">No queries run yet. Query history (per connection) will appear here and in Activity History.</p>
              : <ul className="bottom-list">{history.slice(0, 30).map((h) => (
                  <li key={h.id} className={h.success ? '' : 'bottom-error'}>
                    <span className="hint">{new Date(h.createdAt).toLocaleString()}</span>{' '}
                    <code>{h.sql.replace(/\s+/g, ' ').slice(0, 120)}</code>{' '}
                    <span className="hint">{h.durationMs} ms{h.success ? '' : ` · ${h.error ?? 'failed'}`}</span>
                  </li>))}</ul>
          )}
        </div>
      )}
    </section>
  );
}

// --- Dashboard ----------------------------------------------------------------

export interface DashboardProps {
  profiles: Profile[];
  session: SessionInfo | null;
  tables: TableInfo[];
  audit: AuditEntry[];
  history: HistoryEntry[];
  appVersion: string;
  secretBackend: string;
  isMock: boolean;
  busy: boolean;
  driverLabel: (d: string) => string;
  profileSummary: (p: Profile) => string;
  colorPill: (p: Profile) => React.ReactNode;
  onNewConnection: () => void;
  onNewSql: () => void;
  onOpenProject: () => void;
  onOpenRecentProject?: (path: string) => void;
  onCreateErd: () => void;
  onImport: () => void;
  onCompare: () => void;
  onConnect: (p: Profile, tab?: StudioTab) => void;
  onEdit: (p: Profile) => void;
  onToggleFavourite?: (p: Profile) => void;
  onOpenConnections: () => void;
  onOpenActivity: () => void;
  onOpenPerformance: () => void;
  onOpenDataFile: () => void;
}

export function Dashboard(p: DashboardProps) {
  const [recentProjects, setRecentProjects] = useState<RecentProject[]>([]);
  useEffect(() => {
    let live = true;
    api.ListRecentProjects()
      .then((list) => { if (live) setRecentProjects(list.slice(0, 4)); })
      .catch(() => { /* dashboard stays honest without recents */ });
    return () => { live = false; };
  }, []);
  const favourites = p.profiles.filter((prof) => prof.favourite);
  const failed = p.profiles.filter((prof) => prof.lastTestAt && !prof.lastTestOk);
  const recent = [...p.profiles]
    .sort((a, b) => Number(b.favourite) - Number(a.favourite)
      || (b.lastUsedAt || '').localeCompare(a.lastUsedAt || ''))
    .slice(0, 4);
  const tableCount = p.tables.filter((t) => t.type !== 'view').length;
  const viewCount = p.tables.filter((t) => t.type === 'view').length;
  const rowTotal = p.tables.reduce((s, t) => s + (t.rowEstimate > 0 ? t.rowEstimate : 0), 0);
  const activity = [
    ...p.history.map((h) => ({
      at: h.createdAt, kind: 'Query', ok: h.success,
      text: h.sql.replace(/\s+/g, ' ').slice(0, 90),
    })),
    ...p.audit.map((a) => ({
      at: a.createdAt, kind: a.kind, ok: true,
      text: `${a.table || 'database'} · ${a.profileName} · ${a.affected} row(s)`,
    })),
  ].sort((a, b) => b.at.localeCompare(a.at)).slice(0, 8);

  const quick: [IconName, string, () => void, boolean, string][] = [
    ['plus', 'New connection', p.onNewConnection, false, ''],
    ['code', 'New SQL query', p.onNewSql, false, ''],
    ['folder', 'Open project', p.onOpenProject, false, 'Git-friendly project folder: schema, migrations, queries, diagrams'],
    ['hexagon', 'Open Schema Designer', p.onCreateErd, !p.session, 'Connect first'],
    ['upload', 'Import data', p.onImport, !p.session, 'Connect first'],
    ['compare', 'Compare schema', p.onCompare, false, ''],
  ];

  return (
    <section className="dashboard" aria-label="Overview dashboard">
      <div className="home-head">
        <div>
          <h2>Database Engineering Studio</h2>
          <p className="hint">Design. Query. Compare. Engineer. — v{p.appVersion}
            {p.isMock ? ' · browser mock, sample data' : ''}. Read-only connections are locked at the database session level.</p>
        </div>
        <button type="button" className="btn primary" onClick={p.onNewConnection}>
          <Icon name="plus" size={15} /> New connection
        </button>
      </div>

      <div className="quick-actions" aria-label="Quick actions">
        {quick.map(([icon, label, fn, disabled, reason]) => (
          <button key={label} type="button" className="btn" disabled={disabled}
            title={disabled ? reason : (reason || undefined)} onClick={fn}>
            <Icon name={icon} size={15} /> {label}
          </button>
        ))}
      </div>

      {recentProjects.length > 0 && (
        <article className="dash-card" aria-label="Recent projects" style={{ marginBottom: 14 }}>
          <h3><Icon name="folder" size={16} /> Recent projects</h3>
          <div className="conn-cards dash-conns">
            {recentProjects.map((r) => (
              <article key={r.path} className="conn-card">
                <div className="conn-card-top">
                  <Icon name="folder" size={18} />
                  <div className="conn-card-name">
                    <h3>{r.name}</h3>
                    <span className="hint">{r.path}</span>
                  </div>
                  <span className={r.exists ? 'pill local' : 'pill prod'}>
                    {r.exists ? 'EXISTS' : 'MISSING'}
                  </span>
                </div>
                <p className="hint">Last opened {new Date(r.lastOpenedAt).toLocaleString()}</p>
                <div className="conn-card-actions">
                  <button type="button" className="btn" disabled={!r.exists}
                    onClick={() => (p.onOpenRecentProject ?? p.onOpenProject)(r.path)}>
                    Open project
                  </button>
                </div>
              </article>
            ))}
          </div>
        </article>
      )}

      {p.profiles.length === 0 ? (
        <div className="empty-state">
          <div className="empty-icon" aria-hidden="true"><Icon name="database" size={40} /></div>
          <h2>No connections yet</h2>
          <p>1. Connect — SQLite, MySQL, PostgreSQL, SQL Server, Oracle, Redis or MongoDB (passwords stay in the OS keyring).
            2. Explore — browse tables in Data Studio. 3. Query / design — SQL Studio and Schema Designer.</p>
          <button type="button" className="btn primary" onClick={p.onNewConnection}>
            <Icon name="plus" size={15} /> Add your first connection
          </button>
          <button type="button" className="btn" onClick={p.onOpenDataFile}>
            <Icon name="package" size={15} /> Open a data file instead
          </button>
        </div>
      ) : (
        <div className="dash-grid">
          <article className="dash-card" aria-label="Connection overview">
            <h3><Icon name="database" size={16} /> Connections</h3>
            <div className="dash-stats">
              <div><b>{p.profiles.length}</b><span>Total</span></div>
              <div><b>{p.session ? 1 : 0}</b><span>Active</span></div>
              <div><b>{failed.length}</b><span>Failed (last test)</span></div>
              <div><b>{favourites.length}</b><span>Favourites</span></div>
            </div>
            <p className="hint">
              {failed.length > 0
                ? `Last test failed: ${failed.map((prof) => prof.name).join(', ')}. `
                : 'No failed connection tests recorded. '}
              Star a connection to pin it here and in Connections.
            </p>
            <button type="button" className="btn small" onClick={p.onOpenConnections}>Manage connections</button>
          </article>

          <article className="dash-card" aria-label="Database overview">
            <h3><Icon name="layers" size={16} /> Database overview</h3>
            {p.session ? (
              <>
                <div className="dash-stats">
                  <div><b>{tableCount}</b><span>Tables</span></div>
                  <div><b>{viewCount}</b><span>Views</span></div>
                  <div><b>{rowTotal > 0 ? rowTotal.toLocaleString() : 'n/a'}</b><span>Rows (est.)</span></div>
                  <div><b>n/a</b><span>Total size</span></div>
                </div>
                <p className="hint">{p.session.profileName} · {p.driverLabel(p.session.driver)} {p.session.serverVersion}
                  {p.session.readOnly ? ' · READ-ONLY' : ''}. Size and routines live in Performance where the driver exposes them.</p>
                <button type="button" className="btn small" onClick={p.onOpenPerformance}>Open Performance</button>
              </>
            ) : (
              <p className="hint">Connect to a database to see its tables, views and row estimates here. Nothing is estimated for disconnected profiles.</p>
            )}
          </article>

          <article className="dash-card" aria-label="System information">
            <h3><Icon name="info" size={16} /> System</h3>
            <dl className="inspector-dl">
              <div><dt>Version</dt><dd>v{p.appVersion}</dd></div>
              <div><dt>Backend</dt><dd>{p.isMock ? 'Browser mock (sample data)' : 'Go + Wails v2 (local)'}</dd></div>
              <div><dt>Drivers</dt><dd>SQLite · MySQL · MariaDB · PostgreSQL · SQL Server · Oracle · Redis · MongoDB</dd></div>
              <div><dt>Secrets</dt><dd>{p.secretBackend || 'OS keyring'}</dd></div>
              <div><dt>App storage</dt><dd>SQLite app.db in the OS config folder (size in Settings → Storage)</dd></div>
            </dl>
          </article>

          <article className="dash-card dash-wide" aria-label="Favourite and recent connections">
            <h3><Icon name="star" size={16} /> Favourite &amp; recent connections</h3>
            <div className="conn-cards dash-conns">
              {recent.map((prof) => (
                <article key={prof.id} className={p.session?.profileId === prof.id ? 'conn-card on' : 'conn-card'}>
                  <div className="conn-card-top">
                    <DriverIcon driver={prof.driver} />
                    <div className="conn-card-name">
                      <h3>{prof.name}</h3>
                      <span className="hint">{p.driverLabel(prof.driver)}{prof.group ? ` · ${prof.group}` : ''}</span>
                    </div>
                    {p.colorPill(prof)}
                    {p.onToggleFavourite && (
                      <button type="button"
                        className={prof.favourite ? 'icon-btn fav-on' : 'icon-btn'}
                        aria-pressed={prof.favourite}
                        aria-label={`${prof.favourite ? 'Remove favourite' : 'Mark favourite'} ${prof.name}`}
                        title={prof.favourite ? 'Favourite — click to remove' : 'Mark as favourite'}
                        onClick={() => p.onToggleFavourite?.(prof)}>
                        <Icon name="star" size={16} />
                      </button>
                    )}
                  </div>
                  <p className="conn-card-meta" title={p.profileSummary(prof)}>{p.profileSummary(prof)}</p>
                  <p className="hint">
                    {p.session?.profileId === prof.id ? 'Connected now'
                      : prof.lastUsedAt ? `Last used ${new Date(prof.lastUsedAt).toLocaleString()}` : 'Not used yet'}
                    {prof.readOnly ? ' · read-only' : ''}
                    {prof.lastTestAt && !prof.lastTestOk
                      ? ` · last test failed${prof.lastTestError ? `: ${prof.lastTestError}` : ''}` : ''}
                  </p>
                  <div className="conn-card-actions">
                    <button type="button" className="btn primary" disabled={p.busy} onClick={() => p.onConnect(prof)}>
                      <Icon name="zap" size={14} /> Open
                    </button>
                    {prof.driver !== 'redis' && prof.driver !== 'mongodb' && (
                      <button type="button" className="btn" disabled={p.busy} onClick={() => p.onConnect(prof, 'sql')}>
                        <Icon name="code" size={14} /> SQL
                      </button>
                    )}
                    <button type="button" className="btn" onClick={() => p.onEdit(prof)}>
                      <Icon name="edit" size={14} /> Edit
                    </button>
                  </div>
                </article>
              ))}
              <article className="conn-card conn-card-file">
                <div className="conn-card-top">
                  <Icon name="package" size={22} />
                  <div className="conn-card-name">
                    <h3>Data file</h3>
                    <span className="hint">Parquet · CSV · JSON</span>
                  </div>
                </div>
                <p className="conn-card-meta">Query a file like a table (read-only).</p>
                <div className="conn-card-actions">
                  <button type="button" className="btn" onClick={p.onOpenDataFile}>
                    <Icon name="folder" size={14} /> Open data file
                  </button>
                </div>
              </article>
            </div>
          </article>

          <article className="dash-card dash-wide" aria-label="Recent activity">
            <h3><Icon name="activity" size={16} /> Recent activity</h3>
            {activity.length === 0 ? (
              <p className="hint">No queries, schema changes, migrations or backups recorded yet. They will appear here from the query-history and audit stores.</p>
            ) : (
              <ul className="bottom-list">
                {activity.map((a, i) => (
                  <li key={i} className={a.ok ? '' : 'bottom-error'}>
                    <span className="pill driver">{a.kind}</span>{' '}
                    <span className="hint">{new Date(a.at).toLocaleString()}</span> {a.text}
                  </li>
                ))}
              </ul>
            )}
            <button type="button" className="btn small" onClick={p.onOpenActivity}>Open Activity History</button>
          </article>
        </div>
      )}
    </section>
  );
}

// --- Hub / placeholder screens --------------------------------------------------

export interface HubTool {
  icon: IconName; label: string; desc: string;
  action?: () => void; disabled?: boolean; reason?: string;
}

export function HubScreen({ title, phaseNote, tools }: {
  title: string; phaseNote: string; tools: HubTool[];
}) {
  return (
    <section className="tools-view" aria-label={title}>
      <div className="home-head">
        <div>
          <h2>{title}</h2>
          <p className="hint">{phaseNote}</p>
        </div>
      </div>
      <div className="conn-cards">
        {tools.map((t) => (
          <button key={t.label} type="button" className="tool-card" disabled={t.disabled}
            title={t.disabled && t.reason ? t.reason : undefined} onClick={t.action}>
            <Icon name={t.icon} size={20} />
            <span className="tool-card-name">{t.label}</span>
            <span className="hint">{t.desc}{t.disabled && t.reason ? ` (${t.reason})` : ''}</span>
          </button>
        ))}
      </div>
    </section>
  );
}
