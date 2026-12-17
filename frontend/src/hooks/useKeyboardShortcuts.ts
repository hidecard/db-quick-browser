import { useEffect } from 'react';
import type { Dispatch, SetStateAction } from 'react';
import { type PreviewSource, type Tab } from '../lib/profile';
import { type ExportContext } from '../components/modals';
import { type Cell, type CellValue, type ChangePreview, type ChangeSet, type ColumnInfo, type KeyValue, type ReferencedBy, type UIState } from '../lib/api';

export interface useKeyboardShortcutsDeps {
  undoPending: () => void;
  openExplore: (section: string, presetProfileId?: number) => void;
  setShowPalette: Dispatch<SetStateAction<boolean>>;
  tab: Tab;
  setNavCollapsed: Dispatch<SetStateAction<boolean>>;
  setBottomOpen: Dispatch<SetStateAction<boolean>>;
  setOpenTabs: Dispatch<SetStateAction<Tab[]>>;
  setTab: Dispatch<SetStateAction<Tab>>;
  persistUI: (partial: Partial<UIState>) => void;
  closeWorkspaceTab: (closing: Tab) => void;
  refreshSchema: () => Promise<void>;
  setShowShortcuts: Dispatch<SetStateAction<boolean>>;
  showOnboarding: boolean;
  dismissOnboarding: () => void;
  showDesigner: boolean;
  setShowDesigner: Dispatch<SetStateAction<boolean>>;
  showRestore: boolean;
  setShowRestore: Dispatch<SetStateAction<boolean>>;
  showAdvisor: boolean;
  setShowAdvisor: Dispatch<SetStateAction<boolean>>;
  showFake: boolean;
  setShowFake: Dispatch<SetStateAction<boolean>>;
  showImport: boolean;
  setShowImport: Dispatch<SetStateAction<boolean>>;
  showPalette: boolean;
  exportCtx: ExportContext | null;
  setExportCtx: Dispatch<SetStateAction<ExportContext | null>>;
  showBackup: boolean;
  setShowBackup: Dispatch<SetStateAction<boolean>>;
  codegenTable: string;
  setCodegenTable: Dispatch<SetStateAction<string>>;
  statsColumn: string;
  setStatsColumn: Dispatch<SetStateAction<string>>;
  showSettings: boolean;
  setShowSettings: Dispatch<SetStateAction<boolean>>;
  showShortcuts: boolean;
  previewState: { cs: ChangeSet; preview: ChangePreview; source: PreviewSource; error: string } | null;
  applyBusy: boolean;
  setPreviewState: Dispatch<SetStateAction<{ cs: ChangeSet; preview: ChangePreview; source: PreviewSource; error: string } | null>>;
  refBy: { table: string; row: Cell[]; loading: boolean; items: ReferencedBy[]; error: string } | null;
  setRefBy: Dispatch<SetStateAction<{ table: string; row: Cell[]; loading: boolean; items: ReferencedBy[]; error: string } | null>>;
  rowDetail: { columns: ColumnInfo[]; row: Cell[]; loading: boolean; error: string } | null;
  setRowDetail: Dispatch<SetStateAction<{ columns: ColumnInfo[]; row: Cell[]; loading: boolean; error: string } | null>>;
  longEdit: { column: ColumnInfo; key: KeyValue[]; original: CellValue; initial: CellValue; isJson?: boolean } | null;
  setLongEdit: Dispatch<SetStateAction<{ column: ColumnInfo; key: KeyValue[]; original: CellValue; initial: CellValue; isJson?: boolean } | null>>;
  insertState: { initial: Record<string, CellValue> | null; duplicate: boolean } | null;
  setInsertState: Dispatch<SetStateAction<{ initial: Record<string, CellValue> | null; duplicate: boolean } | null>>;
  editingId: string | null;
  setEditingId: Dispatch<SetStateAction<string | null>>;
  sideCollapsed: boolean;
  setSideCollapsed: Dispatch<SetStateAction<boolean>>;
}

// Moved verbatim from App.tsx (monolith split); behaviour unchanged.
export function useKeyboardShortcuts(deps: useKeyboardShortcutsDeps) {
  const { undoPending, openExplore, setShowPalette, tab, setNavCollapsed, setBottomOpen, setOpenTabs, setTab, persistUI, closeWorkspaceTab, refreshSchema, setShowShortcuts, showOnboarding, dismissOnboarding, showDesigner, setShowDesigner, showRestore, setShowRestore, showAdvisor, setShowAdvisor, showFake, setShowFake, showImport, setShowImport, showPalette, exportCtx, setExportCtx, showBackup, setShowBackup, codegenTable, setCodegenTable, statsColumn, setStatsColumn, showSettings, setShowSettings, showShortcuts, previewState, applyBusy, setPreviewState, refBy, setRefBy, rowDetail, setRowDetail, longEdit, setLongEdit, insertState, setInsertState, editingId, setEditingId, sideCollapsed, setSideCollapsed } = deps;
  // Keyboard shortcuts. Ctrl+Z undoes pending (not yet applied) changes;
  // Esc closes the top overlay; Ctrl+K/T/W/S/F5/? are Phase 4.
  // Note: in a plain browser Ctrl+T/W/F5 may be intercepted by the browser;
  // inside Wails they reach the app.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      const inField = Boolean(target?.closest('input, textarea, select, [contenteditable], .cm-editor'));
      const mod = e.ctrlKey || e.metaKey;
      if (mod && !e.shiftKey && e.key.toLowerCase() === 'z' && !inField) {
        e.preventDefault();
        undoPending();
        return;
      }
      if (mod && e.shiftKey && e.key.toLowerCase() === 'f') {
        e.preventDefault();
        openExplore('search');
        return;
      }
      if (mod && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setShowPalette((v) => !v);
        return;
      }
      if (mod && e.key.toLowerCase() === 't') {
        e.preventDefault();
        window.dispatchEvent(new CustomEvent('dbqb:new-query-tab'));
        return;
      }
      if (mod && e.key.toLowerCase() === 'b') {
        e.preventDefault();
        setNavCollapsed((v) => {
          try { window.localStorage.setItem('dbes:nav-collapsed', v ? '0' : '1'); } catch { /* private mode */ }
          return !v;
        });
        return;
      }
      if (mod && e.key.toLowerCase() === 'j') {
        e.preventDefault();
        setBottomOpen((v) => !v);
        return;
      }
      if (mod && e.key === 'Tab') {
        e.preventDefault();
        setOpenTabs((cur) => {
          if (cur.length < 2) return cur;
          const idx = cur.indexOf(tab);
          const next = cur[(idx + (e.shiftKey ? -1 : 1) + cur.length) % cur.length];
          setTab(next);
          persistUI({ tab: next });
          return cur;
        });
        return;
      }
      if (mod && e.key.toLowerCase() === 'w') {
        e.preventDefault();
        // SQL Studio keeps its query-tab close; elsewhere close the workspace tab.
        if (tab === 'sql') window.dispatchEvent(new CustomEvent('dbqb:close-query-tab'));
        else closeWorkspaceTab(tab);
        return;
      }
      if (mod && e.key === 'Enter' && tab === 'sql' && !target?.closest('.cm-editor')) {
        e.preventDefault();
        window.dispatchEvent(new CustomEvent('dbqb:run-statement'));
        return;
      }
      if (mod && e.key.toLowerCase() === 's') {
        e.preventDefault();
        window.dispatchEvent(new CustomEvent('dbqb:save-query'));
        return;
      }
      if (e.key === 'F5') {
        e.preventDefault();
        void refreshSchema();
        return;
      }
      if (e.key === '?' && !inField) {
        e.preventDefault();
        setShowShortcuts(true);
        return;
      }
      if (e.key === 'Escape') {
        if (showOnboarding) dismissOnboarding();
        else if (showDesigner) setShowDesigner(false);
        else if (showRestore) setShowRestore(false);
        else if (showAdvisor) setShowAdvisor(false);
        else if (showFake) setShowFake(false);
        else if (showImport) setShowImport(false);
        else if (showPalette) setShowPalette(false);
        else if (exportCtx) setExportCtx(null);
        else if (showBackup) setShowBackup(false);
        else if (codegenTable) setCodegenTable('');
        else if (statsColumn) setStatsColumn('');
        else if (showSettings) setShowSettings(false);
        else if (showShortcuts) setShowShortcuts(false);
        else if (previewState && !applyBusy) setPreviewState(null);
        else if (refBy) setRefBy(null);
        else if (rowDetail) setRowDetail(null);
        else if (longEdit) setLongEdit(null);
        else if (insertState) setInsertState(null);
        else if (editingId) setEditingId(null);
        else if (!sideCollapsed && window.innerWidth <= 860) setSideCollapsed(true);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [undoPending, refreshSchema, tab, openExplore, showOnboarding, dismissOnboarding, showDesigner, showRestore, showAdvisor, showFake, showImport, showPalette, exportCtx, showBackup, codegenTable,
    statsColumn, showSettings, showShortcuts, previewState, applyBusy, refBy, closeWorkspaceTab, persistUI,
    rowDetail, longEdit, insertState, editingId, sideCollapsed]);
}
