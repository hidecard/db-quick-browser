import type { Dispatch, SetStateAction } from 'react';
import { Suspense } from 'react';
import { type Tab } from '../lib/profile';
import { api, errorMessage, type DataFileResult, type Filter, type Profile, type SavedQuery, type SessionInfo, type Settings, type TableDetail, type TableInfo } from '../lib/api';
import SqlWorkspace from './SqlWorkspace';
import { CompareView, DesignerView, ExploreView, PowerView, QueryBuilderView, SnapshotView } from './lazyViews';
import { type ExportContext } from './modals';

export interface WorkspaceViewsProps {
  tab: Tab;
  session: SessionInfo | null;
  profiles: Profile[];
  tables: TableInfo[];
  columnsByTable: Record<string, string[]>;
  savedQueries: SavedQuery[];
  dark: boolean;
  settings: Settings;
  ensureSession: (profileId: number) => Promise<SessionInfo | null>;
  noteConnLost: (message: string) => void;
  refreshSaved: () => Promise<void>;
  setTables: Dispatch<SetStateAction<TableInfo[]>>;
  setExportCtx: Dispatch<SetStateAction<ExportContext | null>>;
  changeTab: (next: Tab) => void;
  setError: Dispatch<SetStateAction<string>>;
  setNotice: Dispatch<SetStateAction<string>>;
  detail: TableDetail | null;
  openTableFromSidebar: (name: string) => void;
  compareOpened: boolean;
  exploreSection: string;
  setExploreSection: Dispatch<SetStateAction<string>>;
  explorePreset: number;
  guardPending: () => boolean;
  openTable: (sess: SessionInfo, table: string, opts?: { filters?: Filter[]; search?: string; page?: number; sortColumn?: string; sortDesc?: boolean }) => Promise<void>;
  openDataFile: (result: DataFileResult) => Promise<void>;
}

// Moved verbatim from App.tsx (monolith split); UI/behaviour unchanged.
export function WorkspaceViews(props: WorkspaceViewsProps) {
  const { tab, session, profiles, tables, columnsByTable, savedQueries, dark, settings, ensureSession, noteConnLost, refreshSaved, setTables, setExportCtx, changeTab, setError, setNotice, detail, openTableFromSidebar, compareOpened, exploreSection, setExploreSection, explorePreset, guardPending, openTable, openDataFile } = props;
  return (
    <>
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
    </>
  );
}
