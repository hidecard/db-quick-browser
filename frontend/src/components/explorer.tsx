// Database Explorer tree (Studio Phase 2, spec §4.3):
import { EmptyState, LoadingState } from './State';
// connection -> database/schema -> Tables / Views / Functions /
// Procedures / Triggers (honest per-driver subset from the backend
// note) -> columns. Routines and columns lazy-load on expand; large
// schemas render in capped pages with "show more". Context menu
// (right-click or the row's menu button): open data, new query, ERD,
// compare, copy name, properties.
import { useCallback, useEffect, useRef, useState } from 'react';
import { Icon, DriverIcon } from './Icon';
import {
  api, errorMessage,
  type ColumnInfo, type Profile, type RoutineInfo, type RoutinesResult,
  type SessionInfo, type TableInfo,
} from '../lib/api';

export interface ExplorerProps {
  session: SessionInfo | null;
  profile: Profile | undefined;
  tables: TableInfo[];
  detailName: string;
  pinnedNames: string[];
  recentNames: string[];
  onOpenTable(name: string): void;
  onTogglePin(name: string): void;
  onNewQuery(table: string): void;
  onOpenErd(): void;
  onCompare(): void;
  onProperties(table: string): void;
  onRefresh(): void;
  onSearchAll(): void;
  onNotice(msg: string): void;
  onError(msg: string): void;
}

const PAGE = 100;

interface MenuState { table: TableInfo; x: number; y: number }

export function ExplorerTree(p: ExplorerProps) {
  const [filter, setFilter] = useState('');
  const [openGroups, setOpenGroups] = useState<Record<string, boolean>>({ tables: true, views: true });
  const [caps, setCaps] = useState<Record<string, number>>({});
  const [routines, setRoutines] = useState<RoutinesResult | null>(null);
  const [routinesBusy, setRoutinesBusy] = useState(false);
  const [expanded, setExpanded] = useState<Record<string, ColumnInfo[] | 'loading'>>({});
  const [menu, setMenu] = useState<MenuState | null>(null);
  const menuRef = useRef<HTMLDivElement>(null);

  // New session: drop cached routines/columns (never leak across connections).
  const sessionId = p.session?.id ?? '';
  useEffect(() => {
    setRoutines(null);
    setExpanded({});
    setMenu(null);
    setFilter('');
  }, [sessionId]);

  useEffect(() => {
    if (!menu) return undefined;
    const onDoc = (e: MouseEvent) => {
      if (!menuRef.current?.contains(e.target as Node)) setMenu(null);
    };
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') setMenu(null); };
    document.addEventListener('mousedown', onDoc);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('mousedown', onDoc);
      document.removeEventListener('keydown', onKey);
    };
  }, [menu]);

  const loadRoutines = useCallback(async () => {
    if (!p.session || routines || routinesBusy) return;
    setRoutinesBusy(true);
    try {
      setRoutines(await api.ListRoutines(p.session.id));
    } catch (e) {
      setRoutines({
        supported: false, driver: p.session.driver,
        note: `Routine introspection failed: ${errorMessage(e)}`, routines: [],
      });
    } finally {
      setRoutinesBusy(false);
    }
  }, [p.session, routines, routinesBusy]);

  const toggleGroup = (id: string) => {
    setOpenGroups((cur) => ({ ...cur, [id]: !cur[id] }));
    if (id === 'routines') void loadRoutines();
  };

  const toggleTable = async (name: string) => {
    if (expanded[name]) {
      setExpanded((cur) => {
        const next = { ...cur };
        delete next[name];
        return next;
      });
      return;
    }
    if (!p.session) return;
    setExpanded((cur) => ({ ...cur, [name]: 'loading' }));
    try {
      const detail = await api.DescribeTable(p.session.id, name);
      setExpanded((cur) => ({ ...cur, [name]: detail.columns ?? [] }));
    } catch (e) {
      setExpanded((cur) => {
        const next = { ...cur };
        delete next[name];
        return next;
      });
      p.onError(errorMessage(e));
    }
  };

  const copyName = async (name: string) => {
    try {
      await navigator.clipboard.writeText(name);
      p.onNotice(`Copied: ${name}`);
    } catch {
      p.onError('Clipboard unavailable in this window');
    }
  };

  if (!p.session) {
    return (
      <>
        <h2 className="side-section">Navigator</h2>
        <p className="hint">Select a connection above. Schemas, tables, views and routines will appear here as a tree.</p>
      </>
    );
  }

  const q = filter.trim().toLowerCase();
  const match = (name: string) => !q || name.toLowerCase().includes(q);
  const tableList = p.tables.filter((t) => t.type !== 'view' && match(t.name));
  const viewList = p.tables.filter((t) => t.type === 'view' && match(t.name));
  const routineKinds: [string, string][] = [
    ['function', 'Functions'], ['procedure', 'Procedures'],
    ['trigger', 'Triggers'], ['aggregate', 'Aggregates'],
    ['window', 'Window functions'], ['package', 'Packages'],
  ];
  const dbLabel = p.profile
    ? (p.profile.driver === 'sqlite'
      ? (p.profile.path.split(/[\\/]/).pop() ?? p.profile.path)
      : `${p.profile.database}${p.profile.schema ? ` · ${p.profile.schema}` : ''}`)
    : '';

  const renderRow = (t: TableInfo) => {
    const pinned = p.pinnedNames.includes(t.name);
    const cols = expanded[t.name];
    return (
      <div key={t.name} className="tree-node">
        <div
          className={p.detailName === t.name ? 'tbl on' : 'tbl'}
          onContextMenu={(e) => {
            e.preventDefault();
            setMenu({ table: t, x: e.clientX, y: e.clientY });
          }}
        >
          <button type="button" className="tree-toggle"
            aria-label={`${cols ? 'Collapse' : 'Expand'} columns of ${t.name}`}
            aria-expanded={Boolean(cols)}
            onClick={() => void toggleTable(t.name)}>
            <Icon name={cols ? 'chevron-down' : 'chevron-right'} size={12} />
          </button>
          <button
            type="button"
            className={pinned ? 'pin-btn pinned' : 'pin-btn'}
            title={pinned ? 'Unpin table' : 'Pin table'}
            aria-label={`${pinned ? 'Unpin' : 'Pin'} table ${t.name}`} aria-pressed={pinned}
            onClick={() => p.onTogglePin(t.name)}
          ><Icon name="pin" size={13} /></button>
          <button type="button" className="tbl-main"
            aria-current={p.detailName === t.name ? 'true' : undefined}
            aria-label={`Open ${t.type} ${t.name}`}
            title={`${t.name} — right-click for actions`}
            onClick={() => p.onOpenTable(t.name)}>
            <Icon name={t.type === 'view' ? 'eye' : 'grid'} size={13} /> {t.name}
          </button>
          <span>{t.type === 'view' ? 'view' : t.rowEstimate >= 0 ? t.rowEstimate.toLocaleString() : '—'}</span>
          <button type="button" className="tree-menu-btn"
            aria-label={`Actions for ${t.name}`} aria-haspopup="menu"
            onClick={(e) => {
              const rect = (e.currentTarget as HTMLElement).getBoundingClientRect();
              setMenu({ table: t, x: rect.left, y: rect.bottom + 2 });
            }}>
            <Icon name="menu" size={13} />
          </button>
        </div>
        {cols === 'loading' && <p className="hint tree-cols">Loading columns…</p>}
        {Array.isArray(cols) && (
          <ul className="tree-cols" aria-label={`Columns of ${t.name}`}>
            {cols.map((c) => (
              <li key={c.name}>
                <span>{c.name}</span>
                <span className="hint">{c.type}{c.pk ? ' · PK' : ''}{c.notNull ? ' · NOT NULL' : ''}</span>
              </li>
            ))}
            {cols.length === 0 && <li className="hint">No columns reported.</li>}
          </ul>
        )}
      </div>
    );
  };

  const renderGroup = (id: string, label: string, items: TableInfo[]) => {
    const open = q ? true : Boolean(openGroups[id]);
    const cap = caps[id] ?? PAGE;
    return (
      <div key={id} className="tree-group">
        <button type="button" className="tree-group-head" aria-expanded={open}
          onClick={() => toggleGroup(id)}>
          <Icon name={open ? 'chevron-down' : 'chevron-right'} size={12} />
          <span>{label}</span>
          <span className="hint">{items.length}</span>
        </button>
        {open && (
          <div className="tree-group-body">
            {items.slice(0, cap).map(renderRow)}
            {items.length === 0 && <p className="hint">{q ? 'No match.' : `No ${label.toLowerCase()}.`}</p>}
            {items.length > cap && (
              <button type="button" className="btn small" style={{ marginTop: 4 }}
                onClick={() => setCaps((cur) => ({ ...cur, [id]: cap + PAGE }))}>
                Show more ({cap} / {items.length})
              </button>
            )}
          </div>
        )}
      </div>
    );
  };

  const renderRoutine = (r: RoutineInfo) => (
    <div key={`${r.kind}:${r.name}:${r.table ?? ''}`} className="tbl tree-routine"
      title={`${r.kind} ${r.name}${r.table ? ` on ${r.table}` : ''}${r.returnType ? ` returns ${r.returnType}` : ''}${r.language ? ` · ${r.language}` : ''}`}>
      <span className="tree-toggle" aria-hidden="true"><Icon name="code" size={12} /></span>
      <button type="button" className="tbl-main" aria-label={`Copy name of ${r.kind} ${r.name}`}
        onClick={() => void copyName(r.name)}>
        {r.name}
      </button>
      <span>{r.table ? `on ${r.table}` : r.returnType || r.kind}</span>
    </div>
  );

  const routinesOpen = q ? true : Boolean(openGroups.routines);
  const menuItems: { label: string; icon: 'grid' | 'code' | 'hexagon' | 'compare' | 'copy' | 'info'; action: () => void }[] = menu ? [
    { label: 'Open data', icon: 'grid', action: () => p.onOpenTable(menu.table.name) },
    { label: 'New query', icon: 'code', action: () => p.onNewQuery(menu.table.name) },
    { label: 'View ER diagram', icon: 'hexagon', action: () => p.onOpenErd() },
    { label: 'Compare schema…', icon: 'compare', action: () => p.onCompare() },
    { label: 'Copy name', icon: 'copy', action: () => void copyName(menu.table.name) },
    { label: 'Properties', icon: 'info', action: () => p.onProperties(menu.table.name) },
  ] : [];

  return (
    <>
      <div className="side-actions">
        <button type="button" className="btn small" onClick={p.onRefresh}
          title="Refresh schema (F5)" aria-label="Refresh schema">
          <Icon name="refresh" size={14} /> Refresh
        </button>
        <button type="button" className="btn small" onClick={p.onSearchAll}
          title="Search every table (Ctrl+Shift+F)" aria-label="Search all tables (global search)">
          <Icon name="search" size={15} /> Search
        </button>
      </div>

      <h2 className="side-section">Navigator <span className="side-section-sub">Schemas</span></h2>
      <input
        className="search side-search" placeholder="Filter schemas, tables, views…"
        aria-label="Filter explorer objects" value={filter}
        onChange={(e) => setFilter(e.target.value)}
      />
      <div className="tree-root" title={`${p.session.profileName} · ${p.session.driver} ${p.session.serverVersion}`}>
        <DriverIcon driver={p.session.driver} />
        <span className="tree-root-name">{p.session.profileName}</span>
        {p.session.readOnly && (
          <span className="pill prod" title="Read-only connection"><Icon name="lock" size={10} /> RO</span>
        )}
      </div>
      <div className="tree-db" title={dbLabel}>
        <Icon name="database" size={13} /> <span className="tree-db-label">Schema</span> <span>{dbLabel || p.session.driver}</span>
      </div>

      {p.pinnedNames.length > 0 && !q && (
        <>
          <h2><Icon name="pin" size={13} /> PINNED</h2>
          {p.pinnedNames
            .map((name) => p.tables.find((t) => t.name === name))
            .filter((t): t is TableInfo => Boolean(t))
            .map(renderRow)}
        </>
      )}
      {p.recentNames.length > 0 && !q && (
        <>
          <h2><Icon name="history" size={13} /> RECENT</h2>
          {p.recentNames
            .map((name) => p.tables.find((t) => t.name === name))
            .filter((t): t is TableInfo => Boolean(t))
            .map(renderRow)}
        </>
      )}

      {renderGroup('tables', 'Tables', tableList)}
      {renderGroup('views', 'Views', viewList)}

      <div className="tree-group">
        <button type="button" className="tree-group-head" aria-expanded={routinesOpen}
          onClick={() => toggleGroup('routines')}>
          <Icon name={routinesOpen ? 'chevron-down' : 'chevron-right'} size={12} />
          <span>Functions / Procedures / Triggers</span>
          <span className="hint">{routines ? routines.routines.length : '…'}</span>
        </button>
        {routinesOpen && (
          <div className="tree-group-body">
            {routinesBusy && <LoadingState label="Loading routines…" />}
            {!routines && !routinesBusy && (
              <button type="button" className="btn small" onClick={() => void loadRoutines()}>
                Load routines
              </button>
            )}
            {routines && <p className="hint">{routines.note}</p>}
            {routines && routineKinds.map(([kind, label]) => {
              const items = routines.routines.filter((r) => r.kind === kind && match(r.name));
              if (items.length === 0) return null;
              const cap = caps[`routine-${kind}`] ?? PAGE;
              return (
                <div key={kind}>
                  <p className="tree-subhead">{label} ({items.length})</p>
                  {items.slice(0, cap).map(renderRoutine)}
                  {items.length > cap && (
                    <button type="button" className="btn small" style={{ marginTop: 4 }}
                      onClick={() => setCaps((cur) => ({ ...cur, [`routine-${kind}`]: cap + PAGE }))}>
                      Show more ({cap} / {items.length})
                    </button>
                  )}
                </div>
              );
            })}
            {routines && routines.supported && routines.routines.length === 0 && (
              <EmptyState compact icon="code" title="No routines" hint="No functions or procedures in this database/schema." />
            )}
          </div>
        )}
      </div>

      {menu && (
        <div ref={menuRef} className="ctx-menu" role="menu" aria-label={`Actions for ${menu.table.name}`}
          style={{
            left: Math.min(menu.x, window.innerWidth - 220),
            top: Math.min(menu.y, window.innerHeight - 260),
          }}>
          <p className="ctx-menu-title">{menu.table.name} <span className="hint">{menu.table.type}</span></p>
          {menuItems.map((item) => (
            <button key={item.label} type="button" role="menuitem" className="ctx-menu-item"
              onClick={() => { setMenu(null); item.action(); }}>
              <Icon name={item.icon} size={14} /> {item.label}
            </button>
          ))}
        </div>
      )}
    </>
  );
}
