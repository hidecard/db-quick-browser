import type { Dispatch, SetStateAction } from 'react';
import { driverLabel, type NavEntry, type PreviewSource, type Tab } from '../lib/profile';
import { api, errorMessage, type Cell, type CellValue, type ChangeSet, type ColumnInfo, type Filter, type KeyValue, type Page, type SessionInfo, type Settings, type SortSpec, type TableDetail } from '../lib/api';
import { Icon } from './Icon';
import { ChangeBar, FilterBuilder, InlineCellEditor, cellValueOf, editorKind, filterLabel, keyOf, keySig, pendingId, type PendingEntry } from './editing';
import { FkPreview } from './fkPreview';
import { type ExportContext } from './modals';
import { CellView } from './profilePills';

export interface GridViewProps {
  tab: Tab;
  detail: TableDetail | null;
  page: Page | null;
  busy: boolean;
  session: SessionInfo | null;
  search: string;
  readOnly: boolean;
  setShowDesigner: Dispatch<SetStateAction<boolean>>;
  setShowImport: Dispatch<SetStateAction<boolean>>;
  setShowRestore: Dispatch<SetStateAction<boolean>>;
  changeTab: (next: Tab) => void;
  openExplore: (section: string, presetProfileId?: number) => void;
  setShowPalette: Dispatch<SetStateAction<boolean>>;
  navStack: NavEntry[];
  goBack: () => void;
  pending: Record<string, PendingEntry>;
  sorts: SortSpec[];
  onSearch: (term: string) => void;
  showFilters: boolean;
  setShowFilters: Dispatch<SetStateAction<boolean>>;
  filters: Filter[];
  canEdit: boolean;
  editBlockReason: string;
  setInsertState: Dispatch<SetStateAction<{ initial: Record<string, CellValue> | null; duplicate: boolean } | null>>;
  gridExportCtx: () => ExportContext | null;
  setExportCtx: Dispatch<SetStateAction<ExportContext | null>>;
  selectedCount: number;
  applyBusy: boolean;
  selected: Record<string, KeyValue[]>;
  setShowBulkEdit: Dispatch<SetStateAction<boolean>>;
  requestDelete: () => void;
  setCodegenTable: Dispatch<SetStateAction<string>>;
  setShowAdvisor: Dispatch<SetStateAction<boolean>>;
  setShowFake: Dispatch<SetStateAction<boolean>>;
  setShowBackup: Dispatch<SetStateAction<boolean>>;
  applyFilters: (next: Filter[]) => void;
  setSelected: Dispatch<SetStateAction<Record<string, KeyValue[]>>>;
  orderedColumns: { c: ColumnInfo; ci: number }[];
  dragColumnRef: { current: string };
  reorderColumn: (fromName: string, toName: string) => void;
  columnWidths: Record<string, number>;
  settings: Settings;
  onSort: (column: string, shiftKey?: boolean) => void;
  fkColumns: Set<string>;
  setStatsColumn: Dispatch<SetStateAction<string>>;
  saveSettings: (next: Settings) => void;
  startColumnResize: (e: React.PointerEvent, columnName: string) => void;
  editingId: string | null;
  setFocusCell: Dispatch<SetStateAction<{ r: number; c: number }>>;
  startEdit: (row: Cell[], cell: Cell, column: ColumnInfo) => void;
  openRowDetail: (row: Cell[]) => void;
  openDuplicate: (row: Cell[]) => void;
  openReferencedBy: (row: Cell[]) => void;
  setNotice: Dispatch<SetStateAction<string>>;
  setError: Dispatch<SetStateAction<string>>;
  focusCell: { r: number; c: number };
  commitPending: (column: ColumnInfo, key: KeyValue[], original: CellValue, value: CellValue) => void;
  setEditingId: Dispatch<SetStateAction<string | null>>;
  navigateTo: (table: string, flts: Filter[]) => boolean;
  pendingCount: number;
  setPending: Dispatch<SetStateAction<Record<string, PendingEntry>>>;
  undoRef: { current: { id: string; prev: PendingEntry | null }[] };
  openPreview: (cs: ChangeSet, source: PreviewSource) => Promise<void>;
  pageNum: number;
  loadPage: (sess: SessionInfo, table: string, p: number, size: number, term: string, sort: string, desc: boolean, flts?: Filter[], sortSpecs?: SortSpec[]) => Promise<void>;
  pageSize: number;
  sortColumn: string;
  sortDesc: boolean;
  setPageSize: Dispatch<SetStateAction<number>>;
}

// Moved verbatim from App.tsx (monolith split); UI/behaviour unchanged.
export function GridView(props: GridViewProps) {
  const { tab, detail, page, busy, session, search, readOnly, setShowDesigner, setShowImport, setShowRestore, changeTab, openExplore, setShowPalette, navStack, goBack, pending, sorts, onSearch, showFilters, setShowFilters, filters, canEdit, editBlockReason, setInsertState, gridExportCtx, setExportCtx, selectedCount, applyBusy, selected, setShowBulkEdit, requestDelete, setCodegenTable, setShowAdvisor, setShowFake, setShowBackup, applyFilters, setSelected, orderedColumns, dragColumnRef, reorderColumn, columnWidths, settings, onSort, fkColumns, setStatsColumn, saveSettings, startColumnResize, editingId, setFocusCell, startEdit, openRowDetail, openDuplicate, openReferencedBy, setNotice, setError, focusCell, commitPending, setEditingId, navigateTo, pendingCount, setPending, undoRef, openPreview, pageNum, loadPage, pageSize, sortColumn, sortDesc, setPageSize } = props;
  return (
    <>
          {tab === 'grid' && (
            <section>
              {!detail || !page ? (
                busy ? (
                  <div className="skeleton-wrap" role="status" aria-busy="true" aria-label="Loading table data">
                    <p className="state-loading-label"><span className="spinner" aria-hidden="true" /> Loading table data…</p>
                    <div className="skeleton skeleton-title" />
                    <div className="skeleton skeleton-toolbar" />
                    {Array.from({ length: 8 }).map((_, i) => (
                      <div key={i} className="skeleton skeleton-row" style={{ width: `${92 - (i % 4) * 9}%` }} />
                    ))}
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
                      className={showFilters ? 'btn on' : 'btn'}
                      onClick={() => setShowFilters((v) => !v)}
                    >
                      <Icon name="sliders" size={15} /> Filters{filters.length > 0 ? ` (${filters.length})` : ''}
                    </button>
                    <button
                      className="btn" disabled={!canEdit}
                      title={canEdit ? 'Insert a new row' : editBlockReason}
                      onClick={() => setInsertState({ initial: null, duplicate: false })}
                    >
                      <Icon name="plus" size={14} /> Add row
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
                        <p className="menu-group">Selected rows ({selectedCount})</p>
                        <button role="menuitem" disabled={applyBusy || !canEdit || selectedCount === 0}
                          title={!canEdit ? editBlockReason : selectedCount === 0 ? 'Select rows with the checkboxes to bulk-edit them' : 'Set one column on every selected row (staged as pending changes)'}
                          onClick={(e) => { (e.currentTarget.closest('details') as HTMLDetailsElement).open = false; setShowBulkEdit(true); }}>
                          <Icon name="edit" size={15} /> Bulk edit selected</button>
                        <button role="menuitem" className="danger-item" disabled={applyBusy || !canEdit || selectedCount === 0}
                          title={!canEdit ? editBlockReason : selectedCount === 0 ? 'Select rows with the checkboxes to delete them' : 'Delete selected rows'}
                          onClick={(e) => { (e.currentTarget.closest('details') as HTMLDetailsElement).open = false; requestDelete(); }}>
                          <Icon name="trash" size={15} /> Delete selected</button>
                        <p className="menu-group">Table tools</p>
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
    </>
  );
}
