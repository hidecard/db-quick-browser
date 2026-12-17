import type { Dispatch, SetStateAction } from 'react';
import { Suspense } from 'react';
import { driverLabel, type PreviewSource, type Tab } from '../lib/profile';
import { api, errorMessage, type Cell, type CellValue, type ChangePreview, type ChangeSet, type ColumnInfo, type Filter, type KeyValue, type Page, type PluginInfo, type Profile, type ReferencedBy, type SavedQuery, type SessionInfo, type Settings, type SortSpec, type TableDetail, type TableInfo } from '../lib/api';
import { EXPLORE_SECTIONS } from './exploreSections';
import { OnboardingDialog } from './OnboardingDialog';
import { Palette } from './Palette';
import { InsertDrawer, LongTextDrawer, PreviewModal, ReferencedByModal, RowDetailDrawer, cellValueOf, keyOf, keySig, pendingId, type PendingEntry } from './editing';
import { AISettingsSection, BulkEditModal, CsvImportModal, DesignerModal, FakeDataModal, IndexAdvisorModal, JsonEditDrawer, LicenseSettingsSection, PluginManagerSection, RestoreModal, UpdateSettingsSection } from './lazyViews';
import { BackupModal, CodegenModal, ColumnStatsPopover, ExportModal, SettingsModal, ShortcutsModal, type ExportContext } from './modals';
import { ColorPill } from './profilePills';

export interface AppOverlaysProps {
  session: SessionInfo | null;
  connLost: { message: string; attempt: number; retrying: boolean } | null;
  readOnly: boolean;
  detail: TableDetail | null;
  tab: Tab;
  page: Page | null;
  busy: boolean;
  pendingCount: number;
  pending: Record<string, PendingEntry>;
  sessionProfile: Profile | undefined;
  profiles: Profile[];
  appVersion: string;
  longEdit: { column: ColumnInfo; key: KeyValue[]; original: CellValue; initial: CellValue; isJson?: boolean } | null;
  commitPending: (column: ColumnInfo, key: KeyValue[], original: CellValue, value: CellValue) => void;
  setLongEdit: Dispatch<SetStateAction<{ column: ColumnInfo; key: KeyValue[]; original: CellValue; initial: CellValue; isJson?: boolean } | null>>;
  showBulkEdit: boolean;
  selectedCount: number;
  setShowBulkEdit: Dispatch<SetStateAction<boolean>>;
  selected: Record<string, KeyValue[]>;
  setNotice: Dispatch<SetStateAction<string>>;
  insertState: { initial: Record<string, CellValue> | null; duplicate: boolean } | null;
  applyBusy: boolean;
  openPreview: (cs: ChangeSet, source: PreviewSource) => Promise<void>;
  setInsertState: Dispatch<SetStateAction<{ initial: Record<string, CellValue> | null; duplicate: boolean } | null>>;
  rowDetail: { columns: ColumnInfo[]; row: Cell[]; loading: boolean; error: string } | null;
  navigateTo: (table: string, flts: Filter[]) => boolean;
  setRowDetail: Dispatch<SetStateAction<{ columns: ColumnInfo[]; row: Cell[]; loading: boolean; error: string } | null>>;
  canEdit: boolean;
  refBy: { table: string; row: Cell[]; loading: boolean; items: ReferencedBy[]; error: string } | null;
  pickReferencedBy: (item: ReferencedBy) => void;
  setRefBy: Dispatch<SetStateAction<{ table: string; row: Cell[]; loading: boolean; items: ReferencedBy[]; error: string } | null>>;
  previewState: { cs: ChangeSet; preview: ChangePreview; source: PreviewSource; error: string } | null;
  confirmApply: () => Promise<void>;
  setPreviewState: Dispatch<SetStateAction<{ cs: ChangeSet; preview: ChangePreview; source: PreviewSource; error: string } | null>>;
  showPalette: boolean;
  tables: TableInfo[];
  columnsByTable: Record<string, string[]>;
  savedQueries: SavedQuery[];
  recentNames: string[];
  search: string;
  settings: Settings;
  plugins: PluginInfo[];
  openTableFromSidebar: (name: string) => void;
  paletteAction: (id: string) => void;
  describeForPalette: (names: string[]) => void;
  setShowPalette: Dispatch<SetStateAction<boolean>>;
  exportCtx: ExportContext | null;
  setExportCtx: Dispatch<SetStateAction<ExportContext | null>>;
  showBackup: boolean;
  setShowBackup: Dispatch<SetStateAction<boolean>>;
  codegenTable: string;
  setCodegenTable: Dispatch<SetStateAction<string>>;
  statsColumn: string;
  setStatsColumn: Dispatch<SetStateAction<string>>;
  showImport: boolean;
  setShowImport: Dispatch<SetStateAction<boolean>>;
  setTables: Dispatch<SetStateAction<TableInfo[]>>;
  showFake: boolean;
  setShowFake: Dispatch<SetStateAction<boolean>>;
  loadPage: (sess: SessionInfo, table: string, p: number, size: number, term: string, sort: string, desc: boolean, flts?: Filter[], sortSpecs?: SortSpec[]) => Promise<void>;
  pageNum: number;
  pageSize: number;
  sortColumn: string;
  sortDesc: boolean;
  filters: Filter[];
  setError: Dispatch<SetStateAction<string>>;
  showDesigner: boolean;
  setShowDesigner: Dispatch<SetStateAction<boolean>>;
  openTable: (sess: SessionInfo, table: string, opts?: { filters?: Filter[]; search?: string; page?: number; sortColumn?: string; sortDesc?: boolean }) => Promise<void>;
  changeTab: (next: Tab) => void;
  setDetail: Dispatch<SetStateAction<TableDetail | null>>;
  showRestore: boolean;
  isProd: boolean;
  setShowRestore: Dispatch<SetStateAction<boolean>>;
  setColumnsByTable: Dispatch<SetStateAction<Record<string, string[]>>>;
  setPage: Dispatch<SetStateAction<Page | null>>;
  showAdvisor: boolean;
  setShowAdvisor: Dispatch<SetStateAction<boolean>>;
  refreshSchema: () => Promise<void>;
  showSettings: boolean;
  refreshPlugins: () => Promise<void>;
  saveSettings: (next: Settings) => void;
  setPageSize: Dispatch<SetStateAction<number>>;
  setShowSettings: Dispatch<SetStateAction<boolean>>;
  showShortcuts: boolean;
  setShowShortcuts: Dispatch<SetStateAction<boolean>>;
  showOnboarding: boolean;
  dismissOnboarding: () => void;
  openExplore: (section: string, presetProfileId?: number) => void;
}

// Moved verbatim from App.tsx (monolith split); UI/behaviour unchanged.
export function AppOverlays(props: AppOverlaysProps) {
  const { session, connLost, readOnly, detail, tab, page, busy, pendingCount, pending, sessionProfile, profiles, appVersion, longEdit, commitPending, setLongEdit, showBulkEdit, selectedCount, setShowBulkEdit, selected, setNotice, insertState, applyBusy, openPreview, setInsertState, rowDetail, navigateTo, setRowDetail, canEdit, refBy, pickReferencedBy, setRefBy, previewState, confirmApply, setPreviewState, showPalette, tables, columnsByTable, savedQueries, recentNames, search, settings, plugins, openTableFromSidebar, paletteAction, describeForPalette, setShowPalette, exportCtx, setExportCtx, showBackup, setShowBackup, codegenTable, setCodegenTable, statsColumn, setStatsColumn, showImport, setShowImport, setTables, showFake, setShowFake, loadPage, pageNum, pageSize, sortColumn, sortDesc, filters, setError, showDesigner, setShowDesigner, openTable, changeTab, setDetail, showRestore, isProd, setShowRestore, setColumnsByTable, setPage, showAdvisor, setShowAdvisor, refreshSchema, showSettings, refreshPlugins, saveSettings, setPageSize, setShowSettings, showShortcuts, setShowShortcuts, showOnboarding, dismissOnboarding, openExplore } = props;
  return (
    <>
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
            { id: 'studio-projects', label: 'Projects', hint: 'studio' },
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
          licenseSection={<Suspense fallback={null}><LicenseSettingsSection /></Suspense>}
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
    </>
  );
}
