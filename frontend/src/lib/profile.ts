import type { Filter, Profile } from './api';
import type { StudioTab } from '../components/studio';

// Moved verbatim from App.tsx (monolith split).
export interface NavEntry {
  table: string;
  filters: Filter[];
  search: string;
  page: number;
  sortColumn: string;
  sortDesc: boolean;
}

export type PreviewSource = 'pending' | 'delete' | 'insert';

export type Tab = StudioTab;

export const emptyProfile = (): Profile => ({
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
export const isRemote = (driver: string): boolean => driver !== 'sqlite';
/** SQL-session drivers that support SSH tunnels. */
export const isSqlServer = (driver: string): boolean =>
  driver === 'mysql' || driver === 'postgres' || driver === 'sqlserver' || driver === 'oracle';
/** Redis/MongoDB have no SQL session — they open in Explore. */
export const isNoSQL = (driver: string): boolean => driver === 'redis' || driver === 'mongodb';
export const defaultPort = (driver: string): number =>
  driver === 'mysql' ? 3306
    : driver === 'postgres' ? 5432
      : driver === 'sqlserver' ? 1433
        : driver === 'oracle' ? 1521
        : driver === 'redis' ? 6379
          : driver === 'mongodb' ? 27017 : 0;

export function driverLabel(driver: string): string {
  if (driver === 'mysql') return 'MySQL';
  if (driver === 'postgres') return 'PostgreSQL';
  if (driver === 'sqlserver') return 'SQL Server';
  if (driver === 'oracle') return 'Oracle';
  if (driver === 'redis') return 'Redis';
  if (driver === 'mongodb') return 'MongoDB';
  return 'SQLite';
}

export function driverShort(driver: string): string {
  if (driver === 'mysql') return 'MySQL';
  if (driver === 'postgres') return 'PG';
  if (driver === 'sqlserver') return 'MSSQL';
  if (driver === 'oracle') return 'Oracle';
  if (driver === 'redis') return 'Redis';
  if (driver === 'mongodb') return 'Mongo';
  return 'SQLite';
}


/** Fill v1.5 SSH defaults for profiles saved by older backends. */
export function normalizeProfile(p: Profile): Profile {
  return {
    ...emptyProfile(), ...p,
    replicaProfileIds: p.replicaProfileIds ?? [],
    sshPort: p.sshPort || 22,
    sshHostKeyPolicy: p.sshHostKeyPolicy || 'strict',
  };
}

export function profileSummary(p: Profile): string {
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


export function fileBaseName(path: string): string {
  const file = path.split(/[\\/]/).pop() ?? path;
  return file.replace(/\.(db|sqlite|sqlite3)$/i, '');
}
