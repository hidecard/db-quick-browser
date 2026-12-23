import type { Dispatch, SetStateAction } from 'react';
import { driverLabel, isNoSQL, profileSummary, type Tab } from '../lib/profile';
import { type Profile, type SessionInfo, type Settings, type TableDetail, type TableInfo } from '../lib/api';
import { DriverIcon, Icon } from './Icon';
import { ExplorerTree } from './explorer';
import { ColorPill, DriverPill, SshPill } from './profilePills';

export interface ConnectionSidebarProps {
  sideCollapsed: boolean;
  profiles: Profile[];
  groupFilter: string;
  setGroupFilter: Dispatch<SetStateAction<string>>;
  session: SessionInfo | null;
  highlightId: number | null;
  closeSideOnSmall: () => void;
  connect: (profile: Profile, opts?: { table?: string; tab?: Tab }) => Promise<SessionInfo | null>;
  settings: Settings;
  sessionProfile: Profile | undefined;
  tables: TableInfo[];
  detail: TableDetail | null;
  pinnedNames: string[];
  recentNames: string[];
  openTableFromSidebar: (name: string) => void;
  togglePin: (table: string) => void;
  newQueryForTable: (table: string) => void;
  changeTab: (next: Tab) => void;
  setCompareOpened: Dispatch<SetStateAction<boolean>>;
  showProperties: (table: string) => Promise<void>;
  refreshSchema: () => Promise<void>;
  openExplore: (section: string, presetProfileId?: number) => void;
  setNotice: Dispatch<SetStateAction<string>>;
  setError: Dispatch<SetStateAction<string>>;
}

// Moved verbatim from App.tsx (monolith split); UI/behaviour unchanged.
export function ConnectionSidebar(props: ConnectionSidebarProps) {
  const { sideCollapsed, profiles, groupFilter, setGroupFilter, session, highlightId, closeSideOnSmall, connect, settings, sessionProfile, tables, detail, pinnedNames, recentNames, openTableFromSidebar, togglePin, newQueryForTable, changeTab, setCompareOpened, showProperties, refreshSchema, openExplore, setNotice, setError } = props;
  return (
    <>
        <aside className={sideCollapsed ? 'side collapsed' : 'side'} aria-hidden={sideCollapsed}>
          <h2 className="side-section">Connections</h2>
          <p className="side-section-hint">Click a connection to open it. Its schemas appear in Navigator below.</p>
          {[...new Set(profiles.map((p) => p.group).filter(Boolean))].length > 0 && (
            <select className="search side-search" aria-label="Filter by group" value={groupFilter}
              onChange={(e) => setGroupFilter(e.target.value)}>
              <option value="">All groups</option>
              <option value="__favourites">Favourites</option>
              {[...new Set(profiles.map((p) => p.group).filter(Boolean))].map((g) => (
                <option key={g} value={g}>{g}</option>
              ))}
            </select>
          )}
          {profiles.length === 0 && <p className="hint">No profiles yet — add one in the Connections tab.</p>}
          {[...profiles]
            .sort((a, b) => Number(b.favourite) - Number(a.favourite))
            .filter((p) => !groupFilter
              || (groupFilter === '__favourites' ? p.favourite : p.group === groupFilter))
            .map((p) => (
            <button
              type="button"
              key={p.id}
              aria-current={session?.profileId === p.id ? 'true' : undefined}
              className={
                session?.profileId === p.id
                  ? 'conn on'
                  : highlightId === p.id
                    ? 'conn highlight'
                    : 'conn'
              }
              onClick={() => { closeSideOnSmall(); void connect(p); }}
              title={isNoSQL(p.driver)
                ? `${profileSummary(p)} — opens in Explore (${driverLabel(p.driver)} browser)`
                : profileSummary(p)}
            >
              <DriverIcon driver={p.driver} />
              <span className="conn-name">
                {p.favourite && <Icon name="star" size={12} className="fav-star" />}
                {p.name}
                {p.group && <span className="conn-group" style={settings.groupColors?.[p.group] ? { borderColor: settings.groupColors[p.group], color: settings.groupColors[p.group] } : undefined}>{p.group}</span>}
              </span>
              <span className="conn-pills">
                <DriverPill driver={p.driver} />
                <SshPill profile={p} />
                <ColorPill profile={p} />
              </span>
            </button>
          ))}
          <ExplorerTree
            session={session}
            profile={sessionProfile}
            tables={tables}
            detailName={detail?.table.name ?? ''}
            pinnedNames={pinnedNames}
            recentNames={recentNames}
            onOpenTable={openTableFromSidebar}
            onTogglePin={togglePin}
            onNewQuery={newQueryForTable}
            onOpenErd={() => changeTab('erd')}
            onCompare={() => { setCompareOpened(true); changeTab('compare'); }}
            onProperties={(name) => void showProperties(name)}
            onRefresh={() => void refreshSchema()}
            onSearchAll={() => openExplore('search')}
            onNotice={setNotice}
            onError={setError}
          />
        </aside>
    </>
  );
}
