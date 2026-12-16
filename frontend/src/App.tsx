import { Suspense, lazy, useCallback, useEffect, useRef, useState } from 'react';
import { Icon, DriverIcon, type IconName } from './components/Icon';
import {
  api, errorMessage, isWails, defaultSettings, isConnectionLost,
  reconnectBackoffMs, MAX_AUTO_RECONNECTS,
  type AuditEntry, type Cell, type CellValue, type ChangePreview,
  type ChangeSet, type ColumnInfo, type Filter,
  type KeyValue, type Page, type Profile,
  type ReferencedBy, type SavedQuery, type SecretStoreInfo,
  type DataFileResult, type ObjectProperties, type PluginInfo, type PoolStatus,
  type SessionInfo, type Settings, type SortSpec, type SSHKeyInfo, type TableDetail, type TableInfo,
  type UIState, type UpdateInfo,
} from './lib/api';
import { ExplorerTree } from './components/explorer';
import SqlWorkspace from './components/SqlWorkspace';
import { FkPreview } from './components/fkPreview';
import { useFocusTrap } from './lib/focusTrap';
import { EXPLORE_SECTIONS } from './components/exploreSections';
// Heavy/rare views are code-split: they load on first open, keeping the
// initial bundle (grid + SQL runner) lean.
// Studio Phase 4: unified Schema Designer canvas (React Flow) replaces
// the read-only ERD view; lazy so @xyflow/react stays out of the main bundle.
const DesignerView = lazy(() => import('./components/designer').then((m) => ({ default: m.DesignerView })));
const CompareView = lazy(() => import('./components/v15').then((m) => ({ default: m.CompareView })));
// Studio Phases 5/6: comparison + migration studio (lazy, kept mounted
// once opened so compare/plan/history state survives tab switches).
const MigrationStudioView = lazy(() => import('./components/migration').then((m) => ({ default: m.MigrationStudioView })));
const SnapshotView = lazy(() => import('./components/groupc').then((m) => ({ default: m.SnapshotView })));
const CsvImportModal = lazy(() => import('./components/v15').then((m) => ({ default: m.CsvImportModal })));
const ExploreView = lazy(() => import('./components/phase9'));
const BulkEditModal = lazy(() => import('./components/studio78').then((m) => ({ default: m.BulkEditModal })));
import { Palette } from './components/Palette';
import {
  BottomPanel, Dashboard, HubScreen, Inspector, MenuBar, StudioSidebar,
  WorkspaceTabs, type MenuDef, type StudioMessage, type StudioTab,
} from './components/studio';
import {
  BackupModal, CodegenModal, ColumnStatsPopover, ExportModal,
  SettingsModal, ShortcutsModal, type ExportContext,
} from './components/modals';
import {
  AuditList, ChangeBar, FilterBuilder, InlineCellEditor,
  InsertDrawer, LongTextDrawer, PreviewModal, ReferencedByModal,
  RowDetailDrawer, cellValueOf, editorKind, filterLabel, keyOf, keySig,
  pendingId, valuesEqual, type PendingEntry,
} from './components/editing';
const JsonEditDrawer = lazy(() => import('./components/phase6').then((m) => ({ default: m.JsonEditDrawer })));
const UpdateBanner = lazy(() => import('./components/phase7').then((m) => ({ default: m.UpdateBanner })));
const AISettingsSection = lazy(() => import('./components/phase6').then((m) => ({ default: m.AISettingsSection })));
const FakeDataModal = lazy(() => import('./components/phase6').then((m) => ({ default: m.FakeDataModal })));
const DesignerModal = lazy(() => import('./components/phase7').then((m) => ({ default: m.DesignerModal })));
const IndexAdvisorModal = lazy(() => import('./components/phase7').then((m) => ({ default: m.IndexAdvisorModal })));
const RestoreModal = lazy(() => import('./components/phase7').then((m) => ({ default: m.RestoreModal })));
const UpdateSettingsSection = lazy(() => import('./components/phase7').then((m) => ({ default: m.UpdateSettingsSection })));
const PowerView = lazy(() => import('./components/phase8').then((m) => ({ default: m.PowerView })));
const QueryBuilderView = lazy(() => import('./components/v080').then((m) => ({ default: m.QueryBuilderView })));
const PluginManagerSection = lazy(() => import('./components/plugins').then((m) => ({ default: m.PluginManagerSection })));

interface NavEntry {
  table: string;
  filters: Filter[];
  search: string;
  page: number;
  sortColumn: string;
  sortDesc: boolean;
}

type PreviewSource = 'pending' | 'delete' | 'insert';

type Tab = StudioTab;

const emptyProfile = (): Profile => ({
  id: 0, name: '', driver: 'sqlite', path: '', host: '', port: 0,
  database: '', username: '', schema: '', tlsMode: '', tlsCaPath: '',
  secretRef: '', hasPassword: false, password: '', draftToken: '',
  sshEnabled: false, sshHost: '', sshPort: 22, sshUser: '', sshKeyPath: '',
  sshHostKeyPolicy: 'strict', sshPassword: '', sshHasPassword: false,
  sshKeyPassphrase: '', sshHasKeyPassphrase: false, sshClearKeyPassphrase: false,
  group: '', color: 'local', readOnly: false,
  connectTimeoutSec: 5, queryTimeoutSec: 30, replicaProfileIds: [],
  favourite: false, lastTestAt: '', lastTestOk: false, lastTestError: '',
  createdAt: '', updatedAt: '', lastUsedAt: '',
});

/** Server drivers (host/port form). SQLite is a file. */
const isRemote = (driver: string): boolean => driver !== 'sqlite';
/** SQL-session drivers that support SSH tunnels. */
const isSqlServer = (driver: string): boolean =>
  driver === 'mysql' || driver === 'postgres' || driver === 'sqlserver' || driver === 'oracle';
/** Redis/MongoDB have no SQL session — they open in Explore. */
const isNoSQL = (driver: string): boolean => driver === 'redis' || driver === 'mongodb';
const defaultPort = (driver: string): number =>
  driver === 'mysql' ? 3306
    : driver === 'postgres' ? 5432
      : driver === 'sqlserver' ? 1433
        : driver === 'oracle' ? 1521
        : driver === 'redis' ? 6379
          : driver === 'mongodb' ? 27017 : 0;

function driverLabel(driver: string): string {
  if (driver === 'mysql') return 'MySQL';
  if (driver === 'postgres') return 'PostgreSQL';
  if (driver === 'sqlserver') return 'SQL Server';
  if (driver === 'oracle') return 'Oracle';
  if (driver === 'redis') return 'Redis';
  if (driver === 'mongodb') return 'MongoDB';
  return 'SQLite';
}

function driverShort(driver: string): string {
  if (driver === 'mysql') return 'MySQL';
  if (driver === 'postgres') return 'PG';
  if (driver === 'sqlserver') return 'MSSQL';
  if (driver === 'oracle') return 'Oracle';
  if (driver === 'redis') return 'Redis';
  if (driver === 'mongodb') return 'Mongo';
  return 'SQLite';
}


/** Fill v1.5 SSH defaults for profiles saved by older backends. */
function normalizeProfile(p: Profile): Profile {
  return {
    ...emptyProfile(), ...p,
    replicaProfileIds: p.replicaProfileIds ?? [],
    sshPort: p.sshPort || 22,
    sshHostKeyPolicy: p.sshHostKeyPolicy || 'strict',
  };
}

function profileSummary(p: Profile): string {
  if (!isRemote(p.driver)) return p.path;
  const via = p.sshEnabled && p.sshHost ? ` via SSH ${p.sshUser ? `${p.sshUser}@` : ''}${p.sshHost}:${p.sshPort || 22}` : '';
  const auth = p.username ? `${p.username}@` : '';
  const schema = (p.driver === 'postgres' && p.schema && p.schema !== 'public')
    || (p.driver === 'sqlserver' && p.schema && p.schema !== 'dbo')
    || (p.driver === 'oracle' && p.schema)
    ? ` · schema ${p.schema}` : '';
  const db = p.driver === 'redis' ? ` · DB ${p.database || '0'}` : `/${p.database}`;
  return `${auth}${p.host}:${p.port || defaultPort(p.driver)}${db}${schema}${via}`;
}

function ColorPill({ profile }: { profile: Profile }) {
  const cls = profile.color === 'prod' ? 'pill prod' : profile.color === 'staging' ? 'pill stage' : 'pill local';
  const label = profile.color === 'prod' ? 'PROD' : profile.color === 'staging' ? 'STAGING' : 'LOCAL';
  return <span className={cls}>{label}{profile.readOnly ? ' · RO' : ''}</span>;
}

function SshPill({ profile }: { profile: Profile }) {
  if (!profile.sshEnabled) return null;
  return <span className="pill ssh" title={`SSH tunnel via ${profile.sshHost}`}>SSH</span>;
}

function DriverPill({ driver }: { driver: string }) {
  return <span className="pill driver">{driverShort(driver)}</span>;
}

function fileBaseName(path: string): string {
  const file = path.split(/[\\/]/).pop() ?? path;
  return file.replace(/\.(db|sqlite|sqlite3)$/i, '');
}

function CellView({ cell, isFK }: { cell: Cell; isFK: boolean }) {
  if (cell.kind === 'null') return <span className="null">NULL</span>;
  if (cell.kind === 'bytes') {
    return <span className="blob" title={`${cell.size ?? 0} bytes`}>{cell.preview}… ({cell.size} B)</span>;
  }
  const text = cell.preview ?? cell.value;
  if (isFK) return <span className="fk" title="Foreign key">{text} <Icon name="arrow-up-right" size={11} /></span>;
  if (cell.kind === 'json') return <span className="json-cell" title={cell.value}>{text}</span>;
  if (cell.kind === 'bool') return <span className="badge bool-badge">{text}</span>;
  return <span title={cell.preview ? cell.value : undefined}>{text}</span>;
}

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
  const [appVersion, setAppVersion] = useState('0.11.0');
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

  // --- Connection form ---

  const setDriver = (driver: string) => {
    setForm((f) => ({
      ...f,
      driver,
      port: isRemote(driver) ? defaultPort(driver) : f.port,
      tlsMode: isRemote(driver) && !f.tlsMode ? 'preferred' : f.tlsMode,
      schema: driver === 'postgres' ? (f.schema && f.schema !== 'dbo' ? f.schema : 'public')
        : driver === 'sqlserver' ? (f.schema && f.schema !== 'public' ? f.schema : 'dbo')
          : driver === 'oracle' ? (f.schema === 'public' || f.schema === 'dbo' ? '' : f.schema)
            : f.schema,
      database: driver === 'redis' && !/^\d+$/.test(f.database) ? '0' : f.database,
      sshEnabled: isSqlServer(driver) ? f.sshEnabled : false,
    }));
  };

  const setColor = (color: string) => {
    setForm((f) => ({ ...f, color, readOnly: color === 'prod' ? true : f.readOnly }));
  };

  const resetForm = () => {
    setForm(emptyProfile());
    setUrlInput('');
    setUrlNote('');
  };

  const editProfile = (p: Profile) => {
    setForm({
      ...normalizeProfile(p),
      password: '',
      draftToken: '',
      sshPassword: '',
      sshKeyPassphrase: '',
      sshClearKeyPassphrase: false,
      tlsMode: isRemote(p.driver) && !p.tlsMode ? 'preferred' : p.tlsMode,
      schema: p.driver === 'postgres' && !p.schema ? 'public' : p.driver === 'sqlserver' && !p.schema ? 'dbo' : p.schema,
    });
    setUrlInput('');
    setUrlNote('');
    changeTab('conn');
  };

  const browseSQLite = async () => {
    setError('');
    try {
      const path = await api.PickSQLiteFile();
      if (!path) return; // user cancelled
      setForm((f) => ({ ...f, path, name: f.name || fileBaseName(path) }));
    } catch (e) {
      setError(errorMessage(e));
    }
  };

  const fillFromURL = async () => {
    if (!urlInput.trim()) return;
    setBusy(true);
    setError('');
    try {
      const draft = await api.ParseConnectionURL(urlInput.trim());
      const d = draft.profile;
      setForm((f) => ({
        ...f,
        ...d,
        id: f.id,
        name: d.name || f.name,
        group: d.group || f.group,
        // Keep the existing saved password when editing and the URL had
        // none; a URL password arrives via draftToken, never in the form.
        // A pasted URL says nothing about SSH: keep the form's tunnel setup.
        sshEnabled: f.sshEnabled, sshHost: f.sshHost, sshPort: f.sshPort,
        sshUser: f.sshUser, sshKeyPath: f.sshKeyPath,
        sshHostKeyPolicy: f.sshHostKeyPolicy, sshPassword: f.sshPassword,
        sshHasPassword: f.sshHasPassword,
        sshKeyPassphrase: f.sshKeyPassphrase, sshHasKeyPassphrase: f.sshHasKeyPassphrase,
        sshClearKeyPassphrase: f.sshClearKeyPassphrase,
        hasPassword: f.id !== 0 && !draft.passwordSet ? f.hasPassword : d.hasPassword,
        secretRef: f.id !== 0 && !draft.passwordSet ? f.secretRef : d.secretRef,
        createdAt: f.id !== 0 ? f.createdAt : d.createdAt,
        lastUsedAt: f.id !== 0 ? f.lastUsedAt : d.lastUsedAt,
        password: '',
        draftToken: draft.draftToken,
        port: d.port || defaultPort(d.driver),
        tlsMode: isRemote(d.driver) && !d.tlsMode ? 'preferred' : d.tlsMode,
        schema: d.driver === 'postgres' && !d.schema ? 'public' : d.driver === 'sqlserver' && !d.schema ? 'dbo' : d.schema,
        readOnly: d.color === 'prod' ? true : d.readOnly,
      }));
      setUrlNote(
        draft.passwordSet
          ? 'The password from this URL will be stored in the OS keyring when you save.'
          : 'No password in this URL — enter one below if needed.',
      );
      setUrlInput(''); // the pasted URL contains the password; don't keep it
    } catch (e) {
      setError(`Could not parse the connection URL: ${errorMessage(e)}`);
    } finally {
      setBusy(false);
    }
  };

  const sshProblems = (): string[] => {
    if (!form.sshEnabled || !isSqlServer(form.driver)) return [];
    const out: string[] = [];
    if (!form.sshHost.trim()) out.push('SSH host is required');
    if (!form.sshUser.trim()) out.push('SSH user is required');
    if (!(form.sshPort >= 1 && form.sshPort <= 65535)) out.push('SSH port must be 1–65535');
    if (sshKeyInfo?.encrypted && !form.sshHasKeyPassphrase && !(form.sshKeyPassphrase ?? '').trim()) {
      out.push('SSH key is passphrase-protected — enter its passphrase');
    }
    return out;
  };

  const formProblems = (): string[] => {
    const out: string[] = [];
    if (!form.name.trim()) out.push('Name is required');
    if (form.driver === 'sqlite' && !form.path.trim()) out.push('SQLite file path is required');
    if (form.driver !== 'sqlite' && !form.host.trim()) out.push('Host is required');
    return [...out, ...sshProblems()];
  };

  /** Delete the stored SSH key passphrase (saved profiles) or just the
   * typed one (unsaved). The stored value is never shown. */
  const clearSshKeyPassphrase = async () => {
    if (form.id && form.sshHasKeyPassphrase) {
      setBusy(true); setError('');
      try {
        const saved = await api.ClearSSHKeyPassphrase(form.id);
        setForm((f) => ({
          ...f, sshHasKeyPassphrase: saved.sshHasKeyPassphrase,
          sshKeyPassphrase: '', sshClearKeyPassphrase: false,
        }));
        setNotice('Stored SSH key passphrase cleared');
        await refreshProfiles();
      } catch (e) {
        setError(errorMessage(e));
      } finally {
        setBusy(false);
      }
    } else {
      setForm((f) => ({ ...f, sshKeyPassphrase: '', sshClearKeyPassphrase: true }));
    }
  };

  const testConnection = async () => {
    setFormTouched(true);
    const problems = formProblems();
    if (problems.length > 0) { setError(problems.join(' · ')); return; }
    setBusy(true);
    setError('');
    setNotice('');
    try {
      const r = await api.TestConnection(form);
      const summary = r.serverVersion
        ? `${driverLabel(form.driver)} ${r.serverVersion} · ${r.durationMs} ms`
        : r.message;
      setNotice(`${summary}${r.readOnly ? ' · read-only' : ''}`);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  const saveProfile = async () => {
    setFormTouched(true);
    const problems = formProblems();
    if (problems.length > 0) { setError(problems.join(' · ')); return; }
    setBusy(true);
    setError('');
    try {
      const saved = await api.SaveProfile({
        ...form,
        readOnly: form.color === 'prod' ? true : form.readOnly,
      });
      setForm({ ...normalizeProfile(saved), password: '', draftToken: '', sshPassword: '', sshKeyPassphrase: '', sshClearKeyPassphrase: false });
      setUrlInput('');
      setUrlNote('');
      setNotice(`Saved profile: ${saved.name}`);
      await refreshProfiles();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  const deleteProfile = async (p: Profile) => {
    try {
      await api.DeleteProfile(p.id);
      if (form.id === p.id) resetForm();
      if (highlightId === p.id) setHighlightId(null);
      await refreshProfiles();
    } catch (e) {
      setError(errorMessage(e));
    }
  };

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

  return (
    <div className="win">
      <a className="skip-link" href="#main-content"
        onClick={(e) => { e.preventDefault(); document.getElementById('main-content')?.focus(); }}>
        Skip to content
      </a>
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
        <h1 className="t">Database Engineering Studio</h1>
        <MenuBar menus={studioMenus} />
        {session && (
          <button type="button" className="title-session conn-switcher" onClick={() => changeTab('connections')}
            title={`${profileSummary(profiles.find((x) => x.id === session.profileId) ?? form)} — switch connection`}>
            <span className="status-dot on" aria-hidden="true" />
            {session.profileName}
            <span className="title-session-driver">{driverLabel(session.driver)}</span>
            {readOnly && <span className="pill prod"><Icon name="lock" size={11} /> READ-ONLY</span>}
            {session.replicaName && (
              <span className="pill replica" title="Reads (grid, SELECT, search, export, EXPLAIN) route to this replica; writes stay on the primary">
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
        <button className="icon-btn" onClick={() => openExplore('search')} title="Search every table (Ctrl+Shift+F)" aria-label="Global search (Ctrl+Shift+F)" data-topbar="compass"><Icon name="compass" size={16} /></button>
        <button className="icon-btn" onClick={() => saveSettings({ ...settingsRef.current, theme: dark ? 'light' : 'dark' })}
          title={dark ? 'Switch to Studio Light' : 'Switch to Studio Dark'}
          aria-label={dark ? 'Switch to Studio Light theme' : 'Switch to Studio Dark theme'}>
          <Icon name={dark ? 'sun' : 'moon'} size={16} />
        </button>
        <button className="icon-btn" onClick={() => { setBottomTab('messages'); setBottomOpen(true); }}
          title={`Notifications${messages.length ? ` (${messages.length} message${messages.length === 1 ? '' : 's'})` : ''}`}
          aria-label="Notifications — open messages panel"><Icon name="bell" size={16} /></button>
        <button className="icon-btn" onClick={() => setInspectorOpen((v) => !v)}
          title={inspectorOpen ? 'Hide inspector' : 'Show inspector'}
          aria-label={inspectorOpen ? 'Hide inspector' : 'Show inspector'} aria-pressed={inspectorOpen} data-topbar="inspector">
          <Icon name="panel-right" size={16} />
        </button>
        <button className="icon-btn" onClick={() => setShowSettings(true)} title="Settings" aria-label="Open settings"><Icon name="gear" size={16} /></button>
      </div>

      </header>

      <div className="shell">
      <StudioSidebar tab={tab} exploreSection={exploreSection} collapsed={navCollapsed}
        onNavigate={navigateStudio} onSettings={() => setShowSettings(true)} />

      <div className={(['home', 'tools', 'connections', 'projects', 'migration', 'dataeng', 'testing', 'backup', 'activity'] as Tab[]).includes(tab) ? 'body no-side' : 'body'}>
        {!sideCollapsed && <div className="side-backdrop" aria-hidden="true" onClick={() => setSideCollapsed(true)} />}
        <aside className={sideCollapsed ? 'side collapsed' : 'side'} aria-hidden={sideCollapsed}>
          <h2>CONNECTIONS</h2>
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

        <div className="ws-col">
        <WorkspaceTabs tabs={openTabs} active={tab} sessionName={session?.profileName ?? ''}
          readOnly={readOnly} dirty={{ grid: pendingCount > 0, conn: formTouched }}
          onSelect={changeTab} onClose={closeWorkspaceTab} onReorder={reorderWorkspaceTab} />
        <main className="main" id="main-content" tabIndex={-1} aria-label="Main content">
          {updateInfo && (
            <Suspense fallback={null}><UpdateBanner info={updateInfo} onDismiss={() => setUpdateInfo(null)} /></Suspense>
          )}
          {connLost && session && (
            <div className="reconnect-banner" role="alert">
              <span>
                <Icon name="warn" size={16} className="warn" /> <b>Connection lost — {session.profileName}.</b>{' '}
                {connLost.retrying
                  ? 'Reconnecting…'
                  : connLost.attempt < MAX_AUTO_RECONNECTS
                    ? `Auto-reconnect attempt ${connLost.attempt + 1} of ${MAX_AUTO_RECONNECTS} in ${reconnectBackoffMs(connLost.attempt) / 1000}s. Reads will refresh; writes are never replayed.`
                    : 'Automatic reconnect gave up — check the server/network, then reconnect manually. Writes are never replayed.'}
              </span>
              <span className="sp" />
              <button className="btn primary" disabled={connLost.retrying} onClick={manualReconnect}>
                {connLost.retrying ? 'Reconnecting…' : 'Reconnect now'}
              </button>
              <button className="btn" aria-label="Dismiss connection-lost banner"
                onClick={() => { window.clearTimeout(reconnectTimer.current); setConnLost(null); }}>
                Dismiss
              </button>
            </div>
          )}
          {readOnly && (
            <div className="banner">
              <Icon name="lock" size={15} /> <b>Read-only — {session?.profileName}</b> · Editing and deleting are disabled on this connection (locked at the database session level).
            </div>
          )}
          {session?.routingNote && (
            <div className="banner" role="status">
              <Icon name="warn" size={15} className="warn" /> {session.routingNote}
            </div>
          )}
          {(error || notice) && (
            <div className="toasts" aria-live="polite">
              {error && (
                <div className="toast error" role="alert">
                  <span>{error}</span>
                  <button aria-label="Dismiss error" onClick={() => setError('')}><Icon name="x" size={14} /></button>
                </div>
              )}
              {notice && (
                <div className="toast notice" role="status">
                  <Icon name="check" size={15} className="ok" /><span>{notice}</span>
                  <button aria-label="Dismiss notice" onClick={() => setNotice('')}><Icon name="x" size={14} /></button>
                </div>
              )}
            </div>
          )}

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
                      return <p className="hint">No connection matches the current filter.</p>;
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
                                <button className="btn primary" disabled={busy} onClick={() => void connect(prof)}>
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
                                <button className="btn" disabled={busy} onClick={() => void testConnectionCard(prof)}>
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

          {tab === 'projects' && (
            <HubScreen title="Projects"
              phaseNote="Placeholder for Phase 12 (Projects): git-friendly project folders with schema, migrations, seeds, queries, diagrams, pipelines and tests. Nothing here is faked — the tools below work today."
              tools={[
                { icon: 'git', label: 'Git sync (saved queries)', desc: 'Sync saved queries with a Git repository today.', action: () => openExplore('git') },
                { icon: 'folder', label: 'Open project folder', desc: 'Project folders arrive in Phase 12.', disabled: true, reason: 'Phase 12' },
                { icon: 'compare', label: 'Schema snapshots', desc: 'Versioned schema snapshots — the seed of project schema history.', action: () => { setCompareOpened(true); changeTab('compare'); } },
                { icon: 'code', label: 'Saved queries', desc: 'Bookmarks, tags and templates in SQL Studio.', action: () => changeTab('sql') },
              ]} />
          )}

          {migrationOpened && (
            <div style={{ display: tab === 'migration' ? 'block' : 'none' }}>
              <Suspense fallback={<p className="hint" role="status">Loading Migration Studio…</p>}>
                <MigrationStudioView profiles={profiles} session={session} onError={setError} />
              </Suspense>
            </div>
          )}

          {tab === 'dataeng' && (
            <HubScreen title="Data Engineering"
              phaseNote="Pipeline definitions (save/run/retry/history) are Phase 9. The building blocks below work today: diff/sync, anonymize, cross-database joins, file query and scheduled export."
              tools={[
                { icon: 'compare', label: 'Data diff & sync', desc: 'Compare tables or query results, sync with preview.', action: () => changeTab('power') },
                { icon: 'mask', label: 'Anonymize copy', desc: 'Mask names, emails and phones into a safe copy.', action: () => changeTab('power') },
                { icon: 'layers', label: 'Cross-database', desc: 'Join data across two connections or files.', action: () => openExplore('crossdb') },
                { icon: 'package', label: 'Data files', desc: 'Parquet, CSV and JSON queried like tables.', action: () => openExplore('files') },
                { icon: 'calendar-clock', label: 'Scheduled export', desc: 'Hourly, daily or weekly exports while the app is open.', action: () => changeTab('power') },
                { icon: 'shuffle', label: 'Pipelines', desc: 'Saved source → transform → target pipelines arrive in Phase 9.', disabled: true, reason: 'Phase 9' },
              ]} />
          )}

          {tab === 'testing' && (
            <HubScreen title="Testing"
              phaseNote="Data-quality checks and seeded fake data work today. Test suites with SQL assertions and reports are Phase 10; tests will run read-only by default."
              tools={[
                { icon: 'check', label: 'Data quality checks', desc: 'Duplicates, orphan keys, NULLs, bad emails and phones.', action: () => openExplore('quality') },
                { icon: 'dice', label: 'Seed / fake data', desc: 'Seeded, FK-aware rows for the current table.', disabled: !detail || !session, reason: 'open a table first', action: () => setShowFake(true) },
                { icon: 'flask', label: 'Test suites & assertions', desc: 'Suites, custom SQL assertions and reports arrive in Phase 10.', disabled: true, reason: 'Phase 10' },
                { icon: 'shield', label: 'Users & grants', desc: 'Verify who can do what on this server.', action: () => openExplore('users') },
              ]} />
          )}

          {tab === 'backup' && (
            <HubScreen title="Backup & Restore"
              phaseNote="Backup and restore (preview + typed confirm) work today. The backup catalogue, verification/restore-test, encryption and retention policies are Phase 11 — a backup is never labelled verified without an integrity check."
              tools={[
                { icon: 'save', label: 'Backup database…', desc: 'SQL dump / SQLite copy of the connected database.', disabled: !session, reason: 'connect first', action: () => setShowBackup(true) },
                { icon: 'undo', label: 'Restore from backup…', desc: 'Preview first; typed confirm for destructive restores.', disabled: !session, reason: 'connect first', action: () => setShowRestore(true) },
                { icon: 'calendar-clock', label: 'Scheduled export', desc: 'Recurring exports while the app is open (no daemon claim).', action: () => changeTab('power') },
                { icon: 'archive', label: 'Backup catalogue & verify', desc: 'History, checksum verification and restore tests arrive in Phase 11.', disabled: true, reason: 'Phase 11' },
              ]} />
          )}

          {tab === 'activity' && (
            <section className="tools-view" aria-label="Activity History">
              <div className="home-head">
                <div>
                  <h2>Activity History</h2>
                  <p className="hint">Unified timeline over the existing query-history and audit stores. Filters, export and migration/backup events join in later phases.</p>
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

          {tab === 'grid' && (
            <section>
              {!detail || !page ? (
                busy ? (
                  <div className="skeleton-wrap" role="status" aria-label="Loading">
                    <div className="skeleton skeleton-title" />
                    <div className="skeleton skeleton-toolbar" />
                    {Array.from({ length: 8 }).map((_, i) => (
                      <div key={i} className="skeleton skeleton-row" style={{ width: `${92 - (i % 4) * 9}%` }} />
                    ))}
                    <p className="hint">Loading…</p>
                  </div>
                ) : (
                  <div className="empty-state">
                    <div className="empty-icon" aria-hidden="true">
                      <svg width="40" height="40" viewBox="0 0 24 24" fill="none">
                        <ellipse cx="12" cy="5.5" rx="7.5" ry="3" stroke="currentColor" strokeWidth="1.5" />
                        <path d="M4.5 5.5v13c0 1.7 3.4 3 7.5 3s7.5-1.3 7.5-3v-13" stroke="currentColor" strokeWidth="1.5" />
                        <path d="M4.5 12c0 1.7 3.4 3 7.5 3s7.5-1.3 7.5-3" stroke="currentColor" strokeWidth="1.5" />
                      </svg>
                    </div>
                    <h2>{session ? 'Pick a table to browse' : 'No database connected'}</h2>
                    <p>
                      {session
                        ? 'Choose a table from the sidebar, or press Ctrl+K to search tables and columns.'
                        : 'Connect to SQLite, MySQL, PostgreSQL, SQL Server or Oracle — or open Redis, MongoDB and data files in Explore. You can also drop a .db file onto this window.'}
                    </p>
                    {session && (
                      <div className="empty-actions">
                        <button className="btn primary" disabled={readOnly}
                          title={readOnly ? 'Read-only connection' : 'Create a table'}
                          onClick={() => setShowDesigner(true)}><Icon name="plus" size={14} /> New table</button>
                        <button className="btn" onClick={() => setShowImport(true)}>Import data</button>
                        <button className="btn" onClick={() => setShowRestore(true)}>Restore backup</button>
                      </div>
                    )}
                    {!session && (
                      <div className="empty-actions">
                        <button className="btn primary" onClick={() => changeTab('conn')}>New connection</button>
                        <button className="btn" onClick={() => openExplore('files')}>Open data file</button>
                        <button className="btn" onClick={() => openExplore('redis')}>Redis / MongoDB</button>
                        <button className="btn" onClick={() => setShowPalette(true)}>Search (Ctrl+K)</button>
                      </div>
                    )}
                  </div>
                )
              ) : (
                <>
                  <div className="toolbar">
                    {navStack.length > 0 && (
                      <button className="btn" onClick={goBack} title={`Back to ${navStack[navStack.length - 1].table}`}>
                        <Icon name="chevron-left" size={14} /> Back
                      </button>
                    )}
                    <span className="name">{detail.table.name}</span>
                    {detail.editable && !readOnly ? (
                      <span className="badge" title="Double-click a cell to edit; changes stay pending until you Apply">
                        editable · key: {detail.keyColumns.join(', ')}
                      </span>
                    ) : !detail.editable ? (
                      <span className="badge notedit" title={detail.editReason}>
                        <Icon name="lock" size={13} /> {detail.editReason ?? 'not editable'}
                      </span>
                    ) : null}
                    <span className="meta">
                      {session ? `${driverLabel(session.driver)} ${session.serverVersion} · ` : ''}
                      page {page.page} · {page.rows.length} rows
                      {sorts.length > 0 && <> · sort: {sorts.map((s) => `${s.column} ${s.desc ? 'desc' : 'asc'}`).join(', ')}</>}
                      {detail.indexes.length > 0 && ` · ${detail.indexes.length} indexes`}
                      {page.routedTo && page.routedTo !== 'primary' && (
                        <span className="pill replica" title={page.routingNote ?? 'This page was read from the replica'}>
                          {page.routedTo.replace('replica:', 'replica · ')}
                        </span>
                      )}
                      {page.routingNote && <span title={page.routingNote}> · replica fallback</span>}
                    </span>
                    <input
                      className="search" placeholder="Quick search…" aria-label="Quick search in table"
                      value={search} onChange={(e) => onSearch(e.target.value)}
                    />
                    <button
                      className={showFilters ? 'btn primary' : 'btn'}
                      onClick={() => setShowFilters((v) => !v)}
                    >
                      <Icon name="sliders" size={15} /> Filters{filters.length > 0 ? ` (${filters.length})` : ''}
                    </button>
                    <button
                      className="btn danger"
                      disabled={applyBusy || !canEdit || selectedCount === 0}
                      title={!canEdit ? editBlockReason : selectedCount === 0 ? 'Select rows with the checkboxes to delete them' : 'Delete selected rows'}
                      onClick={requestDelete}
                      >
                      <Icon name="trash" size={15} /> Delete selected ({selectedCount})
                    </button>
                    <button
                      className="btn"
                      disabled={applyBusy || !canEdit || selectedCount === 0}
                      title={!canEdit ? editBlockReason : selectedCount === 0 ? 'Select rows with the checkboxes to bulk-edit them' : 'Set one column on every selected row (staged as pending changes)'}
                      onClick={() => setShowBulkEdit(true)}
                    >
                      <Icon name="edit" size={15} /> Bulk edit ({selectedCount})
                    </button>
                    <button
                      className="btn" disabled={!canEdit}
                      title={canEdit ? 'Insert a new row' : editBlockReason}
                      onClick={() => setInsertState({ initial: null, duplicate: false })}
                    >
                      <Icon name="plus" size={14} /> Row
                    </button>
                    <button className="btn primary" onClick={() => { const ctx = gridExportCtx(); if (ctx) setExportCtx(ctx); }}
                      title="Export this table (CSV / Excel / JSON / SQL / Parquet)" aria-label="Export table">
                      <Icon name="download" size={15} /> Export
                    </button>
                    <details className="more-menu" onKeyDown={(e) => {
                        const menu = e.currentTarget;
                        const items = [...menu.querySelectorAll<HTMLElement>('[role="menuitem"]:not(:disabled)')];
                        const idx = items.indexOf(document.activeElement as HTMLElement);
                        if (e.key === 'Escape') {
                          e.preventDefault(); e.stopPropagation();
                          menu.open = false;
                          menu.querySelector<HTMLElement>('summary')?.focus();
                        } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
                          e.preventDefault();
                          if (!menu.open) { menu.open = true; items[0]?.focus(); }
                          else items[(idx + (e.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length]?.focus();
                        } else if (e.key === 'Home' && menu.open) { e.preventDefault(); items[0]?.focus(); }
                        else if (e.key === 'End' && menu.open) { e.preventDefault(); items[items.length - 1]?.focus(); }
                      }}>
                      <summary className="btn" title="More table tools" aria-label="More table tools" aria-haspopup="menu">More <Icon name="chevron-down" size={13} /></summary>
                      <div className="more-items" role="menu">
                        <button role="menuitem" title="Generate Laravel / Go / TypeScript code for this table"
                          onClick={(e) => { (e.currentTarget.closest('details') as HTMLDetailsElement).open = false; setCodegenTable(detail.table.name); }}>
                          <Icon name="code" size={15} /> Generate code</button>
                        <button role="menuitem" title="Index advisor: existing indexes, usage, duplicates, suggestions"
                          onClick={(e) => { (e.currentTarget.closest('details') as HTMLDetailsElement).open = false; setShowAdvisor(true); }}>
                          <Icon name="zap" size={15} /> Index advisor</button>
                        <button role="menuitem" title="Table designer: create/alter tables, columns, indexes, foreign keys"
                          onClick={(e) => { (e.currentTarget.closest('details') as HTMLDetailsElement).open = false; setShowDesigner(true); }}>
                          <Icon name="tools" size={15} /> Table designer</button>
                        <button role="menuitem" disabled={readOnly}
                          title={readOnly ? 'Read-only connection — import disabled' : 'Import CSV, Excel, JSON or Parquet into a table'}
                          onClick={(e) => { (e.currentTarget.closest('details') as HTMLDetailsElement).open = false; setShowImport(true); }}>
                          <Icon name="upload" size={15} /> Import data</button>
                        <button role="menuitem" disabled={readOnly || detail.table.type === 'view'}
                          title={readOnly
                            ? 'Read-only connection — fake-data generation is disabled'
                            : detail.table.type === 'view'
                              ? 'Views cannot receive generated rows'
                              : 'Generate fake rows for this table'}
                          onClick={(e) => { (e.currentTarget.closest('details') as HTMLDetailsElement).open = false; setShowFake(true); }}>
                          <Icon name="dice" size={15} /> Generate fake data</button>
                        <button role="menuitem" title="Backup / dump this database"
                          onClick={(e) => { (e.currentTarget.closest('details') as HTMLDetailsElement).open = false; setShowBackup(true); }}>
                          <Icon name="save" size={15} /> Backup database</button>
                        <button role="menuitem" title="Restore from a backup dump (preview + typed confirm)"
                          onClick={(e) => { (e.currentTarget.closest('details') as HTMLDetailsElement).open = false; setShowRestore(true); }}>
                          <Icon name="undo" size={15} /> Restore backup</button>
                        <button role="menuitem" title="Data quality checks for this table"
                          onClick={(e) => { (e.currentTarget.closest('details') as HTMLDetailsElement).open = false; openExplore('quality'); }}>
                          <Icon name="check" size={15} /> Data quality</button>
                      </div>
                    </details>
                  </div>

                  {filters.length > 0 && (
                    <div className="chips">
                      {filters.map((f, i) => (
                        <span className="chip" key={i}>
                          {filterLabel(f)}
                          <button
                            title="Remove filter" aria-label={`Remove filter ${filterLabel(f)}`}
                            onClick={() => applyFilters(filters.filter((_, j) => j !== i))}
                          >
                            <Icon name="x" size={12} />
                          </button>
                        </span>
                      ))}
                      <button className="btn small" onClick={() => applyFilters([])}>Clear all</button>
                    </div>
                  )}

                  {showFilters && (
                    <FilterBuilder
                      columns={detail.columns}
                      applied={filters}
                      onApply={applyFilters}
                      onClose={() => setShowFilters(false)}
                    />
                  )}

                  <div className="gridwrap">
                    <table aria-label={`${detail.table.name} data grid. Arrow keys move between cells, Enter edits.`}>
                      <caption className="sr-only">{detail.table.name} — page {page.page}, {page.rows.length} rows</caption>
                      <thead>
                        <tr>
                          {canEdit && (
                            <th className="check-col" title="Select all rows on this page">
                              <input
                                type="checkbox" aria-label="Select all rows on this page"
                                checked={page.rows.length > 0 && page.rows.every(
                                  (row) => selected[keySig(keyOf(detail, row))],
                                )}
                                onChange={(e) => {
                                  if (!e.target.checked) {
                                    setSelected({});
                                    return;
                                  }
                                  const next: Record<string, KeyValue[]> = {};
                                  for (const row of page.rows) {
                                    const key = keyOf(detail, row);
                                    next[keySig(key)] = key;
                                  }
                                  setSelected(next);
                                }}
                              />
                            </th>
                          )}
                          <th className="row-actions" title="Row actions"><span className="sr-only">Row actions</span></th>
                          {orderedColumns.map(({ c }, displayIndex) => {
                            const sortIndex = sorts.findIndex((s) => s.column === c.name);
                            const sortSpec = sortIndex >= 0 ? sorts[sortIndex] : undefined;
                            return (
                            <th key={c.name} scope="col"
                              draggable
                              onDragStart={() => { dragColumnRef.current = c.name; }}
                              onDragOver={(e) => e.preventDefault()}
                              onDrop={(e) => { e.preventDefault(); reorderColumn(dragColumnRef.current, c.name); }}
                              style={columnWidths[c.name] ? { width: columnWidths[c.name], minWidth: columnWidths[c.name] } : undefined}
                              aria-sort={sortSpec ? (sortSpec.desc ? 'descending' : 'ascending') : undefined}
                              className={[displayIndex === 0 ? 'col-first' : '', (settings.pinnedColumns?.[`${session?.profileId}:${detail.table.name}`] ?? []).includes(c.name) ? 'col-pinned' : ''].join(' ')}
                              title={`${c.type}${c.notNull ? ' NOT NULL' : ''} — click to sort, Shift+click to add a sort key, drag header to reorder`}>
                              <button type="button" className="th-sort" onClick={(e) => onSort(c.name, e.shiftKey)}
                                aria-label={`Sort by ${c.name}${sortSpec ? `, currently ${sortSpec.desc ? 'descending' : 'ascending'}${sorts.length > 1 ? `, sort key ${sortIndex + 1} of ${sorts.length}` : ''}` : ''}. Shift-click adds a sort key.`}>
                                {c.name}{c.pk ? <> <Icon name="key" size={12} /></> : ''}{fkColumns.has(c.name) ? <> <Icon name="arrow-up-right" size={11} /></> : ''}
                                {sortSpec ? (sortSpec.desc ? <> <Icon name="chevron-down" size={12} /></> : <> <Icon name="chevron-up" size={12} /></>) : ''}
                                {sortSpec && sorts.length > 1 ? <span className="badge sort-key-badge">{sortIndex + 1}</span> : ''}
                              </button>
                              <button
                                className="col-info" title={`Column stats for ${c.name}`} aria-label={`Column stats for ${c.name}`}
                                onClick={(e) => { e.stopPropagation(); setStatsColumn(c.name); }}
                              ><Icon name="info" size={14} /></button>
                              <button
                                className="col-info" aria-label={`Pin column ${c.name}`}
                                title={(settings.pinnedColumns?.[`${session?.profileId}:${detail.table.name}`] ?? []).includes(c.name) ? 'Unpin column' : 'Pin (freeze) column left'}
                                onClick={(e) => {
                                  e.stopPropagation();
                                  const key = `${session?.profileId}:${detail.table.name}`;
                                  const cur = settings.pinnedColumns?.[key] ?? [];
                                  const next = cur.includes(c.name) ? cur.filter((x) => x !== c.name) : [...cur, c.name];
                                  saveSettings({ ...settings, pinnedColumns: { ...settings.pinnedColumns, [key]: next } });
                                }}
                              >{(settings.pinnedColumns?.[`${session?.profileId}:${detail.table.name}`] ?? []).includes(c.name) ? <Icon name="pin" size={14} /> : <Icon name="map-pin" size={14} />}</button>
                              <span
                                className="col-resize" role="separator" aria-orientation="vertical"
                                aria-label={`Resize column ${c.name}`}
                                title="Drag to resize column"
                                onPointerDown={(e) => startColumnResize(e, c.name)}
                              />
                            </th>
                            );
                          })}
                        </tr>
                      </thead>
                      <tbody
                        onKeyDown={(e) => {
                          const td = (e.target as HTMLElement).closest<HTMLElement>('td[data-cell]');
                          if (!td || editingId) return;
                          const [r, c] = (td.dataset.cell ?? '0,0').split(',').map(Number);
                          const move = (nr: number, nc: number) => {
                            const cr = Math.max(0, Math.min(page.rows.length - 1, nr));
                            const cc = Math.max(0, Math.min(page.columns.length - 1, nc));
                            setFocusCell({ r: cr, c: cc });
                            td.closest('tbody')?.querySelector<HTMLElement>(`td[data-cell="${cr},${cc}"]`)?.focus();
                          };
                          if (e.key === 'ArrowDown') { e.preventDefault(); move(r + 1, c); }
                          else if (e.key === 'ArrowUp') { e.preventDefault(); move(r - 1, c); }
                          else if (e.key === 'ArrowRight') { e.preventDefault(); move(r, c + 1); }
                          else if (e.key === 'ArrowLeft') { e.preventDefault(); move(r, c - 1); }
                          else if (e.key === 'Home') { e.preventDefault(); move(r, 0); }
                          else if (e.key === 'End') { e.preventDefault(); move(r, page.columns.length - 1); }
                          else if (e.key === 'PageDown') { e.preventDefault(); move(r + 10, c); }
                          else if (e.key === 'PageUp') { e.preventDefault(); move(r - 10, c); }
                          else if (e.key === 'Enter') {
                            e.preventDefault();
                            const row = page.rows[r];
                            const colIndex = orderedColumns[c]?.ci ?? c;
                            if (row && canEdit && !page.columns[colIndex].pk) startEdit(row, row[colIndex], page.columns[colIndex]);
                            else if (row) openRowDetail(row);
                          }
                        }}
                      >
                        {page.rows.map((row, i) => {
                          const rowKey = keyOf(detail, row);
                          const sig = keySig(rowKey);
                          return (
                            <tr key={sig || i}>
                              {canEdit && (
                                <td className="check-col">
                                  <input
                                    type="checkbox"
                                    aria-label={`Select row ${i + 1}`}
                                    checked={Boolean(selected[sig])}
                                    onChange={(e) => setSelected((cur) => {
                                      const next = { ...cur };
                                      if (e.target.checked) next[sig] = rowKey;
                                      else delete next[sig];
                                      return next;
                                    })}
                                  />
                                </td>
                              )}
                              <td className="row-actions">
                                <button className="btn" title="Row detail" aria-label="Row detail" onClick={() => openRowDetail(row)}><Icon name="eye" size={15} /></button>
                                <button
                                  className="btn" disabled={!canEdit}
                                  title={canEdit ? 'Duplicate row' : editBlockReason} aria-label="Duplicate row"
                                  onClick={() => openDuplicate(row)}
                                >
                                  <Icon name="copy" size={15} />
                                </button>
                                <button
                                  className="btn" disabled={detail.keyColumns.length === 0}
                                  aria-label="Referenced by"
                                  title={detail.keyColumns.length === 0
                                    ? 'No key columns — referenced-by lookup unavailable'
                                    : 'Referenced by…'}
                                  onClick={() => openReferencedBy(row)}
                                >
                                  <Icon name="link" size={15} />
                                </button>
                                <button
                                  className="btn" disabled={detail.keyColumns.length === 0 || !session}
                                  aria-label="Bookmark row" title="Bookmark this row (Power tools, Bookmarks)"
                                  onClick={() => {
                                    if (!session) return;
                                    void api.AddBookmark({
                                      id: 0, profileId: session.profileId, table: detail.table.name,
                                      key: rowKey, label: rowKey.map((k) => `${k.column}=${k.value.value}`).join(', '),
                                      createdAt: '',
                                    }).then(() => setNotice('Row bookmarked — see Power tools, Bookmarks.'))
                                      .catch((e) => setError(errorMessage(e)));
                                  }}
                                ><Icon name="bookmark" size={14} /></button>
                              </td>
                              {orderedColumns.map(({ ci: j }, displayIndex) => {
                                const cell = row[j];
                                const col = page.columns[j];
                                const id = pendingId(detail.table.name, rowKey, col.name);
                                const pend = pending[id];
                                const display: Cell = pend
                                  ? {
                                      kind: pend.change.value.isNull ? 'null' : cell.kind === 'null' ? 'text' : cell.kind,
                                      value: pend.change.value.value,
                                    }
                                  : cell;
                                const fk = detail.foreignKeys.find((f) => f.fromColumn === col.name);
                                const cellTitle = pend
                                  ? `Pending change: ${pend.original.isNull ? 'NULL' : pend.original.value} to ${pend.change.value.isNull ? 'NULL' : pend.change.value.value} (double-click to edit again, Ctrl+Z to undo)`
                                  : !canEdit
                                    ? editBlockReason
                                    : col.pk
                                      ? 'Primary key — cannot be edited inline'
                                      : cell.kind === 'bytes'
                                        ? 'BLOB cell — cannot be edited inline'
                                        : 'Double-click to edit';
                                return (
                                  <td
                                    key={j}
                                    data-cell={`${i},${displayIndex}`}
                                    tabIndex={focusCell.r === i && focusCell.c === displayIndex ? 0 : -1}
                                    onFocus={() => setFocusCell({ r: i, c: displayIndex })}
                                    className={[
                                      displayIndex === 0 ? 'col-first' : '',
                                      (settings.pinnedColumns?.[`${session?.profileId}:${detail.table.name}`] ?? []).includes(col.name) ? 'col-pinned' : '',
                                      col.pk ? 'pk' : '',
                                      pend ? 'pending' : '',
                                      ['int', 'float', 'decimal'].includes(display.kind) ? 'cell-num' : '',
                                      canEdit && !col.pk && cell.kind !== 'bytes' ? 'editable-cell' : '',
                                    ].join(' ').trim()}
                                    title={cellTitle}
                                    onDoubleClick={() => startEdit(row, cell, col)}
                                  >
                                    {editingId === id ? (
                                      <InlineCellEditor
                                        column={col}
                                        kind={editorKind(col, cell)}
                                        initial={pend?.change.value ?? cellValueOf(cell)}
                                        onCommit={(v) => commitPending(col, rowKey, cellValueOf(cell), v)}
                                        onCancel={() => setEditingId(null)}
                                      />
                                    ) : (
                                      fk && display.kind !== 'null' && session ? (
                                        <FkPreview sessionId={session.id} fk={fk} value={display.value}>
                                          <span className="fk">
                                            <CellView cell={display} isFK={false} />
                                          </span>
                                          <button
                                            className="fk-jump"
                                            aria-label={`Open ${fk.toTable} where ${fk.toColumn} = ${display.value} (hover or focus for a parent-row preview)`}
                                            title={`Open ${fk.toTable} where ${fk.toColumn} = ${display.value}`}
                                            onClick={(e) => {
                                              e.stopPropagation();
                                              navigateTo(fk.toTable, [{
                                                column: fk.toColumn, operator: 'eq', value: display.value,
                                              }]);
                                            }}
                                          >
                                            <Icon name="arrow-up-right" size={12} />
                                          </button>
                                        </FkPreview>
                                      ) : (
                                        <span className={fk ? 'fk' : undefined}>
                                          <CellView cell={display} isFK={false} />
                                        </span>
                                      )
                                    )}
                                  </td>
                                );
                              })}
                            </tr>
                          );
                        })}
                        {page.rows.length === 0 && (
                          <tr>
                            <td colSpan={page.columns.length + (canEdit ? 2 : 1)} className="hint">
                              No rows{filters.length > 0 || search ? ' — try clearing the filter or search' : ' in this table yet'}
                            </td>
                          </tr>
                        )}
                      </tbody>
                    </table>
                  </div>

                  {pendingCount > 0 && (
                    <ChangeBar
                      count={pendingCount}
                      busy={applyBusy}
                      onDiscard={() => {
                        setPending({});
                        undoRef.current = [];
                        setEditingId(null);
                      }}
                      onApply={() => void openPreview(
                        {
                          table: detail.table.name,
                          updates: Object.values(pending).map((e) => e.change),
                          inserts: [], deletes: [],
                        },
                        'pending',
                      )}
                    />
                  )}

                  <div className="foot">
                    <button
                      className="btn" disabled={pageNum <= 1}
                      onClick={() => session && void loadPage(session, detail.table.name, pageNum - 1, pageSize, search, sortColumn, sortDesc, filters)}
                    ><Icon name="chevron-left" size={14} /> Prev</button>
                    <span>Page {pageNum}</span>
                    <button
                      className="btn" disabled={!page.hasMore}
                      onClick={() => session && void loadPage(session, detail.table.name, pageNum + 1, pageSize, search, sortColumn, sortDesc, filters)}
                    >Next <Icon name="chevron-right" size={14} /></button>
                    <select
                      className="pagesize" aria-label="Rows per page" value={pageSize}
                      onChange={(e) => {
                        const size = Number(e.target.value);
                        setPageSize(size);
                        if (session) void loadPage(session, detail.table.name, 1, size, search, sortColumn, sortDesc, filters);
                      }}
                    >
                      <option value={100}>100 / page</option>
                      <option value={500}>500 / page</option>
                      <option value={1000}>1000 / page</option>
                    </select>
                    <span className="sp" />
                    <span>{page.durationMs} ms · hasMore {page.hasMore ? 'yes' : 'no'}</span>
                  </div>
                </>
              )}
            </section>
          )}

          {/* Kept mounted (hidden) so query tabs/results survive main-tab switches */}
          <div style={{ display: tab === 'sql' ? 'block' : 'none' }}>
            <SqlWorkspace
              session={session}
              profiles={profiles}
              tables={tables}
              columnsByTable={columnsByTable}
              savedQueries={savedQueries}
              dark={dark}
              vimMode={settings.vimMode}
              onEnsureSession={ensureSession}
              onConnLost={noteConnLost}
              onSavedChanged={() => void refreshSaved()}
              onSchemaChanged={(sess) => {
                void api.ListTables(sess.id).then(setTables).catch(() => { /* DDL refresh best-effort */ });
              }}
              onExportQuery={(sqlText) => setExportCtx({
                table: '', sql: sqlText, defaultScope: 'query',
              })}
              onActivate={() => changeTab('sql')}
              onError={setError}
              onNotice={setNotice}
            />
          </div>

          {tab === 'builder' && (
            <Suspense fallback={<p className="hint" role="status">Loading query builder…</p>}>
              <QueryBuilderView session={session} tables={tables}
                currentTable={detail?.table.name ?? ''}
                onOpenSql={(sqlText) => {
                  changeTab('sql');
                  window.dispatchEvent(new CustomEvent('dbqb:new-query-tab', { detail: sqlText }));
                }}
                onSavedChanged={() => void refreshSaved()}
                onError={setError} onNotice={setNotice} />
            </Suspense>
          )}

          {tab === 'erd' && (
            <Suspense fallback={<p className="hint" role="status">Loading Schema Designer…</p>}>
              <DesignerView session={session} onOpenTable={openTableFromSidebar}
                onError={setError} onNotice={setNotice}
                onSchemaChanged={() => {
                  if (session) void api.ListTables(session.id).then(setTables).catch(() => undefined);
                }} />
            </Suspense>
          )}
          {/* Kept mounted once opened so compare sessions/results survive tab switches */}
          {compareOpened && (
            <div style={{ display: tab === 'compare' ? 'block' : 'none' }}>
              <Suspense fallback={<p className="hint" role="status">Loading compare…</p>}>
                <CompareView profiles={profiles} session={session} onError={setError} />
                <SnapshotView profiles={profiles} session={session} onError={setError} onNotice={setNotice} />
              </Suspense>
            </div>
          )}

          {tab === 'explore' && (
            <Suspense fallback={<p className="hint" role="status">Loading Explore…</p>}>
              <ExploreView
                profiles={profiles} session={session} tables={tables}
                currentTable={detail?.table.name ?? ''}
                section={exploreSection} onSection={setExploreSection}
                presetProfileId={explorePreset}
                onOpenTable={(table, term) => {
                  if (!session) return;
                  if (!guardPending()) return;
                  changeTab('grid');
                  void openTable(session, table, { search: term })
                    .catch((e) => setError(errorMessage(e)));
                }}
                onDataFile={(result) => void openDataFile(result)}
                onGoConnections={() => changeTab('conn')}
                onNotice={setNotice} onError={setError}
              />
            </Suspense>
          )}

          {tab === 'power' && (
            <Suspense fallback={<p className="hint" role="status">Loading Power tools…</p>}>
              <PowerView profiles={profiles} session={session} tables={tables}
                currentTable={detail?.table.name ?? ''} dark={dark} onError={setError}
                onOpenTable={(t) => { changeTab('grid'); openTableFromSidebar(t); }} />
            </Suspense>
          )}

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
                      <p className="hint">Save another {driverLabel(form.driver)} profile first, then link it here: reads (grid, SELECT, search, export, EXPLAIN) will run on the replica, writes always on this primary.</p>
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

      <div className="statusbar" aria-label="Status" role="status">
        <span className={session ? 'status-dot on' : 'status-dot'} aria-hidden="true" />
        <span className="status-name">{connLost ? `Disconnected — ${session?.profileName ?? ''}` : session ? session.profileName : 'Not connected'}</span>
        {session && <span className="status-sep status-p3">{driverLabel(session.driver)} {session.serverVersion}</span>}
        {session && (
          <span className={readOnly ? 'status-ro' : 'status-sep'}>
            {readOnly ? 'Read-only' : 'Read-write'}
          </span>
        )}
        {detail && tab === 'grid' && <span className="status-sep status-p2">{detail.table.name}</span>}
        {page && tab === 'grid' && (
          <span className="status-sep status-p2">
            Page {page.page} · {page.rows.length} rows{page.hasMore ? ' · more available' : ''}
            {typeof page.durationMs === 'number' ? ` · ${page.durationMs} ms` : ''}
          </span>
        )}
        <span className="sp" />
        {busy && <span className="status-busy" role="status">Working…</span>}
        {pendingCount > 0 && <span className="status-pending">{pendingCount} pending change{pendingCount === 1 ? '' : 's'}</span>}
        {sessionProfile && <span className="status-sep status-p3"><ColorPill profile={sessionProfile} /></span>}
        <span className="status-sep status-p3">{profiles.length} profile{profiles.length === 1 ? '' : 's'}</span>
        <span className="status-sep status-p3">v{appVersion}</span>
      </div>

      {longEdit && (longEdit.isJson ? (
        <Suspense fallback={null}><JsonEditDrawer
          columnName={longEdit.column.name}
          columnType={longEdit.column.type}
          notNull={longEdit.column.notNull}
          initial={longEdit.initial}
          onSave={(v) => commitPending(longEdit.column, longEdit.key, longEdit.original, v)}
          onCancel={() => setLongEdit(null)}
        /></Suspense>
      ) : (
        <LongTextDrawer
          column={longEdit.column}
          initial={longEdit.initial}
          onSave={(v) => commitPending(longEdit.column, longEdit.key, longEdit.original, v)}
          onCancel={() => setLongEdit(null)}
        />
      ))}
      {showBulkEdit && detail && page && (
        <Suspense fallback={null}><BulkEditModal
          table={detail.table.name}
          columns={detail.columns}
          selectedCount={selectedCount}
          onClose={() => setShowBulkEdit(false)}
          onApply={(column, value) => {
            const colIndex = page.columns.findIndex((c) => c.name === column.name);
            let staged = 0;
            for (const row of page.rows) {
              const key = keyOf(detail, row);
              if (!selected[keySig(key)] || colIndex < 0) continue;
              commitPending(column, key, cellValueOf(row[colIndex]), value);
              staged += 1;
            }
            setShowBulkEdit(false);
            setNotice(staged > 0
              ? `Staged ${staged} pending change(s) to ${column.name} — review the SQL preview before applying.`
              : 'No selected rows on this page to bulk-edit.');
          }}
        /></Suspense>
      )}
      {insertState && detail && (
        <InsertDrawer
          detail={detail}
          initial={insertState.initial}
          duplicate={insertState.duplicate}
          busy={applyBusy}
          onSubmit={(values) => void openPreview(
            { table: detail.table.name, updates: [], inserts: [{ values }], deletes: [] },
            'insert',
          )}
          onCancel={() => setInsertState(null)}
        />
      )}
      {rowDetail && detail && (
        <RowDetailDrawer
          table={detail.table.name}
          columns={rowDetail.columns}
          row={rowDetail.row}
          loading={rowDetail.loading}
          error={rowDetail.error}
          sessionId={session?.id ?? ''}
          foreignKeys={detail.foreignKeys}
          onJumpFk={(fk, value) => {
            if (navigateTo(fk.toTable, [{ column: fk.toColumn, operator: 'eq', value }])) {
              setRowDetail(null);
            }
          }}
          onCopyInsert={() => {
            if (!session) return Promise.reject(new Error('not connected'));
            const values: KeyValue[] = rowDetail.columns.map((col, i) => ({
              column: col.name,
              value: rowDetail.row[i] ? cellValueOf(rowDetail.row[i]) : { isNull: true, value: '' },
            }));
            return api.InsertSQLForRow(session.id, detail.table.name, values);
          }}
          onEditJson={canEdit ? (column, cell) => {
            if (column.pk) return;
            const key = keyOf(detail, rowDetail.row);
            const id = pendingId(detail.table.name, key, column.name);
            const original = cellValueOf(cell);
            setRowDetail(null);
            setLongEdit({
              column, key, original,
              initial: pending[id]?.change.value ?? original,
              isJson: true,
            });
          } : undefined}
          onClose={() => setRowDetail(null)}
        />
      )}
      {refBy && (
        <ReferencedByModal
          table={refBy.table}
          loading={refBy.loading}
          items={refBy.items}
          error={refBy.error}
          onPick={pickReferencedBy}
          onClose={() => setRefBy(null)}
        />
      )}
      {previewState && (
        <PreviewModal
          preview={previewState.preview}
          cs={previewState.cs}
          busy={applyBusy}
          error={previewState.error}
          onConfirm={() => void confirmApply()}
          onCancel={() => setPreviewState(null)}
        />
      )}
      {showPalette && (
        <Palette
          tables={tables}
          columnsByTable={columnsByTable}
          savedQueries={savedQueries}
          recentTables={recentNames}
          actions={[
            { id: 'new-query', label: 'New query tab', hint: 'Ctrl+T' },
            { id: 'explain', label: 'Explain current query', hint: 'plan tree, no execution' },
            { id: 'fake-data', label: 'Generate fake data…', hint: 'seeded rows for current table' },
            { id: 'ask-ai', label: 'Ask AI…', hint: 'SQL from a question (schema only)' },
            { id: 'export', label: 'Export current table…', hint: 'CSV / Excel / JSON / NDJSON / SQL / Parquet / plugin exporters' },
            { id: 'backup', label: 'Backup database…', hint: 'SQL dump / SQLite copy' },
            { id: 'restore', label: 'Restore from backup…', hint: 'preview + typed confirm' },
            { id: 'designer', label: 'Table designer…', hint: 'create/alter tables, columns, indexes, FKs' },
            { id: 'advisor', label: 'Index advisor…', hint: 'usage, duplicates, suggestions' },
            { id: 'import', label: 'Import data…', hint: 'CSV / Excel / JSON / Parquet wizard with transforms and dry-run plan' },
            { id: 'erd', label: 'Open Schema Designer', hint: 'draft canvas, relationships, preview SQL' },
            { id: 'compare', label: 'Compare schemas…', hint: 'diff + migration SQL preview' },
            { id: 'power', label: 'Power tools…', hint: 'data diff, migration, anonymize, schedules, analytics' },
            { id: 'builder', label: 'Visual query builder…', hint: 'drag tables, auto JOINs, generated SELECT' },
            { id: 'querydiff', label: 'Query result diff…', hint: 'compare two SELECT results by key columns' },
            ...EXPLORE_SECTIONS.map(([id, label]) => ({
              id: `explore-${id}`,
              label: `Explore: ${label}`,
              hint: id === 'search' ? 'Ctrl+Shift+F · search every table'
                : id === 'redis' || id === 'mongo' ? 'no SQL session needed'
                  : id === 'files' ? 'Parquet / CSV / JSON as a table'
                    : 'Explore tab',
            })),
            { id: 'studio-home', label: 'Overview (Dashboard)', hint: 'studio' },
            { id: 'studio-connections', label: 'Connections', hint: 'studio' },
            { id: 'studio-projects', label: 'Projects', hint: 'studio · Phase 12 placeholder' },
            { id: 'studio-migration', label: 'Migration Studio', hint: 'studio' },
            { id: 'studio-dataeng', label: 'Data Engineering', hint: 'studio' },
            { id: 'studio-testing', label: 'Testing', hint: 'studio' },
            { id: 'studio-backup', label: 'Backup & Restore', hint: 'studio' },
            { id: 'studio-activity', label: 'Activity History', hint: 'studio' },
            { id: 'studio-tools', label: 'All tools', hint: 'every tool in one place' },
            { id: 'onboarding', label: 'Show getting-started guide', hint: 'Connect, browse, then query / tools' },
            { id: 'codegen', label: 'Generate code for current table…', hint: 'Laravel / Go / TS' },
            { id: 'refresh', label: 'Refresh schema', hint: 'F5' },
            { id: 'settings', label: 'Settings…', hint: 'theme, page size, timeouts' },
            { id: 'plugins', label: 'Plugins…', hint: 'exporter templates, faker locales, themes (declarative JSON)' },
            { id: 'shortcuts', label: 'Keyboard shortcuts', hint: '?' },
          ]}
          onOpenTable={openTableFromSidebar}
          onInsertSaved={(q) => window.dispatchEvent(
            new CustomEvent('dbqb:insert-sql', { detail: q.sql }),
          )}
          onAction={paletteAction}
          onNeedColumns={describeForPalette}
          onClose={() => setShowPalette(false)}
        />
      )}
      {exportCtx && session && (
        <ExportModal sessionId={session.id} ctx={exportCtx} onClose={() => setExportCtx(null)} />
      )}
      {showBackup && session && (
        <BackupModal sessionId={session.id} profileName={session.profileName} onClose={() => setShowBackup(false)} />
      )}
      {codegenTable && session && (
        <CodegenModal sessionId={session.id} table={codegenTable} onClose={() => setCodegenTable('')} />
      )}
      {statsColumn && session && detail && (
        <ColumnStatsPopover
          sessionId={session.id} table={detail.table.name} column={statsColumn}
          onClose={() => setStatsColumn('')}
        />
      )}
      {showImport && session && (
        <Suspense fallback={null}><CsvImportModal
          sessionId={session.id}
          readOnly={readOnly}
          tables={tables}
          defaultTable={detail?.table.name ?? ''}
          onClose={() => setShowImport(false)}
          onImported={(table) => {
            void api.ListTables(session.id).then(setTables).catch(() => { /* refresh best-effort */ });
            setNotice(`Import finished into ${table}`);
          }}
        /></Suspense>
      )}
      {showFake && session && detail && (
        <Suspense fallback={null}><FakeDataModal
          sessionId={session.id}
          table={detail.table.name}
          readOnly={readOnly}
          onClose={() => setShowFake(false)}
          onGenerated={(res) => {
            setNotice(`Inserted ${res.inserted.toLocaleString()} fake rows into ${detail.table.name}`);
            void loadPage(session, detail.table.name, pageNum, pageSize, search, sortColumn, sortDesc, filters)
              .catch((e) => setError(errorMessage(e)));
            void api.ListTables(session.id).then(setTables).catch(() => { /* refresh best-effort */ });
          }}
        /></Suspense>
      )}
      {showDesigner && session && (
        <Suspense fallback={null}><DesignerModal
          sessionId={session.id} driver={session.driver} tables={tables}
          detail={detail} readOnly={readOnly}
          onClose={() => setShowDesigner(false)}
          onApplied={(table) => {
            void (async () => {
              try {
                const list = await api.ListTables(session.id);
                setTables(list);
                if (list.some((t) => t.name === table)) {
                  await openTable(session, table);
                  changeTab('grid');
                } else if (detail) {
                  setDetail(await api.DescribeTable(session.id, detail.table.name));
                }
              } catch (e) { setError(errorMessage(e)); }
            })();
          }}
        /></Suspense>
      )}
      {showRestore && session && (
        <Suspense fallback={null}><RestoreModal
          sessionId={session.id} profileName={session.profileName}
          readOnly={readOnly} isProd={isProd}
          onClose={() => setShowRestore(false)}
          onRestored={() => {
            void (async () => {
              try {
                const list = await api.ListTables(session.id);
                setTables(list);
                setColumnsByTable({});
                if (detail && list.some((t) => t.name === detail.table.name)) {
                  await openTable(session, detail.table.name);
                } else if (list[0]) {
                  await openTable(session, list[0].name);
                } else {
                  setDetail(null); setPage(null);
                }
                setNotice('Restore complete — schema refreshed');
              } catch (e) { setError(errorMessage(e)); }
            })();
          }}
        /></Suspense>
      )}
      {showAdvisor && session && detail && (
        <Suspense fallback={null}><IndexAdvisorModal
          sessionId={session.id} table={detail.table.name} readOnly={readOnly}
          onClose={() => setShowAdvisor(false)}
          onApplied={() => void refreshSchema()}
        /></Suspense>
      )}
      {showSettings && (
        <SettingsModal
          settings={settings}
          isProd={isProd}
          aiSection={<Suspense fallback={null}><AISettingsSection /></Suspense>}
          updateSection={<Suspense fallback={null}><UpdateSettingsSection /></Suspense>}
          pluginThemes={plugins.filter((p) => p.type === 'theme' && p.enabled && !p.error)}
          pluginSection={(
            <Suspense fallback={null}>
              <PluginManagerSection onPluginsChanged={() => void refreshPlugins()} />
            </Suspense>
          )}
          onSave={(next) => {
            saveSettings(next);
            if ([100, 500, 1000].includes(next.defaultPageSize)) {
              setPageSize(next.defaultPageSize);
              if (session && detail && next.defaultPageSize !== pageSize) {
                void loadPage(session, detail.table.name, 1, next.defaultPageSize,
                  search, sortColumn, sortDesc, filters)
                  .catch((e) => setError(errorMessage(e)));
              }
            }
          }}
          onClose={() => setShowSettings(false)}
        />
      )}
      {showShortcuts && <ShortcutsModal onClose={() => setShowShortcuts(false)} />}
      {showOnboarding && (
        <OnboardingDialog
          onDismiss={dismissOnboarding}
          onConnect={() => { dismissOnboarding(); changeTab('conn'); }}
          onDataFile={() => { dismissOnboarding(); openExplore('files'); }}
        />
      )}
    </div>
  );
}

function OnboardingDialog({ onDismiss, onConnect, onDataFile }: {
  onDismiss(): void; onConnect(): void; onDataFile(): void;
}) {
  const boxRef = useRef<HTMLDivElement | null>(null);
  useFocusTrap(boxRef);
  return (
    <div className="modal-backdrop onboard-backdrop" onClick={onDismiss}>
      <div ref={boxRef} className="modal onboard" role="dialog" aria-modal="true" aria-label="Getting started"
        onClick={(e) => e.stopPropagation()}>
        <div className="modal-body">
          <h2>Welcome to Database Engineering Studio</h2>
          <p className="muted">Three steps to your data — everything stays on this machine.</p>
          <div className="onboard-steps">
            <div className="onboard-step">
              <span className="step-num" aria-hidden="true">1</span>
              <h4>Connect</h4>
              <p>Add a SQLite file, MySQL, PostgreSQL, SQL Server or Oracle profile — or Redis / MongoDB in their Explore browsers. Passwords go to the OS keyring.</p>
            </div>
            <div className="onboard-step">
              <span className="step-num" aria-hidden="true">2</span>
              <h4>Browse</h4>
              <p>Pick a table in the sidebar. Filter, sort, pin columns and edit cells safely — every write shows an SQL preview first.</p>
            </div>
            <div className="onboard-step">
              <span className="step-num" aria-hidden="true">3</span>
              <h4>Query &amp; tools</h4>
              <p>Run SQL in the SQL Runner (Ctrl+T), search every table (Ctrl+Shift+F), or open Tools for notebooks, data quality, geo maps and data files.</p>
            </div>
          </div>
          <div className="toolbar wrap">
            <button className="btn primary" onClick={onConnect}>Add a connection</button>
            <button className="btn" onClick={onDataFile}>Open a data file</button>
            <span className="sp" />
            <button className="btn" onClick={onDismiss}>Skip for now</button>
          </div>
          <p className="hint">Press Ctrl+K any time to search tables, columns and every tool. This guide will not show again (reopen it from Ctrl+K).</p>
        </div>
      </div>
    </div>
  );
}
