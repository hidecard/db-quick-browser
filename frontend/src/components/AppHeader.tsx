import type { Dispatch, SetStateAction } from 'react';
import { driverLabel, profileSummary, type Tab } from '../lib/profile';
import { isWails, type Profile, type SessionInfo, type Settings, type UIState } from '../lib/api';
import { Icon } from './Icon';
import { MoreMenu } from './MoreMenu';
import type { StudioMessage } from './studio';

export interface AppHeaderProps {
  sideCollapsed: boolean;
  setSideCollapsed: Dispatch<SetStateAction<boolean>>;
  persistUI: (partial: Partial<UIState>) => void;
  setShowOnboarding: Dispatch<SetStateAction<boolean>>;
  session: SessionInfo | null;
  changeTab: (next: Tab) => void;
  profiles: Profile[];
  form: Profile;
  readOnly: boolean;
  setShowPalette: Dispatch<SetStateAction<boolean>>;
  openExplore: (section: string, presetProfileId?: number) => void;
  dark: boolean;
  settingsRef: { current: Settings };
  saveSettings: (next: Settings) => void;
  inspectorOpen: boolean;
  setInspectorOpen: Dispatch<SetStateAction<boolean>>;
  messages: StudioMessage[];
  setBottomTab: Dispatch<SetStateAction<'results' | 'messages' | 'logs' | 'history'>>;
  setBottomOpen: Dispatch<SetStateAction<boolean>>;
  setShowSettings: Dispatch<SetStateAction<boolean>>;
  setShowShortcuts: Dispatch<SetStateAction<boolean>>;
}

// Moved verbatim from App.tsx (monolith split); UI/behaviour unchanged.
export function AppHeader(props: AppHeaderProps) {
  const { settingsRef, sideCollapsed, setSideCollapsed, persistUI, setShowOnboarding, session, changeTab, profiles, form, readOnly, setShowPalette, openExplore, dark, saveSettings, inspectorOpen, setInspectorOpen, messages, setBottomTab, setBottomOpen, setShowSettings, setShowShortcuts } = props;
  return (
    <>
      <header>
      <div className="titlebar">
        <button
          className="icon-btn" onClick={() => { const next = !sideCollapsed; setSideCollapsed(next); persistUI({ sideCollapsed: next }); }}
          title={sideCollapsed ? 'Show sidebar' : 'Hide sidebar'}
          aria-label={sideCollapsed ? 'Show sidebar' : 'Hide sidebar'}
          aria-expanded={!sideCollapsed}
        >
          <svg width="16" height="16" viewBox="0 0 16 16" fill="none" aria-hidden="true">
            <rect x="1.5" y="2.5" width="13" height="11" rx="2" stroke="currentColor" />
            <path d="M5.5 2.5v11" stroke="currentColor" />
          </svg>
        </button>
        <span className="app-mark" aria-hidden="true">
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none">
            <ellipse cx="12" cy="5.5" rx="7.5" ry="3" stroke="currentColor" strokeWidth="1.8" />
            <path d="M4.5 5.5v13c0 1.7 3.4 3 7.5 3s7.5-1.3 7.5-3v-13" stroke="currentColor" strokeWidth="1.8" />
            <path d="M4.5 12c0 1.7 3.4 3 7.5 3s7.5-1.3 7.5-3" stroke="currentColor" strokeWidth="1.8" />
          </svg>
        </span>
        <h1 className="t sr-only">Database Engineering Studio</h1>
        {session && (
          <button type="button" className="title-session conn-switcher" onClick={() => changeTab('connections')}
            title={`${profileSummary(profiles.find((x) => x.id === session.profileId) ?? form)} — switch connection`}>
            <span className="status-dot on" aria-hidden="true" />
            {session.profileName}
            <span className="title-session-driver">{driverLabel(session.driver)}</span>
            {readOnly && <span className="pill prod"><Icon name="lock" size={11} /> READ-ONLY</span>}
            {session.replicaName && (
              <span className="pill replica" title="Reads (grid, SELECT, export, EXPLAIN) route to this replica; writes stay on the primary">
                reads → {session.replicaName}
              </span>
            )}
          </button>
        )}
        {!session && (
          <button type="button" className="title-session conn-switcher" onClick={() => changeTab('connections')} aria-label="Not connected — choose a connection">
            <span className="status-dot" aria-hidden="true" /> Not connected
          </button>
        )}
        {!isWails() && <span className="mock-badge">browser mock · sample data</span>}
        <span className="sp" />
        <button className="top-search" onClick={() => setShowPalette(true)} title="Search tables, columns and commands (Ctrl+K)" aria-label="Search tables, columns, commands… Ctrl K">
          <Icon name="search" size={15} /><span className="top-search-label">Search tables, columns, commands…</span><span className="kbd-key">Ctrl K</span>
        </button>
        <MoreMenu groups={[
          { label: 'Find', items: [
            { label: 'Search every table', icon: 'compass', hint: 'Ctrl+Shift+F', action: () => openExplore('search') },
          ] },
          { label: 'View', items: [
            { label: dark ? 'Switch to Studio Light' : 'Switch to Studio Dark', icon: dark ? 'sun' : 'moon',
              action: () => saveSettings({ ...settingsRef.current, theme: dark ? 'light' : 'dark' }) },
            { label: inspectorOpen ? 'Hide inspector' : 'Show inspector', icon: 'panel-right', checked: inspectorOpen,
              action: () => setInspectorOpen((v) => !v) },
            { label: `Notifications${messages.length ? ` (${messages.length})` : ''}`, icon: 'bell',
              action: () => { setBottomTab('messages'); setBottomOpen(true); } },
          ] },
          { items: [
            { label: 'All tools', icon: 'tools', action: () => changeTab('tools') },
            { label: 'Getting-started guide', icon: 'compass', action: () => setShowOnboarding(true) },
            { label: 'Settings', icon: 'gear', action: () => setShowSettings(true) },
            { label: 'Keyboard shortcuts', icon: 'keyboard', hint: '?', action: () => setShowShortcuts(true) },
          ] },
        ]} />
      </div>

      </header>
    </>
  );
}
