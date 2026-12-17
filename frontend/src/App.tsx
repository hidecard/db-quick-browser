import { useCallback, useEffect, useRef, useState } from 'react';
import { cellValueOf, editorKind, keyOf, pendingId, type PendingEntry, valuesEqual } from './components/editing';
import { type ExportContext } from './components/modals';
import { BottomPanel, Inspector, StudioSidebar, WorkspaceTabs, type StudioMessage } from './components/studio';
import { MAX_AUTO_RECONNECTS, api, defaultSettings, errorMessage, isConnectionLost, reconnectBackoffMs, type AuditEntry, type Cell, type CellValue, type ChangePreview, type ChangeSet, type ColumnInfo, type DataFileResult, type Filter, type KeyValue, type ObjectProperties, type Page, type PluginInfo, type PoolStatus, type Profile, type ReferencedBy, type SSHKeyInfo, type SavedQuery, type SecretStoreInfo, type SessionInfo, type Settings, type SortSpec, type TableDetail, type TableInfo, type UIState, type UpdateInfo } from './lib/api';
import { driverLabel, emptyProfile, fileBaseName, isNoSQL, isRemote, normalizeProfile, type NavEntry, type PreviewSource, type Tab } from './lib/profile';
import { useKeyboardShortcuts } from './hooks/useKeyboardShortcuts';
import { useConnectionForm } from './hooks/useConnectionForm';
import { buildStudioMenus } from './lib/studioMenus';
import { AppHeader } from './components/AppHeader';
import { ConnectionSidebar } from './components/ConnectionSidebar';
import { MainBanners } from './components/MainBanners';
import { HomeConnections } from './components/HomeConnections';
import { StudioTabs } from './components/StudioTabs';
import { GridView } from './components/GridView';
import { WorkspaceViews } from './components/WorkspaceViews';
import { ConnectionForm } from './components/ConnectionForm';
import { AppOverlays } from './components/AppOverlays';

export default function App() {
  const [tab, setTab] = useState<Tab>('home');
  const [profiles, setProfiles] = useState<Profile[]>([]);
  const [session, setSession] = useState<SessionInfo | null>(null);
  const [tables, setTables] = useState<TableInfo[]>([]);
  const [detail, setDetail] = useState<TableDetail | null>(null);
  const [page, setPage] = useState<Page | null>(null);
  const [pageNum, setPageNum] = useState(1);
  const [pageSize, setPageSize] = useState(100);
  const [search, setSearch] = useState('');
  const [sortColumn, setSortColumn] = useState('');
  const [sortDesc, setSortDesc] = useState(false);
  // Data Studio Phase 7 multi-column sort (Shift+click a header).
  const [sorts, setSorts] = useState<SortSpec[]>([]);
  const sortsRef = useRef<SortSpec[]>([]);
  const [showBulkEdit, setShowBulkEdit] = useState(false);
  const dragColumnRef = useRef('');
  const [form, setForm] = useState<Profile>(emptyProfile());
  const [urlInput, setUrlInput] = useState('');
  const [urlNote, setUrlNote] = useState('');
  const [secretInfo, setSecretInfo] = useState<SecretStoreInfo | null>(null);
  const [highlightId, setHighlightId] = useState<number | null>(null);
  const [notice, setNotice] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const searchTimer = useRef<number | undefined>(undefined);
  // Last persisted UI state; merged into on every connect/table/tab change.
  const uiRef = useRef<UIState>({ profileId: 0, table: '', tab: 'grid' });
  // Don't persist (and clobber the saved state) before restore has run.
  const restoredRef = useRef(false);

  const readOnly = session?.readOnly ?? false;

  // v0.8.0: inspect the SSH private key (debounced) so the passphrase
  // field only appears when the chosen key is passphrase-protected.
  useEffect(() => {
    if (!form.sshEnabled || !form.sshKeyPath.trim()) { setSshKeyInfo(null); return undefined; }
    let cancelled = false;
    const t = window.setTimeout(() => {
      void api.InspectSSHKey(form.sshKeyPath.trim())
        .then((info) => { if (!cancelled) setSshKeyInfo(info); })
        .catch(() => { if (!cancelled) setSshKeyInfo(null); });
    }, 400);
    return () => { cancelled = true; window.clearTimeout(t); };
  }, [form.sshEnabled, form.sshKeyPath]);

  // Studio bottom-panel message log mirrors toasts (spec §2.1).
  useEffect(() => {
    const text = error || notice;
    if (!text) return;
    setMessages((cur) => (cur[0]?.text === text ? cur : [
      { time: new Date().toLocaleTimeString(), kind: error ? 'error' as const : 'notice' as const, text },
      ...cur,
    ].slice(0, 50)));
  }, [error, notice]);
  useEffect(() => {
    void api.GetAppVersion().then(setAppVersion).catch(() => { /* keep default */ });
  }, []);
  const refreshHistory = useCallback(async () => {
    try { setHistory(await api.ListHistory(50)); } catch { /* best-effort */ }
  }, []);

  // Notice toast auto-dismisses; errors stay until dismissed.
  useEffect(() => {
    if (!notice) return undefined;
    const t = window.setTimeout(() => setNotice(''), 7000);
    return () => window.clearTimeout(t);
  }, [notice]);

  // --- Phase 3 safe-editing state ---
  const [filters, setFilters] = useState<Filter[]>([]);
  const [showFilters, setShowFilters] = useState(false);
  const [pending, setPending] = useState<Record<string, PendingEntry>>({});
  const undoRef = useRef<{ id: string; prev: PendingEntry | null }[]>([]);
  const [selected, setSelected] = useState<Record<string, KeyValue[]>>({});
  const [editingId, setEditingId] = useState<string | null>(null);
  const [longEdit, setLongEdit] = useState<{
    column: ColumnInfo; key: KeyValue[]; original: CellValue; initial: CellValue; isJson?: boolean;
  } | null>(null);
  const [navStack, setNavStack] = useState<NavEntry[]>([]);
  const [insertState, setInsertState] = useState<{
    initial: Record<string, CellValue> | null; duplicate: boolean;
  } | null>(null);
  const [rowDetail, setRowDetail] = useState<{
    columns: ColumnInfo[]; row: Cell[]; loading: boolean; error: string;
  } | null>(null);
  const [refBy, setRefBy] = useState<{
    table: string; row: Cell[]; loading: boolean;
    items: ReferencedBy[]; error: string;
  } | null>(null);
  const [previewState, setPreviewState] = useState<{
    cs: ChangeSet; preview: ChangePreview; source: PreviewSource; error: string;
  } | null>(null);
  const [applyBusy, setApplyBusy] = useState(false);
  // --- Phase 4 state ---
  const [settings, setSettings] = useState<Settings>(defaultSettings());
  const [plugins, setPlugins] = useState<PluginInfo[]>([]);
  const appliedThemeTokens = useRef<string[]>([]);
  const settingsRef = useRef<Settings>(defaultSettings());
  const [systemDark, setSystemDark] = useState(
    () => window.matchMedia?.('(prefers-color-scheme: dark)').matches ?? true,
  );
  const [savedQueries, setSavedQueries] = useState<SavedQuery[]>([]);
  const [columnsByTable, setColumnsByTable] = useState<Record<string, string[]>>({});
  const [showPalette, setShowPalette] = useState(false);
  const [exportCtx, setExportCtx] = useState<ExportContext | null>(null);
  const [showBackup, setShowBackup] = useState(false);
  const [codegenTable, setCodegenTable] = useState('');
  const [statsColumn, setStatsColumn] = useState('');
  const [showSettings, setShowSettings] = useState(false);
  const [showShortcuts, setShowShortcuts] = useState(false);
  const [audit, setAudit] = useState<AuditEntry[]>([]);
  // v1.5 state
  const [showImport, setShowImport] = useState(false);
  const [showFake, setShowFake] = useState(false);
  const [showDesigner, setShowDesigner] = useState(false);
  const [showRestore, setShowRestore] = useState(false);
  const [showAdvisor, setShowAdvisor] = useState(false);
  const [updateInfo, setUpdateInfo] = useState<UpdateInfo | null>(null);
  const [compareOpened, setCompareOpened] = useState(false);
  const [migrationOpened, setMigrationOpened] = useState(false);
  const [groupFilter, setGroupFilter] = useState('');
  // Studio Phase 2: Connections manager filters + inspector pool/props.
  const [connSearch, setConnSearch] = useState('');
  const [connFavOnly, setConnFavOnly] = useState(false);
  const [poolStatus, setPoolStatus] = useState<PoolStatus | null>(null);
  const [objectProps, setObjectProps] = useState<ObjectProperties | null>(null);
  const [focusCell, setFocusCell] = useState<{ r: number; c: number }>({ r: 0, c: 0 });
  const [auditLoading, setAuditLoading] = useState(false);
  const [formTouched, setFormTouched] = useState(false);
  const [sshKeyInfo, setSshKeyInfo] = useState<SSHKeyInfo | null>(null);
  const [exploreSection, setExploreSection] = useState('search');
  const [explorePreset, setExplorePreset] = useState(0);
  const [showOnboarding, setShowOnboarding] = useState(
    () => { try { return !window.localStorage.getItem('dbqb:onboarding-dismissed'); } catch { return false; } },
  );
  const dismissOnboarding = useCallback(() => {
    setShowOnboarding(false);
    try { window.localStorage.setItem('dbqb:onboarding-dismissed', '1'); } catch { /* private mode */ }
  }, []);
  const [sideCollapsed, setSideCollapsed] = useState(() => window.innerWidth <= 860);
  // --- Studio shell state (Phase 1): workspace tabs, panels, messages ---
  const [openTabs, setOpenTabs] = useState<Tab[]>(['home']);
  const [navCollapsed, setNavCollapsed] = useState(() => {
    try { return window.localStorage.getItem('dbes:nav-collapsed') === '1'; } catch { return false; }
  });
  const [inspectorOpen, setInspectorOpen] = useState(() => window.innerWidth >= 1280);
  const [bottomOpen, setBottomOpen] = useState(false);
  const [bottomTab, setBottomTab] = useState<'results' | 'messages' | 'logs' | 'history'>('messages');
  const [messages, setMessages] = useState<StudioMessage[]>([]);
  const [projectInitialPath, setProjectInitialPath] = useState('');
  const [appVersion, setAppVersion] = useState('1.1.0');
  const [history, setHistory] = useState<import('./lib/api').HistoryEntry[]>([]);
  // Dropped-connection recovery: banner + auto-reconnect with backoff.
  // Only the SESSION is re-established automatically; statements are
  // never replayed, and writes that died mid-flight surface as
  // "outcome unknown — verify" (see doApply / SqlWorkspace).
  const [connLost, setConnLost] = useState<{ message: string; attempt: number; retrying: boolean } | null>(null);
  const reconnectTimer = useRef<number | undefined>(undefined);
  const sessionRef = useRef<SessionInfo | null>(null);
  sessionRef.current = session;
  const noteConnLostRef = useRef<(message: string) => void>(() => {});
  const closeSideOnSmall = () => { if (window.innerWidth <= 860) setSideCollapsed(true); };

  const pendingCount = Object.keys(pending).length;
  const selectedCount = Object.keys(selected).length;
  const canEdit = !readOnly && Boolean(detail?.editable);
  const editBlockReason = readOnly
    ? 'Read-only connection — editing is disabled'
    : detail && !detail.editable
      ? detail.editReason ?? 'This table is not editable'
      : '';

  const clearEditingState = useCallback(() => {
    setPending({});
    undoRef.current = [];
    setSelected({});
    setEditingId(null);
    setLongEdit(null);
  }, []);

  /** True when it is safe to leave the current table/profile. */
  const guardPending = useCallback((): boolean => {
    const n = Object.keys(pending).length;
    if (n === 0) return true;
    return window.confirm(
      `You have ${n} pending change(s) that have not been applied. Discard them and switch?`,
    );
  }, [pending]);

  const persistUI = useCallback((partial: Partial<UIState>) => {
    uiRef.current = { ...uiRef.current, ...partial };
    if (!restoredRef.current) return;
    void api.SetUIState({ ...uiRef.current }).catch(() => {
      // UI-state persistence is best-effort
    });
  }, []);

  const changeTab = useCallback(
    (next: Tab) => {
      setTab(next);
      setOpenTabs((cur) => (cur.includes(next) ? cur : [...cur, next]));
      persistUI({ tab: next });
    },
    [persistUI],
  );

  const closeWorkspaceTab = useCallback((closing: Tab) => {
    setOpenTabs((cur) => {
      if (cur.length <= 1) return cur;
      const idx = cur.indexOf(closing);
      const next = cur.filter((t) => t !== closing);
      setTab((active) => {
        if (active !== closing) return active;
        const fallback = next[Math.min(idx, next.length - 1)] ?? 'home';
        persistUI({ tab: fallback });
        return fallback;
      });
      return next;
    });
  }, [persistUI]);

  const reorderWorkspaceTab = useCallback((from: Tab, to: Tab) => {
    setOpenTabs((cur) => {
      const next = cur.filter((t) => t !== from);
      next.splice(next.indexOf(to), 0, from);
      return next;
    });
  }, []);


  const refreshProfiles = useCallback(async (silent = false): Promise<Profile[]> => {
    try {
      const list = (await api.ListProfiles()).map(normalizeProfile);
      setProfiles(list);
      return list;
    } catch (e) {
      if (!silent) setError(errorMessage(e));
      return [];
    }
  }, []);

  const refreshSaved = useCallback(async () => {
    try {
      setSavedQueries(await api.ListSavedQueries());
    } catch {
      // saved queries are best-effort in the UI
    }
  }, []);

  const refreshPlugins = useCallback(async () => {
    try {
      const list = await api.ListPlugins();
      setPlugins(list.plugins ?? []);
    } catch {
      // Plugins are optional; built-in themes/formats still work.
    }
  }, []);
  // A plugin theme applies only while its plugin is installed and
  // enabled; otherwise display falls back (saved choice is kept, so
  // re-enabling the plugin restores the theme).
  const pluginTheme = settings.theme.startsWith('plugin:')
    ? plugins.find((p) => p.type === 'theme' && p.enabled && !p.error
      && settings.theme === `plugin:${p.id}`)
    : undefined;
  const darkThemes = ['dark', 'dracula', 'nord', 'solarized-dark'];
  const dark = darkThemes.includes(settings.theme)
    || (settings.theme === 'system' && systemDark)
    || (pluginTheme ? Boolean(pluginTheme.dark) : false);
  const sessionProfile = profiles.find((p) => p.id === session?.profileId);
  const isProd = sessionProfile?.color === 'prod';

  const saveSettings = useCallback((next: Settings) => {
    settingsRef.current = next;
    setSettings(next);
    void api.SaveSettings(next).catch((e) => setError(errorMessage(e)));
  }, []);

  // Theme + grid font apply. Plugin themes layer validated colour
  // tokens over the built-in dark/light base; token names/values
  // are re-checked here as defence in depth (backend validates too).
  useEffect(() => {
    const root = document.documentElement;
    root.dataset.theme = settings.theme === 'system' || settings.theme.startsWith('plugin:')
      ? (dark ? 'dark' : 'light')
      : settings.theme;
    for (const key of appliedThemeTokens.current) {
      root.style.removeProperty(`--${key}`);
    }
    appliedThemeTokens.current = [];
    if (pluginTheme?.tokens) {
      for (const [key, value] of Object.entries(pluginTheme.tokens)) {
        if (/^[a-z0-9-]+$/.test(key)
          && /^(#[0-9a-fA-F]{3,8}|rgba?\([0-9.,\s]+\))$/.test(value)) {
          root.style.setProperty(`--${key}`, value);
          appliedThemeTokens.current.push(key);
        }
      }
    }
    root.style.setProperty('--grid-font', `${settings.gridFontSize}px`);
  }, [dark, settings.gridFontSize, settings.theme, pluginTheme]);

  useEffect(() => {
    const mq = window.matchMedia('(prefers-color-scheme: dark)');
    const onChange = (e: MediaQueryListEvent) => setSystemDark(e.matches);
    mq.addEventListener('change', onChange);
    return () => mq.removeEventListener('change', onChange);
  }, []);

  // Load settings + saved queries once; default page size comes from settings.
  useEffect(() => {
    void (async () => {
      try {
        const loaded = { ...defaultSettings(), ...(await api.GetSettings()) };
        settingsRef.current = loaded;
        setSettings(loaded);
        if ([100, 500, 1000].includes(loaded.defaultPageSize)) {
          setPageSize(loaded.defaultPageSize);
        }
      } catch {
        // older backend without settings: defaults apply
      }
      void refreshSaved();
      void refreshPlugins();
      // Automatic update check: backend throttles to once/day, respects
      // the Settings toggle, and fails silently offline.
      void api.CheckForUpdates(false)
        .then((info) => { if (info.updateAvailable) setUpdateInfo(info); })
        .catch(() => { /* silent */ });
    })();
  }, [refreshSaved]);

  const pinKey = (profileId: number, table: string) => `${profileId}:${table}`;
  const togglePin = useCallback((table: string) => {
    if (!session) return;
    const key = pinKey(session.profileId, table);
    const cur = settingsRef.current;
    const pinnedTables = cur.pinnedTables.includes(key)
      ? cur.pinnedTables.filter((k) => k !== key)
      : [...cur.pinnedTables, key];
    saveSettings({ ...cur, pinnedTables });
  }, [session, saveSettings]);

  const touchRecent = useCallback((profileId: number, table: string) => {
    const key = pinKey(profileId, table);
    const cur = settingsRef.current;
    const recentTables = [key, ...cur.recentTables.filter((k) => k !== key)].slice(0, 32);
    if (JSON.stringify(recentTables) !== JSON.stringify(cur.recentTables)) {
      saveSettings({ ...cur, recentTables });
    }
  }, [saveSettings]);

  // Column cache for palette + editor autocomplete.
  useEffect(() => {
    if (detail) {
      setColumnsByTable((cur) => ({
        ...cur,
        [detail.table.name]: detail.columns.map((c) => c.name),
      }));
    }
  }, [detail]);

  const describeForPalette = useCallback((names: string[]) => {
    if (!session) return;
    for (const name of names) {
      void api.DescribeTable(session.id, name)
        .then((d) => setColumnsByTable((cur) => (
          cur[name] ? cur : { ...cur, [name]: d.columns.map((c) => c.name) }
        )))
        .catch(() => { /* palette column search is best-effort */ });
    }
  }, [session]);

  const loadPage = useCallback(
    async (
      sess: SessionInfo, table: string, p: number, size: number,
      term: string, sort: string, desc: boolean, flts: Filter[] = [],
      sortSpecs?: SortSpec[],
    ) => {
      try {
        const data = await api.FetchPage(sess.id, {
          table, page: p, pageSize: size, sortColumn: sort, sortDesc: desc,
          sorts: sortSpecs ?? sortsRef.current,
          search: term, filters: flts,
        });
        setPage(data);
        setPageNum(p);
      } catch (e) {
        if (isConnectionLost(e)) noteConnLostRef.current(errorMessage(e));
        throw e;
      }
    },
    [],
  );

  const openTable = useCallback(
    async (
      sess: SessionInfo, table: string,
      opts?: {
        filters?: Filter[]; search?: string; page?: number;
        sortColumn?: string; sortDesc?: boolean;
      },
    ) => {
      setError('');
      const d = await api.DescribeTable(sess.id, table);
      // Switching tables drops pending edits / selection (callers confirm
      // with the user first via guardPending when there are pending edits).
      clearEditingState();
      setDetail(d);
      const flts = opts?.filters ?? [];
      const term = opts?.search ?? '';
      const sort = opts?.sortColumn ?? '';
      const desc = opts?.sortDesc ?? false;
      setFilters(flts);
      setSearch(term);
      setSortColumn(sort);
      setSortDesc(desc);
      const initialSorts = sort ? [{ column: sort, desc }] : [];
      setSorts(initialSorts);
      sortsRef.current = initialSorts;
      await loadPage(sess, table, opts?.page ?? 1, pageSize, term, sort, desc, flts, initialSorts);
      persistUI({ table });
      touchRecent(sess.profileId, table);
    },
    [loadPage, pageSize, persistUI, clearEditingState, touchRecent],
  );

  const openExplore = useCallback((section: string, presetProfileId = 0) => {
    setExploreSection(section);
    persistUI({ exploreSection: section });
    if (presetProfileId) setExplorePreset(presetProfileId);
    changeTab('explore');
  }, [changeTab, persistUI]);

  /** Sidebar navigation: Performance lands on the perf Explore section. */
  useEffect(() => { if (tab === 'migration') setMigrationOpened(true); }, [tab]);
  const navigateStudio = useCallback((id: Tab) => {
    if (id === 'explore') { openExplore('perf'); return; }
    if (id === 'migration') setMigrationOpened(true);
    if (id === 'compare') setCompareOpened(true);
    changeTab(id);
  }, [changeTab, openExplore]);

  const connect = useCallback(
    async (profile: Profile, opts?: { table?: string; tab?: Tab }): Promise<SessionInfo | null> => {
      // Redis/MongoDB have no SQL session — open their Explore browser.
      if (isNoSQL(profile.driver)) {
        openExplore(profile.driver === 'redis' ? 'redis' : 'mongo', profile.id);
        setNotice(`${profile.name} opens in Explore — ${driverLabel(profile.driver)} has no SQL session`);
        return null;
      }
      if (!guardPending()) return null;
      setBusy(true);
      setError('');
      setNotice('');
      setHighlightId(null);
      try {
        if (session) await api.Disconnect(session.id);
        const sess = await api.ConnectProfile(profile.id);
        window.clearTimeout(reconnectTimer.current);
        setConnLost(null);
        setSession(sess);
        setNavStack([]);
        const list = await api.ListTables(sess.id);
        setTables(list);
        setColumnsByTable({});
        setNotice(
          `Connected: ${sess.profileName} · ${driverLabel(sess.driver)} ${sess.serverVersion}` +
            `${sess.readOnly ? ' · read-only' : ''}`,
        );
        persistUI({ profileId: profile.id, table: '' });
        // Backend bumps lastUsedAt; re-list so the sidebar is recent-first.
        void refreshProfiles(true);
        const target = opts?.table && list.some((t) => t.name === opts.table)
          ? opts.table
          : list[0]?.name;
        if (target) {
          await openTable(sess, target);
          const nextTab = opts?.tab ?? 'grid';
          setTab(nextTab);
          setOpenTabs((cur) => (cur.includes(nextTab) ? cur : [...cur, nextTab]));
          persistUI({ tab: nextTab });
        } else {
          setDetail(null);
          setPage(null);
        }
        return sess;
      } catch (e) {
        setError(errorMessage(e));
        return null;
      } finally {
        setBusy(false);
      }
    },
    [session, openTable, persistUI, refreshProfiles, guardPending, openExplore],
  );

  const openDataFile = useCallback(async (result: DataFileResult) => {
    await refreshProfiles(true);
    const sess = await connect(normalizeProfile(result.profile), { table: result.table });
    if (sess) {
      setNotice(`${result.note} Table “${result.table}” · ${result.rowCount.toLocaleString()} rows (read-only).`);
    }
  }, [connect, refreshProfiles]);

  // Initial load + session restore. SQLite auto-reconnects and reopens the
  // saved table; remote profiles never auto-connect (they may need network
  // / VPN and hit production) — highlight and let the user click.
  useEffect(() => {
    void (async () => {
      void api.SecretStoreInfo().then(setSecretInfo).catch(() => {
        // older backend without the method: no banner
      });
      const list = await refreshProfiles();
      let ui: UIState | null = null;
      try {
        ui = await api.GetUIState();
      } catch {
        ui = null;
      }
      const savedTab: Tab = (['home', 'tools', 'sql', 'conn', 'erd', 'compare', 'power', 'explore', 'builder', 'grid', 'connections', 'projects', 'migration', 'dataeng', 'testing', 'backup', 'activity'] as string[]).includes(ui?.tab ?? '') ? (ui?.tab as Tab) : 'home';
      setOpenTabs(savedTab === 'home' ? ['home'] : ['home', savedTab]);
      uiRef.current = {
        profileId: ui?.profileId ?? 0,
        table: ui?.table ?? '',
        tab: savedTab,
        exploreSection: ui?.exploreSection ?? 'search',
        sideCollapsed: ui?.sideCollapsed ?? false,
      };
      if (ui?.exploreSection) setExploreSection(ui.exploreSection);
      if (ui?.sideCollapsed && window.innerWidth > 860) setSideCollapsed(true);
      // app.db corruption recovery at startup is reported, never silent.
      void api.RecoveryNote().then((note) => { if (note) setError(note); }).catch(() => {});
      restoredRef.current = true;
      const profile = ui ? list.find((p) => p.id === ui.profileId) : undefined;
      if (!ui || !profile) return;
      setTab(savedTab);
      if (profile.driver === 'sqlite') {
        const ok = await connect(profile, { table: ui.table, tab: savedTab });
        if (!ok) setHighlightId(profile.id);
      } else {
        setHighlightId(profile.id);
        setNotice(`Last session: ${profile.name} — click to reconnect`);
      }
    })();
    // Runs once on mount; connect/refresh closures capture initial state,
    // which is what restore wants (no session yet).
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Drag & drop: Wails emits "file-drop" with string[] paths. The handler
  // lives in a ref so we subscribe exactly once but always see fresh state.
  const dropHandlerRef = useRef<(paths: string[]) => void>(() => {});
  dropHandlerRef.current = (paths: string[]) => {
    const path = paths.find((p) => /\.(db|sqlite|sqlite3)$/i.test(p));
    if (!path) {
      setError('Drop a SQLite file (.db, .sqlite, .sqlite3) to open it');
      return;
    }
    void (async () => {
      try {
        let profile = profiles.find((p) => p.driver === 'sqlite' && p.path === path);
        if (!profile) {
          let name = fileBaseName(path) || 'sqlite-db';
          if (profiles.some((p) => p.name === name)) {
            let n = 2;
            while (profiles.some((p) => p.name === `${name}-${n}`)) n += 1;
            name = `${name}-${n}`;
          }
          profile = await api.SaveProfile({ ...emptyProfile(), name, driver: 'sqlite', path });
          await refreshProfiles(true);
        }
        await connect(profile);
      } catch (e) {
        setError(errorMessage(e));
      }
    })();
  };

  useEffect(() => {
    const prevent = (e: DragEvent) => e.preventDefault();
    window.addEventListener('dragover', prevent);
    window.addEventListener('drop', prevent);
    const off = window.runtime?.EventsOn?.('file-drop', (...data: unknown[]) => {
      const paths = Array.isArray(data[0]) ? data[0].filter((x): x is string => typeof x === 'string') : [];
      dropHandlerRef.current(paths);
    });
    return () => {
      window.removeEventListener('dragover', prevent);
      window.removeEventListener('drop', prevent);
      if (typeof off === 'function') off();
    };
  }, []);

  const onSearch = (term: string) => {
    setSearch(term);
    window.clearTimeout(searchTimer.current);
    searchTimer.current = window.setTimeout(() => {
      if (session && detail) {
        void loadPage(session, detail.table.name, 1, pageSize, term, sortColumn, sortDesc, filters)
          .catch((e) => setError(errorMessage(e)));
      }
    }, 300);
  };

  const onSort = (column: string, shiftKey = false) => {
    if (!session || !detail) return;
    let next: SortSpec[];
    if (shiftKey) {
      // Shift+click: add a sort key, or flip/remove an existing one
      // (asc -> desc -> removed), keeping the other keys' order.
      const existing = sorts.find((s) => s.column === column);
      if (!existing) next = [...sorts, { column, desc: false }];
      else if (!existing.desc) next = sorts.map((s) => (s.column === column ? { ...s, desc: true } : s));
      else next = sorts.filter((s) => s.column !== column);
    } else {
      const desc = sorts.length === 1 && sorts[0].column === column ? !sorts[0].desc : false;
      next = [{ column, desc }];
    }
    setSorts(next);
    sortsRef.current = next;
    setSortColumn(next[0]?.column ?? '');
    setSortDesc(next[0]?.desc ?? false);
    void loadPage(session, detail.table.name, 1, pageSize, search,
      next[0]?.column ?? '', next[0]?.desc ?? false, filters, next)
      .catch((e) => setError(errorMessage(e)));
  };

  /** Ensure the live session is for profileId (query tabs bind a profile;
   *  one live session at a time, so this may reconnect). */
  const ensureSession = useCallback(async (profileId: number): Promise<SessionInfo | null> => {
    if (session?.profileId === profileId) return session;
    const profile = profiles.find((p) => p.id === profileId);
    if (!profile) {
      setError('Profile for this query tab no longer exists');
      return null;
    }
    return connect(profile, { tab: 'sql' });
  }, [session, profiles, connect]);

  const refreshSchema = useCallback(async () => {
    if (!session) return;
    try {
      setTables(await api.ListTables(session.id));
      setColumnsByTable({});
      if (detail) {
        const d = await api.DescribeTable(session.id, detail.table.name);
        setDetail(d);
      }
      setNotice('Schema refreshed');
    } catch (e) {
      setError(errorMessage(e));
    }
  }, [session, detail]);

  // --- Connection recovery ---
  const doReconnect = useCallback(async (attempt: number): Promise<boolean> => {
    const sess = sessionRef.current;
    if (!sess) return false;
    setConnLost((cur) => (cur ? { ...cur, attempt, retrying: true } : cur));
    try {
      const fresh = await api.ReconnectSession(sess.id);
      setSession(fresh);
      window.clearTimeout(reconnectTimer.current);
      setConnLost(null);
      setError('');
      setNotice(`Reconnected: ${fresh.profileName} · ${driverLabel(fresh.driver)} ${fresh.serverVersion}${fresh.readOnly ? ' · read-only' : ''}`);
      // Refresh read state (tables + current page) — reads only.
      try {
        setTables(await api.ListTables(fresh.id));
        if (detail) {
          await loadPage(fresh, detail.table.name, pageNum, pageSize, search, sortColumn, sortDesc, filters);
        }
      } catch { /* banner cleared; user can refresh manually */ }
      return true;
    } catch (e) {
      const next = attempt + 1;
      setConnLost({ message: errorMessage(e), attempt: next, retrying: false });
      if (next < MAX_AUTO_RECONNECTS) {
        reconnectTimer.current = window.setTimeout(() => void doReconnect(next), reconnectBackoffMs(next));
      }
      return false;
    }
  }, [detail, pageNum, pageSize, search, sortColumn, sortDesc, filters, loadPage]);

  const noteConnLost = useCallback((message: string) => {
    if (!sessionRef.current) return;
    setConnLost((cur) => {
      if (cur) return cur; // already handling this drop
      reconnectTimer.current = window.setTimeout(() => void doReconnect(0), reconnectBackoffMs(0));
      return { message, attempt: 0, retrying: false };
    });
  }, [doReconnect]);
  noteConnLostRef.current = noteConnLost;

  // Heartbeat: ping remote sessions so a server restart / dropped
  // tunnel surfaces as the reconnect banner instead of a surprise
  // error on the next click. SQLite files don't drop — skip them.
  useEffect(() => {
    if (!session || session.driver === 'sqlite' || connLost) return undefined;
    const ping = () => {
      void api.PingSession(session.id).catch((e) => {
        if (isConnectionLost(e)) noteConnLost(errorMessage(e));
      });
    };
    const t = window.setInterval(ping, 30000);
    window.addEventListener('focus', ping);
    return () => { window.clearInterval(t); window.removeEventListener('focus', ping); };
  }, [session, connLost, noteConnLost]);

  const manualReconnect = useCallback(() => {
    window.clearTimeout(reconnectTimer.current);
    void doReconnect(0);
  }, [doReconnect]);

  // --- Studio Phase 2: favourites, duplicate, test, pool, properties ---
  const toggleFavourite = useCallback(async (profile: Profile) => {
    try {
      const updated = await api.SetProfileFavourite(profile.id, !profile.favourite);
      setProfiles((cur) => cur.map((x) => (x.id === updated.id ? normalizeProfile(updated) : x)));
      setNotice(updated.favourite ? `Favourite: ${updated.name}` : `Removed favourite: ${updated.name}`);
    } catch (e) {
      setError(errorMessage(e));
    }
  }, []);

  const duplicateConnection = useCallback(async (profile: Profile) => {
    try {
      const dup = await api.DuplicateProfile(profile.id);
      await refreshProfiles(true);
      setNotice(`Duplicated as ${dup.name} (password copied in the keyring, never shown)`);
    } catch (e) {
      setError(errorMessage(e));
    }
  }, [refreshProfiles]);

  const testConnectionCard = useCallback(async (profile: Profile) => {
    try {
      const result = await api.TestConnection(normalizeProfile(profile));
      setNotice(`Test OK: ${profile.name} · ${result.message}`);
    } catch (e) {
      setError(`Test failed: ${profile.name} · ${errorMessage(e)}`);
    } finally {
      void refreshProfiles(true); // last-test outcome recorded backend-side
    }
  }, [refreshProfiles]);

  const refreshPool = useCallback(async () => {
    if (!session) { setPoolStatus(null); return; }
    try {
      setPoolStatus(await api.GetPoolStatus(session.id));
    } catch {
      setPoolStatus(null);
    }
  }, [session]);

  useEffect(() => { void refreshPool(); }, [refreshPool, inspectorOpen]);

  // Inspector object properties (size etc.) follow the selected table.
  useEffect(() => {
    if (!session || !detail) { setObjectProps(null); return undefined; }
    let cancelled = false;
    void api.GetObjectProperties(session.id, detail.table.name)
      .then((props) => { if (!cancelled) setObjectProps(props); })
      .catch(() => { if (!cancelled) setObjectProps(null); });
    return () => { cancelled = true; };
  }, [session, detail]);

  const showProperties = useCallback(async (table: string) => {
    if (!session) return;
    try {
      const props = await api.GetObjectProperties(session.id, table);
      setDetail(props.detail);
      setObjectProps(props);
      setInspectorOpen(true);
    } catch (e) {
      setError(errorMessage(e));
    }
  }, [session]);

  const newQueryForTable = useCallback((table: string) => {
    const quote = session?.driver === 'mysql'
      ? `\`${table.replace(/`/g, '``')}\``
      : `"${table.replace(/"/g, '""')}"`;
    changeTab('sql');
    window.dispatchEvent(new CustomEvent('dbqb:new-query-tab', {
      detail: `SELECT * FROM ${quote} LIMIT 100;`,
    }));
  }, [session, changeTab]);

  // --- Phase 3: pending edits, preview/apply, navigation ---

  const refreshAudit = useCallback(async () => {
    setAuditLoading(true);
    try {
      setAudit(await api.ListAudit(50));
    } catch {
      // audit viewer is best-effort
    } finally {
      setAuditLoading(false);
    }
  }, []);

  useEffect(() => {
    if (tab === 'conn' || tab === 'home' || tab === 'activity' || bottomOpen) {
      void refreshAudit();
      void refreshHistory();
    }
  }, [tab, bottomOpen, refreshAudit, refreshHistory]);

  const commitPending = (column: ColumnInfo, key: KeyValue[], original: CellValue, value: CellValue) => {
    if (!detail) return;
    const id = pendingId(detail.table.name, key, column.name);
    const prev = pending[id] ?? null;
    undoRef.current.push({ id, prev });
    setPending((cur) => {
      const next = { ...cur };
      if (valuesEqual(value, original)) {
        delete next[id];
      } else {
        next[id] = {
          id, table: detail.table.name,
          change: { column: column.name, key, value }, original,
        };
      }
      return next;
    });
    setEditingId(null);
    setLongEdit(null);
  };

  const undoPending = useCallback(() => {
    const last = undoRef.current.pop();
    if (!last) return;
    setPending((cur) => {
      const next = { ...cur };
      if (last.prev) next[last.id] = last.prev;
      else delete next[last.id];
      return next;
    });
  }, []);

  useKeyboardShortcuts({ undoPending, openExplore, setShowPalette, tab, setNavCollapsed, setBottomOpen, setOpenTabs, setTab, persistUI, closeWorkspaceTab, refreshSchema, setShowShortcuts, showOnboarding, dismissOnboarding, showDesigner, setShowDesigner, showRestore, setShowRestore, showAdvisor, setShowAdvisor, showFake, setShowFake, showImport, setShowImport, showPalette, exportCtx, setExportCtx, showBackup, setShowBackup, codegenTable, setCodegenTable, statsColumn, setStatsColumn, showSettings, setShowSettings, showShortcuts, previewState, applyBusy, setPreviewState, refBy, setRefBy, rowDetail, setRowDetail, longEdit, setLongEdit, insertState, setInsertState, editingId, setEditingId, sideCollapsed, setSideCollapsed });

  const startEdit = (row: Cell[], cell: Cell, column: ColumnInfo) => {
    if (!detail || !canEdit || column.pk || cell.kind === 'bytes') return;
    const key = keyOf(detail, row);
    const id = pendingId(detail.table.name, key, column.name);
    const original = cellValueOf(cell);
    const initial = pending[id]?.change.value ?? original;
    const kind = editorKind(column, { kind: cell.kind, value: initial.value });
    if (kind === 'long') {
      setLongEdit({
        column, key, original, initial,
        isJson: cell.kind === 'json' || /JSON/i.test(column.type),
      });
    } else {
      setEditingId(id);
    }
  };

  const openPreview = async (cs: ChangeSet, source: PreviewSource) => {
    if (!session) return;
    setApplyBusy(true);
    setError('');
    try {
      const preview = await api.PreviewChanges(session.id, cs);
      setPreviewState({ cs, preview, source, error: '' });
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setApplyBusy(false);
    }
  };

  const doApply = async (cs: ChangeSet, source: PreviewSource) => {
    if (!session || !detail) return;
    setApplyBusy(true);
    try {
      const result = await api.ApplyChanges(session.id, cs);
      setPreviewState(null);
      if (source === 'pending') {
        setPending({});
        undoRef.current = [];
      } else if (source === 'delete') {
        setSelected({});
      } else {
        setInsertState(null);
      }
      setNotice(
        `Applied to ${detail.table.name}: ${result.affected} row(s) affected · ` +
        `${result.statements} statement(s) · ${result.durationMs} ms`,
      );
      // Stay on the page, unless a delete emptied a later page.
      const emptiedPage = source === 'delete' && page !== null
        && cs.deletes.length >= page.rows.length && pageNum > 1;
      await loadPage(
        session, detail.table.name, emptiedPage ? pageNum - 1 : pageNum,
        pageSize, search, sortColumn, sortDesc, filters,
      );
      setTables(await api.ListTables(session.id));
      void refreshAudit();
    } catch (e) {
      // Keep pending changes / selection / form so the user can fix & retry.
      // A write that died with the connection has an UNKNOWN outcome:
      // never auto-retried — say so and tell the user to verify.
      const msg = isConnectionLost(e)
        ? 'Connection lost during the write — the result is unknown. It was NOT retried automatically. Reconnect and verify the data before applying again.'
        : errorMessage(e);
      if (isConnectionLost(e)) noteConnLostRef.current(errorMessage(e));
      if (previewState) {
        setPreviewState((cur) => (cur ? { ...cur, error: msg } : cur));
      } else {
        setError(msg);
      }
    } finally {
      setApplyBusy(false);
    }
  };

  const confirmApply = async () => {
    if (previewState) await doApply(previewState.cs, previewState.source);
  };

  /** Grid delete: preview modal unless confirm-before-delete is OFF
   *  (never skippable on a prod profile). */
  const requestDelete = () => {
    if (!detail) return;
    const cs: ChangeSet = {
      table: detail.table.name, updates: [], inserts: [],
      deletes: Object.values(selected).map((key) => ({ key })),
    };
    if (!settings.confirmBeforeDelete && !isProd) {
      void doApply(cs, 'delete');
    } else {
      void openPreview(cs, 'delete');
    }
  };

  const applyFilters = (next: Filter[]) => {
    setFilters(next);
    if (session && detail) {
      void loadPage(session, detail.table.name, 1, pageSize, search, sortColumn, sortDesc, next)
        .catch((e) => setError(errorMessage(e)));
    }
  };

  /** FK / referenced-by navigation; returns false if the user kept pending edits. */
  const navigateTo = (table: string, flts: Filter[]): boolean => {
    if (!session || !detail) return false;
    if (!guardPending()) return false;
    setNavStack((stack) => [...stack, {
      table: detail.table.name, filters, search,
      page: pageNum, sortColumn, sortDesc,
    }]);
    setShowFilters(false);
    changeTab('grid');
    void openTable(session, table, { filters: flts })
      .catch((e) => setError(errorMessage(e)));
    return true;
  };

  const goBack = () => {
    if (!session || navStack.length === 0) return;
    if (!guardPending()) return;
    const prev = navStack[navStack.length - 1];
    setNavStack((stack) => stack.slice(0, -1));
    void openTable(session, prev.table, {
      filters: prev.filters, search: prev.search, page: prev.page,
      sortColumn: prev.sortColumn, sortDesc: prev.sortDesc,
    }).catch((e) => setError(errorMessage(e)));
  };

  const openRowDetail = (row: Cell[]) => {
    if (!session || !detail) return;
    setRowDetail({ columns: detail.columns, row, loading: detail.keyColumns.length > 0, error: '' });
    if (detail.keyColumns.length === 0) return;
    void api.FetchRowDetail(session.id, detail.table.name, keyOf(detail, row))
      .then((d) => setRowDetail({ columns: d.columns, row: d.row, loading: false, error: '' }))
      .catch((e) => setRowDetail((cur) => (cur
        ? { ...cur, loading: false, error: `Full row fetch failed, showing page values: ${errorMessage(e)}` }
        : cur)));
  };

  const openReferencedBy = (row: Cell[]) => {
    if (!session || !detail || detail.keyColumns.length === 0) return;
    const table = detail.table.name;
    setRefBy({ table, row, loading: true, items: [], error: '' });
    void api.ReferencedBy(session.id, table, keyOf(detail, row))
      .then((items) => setRefBy((cur) => (cur ? { ...cur, loading: false, items } : cur)))
      .catch((e) => setRefBy((cur) => (cur
        ? { ...cur, loading: false, error: errorMessage(e) }
        : cur)));
  };

  const pickReferencedBy = (item: ReferencedBy) => {
    if (!detail || !refBy) return;
    const idx = detail.columns.findIndex((c) => c.name === item.toColumn);
    const cell = idx >= 0 ? refBy.row[idx] : undefined;
    const flt: Filter = !cell || cell.kind === 'null'
      ? { column: item.fromColumn, operator: 'isnull', value: '' }
      : { column: item.fromColumn, operator: 'eq', value: cell.value };
    if (navigateTo(item.fromTable, [flt])) setRefBy(null);
  };

  const openDuplicate = (row: Cell[]) => {
    if (!detail) return;
    const initial: Record<string, CellValue> = {};
    detail.columns.forEach((col, i) => {
      if (!col.pk && row[i]) initial[col.name] = cellValueOf(row[i]);
    });
    setInsertState({ initial, duplicate: true });
  };

  const { setDriver, setColor, resetForm, editProfile, browseSQLite, fillFromURL, sshProblems, clearSshKeyPassphrase, testConnection, saveProfile, deleteProfile } = useConnectionForm({ form, setForm, setUrlInput, setUrlNote, changeTab, setError, urlInput, setBusy, sshKeyInfo, setNotice, refreshProfiles, setFormTouched, highlightId, setHighlightId });

  const fkColumns = new Set(detail?.foreignKeys.map((fk) => fk.fromColumn) ?? []);
  // Data Studio Phase 7: per-table column display order + widths,
  // persisted in settings like pinned columns.
  const columnLayoutKey = `${session?.profileId}:${detail?.table.name ?? ''}`;
  const orderedColumns = (() => {
    const cols = (page?.columns ?? []).map((c, ci) => ({ c, ci }));
    const order = settings.columnOrder?.[columnLayoutKey] ?? [];
    if (!order.length) return cols;
    const rank = new Map(order.map((name, i) => [name, i]));
    return [...cols].sort((a, b) =>
      (rank.get(a.c.name) ?? order.length + a.ci) -
      (rank.get(b.c.name) ?? order.length + b.ci));
  })();
  const columnWidths = settings.columnWidths?.[columnLayoutKey] ?? {};
  const reorderColumn = (fromName: string, toName: string) => {
    if (!fromName || fromName === toName) return;
    const names = orderedColumns.map(({ c }) => c.name);
    const from = names.indexOf(fromName);
    const to = names.indexOf(toName);
    if (from < 0 || to < 0) return;
    names.splice(to, 0, names.splice(from, 1)[0]);
    saveSettings({
      ...settings,
      columnOrder: { ...settings.columnOrder, [columnLayoutKey]: names },
    });
  };
  const startColumnResize = (e: React.PointerEvent, columnName: string) => {
    e.preventDefault();
    e.stopPropagation();
    const startX = e.clientX;
    const startWidth = columnWidths[columnName] ?? 160;
    const move = (ev: PointerEvent) => {
      const width = Math.max(72, Math.min(640, startWidth + ev.clientX - startX));
      setSettings((cur) => ({
        ...cur,
        columnWidths: {
          ...cur.columnWidths,
          [columnLayoutKey]: { ...cur.columnWidths?.[columnLayoutKey], [columnName]: width },
        },
      }));
    };
    const up = (ev: PointerEvent) => {
      window.removeEventListener('pointermove', move);
      window.removeEventListener('pointerup', up);
      const width = Math.max(72, Math.min(640, startWidth + ev.clientX - startX));
      saveSettings({
        ...settingsRef.current,
        columnWidths: {
          ...settingsRef.current.columnWidths,
          [columnLayoutKey]: {
            ...settingsRef.current.columnWidths?.[columnLayoutKey],
            [columnName]: width,
          },
        },
      });
    };
    window.addEventListener('pointermove', move);
    window.addEventListener('pointerup', up);
  };

  // --- Phase 4 derived: pinned / recent tables for the live profile ---
  const pinnedNames = session
    ? settings.pinnedTables
      .filter((k) => k.startsWith(`${session.profileId}:`))
      .map((k) => k.slice(String(session.profileId).length + 1))
      .filter((name) => tables.some((t) => t.name === name))
    : [];
  const recentNames = session
    ? settings.recentTables
      .filter((k) => k.startsWith(`${session.profileId}:`))
      .map((k) => k.slice(String(session.profileId).length + 1))
      .filter((name) => tables.some((t) => t.name === name) && !pinnedNames.includes(name))
      .slice(0, 8)
    : [];

  const openTableFromSidebar = (name: string) => {
    if (session && guardPending()) {
      closeSideOnSmall();
      setNavStack([]);
      changeTab('grid');
      void openTable(session, name).catch((e) => setError(errorMessage(e)));
    }
  };

  const gridExportCtx = (): ExportContext | null => (detail ? {
    table: detail.table.name,
    page: {
      table: detail.table.name, page: pageNum, pageSize,
      sortColumn, sortDesc, sorts, search, filters,
    },
    defaultScope: filters.length > 0 || search ? 'filtered' : 'page',
  } : null);

  const paletteAction = (id: string) => {
    if (id === 'new-query') window.dispatchEvent(new CustomEvent('dbqb:new-query-tab'));
    else if (id === 'export') {
      const ctx = gridExportCtx();
      if (ctx && session) setExportCtx(ctx);
      else setError('Open a table first to export');
    } else if (id === 'backup') {
      if (session) setShowBackup(true);
      else setError('Connect first to back up');
    } else if (id === 'codegen') {
      if (detail && session) setCodegenTable(detail.table.name);
      else setError('Open a table first to generate code');
    } else if (id === 'import') {
      if (session) setShowImport(true);
      else setError('Connect first to import data');
    } else if (id === 'designer') {
      if (session) setShowDesigner(true);
      else setError('Connect first to use the table designer');
    } else if (id === 'restore') {
      if (session) setShowRestore(true);
      else setError('Connect first to restore a backup');
    } else if (id === 'advisor') {
      if (detail && session) setShowAdvisor(true);
      else setError('Open a table first for the index advisor');
    } else if (id === 'explain') {
      changeTab('sql');
      window.dispatchEvent(new CustomEvent('dbqb:explain-query'));
    } else if (id === 'ask-ai') {
      changeTab('sql');
      window.dispatchEvent(new CustomEvent('dbqb:ask-ai'));
    } else if (id === 'fake-data') {
      if (detail && session) setShowFake(true);
      else setError('Open a table first to generate fake data');
    } else if (id.startsWith('explore-')) openExplore(id.slice('explore-'.length));
    else if (id.startsWith('studio-')) navigateStudio(id.slice('studio-'.length) as Tab);
    else if (id === 'onboarding') setShowOnboarding(true);
    else if (id === 'erd') changeTab('erd');
    else if (id === 'compare') { setCompareOpened(true); changeTab('compare'); }
    else if (id === 'power') changeTab('power');
    else if (id === 'builder') changeTab('builder');
    else if (id === 'querydiff') openExplore('querydiff');
    else if (id === 'settings' || id === 'plugins') setShowSettings(true);
    else if (id === 'shortcuts') setShowShortcuts(true);
    else if (id === 'refresh') void refreshSchema();
  };
  const remote = isRemote(form.driver);

  const tlsField = (
    <div className="field">
      <label htmlFor="fld-app-1">TLS</label>
      <select id="fld-app-1"
        value={form.tlsMode || 'preferred'}
        onChange={(e) => setForm({ ...form, tlsMode: e.target.value as Profile['tlsMode'] })}
      >
        <option value="disable">Disable</option>
        <option value="preferred">Preferred (TLS if server supports it)</option>
        <option value="required">Required (verify with CA)</option>
      </select>
      {form.driver === 'oracle' && (
        <p className="hint">Oracle: Preferred connects plain (go-ora cannot try TCPS then fall back). Required uses TCPS with verification; the CA path below is the Oracle wallet directory.</p>
      )}
    </div>
  );

  const caField = form.tlsMode === 'required' && (
    <div className="field">
      <label htmlFor="fld-app-2">CA certificate path</label>
      <input id="fld-app-2"
        value={form.tlsCaPath} placeholder={form.driver === 'oracle' ? '/path/to/wallet (Oracle wallet directory)' : '/path/to/ca.pem (blank = system CA)'}
        onChange={(e) => setForm({ ...form, tlsCaPath: e.target.value })}
      />
    </div>
  );

  const { studioMenus } = buildStudioMenus({ session, detail, setForm, changeTab, openExplore, tab, setShowImport, gridExportCtx, setExportCtx, setShowBackup, setShowRestore, closeWorkspaceTab, pendingCount, undoPending, canEdit, editBlockReason, setInsertState, selectedCount, requestDelete, setShowFake, setShowSettings, setShowPalette, navCollapsed, setNavCollapsed, sideCollapsed, setSideCollapsed, persistUI, inspectorOpen, setInspectorOpen, bottomOpen, setBottomOpen, refreshSchema, paletteAction, setShowDesigner, setCompareOpened, navigateStudio, setShowAdvisor, setCodegenTable, openTabs, setShowShortcuts, setShowOnboarding });

  return (
    <div className="win">
      <a className="skip-link" href="#main-content"
        onClick={(e) => { e.preventDefault(); document.getElementById('main-content')?.focus(); }}>
        Skip to content
      </a>
      <AppHeader sideCollapsed={sideCollapsed} setSideCollapsed={setSideCollapsed} persistUI={persistUI} studioMenus={studioMenus} session={session} changeTab={changeTab} profiles={profiles} form={form} readOnly={readOnly} setShowPalette={setShowPalette} openExplore={openExplore} dark={dark} settingsRef={settingsRef} saveSettings={saveSettings} inspectorOpen={inspectorOpen} setInspectorOpen={setInspectorOpen} messages={messages} setBottomTab={setBottomTab} setBottomOpen={setBottomOpen} setShowSettings={setShowSettings} setShowShortcuts={setShowShortcuts} />
      <div className="shell">
      <StudioSidebar tab={tab} exploreSection={exploreSection} collapsed={navCollapsed}
        onNavigate={navigateStudio} onSettings={() => setShowSettings(true)} />

      <div className={(['home', 'tools', 'connections', 'projects', 'migration', 'dataeng', 'testing', 'backup', 'activity'] as Tab[]).includes(tab) ? 'body no-side' : 'body'}>
        {!sideCollapsed && <div className="side-backdrop" aria-hidden="true" onClick={() => setSideCollapsed(true)} />}
        <ConnectionSidebar sideCollapsed={sideCollapsed} profiles={profiles} groupFilter={groupFilter} setGroupFilter={setGroupFilter} session={session} highlightId={highlightId} closeSideOnSmall={closeSideOnSmall} connect={connect} settings={settings} sessionProfile={sessionProfile} tables={tables} detail={detail} pinnedNames={pinnedNames} recentNames={recentNames} openTableFromSidebar={openTableFromSidebar} togglePin={togglePin} newQueryForTable={newQueryForTable} changeTab={changeTab} setCompareOpened={setCompareOpened} showProperties={showProperties} refreshSchema={refreshSchema} openExplore={openExplore} setNotice={setNotice} setError={setError} />
        <div className="ws-col">
        <WorkspaceTabs tabs={openTabs} active={tab} sessionName={session?.profileName ?? ''}
          readOnly={readOnly} dirty={{ grid: pendingCount > 0, conn: formTouched }}
          onSelect={changeTab} onClose={closeWorkspaceTab} onReorder={reorderWorkspaceTab} />
        <main className="main" id="main-content" tabIndex={-1} aria-label="Main content">
          <MainBanners updateInfo={updateInfo} setUpdateInfo={setUpdateInfo} connLost={connLost} session={session} manualReconnect={manualReconnect} reconnectTimer={reconnectTimer} setConnLost={setConnLost} readOnly={readOnly} error={error} notice={notice} setError={setError} setNotice={setNotice} />
          <HomeConnections tab={tab} profiles={profiles} session={session} tables={tables} audit={audit} history={history} appVersion={appVersion} secretInfo={secretInfo} busy={busy} setForm={setForm} changeTab={changeTab} setProjectInitialPath={setProjectInitialPath} setShowImport={setShowImport} setCompareOpened={setCompareOpened} connect={connect} toggleFavourite={toggleFavourite} openExplore={openExplore} connSearch={connSearch} setConnSearch={setConnSearch} groupFilter={groupFilter} setGroupFilter={setGroupFilter} connFavOnly={connFavOnly} setConnFavOnly={setConnFavOnly} poolStatus={poolStatus} duplicateConnection={duplicateConnection} testConnectionCard={testConnectionCard} manualReconnect={manualReconnect} refreshPool={refreshPool} />
          <StudioTabs tab={tab} profiles={profiles} session={session} setError={setError} setNotice={setNotice} projectInitialPath={projectInitialPath} migrationOpened={migrationOpened} changeTab={changeTab} openExplore={openExplore} tables={tables} history={history} audit={audit} refreshAudit={refreshAudit} refreshHistory={refreshHistory} auditLoading={auditLoading} setCompareOpened={setCompareOpened} />
          <GridView tab={tab} detail={detail} page={page} busy={busy} session={session} search={search} readOnly={readOnly} setShowDesigner={setShowDesigner} setShowImport={setShowImport} setShowRestore={setShowRestore} changeTab={changeTab} openExplore={openExplore} setShowPalette={setShowPalette} navStack={navStack} goBack={goBack} pending={pending} sorts={sorts} onSearch={onSearch} showFilters={showFilters} setShowFilters={setShowFilters} filters={filters} canEdit={canEdit} editBlockReason={editBlockReason} setInsertState={setInsertState} gridExportCtx={gridExportCtx} setExportCtx={setExportCtx} selectedCount={selectedCount} applyBusy={applyBusy} selected={selected} setShowBulkEdit={setShowBulkEdit} requestDelete={requestDelete} setCodegenTable={setCodegenTable} setShowAdvisor={setShowAdvisor} setShowFake={setShowFake} setShowBackup={setShowBackup} applyFilters={applyFilters} setSelected={setSelected} orderedColumns={orderedColumns} dragColumnRef={dragColumnRef} reorderColumn={reorderColumn} columnWidths={columnWidths} settings={settings} onSort={onSort} fkColumns={fkColumns} setStatsColumn={setStatsColumn} saveSettings={saveSettings} startColumnResize={startColumnResize} editingId={editingId} setFocusCell={setFocusCell} startEdit={startEdit} openRowDetail={openRowDetail} openDuplicate={openDuplicate} openReferencedBy={openReferencedBy} setNotice={setNotice} setError={setError} focusCell={focusCell} commitPending={commitPending} setEditingId={setEditingId} navigateTo={navigateTo} pendingCount={pendingCount} setPending={setPending} undoRef={undoRef} openPreview={openPreview} pageNum={pageNum} loadPage={loadPage} pageSize={pageSize} sortColumn={sortColumn} sortDesc={sortDesc} setPageSize={setPageSize} />
          <WorkspaceViews tab={tab} session={session} profiles={profiles} tables={tables} columnsByTable={columnsByTable} savedQueries={savedQueries} dark={dark} settings={settings} ensureSession={ensureSession} noteConnLost={noteConnLost} refreshSaved={refreshSaved} setTables={setTables} setExportCtx={setExportCtx} changeTab={changeTab} setError={setError} setNotice={setNotice} detail={detail} openTableFromSidebar={openTableFromSidebar} compareOpened={compareOpened} exploreSection={exploreSection} setExploreSection={setExploreSection} explorePreset={explorePreset} guardPending={guardPending} openTable={openTable} openDataFile={openDataFile} />
          <ConnectionForm tab={tab} secretInfo={secretInfo} form={form} urlInput={urlInput} setUrlInput={setUrlInput} fillFromURL={fillFromURL} busy={busy} urlNote={urlNote} formTouched={formTouched} setForm={setForm} setDriver={setDriver} remote={remote} browseSQLite={browseSQLite} connect={connect} setUrlNote={setUrlNote} tlsField={tlsField} caField={caField} profiles={profiles} sshKeyInfo={sshKeyInfo} clearSshKeyPassphrase={clearSshKeyPassphrase} sshProblems={sshProblems} settings={settings} saveSettings={saveSettings} setColor={setColor} testConnection={testConnection} saveProfile={saveProfile} resetForm={resetForm} groupFilter={groupFilter} editProfile={editProfile} deleteProfile={deleteProfile} audit={audit} auditLoading={auditLoading} refreshAudit={refreshAudit} />
        </main>
        <BottomPanel open={bottomOpen} tab={bottomTab} onTab={setBottomTab}
          onToggle={() => setBottomOpen((v) => !v)} messages={messages}
          audit={audit} history={history} page={page} detailName={detail?.table.name ?? ''} />
        </div>
      </div>
      {inspectorOpen && (
        <Inspector session={session} profile={sessionProfile} detail={detail}
          tableCount={tables.length} pool={poolStatus} objectProps={objectProps}
          onClose={() => setInspectorOpen(false)}
          onOpenErd={() => changeTab('erd')}
          onDesigner={() => setShowDesigner(true)}
          onOpenData={() => changeTab('grid')}
          onReconnect={manualReconnect}
          onRefreshPool={() => void refreshPool()} />
      )}
      </div>

      <AppOverlays session={session} connLost={connLost} readOnly={readOnly} detail={detail} tab={tab} page={page} busy={busy} pendingCount={pendingCount} pending={pending} sessionProfile={sessionProfile} profiles={profiles} appVersion={appVersion} longEdit={longEdit} commitPending={commitPending} setLongEdit={setLongEdit} showBulkEdit={showBulkEdit} selectedCount={selectedCount} setShowBulkEdit={setShowBulkEdit} selected={selected} setNotice={setNotice} insertState={insertState} applyBusy={applyBusy} openPreview={openPreview} setInsertState={setInsertState} rowDetail={rowDetail} navigateTo={navigateTo} setRowDetail={setRowDetail} canEdit={canEdit} refBy={refBy} pickReferencedBy={pickReferencedBy} setRefBy={setRefBy} previewState={previewState} confirmApply={confirmApply} setPreviewState={setPreviewState} showPalette={showPalette} tables={tables} columnsByTable={columnsByTable} savedQueries={savedQueries} recentNames={recentNames} search={search} settings={settings} plugins={plugins} openTableFromSidebar={openTableFromSidebar} paletteAction={paletteAction} describeForPalette={describeForPalette} setShowPalette={setShowPalette} exportCtx={exportCtx} setExportCtx={setExportCtx} showBackup={showBackup} setShowBackup={setShowBackup} codegenTable={codegenTable} setCodegenTable={setCodegenTable} statsColumn={statsColumn} setStatsColumn={setStatsColumn} showImport={showImport} setShowImport={setShowImport} setTables={setTables} showFake={showFake} setShowFake={setShowFake} loadPage={loadPage} pageNum={pageNum} pageSize={pageSize} sortColumn={sortColumn} sortDesc={sortDesc} filters={filters} setError={setError} showDesigner={showDesigner} setShowDesigner={setShowDesigner} openTable={openTable} changeTab={changeTab} setDetail={setDetail} showRestore={showRestore} isProd={isProd} setShowRestore={setShowRestore} setColumnsByTable={setColumnsByTable} setPage={setPage} showAdvisor={showAdvisor} setShowAdvisor={setShowAdvisor} refreshSchema={refreshSchema} showSettings={showSettings} refreshPlugins={refreshPlugins} saveSettings={saveSettings} setPageSize={setPageSize} setShowSettings={setShowSettings} showShortcuts={showShortcuts} setShowShortcuts={setShowShortcuts} showOnboarding={showOnboarding} dismissOnboarding={dismissOnboarding} openExplore={openExplore} />
    </div>
  );
}

