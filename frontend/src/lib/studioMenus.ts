import type { Dispatch, SetStateAction } from 'react';
import { type ExportContext } from '../components/modals';
import { type MenuDef } from '../components/studio';
import { type CellValue, type Profile, type SessionInfo, type TableDetail, type UIState } from './api';
import { emptyProfile, type Tab } from './profile';

export interface buildStudioMenusDeps {
  session: SessionInfo | null;
  detail: TableDetail | null;
  setForm: Dispatch<SetStateAction<Profile>>;
  changeTab: (next: Tab) => void;
  openExplore: (section: string, presetProfileId?: number) => void;
  tab: Tab;
  setShowImport: Dispatch<SetStateAction<boolean>>;
  gridExportCtx: () => ExportContext | null;
  setExportCtx: Dispatch<SetStateAction<ExportContext | null>>;
  setShowBackup: Dispatch<SetStateAction<boolean>>;
  setShowRestore: Dispatch<SetStateAction<boolean>>;
  closeWorkspaceTab: (closing: Tab) => void;
  pendingCount: number;
  undoPending: () => void;
  canEdit: boolean;
  editBlockReason: string;
  setInsertState: Dispatch<SetStateAction<{ initial: Record<string, CellValue> | null; duplicate: boolean } | null>>;
  selectedCount: number;
  requestDelete: () => void;
  setShowFake: Dispatch<SetStateAction<boolean>>;
  setShowSettings: Dispatch<SetStateAction<boolean>>;
  setShowPalette: Dispatch<SetStateAction<boolean>>;
  navCollapsed: boolean;
  setNavCollapsed: Dispatch<SetStateAction<boolean>>;
  sideCollapsed: boolean;
  setSideCollapsed: Dispatch<SetStateAction<boolean>>;
  persistUI: (partial: Partial<UIState>) => void;
  inspectorOpen: boolean;
  setInspectorOpen: Dispatch<SetStateAction<boolean>>;
  bottomOpen: boolean;
  setBottomOpen: Dispatch<SetStateAction<boolean>>;
  refreshSchema: () => Promise<void>;
  paletteAction: (id: string) => void;
  setShowDesigner: Dispatch<SetStateAction<boolean>>;
  setCompareOpened: Dispatch<SetStateAction<boolean>>;
  navigateStudio: (id: Tab) => void;
  setShowAdvisor: Dispatch<SetStateAction<boolean>>;
  setCodegenTable: Dispatch<SetStateAction<string>>;
  openTabs: Tab[];
  setShowShortcuts: Dispatch<SetStateAction<boolean>>;
  setShowOnboarding: Dispatch<SetStateAction<boolean>>;
}

// Moved verbatim from App.tsx (monolith split); behaviour unchanged.
export function buildStudioMenus(deps: buildStudioMenusDeps) {
  const { session, detail, setForm, changeTab, openExplore, tab, setShowImport, gridExportCtx, setExportCtx, setShowBackup, setShowRestore, closeWorkspaceTab, pendingCount, undoPending, canEdit, editBlockReason, setInsertState, selectedCount, requestDelete, setShowFake, setShowSettings, setShowPalette, navCollapsed, setNavCollapsed, sideCollapsed, setSideCollapsed, persistUI, inspectorOpen, setInspectorOpen, bottomOpen, setBottomOpen, refreshSchema, paletteAction, setShowDesigner, setCompareOpened, navigateStudio, setShowAdvisor, setCodegenTable, openTabs, setShowShortcuts, setShowOnboarding } = deps;
  // Studio menu bar (spec §2.1): every item is wired to an existing action;
  // unavailable items are disabled with the reason, never dead.
  const needSession = !session;
  const needTable = !session || !detail;
  const studioMenus: MenuDef[] = [
    { label: 'File', items: [
      { label: 'New connection', action: () => { setForm(emptyProfile()); changeTab('conn'); } },
      { label: 'Open data file…', hint: 'Parquet / CSV / JSON', action: () => openExplore('files') },
      { label: 'New SQL query', hint: 'Ctrl+T', action: () => { changeTab('sql'); window.dispatchEvent(new CustomEvent('dbqb:new-query-tab')); } },
      { label: 'Save query', hint: 'Ctrl+S', action: () => { changeTab('sql'); window.dispatchEvent(new CustomEvent('dbqb:save-query')); } },
      { label: 'Import data…', disabled: needSession, reason: 'connect first', action: () => setShowImport(true) },
      { label: 'Export current table…', disabled: needTable, reason: 'open a table first', action: () => { const ctx = gridExportCtx(); if (ctx) setExportCtx(ctx); } },
      { label: 'Backup database…', disabled: needSession, reason: 'connect first', action: () => setShowBackup(true) },
      { label: 'Restore from backup…', disabled: needSession, reason: 'connect first', action: () => setShowRestore(true) },
      { label: 'Close tab', hint: 'Ctrl+W', action: () => closeWorkspaceTab(tab) },
    ] },
    { label: 'Edit', items: [
      { label: 'Undo pending change', hint: 'Ctrl+Z', disabled: pendingCount === 0, reason: 'no pending changes', action: undoPending },
      { label: 'Insert row…', disabled: !canEdit, reason: editBlockReason || 'open an editable table', action: () => setInsertState({ initial: null, duplicate: false }) },
      { label: 'Delete selected rows…', disabled: selectedCount === 0 || !canEdit, reason: selectedCount === 0 ? 'select rows first' : editBlockReason, action: requestDelete },
      { label: 'Generate fake data…', disabled: needTable, reason: 'open a table first', action: () => setShowFake(true) },
      { label: 'Settings…', action: () => setShowSettings(true) },
    ] },
    { label: 'View', items: [
      { label: 'Command palette', hint: 'Ctrl+K', action: () => setShowPalette(true) },
      { label: 'Global data search', hint: 'Ctrl+Shift+F', action: () => openExplore('search') },
      { label: navCollapsed ? 'Expand sidebar' : 'Collapse sidebar', hint: 'Ctrl+B', action: () => setNavCollapsed((v) => !v) },
      { label: sideCollapsed ? 'Show explorer' : 'Hide explorer', action: () => { const next = !sideCollapsed; setSideCollapsed(next); persistUI({ sideCollapsed: next }); } },
      { label: inspectorOpen ? 'Hide inspector' : 'Show inspector', action: () => setInspectorOpen((v) => !v) },
      { label: bottomOpen ? 'Hide bottom panel' : 'Show bottom panel', hint: 'Ctrl+J', action: () => setBottomOpen((v) => !v) },
      { label: 'Refresh schema', hint: 'F5', disabled: needSession, reason: 'connect first', action: () => void refreshSchema() },
      { label: 'All tools', action: () => changeTab('tools') },
    ] },
    { label: 'Database', items: [
      { label: 'Connections', action: () => changeTab('connections') },
      { label: 'New connection', action: () => { setForm(emptyProfile()); changeTab('conn'); } },
      { label: 'Redis browser', action: () => openExplore('redis') },
      { label: 'MongoDB browser', action: () => openExplore('mongo') },
      { label: 'Users & grants', action: () => openExplore('users') },
      { label: 'Backup & Restore studio', action: () => changeTab('backup') },
    ] },
    { label: 'Query', items: [
      { label: 'SQL Studio', action: () => changeTab('sql') },
      { label: 'New query tab', hint: 'Ctrl+T', action: () => { changeTab('sql'); window.dispatchEvent(new CustomEvent('dbqb:new-query-tab')); } },
      { label: 'Run statement', hint: 'Ctrl+Enter', action: () => { changeTab('sql'); window.dispatchEvent(new CustomEvent('dbqb:run-statement')); } },
      { label: 'Explain current query', action: () => paletteAction('explain') },
      { label: 'Ask AI…', hint: 'schema only, never auto-runs', action: () => paletteAction('ask-ai') },
      { label: 'Query Builder', action: () => changeTab('builder') },
      { label: 'Query result diff', action: () => openExplore('querydiff') },
      { label: 'Notebook', action: () => openExplore('notebook') },
    ] },
    { label: 'Schema', items: [
      { label: 'Schema Designer (ERD)', action: () => changeTab('erd') },
      { label: 'Table designer…', disabled: needSession, reason: 'connect first', action: () => setShowDesigner(true) },
      { label: 'Compare & snapshots', action: () => { setCompareOpened(true); changeTab('compare'); } },
      { label: 'Migration Studio', action: () => navigateStudio('migration') },
      { label: 'Schema docs', action: () => openExplore('docs') },
      { label: 'Index advisor…', disabled: needTable, reason: 'open a table first', action: () => setShowAdvisor(true) },
      { label: 'Generate code for table…', disabled: needTable, reason: 'open a table first', action: () => detail && setCodegenTable(detail.table.name) },
    ] },
    { label: 'Tools', items: [
      { label: 'Performance', action: () => openExplore('perf') },
      { label: 'Data quality / Testing', action: () => changeTab('testing') },
      { label: 'Data Engineering', action: () => changeTab('dataeng') },
      { label: 'Data diff & sync', action: () => changeTab('power') },
      { label: 'Cross-database', action: () => openExplore('crossdb') },
      { label: 'Geo map', action: () => openExplore('geo') },
      { label: 'Vector search', action: () => openExplore('vector') },
      { label: 'Git sync (saved queries)', action: () => openExplore('git') },
      { label: 'Format & lint SQL', action: () => openExplore('format') },
      { label: 'Plugins…', action: () => setShowSettings(true) },
    ] },
    { label: 'Window', items: [
      { label: 'Overview', action: () => changeTab('home') },
      { label: 'Next tab', hint: 'Ctrl+Tab', action: () => {
        const idx = openTabs.indexOf(tab);
        if (openTabs.length > 1) changeTab(openTabs[(idx + 1) % openTabs.length]);
      } },
      { label: 'Close tab', hint: 'Ctrl+W', action: () => closeWorkspaceTab(tab) },
      { label: inspectorOpen ? 'Hide inspector' : 'Show inspector', action: () => setInspectorOpen((v) => !v) },
      { label: bottomOpen ? 'Hide bottom panel' : 'Show bottom panel', hint: 'Ctrl+J', action: () => setBottomOpen((v) => !v) },
    ] },
    { label: 'Help', items: [
      { label: 'Keyboard shortcuts', hint: '?', action: () => setShowShortcuts(true) },
      { label: 'Getting-started guide', action: () => setShowOnboarding(true) },
      { label: 'Activity History', action: () => changeTab('activity') },
      { label: 'About / updates', action: () => setShowSettings(true) },
    ] },
  ];
  return { studioMenus };
}
