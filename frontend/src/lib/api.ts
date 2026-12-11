// Binding layer: calls the Go backend through Wails (window.go.app.App)
// when running inside the desktop shell, and falls back to an in-memory
// mock with sample data in a plain browser (`npm run dev`), so the UI can
// be previewed and built without Wails.

export interface Profile {
  id: number;
  name: string;
  driver: string;
  path: string;
  host: string;
  port: number;
  database: string;
  username: string;
  group: string;
  color: string;
  readOnly: boolean;
  connectTimeoutSec: number;
  queryTimeoutSec: number;
  createdAt: string;
  updatedAt: string;
}

export interface SessionInfo {
  id: string;
  profileId: number;
  profileName: string;
  driver: string;
  readOnly: boolean;
  serverVersion: string;
}

export interface TableInfo {
  name: string;
  type: string;
  rowEstimate: number;
  sql?: string;
}

export interface ColumnInfo {
  name: string;
  type: string;
  notNull: boolean;
  defaultValue?: string;
  hasDefault: boolean;
  pk: boolean;
  pkPosition?: number;
}

export interface IndexInfo {
  name: string;
  unique: boolean;
  columns: string[];
}

export interface FKInfo {
  id: number;
  fromColumn: string;
  toTable: string;
  toColumn: string;
  onUpdate: string;
  onDelete: string;
}

export interface TableDetail {
  table: TableInfo;
  columns: ColumnInfo[];
  indexes: IndexInfo[];
  foreignKeys: FKInfo[];
}

export interface Cell {
  kind: string;
  value: string;
  preview?: string;
  size?: number;
}

export interface Filter {
  column: string;
  operator: string;
  value: string;
}

export interface PageRequest {
  table: string;
  page: number;
  pageSize: number;
  sortColumn: string;
  sortDesc: boolean;
  search: string;
  filters: Filter[];
}

export interface Page {
  table: string;
  columns: ColumnInfo[];
  rows: Cell[][];
  page: number;
  pageSize: number;
  hasMore: boolean;
  durationMs: number;
}

export interface QueryResult {
  columns: string[];
  rows: Cell[][];
  rowsReturned: number;
  rowsAffected: number;
  durationMs: number;
  kind: string;
  truncated: boolean;
}

export interface HistoryEntry {
  id: number;
  profileId: number;
  sql: string;
  kind: string;
  durationMs: number;
  rowsReturned: number;
  rowsAffected: number;
  success: boolean;
  error?: string;
  createdAt: string;
}

export interface TestResult {
  ok: boolean;
  serverVersion: string;
  database: string;
  readOnly: boolean;
  durationMs: number;
  message: string;
}

export interface Api {
  ListProfiles(): Promise<Profile[]>;
  SaveProfile(p: Profile): Promise<Profile>;
  DeleteProfile(id: number): Promise<void>;
  TestConnection(p: Profile): Promise<TestResult>;
  ConnectProfile(id: number): Promise<SessionInfo>;
  Disconnect(sessionId: string): Promise<void>;
  ListTables(sessionId: string): Promise<TableInfo[]>;
  DescribeTable(sessionId: string, table: string): Promise<TableDetail>;
  FetchPage(sessionId: string, req: PageRequest): Promise<Page>;
  RunQuery(sessionId: string, sql: string): Promise<QueryResult>;
  ListHistory(limit: number): Promise<HistoryEntry[]>;
}

declare global {
  interface Window {
    go?: { app?: { App?: Api } };
  }
}

export const isWails = (): boolean => Boolean(window.go?.app?.App);

// --- Browser mock (sample data mirroring ui-preview.html) ---

const cell = (value: string, kind = 'text'): Cell => ({ kind, value });
const nullCell: Cell = { kind: 'null', value: '' };

const mockTables: Record<string, { columns: ColumnInfo[]; rows: Cell[][] }> = {
  users: {
    columns: [
      { name: 'id', type: 'INTEGER', notNull: false, hasDefault: false, pk: true },
      { name: 'name', type: 'TEXT', notNull: true, hasDefault: false, pk: false },
      { name: 'phone', type: 'TEXT', notNull: false, hasDefault: false, pk: false },
      { name: 'city', type: 'TEXT', notNull: false, hasDefault: false, pk: false },
      { name: 'status', type: 'TEXT', notNull: false, hasDefault: true, defaultValue: "'active'", pk: false },
    ],
    rows: [
      [cell('1', 'int'), cell('Arkar Yan'), cell('09-777-123456'), cell('Yangon'), cell('active')],
      [cell('2', 'int'), cell('Thiri Nanda'), cell('09-420-987654'), cell('Mandalay'), cell('active')],
      [cell('3', 'int'), cell('Ko Zaw'), nullCell, cell('Naypyidaw'), cell('pending')],
      [cell('4', 'int'), cell('May Thu'), cell(''), cell('Yangon'), cell('active')],
    ],
  },
  orders: {
    columns: [
      { name: 'id', type: 'INTEGER', notNull: false, hasDefault: false, pk: true },
      { name: 'user_id', type: 'INTEGER', notNull: true, hasDefault: false, pk: false },
      { name: 'total', type: 'INTEGER', notNull: true, hasDefault: false, pk: false },
      { name: 'status', type: 'TEXT', notNull: false, hasDefault: true, defaultValue: "'pending'", pk: false },
    ],
    rows: [
      [cell('10241', 'int'), cell('1', 'int'), cell('45000', 'int'), cell('completed')],
      [cell('10242', 'int'), cell('2', 'int'), cell('128500', 'int'), cell('pending')],
      [cell('10243', 'int'), cell('1', 'int'), cell('12000', 'int'), cell('completed')],
    ],
  },
  products: {
    columns: [
      { name: 'id', type: 'INTEGER', notNull: false, hasDefault: false, pk: true },
      { name: 'name', type: 'TEXT', notNull: true, hasDefault: false, pk: false },
      { name: 'price', type: 'INTEGER', notNull: true, hasDefault: false, pk: false },
      { name: 'stock', type: 'INTEGER', notNull: false, hasDefault: false, pk: false },
    ],
    rows: [
      [cell('501', 'int'), cell('Wireless Earbuds'), cell('35000', 'int'), cell('142', 'int')],
      [cell('502', 'int'), cell('Phone Case'), cell('8500', 'int'), cell('0', 'int')],
      [cell('503', 'int'), cell('USB-C Cable'), cell('6000', 'int'), cell('890', 'int')],
    ],
  },
  courses: {
    columns: [
      { name: 'id', type: 'INTEGER', notNull: false, hasDefault: false, pk: true },
      { name: 'title', type: 'TEXT', notNull: true, hasDefault: false, pk: false },
      { name: 'lessons', type: 'INTEGER', notNull: false, hasDefault: false, pk: false },
      { name: 'category', type: 'TEXT', notNull: false, hasDefault: false, pk: false },
    ],
    rows: [
      [cell('1', 'int'), cell('Python Basics'), cell('210', 'int'), cell('Programming')],
      [cell('2', 'int'), cell('GED Math'), cell('202', 'int'), cell('Education & Teaching')],
      [cell('3', 'int'), cell('Korean Foundations'), cell('82', 'int'), cell('Language')],
    ],
  },
};

let mockProfiles: Profile[] = [
  {
    id: 1, name: 'atuthin-local', driver: 'sqlite', path: '~/atuthin.db',
    host: '', port: 0, database: '', username: '', group: '', color: 'local',
    readOnly: false, connectTimeoutSec: 5, queryTimeoutSec: 30, createdAt: '', updatedAt: '',
  },
  {
    id: 2, name: 'easyzay-prod', driver: 'sqlite', path: '/data/easyzay.db',
    host: '', port: 0, database: '', username: '', group: '', color: 'prod',
    readOnly: true, connectTimeoutSec: 5, queryTimeoutSec: 30, createdAt: '', updatedAt: '',
  },
];
let mockHistory: HistoryEntry[] = [];
let mockSessionProfile: Profile | null = null;

const mockApi: Api = {
  async ListProfiles() {
    return [...mockProfiles];
  },
  async SaveProfile(p) {
    const saved = { ...p, id: p.id || Math.max(0, ...mockProfiles.map((x) => x.id)) + 1 };
    mockProfiles = [...mockProfiles.filter((x) => x.id !== saved.id), saved];
    return saved;
  },
  async DeleteProfile(id) {
    mockProfiles = mockProfiles.filter((x) => x.id !== id);
  },
  async TestConnection(p) {
    return {
      ok: true, serverVersion: '3.50.0 (mock)', database: p.path,
      readOnly: p.readOnly, durationMs: 4, message: 'sqlite 3.50.0 (mock) · 4 ms',
    };
  },
  async ConnectProfile(id) {
    const profile = mockProfiles.find((x) => x.id === id);
    if (!profile) throw new Error('profile_not_found: Profile not found');
    mockSessionProfile = profile;
    return {
      id: 'mock-session', profileId: profile.id, profileName: profile.name,
      driver: 'sqlite', readOnly: profile.readOnly, serverVersion: '3.50.0 (mock)',
    };
  },
  async Disconnect() {
    mockSessionProfile = null;
  },
  async ListTables() {
    return Object.keys(mockTables).map((name) => ({
      name, type: 'table', rowEstimate: mockTables[name].rows.length,
    }));
  },
  async DescribeTable(_sessionId, table) {
    const t = mockTables[table];
    if (!t) throw new Error('unknown_table: Table not found: ' + table);
    return {
      table: { name: table, type: 'table', rowEstimate: t.rows.length },
      columns: t.columns,
      indexes: [],
      foreignKeys: table === 'orders'
        ? [{ id: 0, fromColumn: 'user_id', toTable: 'users', toColumn: 'id', onUpdate: 'NO ACTION', onDelete: 'NO ACTION' }]
        : [],
    };
  },
  async FetchPage(_sessionId, req) {
    const t = mockTables[req.table];
    if (!t) throw new Error('unknown_table: Table not found: ' + req.table);
    let rows = [...t.rows];
    if (req.search) {
      const term = req.search.toLowerCase();
      rows = rows.filter((r) => r.some((c) => c.value.toLowerCase().includes(term)));
    }
    if (req.sortColumn) {
      const idx = t.columns.findIndex((c) => c.name === req.sortColumn);
      if (idx >= 0) {
        rows.sort((a, b) => a[idx].value.localeCompare(b[idx].value, undefined, { numeric: true }));
        if (req.sortDesc) rows.reverse();
      }
    }
    const start = (req.page - 1) * req.pageSize;
    const pageRows = rows.slice(start, start + req.pageSize);
    return {
      table: req.table, columns: t.columns, rows: pageRows,
      page: req.page, pageSize: req.pageSize,
      hasMore: start + req.pageSize < rows.length, durationMs: 2,
    };
  },
  async RunQuery(_sessionId, sql) {
    const kind = sql.trim().split(/\s+/)[0]?.toLowerCase() ?? '';
    const isSelect = kind === 'select' || kind === 'pragma' || kind === 'with';
    if (mockSessionProfile?.readOnly && !isSelect) {
      mockHistory = [{
        id: Date.now(), profileId: mockSessionProfile.id, sql, kind,
        durationMs: 0, rowsReturned: 0, rowsAffected: 0, success: false,
        error: 'read_only', createdAt: new Date().toISOString(),
      }, ...mockHistory];
      throw new Error('read_only: This connection is read-only — only SELECT statements can run');
    }
    const result: QueryResult = isSelect
      ? {
          columns: ['day', 'orders', 'revenue'],
          rows: [
            [cell('2026-12-11', 'date'), cell('1284', 'int'), cell('18420000', 'int')],
            [cell('2026-12-10', 'date'), cell('1102', 'int'), cell('15930500', 'int')],
          ],
          rowsReturned: 2, rowsAffected: 0, durationMs: 3, kind: 'select', truncated: false,
        }
      : {
          columns: [], rows: [], rowsReturned: 0, rowsAffected: 1,
          durationMs: 2, kind, truncated: false,
        };
    mockHistory = [{
      id: Date.now(), profileId: mockSessionProfile?.id ?? 0, sql, kind: result.kind,
      durationMs: result.durationMs, rowsReturned: result.rowsReturned,
      rowsAffected: result.rowsAffected, success: true, createdAt: new Date().toISOString(),
    }, ...mockHistory];
    return result;
  },
  async ListHistory(limit) {
    return mockHistory.slice(0, limit);
  },
};

export const api: Api = new Proxy({} as Api, {
  get(_target, prop: string) {
    const impl = window.go?.app?.App ?? mockApi;
    const fn = (impl as unknown as Record<string, unknown>)[prop];
    return typeof fn === 'function' ? fn.bind(impl) : fn;
  },
});

// errorMessage extracts a readable message from a Wails binding error.
// Go AppError values cross the bridge as "code: message (detail)".
export function errorMessage(err: unknown): string {
  if (err instanceof Error) return err.message;
  return String(err);
}
