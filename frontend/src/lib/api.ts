// Binding layer: calls the Go backend through Wails (window.go.app.App)
// when running inside the desktop shell, and falls back to an in-memory
// mock with sample data in a plain browser (`npm run dev`), so the UI can
// be previewed and built without Wails.

export type TlsMode = 'disable' | 'preferred' | 'required';

export interface Profile {
  id: number;
  name: string;
  driver: string; // 'sqlite' | 'mysql' | 'postgres'
  path: string;
  host: string;
  port: number;
  database: string;
  username: string;
  schema: string; // PostgreSQL only, default 'public'
  tlsMode: TlsMode | ''; // '' for SQLite / unset
  tlsCaPath: string;
  secretRef: string;
  hasPassword: boolean;
  // Transient, send-only: never returned by the backend, never persisted
  // in the profile store. `password` is a newly typed password;
  // `draftToken` references a password parsed from a connection URL.
  password?: string;
  draftToken?: string;
  // v1.5 SSH tunnel (remote drivers only). sshPassword is transient
  // send-only like `password`; sshHasPassword reports a stored secret.
  sshEnabled: boolean;
  sshHost: string;
  sshPort: number;
  sshUser: string;
  sshKeyPath: string;
  sshHostKeyPolicy: 'strict' | 'accept-new' | '';
  sshPassword?: string;
  sshHasPassword: boolean;
  // v0.8.0 passphrase-protected SSH keys. sshKeyPassphrase is transient
  // send-only like sshPassword; sshHasKeyPassphrase reports a stored
  // secret (the value itself is never returned); sshClearKeyPassphrase
  // asks the backend to delete the stored passphrase on save.
  sshKeyPassphrase?: string;
  sshHasKeyPassphrase: boolean;
  sshClearKeyPassphrase?: boolean;
  group: string;
  color: string; // 'local' | 'staging' | 'prod'
  readOnly: boolean;
  connectTimeoutSec: number;
  queryTimeoutSec: number;
  replicaProfileIds: number[];
  // Studio Phase 2: favourite + last connection-test outcome (app.db).
  favourite: boolean;
  lastTestAt: string;
  lastTestOk: boolean;
  lastTestError?: string;
  createdAt: string;
  updatedAt: string;
  lastUsedAt: string;
}

export interface ProfileDraft {
  profile: Profile;
  passwordSet: boolean;
  draftToken: string;
}

export interface UIState {
  profileId: number;
  table: string;
  tab: string;
  exploreSection?: string;
  sideCollapsed?: boolean;
}

export interface SecretStoreInfo {
  backend: string; // 'keyring' when the OS keyring is in use
  warning?: string;
}

export interface SessionInfo {
  id: string;
  profileId: number;
  profileName: string;
  driver: string;
  readOnly: boolean;
  serverVersion: string;
  replicaName?: string;
  routingNote?: string;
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
  // Phase 3 safe editing: editable only when a PK / unique key identifies
  // each row exactly (keyColumns); otherwise editReason explains why not.
  editable: boolean;
  editReason?: string;
  keyColumns: string[];
}

export interface Cell {
  kind: string;
  value: string;
  preview?: string;
  size?: number;
}

export interface Filter {
  column: string;
  // eq | ne | gt | gte | lt | lte | like | isnull | notnull | in | between
  operator: string;
  value: string;
  value2?: string; // BETWEEN upper bound
}

// --- Phase 3 safe-editing contract ---

export interface CellValue {
  isNull: boolean;
  value: string;
}

export interface KeyValue {
  column: string;
  value: CellValue;
}

export interface CellChange {
  column: string;
  key: KeyValue[];
  value: CellValue;
}

export interface InsertRow {
  values: KeyValue[];
}

export interface DeleteRow {
  key: KeyValue[];
}

export interface ChangeSet {
  table: string;
  updates: CellChange[];
  inserts: InsertRow[];
  deletes: DeleteRow[];
}

export interface PreviewStatement {
  kind: string; // update | insert | delete
  sql: string;
  params: string[]; // password-like values arrive masked from the backend
  table: string;
}

export interface ChangePreview {
  statements: PreviewStatement[];
  totalExpected: number;
  warnings: string[];
}

export interface ApplyResult {
  affected: number;
  statements: number;
  durationMs: number;
}

export interface ClassifyResult {
  kind: string;
  hasWhere: boolean;
  targetTable: string;
  needsConfirm: string; // '' | 'where' | 'type-name'
  message: string;
}

export interface ReferencedBy {
  fromTable: string;
  fromColumn: string;
  toColumn: string;
  count: number;
}

export interface RowDetail {
  table: string;
  columns: ColumnInfo[];
  row: Cell[];
  insertSql: string;
}

export interface AuditEntry {
  id: number;
  profileId: number;
  profileName: string;
  table: string;
  kind: string;
  affected: number;
  sqlPreview: string;
  createdAt: string;
}

export interface SortSpec { column:string; desc:boolean }
export interface PageRequest {
  table: string;
  page: number;
  pageSize: number;
  sortColumn: string;
  sortDesc: boolean;
  sorts?: SortSpec[];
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
  routedTo?: string;
  routingNote?: string;
}

export interface QueryResult {
  columns: string[];
  rows: Cell[][];
  rowsReturned: number;
  rowsAffected: number;
  durationMs: number;
  kind: string;
  truncated: boolean;
  routedTo?: string;
  routingNote?: string;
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


// --- Phase 4 contract ---
export interface StatementResult { index:number; sql:string; result:QueryResult|null; error:string }
export interface SplitSpan { sql:string; start:number; end:number } // rune offsets
export interface SavedQuery { id:number; name:string; sql:string; profileId:number; createdAt:string; pinned?:boolean }
export interface Settings { theme:string; defaultPageSize:number; queryTimeoutSec:number; resultCap:number; confirmBeforeDelete:boolean; gridFontSize:number; checkForUpdates:boolean; longQueryThresholdSec:number; sizeSnapshotHours:number; pinnedTables:string[]; recentTables:string[]; vimMode:boolean; pinnedColumns:Record<string,string[]>; groupColors:Record<string,string>; columnWidths?:Record<string,Record<string,number>>; columnOrder?:Record<string,string[]> }
export const defaultSettings = ():Settings=>({theme:'system',defaultPageSize:100,queryTimeoutSec:30,resultCap:10000,confirmBeforeDelete:true,gridFontSize:13,checkForUpdates:true,longQueryThresholdSec:30,sizeSnapshotHours:24,pinnedTables:[],recentTables:[],vimMode:false,pinnedColumns:{},groupColors:{},columnWidths:{},columnOrder:{}});
export interface QueryTab { id:string; title:string; sql:string; profileId:number; timeoutSec?:number }
export interface ExportRequest { jobId:string; format:string; scope:string; table:string; page?:PageRequest; sql:string; filePath:string }
export interface ExportResult { filePath:string; rows:number; bytes:number; format:string; routedTo?:string; routingNote?:string }
export interface ColumnStats { table:string; column:string; totalRows:number; nullCount:number; distinctCount:number; nullPercent:number; min:string; max:string; maxLength:number; cached:boolean; fullScanHint:boolean }
export interface BackupResult { filePath:string; tables:number; rows:number; bytes:number }
export interface ProgressEvent { jobId:string; rows:number; bytes:number; done:boolean; error:string }
/** Subscribe to backend progress events; no-op unsubscribe in browser mock
 *  (mock jobs emit through the local emitter below instead). */
const mockProgressListeners:Record<string,Set<(e:ProgressEvent)=>void>>={};
export function onProgress(event:'export:progress'|'backup:progress'|'import:progress'|'restore:progress'|'crossdb:progress',cb:(e:ProgressEvent)=>void):()=>void{
  const off=window.runtime?.EventsOn?.(event,(...data:unknown[])=>{ const d=data[0] as ProgressEvent; if(d) cb(d); });
  if(!isWails()){ (mockProgressListeners[event]??=new Set()).add(cb); }
  return ()=>{ if(typeof off==='function') off(); mockProgressListeners[event]?.delete(cb); };
}
function emitMockProgress(event:string,e:ProgressEvent){ mockProgressListeners[event]?.forEach(cb=>cb(e)); }

// --- v1.5 contract: CSV import, ERD, schema compare ---
export interface CSVPreview { headers:string[]; rows:string[][]; inferredTypes:string[]; hasHeader:boolean; format:string; sheetNames:string[]; totalRows:number; note?:string }
export interface CSVColumnMapping { source:string; target:string; type:string; transform?:string }
export interface ImportCSVRequest { jobId:string; filePath:string; table:string; createTable:boolean; hasHeader:boolean; mapping:CSVColumnMapping[]; conflictMode:'skip'|'abort'; emptyAsNull:boolean; format?:string; sheet?:string; removeDuplicates?:boolean; duplicateColumns?:string[] }
export interface ImportPlanPreview { format:string; columns:string[]; sample:string[][]; sampleNulls:boolean[][]; totalRows:number; scannedRows:number; validRows:number; errorCount:number; errors:ImportRowError[]; duplicatesRemoved:number; truncated:boolean; notes:string[] }
export interface ImportRowError { row:number; message:string }
export interface ImportCSVResult { rowsInserted:number; rowsSkipped:number; errors:ImportRowError[]; duplicatesRemoved?:number }
export interface ERDTable { name:string; type:string; columns:ColumnInfo[]; foreignKeys:FKInfo[] }
export interface ERDResult { tables:ERDTable[]; totalTables:number; truncated:boolean }
// Direction: A is the source, B the target. The diff/migration describe
// what B needs to match A: tablesAdded are in A but missing from B
// (migration creates them); tablesRemoved are in B but not A (drops are
// comments only in the preview SQL).
export interface ColumnChange { name:string; sourceType:string; targetType:string; sourceNotNull:boolean; targetNotNull:boolean; sourceDefault?:string; targetDefault?:string; hasSourceDefault:boolean; hasTargetDefault:boolean }
export interface TableDiff { name:string; columnsAdded:ColumnInfo[]; columnsRemoved:ColumnInfo[]; columnsChanged:ColumnChange[]; indexesAdded:IndexInfo[]; indexesRemoved:IndexInfo[]; foreignKeysAdded:FKInfo[]; foreignKeysRemoved:FKInfo[]; viewChanged?:boolean; sourceType?:string; targetType?:string; sourceSql?:string; targetSql?:string; pkChanged?:boolean; sourcePk?:string[]; targetPk?:string[] }
export interface RoutineInfo { name:string; kind:string; schema:string; table?:string; returnType?:string; language?:string }
export interface SchemaCompareResult { sourceTables:number; targetTables:number; tablesAdded:string[]; tablesRemoved:string[]; tablesChanged:TableDiff[]; migrationSql:string; routinesAdded?:RoutineInfo[]; routinesRemoved?:RoutineInfo[] }
// --- Studio Phases 5/6: comparison + migration studio ---
export interface CompareSide { kind:'session'|'snapshot'; id:string }
export interface StudioCompareRequest { source:CompareSide; target:CompareSide; ignored:string[] }
export interface PlannedChange { key:string; kind:string; table?:string; summary:string; up:string[]; down:string[]; destructive:boolean; reversible:boolean; manual:boolean; irreversibleReason?:string; warnings:string[] }
export interface StudioCompareResult { diff:SchemaCompareResult; sourceLabel:string; targetLabel:string; sourceEnv:string; targetEnv:string; sourceDriver:string; targetDriver:string; targetReadOnly:boolean; routinesNote:string; changes:PlannedChange[]; ignored:string[] }
export interface MigrationPlan { name:string; version:string; sourceLabel:string; targetLabel:string; targetDriver:string; changes:PlannedChange[]; upSql:string; downSql:string; checksum:string; destructive:boolean; irreversible:boolean; warnings:string[]; ignored:string[] }
export interface GeneratePlanRequest { source:CompareSide; target:CompareSide; ignored:string[]; name:string }
export interface SavedMigration { id:number; version:string; name:string; sourceLabel:string; targetLabel:string; targetProfileId:number; targetDriver:string; upSql:string; downSql:string; checksum:string; destructive:boolean; irreversible:boolean; status:string; ignored:string[]; warnings:string[]; createdAt:string }
export interface MigrationValidation { ok:boolean; errors:string[]; warnings:string[]; destructive:boolean; irreversible:boolean; checksumOk:boolean; readOnly:boolean; prodTarget:boolean; support:string; supportNote:string }
export interface ExecuteMigrationRequest { migrationId:number; sessionId:string; direction:'up'|'down'; confirmText:string; checkpoint:boolean }
export interface MigrationLogEntry { index:number; sql:string; status:string; error?:string; durationMs:number }
export interface MigrationRun { id:number; migrationId:number; version:string; name:string; profileId:number; profileName:string; direction:string; status:string; log:MigrationLogEntry[]; verify:string; checkpoint?:string; recovery?:string; error?:string; startedAt:string; finishedAt:string; remaining:number; transactional:boolean }
export interface DriverSupport { driver:string; label:string; mode:string; note:string }
export interface SavedComparison { id:number; name:string; sourceLabel:string; targetLabel:string; sourceEnv:string; targetEnv:string; ignored:string[]; diff:SchemaCompareResult; createdAt:string }

// --- Phase 6 contract: explain, fake data, AI assistant, JSON validator ---
export interface ExplainNode { id:string; label:string; nodeType:string; table:string; detail:string; cost:number; rows:number; actualMs:number; warning:boolean; children:ExplainNode[] }
export interface ExplainResult { dialect:string; analyze:boolean; sql:string; root:ExplainNode|null; raw:string; durationMs:number; warnings:string[]; routedTo?:string; routingNote?:string }
export const FAKE_GENERATORS = ['name','email','phone','city','company','lorem','text','int','float','decimal','money','date','datetime','bool','uuid','enum','fk','skip'] as const;
export type FakeGenerator = typeof FAKE_GENERATORS[number];
export interface FakeColumnPlan { column:string; generator:string; enumValues?:string[] }
export interface FakeRequest { sessionId:string; table:string; count:number; seed:number; columns:FakeColumnPlan[]; locale?:string }
export interface FakePreview { table:string; columns:string[]; plans:FakeColumnPlan[]; rows:string[][] }
export interface FakeResult { inserted:number; durationMs:number }
export interface FakeProgressEvent { done:number; total:number }
const mockFakeListeners=new Set<(e:FakeProgressEvent)=>void>();
/** Subscribe to "fake:progress" {done,total}; mock emits locally. */
export function onFakeProgress(cb:(e:FakeProgressEvent)=>void):()=>void{
  const off=window.runtime?.EventsOn?.('fake:progress',(...data:unknown[])=>{ const d=data[0] as FakeProgressEvent; if(d) cb(d); });
  if(!isWails()) mockFakeListeners.add(cb);
  return ()=>{ if(typeof off==='function') off(); mockFakeListeners.delete(cb); };
}
function emitMockFakeProgress(e:FakeProgressEvent){ mockFakeListeners.forEach(cb=>cb(e)); }
export interface AISettings { baseUrl:string; model:string; hasKey:boolean }
export interface SaveAISettingsRequest { baseUrl:string; model:string; apiKey:string }
export interface AIRequest { sessionId:string; question:string }
export interface AIResponse { sql:string; explanation:string; model:string }
export interface ValidateJSONResult { valid:boolean; error:string; position:number; formatted:string; minified:string; size:number }

// --- Phase 7 contract: designer/DDL, restore, index advisor, updates ---
export interface DesignerColumn { name:string; type:string; length:number; precision:number; scale:number; nullable:boolean; defaultValue:string; hasDefault:boolean; primaryKey:boolean; autoIncrement:boolean; unique:boolean; refTable:string; refColumn:string; onDelete:string; onUpdate:string }
export interface DesignerForeignKey { name:string; column:string; refTable:string; refColumn:string; onDelete:string; onUpdate:string }
export interface DDLRequest { action:string; table:string; newName:string; columns:DesignerColumn[]; column:DesignerColumn; indexName:string; indexColumns:string[]; unique:boolean; foreignKey:DesignerForeignKey; confirmText:string }
export interface DDLPreview { statements:string[]; warnings:string[]; destructive:boolean; confirmText:string; transactional:boolean; table:string }
export interface DDLResult { table:string; statements:number; durationMs:number }
export const DESIGNER_TYPES: Record<string,string[]> = {
  sqlite:['INTEGER','REAL','TEXT','BLOB','NUMERIC','BOOLEAN','DATE','DATETIME','JSON'],
  mysql:['BIGINT','INT','SMALLINT','TINYINT','BOOLEAN','TEXT','VARCHAR','CHAR','DECIMAL','DOUBLE','FLOAT','DATE','DATETIME','TIMESTAMP','JSON','BLOB'],
  postgres:['BIGINT','INTEGER','SMALLINT','BOOLEAN','TEXT','VARCHAR','CHAR','NUMERIC','DOUBLE PRECISION','REAL','DATE','TIMESTAMP','TIMESTAMPTZ','JSONB','JSON','UUID','BYTEA'],
  sqlserver:['BIGINT','INT','SMALLINT','TINYINT','BIT','NVARCHAR','VARCHAR','NCHAR','CHAR','DECIMAL','FLOAT','REAL','DATE','DATETIME2','TIME','UNIQUEIDENTIFIER','VARBINARY'],
  oracle:['NUMBER','BINARY_DOUBLE','BINARY_FLOAT','VARCHAR2','NVARCHAR2','CHAR','NCHAR','CLOB','NCLOB','BLOB','RAW','DATE','TIMESTAMP'],
};
export const emptyDesignerColumn = ():DesignerColumn=>({name:'',type:'TEXT',length:0,precision:0,scale:0,nullable:true,defaultValue:'',hasDefault:false,primaryKey:false,autoIncrement:false,unique:false,refTable:'',refColumn:'',onDelete:'',onUpdate:''});
// --- Studio Phase 4: Schema Designer draft model ---
// originalName = live name the object came from ('' = created in draft).
// The canvas edits this draft only; apply goes through the backend
// re-plan + validation + confirm path. See internal/designer.
export interface DiagramColumn extends DesignerColumn { id:string; originalName:string }
export interface DiagramIndex { id:string; originalName:string; name:string; columns:string[]; unique:boolean }
export interface DiagramTable { id:string; originalName:string; name:string; type:string; x:number; y:number; deleted:boolean; columns:DiagramColumn[]; indexes:DiagramIndex[] }
export interface Diagram { id:number; profileId:number; name:string; driver:string; tables:DiagramTable[]; updatedAt?:string }
export interface SavedDiagram { id:number; profileId:number; name:string; driver:string; tableCount:number; updatedAt:string }
export interface DiagramIssue { severity:'error'|'warning'; table?:string; message:string }
export interface DraftChange { kind:string; table:string; detail:string; destructive:boolean }
export interface DraftPreview { statements:string[]; changes:DraftChange[]; issues:DiagramIssue[]; warnings:string[]; destructive:boolean; confirmText:string; transactional:boolean; readOnly:boolean; valid:boolean }
export interface DraftApplyRequest { diagram:Diagram; confirmText:string; snapshotBefore:boolean }
export interface DraftApplyResult { statements:number; durationMs:number; snapshotId?:number; snapshotName?:string }
export interface DiagramSQL { dialect:string; sql:string; issues:DiagramIssue[] }
export interface RestorePreview { filePath:string; bytes:number; statementCount:number; tables:string[]; destructiveCount:number; destructivePreview:string[]; kinds:string[]; warnings:string[]; targetProfile:string; targetReadOnly:boolean; targetProduction:boolean; requiresExtraConfirm:boolean }
export interface RestoreRequest { jobId:string; filePath:string; confirmText:string; extraConfirm:boolean }
export interface RestoreResult { filePath:string; executed:number; total:number; durationMs:number; error?:string }
// Studio Phase 11: Backup & Restore catalogue (passphrase is transient,
// never stored; status is unverified until checksum+integrity pass).
export interface BackupTableCount { name:string; rows:number }
export interface BackupEntry { id:number; jobId:number; profileId:number; profileName:string; driver:string; scope:string; table?:string; filePath:string; kind:string; bytes:number; sha256:string; compressed:boolean; encrypted:boolean; status:string; verifyDetail:string; tables:BackupTableCount[]; totalRows:number; fileExists:boolean; createdAt:string; verifiedAt?:string }
export interface BackupCreateRequest { scope:string; table:string; destDir:string; compress:boolean; encrypt:boolean; passphrase?:string }
export interface BackupVerifyResult { backupId:number; filePath:string; passed:boolean; checksumOk:boolean; integrityOk:boolean; restoreTest:string; checks:string[]; tables:BackupTableCount[]; detail:string; verifiedAt:string }
export interface BackupCompareRow { table:string; change:string; rowsA:number; rowsB:number; delta:number }
export interface BackupComparison { aName:string; bName:string; rows:BackupCompareRow[]; added:number; removed:number; changed:number; same:number; note:string }
export interface BackupJob { id:number; name:string; profileId:number; scope:string; table:string; folder:string; frequency:string; timeOfDay:string; weekday:number; compress:boolean; keepN:number; keepDays:number; enabled:boolean; lastRunAt:string; lastStatus:string; nextRunAt:string; createdAt:string }
export interface RetentionPreview { jobId:number; keepN:number; keepDays:number; keep:BackupEntry[]; delete:BackupEntry[]; note:string }
// Studio Phase 12: Projects (git-friendly folder; connection refs only,
// secrets never in project.json).
export interface ProjectConnectionRef { profileName:string; profileId?:number; driver?:string }
export interface ProjectEnvironment { name:string; connection:ProjectConnectionRef }
export interface ProjectConfig { format:string; version:number; name:string; description?:string; environments:ProjectEnvironment[]; createdAt:string; updatedAt:string }
export interface ProjectFile { path:string; kind:string; bytes:number }
export interface ProjectGitStatus { isRepo:boolean; branch:string; dirtyFiles:string[]; ahead:number; behind:number; lastCommit:string; note:string }
export interface ProjectInfo { path:string; config:ProjectConfig; files:ProjectFile[]; git:ProjectGitStatus }
export interface RecentProject { path:string; name:string; lastOpenedAt:string; exists:boolean }
export interface ProjectExportResult { path:string; files:string[]; snapshots:number; migrations:number; queries:number; diagrams:number; note:string }

// Studio Phases 9+10: Data Engineering pipelines + Testing Studio.
export interface PipelineEndpoint { kind:string; profileId?:number; profile?:string; table?:string; filePath?:string; fileFormat?:string }
export interface PipelineMapping { source:string; target:string; transform?:string; type?:string }
export interface ValidationRule { column:string; kind:string; param?:string }
export interface PipelineCleaning { trim:boolean; collapseSpace:boolean; nullFill?:string; dedupe:boolean; dedupeColumns?:string[] }
export interface Pipeline { id?:number; name:string; description?:string; source:PipelineEndpoint; target:PipelineEndpoint; mappings:PipelineMapping[]; validations?:ValidationRule[]; cleaning:PipelineCleaning; batchSize:number; onValidationError:string; createdAt?:string; updatedAt?:string }
export interface PipelineRowError { row:number; column?:string; message:string }
export interface TypeMappingRow { sourceColumn:string; sourceType:string; targetColumn:string; targetType:string; note?:string }
export interface PipelinePreview { sourceColumns:string[]; targetColumns:string[]; rows:string[][]; scanned:number; valid:number; invalid:number; duplicates:number; errors:PipelineRowError[]; typeMapping:TypeMappingRow[]; insertSql:string; note?:string }
export interface PipelineBatch { index:number; status:string; rows:number; inserted:number; error?:string; errors?:PipelineRowError[]; startedAt?:string; finishedAt?:string }
export interface PipelineRun { id?:number; pipelineId:number; pipeline:string; status:string; scanned:number; inserted:number; skipped:number; duplicates:number; error?:string; batches:PipelineBatch[]; startedAt:string; finishedAt?:string; durationMs:number }
export interface TestCase { id?:string; name:string; kind:string; enabled:boolean; table?:string; columns?:string[]; sql?:string; downSql?:string; expect?:string; minRows?:number; maxRows?:number }
export interface SeedProfile { name:string; table:string; count:number; seed:number }
export interface TestSuite { id?:number; name:string; description?:string; profileId?:number; profile?:string; tests:TestCase[]; seeds?:SeedProfile[]; createdAt?:string; updatedAt?:string }
export interface TestCaseResult { name:string; kind:string; status:string; detail:string; durationMs:number }
export interface TestReport { id?:number; suiteId:number; suite:string; profile?:string; passed:number; failed:number; skipped:number; errors:number; results:TestCaseResult[]; startedAt:string; finishedAt?:string; durationMs:number }


export interface IndexSuggestion { table:string; columns:string[]; indexName:string; reason:string; benefit:string; sql:string; existing:boolean; scanRows:number; planWarning:boolean }
export interface IndexUsage { name:string; unique:boolean; columns:string[]; scans:number; hasScans:boolean; unused:boolean; duplicate:boolean; note:string }
export interface IndexAnalysis { table:string; indexes:IndexUsage[]; suggestions:IndexSuggestion[]; notes:string[] }
export interface PerfBottleneck { id:string; kind:string; title:string; severity:string; score:number; evidence:string; recommendation:string; sql?:string; table?:string }
export interface SeqScan { table:string; nodeType:string; rows:number; cost:number; actualMs:number; detail:string }
export interface PlanAnalysis { nodeCount:number; seqScans:SeqScan[]; costliest:string; maxCost:number; totalActualMs:number; bottlenecks:PerfBottleneck[]; notes:string[] }
export interface ExplainAdvice { explain:ExplainResult; suggestions:IndexSuggestion[]; analysis:PlanAnalysis }
export interface PerfQueryStats { source:string; count:number; errors:number; avgMs:number; p95Ms:number; maxMs:number; slowestSql:string; note:string }
export interface PerfAnalysis { stats:PerfStats; bottlenecks:PerfBottleneck[]; queryStats:PerfQueryStats; capabilities:string[] }
export interface UpdateInfo { currentVersion:string; latestVersion:string; updateAvailable:boolean; releaseUrl:string; downloadUrl:string; releaseName:string; publishedAt:string; checked:boolean; message:string }

// Phase 15 open-core: edition status. Community is the default and
// the fallback for any missing/invalid/expired licence.
export interface EditionStatus {
  edition: string; licensed: boolean; licensee?: string; licenseId?: string;
  seats?: number; issuedAt?: string; expiresAt?: string; features?: string[];
  expired?: boolean; keyConfigured: boolean; message?: string;
}

// Audit Export & Compliance (Professional feature "audit-export",
// pro/auditexport). Status/preview counts are licence-free; verify
// and export require a Professional licence (AppError code
// professional_required). The audit log itself stays Community-free.
export interface AuditExportFilter { from?:string; to?:string; profileName?:string; actor?:string; kind?:string }
export interface AuditExportStatus { entitled:boolean; edition:string; totalEntries:number; chainedEntries:number; preChainEntries:number; chainValid:boolean; chainMessage:string; truncated?:boolean }
export interface AuditExportPreview { entitled:boolean; totalEntries:number; matchingEntries:number; chainedEntries:number; preChainEntries:number; truncated?:boolean }
export interface AuditChainVerification { total:number; chained:number; preChain:number; valid:boolean; brokenEntryId?:number; message:string; truncated?:boolean }
export interface AuditExportFile { name:string; content:string }
export interface AuditExportResult { files:AuditExportFile[]; entryCount:number; manifestHash:string; chainValid:boolean; chainMessage:string }
export interface AuditExportPolicy { enabled:boolean; frequency:string; retentionDays:number; redactLiterals:boolean; lastRunAt?:string }
export interface AuditExportRunResult { ran:boolean; reason?:string; directory?:string; entryCount?:number; pruned?:number; lastRunAt?:string }



// --- Phase 8 power tools ---
export interface DataDiffRequest { sourceSession:string; sourceTable:string; targetSession:string; targetTable:string; limit:number }
export interface DiffRow { kind:string; key:KeyValue[]; changes?:{column:string;old:Cell;new:Cell}[]; row?:Cell[] }
export interface DataDiffResult { columns:string[]; keyColumns:string[]; added:number; removed:number; changed:number; unchanged:number; sourceScanned:number; targetScanned:number; truncated:boolean; rows:DiffRow[]; durationMs:number }
export interface SyncPreview { token:string; statements:string[]; inserts:number; updates:number; deletes:number }
export interface MigrationResult { files:{filename:string;content:string}[]; notes:string[] }
export interface MaskRule { column:string; rule:string }
export interface AnonymizeRequest { sourceSession:string; sourceTable:string; targetSession:string; targetTable:string; createTable:boolean; rules:MaskRule[]; seed:number; limit:number; jobId:string }
export interface AnonymizePreview { columns:string[]; before:Cell[][]; after:string[][]; rules:MaskRule[] }
export interface ExportSchedule { id:number; name:string; profileId:number; table:string; query:string; format:string; folder:string; frequency:string; timeOfDay:string; weekday:number; enabled:boolean; lastRunAt:string; lastStatus:string; nextRunAt:string; createdAt:string }
export interface ScheduleRun { id:number; scheduleId:number; startedAt:string; status:string; detail:string; path:string }
export interface HistoryAnalytics { totalRuns:number; totalErrors:number; mostRun:{sql:string;runs:number;avgMs:number;maxMs:number;lastRunAt:string;profileId:number}[]; slowest:{sql:string;runs:number;avgMs:number;maxMs:number;lastRunAt:string;profileId:number}[]; perDay:{day:string;runs:number}[]; perProfile:{profileId:number;runs:number;avgMs:number;errors:number}[] }
export interface RowBookmark { id:number; profileId:number; table:string; key:KeyValue[]; label:string; createdAt:string }

// --- Group C: schema snapshots + advanced query workspace ---
export interface SchemaSnapshotMeta { id:number; profileId:number; profileName:string; name:string; driver:string; database:string; hash:string; tableCount:number; columnCount:number; createdAt:string; importedFrom?:string }
export interface SchemaSnapshot { meta:SchemaSnapshotMeta; tables:TableDetail[] }
export interface QueryParameter { name:string; type:string; defaultValue:string; label?:string }
export interface QueryPreset { id:number; name:string; sql:string; profileId:number; tags:string[]; parameters:QueryParameter[]; bookmarked:boolean; template:boolean; createdAt:string; updatedAt:string }
export interface RenderPresetRequest { sql:string; parameters:QueryParameter[]; values:Record<string,string> }
export interface RenderedQuery { sql:string; parameters:QueryParameter[] }
export interface PlanLine { depth:number; label:string; detail:string; cost:number; rows:number; warning:boolean; status:string }
export interface PlanComparison { a:ExplainResult; b:ExplainResult; linesA:PlanLine[]; linesB:PlanLine[]; totalCostA:number; totalCostB:number; summary:string }
export interface ExecutionTimeline { entries:HistoryEntry[]; totalRuns:number; errors:number; avgMs:number; maxMs:number; p95Ms:number }

// --- Phase 9: Explore (search/quality/docs/notebook/format/geo/vector/
// git sync/Redis/Mongo/data files/perf/grants) ---

export interface GlobalSearchRequest { sessionId:string; term:string; limitPerTable:number; jobId:string }
export interface GlobalSearchHit { table:string; column:string; rowKey:KeyValue[]; value:string }
export interface GlobalSearchTable { table:string; hits:GlobalSearchHit[]; truncated:boolean }
export interface AttachedDB { alias:string; path:string }
export interface FederatedSource { profileId:number; table:string; sql:string }
export interface FederatedJoinRequest { left:FederatedSource; right:FederatedSource; leftKey:string; rightKey:string; joinType:string; cap:number; jobId:string }
export interface FederatedJoinResult { columns:string[]; rows:Cell[][]; leftRows:number; rightRows:number; truncated:boolean; durationMs:number; note:string }
export interface GlobalSearchResult { term:string; tables:GlobalSearchTable[]; totalHits:number; tablesScanned:number; tablesSkipped:number; columnsScanned:number; truncated:boolean; note:string; durationMs:number; routedTo?:string; routingNote?:string }
export interface QualityColumn { column:string; type:string; notNull:boolean; nullCount:number; nullPct:number; emptyCount:number; invalidCount:number; patternKind:string; sampledCount:number; flags:string[] }
export interface QualityOrphan { fromColumn:string; toTable:string; toColumn:string; orphans:number; checked:number }
export interface QualityReport { table:string; rowCount:number; columns:QualityColumn[]; orphans:QualityOrphan[]; duplicateGroups:number; duplicateRows:number; method:string; durationMs:number }
export interface SchemaDoc { format:string; filename:string; content:string; tableCount:number }
export interface NotebookCell { id:string; kind:string; source:string; chartType?:string }
export interface Notebook { version:number; title:string; cells:NotebookCell[] }
export interface NotebookCellResult { cellId:string; columns:string[]; rows:Cell[][]; error?:string }
export interface LintWarning { rule:string; message:string; severity:string; position:number }
export interface FormatLintResult { formatted:string; warnings:LintWarning[] }
export interface GeoPoint { x:number; y:number }
export interface GeoGeometry { type:string; rings:GeoPoint[][]; parts:number }
export interface GeoRow { rowKey:KeyValue[]; geometry:GeoGeometry; raw:string }
export interface GeoBBox { minX:number; minY:number; maxX:number; maxY:number }
export interface GeoPreview { table:string; column:string; rows:GeoRow[]; bbox?:GeoBBox; scanned:number; skipped:number; method:string }
export interface VectorSimilarityRequest { sessionId:string; table:string; column:string; queryVector:string; referenceKey:KeyValue[]; metric:string; limit:number }
export interface VectorMatch { rowKey:KeyValue[]; distance:number; preview:string }
export interface VectorSimilarityResult { table:string; column:string; metric:string; dimensions:number; matches:VectorMatch[]; rowsScanned:number; skipped:number; truncated:boolean; method:string; durationMs:number }
export interface GitSyncStatus { dir:string; isRepo:boolean; branch:string; remote:string; dirty:boolean; changedFiles:string[]; ahead:number; behind:number; sqlFiles:number; detail:string }
export interface GitSyncResult { ok:boolean; message:string; files:string[]; count:number }
export interface RedisKeyInfo { key:string; type:string; ttlSeconds:number }
export interface RedisScanResult { keys:RedisKeyInfo[]; nextCursor:number; pattern:string; database:number }
export interface RedisEntry { field:string; value:string; score:number }
export interface RedisKeyDetail { key:string; type:string; exists:boolean; ttlSeconds:number; value:string; entries:RedisEntry[]; size:number; truncated:boolean; note:string }
export interface RedisMutationResult { ok:boolean; key:string; affected:number; message:string }
export interface MongoCollectionInfo { name:string; type:string; estimatedDocs:number }
export interface MongoFindResult { collection:string; documents:string[]; count:number; limit:number; truncated:boolean }
export interface MongoMutationResult { ok:boolean; collection:string; affected:number; insertedId:string; message:string }
export interface DataFileColumn { name:string; type:string }
export interface DataFileResult { profileId:number; profile:Profile; sourcePath:string; tempDbPath:string; table:string; rowCount:number; columns:DataFileColumn[]; format:string; truncated:boolean; note:string }
export interface PerfTableSize { table:string; rows:number; sizeBytes:number; indexBytes:number }
export interface PerfSlowQuery { sql:string; calls:number; avgMs:number; totalMs:number; source:string }
export interface PerfLongQuery { id:string; user:string; database:string; state:string; sql:string; durationSec:number; waitEvent:string }
export interface PerfPoolStatus { open:number; inUse:number; idle:number; waitCount:number; waitDurationMs:number; maxOpen:number; serverMaxConns:number; note:string }
export interface PerfDeadlocks { available:boolean; count:number; source:string; note:string }
export interface PerfSizePoint { capturedAt:string; databaseSizeBytes:number; tables:PerfTableSize[] }
export interface PerfHealthCategory { id:string; label:string; status:string; score:number; evidence:string[] }
export interface PerfHealth { score:number; formula:string; categories:PerfHealthCategory[] }
export interface PerfStats { driver:string; serverVersion:string; database:string; databaseSizeBytes:number; tableSizes:PerfTableSize[]; activeConnections:number; uptimeSec:number; cacheHitRatio:number; slowQueries:PerfSlowQuery[]; notes:string[]; durationMs:number; longRunning:PerfLongQuery[]; longQueryThresholdSec:number; pool:PerfPoolStatus; deadlocks:PerfDeadlocks; sizeHistory:PerfSizePoint[]; snapshotNote:string; health:PerfHealth }
export interface UserGrants { name:string; host:string; roles:string[]; grants:string[] }
export interface UsersGrantsResult { supported:boolean; driver:string; note:string; users:UserGrants[] }

// --- v0.8.0: SSH key passphrase, query-result diff, visual builder ---
export interface SSHKeyInfo { path:string; exists:boolean; valid:boolean; encrypted:boolean; message:string }
export interface QueryDiffRequest { sourceSession:string; sourceSql:string; targetSession:string; targetSql:string; keyColumns:string[]; limit:number }
// DiffRow kind: added = in SOURCE only, removed = in TARGET only,
// changed = same key, changes old=target new=source.
export interface QueryDiffResult { columns:string[]; keyColumns:string[]; sourceColumns:string[]; targetColumns:string[]; added:number; removed:number; changed:number; unchanged:number; sourceScanned:number; targetScanned:number; truncated:boolean; rows:DiffRow[]; durationMs:number }
export interface QBValue { kind:string; value:string } // text|number|bool|null
export interface QBColumn { table:string; column:string; alias:string; aggregate:string }
export interface QBJoin { type:string; schema:string; table:string; alias:string; leftTable:string; leftColumn:string; operator:string; rightTable:string; rightColumn:string }
export interface QBCondition { table:string; column:string; aggregate:string; operator:string; value:QBValue; value2:QBValue; values:QBValue[]; connector:string }
export interface QBOrder { table:string; column:string; aggregate:string; desc:boolean }
export interface QueryBuilderRequest { dialect:string; schema:string; table:string; tableAlias:string; distinct:boolean; columns:QBColumn[]; joins:QBJoin[]; where:QBCondition[]; groupBy:QBColumn[]; having:QBCondition[]; orderBy:QBOrder[]; limit:number; offset:number }
export interface QueryBuilderResult { dialect:string; sql:string; parameterizedSql:string; params:QBValue[] }

// --- Plugins (declarative JSON manifests; see docs/PLUGINS.md) ---
export interface PluginInfo { id:string; name:string; version:string; type:string; author:string; description:string; enabled:boolean; error?:string; format?:string; extension?:string; locale?:string; localeName?:string; dark?:boolean; tokens?:Record<string,string> }
export interface PluginList { dir:string; plugins:PluginInfo[] }

// --- Studio Phase 2/3 contract ---
export interface PoolStatus { supported:boolean; driver:string; open:number; inUse:number; idle:number; waitCount:number; waitDurationMs:number; maxOpen:number; note:string }
export interface RoutineInfo { name:string; kind:string; schema:string; table?:string; returnType?:string; language?:string }
export interface RoutinesResult { supported:boolean; driver:string; note:string; routines:RoutineInfo[] }
export interface ObjectProperties { detail:TableDetail; sizeBytes:number; sizeNote:string }
export interface ParamValue { name:string; position:number; type:string; value:string; isNull:boolean }
export interface TxState { active:boolean; sessionId:string; tabId:string; profileId:number; profileName:string; driver:string; readOnly:boolean; startedAt?:string; statements:number; note:string }
export interface Api {
  ListProfiles(): Promise<Profile[]>;
  SaveProfile(p: Profile): Promise<Profile>;
  DeleteProfile(id: number): Promise<void>;
  TestConnection(p: Profile): Promise<TestResult>;
  ConnectProfile(id: number): Promise<SessionInfo>;
  Disconnect(sessionId: string): Promise<void>;
  PingSession(sessionId: string): Promise<void>;
  ReconnectSession(sessionId: string): Promise<SessionInfo>;
  RecoveryNote(): Promise<string>;
  ListTables(sessionId: string): Promise<TableInfo[]>;
  DescribeTable(sessionId: string, table: string): Promise<TableDetail>;
  FetchPage(sessionId: string, req: PageRequest): Promise<Page>;
  RunQuery(sessionId: string, sql: string): Promise<QueryResult>;
  ListHistory(limit: number): Promise<HistoryEntry[]>;
  ParseConnectionURL(rawURL: string): Promise<ProfileDraft>;
  PickSQLiteFile(): Promise<string>;
  PreviewChanges(sessionId: string, cs: ChangeSet): Promise<ChangePreview>;
  ApplyChanges(sessionId: string, cs: ChangeSet): Promise<ApplyResult>;
  ClassifyQuery(sessionId: string, sql: string): Promise<ClassifyResult>;
  FetchRowDetail(sessionId: string, table: string, key: KeyValue[]): Promise<RowDetail>;
  InsertSQLForRow(sessionId: string, table: string, values: KeyValue[]): Promise<string>;
  ReferencedBy(sessionId: string, table: string, key: KeyValue[]): Promise<ReferencedBy[]>;
  ListAudit(limit: number): Promise<AuditEntry[]>;
  GetUIState(): Promise<UIState>;
  SetUIState(state: UIState): Promise<void>;
  SecretStoreInfo(): Promise<SecretStoreInfo>;
  RunQueryTab(sessionId:string,tabId:string,sql:string):Promise<StatementResult[]>;
  // Studio Phase 2/3
  SetProfileFavourite(id:number,favourite:boolean):Promise<Profile>;
  DuplicateProfile(id:number):Promise<Profile>;
  GetPoolStatus(sessionId:string):Promise<PoolStatus>;
  ListRoutines(sessionId:string):Promise<RoutinesResult>;
  GetObjectProperties(sessionId:string,table:string):Promise<ObjectProperties>;
  DetectStatementParameters(sql:string):Promise<QueryParameter[]>;
  RunQueryTabParams(sessionId:string,tabId:string,sql:string,params:ParamValue[],timeoutSec:number):Promise<StatementResult[]>;
  BeginTransaction(sessionId:string,tabId:string):Promise<TxState>;
  CommitTransaction(sessionId:string,tabId:string):Promise<TxState>;
  RollbackTransaction(sessionId:string,tabId:string):Promise<TxState>;
  GetTransactionState(sessionId:string,tabId:string):Promise<TxState>;
  SplitSQL(sessionId:string,sql:string):Promise<SplitSpan[]>;
  CancelQuery(tabId:string):Promise<void>;
  ListSavedQueries():Promise<SavedQuery[]>;
  SaveSavedQuery(q:SavedQuery):Promise<SavedQuery>;
  DeleteSavedQuery(id:number):Promise<void>;
  SearchHistory(query:string,limit:number):Promise<HistoryEntry[]>;
  GetSettings():Promise<Settings>;
  SaveSettings(s:Settings):Promise<void>;
  GetQueryTabs():Promise<QueryTab[]>;
  SaveQueryTabs(tabs:QueryTab[]):Promise<void>;
  ExportData(sessionId:string,req:ExportRequest):Promise<ExportResult>;
  CancelJob(jobId:string):Promise<void>;
  GenerateCode(sessionId:string,table:string,target:string):Promise<string>;
  ColumnStats(sessionId:string,table:string,column:string):Promise<ColumnStats>;
  BackupDatabase(sessionId:string,jobId:string):Promise<BackupResult>;
  PickCSVFile():Promise<string>;
  PreviewCSV(filePath:string):Promise<CSVPreview>;
  ImportCSV(sessionId:string,req:ImportCSVRequest):Promise<ImportCSVResult>;
  GetERD(sessionId:string):Promise<ERDResult>;
  CompareSchemas(sessionA:string,sessionB:string):Promise<SchemaCompareResult>;
  ExplainQuery(sessionId:string,sql:string,analyze:boolean):Promise<ExplainResult>;
  PreviewFakeRows(req:FakeRequest):Promise<FakePreview>;
  GenerateFakeRows(req:FakeRequest):Promise<FakeResult>;
  CancelFakeGeneration():Promise<void>;
  GetAISettings():Promise<AISettings>;
  SaveAISettings(req:SaveAISettingsRequest):Promise<AISettings>;
  AskAI(req:AIRequest):Promise<AIResponse>;
  ValidateJSON(text:string):Promise<ValidateJSONResult>;
  PreviewDDL(sessionId:string,req:DDLRequest):Promise<DDLPreview>;
  ApplyDDL(sessionId:string,req:DDLRequest):Promise<DDLResult>;
  // Studio Phase 4 Schema Designer
  LoadDiagram(sessionId:string):Promise<Diagram>;
  PreviewDiagramDraft(sessionId:string,diagram:Diagram):Promise<DraftPreview>;
  ApplyDiagramDraft(sessionId:string,req:DraftApplyRequest):Promise<DraftApplyResult>;
  GenerateDiagramSQL(diagram:Diagram,dialect:string):Promise<DiagramSQL>;
  SaveDiagram(diagram:Diagram):Promise<Diagram>;
  ListDiagrams(profileId:number):Promise<SavedDiagram[]>;
  GetDiagram(id:number):Promise<Diagram>;
  DeleteDiagram(id:number):Promise<void>;
  // Studio Phases 5/6 comparison + migration studio
  CompareStudio(req:StudioCompareRequest):Promise<StudioCompareResult>;
  SaveComparison(name:string,req:StudioCompareRequest):Promise<SavedComparison>;
  ListComparisons():Promise<SavedComparison[]>;
  DeleteComparison(id:number):Promise<void>;
  ComparisonReportHTML(req:StudioCompareRequest):Promise<{filename:string;html:string}>;
  GenerateMigrationPlan(req:GeneratePlanRequest):Promise<MigrationPlan>;
  SaveMigrationPlan(req:GeneratePlanRequest):Promise<SavedMigration>;
  ListMigrations():Promise<SavedMigration[]>;
  GetMigration(id:number):Promise<SavedMigration>;
  DeleteMigration(id:number):Promise<void>;
  ListMigrationRuns(migrationId:number):Promise<MigrationRun[]>;
  DriverSupportMatrix():Promise<DriverSupport[]>;
  ExportMigrationFiles(id:number,folder:string):Promise<{folder:string;files:string[]}>;
  ValidateMigration(id:number,sessionId:string):Promise<MigrationValidation>;
  ExecuteMigration(req:ExecuteMigrationRequest):Promise<MigrationRun>;
  PickImportFile():Promise<string>;
  PreviewImport(filePath:string,format:string,sheet:string):Promise<CSVPreview>;
  ImportData(sessionId:string,req:ImportCSVRequest):Promise<ImportCSVResult>;
  PreviewImportPlan(sessionId:string,req:ImportCSVRequest):Promise<ImportPlanPreview>;
  PickRestoreFile():Promise<string>;
  PreviewRestore(sessionId:string,filePath:string):Promise<RestorePreview>;
  RestoreDatabase(sessionId:string,req:RestoreRequest):Promise<RestoreResult>;
  AnalyzeIndexes(sessionId:string,table:string):Promise<IndexAnalysis>;
  ExplainWithAdvice(sessionId:string,sql:string,analyze:boolean):Promise<ExplainAdvice>;
  CheckForUpdates(manual:boolean):Promise<UpdateInfo>;
  GetAppVersion():Promise<string>;
  GetEditionStatus():Promise<EditionStatus>;
  ImportLicense(content:string):Promise<EditionStatus>;
  RemoveLicense():Promise<EditionStatus>;
  GetAuditExportStatus():Promise<AuditExportStatus>;
  PreviewAuditExport(filter:AuditExportFilter):Promise<AuditExportPreview>;
  VerifyAuditChain():Promise<AuditChainVerification>;
  ExportAuditCompliance(filter:AuditExportFilter,redactLiterals:boolean):Promise<AuditExportResult>;
  GetAuditExportPolicy():Promise<AuditExportPolicy>;
  SetAuditExportPolicy(policy:AuditExportPolicy):Promise<AuditExportPolicy>;
  RunDueAuditExport():Promise<AuditExportRunResult>;
  DataDiff(req:DataDiffRequest):Promise<DataDiffResult>;
  PreviewDataSync(req:DataDiffRequest):Promise<SyncPreview>;
  ApplyDataSync(token:string):Promise<{applied:number}>;
  GenerateMigration(req:{sessionA:string;sessionB:string;format:string;name:string}):Promise<MigrationResult>;
  SaveTextFile(filename:string,content:string):Promise<string>;
  ExportERD(sessionId:string,dark:boolean):Promise<{svg:string;width:number;height:number;filename:string}>;
  PreviewAnonymize(req:AnonymizeRequest):Promise<AnonymizePreview>;
  ApplyAnonymize(req:AnonymizeRequest):Promise<{copied:number}>;
  ListSchedules():Promise<ExportSchedule[]>;
  SaveSchedule(sc:ExportSchedule):Promise<ExportSchedule>;
  DeleteSchedule(id:number):Promise<void>;
  ListScheduleRuns(id:number):Promise<ScheduleRun[]>;
  RunScheduleNow(id:number):Promise<ScheduleRun>;
  PickExportFolder():Promise<string>;
  HistoryAnalytics():Promise<HistoryAnalytics>;
  ClearHistory():Promise<void>;
  ListBookmarks(profileId:number):Promise<RowBookmark[]>;
  AddBookmark(b:RowBookmark):Promise<RowBookmark>;
  DeleteBookmark(id:number):Promise<void>;
  // Group C
  CaptureSchemaSnapshot(sessionId:string,name:string):Promise<SchemaSnapshotMeta>;
  ListSchemaSnapshots(profileId:number):Promise<SchemaSnapshotMeta[]>;
  GetSchemaSnapshot(id:number):Promise<SchemaSnapshot>;
  DeleteSchemaSnapshot(id:number):Promise<void>;
  RenameSchemaSnapshot(id:number,name:string):Promise<void>;
  DiffSchemaSnapshots(sourceId:number,targetId:number):Promise<SchemaCompareResult>;
  SnapshotMigration(req:{sourceId:number;targetId:number;format:string;name:string}):Promise<MigrationResult>;
  ExportSchemaSnapshot(id:number):Promise<string>;
  ImportSchemaSnapshotJSON(text:string,profileId:number):Promise<SchemaSnapshotMeta>;
  PickSnapshotFile():Promise<string>;
  ImportSchemaSnapshotFile(path:string,profileId:number):Promise<SchemaSnapshotMeta>;
  ListQueryPresets():Promise<QueryPreset[]>;
  SaveQueryPreset(preset:QueryPreset):Promise<QueryPreset>;
  DeleteQueryPreset(id:number):Promise<void>;
  DetectQueryParameters(sql:string):Promise<QueryParameter[]>;
  RenderQueryPreset(req:RenderPresetRequest):Promise<RenderedQuery>;
  CompareQueryPlans(sessionId:string,sqlA:string,sqlB:string):Promise<PlanComparison>;
  ExecutionTimeline(profileId:number,limit:number):Promise<ExecutionTimeline>;
  // Phase 9 Explore
  GlobalSearch(req:GlobalSearchRequest):Promise<GlobalSearchResult>;
  CrossAttach(sessionId:string,path:string,alias:string):Promise<AttachedDB[]>;
  CrossDetach(sessionId:string,alias:string):Promise<AttachedDB[]>;
  CrossListAttached(sessionId:string):Promise<AttachedDB[]>;
  CrossListTables(sessionId:string,alias:string):Promise<TableInfo[]>;
  CrossRunQuery(sessionId:string,sql:string):Promise<QueryResult>;
  FederatedJoin(req:FederatedJoinRequest):Promise<FederatedJoinResult>;
  CrossExportJoin(req:FederatedJoinRequest,format:string):Promise<string>;
  RunQualityChecks(sessionId:string,table:string):Promise<QualityReport>;
  ExportQualityReport(report:QualityReport,format:string):Promise<string>;
  GenerateSchemaDoc(sessionId:string,format:string):Promise<SchemaDoc>;
  SaveNotebookFile(path:string,nb:Notebook):Promise<string>;
  LoadNotebookFile(path:string):Promise<Notebook>;
  ExportNotebookHTML(nb:Notebook,results:NotebookCellResult[]):Promise<string>;
  FormatAndLint(sql:string):Promise<FormatLintResult>;
  GetGeoPreview(sessionId:string,table:string,column:string,limit:number):Promise<GeoPreview>;
  VectorSimilarity(req:VectorSimilarityRequest):Promise<VectorSimilarityResult>;
  GitSyncStatus(dir:string):Promise<GitSyncStatus>;
  GitSyncInit(dir:string,remote:string):Promise<GitSyncResult>;
  GitSyncPull(dir:string):Promise<GitSyncResult>;
  GitSyncPush(dir:string,message:string):Promise<GitSyncResult>;
  ExportSavedQueriesToDir(dir:string):Promise<GitSyncResult>;
  ImportSavedQueriesFromDir(dir:string):Promise<GitSyncResult>;
  RedisScan(profileId:number,pattern:string,cursor:number,count:number):Promise<RedisScanResult>;
  RedisGetKey(profileId:number,key:string):Promise<RedisKeyDetail>;
  RedisSetString(profileId:number,key:string,value:string,confirm:boolean):Promise<RedisMutationResult>;
  RedisDeleteKey(profileId:number,key:string,confirm:boolean):Promise<RedisMutationResult>;
  RedisSetTTL(profileId:number,key:string,ttlSeconds:number,confirm:boolean):Promise<RedisMutationResult>;
  MongoListCollections(profileId:number):Promise<MongoCollectionInfo[]>;
  MongoFind(profileId:number,collection:string,filterJSON:string,limit:number):Promise<MongoFindResult>;
  MongoInsertDocument(profileId:number,collection:string,docJSON:string,confirm:boolean):Promise<MongoMutationResult>;
  MongoUpdateDocument(profileId:number,collection:string,idJSON:string,docJSON:string,confirm:boolean):Promise<MongoMutationResult>;
  MongoDeleteDocument(profileId:number,collection:string,idJSON:string,confirm:boolean):Promise<MongoMutationResult>;
  PickDataFile():Promise<string>;
  OpenDataFile(path:string):Promise<DataFileResult>;
  GetPerfStats(sessionId:string):Promise<PerfStats>;
  GetPerfAnalysis(sessionId:string):Promise<PerfAnalysis>;
  // Studio Phase 11 Backup & Restore
  PickBackupFolder():Promise<string>;
  CreateBackup(sessionId:string,req:BackupCreateRequest):Promise<BackupEntry>;
  ListBackups():Promise<BackupEntry[]>;
  VerifyBackup(id:number,passphrase:string,restoreTest:boolean):Promise<BackupVerifyResult>;
  CompareBackups(idA:number,idB:number):Promise<BackupComparison>;
  DeleteBackup(id:number,confirmText:string):Promise<void>;
  PreviewBackupRestore(sessionId:string,id:number):Promise<RestorePreview>;
  RestoreBackupIntoSession(sessionId:string,id:number,passphrase:string,confirmText:string,extraConfirm:boolean):Promise<RestoreResult>;
  RestoreBackupToNewDB(id:number,passphrase:string,destPath:string,confirmText:string):Promise<RestoreResult>;
  ListBackupJobs():Promise<BackupJob[]>;
  SaveBackupJob(job:BackupJob):Promise<BackupJob>;
  DeleteBackupJob(id:number):Promise<void>;
  RunBackupJobNow(id:number):Promise<BackupEntry>;
  PreviewRetention(jobId:number):Promise<RetentionPreview>;
  ApplyRetentionNow(jobId:number,confirmText:string):Promise<number>;
  // Studio Phase 12 Projects
  PickProjectFolder():Promise<string>;
  CreateProject(dir:string,name:string,sessionId:string):Promise<ProjectInfo>;
  OpenProject(dir:string):Promise<ProjectInfo>;
  SaveProjectConfig(dir:string,cfg:ProjectConfig):Promise<ProjectInfo>;
  ListRecentProjects():Promise<RecentProject[]>;
  ForgetRecentProject(path:string):Promise<void>;
  ProjectGitStatus(dir:string):Promise<ProjectGitStatus>;
  ExportProjectArtifacts(dir:string,sessionId:string):Promise<ProjectExportResult>;

  // Studio Phases 9+10 Data Engineering + Testing
  ListPipelines():Promise<Pipeline[]>;
  SavePipeline(p:Pipeline):Promise<Pipeline>;
  DeletePipeline(id:number):Promise<void>;
  ListPipelineRuns(pipelineId:number):Promise<PipelineRun[]>;
  PreviewPipeline(p:Pipeline,sourceSessionId:string,targetSessionId:string):Promise<PipelinePreview>;
  RunPipeline(jobId:string,p:Pipeline,sourceSessionId:string,targetSessionId:string,confirm:boolean):Promise<PipelineRun>;
  PausePipeline(jobId:string,paused:boolean):Promise<void>;
  RetryPipelineBatch(runId:number,batchIndex:number,targetSessionId:string,confirm:boolean):Promise<PipelineRun>;
  ExportPipelineToProject(projectDir:string,p:Pipeline):Promise<string>;
  ImportPipelineFromProject(path:string):Promise<Pipeline>;
  PickPipelineFile():Promise<string>;
  ListTestSuites():Promise<TestSuite[]>;
  SaveTestSuite(suite:TestSuite):Promise<TestSuite>;
  DeleteTestSuite(id:number):Promise<void>;
  ListTestReports(suiteId:number):Promise<TestReport[]>;
  RunTestSuite(sessionId:string,suite:TestSuite):Promise<TestReport>;
  ExportTestReport(report:TestReport,format:string):Promise<string>;
  ExportTestSuiteToProject(projectDir:string,suite:TestSuite):Promise<string>;
  ImportTestSuiteFromProject(path:string):Promise<TestSuite>;
  PreviewSeed(sessionId:string,seed:SeedProfile):Promise<FakePreview>;
  InsertSeed(sessionId:string,seed:SeedProfile,confirm:boolean):Promise<FakeResult>;


  ListUsersGrants(sessionId:string):Promise<UsersGrantsResult>;
  // v0.8.0
  InspectSSHKey(path:string):Promise<SSHKeyInfo>;
  ClearSSHKeyPassphrase(profileId:number):Promise<Profile>;
  DiffQueryResults(req:QueryDiffRequest):Promise<QueryDiffResult>;
  BuildVisualQuery(req:QueryBuilderRequest):Promise<QueryBuilderResult>;
  BuildVisualQueryForSession(sessionId:string,req:QueryBuilderRequest):Promise<QueryBuilderResult>;
  // Plugins
  ListPlugins():Promise<PluginList>;
  InstallPlugin(sourcePath:string):Promise<PluginInfo>;
  PickPluginZip():Promise<string>;
  PickPluginFolder():Promise<string>;
  SetPluginEnabled(id:string,enabled:boolean):Promise<void>;
  RemovePlugin(id:string):Promise<void>;
  OpenPluginsFolder():Promise<string>;
}

declare global {
  interface Window {
    go?: { app?: { App?: Api } };
    // Wails runtime bridge (absent in the browser mock). The backend emits
    // a "file-drop" event carrying string[] paths when files are dropped
    // onto the window.
    runtime?: {
      EventsOn?: (
        eventName: string,
        callback: (...data: unknown[]) => void,
      ) => (() => void) | void;
    };
  }
}

export const isWails = (): boolean => Boolean(window.go?.app?.App);

// --- Browser mock (sample data mirroring ui-preview.html) ---

const cell = (value: string, kind = 'text'): Cell => ({ kind, value });
const nullCell: Cell = { kind: 'null', value: '' };

interface MockTable {
  columns: ColumnInfo[];
  rows: Cell[][];
  type?: string; // 'table' (default) | 'view'
  editable?: boolean;
  editReason?: string;
  keyColumns?: string[];
}

const mockTables: Record<string, MockTable> = {
  users: {
    columns: [
      { name: 'id', type: 'INTEGER', notNull: false, hasDefault: false, pk: true },
      { name: 'name', type: 'TEXT', notNull: true, hasDefault: false, pk: false },
      { name: 'phone', type: 'TEXT', notNull: false, hasDefault: false, pk: false },
      { name: 'city', type: 'TEXT', notNull: false, hasDefault: false, pk: false },
      { name: 'status', type: 'TEXT', notNull: false, hasDefault: true, defaultValue: "'active'", pk: false },
      { name: 'is_active', type: 'BOOLEAN', notNull: false, hasDefault: true, defaultValue: 'true', pk: false },
      { name: 'created_at', type: 'DATE', notNull: false, hasDefault: false, pk: false },
      { name: 'bio', type: 'TEXT', notNull: false, hasDefault: false, pk: false },
      { name: 'metadata', type: 'JSON', notNull: false, hasDefault: false, pk: false },
    ],
    rows: [
      [cell('1', 'int'), cell('Arkar Yan'), cell('09-777-123456'), cell('Yangon'), cell('active'),
        cell('true', 'bool'), cell('2024-01-15', 'date'),
        cell('Builds AtuThin (atuthin.com) and Easy Zay. ' +
          'Works on Laravel / Inertia, Flutter, React and Go tools, mostly for Myanmar learners and small shops. ' +
          'Prefers shipping small verified batches to main, checking the live site on a phone, and keeping production read-only.'),
        cell('{"role":"admin","locale":"my","beta":true}', 'json')],
      [cell('2', 'int'), cell('Thiri Nanda'), cell('09-420-987654'), cell('Mandalay'), cell('active'),
        cell('true', 'bool'), cell('2024-03-02', 'date'), cell('Teacher'), cell('{"role":"teacher"}', 'json')],
      [cell('3', 'int'), cell('Ko Zaw'), nullCell, cell('Naypyidaw'), cell('pending'),
        cell('false', 'bool'), cell('2025-06-20', 'date'), nullCell, nullCell],
      [cell('4', 'int'), cell('May Thu'), cell(''), cell('Yangon'), cell('active'),
        cell('true', 'bool'), cell('2025-11-08', 'date'), cell(''), cell('{}', 'json')],
    ],
  },
  orders: {
    columns: [
      { name: 'id', type: 'INTEGER', notNull: false, hasDefault: false, pk: true },
      { name: 'user_id', type: 'INTEGER', notNull: true, hasDefault: false, pk: false },
      { name: 'total', type: 'INTEGER', notNull: true, hasDefault: false, pk: false },
      { name: 'status', type: 'TEXT', notNull: false, hasDefault: true, defaultValue: "'pending'", pk: false },
      { name: 'created_at', type: 'TIMESTAMP', notNull: false, hasDefault: false, pk: false },
    ],
    rows: [
      [cell('10241', 'int'), cell('1', 'int'), cell('45000', 'int'), cell('completed'), cell('2026-12-11 09:30:00', 'date')],
      [cell('10242', 'int'), cell('2', 'int'), cell('128500', 'int'), cell('pending'), cell('2026-12-11 10:05:00', 'date')],
      [cell('10243', 'int'), cell('1', 'int'), cell('12000', 'int'), cell('completed'), cell('2026-12-10 18:42:00', 'date')],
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
  order_items: {
    columns: [
      { name: 'id', type: 'INTEGER', notNull: false, hasDefault: false, pk: true },
      { name: 'order_id', type: 'INTEGER', notNull: true, hasDefault: false, pk: false },
      { name: 'product_id', type: 'INTEGER', notNull: true, hasDefault: false, pk: false },
      { name: 'qty', type: 'INTEGER', notNull: true, hasDefault: true, defaultValue: '1', pk: false },
      { name: 'unit_price', type: 'INTEGER', notNull: true, hasDefault: false, pk: false },
    ],
    rows: [
      [cell('1', 'int'), cell('10241', 'int'), cell('501', 'int'), cell('1', 'int'), cell('35000', 'int')],
      [cell('2', 'int'), cell('10241', 'int'), cell('503', 'int'), cell('2', 'int'), cell('6000', 'int')],
    ],
  },
  reviews: {
    columns: [
      { name: 'id', type: 'INTEGER', notNull: false, hasDefault: false, pk: true },
      { name: 'user_id', type: 'INTEGER', notNull: true, hasDefault: false, pk: false },
      { name: 'product_id', type: 'INTEGER', notNull: true, hasDefault: false, pk: false },
      { name: 'rating', type: 'INTEGER', notNull: true, hasDefault: false, pk: false },
      { name: 'body', type: 'TEXT', notNull: false, hasDefault: false, pk: false },
    ],
    rows: [
      [cell('1', 'int'), cell('1', 'int'), cell('501', 'int'), cell('5', 'int'), cell('Great sound')],
    ],
  },
  // PK-less view: demos the not-editable state (no key identifies a row).
  daily_sales: {
    type: 'view',
    editable: false,
    editReason: 'View with no primary key — rows cannot be edited safely',
    keyColumns: [],
    columns: [
      { name: 'day', type: 'DATE', notNull: false, hasDefault: false, pk: false },
      { name: 'orders', type: 'INTEGER', notNull: false, hasDefault: false, pk: false },
      { name: 'revenue', type: 'INTEGER', notNull: false, hasDefault: false, pk: false },
    ],
    rows: [
      [cell('2026-12-11', 'date'), cell('1284', 'int'), cell('18420000', 'int')],
      [cell('2026-12-10', 'date'), cell('1102', 'int'), cell('15930500', 'int')],
    ],
  },
};

// Mock foreign keys: table -> FKs declared on it.
const mockForeignKeys: Record<string, FKInfo[]> = {
  orders: [
    { id: 0, fromColumn: 'user_id', toTable: 'users', toColumn: 'id', onUpdate: 'NO ACTION', onDelete: 'NO ACTION' },
  ],
  order_items: [
    { id: 0, fromColumn: 'order_id', toTable: 'orders', toColumn: 'id', onUpdate: 'CASCADE', onDelete: 'CASCADE' },
    { id: 1, fromColumn: 'product_id', toTable: 'products', toColumn: 'id', onUpdate: 'NO ACTION', onDelete: 'RESTRICT' },
  ],
  reviews: [
    { id: 0, fromColumn: 'user_id', toTable: 'users', toColumn: 'id', onUpdate: 'NO ACTION', onDelete: 'CASCADE' },
    { id: 1, fromColumn: 'product_id', toTable: 'products', toColumn: 'id', onUpdate: 'NO ACTION', onDelete: 'CASCADE' },
  ],
};

const mockIndexes: Record<string, IndexInfo[]> = {
  users: [{ name: 'idx_users_city', unique: false, columns: ['city'] }],
  orders: [{ name: 'idx_orders_user', unique: false, columns: ['user_id'] }],
};

const mockProfileBase = {
  path: '', host: '', port: 0, database: '', username: '', schema: '',
  tlsMode: '' as TlsMode | '', tlsCaPath: '', secretRef: '', hasPassword: false,
  group: '', color: 'local', readOnly: false,
  sshEnabled: false, sshHost: '', sshPort: 22, sshUser: '', sshKeyPath: '',
  sshHostKeyPolicy: 'strict' as Profile['sshHostKeyPolicy'], sshHasPassword: false, sshHasKeyPassphrase: false,
  connectTimeoutSec: 5, queryTimeoutSec: 30, replicaProfileIds: [] as number[],
  favourite: false, lastTestAt: '', lastTestOk: false, lastTestError: '',
  createdAt: '', updatedAt: '', lastUsedAt: '',
};

let mockProfiles: Profile[] = [
  {
    ...mockProfileBase,
    id: 1, name: 'atuthin-local', driver: 'sqlite', path: '~/atuthin.db',
    group: 'AtuThin', color: 'local', favourite: true,
    lastTestAt: '2026-12-16T10:00:00Z', lastTestOk: true,
  },
  {
    ...mockProfileBase,
    id: 2, name: 'easyzay-prod', driver: 'sqlite', path: '/data/easyzay.db',
    group: 'EasyZay', color: 'prod', readOnly: true,
  },
  {
    ...mockProfileBase,
    id: 3, name: 'easyzay-staging', driver: 'mysql',
    host: 'db-staging.easyzay.com', port: 3306, database: 'easyzay',
    username: 'easyzay_app', tlsMode: 'preferred',
    secretRef: 'mock-secret-3', hasPassword: true,
    group: 'EasyZay', color: 'staging',
    sshEnabled: true, sshHost: 'bastion.easyzay.com', sshPort: 22,
    sshUser: 'deploy', sshKeyPath: '~/.ssh/id_ed25519',
    sshHostKeyPolicy: 'strict', sshHasPassword: false, sshHasKeyPassphrase: true,
    replicaProfileIds: [9],
  },
  {
    ...mockProfileBase,
    id: 4, name: 'atuthin-prod', driver: 'postgres', favourite: true,
    lastTestAt: '2026-12-16T09:00:00Z', lastTestOk: true,
    host: 'db-prod.atuthin.com', port: 5432, database: 'atuthin',
    username: 'atuthin_ro', schema: 'public', tlsMode: 'required',
    tlsCaPath: '/etc/ssl/certs/ca-certificates.crt',
    secretRef: 'mock-secret-4', hasPassword: true,
    group: 'AtuThin', color: 'prod', readOnly: true,
  },
  {
    ...mockProfileBase,
    id: 5, name: 'easyzay-sqlserver', driver: 'sqlserver',
    host: 'sql.easyzay.com', port: 1433, database: 'easyzay',
    username: 'easyzay_app', schema: 'dbo', tlsMode: 'preferred',
    secretRef: 'mock-secret-5', hasPassword: true,
    group: 'EasyZay', color: 'staging',
  },
  {
    ...mockProfileBase,
    id: 8, name: 'erp-oracle', driver: 'oracle',
    lastTestAt: '2026-12-15T09:00:00Z', lastTestOk: false,
    lastTestError: 'Connection timed out — check the host, port and network/VPN',
    host: 'oracle.easyzay.com', port: 1521, database: 'FREEPDB1',
    username: 'easyzay_app', schema: '', tlsMode: 'preferred',
    secretRef: 'mock-secret-8', hasPassword: true,
    group: 'EasyZay', color: 'staging',
  },
  {
    ...mockProfileBase,
    id: 9, name: 'easyzay-replica', driver: 'mysql',
    host: 'db-replica.easyzay.com', port: 3306, database: 'easyzay',
    username: 'easyzay_ro', tlsMode: 'preferred',
    secretRef: 'mock-secret-9', hasPassword: true,
    group: 'EasyZay', color: 'staging', readOnly: true,
  },
  {
    ...mockProfileBase,
    id: 6, name: 'cache-redis', driver: 'redis',
    host: '127.0.0.1', port: 6379, database: '0',
    group: 'Local', color: 'local',
  },
  {
    ...mockProfileBase,
    id: 7, name: 'atuthin-mongo', driver: 'mongodb',
    host: '127.0.0.1', port: 27017, database: 'atuthin',
    username: 'atuthin_app', secretRef: 'mock-secret-7', hasPassword: true,
    group: 'AtuThin', color: 'staging',
  },
];
let mockHistory: HistoryEntry[] = [];
let mockSessionProfile: Profile | null = null;
let mockAttached: AttachedDB[] = [{ alias: 'aux', path: '~/archive-2025.db' }];
const mockRoutedTo = (isRead: boolean): string => {
  if (!isRead || !mockSessionProfile) return 'primary';
  const replica = (mockSessionProfile.replicaProfileIds ?? [])
    .map((rid) => mockProfiles.find((x) => x.id === rid))
    .find((x) => x && x.driver === mockSessionProfile?.driver);
  return replica ? `replica:${replica.name}` : 'primary';
};
let mockUIState: UIState = { profileId: 0, table: '', tab: 'grid' };

const mockVersions: Record<string, string> = {
  sqlite: '3.50.0',
  mysql: '8.4.0',
  postgres: '16.4',
  sqlserver: '16.0.1000.6',
  oracle: 'Oracle Database 23ai Free Release 23.0.0.0.0',
  redis: '7.4.1',
  mongodb: '8.0.4',
};


// --- Mock Phase 3 helpers ---

let mockAudit: AuditEntry[] = [{
  id: 1, profileId: 1, profileName: 'atuthin-local', table: 'users',
  kind: 'update', affected: 1,
  sqlPreview: 'UPDATE "users" SET "status" = ? WHERE "id" = ?',
  createdAt: new Date(Date.now() - 3600_000).toISOString(),
}];
let mockAuditSeq = 1;

const quoteIdent = (name: string): string => '"' + name.replace(/"/g, '""') + '"';
const sensitiveColumn = (name: string): boolean =>
  /password|passwd|secret|token|api[_-]?key|private/i.test(name);
const maskParam = (column: string, v: CellValue): string =>
  v.isNull ? 'NULL' : sensitiveColumn(column) ? '••••••' : v.value;

function mockKeyColumns(table: string): string[] {
  const t = mockTables[table];
  if (!t) return [];
  return t.keyColumns ?? t.columns.filter((c) => c.pk).map((c) => c.name);
}

function mockEditable(table: string): { editable: boolean; editReason?: string } {
  const t = mockTables[table];
  if (!t) return { editable: false, editReason: 'Unknown table' };
  if (t.editable !== undefined) return { editable: t.editable, editReason: t.editReason };
  const keys = mockKeyColumns(table);
  return keys.length > 0
    ? { editable: true }
    : { editable: false, editReason: 'No primary key — rows cannot be edited safely' };
}

function cellFromValue(column: ColumnInfo | undefined, v: CellValue): Cell {
  if (v.isNull) return { kind: 'null', value: '' };
  const type = (column?.type ?? '').toUpperCase();
  let kind = 'text';
  if (/BOOL/.test(type)) kind = 'bool';
  else if (/INT/.test(type)) kind = 'int';
  else if (/REAL|FLOAT|DOUBLE|DECIMAL|NUMERIC/.test(type)) kind = 'float';
  else if (/JSON/.test(type)) kind = 'json';
  else if (/DATE|TIME/.test(type)) kind = 'date';
  return { kind, value: v.value };
}

function findMockRow(table: string, key: KeyValue[]): number {
  const t = mockTables[table];
  if (!t) return -1;
  return t.rows.findIndex((row) =>
    key.every((kv) => {
      const idx = t.columns.findIndex((c) => c.name === kv.column);
      if (idx < 0) return false;
      const c = row[idx];
      return kv.value.isNull ? c.kind === 'null' : c.kind !== 'null' && c.value === kv.value.value;
    }),
  );
}

function buildMockPreview(cs: ChangeSet): ChangePreview {
  const statements: PreviewStatement[] = [];
  const warnings: string[] = [];
  for (const u of cs.updates) {
    const where = u.key.map((k) => `${quoteIdent(k.column)} = ?`).join(' AND ');
    statements.push({
      kind: 'update', table: cs.table,
      sql: `UPDATE ${quoteIdent(cs.table)} SET ${quoteIdent(u.column)} = ? WHERE ${where}`,
      params: [maskParam(u.column, u.value), ...u.key.map((k) => maskParam(k.column, k.value))],
    });
  }
  for (const ins of cs.inserts) {
    const cols = ins.values.map((v) => quoteIdent(v.column)).join(', ');
    const marks = ins.values.map(() => '?').join(', ');
    statements.push({
      kind: 'insert', table: cs.table,
      sql: `INSERT INTO ${quoteIdent(cs.table)} (${cols}) VALUES (${marks})`,
      params: ins.values.map((v) => maskParam(v.column, v.value)),
    });
  }
  for (const del of cs.deletes) {
    const where = del.key.map((k) => `${quoteIdent(k.column)} = ?`).join(' AND ');
    statements.push({
      kind: 'delete', table: cs.table,
      sql: `DELETE FROM ${quoteIdent(cs.table)} WHERE ${where}`,
      params: del.key.map((k) => maskParam(k.column, k.value)),
    });
  }
  if (cs.deletes.length > 0) {
    warnings.push(`Warning: ${cs.deletes.length} row(s) will be permanently deleted from ${cs.table}.`);
  }
  return {
    statements,
    totalExpected: cs.updates.length + cs.inserts.length + cs.deletes.length,
    warnings,
  };
}

function mockInsertSQL(table: string, values: KeyValue[]): string {
  const t = mockTables[table];
  const literal = (kv: KeyValue): string => {
    if (kv.value.isNull) return 'NULL';
    const col = t?.columns.find((c) => c.name === kv.column);
    const type = (col?.type ?? '').toUpperCase();
    if (/INT|REAL|FLOAT|DOUBLE|DECIMAL|NUMERIC/.test(type) && /^-?\d+(\.\d+)?$/.test(kv.value.value)) {
      return kv.value.value;
    }
    if (/BOOL/.test(type) && /^(true|false)$/i.test(kv.value.value)) {
      return kv.value.value.toLowerCase();
    }
    return "'" + kv.value.value.replace(/'/g, "''") + "'";
  };
  const cols = values.map((v) => quoteIdent(v.column)).join(', ');
  return `INSERT INTO ${quoteIdent(table)} (${cols}) VALUES (${values.map(literal).join(', ')});`;
}

// Heuristic classifier mirroring the backend safety rules.
function mockClassify(sql: string): ClassifyResult {
  const stripped = sql
    .replace(/--[^\n]*/g, ' ')
    .replace(/\/\*[\s\S]*?\*\//g, ' ')
    .replace(/'(?:[^']|'')*'/g, "''")
    .trim()
    .replace(/;+\s*$/, '');
  const first = (stripped.split(/\s+/)[0] ?? '').toLowerCase();
  const hasWhere = /\bwhere\b/i.test(stripped);
  const ident = String.raw`["'` + '`' + String.raw`]?([A-Za-z_][\w.]*)["'` + '`' + String.raw`]?`;
  const grab = (re: RegExp): string => {
    const m = stripped.match(re);
    return m ? m[1].split('.').pop() ?? '' : '';
  };
  let kind = first || 'other';
  let targetTable = '';
  let needsConfirm = '';
  let message = '';
  if (first === 'update') {
    targetTable = grab(new RegExp(String.raw`^update\s+(?:ignore\s+)?` + ident, 'i'));
    if (!hasWhere) {
      needsConfirm = 'where';
      message = `UPDATE on ${targetTable || 'table'} has no WHERE clause — every row will be changed.`;
    }
  } else if (first === 'delete') {
    targetTable = grab(new RegExp(String.raw`^delete\s+(?:from\s+)?` + ident, 'i'));
    if (!hasWhere) {
      needsConfirm = 'where';
      message = `DELETE on ${targetTable || 'table'} has no WHERE clause — every row will be deleted.`;
    }
  } else if (first === 'insert' || first === 'replace') {
    targetTable = grab(new RegExp(String.raw`^(?:insert|replace)\s+(?:ignore\s+)?into\s+` + ident, 'i'));
  } else if (first === 'drop' || first === 'truncate' || first === 'alter') {
    kind = 'ddl';
    targetTable =
      grab(new RegExp(String.raw`^drop\s+table\s+(?:if\s+exists\s+)?` + ident, 'i')) ||
      grab(new RegExp(String.raw`^truncate\s+(?:table\s+)?` + ident, 'i')) ||
      grab(new RegExp(String.raw`^alter\s+table\s+` + ident, 'i'));
    needsConfirm = 'type-name';
    message = `${first.toUpperCase()} is destructive and cannot be undone. Type the table name to confirm.`;
  } else if (first === 'create') {
    kind = 'ddl';
  } else if (['select', 'with', 'pragma', 'explain', 'show', 'describe'].includes(first)) {
    kind = 'select';
  }
  return { kind, hasWhere, targetTable, needsConfirm, message };
}

function compareValues(a: string, b: string): number {
  const na = Number(a);
  const nb = Number(b);
  if (a.trim() !== '' && b.trim() !== '' && !Number.isNaN(na) && !Number.isNaN(nb)) {
    return na - nb;
  }
  return a.localeCompare(b);
}

function mockFilterMatch(cellValue: Cell, f: Filter): boolean {
  const isNull = cellValue.kind === 'null';
  switch (f.operator) {
    case 'isnull': return isNull;
    case 'notnull': return !isNull;
    case 'eq': return !isNull && compareValues(cellValue.value, f.value) === 0;
    case 'ne': return isNull || compareValues(cellValue.value, f.value) !== 0;
    case 'gt': return !isNull && compareValues(cellValue.value, f.value) > 0;
    case 'gte': return !isNull && compareValues(cellValue.value, f.value) >= 0;
    case 'lt': return !isNull && compareValues(cellValue.value, f.value) < 0;
    case 'lte': return !isNull && compareValues(cellValue.value, f.value) <= 0;
    case 'like': {
      if (isNull) return false;
      if (f.value.includes('%') || f.value.includes('_')) {
        const pattern = f.value
          .replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
          .replace(/%/g, '.*')
          .replace(/_/g, '.');
        return new RegExp('^' + pattern + '$', 'i').test(cellValue.value);
      }
      return cellValue.value.toLowerCase().includes(f.value.toLowerCase());
    }
    case 'in': {
      if (isNull) return false;
      return f.value.split(',').map((x) => x.trim()).filter(Boolean)
        .some((v) => compareValues(cellValue.value, v) === 0);
    }
    case 'between':
      return !isNull &&
        compareValues(cellValue.value, f.value) >= 0 &&
        compareValues(cellValue.value, f.value2 ?? '') <= 0;
    default:
      return true;
  }
}


// --- Mock Phase 4 state (localStorage so browser preview persists) ---
function lsGet<T>(k:string,fallback:T):T{ try{ const v=localStorage.getItem('dbqb:'+k); return v?JSON.parse(v) as T:fallback; }catch{ return fallback; } }
function lsSet(k:string,v:unknown){ try{ localStorage.setItem('dbqb:'+k,JSON.stringify(v)); }catch{/* ignore */} }
let mockSaved:SavedQuery[]=lsGet('saved',[
 {id:1,name:'Daily sales',sql:'SELECT day, orders, revenue FROM daily_sales ORDER BY day DESC;',profileId:1,createdAt:'',pinned:true},
 {id:2,name:'Active users',sql:"SELECT id, name, city FROM users WHERE status = 'active';",profileId:1,createdAt:''},
]);
let mockSettings:Settings={...defaultSettings(),...lsGet<Partial<Settings>>('settings',{})};
let mockTabs:QueryTab[]=lsGet('tabs',[]);
// Browser-mock plugins mirror examples/plugins/ (sample data).
const MOCK_PLUGIN_SAMPLES:PluginInfo[]=[
 {id:'xml-exporter',name:'XML Exporter',version:'1.0.0',type:'exporter',author:'DB Quick-Browser examples',description:'Exports rows as XML: one <row> per record, one <field> per column. Values are XML-escaped.',enabled:true,format:'xml',extension:'xml'},
 {id:'markdown-exporter',name:'Markdown Table Exporter',version:'1.0.0',type:'exporter',author:'DB Quick-Browser examples',description:'Exports rows as a GitHub-flavoured Markdown table.',enabled:true,format:'markdown',extension:'md'},
 {id:'thai-faker',name:'Thai Faker Locale',version:'1.0.0',type:'faker',author:'DB Quick-Browser examples',description:'Thai names, cities, phone numbers and addresses for the fake-data generator (locale th-TH).',enabled:true,locale:'th-TH',localeName:'Thai (Thailand)'},
 {id:'midnight-teal-theme',name:'Midnight Teal',version:'1.0.0',type:'theme',author:'DB Quick-Browser examples',description:'A deep-teal dark theme.',enabled:true,dark:true,tokens:{bg:'#06202a','bg-deep':'#03141b',surface:'#0a2e3b','surface-2':'#0e3a4a',hover:'#12485c',border:'#1b5a72','border-soft':'#12485c',text:'#e6f6f9','text-2':'#c4e6ec','text-3':'#a3d2dc',muted:'#7fb3bf','muted-2':'#93c2cd',accent:'#0e7490','accent-bright':'#22d3ee','accent-soft-bg':'#083344','accent-soft-text':'#a5f3fc','editor-bg':'#041a23','editor-active':'#0e3a4a','editor-selection':'#155e75','row-hover':'#0e3a4a'}},
];
let mockPlugins:PluginInfo[]=lsGet('plugins',[
 MOCK_PLUGIN_SAMPLES[0],MOCK_PLUGIN_SAMPLES[2],MOCK_PLUGIN_SAMPLES[3],
 {id:'broken-demo',name:'broken-demo',version:'',type:'',author:'',description:'',enabled:true,error:'invalid_plugin: Plugin manifest is missing required field "name" (sample of how a broken plugin is shown)'},
]);
const mockCancelledJobs=new Set<string>();
const mockCancelledTabs=new Set<string>();
function mockSplit(sql:string):SplitSpan[]{
  // Naive splitter for the mock only: semicolons outside single quotes.
  const spans:SplitSpan[]=[]; let start=0; let inStr=false;
  const runes=[...sql];
  for(let i=0;i<runes.length;i++){ const ch=runes[i];
    if(ch==="'"){ if(inStr&&runes[i+1]==="'") i++; else inStr=!inStr; }
    else if(ch===';'&&!inStr){ const text=runes.slice(start,i+1).join(''); if(text.trim().replace(/;$/,'').trim()) spans.push({sql:text,start,end:i+1}); start=i+1; }
  }
  const tail=runes.slice(start).join('');
  if(tail.trim()) spans.push({sql:tail,start,end:runes.length});
  return spans;
}
async function mockJob(event:string,jobId:string,totalRows:number):Promise<void>{
  const steps=8;
  for(let i=1;i<=steps;i++){
    await new Promise(r=>setTimeout(r,160));
    if(mockCancelledJobs.has(jobId)){ mockCancelledJobs.delete(jobId);
      emitMockProgress(event,{jobId,rows:Math.round(totalRows*(i-1)/steps),bytes:0,done:true,error:'cancelled'});
      throw new Error('cancelled: Job cancelled'); }
    emitMockProgress(event,{jobId,rows:Math.round(totalRows*i/steps),bytes:Math.round(totalRows*i/steps)*64,done:i===steps,error:''});
  }
}
function mockCodegen(table:string,target:string):string{
  const t=mockTables[table]; if(!t) throw new Error('unknown_table: Table not found: '+table);
  const pascal=table.split('_').map(w=>w.charAt(0).toUpperCase()+w.slice(1)).join('').replace(/s$/,'');
  if(target==='laravel'){
    const fill=t.columns.filter(c=>!c.pk).map(c=>`'${c.name}'`).join(', ');
    const casts=t.columns.filter(c=>/BOOL|DATE|JSON/i.test(c.type)).map(c=>`'${c.name}' => '${/BOOL/i.test(c.type)?'boolean':/JSON/i.test(c.type)?'array':'datetime'}'`).join(', ');
    const rels=(mockForeignKeys[table]??[]).map(fk=>`\n    public function ${fk.toTable.replace(/s$/,'')}() { return $this->belongsTo(${fk.toTable.split('_').map(w=>w.charAt(0).toUpperCase()+w.slice(1)).join('').replace(/s$/,'')}::class, '${fk.fromColumn}'); }`).join('');
    return `<?php\n\nnamespace App\\Models;\n\nuse Illuminate\\Database\\Eloquent\\Model;\n\nclass ${pascal} extends Model\n{\n    protected $table = '${table}';\n    protected $fillable = [${fill}];\n    protected $casts = [${casts}];${rels}\n}\n`;
  }
  if(target==='go'){
    const goType=(c:ColumnInfo)=>/INT/i.test(c.type)?'int64':/REAL|FLOAT|DOUBLE|DECIMAL/i.test(c.type)?'float64':/BOOL/i.test(c.type)?'bool':/DATE|TIME/i.test(c.type)?'time.Time':'string';
    const fields=t.columns.map(c=>{ const name=c.name.split('_').map(w=>w.charAt(0).toUpperCase()+w.slice(1)).join(''); const ty=c.notNull||c.pk?goType(c):'*'+goType(c);
      return `\t${name} ${ty} \`db:"${c.name}" json:"${c.name}"\``; }).join('\n');
    return `package models\n\nimport "time"\n\ntype ${pascal} struct {\n${fields}\n}\n`;
  }
  const tsType=(c:ColumnInfo)=>/INT|REAL|FLOAT|DOUBLE|DECIMAL/i.test(c.type)?'number':/BOOL/i.test(c.type)?'boolean':/JSON/i.test(c.type)?'Record<string, unknown>':'string';
  const fields=t.columns.map(c=>`  ${c.name}: ${tsType(c)}${c.notNull||c.pk?'':' | null'};`).join('\n');
  return `export interface ${pascal} {\n${fields}\n}\n`;
}

// --- Mock Phase 6 helpers ---
let mockAI: AISettings & { apiKey: string } = {
  baseUrl: 'https://api.openai.com/v1', model: '', hasKey: false, apiKey: '',
};
let mockFakeCancelled = false;

/** Deterministic PRNG so mock preview/generate agree for a seed. */
function mulberry32(seed: number): () => number {
  let a = seed >>> 0 || 1;
  return () => {
    a |= 0; a = (a + 0x6D2B79F5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}
const MOCK_FIRST = ['Aung', 'Thiri', 'Ko', 'May', 'Su', 'Nyi', 'Ei', 'Thura', 'Moe', 'Zaw', 'Hnin', 'Phyo'];
const MOCK_LAST = ['Khant', 'Nanda', 'Thu', 'Myat', 'Htet', 'Aye', 'Win', 'Oo', 'Shwe', 'Lin'];
const MOCK_CITIES = ['Yangon', 'Mandalay', 'Naypyidaw', 'Bago', 'Taunggyi', 'Mawlamyine', 'Pathein'];
const MOCK_COMPANIES = ['AtuThin', 'Easy Zay', 'Shwe Mart', 'Golden Rice Co', 'Mandalay Tech', 'Ayeyar Logistics'];
const MOCK_WORDS = 'quick brown fox jumps over lazy dog sample data for testing the grid'.split(' ');

function mockInferGenerator(table: string, col: ColumnInfo): string {
  if (col.pk || /BLOB|BYTEA|BINARY/i.test(col.type)) return 'skip';
  if ((mockForeignKeys[table] ?? []).some((fk) => fk.fromColumn === col.name)) return 'fk';
  const n = col.name.toLowerCase(); const t = col.type.toUpperCase();
  if (/email/.test(n)) return 'email';
  if (/phone|mobile/.test(n)) return 'phone';
  if (/city|town/.test(n)) return 'city';
  if (/company|shop|business/.test(n)) return 'company';
  if (/name|title/.test(n)) return 'name';
  if (/price|total|amount|balance|revenue|cost/.test(n)) return 'money';
  if (/status|category|type|role/.test(n)) return 'enum';
  if (/BOOL/.test(t) || /^is_|^has_/.test(n)) return 'bool';
  if (/TIMESTAMP|DATETIME/.test(t)) return 'datetime';
  if (/DATE/.test(t)) return 'date';
  if (/DECIMAL|NUMERIC|REAL|FLOAT|DOUBLE/.test(t)) return 'decimal';
  if (/INT/.test(t)) return 'int';
  if (/JSON/.test(t)) return 'skip';
  return 'text';
}

function mockResolvePlans(table: string, requested: FakeColumnPlan[]): FakeColumnPlan[] {
  const t = mockTables[table];
  if (!t) throw new Error('unknown_table: Table not found: ' + table);
  return t.columns.map((col) => {
    const req = requested.find((p) => p.column === col.name);
    const inferred = mockInferGenerator(table, col);
    // FK columns always resolve to fk and PK/blob to skip, like the backend.
    const generator = inferred === 'fk' || inferred === 'skip' ? inferred : (req?.generator || inferred);
    return { column: col.name, generator, ...(req?.enumValues?.length ? { enumValues: req.enumValues } : {}) };
  });
}

function mockFakeValue(table: string, plan: FakeColumnPlan, rnd: () => number, i: number, locale?: string): string {
  const thai = locale === 'th-TH';
  const pick = <T,>(arr: T[]): T => arr[Math.floor(rnd() * arr.length)];
  const t = mockTables[table];
  switch (plan.generator) {
    case 'skip': return '';
    case 'name': return thai ? `${pick(['Somchai','Malee','Anan','Kanya','Niran'])} ${pick(['Jaidee','Srisai','Thongchai'])}` : `${pick(MOCK_FIRST)} ${pick(MOCK_LAST)}`;
    case 'email': return `user${i + 1}.${Math.floor(rnd() * 900 + 100)}@example.com`;
    case 'phone': return thai ? `08${Math.floor(rnd()*10)}-${Math.floor(rnd()*900+100)}-${Math.floor(rnd()*9000+1000)}` : `09-${Math.floor(rnd() * 900 + 100)}-${Math.floor(rnd() * 900000 + 100000)}`;
    case 'city': return thai ? pick(['Bangkok','Chiang Mai','Phuket','Khon Kaen']) : pick(MOCK_CITIES);
    case 'company': return pick(MOCK_COMPANIES);
    case 'lorem': return Array.from({ length: 8 }, () => pick(MOCK_WORDS)).join(' ') + '.';
    case 'text': return `${pick(MOCK_WORDS)} ${pick(MOCK_WORDS)} ${i + 1}`;
    case 'int': return String(Math.floor(rnd() * 1000));
    case 'float': return (rnd() * 100).toFixed(4);
    case 'decimal': return (rnd() * 1000).toFixed(2);
    case 'money': return String(Math.floor(rnd() * 200) * 500);
    case 'date': return `2026-${String(1 + Math.floor(rnd() * 12)).padStart(2, '0')}-${String(1 + Math.floor(rnd() * 28)).padStart(2, '0')}`;
    case 'datetime': return `2026-12-${String(1 + Math.floor(rnd() * 28)).padStart(2, '0')} ${String(Math.floor(rnd() * 24)).padStart(2, '0')}:${String(Math.floor(rnd() * 60)).padStart(2, '0')}:00`;
    case 'bool': return rnd() < 0.5 ? 'true' : 'false';
    case 'uuid': return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
      const r = Math.floor(rnd() * 16); return (c === 'x' ? r : (r & 0x3) | 0x8).toString(16);
    });
    case 'enum': {
      let values = plan.enumValues?.filter(Boolean) ?? [];
      if (values.length === 0 && t) {
        const idx = t.columns.findIndex((c) => c.name === plan.column);
        values = [...new Set(t.rows.map((r) => r[idx]?.value).filter(Boolean))];
      }
      return values.length ? pick(values) : 'active';
    }
    case 'fk': {
      const fk = (mockForeignKeys[table] ?? []).find((f) => f.fromColumn === plan.column);
      const parent = fk ? mockTables[fk.toTable] : undefined;
      if (fk && parent) {
        const idx = parent.columns.findIndex((c) => c.name === fk.toColumn);
        const vals = parent.rows.map((r) => r[idx]?.value).filter(Boolean);
        if (vals.length) return pick(vals);
      }
      return '1';
    }
    default: return '';
  }
}

function mockFakeRows(table: string, plans: FakeColumnPlan[], seed: number, count: number, locale?: string): string[][] {
  const rnd = mulberry32(seed);
  return Array.from({ length: count }, (_, i) => plans.map((p) => mockFakeValue(table, p, rnd, i, locale)));
}

function mockExplain(sql: string, analyze: boolean): ExplainResult {
  const spans = mockSplit(sql).filter((s) => s.sql.trim().replace(/;$/, '').trim());
  if (spans.length !== 1) throw new Error('invalid_sql: Explain needs exactly one statement');
  const text = spans[0].sql.trim().replace(/;$/, '');
  const kind = (text.split(/\s+/)[0] ?? '').toLowerCase();
  const driver = mockSessionProfile?.driver ?? 'sqlite';
  if (analyze && kind !== 'select' && kind !== 'with') {
    throw new Error('invalid_sql: EXPLAIN ANALYZE is only allowed for SELECT');
  }
  const tableMatch = text.match(/\bfrom\s+["'`]?([A-Za-z_][\w]*)/i);
  const table = tableMatch?.[1] ?? 'users';
  const hasWhere = /\bwhere\b/i.test(text);
  const hasJoin = /\bjoin\b/i.test(text);
  const warnings: string[] = [];
  let effectiveAnalyze = analyze;
  if (analyze && driver === 'sqlite') {
    effectiveAnalyze = false;
    warnings.push('SQLite has no EXPLAIN ANALYZE — showing the estimated plan; the query was not executed.');
  }
  if (!hasWhere && kind === 'select') warnings.push(`Full table scan on ${table} — consider adding a WHERE clause or an index.`);
  const scan: ExplainNode = {
    id: '2', label: hasWhere ? `Index Scan using idx_${table}_city` : `Seq Scan on ${table}`,
    nodeType: hasWhere ? 'Index Scan' : 'Seq Scan', table,
    detail: hasWhere ? 'Index Cond: (city = \'Yangon\')' : 'Filter: none (mock plan)',
    cost: hasWhere ? 8.3 : 35.5, rows: hasWhere ? 12 : 1250,
    actualMs: effectiveAnalyze ? (hasWhere ? 0.42 : 3.18) : 0,
    warning: !hasWhere, children: [],
  };
  const children: ExplainNode[] = [scan];
  if (hasJoin) {
    children.push({
      id: '3', label: 'Hash Join', nodeType: 'Hash Join', table: '',
      detail: 'Hash Cond: (orders.user_id = users.id) (mock plan)',
      cost: 22.1, rows: 480, actualMs: effectiveAnalyze ? 1.07 : 0, warning: false,
      children: [{
        id: '4', label: 'Seq Scan on orders', nodeType: 'Seq Scan', table: 'orders',
        detail: '', cost: 18.0, rows: 900, actualMs: effectiveAnalyze ? 0.88 : 0,
        warning: true, children: [],
      }],
    });
    warnings.push('Sequential scan on orders in the join (mock plan).');
  }
  const root: ExplainNode = {
    id: '1', label: /order\s+by/i.test(text) ? 'Sort' : 'Limit',
    nodeType: /order\s+by/i.test(text) ? 'Sort' : 'Limit', table: '',
    detail: /order\s+by/i.test(text) ? 'Sort Key: created_at DESC' : '',
    cost: 42.17, rows: 100, actualMs: effectiveAnalyze ? 4.02 : 0,
    warning: false, children,
  };
  return {
    dialect: driver, analyze: effectiveAnalyze, sql: text, root,
    raw: JSON.stringify([{ Plan: root }], null, 2) + '\n-- mock plan',
    durationMs: effectiveAnalyze ? 5 : 2, warnings,
  };
}

let mockSchedules: ExportSchedule[] = [{ id:1, name:'Nightly users export', profileId:1, table:'users', query:'', format:'csv', folder:'/mock/exports', frequency:'daily', timeOfDay:'02:00', weekday:1, enabled:true, lastRunAt:'2026-12-12T02:00:00Z', lastStatus:'ok', nextRunAt:'2026-12-13T02:00:00Z', createdAt:'2026-12-01T00:00:00Z' }];
// --- Group C mock state (sample data for browser preview) ---
const mockSnapshotTables = (withPhone:boolean): TableDetail[] => [
  { table:{name:'users',type:'table',rowEstimate:44}, editable:true, keyColumns:['id'],
    columns:[{name:'id',type:'INTEGER',notNull:true,hasDefault:false,pk:true,pkPosition:1},
      {name:'name',type:'TEXT',notNull:true,hasDefault:false,pk:false},
      {name:'city',type:'TEXT',notNull:false,hasDefault:false,pk:false},
      ...(withPhone?[{name:'phone',type:'TEXT',notNull:false,hasDefault:false,pk:false}]:[])],
    indexes:[], foreignKeys:[] },
  { table:{name:'orders',type:'table',rowEstimate:128}, editable:true, keyColumns:['id'],
    columns:[{name:'id',type:'INTEGER',notNull:true,hasDefault:false,pk:true,pkPosition:1},
      {name:'user_id',type:'INTEGER',notNull:true,hasDefault:false,pk:false},
      {name:'total',type:'REAL',notNull:false,hasDefault:false,pk:false}],
    indexes:[{name:'idx_orders_user',unique:false,columns:['user_id']}],
    foreignKeys:[{id:0,fromColumn:'user_id',toTable:'users',toColumn:'id',onUpdate:'NO ACTION',onDelete:'CASCADE'}] },
];
let mockSnapshots: SchemaSnapshot[] = [
  { meta:{id:2,profileId:1,profileName:'Sample shop',name:'after phone column',driver:'sqlite',database:'shop.db',hash:'b7c2e91a4f0d8c3b6a5e2d1f0987654321fedcba9876543210abcdef01234567',tableCount:2,columnCount:7,createdAt:'2026-12-12T14:30:00Z'}, tables:mockSnapshotTables(true) },
  { meta:{id:1,profileId:1,profileName:'Sample shop',name:'baseline',driver:'sqlite',database:'shop.db',hash:'a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f90',tableCount:2,columnCount:6,createdAt:'2026-12-11T09:00:00Z'}, tables:mockSnapshotTables(false) },
];
let mockPresets: QueryPreset[] = [
  { id:1, name:'Orders by city', sql:'SELECT city, COUNT(*) AS orders, SUM(total) AS revenue\nFROM orders JOIN users ON users.id = orders.user_id\nWHERE city = :city AND total > :min_total\nGROUP BY city ORDER BY revenue DESC;', profileId:1, tags:['sales','daily'], parameters:[{name:'city',type:'text',defaultValue:'Yangon'},{name:'min_total',type:'number',defaultValue:'10000'}], bookmarked:true, template:false, createdAt:'2026-12-12T09:00:00Z', updatedAt:'2026-12-12T09:00:00Z' },
  { id:2, name:'Top customers template', sql:'SELECT name, COUNT(*) AS orders\nFROM users JOIN orders ON orders.user_id = users.id\nGROUP BY name ORDER BY orders DESC LIMIT :limit;', profileId:0, tags:['template','sales'], parameters:[{name:'limit',type:'number',defaultValue:'10'}], bookmarked:false, template:true, createdAt:'2026-12-12T09:05:00Z', updatedAt:'2026-12-12T09:05:00Z' },
];
const mockDetectParams = (sql:string): QueryParameter[] => {
  const names:string[] = [];
  const stripped = sql.replace(/'[^']*'/g,"''").replace(/--[^\n]*/g,'');
  let positional = 0;
  for (const m of stripped.matchAll(/:([A-Za-z_][A-Za-z0-9_]*)|\?/g)) {
    const name = m[1] ?? `?${++positional}`;
    if (!names.includes(name)) names.push(name);
  }
  return names.map((name)=>({name,type:'text',defaultValue:''}));
};
// Mock transaction state per tab (sample data; real backend pins a
// *sql.Tx to the tab's connection).
const mockTx = new Map<string, TxState>();
const mockTxState = (sessionId:string, tabId:string): TxState =>
  mockTx.get(tabId) ?? {
    active:false, sessionId, tabId,
    profileId: mockSessionProfile?.id ?? 0,
    profileName: mockSessionProfile?.name ?? '',
    driver: mockSessionProfile?.driver ?? 'sqlite',
    readOnly: mockSessionProfile?.readOnly ?? false,
    statements:0,
    note:'SQLite: DDL is transactional. A write transaction locks the database file for other connections. (mock)',
  };
let mockBookmarks: RowBookmark[] = [{ id:1, profileId:1, table:'users', key:[{column:'id',value:{isNull:false,value:'1'}}], label:'First user', createdAt:'2026-12-12T00:00:00Z' }];
// Phase 9 mock state: Redis keys + Mongo documents (sample data).
interface MockRedisValue { type:string; ttl:number; value:string; entries?:RedisEntry[] }
const mockRedis: Record<string, MockRedisValue> = {
  'session:arkar': { type:'string', ttl:3421, value:'{"user":"Arkar Yan","city":"Yangon"}' },
  'cache:home:banner': { type:'string', ttl:-1, value:'<h1>AtuThin</h1>' },
  'counter:orders:today': { type:'string', ttl:86400, value:'1284' },
  'user:1:profile': { type:'hash', ttl:-1, value:'', entries:[
    { field:'name', value:'Arkar Yan', score:0 }, { field:'city', value:'Yangon', score:0 },
    { field:'phone', value:'09-777-123456', score:0 } ] },
  'queue:emails': { type:'list', ttl:-1, value:'', entries:[
    { field:'', value:'welcome:user-42', score:0 }, { field:'', value:'receipt:order-1284', score:0 } ] },
  'tags:popular': { type:'set', ttl:-1, value:'', entries:[
    { field:'', value:'ged', score:0 }, { field:'', value:'korean', score:0 }, { field:'', value:'python', score:0 } ] },
  'leaderboard:weekly': { type:'zset', ttl:604800, value:'', entries:[
    { field:'thiri', value:'thiri', score:980 }, { field:'arkar', value:'arkar', score:870 } ] },
};
const mockMongo: Record<string, Record<string, unknown>[]> = {
  users: [
    { _id:{ $oid:'65f1a2b3c4d5e6f708192a3b' }, name:'Arkar Yan', city:'Yangon', courses:12 },
    { _id:{ $oid:'65f1a2b3c4d5e6f708192a3c' }, name:'Thiri May', city:'Mandalay', courses:7 },
    { _id:{ $oid:'65f1a2b3c4d5e6f708192a3d' }, name:'Nilar Win', city:'Bago', courses:3 },
  ],
  orders: [
    { _id:{ $oid:'65f1a2b3c4d5e6f708192a40' }, user:'Arkar Yan', total:184200, status:'paid' },
    { _id:{ $oid:'65f1a2b3c4d5e6f708192a41' }, user:'Thiri May', total:92000, status:'pending' },
  ],
  events: [
    { _id:{ $oid:'65f1a2b3c4d5e6f708192a50' }, kind:'login', city:'Yangon' },
  ],
};
function mockGuardNoSQL(profileId:number, confirm:boolean, what:string): void {
  const profile = mockProfiles.find((x) => x.id === profileId);
  if (profile?.readOnly) throw new Error('read_only: This profile is read-only — ' + what + ' is disabled');
  if (!confirm) throw new Error('confirmation_required: Confirm before ' + what);
}

// --- v0.8.0 mock helpers: a small SELECT evaluator over mockTables so
// the query diff and visual builder are demonstrable in the browser
// preview (joins, WHERE, aggregates/GROUP BY, ORDER BY, LIMIT). It is
// deliberately a subset; unsupported SQL returns null and RunQuery
// falls back to its canned sample result.
type MockCtx = Record<string, Cell[]>;
const mockUnquote = (s: string): string => s.trim().replace(/^["`\[]/, '').replace(/["`\]]$/, '');
function mockSplitTop(s: string, sep = ','): string[] {
  const out: string[] = []; let cur = ''; let depth = 0; let inStr = false;
  for (let i = 0; i < s.length; i++) {
    const ch = s[i];
    if (ch === "'") { if (inStr && s[i + 1] === "'") { cur += "''"; i++; continue; } inStr = !inStr; }
    if (!inStr) { if (ch === '(') depth++; if (ch === ')') depth--; }
    if (!inStr && depth === 0 && s.startsWith(sep, i)) { out.push(cur.trim()); cur = ''; i += sep.length - 1; continue; }
    cur += ch;
  }
  if (cur.trim()) out.push(cur.trim());
  return out;
}
function mockLiteral(raw: string): Cell {
  const t = raw.trim();
  if (/^null$/i.test(t)) return { kind: 'null', value: '' };
  if (/^'.*'$/s.test(t)) return cell(t.slice(1, -1).replace(/''/g, "'"));
  if (/^(true|false)$/i.test(t)) return cell(t.toLowerCase(), 'bool');
  if (/^-?\d+$/.test(t)) return cell(t, 'int');
  if (/^-?\d+\.\d+$/.test(t)) return cell(t, 'float');
  return cell(t);
}
function mockResolve(ctx: MockCtx, ref: string): Cell {
  const parts = ref.trim().split('.').map(mockUnquote);
  const col = parts[parts.length - 1];
  const scopes = parts.length > 1 ? [parts[parts.length - 2]] : Object.keys(ctx);
  for (const scope of scopes) {
    const t = mockTables[scope] ?? Object.values(mockTables).find((x) => ctx[scope] && x.columns.length === ctx[scope].length);
    const tableName = mockTables[scope] ? scope : Object.keys(mockTables).find((k) => mockTables[k] === t);
    const cols = tableName ? mockTables[tableName].columns : [];
    const idx = cols.findIndex((c) => c.name === col);
    if (idx >= 0 && ctx[scope]) return ctx[scope][idx];
  }
  // Alias scope whose table is unknown to the lookup above: search by
  // column name across every scope's row using stored table mapping.
  for (const [scope, row] of Object.entries(ctx)) {
    const tableName = mockScopeTable[scope];
    if (!tableName) continue;
    const idx = mockTables[tableName].columns.findIndex((c) => c.name === col);
    if (idx >= 0) return row[idx];
  }
  return { kind: 'null', value: '' };
}
const mockScopeTable: Record<string, string> = {};
function mockCond(ctx: MockCtx, cond: string): boolean {
  const c = cond.trim().replace(/^\((.*)\)$/s, '$1');
  let m = c.match(/^([\w."`[\]]+)\s+is\s+(not\s+)?null$/i);
  if (m) { const v = mockResolve(ctx, m[1]); return m[2] ? v.kind !== 'null' : v.kind === 'null'; }
  m = c.match(/^([\w."`[\]]+)\s+between\s+(.+?)\s+and\s+(.+)$/i);
  if (m) { const v = mockResolve(ctx, m[1]); return v.kind !== 'null'
    && compareValues(v.value, mockLiteral(m[2]).value) >= 0
    && compareValues(v.value, mockLiteral(m[3]).value) <= 0; }
  m = c.match(/^([\w."`[\]]+)\s+(not\s+)?in\s*\((.*)\)$/is);
  if (m) { const v = mockResolve(ctx, m[1]); const hit = mockSplitTop(m[3])
    .some((x) => compareValues(v.value, mockLiteral(x).value) === 0); return m[2] ? !hit : hit; }
  m = c.match(/^([\w."`[\]]+)\s*(=|!=|<>|>=|<=|>|<|i?like)\s*(.+)$/is);
  if (!m) return true;
  const v = /^-?\d+(\.\d+)?$/.test(m[1]) || /^'.*'$/.test(m[1]) ? mockLiteral(m[1]) : mockResolve(ctx, m[1]);
  const rhs = mockLiteral(m[3]); const op = m[2].toLowerCase();
  if (v.kind === 'null' || rhs.kind === 'null') return false;
  if (op.includes('like')) {
    const pat = rhs.value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&').replace(/%/g, '.*').replace(/_/g, '.');
    return new RegExp('^' + pat + '$', 'i').test(v.value);
  }
  const cmp = compareValues(v.value, rhs.value);
  return op === '=' ? cmp === 0 : op === '!=' || op === '<>' ? cmp !== 0
    : op === '>' ? cmp > 0 : op === '>=' ? cmp >= 0 : op === '<' ? cmp < 0 : cmp <= 0;
}
function mockWhere(ctx: MockCtx, where: string): boolean {
  if (!where.trim()) return true;
  const parts = where.split(/\s+(and|or)\s+(?![^()]*\))/i);
  let result = mockCond(ctx, parts[0]);
  for (let i = 1; i + 1 < parts.length; i += 2) {
    const next = mockCond(ctx, parts[i + 1]);
    result = parts[i].toLowerCase() === 'or' ? result || next : result && next;
  }
  return result;
}
interface MockColExpr { raw: string; alias: string; agg: string; distinctAgg: boolean; ref: string; star: string }
function mockParseCols(list: string): MockColExpr[] {
  return mockSplitTop(list).map((raw) => {
    const asMatch = raw.match(/^(.*?)\s+(?:as\s+)?["`[]?(\w+)["`\]]?$/i);
    let expr = raw.trim(); let alias = '';
    if (asMatch && !/^(count|sum|avg|min|max)\s*\(/i.test(raw) || (asMatch && /\bas\b/i.test(raw))) {
      expr = asMatch[1].trim(); alias = asMatch[2];
    }
    const aggMatch = expr.match(/^(count|sum|avg|min|max)\s*\(\s*(distinct\s+)?(.+?)\s*\)$/i);
    if (aggMatch) return { raw, alias: alias || expr, agg: aggMatch[1].toLowerCase(),
      distinctAgg: Boolean(aggMatch[2]), ref: aggMatch[3].trim(), star: '' };
    if (expr === '*' || /\.\*$/.test(expr)) return { raw, alias, agg: '', distinctAgg: false, ref: expr, star: expr };
    return { raw, alias: alias || mockUnquote(expr.split('.').pop() ?? expr), agg: '', distinctAgg: false, ref: expr, star: '' };
  });
}
function mockSelect(sqlIn: string): QueryResult | null {
  const sql = sqlIn.replace(/--.*$/gm, ' ').trim().replace(/;\s*$/, '');
  const head = sql.match(/^select\s+(distinct\s+)?(.+?)\s+from\s+(.+)$/is);
  if (!head) return null;
  const distinct = Boolean(head[1]);
  let rest = head[3].trim();
  // Split trailing clauses (first occurrence wins; mock subset).
  const clause = (re: RegExp): string => {
    const m = rest.match(re);
    if (!m || m.index === undefined) return '';
    const tail = rest.slice(m.index + m[0].length);
    rest = rest.slice(0, m.index).trim();
    return tail.trim();
  };
  let limit = 0; let offset = 0;
  const limitClause = clause(/\blimit\s+(\d+)(?:\s*,\s*(\d+))?(?:\s+offset\s+(\d+))?\s*$/i);
  if (limitClause) { const nums = limitClause.match(/\d+/g)?.map(Number) ?? [];
    // clause() consumed the keyword; re-derive from the full text below.
    limit = nums[0] ?? 0; }
  const orderBy = clause(/\border\s+by\s+/i);
  const having = clause(/\bhaving\s+/i);
  const groupBy = clause(/\bgroup\s+by\s+/i);
  const where = clause(/\bwhere\s+/i);
  const limMatch = sql.match(/\blimit\s+(\d+)(?:\s+offset\s+(\d+))?/i);
  if (limMatch) { limit = Number(limMatch[1]); offset = Number(limMatch[2] ?? 0); }
  const offMatch = sql.match(/\boffset\s+(\d+)\s+rows?(?:\s+fetch\s+next\s+(\d+)\s+rows?\s+only)?/i);
  if (offMatch) { offset = Number(offMatch[1]); if (offMatch[2]) limit = Number(offMatch[2]); }
  const topMatch = sql.match(/^select\s+(?:distinct\s+)?top\s+(\d+)\s+/i);
  if (topMatch) limit = Number(topMatch[1]);

  const fromMatch = rest.match(/^["`[]?(\w+)["`\]]?(?:\s+(?:as\s+)?(\w+))?\s*(.*)$/is);
  if (!fromMatch || !mockTables[fromMatch[1]]) return null;
  const mainTable = fromMatch[1];
  const mainAlias = fromMatch[2] && !/^(join|inner|left|right|full|cross)$/i.test(fromMatch[2]) ? fromMatch[2] : mainTable;
  let joinText = (fromMatch[2] && /^(join|inner|left|right|full|cross)$/i.test(fromMatch[2])
    ? fromMatch[2] + ' ' : '') + (fromMatch[3] ?? '');
  interface Join { type: string; table: string; alias: string; left: string; right: string }
  const joins: Join[] = [];
  const joinRe = /(inner|left|right|full|cross)?\s*join\s+["`[]?(\w+)["`\]]?(?:\s+(?:as\s+)?(\w+))?(?:\s+on\s+([\w."`[\]]+)\s*=\s*([\w."`[\]]+))?/gi;
  let jm: RegExpExecArray | null;
  while ((jm = joinRe.exec(joinText)) !== null) {
    if (!mockTables[jm[2]]) return null;
    joins.push({ type: (jm[1] ?? 'inner').toLowerCase(), table: jm[2],
      alias: jm[3] && !/^on$/i.test(jm[3]) ? jm[3] : jm[2], left: jm[4] ?? '', right: jm[5] ?? '' });
  }
  mockScopeTable[mainAlias] = mainTable; mockScopeTable[mainTable] = mainTable;
  for (const j of joins) { mockScopeTable[j.alias] = j.table; mockScopeTable[j.table] = j.table; }

  let ctxs: MockCtx[] = mockTables[mainTable].rows.map((row) => ({ [mainAlias]: row, [mainTable]: row }));
  for (const j of joins) {
    const nullRow = mockTables[j.table].columns.map(() => ({ kind: 'null', value: '' } as Cell));
    const next: MockCtx[] = [];
    for (const ctx of ctxs) {
      let matched = false;
      for (const row of mockTables[j.table].rows) {
        const cand: MockCtx = { ...ctx, [j.alias]: row, [j.table]: row };
        if (j.type === 'cross' || !j.left
          || mockResolve(cand, j.left).value === mockResolve(cand, j.right).value) {
          next.push(cand); matched = true;
        }
      }
      if (!matched && (j.type === 'left' || j.type === 'full')) {
        next.push({ ...ctx, [j.alias]: nullRow, [j.table]: nullRow });
      }
    }
    ctxs = next;
  }
  ctxs = ctxs.filter((ctx) => mockWhere(ctx, where));

  // Expand star columns against the scopes in FROM/JOIN order.
  const scopes: [string, string][] = [[mainAlias, mainTable], ...joins.map((j) => [j.alias, j.table] as [string, string])];
  const cols: MockColExpr[] = [];
  for (const c of mockParseCols(head[2].replace(/^top\s+\d+\s+/i, ''))) {
    if (!c.star) { cols.push(c); continue; }
    const wanted = c.star === '*' ? scopes : scopes.filter(([a, t]) => a === mockUnquote(c.star.split('.')[0]) || t === mockUnquote(c.star.split('.')[0]));
    for (const [alias, table] of wanted) {
      for (const col of mockTables[table].columns) {
        cols.push({ raw: col.name, alias: col.name, agg: '', distinctAgg: false, ref: `${alias}.${col.name}`, star: '' });
      }
    }
  }
  const groupRefs = groupBy ? mockSplitTop(groupBy) : [];
  const hasAgg = cols.some((c) => c.agg);
  const aggValue = (c: MockColExpr, group: MockCtx[]): Cell => {
    if (c.agg === 'count' && c.ref === '*') return cell(String(group.length), 'int');
    const vals = group.map((ctx) => mockResolve(ctx, c.ref)).filter((v) => v.kind !== 'null');
    const uniq = c.distinctAgg ? [...new Map(vals.map((v) => [v.value, v])).values()] : vals;
    if (c.agg === 'count') return cell(String(uniq.length), 'int');
    if (!uniq.length) return { kind: 'null', value: '' };
    const nums = uniq.map((v) => Number(v.value)).filter((n) => !Number.isNaN(n));
    if (c.agg === 'sum') return cell(String(nums.reduce((a, b) => a + b, 0)), 'float');
    if (c.agg === 'avg') return cell(String(nums.reduce((a, b) => a + b, 0) / Math.max(1, nums.length)), 'float');
    const sorted = [...uniq].sort((a, b) => compareValues(a.value, b.value));
    return c.agg === 'min' ? sorted[0] : sorted[sorted.length - 1];
  };
  let outRows: { row: Cell[]; ctx: MockCtx }[] = [];
  if (hasAgg || groupRefs.length) {
    const groups = new Map<string, MockCtx[]>();
    for (const ctx of ctxs) {
      const key = groupRefs.map((r) => mockResolve(ctx, r).value).join('\u0001');
      groups.set(key, [...(groups.get(key) ?? []), ctx]);
    }
    if (!groups.size && hasAgg && !groupRefs.length) groups.set('', []);
    for (const group of groups.values()) {
      const first = group[0] ?? {};
      const row = cols.map((c) => (c.agg ? aggValue(c, group) : mockResolve(first, c.ref)));
      outRows.push({ row, ctx: first });
    }
  } else {
    outRows = ctxs.map((ctx) => ({ row: cols.map((c) => mockResolve(ctx, c.ref)), ctx }));
  }
  if (having) {
    // HAVING in the mock compares output aliases (builder aliases agg cols).
    outRows = outRows.filter(({ row, ctx }) => {
      // Substitute aggregate expressions and output aliases with their
      // computed literals, then evaluate against the group context.
      let expr = having;
      cols.forEach((c, i) => {
        if (c.agg) {
          const re = new RegExp(c.agg.replace('-', '\\-') + '\\s*\\(\\s*(?:distinct\\s+)?[^)]*\\)', 'i');
          expr = expr.replace(re, row[i].kind === 'null' ? 'NULL' : row[i].value);
        }
      });
      cols.forEach((c, i) => {
        if (/^\w+$/.test(c.alias)) {
          expr = expr.replace(new RegExp('(^|\\s)' + c.alias + '(?=\\s*(=|!=|<>|>=|<=|>|<))', 'i'),
            '$1' + (row[i].kind === 'null' ? 'NULL' : row[i].value));
        }
      });
      return mockWhere(ctx, expr);
    });
  }
  if (distinct) {
    const seen = new Set<string>();
    outRows = outRows.filter(({ row }) => {
      const k = row.map((c) => c.kind + ':' + c.value).join('\u0001');
      if (seen.has(k)) return false; seen.add(k); return true;
    });
  }
  if (orderBy) {
    const terms = mockSplitTop(orderBy).map((t) => {
      const m = t.match(/^(.+?)(?:\s+(asc|desc))?$/i);
      return { ref: (m?.[1] ?? t).trim(), desc: /desc/i.test(m?.[2] ?? '') };
    });
    outRows.sort((a, b) => {
      for (const term of terms) {
        const colIdx = cols.findIndex((c) => c.alias === mockUnquote(term.ref.split('.').pop() ?? ''));
        const av = colIdx >= 0 ? a.row[colIdx] : mockResolve(a.ctx, term.ref);
        const bv = colIdx >= 0 ? b.row[colIdx] : mockResolve(b.ctx, term.ref);
        const cmp = compareValues(av.value, bv.value);
        if (cmp) return term.desc ? -cmp : cmp;
      }
      return 0;
    });
  }
  const sliced = outRows.slice(offset, limit > 0 ? offset + limit : undefined);
  return {
    columns: cols.map((c) => c.alias), rows: sliced.map((r) => r.row),
    rowsReturned: sliced.length, rowsAffected: 0, durationMs: 3,
    kind: 'select', truncated: false,
  };
}

// --- Studio Phase 4 mock Schema Designer ---
// Mirrors internal/designer semantics closely enough for browser
// preview/screenshots: reverse-engineer mockTables, diff the draft,
// destructive confirm "DROP", read-only cannot apply.
let mockDiagrams: Diagram[] = [];
let mockDiagramSeq = 0;
function mockLoadDiagram(): Diagram {
  const names = Object.keys(mockTables);
  const depth = new Map(names.map((n) => [n, 0]));
  for (let pass = 0; pass < names.length; pass += 1) {
    for (const n of names) {
      for (const fk of mockForeignKeys[n] ?? []) {
        if (fk.toTable !== n && depth.has(fk.toTable)) {
          depth.set(n, Math.max(depth.get(n) ?? 0, (depth.get(fk.toTable) ?? 0) + 1));
        }
      }
    }
  }
  const layerY = new Map<number, number>();
  const tables: DiagramTable[] = names
    .slice()
    .sort((a, b) => (depth.get(a) ?? 0) - (depth.get(b) ?? 0) || a.localeCompare(b))
    .map((name) => {
      const t = mockTables[name];
      const d = depth.get(name) ?? 0;
      const y = layerY.get(d) ?? 0;
      layerY.set(d, y + 44 + Math.min(t.columns.length, 10) * 20 + 36);
      return {
        id: 't:' + name, originalName: name, name, type: t.type ?? 'table',
        x: 24 + d * 312, y: 24 + y, deleted: false,
        columns: t.columns.map((c) => {
          const fk = (mockForeignKeys[name] ?? []).find((f) => f.fromColumn === c.name);
          return {
            ...emptyDesignerColumn(), id: `c:${name}.${c.name}`, originalName: c.name,
            name: c.name, type: c.type.replace(/\(.*\)$/, ''), nullable: !c.notNull,
            primaryKey: c.pk, hasDefault: c.hasDefault, defaultValue: c.defaultValue ?? '',
            refTable: fk?.toTable ?? '', refColumn: fk?.toColumn ?? '',
            onDelete: fk?.onDelete ?? '', onUpdate: fk?.onUpdate ?? '',
          };
        }),
        indexes: (mockIndexes[name] ?? []).map((ix) => ({
          id: `i:${name}.${ix.name}`, originalName: ix.name, name: ix.name,
          columns: [...ix.columns], unique: ix.unique,
        })),
      };
    });
  return {
    id: 0, profileId: mockSessionProfile?.id ?? 1,
    name: (mockSessionProfile?.name ?? 'mock') + ' schema',
    driver: mockSessionProfile?.driver ?? 'sqlite', tables,
  };
}
function mockDraftPreview(diagram: Diagram): DraftPreview {
  const q = quoteIdent;
  const changes: DraftChange[] = [];
  const statements: string[] = [];
  const issues: DiagramIssue[] = [];
  const finalNames = new Set(diagram.tables.filter((t) => !t.deleted).map((t) => t.name.toLowerCase()));
  const colSql = (c: DiagramColumn) => `${q(c.name)} ${c.type}${c.length && /CHAR/.test(c.type) ? `(${c.length})` : ''}${c.primaryKey ? ' PRIMARY KEY' : ''}${c.autoIncrement ? ' AUTOINCREMENT' : ''}${!c.nullable || c.primaryKey ? ' NOT NULL' : ''}${c.unique && !c.primaryKey ? ' UNIQUE' : ''}${c.refTable ? ` REFERENCES ${q(c.refTable)} (${q(c.refColumn)})${c.onDelete && c.onDelete !== 'NO ACTION' ? ' ON DELETE ' + c.onDelete : ''}` : ''}`;
  for (const t of diagram.tables) {
    if (t.deleted) {
      if (t.originalName) {
        changes.push({ kind: 'drop_table', table: t.originalName, detail: `Drop table ${t.originalName} (all rows deleted)`, destructive: true });
        statements.push(`DROP TABLE ${q(t.originalName)};`);
      }
      continue;
    }
    if (!t.columns.some((c) => c.primaryKey) && t.type !== 'view') {
      issues.push({ severity: 'warning', table: t.name, message: `Table ${t.name} has no primary key` });
    }
    for (const c of t.columns) {
      if (c.refTable && !finalNames.has(c.refTable.toLowerCase())) {
        issues.push({ severity: 'error', table: t.name, message: `Relationship ${t.name}.${c.name} references missing table ${c.refTable} (orphan foreign key)` });
      }
    }
    if (!t.originalName) {
      changes.push({ kind: 'create_table', table: t.name, detail: `Create table ${t.name} (${t.columns.length} columns)`, destructive: false });
      statements.push(`CREATE TABLE ${q(t.name)} (\n${t.columns.map((c) => '    ' + colSql(c)).join(',\n')}\n);`);
      for (const ix of t.indexes) {
        changes.push({ kind: 'add_index', table: t.name, detail: `Create ${ix.unique ? 'unique ' : ''}index ${ix.name} on ${t.name} (${ix.columns.join(', ')})`, destructive: false });
        statements.push(`CREATE ${ix.unique ? 'UNIQUE ' : ''}INDEX ${q(ix.name)} ON ${q(t.name)} (${ix.columns.map(q).join(', ')});`);
      }
      continue;
    }
    if (t.name !== t.originalName) {
      changes.push({ kind: 'rename_table', table: t.name, detail: `Rename table ${t.originalName} to ${t.name}`, destructive: false });
      statements.push(`ALTER TABLE ${q(t.originalName)} RENAME TO ${q(t.name)};`);
    }
    const live = mockTables[t.originalName];
    if (!live) continue;
    for (const c of t.columns) {
      if (!c.originalName) {
        changes.push({ kind: 'add_column', table: t.name, detail: `Add column ${t.name}.${c.name} ${c.type}${c.refTable ? ` -> ${c.refTable}.${c.refColumn} (${c.unique || c.primaryKey ? '1-1' : '1-N'})` : ''}`, destructive: false });
        statements.push(`ALTER TABLE ${q(t.name)} ADD COLUMN ${colSql(c)};`);
      } else if (c.name !== c.originalName) {
        changes.push({ kind: 'rename_column', table: t.name, detail: `Rename column ${t.name}.${c.originalName} to ${c.name}`, destructive: false });
        statements.push(`ALTER TABLE ${q(t.name)} RENAME COLUMN ${q(c.originalName)} TO ${q(c.name)};`);
      }
    }
    const kept = new Set(t.columns.map((c) => c.originalName).filter(Boolean));
    for (const lc of live.columns) {
      if (!kept.has(lc.name)) {
        changes.push({ kind: 'drop_column', table: t.name, detail: `Drop column ${t.name}.${lc.name} (data deleted)`, destructive: true });
        statements.push(`ALTER TABLE ${q(t.name)} DROP COLUMN ${q(lc.name)};`);
      }
    }
    const keptIx = new Set(t.indexes.map((ix) => ix.originalName).filter(Boolean));
    for (const ix of mockIndexes[t.originalName] ?? []) {
      if (!keptIx.has(ix.name)) {
        changes.push({ kind: 'drop_index', table: t.name, detail: `Drop index ${ix.name} on ${t.name}`, destructive: true });
        statements.push(`DROP INDEX ${q(ix.name)};`);
      }
    }
    for (const ix of t.indexes) {
      if (!ix.originalName) {
        changes.push({ kind: 'add_index', table: t.name, detail: `Create ${ix.unique ? 'unique ' : ''}index ${ix.name} on ${t.name} (${ix.columns.join(', ')})`, destructive: false });
        statements.push(`CREATE ${ix.unique ? 'UNIQUE ' : ''}INDEX ${q(ix.name)} ON ${q(t.name)} (${ix.columns.map(q).join(', ')});`);
      }
    }
  }
  const destructive = changes.some((c) => c.destructive);
  const valid = !issues.some((i) => i.severity === 'error');
  return {
    statements: valid ? statements : [], changes, issues,
    warnings: destructive ? ['Destructive changes delete data. Type DROP to confirm.'] : [],
    destructive, confirmText: destructive ? 'DROP' : '',
    transactional: (mockSessionProfile?.driver ?? 'sqlite') !== 'mysql',
    readOnly: mockSessionProfile?.readOnly ?? false, valid,
  };
}

// --- Studio Phases 5/6 mock data (browser preview only) ---
const mockPlannedChanges: PlannedChange[] = [
  { key:'table:+orders', kind:'table-added', table:'orders', summary:'Create table orders', up:['CREATE TABLE `orders` (\n    `id` BIGINT NOT NULL,\n    `user_id` BIGINT NOT NULL,\n    PRIMARY KEY (`id`),\n    FOREIGN KEY (`user_id`) REFERENCES `users` (`id`)\n);'], down:['DROP TABLE IF EXISTS `orders`;'], destructive:false, reversible:true, manual:false, warnings:[] },
  { key:'col:+users.phone', kind:'column-added', table:'users', summary:'Add column users.phone VARCHAR(32)', up:['ALTER TABLE `users` ADD COLUMN `phone` VARCHAR(32);'], down:['ALTER TABLE `users` DROP COLUMN `phone`;'], destructive:false, reversible:true, manual:false, warnings:[] },
  { key:'col:~users.status', kind:'column-changed', table:'users', summary:'Change column users.status: VARCHAR(100) to VARCHAR(20)', up:["ALTER TABLE `users` MODIFY COLUMN `status` VARCHAR(20) NOT NULL DEFAULT 'active';"], down:['ALTER TABLE `users` MODIFY COLUMN `status` VARCHAR(100);'], destructive:true, reversible:true, manual:false, warnings:['type narrowing VARCHAR(100) to VARCHAR(20) can truncate existing values'] },
  { key:'idx:+users.idx_users_email', kind:'index-added', table:'users', summary:'Create index idx_users_email on users (email)', up:['CREATE UNIQUE INDEX `idx_users_email` ON `users` (`email`);'], down:['DROP INDEX `idx_users_email` ON `users`;'], destructive:false, reversible:true, manual:false, warnings:[] },
  { key:'routine:+function.calc_total', kind:'routine-added', summary:'Create function calc_total', up:[], down:[], destructive:false, reversible:false, manual:true, irreversibleReason:'routine body is not introspected; create it from source control', warnings:[] },
  { key:'col:-users.legacy_flag', kind:'column-removed', table:'users', summary:'Drop column users.legacy_flag (data in this column is lost)', up:['ALTER TABLE `users` DROP COLUMN `legacy_flag`;'], down:['ALTER TABLE `users` ADD COLUMN `legacy_flag` TINYINT;'], destructive:true, reversible:true, manual:false, warnings:['down re-adds the column empty; dropped data is not restored'] },
];
let mockMigrations: SavedMigration[] = [];
let mockMigrationRuns: MigrationRun[] = [];
let mockComparisons: SavedComparison[] = [];
let mockMigrationSeq = 0;
function mockSideProfile(side: CompareSide): Profile | undefined {
  if (side.kind === 'snapshot') return undefined;
  const id = Number(side.id.replace('mock-session-', ''));
  return mockProfiles.find((p) => p.id === id);
}
function mockCompareResult(req: StudioCompareRequest): StudioCompareResult {
  const src = mockSideProfile(req.source);
  const tgt = mockSideProfile(req.target);
  const changes = mockPlannedChanges.filter((c) => !req.ignored.includes(c.key));
  return {
    diff: {
      sourceTables: 12, targetTables: 11, tablesAdded: ['orders'], tablesRemoved: [],
      tablesChanged: [{
        name: 'users',
        columnsAdded: [{ name:'phone', type:'VARCHAR(32)', notNull:false, hasDefault:false, pk:false }],
        columnsRemoved: [{ name:'legacy_flag', type:'TINYINT', notNull:false, hasDefault:false, pk:false }],
        columnsChanged: [{ name:'status', sourceType:'VARCHAR(20)', targetType:'VARCHAR(100)', sourceNotNull:true, targetNotNull:false, sourceDefault:"'active'", hasSourceDefault:true, hasTargetDefault:false }],
        indexesAdded: [{ name:'idx_users_email', unique:true, columns:['email'] }],
        indexesRemoved: [], foreignKeysAdded: [], foreignKeysRemoved: [],
      }],
      migrationSql: '-- Schema compare migration PREVIEW (mock)\n',
      routinesAdded: [{ name:'calc_total', kind:'function', schema:'' }],
      routinesRemoved: [],
    },
    sourceLabel: src?.name ?? 'snapshot A', targetLabel: tgt?.name ?? 'snapshot B',
    sourceEnv: src?.color ?? 'snapshot', targetEnv: tgt?.color ?? 'snapshot',
    sourceDriver: src?.driver ?? 'sqlite', targetDriver: tgt?.driver ?? 'mysql',
    targetReadOnly: Boolean(tgt?.readOnly),
    routinesNote: 'Routine bodies and check constraints are not introspected; view definitions compare only where the driver exposes them. (mock)',
    changes, ignored: req.ignored,
  };
}
function mockPlan(req: GeneratePlanRequest): MigrationPlan {
  const cmp = mockCompareResult(req);
  const name = req.name || 'sync target to source';
  const version = '20261217023000_' + name.toLowerCase().replace(/[^a-z0-9]+/g, '_');
  const render = (dir: 'up'|'down') => `-- Migration ${version} (${dir}) — generated by Database Engineering Studio. (mock)\n\n` +
    (dir === 'down' ? [...cmp.changes].reverse() : cmp.changes)
      .map((c) => `-- [${c.kind}] ${c.summary}\n` + (c.manual && dir === 'up'
        ? `-- MANUAL (not executed): ${c.irreversibleReason}\n`
        : (dir === 'up' ? c.up : c.down).join('\n') + '\n')).join('\n');
  return {
    name, version, sourceLabel: cmp.sourceLabel, targetLabel: cmp.targetLabel,
    targetDriver: cmp.targetDriver, changes: cmp.changes,
    upSql: render('up'), downSql: render('down'),
    checksum: '9f2c41aa07b3d5e68c1f04a2b7d93e5c6a81f04b2d7e93c5a6b81f04d2e7c93a5b6',
    destructive: cmp.changes.some((c) => c.destructive),
    irreversible: cmp.changes.some((c) => !c.reversible || c.manual),
    warnings: cmp.changes.flatMap((c) => c.warnings.map((w) => `${c.summary}: ${w}`)),
    ignored: req.ignored,
  };
}


// Studio Phase 11 mock catalogue (sample data, browser preview only).
let mockBackupSeq = 4;
let mockBackups: BackupEntry[] = [
  { id:3, jobId:1, profileId:1, profileName:'atuthin-local', driver:'sqlite', scope:'full',
    filePath:'~/Backups/atuthin-20261217-020000.db.gz', kind:'sqlite-file', bytes:1843200,
    sha256:'a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f90',
    compressed:true, encrypted:false, status:'verified',
    verifyDetail:'Checksum, integrity and restore test passed. Restore test: pass.',
    tables:[{name:'courses',rows:385},{name:'lessons',rows:39736},{name:'users',rows:1284}],
    totalRows:41405, fileExists:true, createdAt:'2026-12-17T02:00:00Z', verifiedAt:'2026-12-17T02:00:04Z' },
  { id:2, jobId:0, profileId:1, profileName:'atuthin-local', driver:'sqlite', scope:'table', table:'users',
    filePath:'~/Backups/atuthin-20261216-213000-users.sql.gz.enc', kind:'sql', bytes:92160,
    sha256:'b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f90a1',
    compressed:true, encrypted:true, status:'unverified', verifyDetail:'',
    tables:[{name:'users',rows:1279}], totalRows:1279, fileExists:true,
    createdAt:'2026-12-16T21:30:00Z' },
  { id:1, jobId:1, profileId:1, profileName:'atuthin-local', driver:'sqlite', scope:'full',
    filePath:'~/Backups/atuthin-20261216-020000.db.gz', kind:'sqlite-file', bytes:1794048,
    sha256:'c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2',
    compressed:true, encrypted:false, status:'failed',
    verifyDetail:'Verification failed — see checks.',
    tables:[{name:'courses',rows:385},{name:'lessons',rows:39610},{name:'users',rows:1279}],
    totalRows:41274, fileExists:true, createdAt:'2026-12-16T02:00:00Z', verifiedAt:'2026-12-16T02:01:00Z' },
];
let mockBackupJobs: BackupJob[] = [
  { id:1, name:'nightly-atuthin', profileId:1, scope:'full', table:'', folder:'~/Backups',
    frequency:'daily', timeOfDay:'02:00', weekday:1, compress:true, keepN:7, keepDays:30,
    enabled:true, lastRunAt:'2026-12-17T02:00:00Z', lastStatus:'ok: atuthin-20261217-020000.db.gz',
    nextRunAt:'2026-12-18T02:00:00Z', createdAt:'2026-12-10T09:00:00Z' },
];



// Studio Phases 9+10 mock pipelines/suites (sample data, browser preview only).
let mockPipelineSeq = 3;
let mockPipelines: Pipeline[] = [
  { id:1, name:'lessons-csv-import', description:'Import lesson rows from CSV with cleaning',
    source:{ kind:'file', filePath:'~/Downloads/lessons.csv', fileFormat:'csv' },
    target:{ kind:'table', table:'lessons', profile:'atuthin-local', profileId:1 },
    mappings:[
      { source:'id', target:'id', type:'int' },
      { source:'title', target:'title', transform:'trim | collapse-space' },
      { source:'course_id', target:'course_id', type:'int' },
    ],
    validations:[
      { column:'title', kind:'required' },
      { column:'id', kind:'unique' },
    ],
    cleaning:{ trim:true, collapseSpace:true, dedupe:true, dedupeColumns:['id'] },
    batchSize:500, onValidationError:'skip',
    createdAt:'2026-12-15T09:00:00Z', updatedAt:'2026-12-16T18:00:00Z' },
  { id:2, name:'users-to-reporting', description:'Copy users into the reporting table',
    source:{ kind:'table', table:'users', profile:'atuthin-local', profileId:1 },
    target:{ kind:'table', table:'users_reporting', profile:'atuthin-local', profileId:1 },
    mappings:[
      { source:'id', target:'id', type:'int' },
      { source:'name', target:'name', transform:'trim | title' },
      { source:'email', target:'email', transform:'trim | lower' },
    ],
    validations:[{ column:'email', kind:'regex', param:'^[^@\\s]+@[^@\\s]+\\.[^@\\s]+$' }],
    cleaning:{ trim:true, collapseSpace:false, dedupe:true, dedupeColumns:['email'] },
    batchSize:200, onValidationError:'skip',
    createdAt:'2026-12-14T09:00:00Z', updatedAt:'2026-12-16T17:00:00Z' },
];
let mockPipelineRuns: PipelineRun[] = [
  { id:2, pipelineId:1, pipeline:'lessons-csv-import', status:'ok', scanned:1204, inserted:1198,
    skipped:6, duplicates:2, batches:[
      { index:0, status:'ok', rows:500, inserted:500 },
      { index:1, status:'ok', rows:500, inserted:500 },
      { index:2, status:'ok', rows:198, inserted:198 },
    ], startedAt:'2026-12-16T18:02:00Z', finishedAt:'2026-12-16T18:02:03Z', durationMs:3100 },
  { id:1, pipelineId:2, pipeline:'users-to-reporting', status:'partial', scanned:1284, inserted:400,
    skipped:3, duplicates:1, error:'Batch 3 failed and rolled back: UNIQUE constraint failed: users_reporting.email. Retry is explicit — use Retry failed batch.',
    batches:[
      { index:0, status:'ok', rows:200, inserted:200 },
      { index:1, status:'ok', rows:200, inserted:200 },
      { index:2, status:'failed', rows:200, inserted:0, error:'UNIQUE constraint failed: users_reporting.email' },
    ], startedAt:'2026-12-16T17:05:00Z', finishedAt:'2026-12-16T17:05:02Z', durationMs:2100 },
];
let mockSuiteSeq = 2;
let mockSuites: TestSuite[] = [
  { id:1, name:'atuthin-data-quality', description:'Core schema and integrity checks',
    profile:'atuthin-local', profileId:1,
    tests:[
      { name:'lessons schema', kind:'schema', enabled:true, table:'lessons', columns:['id:INT','title','course_id'] },
      { name:'lessons course FK', kind:'constraint', enabled:true, table:'lessons' },
      { name:'duplicate lesson ids', kind:'duplicates', enabled:true, table:'lessons', columns:['id'] },
      { name:'lesson titles not null', kind:'nulls', enabled:true, table:'lessons', columns:['title'] },
      { name:'users integrity', kind:'integrity', enabled:true, table:'users', minRows:1 },
      { name:'courses exist', kind:'sql', enabled:true, sql:'SELECT COUNT(*) > 0 FROM courses', expect:'truthy' },
      { name:'add index migration', kind:'migration', enabled:true,
        sql:'CREATE TABLE scratch_check (id INTEGER PRIMARY KEY);', downSql:'DROP TABLE scratch_check;' },
    ],
    seeds:[{ name:'sample users', table:'users', count:20, seed:42 }],
    createdAt:'2026-12-15T09:00:00Z', updatedAt:'2026-12-16T18:00:00Z' },
];
let mockReports: TestReport[] = [
  { id:1, suiteId:1, suite:'atuthin-data-quality', profile:'atuthin-local',
    passed:6, failed:1, skipped:0, errors:0,
    results:[
      { name:'lessons schema', kind:'schema', status:'pass', detail:'Table lessons exists with 8 column(s), primary key present', durationMs:4 },
      { name:'lessons course FK', kind:'constraint', status:'fail', detail:'3 orphan row(s) in course_id -> courses.id', durationMs:18 },
      { name:'duplicate lesson ids', kind:'duplicates', status:'pass', detail:'No duplicates on (id)', durationMs:12 },
      { name:'lesson titles not null', kind:'nulls', status:'pass', detail:'No NULLs in title', durationMs:9 },
      { name:'users integrity', kind:'integrity', status:'pass', detail:'Table users holds 1284 row(s); integrity checks pass', durationMs:15 },
      { name:'courses exist', kind:'sql', status:'pass', detail:'Assertion is truthy (1)', durationMs:2 },
      { name:'add index migration', kind:'migration', status:'pass', detail:'Up applied on scratch SQLite (0 table(s) before, 1 after); down reversed it cleanly', durationMs:3 },
    ], startedAt:'2026-12-16T18:10:00Z', finishedAt:'2026-12-16T18:10:01Z', durationMs:63 },
];

// Studio Phase 12 mock project (sample data, browser preview only).
const mockProject: ProjectInfo = {
  path: '~/projects/atuthin-db',
  config: { format:'dbes-project', version:1, name:'AtuThin DB',
    description:'Schema, migrations and queries for the learning platform.',
    environments: [
      { name:'dev', connection:{ profileName:'atuthin-local', profileId:1, driver:'sqlite' } },
      { name:'staging', connection:{ profileName:'atuthin-staging', driver:'postgres' } },
      { name:'prod', connection:{ profileName:'atuthin-prod', driver:'postgres' } },
    ],
    createdAt:'2026-12-10T09:00:00Z', updatedAt:'2026-12-16T18:30:00Z' },
  files: [
    { path:'README.md', kind:'other', bytes:812 },
    { path:'database/migrations/202612150001_add_lessons.up.sql', kind:'migration', bytes:2048 },
    { path:'database/migrations/202612150001_add_lessons.down.sql', kind:'migration', bytes:512 },
    { path:'database/schema/atuthin-local-20261216-183000.json', kind:'snapshot', bytes:184320 },
    { path:'database/seeds/demo-users.sql', kind:'seed', bytes:1024 },
    { path:'diagrams/atuthin-erd.json', kind:'diagram', bytes:8192 },
    { path:'pipelines/nightly-export.json', kind:'pipeline', bytes:640 },
    { path:'project.json', kind:'config', bytes:640 },
    { path:'queries/top-courses.sql', kind:'query', bytes:256 },
    { path:'tests/users-not-null.json', kind:'test', bytes:384 },
  ],
  git: { isRepo:true, branch:'main',
    dirtyFiles:['database/schema/atuthin-local-20261216-183000.json'],
    ahead:1, behind:0, lastCommit:'a1b2c3d Add lessons migration (2 hours ago)',
    note:'1 changed file(s) not committed. The app never commits without your action.' },
};
let mockRecents: RecentProject[] = [
  { path:'~/projects/atuthin-db', name:'AtuThin DB', lastOpenedAt:'2026-12-17T01:30:00Z', exists:true },
  { path:'~/projects/shop-db', name:'Shop DB', lastOpenedAt:'2026-12-15T14:00:00Z', exists:true },
];

// Browser-preview only: ?pro=1 simulates a Professional licence
// entitling audit-export (sample data). Never affects the real
// Wails backend, which verifies the licence offline.
const mockProEntitled = (): boolean => {
  try { return new URLSearchParams(window.location.search).get('pro') === '1'; }
  catch { return false; }
};
let mockAuditExportPolicy: AuditExportPolicy = {
  enabled: false, frequency: 'daily', retentionDays: 365, redactLiterals: true,
};

const mockApi: Api = {
  async ListProfiles() {
    return [...mockProfiles];
  },
  async SaveProfile(p) {
    // Strip transient secrets like the real backend: the password goes to
    // the keyring, only hasPassword/secretRef stay on the profile.
    const { password, draftToken, sshPassword, sshKeyPassphrase, sshClearKeyPassphrase, ...rest } = p;
    const id = p.id || Math.max(0, ...mockProfiles.map((x) => x.id)) + 1;
    const hasPassword = p.hasPassword || Boolean(password) || Boolean(draftToken);
    const saved: Profile = {
      ...rest,
      id,
      hasPassword,
      sshHasPassword: p.sshHasPassword || Boolean(sshPassword),
      sshHasKeyPassphrase: sshClearKeyPassphrase ? false
        : p.sshHasKeyPassphrase || Boolean(sshKeyPassphrase),
      secretRef: hasPassword ? p.secretRef || `mock-secret-${id}` : '',
      readOnly: p.color === 'prod' ? true : p.readOnly,
    };
    mockProfiles = [...mockProfiles.filter((x) => x.id !== saved.id), saved];
    return saved;
  },
  async DeleteProfile(id) {
    mockProfiles = mockProfiles.filter((x) => x.id !== id);
  },
  async SetProfileFavourite(id, favourite) {
    const profile = mockProfiles.find((x) => x.id === id);
    if (!profile) throw new Error('profile_not_found: Profile not found');
    const updated = { ...profile, favourite };
    mockProfiles = mockProfiles.map((x) => (x.id === id ? updated : x));
    return updated;
  },
  async DuplicateProfile(id) {
    const source = mockProfiles.find((x) => x.id === id);
    if (!source) throw new Error('profile_not_found: Profile not found');
    const taken = new Set(mockProfiles.map((x) => x.name.toLowerCase()));
    let name = `${source.name} copy`;
    for (let n = 2; taken.has(name.toLowerCase()); n++) name = `${source.name} copy ${n}`;
    const dup: Profile = {
      ...source, id: Math.max(0, ...mockProfiles.map((x) => x.id)) + 1, name,
      favourite: false, lastUsedAt: '', lastTestAt: '', lastTestOk: false,
      lastTestError: '', replicaProfileIds: [],
      secretRef: source.secretRef ? `mock-secret-copy-${Date.now()}` : '',
    };
    mockProfiles = [...mockProfiles, dup];
    return dup;
  },
  async GetPoolStatus(sessionId) {
    if (!mockSessionProfile || !sessionId) {
      return { supported:false, driver:'', open:0, inUse:0, idle:0, waitCount:0,
        waitDurationMs:0, maxOpen:0, note:'Not connected — pool status n/a.' };
    }
    return { supported:true, driver:mockSessionProfile.driver, open:2, inUse:1, idle:1,
      waitCount:0, waitDurationMs:0, maxOpen:0,
      note:`Live pool of this app to ${mockSessionProfile.name} (mock sample data).` };
  },
  async ListRoutines() {
    return {
      supported:true, driver:mockSessionProfile?.driver ?? 'sqlite',
      note:'SQLite supports triggers only — no stored functions or procedures. (mock sample data)',
      routines:[
        { name:'trg_orders_audit', kind:'trigger', schema:'', table:'orders' },
        { name:'trg_users_touch', kind:'trigger', schema:'', table:'users' },
      ],
    };
  },
  async GetObjectProperties(sessionId, table) {
    const detail = await mockApi.DescribeTable(sessionId, table);
    return { detail, sizeBytes: detail.table.rowEstimate * 4096,
      sizeNote:'Total size incl. indexes, from the driver catalog. (mock sample data)' };
  },
  async DetectStatementParameters(sql) { return mockDetectParams(sql); },
  async RunQueryTabParams(sessionId, tabId, sql, params) {
    // Mock only: substitute prompted values as quoted literals so the
    // fake parser can run. The real backend binds driver arguments —
    // values are never interpolated there.
    let positional = 0;
    const rendered = sql.replace(/:([A-Za-z_][A-Za-z0-9_]*)|\?/g, (_m, name) => {
      const key = name ?? `?${++positional}`;
      const value = params.find((x) => (x.position > 0 ? `?${x.position}` : x.name) === key);
      if (!value) throw new Error(`invalid_parameter: Parameter ${key} needs a value`);
      if (value.isNull) return 'NULL';
      if (value.type === 'number') return String(Number(value.value));
      if (value.type === 'bool') return value.value === 'true' ? '1' : '0';
      return `'${value.value.replace(/'/g, "''")}'`;
    });
    const out = await mockApi.RunQueryTab(sessionId, tabId, rendered);
    const tx = mockTx.get(tabId);
    if (tx?.active) {
      tx.statements += out.length;
      out.forEach((stmt) => { if (stmt.result) stmt.result.routedTo = 'transaction'; });
    }
    return out;
  },
  async BeginTransaction(sessionId, tabId) {
    if (mockSessionProfile?.readOnly) {
      throw new Error('read_only: This connection is read-only — write transactions cannot be started on it');
    }
    if (mockTx.get(tabId)?.active) throw new Error('tx_active: This tab already has an open transaction — commit or roll back first');
    const state = { ...mockTxState(sessionId, tabId), active:true,
      startedAt:new Date().toISOString(), statements:0 };
    mockTx.set(tabId, state);
    return state;
  },
  async CommitTransaction(sessionId, tabId) {
    if (!mockTx.get(tabId)?.active) throw new Error('tx_none: This tab has no open transaction');
    mockTx.delete(tabId);
    return mockTxState(sessionId, tabId);
  },
  async RollbackTransaction(sessionId, tabId) {
    if (!mockTx.get(tabId)?.active) throw new Error('tx_none: This tab has no open transaction');
    mockTx.delete(tabId);
    return mockTxState(sessionId, tabId);
  },
  async GetTransactionState(sessionId, tabId) { return mockTxState(sessionId, tabId); },
  async TestConnection(p) {
    const version = mockVersions[p.driver] ?? '0.0.0';
    return {
      ok: true, serverVersion: `${version} (mock)`,
      database: p.driver === 'sqlite' ? p.path : p.database,
      readOnly: p.readOnly, durationMs: 4,
      message: `${p.driver} ${version} (mock) · 4 ms`,
    };
  },
  async ConnectProfile(id) {
    const profile = mockProfiles.find((x) => x.id === id);
    if (!profile) throw new Error('profile_not_found: Profile not found');
    if (profile.driver === 'redis' || profile.driver === 'mongodb') {
      throw new Error('unsupported_driver: ' + profile.driver + ' profiles have no SQL session — open them in the Explore tab');
    }
    mockSessionProfile = profile;
    const replica = (profile.replicaProfileIds ?? [])
      .map((rid) => mockProfiles.find((x) => x.id === rid))
      .find((x) => x && x.driver === profile.driver);
    return {
      id: `mock-session-${profile.id}`, profileId: profile.id, profileName: profile.name,
      driver: profile.driver, readOnly: profile.readOnly,
      serverVersion: `${mockVersions[profile.driver] ?? '0.0.0'} (mock)`,
      replicaName: replica?.name,
    };
  },
  async Disconnect() {
    mockSessionProfile = null;
    mockTx.clear(); // auto-rollback, like the real backend
  },
  async PingSession() { /* mock session never drops */ },
  async ReconnectSession(sessionId) {
    const profile = mockSessionProfile;
    if (!profile) throw new Error('session_not_found: Session is not connected — reconnect the profile');
    return {
      id: sessionId, profileId: profile.id, profileName: profile.name,
      driver: profile.driver, readOnly: profile.readOnly,
      serverVersion: `${mockVersions[profile.driver] ?? '0.0.0'} (mock)`,
    };
  },
  async RecoveryNote() { return ''; },
  async ListTables() {
    return Object.keys(mockTables).map((name) => ({
      name, type: mockTables[name].type ?? 'table',
      rowEstimate: mockTables[name].rows.length,
    }));
  },
  async DescribeTable(_sessionId, table) {
    const t = mockTables[table];
    if (!t) throw new Error('unknown_table: Table not found: ' + table);
    const { editable, editReason } = mockEditable(table);
    return {
      table: { name: table, type: t.type ?? 'table', rowEstimate: t.rows.length },
      columns: t.columns,
      indexes: mockIndexes[table] ?? [],
      foreignKeys: mockForeignKeys[table] ?? [],
      editable,
      editReason,
      keyColumns: mockKeyColumns(table),
    };
  },
  async FetchPage(_sessionId, req) {
    const t = mockTables[req.table];
    if (!t) throw new Error('unknown_table: Table not found: ' + req.table);
    let rows = [...t.rows];
    for (const f of req.filters ?? []) {
      const idx = t.columns.findIndex((c) => c.name === f.column);
      if (idx >= 0) rows = rows.filter((r) => mockFilterMatch(r[idx], f));
    }
    if (req.search) {
      const term = req.search.toLowerCase();
      rows = rows.filter((r) => r.some((c) => c.value.toLowerCase().includes(term)));
    }
    const sortSpecs = req.sorts?.length ? req.sorts
      : req.sortColumn ? [{ column: req.sortColumn, desc: req.sortDesc }] : [];
    if (sortSpecs.length) {
      rows.sort((a, b) => {
        for (const spec of sortSpecs) {
          const idx = t.columns.findIndex((c) => c.name === spec.column);
          if (idx < 0) continue;
          const cmp = a[idx].value.localeCompare(b[idx].value, undefined, { numeric: true });
          if (cmp !== 0) return spec.desc ? -cmp : cmp;
        }
        return 0;
      });
    }
    const start = (req.page - 1) * req.pageSize;
    const pageRows = rows.slice(start, start + req.pageSize);
    return {
      table: req.table, columns: t.columns, rows: pageRows,
      page: req.page, pageSize: req.pageSize,
      hasMore: start + req.pageSize < rows.length, durationMs: 2,
      routedTo: mockRoutedTo(true),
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
    const evaluated = isSelect ? mockSelect(sql) : null;
    const result: QueryResult = evaluated ?? (isSelect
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
        });
    result.routedTo = mockRoutedTo(isSelect);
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
  async ParseConnectionURL(rawURL) {
    let url: URL;
    try {
      url = new URL(rawURL.trim());
    } catch {
      throw new Error('invalid_url: That does not look like a connection URL');
    }
    const scheme = url.protocol.replace(/:$/, '').toLowerCase();
    const driver = scheme === 'mysql' || scheme === 'mariadb'
      ? 'mysql'
      : scheme === 'postgres' || scheme === 'postgresql'
        ? 'postgres'
        : scheme === 'sqlserver' || scheme === 'mssql'
          ? 'sqlserver'
          : scheme === 'oracle'
            ? 'oracle'
            : '';
    if (!driver) {
      throw new Error(`unsupported_scheme: Only mysql://, postgres://, sqlserver:// and oracle:// URLs are supported (got ${scheme}://)`);
    }
    const host = url.hostname;
    if (!host) throw new Error('invalid_url: Connection URL has no host');
    const sid = url.searchParams.get('sid');
    const database = sid ? `sid:${sid}` : decodeURIComponent(url.pathname.replace(/^\//, ''));
    const passwordSet = Boolean(url.password);
    const sslMode = (url.searchParams.get('sslmode') ?? url.searchParams.get('ssl-mode') ?? '').toLowerCase();
    const tlsMode: TlsMode = sslMode === 'disable' || sslMode === 'disabled'
      ? 'disable'
      : sslMode.startsWith('require') || sslMode.startsWith('verify')
        ? 'required'
        : 'preferred';
    const isProd = /(^|[.-])prod(uction)?([.-]|$)/i.test(host);
    const isStaging = /(^|[.-])(staging|stage|dev)([.-]|$)/i.test(host);
    const profile: Profile = {
      ...mockProfileBase,
      id: 0,
      name: database ? `${database}-${isProd ? 'prod' : isStaging ? 'staging' : 'local'}` : host,
      driver,
      host,
      port: url.port ? Number(url.port) : driver === 'mysql' ? 3306 : driver === 'sqlserver' ? 1433 : driver === 'oracle' ? 1521 : 5432,
      database,
      username: decodeURIComponent(url.username),
      schema: driver === 'postgres'
        ? url.searchParams.get('schema') ?? url.searchParams.get('search_path') ?? 'public'
        : driver === 'sqlserver'
          ? url.searchParams.get('schema') ?? 'dbo'
          : driver === 'oracle'
            ? url.searchParams.get('schema') ?? ''
            : '',
      tlsMode,
      color: isProd ? 'prod' : isStaging ? 'staging' : 'local',
      readOnly: isProd,
    };
    return { profile, passwordSet, draftToken: passwordSet ? 'mock-token' : '' };
  },
  async PickSQLiteFile() {
    return '/home/user/sample.db';
  },
  async PreviewChanges(_sessionId, cs) {
    if (!mockTables[cs.table]) throw new Error('unknown_table: Table not found: ' + cs.table);
    return buildMockPreview(cs);
  },
  async ApplyChanges(_sessionId, cs) {
    if (mockSessionProfile?.readOnly) {
      throw new Error('read_only: This connection is read-only — changes cannot be applied');
    }
    const t = mockTables[cs.table];
    if (!t) throw new Error('unknown_table: Table not found: ' + cs.table);
    if (!mockEditable(cs.table).editable) {
      throw new Error('not_editable: ' + (mockEditable(cs.table).editReason ?? 'Table is not editable'));
    }
    const started = Date.now();
    const preview = buildMockPreview(cs);
    let affected = 0;
    const byKind: Record<string, number> = {};
    for (const u of cs.updates) {
      const rowIdx = findMockRow(cs.table, u.key);
      const colIdx = t.columns.findIndex((c) => c.name === u.column);
      if (rowIdx < 0 || colIdx < 0) {
        throw new Error(`row_not_found: No row in ${cs.table} matches the key for ${u.column} — it may have changed; refresh and retry`);
      }
      t.rows[rowIdx][colIdx] = cellFromValue(t.columns[colIdx], u.value);
      affected += 1;
      byKind.update = (byKind.update ?? 0) + 1;
    }
    for (const ins of cs.inserts) {
      const row = t.columns.map((col) => {
        const kv = ins.values.find((v) => v.column === col.name);
        if (kv) return cellFromValue(col, kv.value);
        if (col.pk) {
          const max = Math.max(0, ...t.rows.map((r) => Number(r[t.columns.indexOf(col)].value) || 0));
          return cell(String(max + 1), 'int');
        }
        if (col.hasDefault && col.defaultValue) {
          return cellFromValue(col, { isNull: false, value: col.defaultValue.replace(/^'(.*)'$/, '$1') });
        }
        return { kind: 'null', value: '' };
      });
      t.rows.push(row);
      affected += 1;
      byKind.insert = (byKind.insert ?? 0) + 1;
    }
    for (const del of cs.deletes) {
      const rowIdx = findMockRow(cs.table, del.key);
      if (rowIdx < 0) {
        throw new Error(`row_not_found: No row in ${cs.table} matches a delete key — refresh and retry`);
      }
      t.rows.splice(rowIdx, 1);
      affected += 1;
      byKind.delete = (byKind.delete ?? 0) + 1;
    }
    for (const [kind, count] of Object.entries(byKind)) {
      mockAuditSeq += 1;
      mockAudit = [{
        id: mockAuditSeq,
        profileId: mockSessionProfile?.id ?? 0,
        profileName: mockSessionProfile?.name ?? '(mock)',
        table: cs.table, kind, affected: count,
        sqlPreview: preview.statements.filter((st) => st.kind === kind).map((st) => st.sql).join('\n'),
        createdAt: new Date().toISOString(),
      }, ...mockAudit];
    }
    return { affected, statements: preview.statements.length, durationMs: Math.max(1, Date.now() - started) };
  },
  async ClassifyQuery(_sessionId, sql) {
    return mockClassify(sql);
  },
  async FetchRowDetail(_sessionId, table, key) {
    const t = mockTables[table];
    if (!t) throw new Error('unknown_table: Table not found: ' + table);
    const idx = findMockRow(table, key);
    if (idx < 0) throw new Error('row_not_found: Row not found in ' + table);
    const row = t.rows[idx];
    const values = t.columns.map((col, i) => ({
      column: col.name,
      value: { isNull: row[i].kind === 'null', value: row[i].value },
    }));
    return { table, columns: t.columns, row, insertSql: mockInsertSQL(table, values) };
  },
  async InsertSQLForRow(_sessionId, table, values) {
    if (!mockTables[table]) throw new Error('unknown_table: Table not found: ' + table);
    return mockInsertSQL(table, values);
  },
  async ReferencedBy(_sessionId, table, key) {
    const out: ReferencedBy[] = [];
    for (const [fromTable, fks] of Object.entries(mockForeignKeys)) {
      for (const fk of fks) {
        if (fk.toTable !== table) continue;
        const keyValue = key.find((k) => k.column === fk.toColumn)?.value;
        if (!keyValue || keyValue.isNull) continue;
        const child = mockTables[fromTable];
        const idx = child.columns.findIndex((c) => c.name === fk.fromColumn);
        const count = child.rows.filter(
          (r) => r[idx].kind !== 'null' && r[idx].value === keyValue.value,
        ).length;
        out.push({ fromTable, fromColumn: fk.fromColumn, toColumn: fk.toColumn, count });
      }
    }
    return out;
  },
  async ListAudit(limit) {
    return mockAudit.slice(0, limit);
  },
  async GetUIState() {
    return { ...mockUIState };
  },
  async SetUIState(state) {
    mockUIState = { ...state };
  },
  async SecretStoreInfo() {
    return { backend: 'keyring' };
  },
  async RunQueryTab(sessionId,tabId,sql){
    const spans=mockSplit(sql);
    const out:StatementResult[]=[];
    for(let i=0;i<spans.length;i++){
      await new Promise(r=>setTimeout(r,120));
      if(mockCancelledTabs.has(tabId)){ mockCancelledTabs.delete(tabId);
        out.push({index:i,sql:spans[i].sql,result:null,error:'cancelled: Query cancelled'}); break; }
      try{ const result=await mockApi.RunQuery(sessionId,spans[i].sql);
        out.push({index:i,sql:spans[i].sql,result,error:''});
      }catch(e){ out.push({index:i,sql:spans[i].sql,result:null,error:errorMessage(e)}); break; }
    }
    return out;
  },
  async SplitSQL(_sessionId,sql){ return mockSplit(sql); },
  async CancelQuery(tabId){ mockCancelledTabs.add(tabId); },
  async ListSavedQueries(){ return [...mockSaved].sort((a,b)=>Number(b.pinned??false)-Number(a.pinned??false)||a.name.localeCompare(b.name)); },
  async SaveSavedQuery(q){
    const saved={...q,id:q.id||Math.max(0,...mockSaved.map(x=>x.id))+1,createdAt:q.createdAt||new Date().toISOString()};
    mockSaved=[...mockSaved.filter(x=>x.id!==saved.id),saved]; lsSet('saved',mockSaved); return saved;
  },
  async DeleteSavedQuery(id){ mockSaved=mockSaved.filter(x=>x.id!==id); lsSet('saved',mockSaved); },
  async SearchHistory(query,limit){
    const q=query.trim().toLowerCase();
    return mockHistory.filter(h=>!q||h.sql.toLowerCase().includes(q)).slice(0,limit);
  },
  async GetSettings(){ return {...mockSettings,pinnedTables:[...mockSettings.pinnedTables],recentTables:[...mockSettings.recentTables]}; },
  async SaveSettings(next){ mockSettings={...next}; lsSet('settings',mockSettings); },
  async GetQueryTabs(){ return mockTabs.map(t=>({...t})); },
  async SaveQueryTabs(tabs){ mockTabs=tabs.map(t=>({...t})); lsSet('tabs',mockTabs); },
  async ExportData(_sessionId,req){
    const rows=req.scope==='page'?(req.page?.pageSize??100):req.scope==='query'?2:(mockTables[req.table]?.rows.length??0)*40;
    await mockJob('export:progress',req.jobId,rows);
    const plugin=mockPlugins.find(p=>req.format===`plugin:${p.id}`&&p.enabled);
    if(req.format.startsWith('plugin:')&&!plugin) throw new Error(`plugin_disabled: Exporter plugin ${req.format.slice(7)} is not installed or is disabled`);
    const ext=plugin?.extension??req.format;
    return {filePath:req.filePath||`~/Downloads/${req.table||'query'}-export.${ext}`,rows,bytes:rows*64,format:req.format};
  },
  async CancelJob(jobId){ mockCancelledJobs.add(jobId); },
  async GenerateCode(_sessionId,table,target){ return mockCodegen(table,target); },
  async ColumnStats(_sessionId,table,column){
    const t=mockTables[table]; if(!t) throw new Error('unknown_table: Table not found: '+table);
    const idx=t.columns.findIndex(c=>c.name===column); if(idx<0) throw new Error('unknown_column: '+column);
    const vals=t.rows.map(r=>r[idx]); const nonNull=vals.filter(c=>c.kind!=='null');
    const sorted=[...nonNull].sort((a,b)=>compareValues(a.value,b.value));
    return {table,column,totalRows:t.rows.length,nullCount:vals.length-nonNull.length,
      distinctCount:new Set(nonNull.map(c=>c.value)).size,
      nullPercent:t.rows.length?Math.round((vals.length-nonNull.length)/t.rows.length*1000)/10:0,
      min:sorted[0]?.value??'',max:sorted[sorted.length-1]?.value??'',
      maxLength:Math.max(0,...nonNull.map(c=>c.value.length)),cached:false,
      fullScanHint:t.rows.length>100000};
  },
  async BackupDatabase(_sessionId,jobId){
    const tables=Object.keys(mockTables).length;
    const rows=Object.values(mockTables).reduce((n,t)=>n+t.rows.length,0)*40;
    await mockJob('backup:progress',jobId,rows);
    return {filePath:`~/Downloads/backup-${new Date().toISOString().slice(0,10)}.sql`,tables,rows,bytes:rows*64};
  },
  async PickCSVFile(){ return '~/Downloads/customers.csv'; },
  async PreviewCSV(){
    return {
      headers:['id','name','phone','city','balance','joined'],
      rows:[
        ['101','Aung Khant','09-111-222333','Yangon','150000','2026-01-05'],
        ['102','Su Myat','09-222-333444','Mandalay','0','2026-02-11'],
        ['103','Nyi Nyi','','Bago','27500','2026-03-01'],
        ['104','Ei Ei','09-444-555666','Yangon','','2026-03-19'],
        ['105','Thura','09-555-666777','Taunggyi','98000','2026-04-02'],
        ['106','Moe Moe','09-666-777888','Yangon','45000','2026-04-25'],
      ],
      inferredTypes:['int','text','text','text','int','date'],
      hasHeader:true,format:'csv',sheetNames:[],totalRows:1240,
    };
  },
  async ImportCSV(_sessionId,req){
    if(mockSessionProfile?.readOnly) throw new Error('read_only: This connection is read-only — import is disabled');
    await mockJob('import:progress',req.jobId,1240);
    // Materialise the target so the sidebar/grid show the import landed.
    if(req.createTable&&!mockTables[req.table]){
      mockTables[req.table]={
        columns:req.mapping.filter(m=>m.target).map((m,i)=>({name:m.target,type:({int:'INTEGER',float:'REAL',bool:'BOOLEAN',date:'DATE',text:'TEXT'} as Record<string,string>)[m.type]??m.type??'TEXT',notNull:false,hasDefault:false,pk:i===0&&m.type==='int'})),
        rows:[req.mapping.filter(m=>m.target).map(m=>cell(m.source==='id'?'101':m.source==='name'?'Aung Khant':'',m.type==='int'?'int':'text'))],
      };
    }else if(mockTables[req.table]){
      const t=mockTables[req.table];
      t.rows.push(t.columns.map(c=>{ const m=req.mapping.find(x=>x.target===c.name);
        return m?cell(m.source==='name'?'Imported Customer':'',/INT/i.test(c.type)?'int':'text'):{kind:'null',value:''}; }));
    }
    const errors=req.conflictMode==='skip'
      ?[{row:412,message:'duplicate key — skipped'},{row:977,message:'invalid INTEGER for balance — skipped'}]
      :[];
    return {rowsInserted:1240-errors.length,rowsSkipped:errors.length,errors};
  },
  async GetERD(){
    const tables=Object.entries(mockTables).map(([name,t])=>({
      name,type:t.type??'table',columns:t.columns,
      foreignKeys:mockForeignKeys[name]??[],
    }));
    return {tables,totalTables:tables.length,truncated:false};
  },
  async CompareSchemas(sessionA,sessionB){
    const total=Object.keys(mockTables).length;
    if(sessionA===sessionB){
      return {sourceTables:total,targetTables:total,tablesAdded:[],tablesRemoved:[],tablesChanged:[],
        migrationSql:'-- Schemas are identical (mock).\n'};
    }
    const col=(name:string,type:string):ColumnInfo=>({name,type,notNull:false,hasDefault:false,pk:false});
    return {
      sourceTables:total,targetTables:total-1,
      tablesAdded:['coupons'],tablesRemoved:['legacy_imports'],
      tablesChanged:[
        {name:'users',
         columnsAdded:[col('email','TEXT')],columnsRemoved:[col('bio','TEXT')],
         columnsChanged:[{name:'phone',sourceType:'TEXT',targetType:'VARCHAR(32)',
           sourceNotNull:true,targetNotNull:false,hasSourceDefault:false,hasTargetDefault:false}],
         indexesAdded:[{name:'idx_users_email',unique:true,columns:['email']}],indexesRemoved:[],
         foreignKeysAdded:[],foreignKeysRemoved:[]},
        {name:'orders',columnsAdded:[],columnsRemoved:[],columnsChanged:[],
         indexesAdded:[],indexesRemoved:[],
         foreignKeysAdded:[{id:0,fromColumn:'user_id',toTable:'users',toColumn:'id',onUpdate:'NO ACTION',onDelete:'CASCADE'}],
         foreignKeysRemoved:[{id:0,fromColumn:'user_id',toTable:'users',toColumn:'id',onUpdate:'NO ACTION',onDelete:'NO ACTION'}]},
      ],
      migrationSql:[
        '-- Migration preview (mock): transform B to match A. Review before running.',
        'CREATE TABLE coupons (id INTEGER PRIMARY KEY, code TEXT);',
        'ALTER TABLE users ADD COLUMN email TEXT;',
        'CREATE UNIQUE INDEX idx_users_email ON users (email);',
        '-- ALTER TABLE users DROP COLUMN bio;  -- destructive, commented out',
        '-- DROP TABLE legacy_imports;  -- destructive, commented out',
        '',
      ].join('\n'),
    };
  },
  async ExplainQuery(_sessionId, sql, analyze) {
    return mockExplain(sql, analyze);
  },
  async PreviewFakeRows(req) {
    const t = mockTables[req.table];
    if (!t) throw new Error('unknown_table: Table not found: ' + req.table);
    const plans = mockResolvePlans(req.table, req.columns ?? []);
    const n = Math.min(10, Math.max(1, req.count || 10));
    return {
      table: req.table, columns: t.columns.map((c) => c.name), plans,
      rows: mockFakeRows(req.table, plans, req.seed, n, req.locale),
    };
  },
  async GenerateFakeRows(req) {
    if (mockSessionProfile?.readOnly) {
      throw new Error('read_only: This connection is read-only — fake-data generation is disabled');
    }
    const t = mockTables[req.table];
    if (!t) throw new Error('unknown_table: Table not found: ' + req.table);
    if (!Number.isInteger(req.count) || req.count < 1 || req.count > 100000) {
      throw new Error('invalid_count: Count must be between 1 and 100000');
    }
    const plans = mockResolvePlans(req.table, req.columns ?? []);
    const started = Date.now();
    mockFakeCancelled = false;
    const steps = 8;
    for (let i = 1; i <= steps; i++) {
      await new Promise((r) => setTimeout(r, 140));
      if (mockFakeCancelled) {
        mockFakeCancelled = false;
        throw new Error('cancelled: Fake-data generation cancelled — nothing was inserted');
      }
      emitMockFakeProgress({ done: Math.round((req.count * i) / steps), total: req.count });
    }
    // Materialise (capped in the mock so the grid stays light).
    const rows = mockFakeRows(req.table, plans, req.seed, Math.min(req.count, 500), req.locale);
    for (const values of rows) {
      t.rows.push(t.columns.map((col, idx) => {
        if (plans[idx].generator === 'skip') {
          if (col.pk) {
            const max = Math.max(0, ...t.rows.map((r) => Number(r[idx].value) || 0));
            return cell(String(max + 1), 'int');
          }
          if (col.hasDefault && col.defaultValue) {
            return cellFromValue(col, { isNull: false, value: col.defaultValue.replace(/^'(.*)'$/, '$1') });
          }
          return { kind: 'null', value: '' };
        }
        return cellFromValue(col, { isNull: false, value: values[idx] });
      }));
    }
    return { inserted: req.count, durationMs: Math.max(1, Date.now() - started) };
  },
  async CancelFakeGeneration() {
    mockFakeCancelled = true;
  },
  async GetAISettings() {
    return { baseUrl: mockAI.baseUrl, model: mockAI.model, hasKey: mockAI.hasKey };
  },
  async SaveAISettings(req) {
    const baseUrl = req.baseUrl.trim() || 'https://api.openai.com/v1';
    let url: URL;
    try { url = new URL(baseUrl); } catch {
      throw new Error('invalid_url: Base URL must be an http/https URL');
    }
    if (url.protocol !== 'http:' && url.protocol !== 'https:') {
      throw new Error('invalid_url: Base URL must be an http/https URL');
    }
    if (req.apiKey) { mockAI.apiKey = req.apiKey; mockAI.hasKey = true; }
    mockAI = { ...mockAI, baseUrl, model: req.model.trim() };
    return { baseUrl: mockAI.baseUrl, model: mockAI.model, hasKey: mockAI.hasKey };
  },
  async AskAI(req) {
    if (!req.question.trim()) throw new Error('invalid_question: Ask a question first');
    if (!mockAI.model) {
      throw new Error('ai_not_configured: Set a model in AI settings first (e.g. gpt-4o-mini, or a local Ollama model)');
    }
    await new Promise((r) => setTimeout(r, 500));
    const q = req.question.toLowerCase();
    const table = Object.keys(mockTables).find((name) => q.includes(name.replace(/_/g, ' ')) || q.includes(name)) ?? 'users';
    const sql = /count|how many/.test(q)
      ? `SELECT COUNT(*) AS total FROM ${table};`
      : /per|by|group/.test(q) && table === 'orders'
        ? "SELECT status, COUNT(*) AS orders, SUM(total) AS revenue\nFROM orders\nGROUP BY status\nORDER BY revenue DESC;"
        : `SELECT * FROM ${table}\nORDER BY id DESC\nLIMIT 20;`;
    return {
      sql,
      explanation: `Mock answer (browser preview — no provider was contacted). It reads from ${table}; review the SQL before running it.`,
      model: mockAI.model,
    };
  },
  async ValidateJSON(text) {
    const size = new TextEncoder().encode(text).length;
    if (size > 1024 * 1024) {
      return { valid: false, error: 'JSON is larger than the 1 MB validation cap', position: 0, formatted: '', minified: '', size };
    }
    try {
      const value: unknown = JSON.parse(text);
      return {
        valid: true, error: '', position: 0,
        formatted: JSON.stringify(value, null, 2), minified: JSON.stringify(value), size,
      };
    } catch (e) {
      const message = e instanceof Error ? e.message : String(e);
      const m = message.match(/position (\d+)/i);
      return {
        valid: false, error: message, position: m ? Number(m[1]) : 0,
        formatted: '', minified: '', size,
      };
    }
  },
  async PreviewDDL(_sessionId, req) {
    const q = quoteIdent;
    const colSql = (c: DesignerColumn) => `${q(c.name)} ${c.type}${c.length ? `(${c.length})` : ''}${c.primaryKey ? ' PRIMARY KEY' : ''}${c.autoIncrement ? ' AUTOINCREMENT' : ''}${!c.nullable || c.primaryKey ? ' NOT NULL' : ''}${c.hasDefault ? ` DEFAULT ${c.defaultValue}` : ''}${c.unique && !c.primaryKey ? ' UNIQUE' : ''}${c.refTable ? ` REFERENCES ${q(c.refTable)} (${q(c.refColumn)})` : ''}`;
    let statements: string[] = [];
    let destructive = false; let confirmText = '';
    switch (req.action) {
      case 'create_table':
        if (mockTables[req.table]) throw new Error('invalid_ddl: Table already exists: ' + req.table);
        statements = [`CREATE TABLE ${q(req.table)} (\n${req.columns.map((c) => '    ' + colSql(c)).join(',\n')}\n);`];
        break;
      case 'add_column': statements = [`ALTER TABLE ${q(req.table)} ADD COLUMN ${colSql(req.column)};`]; break;
      case 'drop_column':
        destructive = true; confirmText = req.column.name;
        statements = [`ALTER TABLE ${q(req.table)} DROP COLUMN ${q(req.column.name)};`]; break;
      case 'rename_column': statements = [`ALTER TABLE ${q(req.table)} RENAME COLUMN ${q(req.column.name)} TO ${q(req.newName)};`]; break;
      case 'rename_table': statements = [`ALTER TABLE ${q(req.table)} RENAME TO ${q(req.newName)};`]; break;
      case 'add_index': {
        const name = req.indexName || `idx_${req.table}_${req.indexColumns.join('_')}`;
        statements = [`CREATE ${req.unique ? 'UNIQUE ' : ''}INDEX ${q(name)} ON ${q(req.table)} (${req.indexColumns.map(q).join(', ')});`];
        break;
      }
      case 'drop_index':
        destructive = true; confirmText = req.indexName;
        statements = [`DROP INDEX ${q(req.indexName)};`]; break;
      case 'drop_table':
        destructive = true; confirmText = req.table;
        statements = [`DROP TABLE ${q(req.table)};`]; break;
      case 'add_foreign_key':
        if ((mockSessionProfile?.driver ?? 'sqlite') === 'sqlite') {
          throw new Error('invalid_ddl: SQLite cannot add a foreign key to an existing table without rebuilding it');
        }
        statements = [`ALTER TABLE ${q(req.table)} ADD CONSTRAINT ${q(req.foreignKey.name || `fk_${req.table}_${req.foreignKey.column}`)} FOREIGN KEY (${q(req.foreignKey.column)}) REFERENCES ${q(req.foreignKey.refTable)} (${q(req.foreignKey.refColumn)});`];
        break;
      default: throw new Error('invalid_ddl: Unknown designer action: ' + req.action);
    }
    return {
      statements, destructive, confirmText, transactional: true,
      table: req.action === 'rename_table' ? req.newName : req.table,
      warnings: destructive ? ['This change is destructive. Type the name to confirm.'] : [],
    };
  },
  async ApplyDDL(sessionId, req) {
    if (mockSessionProfile?.readOnly) throw new Error('read_only: This connection is read-only — table designer changes are disabled');
    const preview = await mockApi.PreviewDDL(sessionId, req);
    if (preview.confirmText && req.confirmText !== preview.confirmText) {
      throw new Error(`confirm_required: Type ${preview.confirmText} to confirm`);
    }
    const t = mockTables[req.table];
    if (req.action === 'create_table') {
      mockTables[req.table] = {
        columns: req.columns.map((c) => ({ name: c.name, type: c.type, notNull: !c.nullable, hasDefault: c.hasDefault, defaultValue: c.defaultValue, pk: c.primaryKey })),
        rows: [],
      };
      mockForeignKeys[req.table] = req.columns.filter((c) => c.refTable).map((c, i) => ({
        id: i, fromColumn: c.name, toTable: c.refTable, toColumn: c.refColumn, onUpdate: c.onUpdate || 'NO ACTION', onDelete: c.onDelete || 'NO ACTION',
      }));
    } else if (t && req.action === 'add_column') {
      t.columns.push({ name: req.column.name, type: req.column.type, notNull: !req.column.nullable, hasDefault: req.column.hasDefault, defaultValue: req.column.defaultValue, pk: false });
      t.rows.forEach((row) => row.push({ kind: 'null', value: '' }));
    } else if (t && req.action === 'drop_column') {
      const i = t.columns.findIndex((c) => c.name === req.column.name);
      if (i >= 0) { t.columns.splice(i, 1); t.rows.forEach((row) => row.splice(i, 1)); }
    } else if (t && req.action === 'rename_column') {
      const col = t.columns.find((c) => c.name === req.column.name);
      if (col) col.name = req.newName;
    } else if (t && req.action === 'rename_table') {
      mockTables[req.newName] = t; delete mockTables[req.table];
      mockForeignKeys[req.newName] = mockForeignKeys[req.table] ?? []; delete mockForeignKeys[req.table];
      mockIndexes[req.newName] = mockIndexes[req.table] ?? []; delete mockIndexes[req.table];
    } else if (req.action === 'add_index') {
      const name = req.indexName || `idx_${req.table}_${req.indexColumns.join('_')}`;
      mockIndexes[req.table] = [...(mockIndexes[req.table] ?? []), { name, unique: req.unique, columns: req.indexColumns }];
    } else if (req.action === 'drop_index') {
      mockIndexes[req.table] = (mockIndexes[req.table] ?? []).filter((ix) => ix.name !== req.indexName);
    }
    mockAuditSeq += 1;
    mockAudit = [{ id: mockAuditSeq, profileId: mockSessionProfile?.id ?? 0, profileName: mockSessionProfile?.name ?? '(mock)', table: preview.table, kind: 'ddl', affected: preview.statements.length, sqlPreview: preview.statements.join('\n'), createdAt: new Date().toISOString() }, ...mockAudit];
    return { table: preview.table, statements: preview.statements.length, durationMs: 2 };
  },
  async LoadDiagram() { return mockLoadDiagram(); },
  async PreviewDiagramDraft(_sessionId, diagram) { return mockDraftPreview(diagram); },
  async ApplyDiagramDraft(_sessionId, req) {
    if (mockSessionProfile?.readOnly) throw new Error('read_only: This connection is read-only — designer changes cannot be applied');
    const preview = mockDraftPreview(req.diagram);
    if (!preview.valid) throw new Error('invalid_draft: Draft has validation errors — fix them before applying');
    if (preview.confirmText && req.confirmText !== preview.confirmText) {
      throw new Error(`confirm_required: Type ${preview.confirmText} to confirm the destructive changes in this draft`);
    }
    // Rebuild mock schema from the draft, preserving rows by original name.
    const nextTables: Record<string, MockTable> = {};
    const nextFKs: Record<string, FKInfo[]> = {};
    const nextIndexes: Record<string, IndexInfo[]> = {};
    for (const t of req.diagram.tables) {
      if (t.deleted) continue;
      const live = t.originalName ? mockTables[t.originalName] : undefined;
      nextTables[t.name] = {
        type: t.type,
        columns: t.columns.map((c) => ({
          name: c.name, type: c.type, notNull: !c.nullable || c.primaryKey,
          hasDefault: c.hasDefault, defaultValue: c.defaultValue, pk: c.primaryKey,
        })),
        rows: (live?.rows ?? []).map((row) => t.columns.map((c) => {
          const i = live ? live.columns.findIndex((lc) => lc.name === (c.originalName || c.name)) : -1;
          return i >= 0 ? row[i] : { kind: 'null', value: '' };
        })),
      };
      nextFKs[t.name] = t.columns.filter((c) => c.refTable).map((c, i) => ({
        id: i, fromColumn: c.name, toTable: c.refTable, toColumn: c.refColumn,
        onUpdate: c.onUpdate || 'NO ACTION', onDelete: c.onDelete || 'NO ACTION',
      }));
      nextIndexes[t.name] = t.indexes.map((ix) => ({ name: ix.name, unique: ix.unique, columns: ix.columns }));
    }
    for (const k of Object.keys(mockTables)) delete mockTables[k];
    Object.assign(mockTables, nextTables);
    for (const k of Object.keys(mockForeignKeys)) delete mockForeignKeys[k];
    Object.assign(mockForeignKeys, nextFKs);
    for (const k of Object.keys(mockIndexes)) delete mockIndexes[k];
    Object.assign(mockIndexes, nextIndexes);
    mockAuditSeq += 1;
    mockAudit = [{ id: mockAuditSeq, profileId: mockSessionProfile?.id ?? 0, profileName: mockSessionProfile?.name ?? '(mock)', table: 'schema designer', kind: 'designer', affected: preview.statements.length, sqlPreview: preview.statements.join('\n'), createdAt: new Date().toISOString() }, ...mockAudit];
    return {
      statements: preview.statements.length, durationMs: 3,
      ...(req.snapshotBefore ? { snapshotId: 900 + mockAuditSeq, snapshotName: 'Before designer apply (mock)' } : {}),
    };
  },
  async GenerateDiagramSQL(diagram, dialect) {
    const stripped: Diagram = {
      ...diagram,
      tables: diagram.tables.filter((t) => !t.deleted && t.type !== 'view').map((t) => ({
        ...t, originalName: '',
        columns: t.columns.map((c) => ({ ...c, originalName: '' })),
        indexes: t.indexes.map((ix) => ({ ...ix, originalName: '' })),
      })),
    };
    const preview = mockDraftPreview(stripped);
    return {
      dialect,
      sql: `-- Schema diagram SQL (${dialect}) — generated by DB Quick-Browser Schema Designer.\n\n` + preview.statements.join('\n\n') + '\n',
      issues: preview.issues,
    };
  },
  async SaveDiagram(diagram) {
    const saved: Diagram = JSON.parse(JSON.stringify(diagram)) as Diagram;
    saved.updatedAt = new Date().toISOString();
    if (!saved.id) { mockDiagramSeq += 1; saved.id = mockDiagramSeq; mockDiagrams.push(saved); }
    else {
      const i = mockDiagrams.findIndex((d) => d.id === saved.id);
      if (i >= 0) mockDiagrams[i] = saved; else mockDiagrams.push(saved);
    }
    return JSON.parse(JSON.stringify(saved)) as Diagram;
  },
  async ListDiagrams(profileId) {
    return mockDiagrams
      .filter((d) => !profileId || d.profileId === profileId)
      .map((d) => ({ id: d.id, profileId: d.profileId, name: d.name, driver: d.driver, tableCount: d.tables.length, updatedAt: d.updatedAt ?? '' }))
      .reverse();
  },
  async GetDiagram(id) {
    const found = mockDiagrams.find((d) => d.id === id);
    if (!found) throw new Error('diagram_not_found: Saved diagram no longer exists');
    return JSON.parse(JSON.stringify(found)) as Diagram;
  },
  async DeleteDiagram(id) { mockDiagrams = mockDiagrams.filter((d) => d.id !== id); },
  async CompareStudio(req) { return mockCompareResult(req); },
  async SaveComparison(name, req) {
    const cmp = mockCompareResult(req);
    const saved: SavedComparison = { id: mockComparisons.length + 1, name,
      sourceLabel: cmp.sourceLabel, targetLabel: cmp.targetLabel,
      sourceEnv: cmp.sourceEnv, targetEnv: cmp.targetEnv,
      ignored: req.ignored, diff: cmp.diff, createdAt: new Date().toISOString() };
    mockComparisons = [saved, ...mockComparisons];
    return saved;
  },
  async ListComparisons() { return mockComparisons; },
  async DeleteComparison(id) { mockComparisons = mockComparisons.filter((c) => c.id !== id); },
  async ComparisonReportHTML(req) {
    const cmp = mockCompareResult(req);
    return { filename: 'schema-compare.html',
      html: `<!DOCTYPE html><html><body><h1>Schema comparison report (mock)</h1><p>${cmp.sourceLabel} to ${cmp.targetLabel}. For PDF, print and choose Save as PDF.</p></body></html>` };
  },
  async GenerateMigrationPlan(req) { return mockPlan(req); },
  async SaveMigrationPlan(req) {
    const plan = mockPlan(req);
    const tgt = mockSideProfile(req.target);
    if (mockMigrations.some((m) => m.checksum === plan.checksum && m.targetProfileId === (tgt?.id ?? 0) && m.status === 'pending')) {
      throw new Error('duplicate_migration: An identical migration (same checksum) is already saved for this target');
    }
    mockMigrationSeq += 1;
    const saved: SavedMigration = { id: mockMigrationSeq, version: plan.version, name: plan.name,
      sourceLabel: plan.sourceLabel, targetLabel: plan.targetLabel,
      targetProfileId: tgt?.id ?? 0, targetDriver: plan.targetDriver,
      upSql: plan.upSql, downSql: plan.downSql, checksum: plan.checksum,
      destructive: plan.destructive, irreversible: plan.irreversible,
      status: 'pending', ignored: plan.ignored, warnings: plan.warnings,
      createdAt: new Date().toISOString() };
    mockMigrations = [saved, ...mockMigrations];
    return saved;
  },
  async ListMigrations() { return mockMigrations; },
  async GetMigration(id) {
    const found = mockMigrations.find((m) => m.id === id);
    if (!found) throw new Error('migration_not_found: Saved migration no longer exists');
    return found;
  },
  async DeleteMigration(id) { mockMigrations = mockMigrations.filter((m) => m.id !== id); },
  async ListMigrationRuns(migrationId) {
    return mockMigrationRuns.filter((r) => !migrationId || r.migrationId === migrationId);
  },
  async DriverSupportMatrix() {
    return [
      { driver:'postgres', label:'PostgreSQL', mode:'transactional', note:'DDL runs in one transaction; a failure rolls the whole migration back.' },
      { driver:'sqlite', label:'SQLite', mode:'transactional', note:'DDL runs in one transaction. Column type/nullability changes cannot be generated (table rebuild is manual).' },
      { driver:'mysql', label:'MySQL / MariaDB', mode:'implicit-commit', note:'DDL causes an implicit commit. Statements before a failure stay applied; recovery is the down migration or the checkpoint.' },
      { driver:'oracle', label:'Oracle', mode:'implicit-commit', note:'DDL causes an implicit commit. Statements before a failure stay applied; recovery is the down migration or the checkpoint.' },
      { driver:'sqlserver', label:'SQL Server', mode:'partial', note:'Most DDL is transactional, some statements implicitly commit. The verify re-diff is the source of truth after any failure.' },
    ];
  },
  async ExportMigrationFiles(id, folder) {
    const m = await mockApi.GetMigration(id);
    return { folder, files: [`${folder}/${m.version}.up.sql`, `${folder}/${m.version}.down.sql`, `${folder}/${m.version}.json`] };
  },
  async ValidateMigration(id, sessionId) {
    const m = await mockApi.GetMigration(id);
    const profile = mockSideProfile({ kind:'session', id: sessionId });
    const matrix = await mockApi.DriverSupportMatrix();
    const support = matrix.find((r) => r.driver === (profile?.driver ?? m.targetDriver));
    const errors: string[] = [];
    if (profile?.readOnly) errors.push('Target connection is read-only — migration execution is refused.');
    return { ok: errors.length === 0, errors,
      warnings: [...m.warnings, ...(profile?.color === 'prod' ? ['Production target: type the profile name exactly to confirm.'] : [])],
      destructive: m.destructive, irreversible: m.irreversible, checksumOk: true,
      readOnly: Boolean(profile?.readOnly), prodTarget: profile?.color === 'prod',
      support: support?.mode ?? 'implicit-commit', supportNote: support?.note ?? '' };
  },
  async ExecuteMigration(req) {
    const m = await mockApi.GetMigration(req.migrationId);
    const profile = mockSideProfile({ kind:'session', id: req.sessionId });
    if (profile?.readOnly) throw new Error('read_only: This connection is read-only — migration execution is refused');
    if (req.confirmText !== (profile?.name ?? '')) {
      throw new Error(`confirm_required: Type the target profile name (${profile?.name ?? ''}) to confirm.`);
    }
    const stmts = (req.direction === 'up' ? m.upSql : m.downSql)
      .split('\n').filter((l) => l.trim() && !l.trim().startsWith('--'));
    const run: MigrationRun = { id: mockMigrationRuns.length + 1, migrationId: m.id,
      version: m.version, name: m.name, profileId: profile?.id ?? 0,
      profileName: profile?.name ?? '', direction: req.direction,
      status: req.direction === 'up' ? 'applied' : 'rolled-back',
      log: stmts.map((sql, i) => ({ index: i + 1, sql, status: 'ok', durationMs: 2 })),
      verify: 'Verified: target now matches the desired schema (ignored changes excluded). (mock)',
      checkpoint: req.checkpoint ? 'schema snapshot #1 (Before migration, mock)' : '',
      startedAt: new Date().toISOString(), finishedAt: new Date().toISOString(),
      remaining: 0, transactional: profile?.driver === 'postgres' || profile?.driver === 'sqlite' };
    mockMigrationRuns = [run, ...mockMigrationRuns];
    m.status = run.status;
    return run;
  },
  async PickImportFile() { return '~/Downloads/customers.xlsx'; },
  async PreviewImport(filePath, _format, sheet) {
    const base = await mockApi.PreviewCSV(filePath);
    const isXlsx = /\.xlsx$/i.test(filePath);
    const isJson = /\.(json|ndjson|jsonl)$/i.test(filePath);
    return {
      ...base,
      format: isXlsx ? 'xlsx' : isJson ? 'json' : /\.parquet$/i.test(filePath) ? 'parquet' : 'csv',
      note: /\.parquet$/i.test(filePath) ? 'Parquet types map to int/float/bool/date/text by logical type; timestamps import as ISO text. (mock)' : undefined,
      sheetNames: isXlsx ? ['Customers', 'Orders'] : [],
      ...(sheet && sheet !== 'Customers' ? { totalRows: 320 } : {}),
    };
  },
  async ImportData(sessionId, req) { return mockApi.ImportCSV(sessionId, req); },
  async PreviewImportPlan(_sessionId, req) {
    const base = await mockApi.PreviewCSV(req.filePath);
    const active = req.mapping.filter((m) => m.target);
    const applyMock = (value: string, chain?: string): string => {
      let v = value;
      for (const rule of (chain ?? '').split('|').map((s) => s.trim()).filter(Boolean)) {
        if (rule === 'trim') v = v.trim();
        else if (rule === 'upper') v = v.toUpperCase();
        else if (rule === 'lower') v = v.toLowerCase();
        else if (rule.startsWith('null-if:') && v === rule.slice(8)) v = '';
        else if (rule.startsWith('default:') && v === '') v = rule.slice(8);
      }
      return v;
    };
    const sample = base.rows.slice(0, 6).map((row) => active.map((m) => {
      const idx = base.headers.indexOf(m.source);
      return applyMock(idx >= 0 ? row[idx] ?? '' : '', m.transform);
    }));
    return { format: req.format || 'csv', columns: active.map((m) => m.target),
      sample, sampleNulls: sample.map((row) => row.map((v) => v === '' && req.emptyAsNull)),
      totalRows: base.totalRows, scannedRows: base.totalRows,
      validRows: base.totalRows - 2, errorCount: 2,
      errors: [{ row: 412, message: 'duplicate key — would be skipped (mock)' },
        { row: 977, message: 'invalid INTEGER for balance (mock)' }],
      duplicatesRemoved: req.removeDuplicates ? 3 : 0, truncated: false,
      notes: ['Dry run only — nothing was written. (mock sample data)'] };
  },
  async PickRestoreFile() { return '~/Downloads/atuthin-backup.sql'; },
  async PreviewRestore(_sessionId, filePath) {
    const prod = mockSessionProfile?.color === 'prod';
    const ro = Boolean(mockSessionProfile?.readOnly);
    return {
      filePath, bytes: 248_512, statementCount: 42,
      tables: ['courses', 'orders', 'users'], destructiveCount: 3,
      destructivePreview: ['DROP TABLE IF EXISTS "users" CASCADE', 'DROP TABLE IF EXISTS "orders" CASCADE', 'DROP TABLE IF EXISTS "courses" CASCADE'],
      kinds: ['ddl: 6', 'insert: 33', 'other: 3'],
      warnings: ['3 destructive statement(s) (DROP/TRUNCATE/unfiltered DELETE or UPDATE) will run. (mock preview)'],
      targetProfile: mockSessionProfile?.name ?? 'atuthin-local',
      targetReadOnly: ro, targetProduction: prod, requiresExtraConfirm: ro || prod,
    };
  },
  async RestoreDatabase(_sessionId, req) {
    const profileName = mockSessionProfile?.name ?? 'atuthin-local';
    if (req.confirmText !== profileName) {
      return { filePath: req.filePath, executed: 0, total: 42, durationMs: 0, error: `confirm_required: Type the target profile name (${profileName}) to confirm the restore` };
    }
    if (mockSessionProfile?.readOnly) {
      return { filePath: req.filePath, executed: 0, total: 42, durationMs: 0, error: 'read_only: This connection is read-only — restore is disabled' };
    }
    await mockJob('restore:progress', req.jobId, 42);
    mockAuditSeq += 1;
    mockAudit = [{ id: mockAuditSeq, profileId: mockSessionProfile?.id ?? 0, profileName, table: '(restore)', kind: 'restore', affected: 42, sqlPreview: `Restored ${req.filePath} (42 statements)`, createdAt: new Date().toISOString() }, ...mockAudit];
    return { filePath: req.filePath, executed: 42, total: 42, durationMs: 1200 };
  },
  async AnalyzeIndexes(_sessionId, table) {
    const t = mockTables[table];
    if (!t) throw new Error('unknown_table: Table not found: ' + table);
    const indexes = (mockIndexes[table] ?? []).map((ix) => ({
      name: ix.name, unique: ix.unique, columns: ix.columns,
      scans: 0, hasScans: false, unused: false, duplicate: false, note: '',
    }));
    const suggestions: IndexSuggestion[] = (mockForeignKeys[table] ?? [])
      .filter((fk) => !indexes.some((ix) => ix.columns[0] === fk.fromColumn))
      .map((fk) => ({
        table, columns: [fk.fromColumn], indexName: `idx_${table}_${fk.fromColumn}`,
        reason: `Foreign key ${fk.fromColumn} -> ${fk.toTable}(${fk.toColumn}) has no index.`,
        benefit: 'Usually worthwhile on tables that grow beyond a few thousand rows; verify with EXPLAIN.',
        sql: `CREATE INDEX "idx_${table}_${fk.fromColumn}" ON "${table}" ("${fk.fromColumn}");`,
        existing: false, scanRows: 0, planWarning: false,
      }));
    return {
      table, indexes, suggestions,
      notes: ['SQLite does not track per-index usage statistics, so unused-index detection is unavailable here. (mock)'],
    };
  },
  async ExplainWithAdvice(sessionId, sql, analyze) {
    const explain = await mockApi.ExplainQuery(sessionId, sql, analyze);
    const suggestions: IndexSuggestion[] = [];
    const walk = (node: ExplainNode | null) => {
      if (!node) return;
      if (node.warning && node.table) {
        const colMatch = sql.match(new RegExp(`(?:where|and|or)\\s+(?:\\w+\\.)?["\`']?(\\w+)`, 'i'));
        const column = colMatch?.[1] ?? 'id';
        suggestions.push({
          table: node.table, columns: [column], indexName: `idx_${node.table}_${column}`,
          reason: `The plan does a full/sequential scan on ${node.table} while filtering by ${column}. (mock)`,
          benefit: 'Moderate potential: benefit depends on filter selectivity; verify with EXPLAIN after creating it.',
          sql: `CREATE INDEX "idx_${node.table}_${column}" ON "${node.table}" ("${column}");`,
          existing: false, scanRows: node.rows, planWarning: true,
        });
      }
      node.children.forEach(walk);
    };
    walk(explain.root);
    const seqScans: SeqScan[] = [];
    let nodeCount = 0; let maxCost = 0; let costliest = '';
    const scanWalk = (node: ExplainNode | null) => {
      if (!node) return;
      nodeCount += 1;
      if (node.cost > maxCost) { maxCost = node.cost; costliest = node.label; }
      if (node.warning) seqScans.push({ table: node.table, nodeType: node.nodeType,
        rows: node.rows, cost: node.cost, actualMs: node.actualMs, detail: node.detail });
      node.children.forEach(scanWalk);
    };
    scanWalk(explain.root);
    return { explain, suggestions, analysis: { nodeCount, seqScans, costliest, maxCost,
      totalActualMs: explain.root?.actualMs ?? 0,
      bottlenecks: [
        ...seqScans.map((s) => ({ id: 'seqscan-' + s.table, kind: 'seq-scan',
          title: 'Sequential/full scan on ' + s.table, severity: s.rows >= 10000 ? 'high' : 'medium',
          score: 65, evidence: `${s.nodeType} on ${s.table}, ~${Math.round(s.rows)} rows, cost ${s.cost.toFixed(2)} (mock)`,
          recommendation: 'If this filter is selective and the table grows, an index helps; on small tables the scan is correct. Suggested SQL is copy-only — never run automatically.',
          table: s.table })),
        ...suggestions.map((s) => ({ id: 'index-' + s.indexName, kind: 'index',
          title: 'Consider index ' + s.indexName + ' on ' + s.table, severity: 'medium', score: 55,
          evidence: s.reason + ' ' + s.benefit,
          recommendation: 'Copy-only recommendation: review, then run it yourself if you agree. Nothing is created automatically.',
          sql: s.sql, table: s.table })),
      ],
      notes: explain.analyze ? [] : ['Estimated plan only — costs/rows are planner estimates. (mock)'] } };
  },
  async CheckForUpdates(_manual) {
    return {
      currentVersion: '1.1.3', latestVersion: '1.2.0', updateAvailable: true,
      releaseUrl: 'https://github.com/hidecard/db-quick-browser/releases/tag/v0.6.0',
      downloadUrl: 'https://github.com/hidecard/db-quick-browser/releases/tag/v0.6.0',
      releaseName: 'DB Quick-Browser v0.6.0 (mock)', publishedAt: '2026-12-20T00:00:00Z',
      checked: true, message: 'Version 1.2.0 is available (you have 1.1.3). (mock)',
    };
  },
  async GetAppVersion() { return '1.1.3'; },
  async GetEditionStatus() {
    // ?pro=1 browser-preview simulation (sample data, see below).
    if (mockProEntitled()) return { edition: 'professional', licensed: true,
      licensee: 'Sample Licensee (mock)', seats: 1, features: ['audit-export'],
      keyConfigured: true, message: 'Mock preview: Professional licence simulated with ?pro=1.' };
    return { edition: 'community', licensed: false, keyConfigured: false };
  },
  async ImportLicense(content) {
    // Mock: parse the envelope shape only (no signature check in the
    // browser preview); the real backend verifies Ed25519 offline.
    try {
      const env = JSON.parse(content) as { payload?: { edition?: string; licensee?: string; seats?: number; expiresAt?: string; features?: string[] } };
      const p = env.payload;
      if (p && (p.edition === 'professional' || p.edition === 'team')) {
        return { edition: p.edition, licensed: true, licensee: p.licensee,
          seats: p.seats, expiresAt: p.expiresAt, features: p.features,
          keyConfigured: false, message: 'Mock preview: signature not checked.' };
      }
    } catch { /* fall through to Community */ }
    return { edition: 'community', licensed: false, keyConfigured: false,
      message: 'Licence file is not valid; Community edition applies. (mock)' };
  },
  async RemoveLicense() {
    return { edition: 'community', licensed: false, keyConfigured: false };
  },
  // Audit Export mock (sample data): Community upsell by default;
  // append ?pro=1 in the browser preview to simulate an entitled
  // Professional licence with sample counts/verify/export success.
  async GetAuditExportStatus() {
    const entitled = mockProEntitled();
    return { entitled, edition: entitled ? 'professional' : 'community',
      totalEntries: 128, chainedEntries: 121, preChainEntries: 7,
      chainValid: true,
      chainMessage: 'Hash chain valid: 121 chained entries verified; 7 pre-chain entries predate the chain and cannot be verified. (mock sample data)' };
  },
  async PreviewAuditExport(filter) {
    const narrowed = Boolean(filter.from || filter.to || filter.profileName || filter.actor || filter.kind);
    return { entitled: mockProEntitled(), totalEntries: 128,
      matchingEntries: narrowed ? 42 : 128,
      chainedEntries: narrowed ? 40 : 121, preChainEntries: narrowed ? 2 : 7 };
  },
  async VerifyAuditChain() {
    if (!mockProEntitled()) throw new Error('professional_required: Audit Export & Compliance is a Professional feature (mock)');
    return { total: 128, chained: 121, preChain: 7, valid: true,
      message: 'Hash chain valid: 121 chained entries verified; 7 pre-chain entries cannot be verified. (mock sample data)' };
  },
  async ExportAuditCompliance(_filter, redactLiterals) {
    if (!mockProEntitled()) throw new Error('professional_required: Audit Export & Compliance is a Professional feature (mock)');
    const note = `Mock sample compliance export. Redact literals: ${redactLiterals ? 'on' : 'off'}.\n`;
    return { entryCount: 128, manifestHash: 'mock-manifest-sha256-sample',
      chainValid: true, chainMessage: 'Hash chain valid. (mock sample data)',
      files: [
        { name: 'audit-compliance-report.html', content: '<!doctype html><title>Audit compliance report (mock)</title><p>' + note + '</p>' },
        { name: 'audit-entries.csv', content: 'id,kind,profile\n1,update,atuthin-local\n' },
        { name: 'audit-entries.json', content: JSON.stringify({ mock: true, entries: [] }, null, 2) },
        { name: 'manifest.json', content: JSON.stringify({ mock: true, entryCount: 128, manifestHash: 'mock-manifest-sha256-sample' }, null, 2) },
      ] };
  },
  async GetAuditExportPolicy() { return { ...mockAuditExportPolicy }; },
  async SetAuditExportPolicy(policy) {
    mockAuditExportPolicy = { ...policy, lastRunAt: mockAuditExportPolicy.lastRunAt };
    return { ...mockAuditExportPolicy };
  },
  async RunDueAuditExport() {
    if (!mockAuditExportPolicy.enabled) return { ran: false, reason: 'Scheduled audit export is disabled. (mock)' };
    if (!mockProEntitled()) return { ran: false, reason: 'Professional licence required; scheduled audit export did not run. (mock)' };
    return { ran: false, reason: 'Scheduled audit export is not due yet. (mock)', lastRunAt: mockAuditExportPolicy.lastRunAt };
  },
  async DataDiff(_req) {
    return { columns:['id','name','city'], keyColumns:['id'], added:1, removed:1, changed:1, unchanged:42,
      sourceScanned:44, targetScanned:44, truncated:false, durationMs:12,
      rows:[
        { kind:'added', key:[{column:'id',value:{isNull:false,value:'45'}}], row:[cell('45','int'),cell('Nilar Win'),cell('Bago')] },
        { kind:'changed', key:[{column:'id',value:{isNull:false,value:'2'}}], changes:[{column:'city',old:cell('Yangon'),new:cell('Mandalay')}] },
        { kind:'removed', key:[{column:'id',value:{isNull:false,value:'9'}}], row:[cell('9','int'),cell('Old User'),cell('Yangon')] },
      ] };
  },
  async PreviewDataSync() { return { token:'mock', statements:["INSERT INTO users (id, name) VALUES (45, 'Nilar Win');","UPDATE users SET city = 'Mandalay' WHERE id = 2;","DELETE FROM users WHERE id = 9;"], inserts:1, updates:1, deletes:1 }; },
  async ApplyDataSync() { return { applied:3 }; },
  async GenerateMigration(req) {
    const name = (req.name || 'schema_sync').replace(/[^a-z0-9]+/gi,'_').toLowerCase();
    if (req.format === 'laravel') return { notes:['Mock preview'], files:[{ filename:'20261212180000_'+name+'.php', content:"<?php\n// Mock Laravel migration\nreturn new class extends Migration { public function up(): void { DB::statement('ALTER TABLE users ADD COLUMN phone TEXT;'); } public function down(): void { DB::statement('ALTER TABLE users DROP COLUMN phone;'); } };\n" }] };
    if (req.format === 'golang-migrate') return { notes:['Mock preview'], files:[{filename:name+'.up.sql',content:'ALTER TABLE users ADD COLUMN phone TEXT;\n'},{filename:name+'.down.sql',content:'ALTER TABLE users DROP COLUMN phone;\n'}] };
    return { notes:['Mock preview'], files:[{ filename:name+'.sql', content:'-- Mock migration\nALTER TABLE users ADD COLUMN phone TEXT;\n-- Down: ALTER TABLE users DROP COLUMN phone;\n' }] };
  },
  async SaveTextFile(filename) { return '/mock/'+filename; },
  async ExportERD(_id, dark) {
    const bg = dark ? '#11161d' : '#ffffff'; const fg = dark ? '#e2e8f0' : '#0f172a';
    return { width:640, height:300, filename:'erd-diagram.svg', svg:'<svg xmlns="http://www.w3.org/2000/svg" width="640" height="300"><rect width="640" height="300" fill="'+bg+'"/><text x="30" y="50" fill="'+fg+'" font-size="16" font-weight="700">users</text><text x="330" y="50" fill="'+fg+'" font-size="16" font-weight="700">orders</text></svg>' };
  },
  async PreviewAnonymize(_req) {
    return { columns:['id','name','phone','city'],
      before:[[cell('1','int'),cell('Arkar Yan'),cell('09-777-123456'),cell('Yangon')],[cell('2','int'),cell('Thiri May'),cell('09-555-987654'),cell('Mandalay')]],
      after:[['1','Aung Chan','09012345678','Yangon'],['2','May Aye','09987654321','Bago']],
      rules:[{column:'id',rule:'keep'},{column:'name',rule:'name'},{column:'phone',rule:'phone'},{column:'city',rule:'address'}] };
  },
  async ApplyAnonymize() { return { copied:44 }; },
  async ListSchedules() { return mockSchedules; },
  async SaveSchedule(sc) { const saved={...sc,id:sc.id||Date.now(),nextRunAt:new Date(Date.now()+86400000).toISOString()}; const i=mockSchedules.findIndex(x=>x.id===saved.id); if(i>=0)mockSchedules[i]=saved; else mockSchedules.push(saved); return saved; },
  async DeleteSchedule(id) { mockSchedules = mockSchedules.filter(x=>x.id!==id); },
  async ListScheduleRuns(id) { return [{id:1,scheduleId:id,startedAt:new Date().toISOString(),status:'ok',detail:'Exported (mock)',path:'/mock/users.csv'}]; },
  async RunScheduleNow(id) { return {id:2,scheduleId:id,startedAt:new Date().toISOString(),status:'ok',detail:'Exported (mock)',path:'/mock/users.csv'}; },
  async PickExportFolder() { return '/mock/exports'; },
  async HistoryAnalytics() {
    return { totalRuns:128, totalErrors:3,
      mostRun:[{sql:'SELECT * FROM users LIMIT 100',runs:42,avgMs:12,maxMs:80,lastRunAt:'2026-12-12T10:00:00Z',profileId:1},{sql:'SELECT count(*) FROM orders',runs:18,avgMs:30,maxMs:120,lastRunAt:'2026-12-12T09:00:00Z',profileId:1}],
      slowest:[{sql:'SELECT * FROM orders JOIN users ON users.id=orders.user_id',runs:4,avgMs:640,maxMs:1200,lastRunAt:'2026-12-11T09:00:00Z',profileId:1}],
      perDay:[{day:'2026-12-10',runs:30},{day:'2026-12-11',runs:45},{day:'2026-12-12',runs:53}],
      perProfile:[{profileId:1,runs:128,avgMs:25,errors:3}] };
  },
  async ClearHistory() {},
  async ListBookmarks() { return mockBookmarks; },
  async AddBookmark(b) { const saved={...b,id:Date.now(),createdAt:new Date().toISOString()}; mockBookmarks.unshift(saved); return saved; },
  async DeleteBookmark(id) { mockBookmarks = mockBookmarks.filter(x=>x.id!==id); },
  // --- Group C mocks (sample data) ---
  async CaptureSchemaSnapshot(_sessionId, name) {
    const tables = mockSnapshotTables(true);
    const meta: SchemaSnapshotMeta = { id:Date.now(), profileId:1, profileName:'Sample shop',
      name:name || new Date().toISOString().slice(0,16).replace('T',' ')+' snapshot',
      driver:'sqlite', database:'shop.db',
      hash:mockSnapshots[0]?.meta.hash ?? 'b7c2e91a', tableCount:tables.length,
      columnCount:tables.reduce((n,t)=>n+t.columns.length,0), createdAt:new Date().toISOString() };
    mockSnapshots.unshift({ meta, tables });
    return meta;
  },
  async ListSchemaSnapshots(profileId) {
    return mockSnapshots.filter(x=>!profileId || x.meta.profileId===profileId).map(x=>x.meta);
  },
  async GetSchemaSnapshot(id) {
    const found = mockSnapshots.find(x=>x.meta.id===id);
    if (!found) throw new Error('snapshot_not_found: Schema snapshot not found');
    return found;
  },
  async DeleteSchemaSnapshot(id) { mockSnapshots = mockSnapshots.filter(x=>x.meta.id!==id); },
  async RenameSchemaSnapshot(id, name) {
    const found = mockSnapshots.find(x=>x.meta.id===id); if (found) found.meta.name = name;
  },
  async DiffSchemaSnapshots(sourceId, targetId) {
    const src = mockSnapshots.find(x=>x.meta.id===sourceId);
    const tgt = mockSnapshots.find(x=>x.meta.id===targetId);
    const changed = src && tgt && src.meta.hash !== tgt.meta.hash;
    return { sourceTables:src?.tables.length ?? 0, targetTables:tgt?.tables.length ?? 0,
      tablesAdded:[], tablesRemoved:[],
      tablesChanged: changed ? [{ name:'users',
        columnsAdded:[{name:'phone',type:'TEXT',notNull:false,hasDefault:false,pk:false}],
        columnsRemoved:[], columnsChanged:[], indexesAdded:[], indexesRemoved:[],
        foreignKeysAdded:[], foreignKeysRemoved:[] }] : [],
      migrationSql: changed
        ? '-- Schema compare migration PREVIEW (mock sample)\nALTER TABLE "users" ADD COLUMN "phone" TEXT;\n'
        : '-- No differences: the schemas match. (mock sample)\n' };
  },
  async SnapshotMigration(req) {
    const diff = await this.DiffSchemaSnapshots(req.sourceId, req.targetId);
    const name = (req.name || 'snapshot_migration').replace(/[^a-z0-9]+/gi,'_').toLowerCase();
    return { notes:['Generated from schema snapshots (mock sample). Preview only.'],
      files:[{ filename:name+'.sql', content:diff.migrationSql }] };
  },
  async ExportSchemaSnapshot(id) {
    const found = mockSnapshots.find(x=>x.meta.id===id);
    return JSON.stringify({ format:'dbqb-schema-snapshot', version:1,
      exportedAt:new Date().toISOString(), snapshot:found }, null, 2);
  },
  async ImportSchemaSnapshotJSON(text, profileId) {
    const parsed = JSON.parse(text) as {format?:string;snapshot?:SchemaSnapshot};
    if (parsed.format !== 'dbqb-schema-snapshot' || !parsed.snapshot) {
      throw new Error('invalid_snapshot_file: That file is not a DB Quick-Browser schema snapshot JSON');
    }
    const snap = parsed.snapshot;
    snap.meta = { ...snap.meta, id:Date.now(), profileId:profileId || 0, importedFrom:'imported' };
    mockSnapshots.unshift(snap);
    return snap.meta;
  },
  async PickSnapshotFile() { return '/mock/schema-snapshot.json'; },
  async ImportSchemaSnapshotFile(_path, profileId) {
    const text = await this.ExportSchemaSnapshot(mockSnapshots[mockSnapshots.length-1].meta.id);
    return this.ImportSchemaSnapshotJSON(text, profileId);
  },
  async ListQueryPresets() {
    return [...mockPresets].sort((a,b)=>Number(b.bookmarked)-Number(a.bookmarked));
  },
  async SaveQueryPreset(preset) {
    const detected = mockDetectParams(preset.sql).map((d)=>{
      const declared = preset.parameters.find(x=>x.name===d.name);
      return declared ?? d;
    });
    const saved: QueryPreset = { ...preset, id:preset.id || Date.now(), parameters:detected,
      tags:[...new Set(preset.tags.map(t=>t.trim().toLowerCase()).filter(Boolean))].sort(),
      createdAt:preset.createdAt || new Date().toISOString(), updatedAt:new Date().toISOString() };
    const i = mockPresets.findIndex(x=>x.id===saved.id);
    if (i>=0) mockPresets[i]=saved; else mockPresets.unshift(saved);
    return saved;
  },
  async DeleteQueryPreset(id) { mockPresets = mockPresets.filter(x=>x.id!==id); },
  async DetectQueryParameters(sql) { return mockDetectParams(sql); },
  async RenderQueryPreset(req) {
    let out = req.sql;
    const params = mockDetectParams(req.sql).map((d)=>req.parameters.find(x=>x.name===d.name) ?? d);
    for (const p of params) {
      const raw = req.values[p.name] ?? p.defaultValue;
      if (raw === undefined || raw === '') throw new Error('invalid_parameters: parameter :'+p.name+' needs a value');
      const lit = p.type==='number' ? String(Number(raw))
        : p.type==='bool' ? (['true','1','yes'].includes(raw.toLowerCase()) ? 'TRUE' : 'FALSE')
        : "'"+raw.replace(/\\/g,'\\\\').replace(/'/g,"''")+"'";
      out = out.split(':'+p.name).join(lit);
    }
    return { sql:out, parameters:params };
  },
  async CompareQueryPlans(_sessionId, sqlA, sqlB) {
    const mk = (sql:string, label:string, cost:number, rows:number, warning:boolean): ExplainResult => ({
      dialect:'sqlite', analyze:false, sql, durationMs:2, warnings:warning?['Full table scan (mock sample)']:[],
      raw:label+' (mock sample plan)',
      root:{ id:'0', label, nodeType:label.split(' ')[0], table:'orders', detail:'', cost, rows, actualMs:0, warning, children:[] } });
    const a = mk(sqlA, 'SCAN orders', 100, 5000, true);
    const b = mk(sqlB, 'SEARCH orders USING INDEX idx_orders_city', 8, 50, false);
    const line = (r:ExplainResult, status:string): PlanLine => ({ depth:0, label:r.root!.label,
      detail:'', cost:r.root!.cost, rows:r.root!.rows, warning:r.root!.warning, status });
    return { a, b, linesA:[line(a,'only-a')], linesB:[line(b,'only-b')],
      totalCostA:100, totalCostB:8,
      summary:'1 node(s) only in A, 1 only in B, 0 changed (cost/rows/detail). Root cost A 100.00 to B 8.00 (-92.0%). (mock sample)' };
  },
  async ExecutionTimeline(_profileId, _limit) {
    const now = Date.now();
    const entries: HistoryEntry[] = [42,18,120,25,64,31,210,15].map((ms,i)=>({
      id:i+1, profileId:1, sql:'SELECT * FROM orders WHERE city = \'Yangon\' LIMIT 50',
      kind:'select', durationMs:ms, rowsReturned:50, rowsAffected:0,
      success:i!==6, error:i===6?'mock sample error':'',
      createdAt:new Date(now-(8-i)*3600000).toISOString() }));
    const durations = entries.map(e=>e.durationMs).sort((x,y)=>x-y);
    return { entries, totalRuns:entries.length, errors:1,
      avgMs:Math.round(durations.reduce((n,d)=>n+d,0)/durations.length),
      maxMs:durations[durations.length-1], p95Ms:durations[durations.length-1] };
  },
  // --- Phase 9 Explore mocks (sample data) ---
  async CrossAttach(_sessionId, path, alias) {
    if (!/^[A-Za-z_][A-Za-z0-9_]*$/.test(alias) || alias === 'main' || alias === 'temp') {
      throw new Error('invalid_alias: Alias must be a plain identifier and not main/temp');
    }
    if (mockAttached.some((x) => x.alias === alias)) {
      throw new Error(`invalid_alias: Alias ${alias} is already attached — detach it first`);
    }
    mockAttached = [...mockAttached, { alias, path }];
    return mockAttached;
  },
  async CrossDetach(_sessionId, alias) {
    mockAttached = mockAttached.filter((x) => x.alias !== alias);
    return mockAttached;
  },
  async CrossListAttached() { return mockAttached; },
  async CrossListTables(_sessionId, alias) {
    void alias;
    return Object.keys(mockTables).map((name) => ({ name, type: 'table', rowEstimate: -1 }));
  },
  async CrossRunQuery(_sessionId, sql) {
    const kind = sql.trim().split(/\s+/)[0]?.toLowerCase() ?? '';
    if (kind !== 'select' && kind !== 'with') {
      throw new Error('read_only: Cross-database queries are SELECT-only');
    }
    const t = mockTables.users;
    return {
      columns: ['id', 'name', 'aux_name'],
      rows: t.rows.slice(0, 3).map((r) => [r[0], r[1], r[1]]),
      rowsReturned: Math.min(3, t.rows.length), rowsAffected: 0,
      durationMs: 2, kind: 'select', truncated: false,
    };
  },
  async FederatedJoin(req) {
    const t = mockTables.users;
    const rows = t.rows.slice(0, Math.min(req.cap || 10000, t.rows.length))
      .map((r) => [r[0], r[1], r[0], r[1]]);
    return {
      columns: ['left.id', 'left.name', 'right.id', 'right.name'],
      rows, leftRows: t.rows.length, rightRows: t.rows.length,
      truncated: false, durationMs: 3,
      note: 'Mock join on sample data.',
    };
  },
  async CrossExportJoin(req, format) {
    const result = await mockApi.FederatedJoin(req);
    if (format === 'json') {
      return JSON.stringify(result.rows.map((row) =>
        Object.fromEntries(result.columns.map((c, i) => [c, row[i]?.value ?? null]))), null, 2) + '\n';
    }
    return [result.columns.join(','),
      ...result.rows.map((row) => row.map((c) => c.value).join(','))].join('\n') + '\n';
  },
  async GlobalSearch(req) {
    const term = req.term.trim();
    const tables: GlobalSearchTable[] = [];
    let total = 0; let cols = 0;
    for (const [name, t] of Object.entries(mockTables)) {
      const hits: GlobalSearchHit[] = [];
      t.columns.forEach((c, ci) => {
        if (!/TEXT|VARCHAR|CHAR|JSON/i.test(c.type)) return;
        cols += 1;
        for (const row of t.rows) {
          const v = row[ci]?.value ?? '';
          if (term && v.toLowerCase().includes(term.toLowerCase())) {
            const pkIdx = t.columns.findIndex((x) => x.pk);
            hits.push({ table: name, column: c.name, value: v.slice(0, 200),
              rowKey: pkIdx >= 0 ? [{ column: t.columns[pkIdx].name, value: { isNull: false, value: row[pkIdx]?.value ?? '' } }] : [] });
            if (hits.length >= (req.limitPerTable || 20)) break;
          }
        }
      });
      if (hits.length) { tables.push({ table: name, hits, truncated: false }); total += hits.length; }
    }
    return { term, tables, totalHits: total, tablesScanned: Object.keys(mockTables).length,
      tablesSkipped: 0, columnsScanned: cols, truncated: false,
      note: 'Views are skipped. Caps: 200 tables, 50 text columns per table, 500 hits total. (mock sample data)',
      durationMs: 6 };
  },
  async RunQualityChecks(_sessionId, table) {
    const t = mockTables[table];
    if (!t) throw new Error('unknown_table: Table not found: ' + table);
    const columns: QualityColumn[] = t.columns.map((c, ci) => {
      const nullCount = t.rows.filter((r) => r[ci]?.kind === 'null').length;
      const emptyCount = /TEXT|VARCHAR|CHAR/i.test(c.type)
        ? t.rows.filter((r) => r[ci]?.value === '').length : 0;
      const kind = /email/i.test(c.name) ? 'email' : /phone/i.test(c.name) ? 'phone' : '';
      const sampled = kind ? t.rows.filter((r) => r[ci]?.kind !== 'null') : [];
      const invalid = kind === 'email'
        ? sampled.filter((r) => !/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(r[ci]?.value ?? '')).length
        : kind === 'phone'
          ? sampled.filter((r) => !/^[+0-9][0-9\s-]{6,}$/.test(r[ci]?.value ?? '')).length : -1;
      const nullPct = t.rows.length ? Math.round((nullCount / t.rows.length) * 1000) / 10 : 0;
      const flags: string[] = [];
      if (nullPct > 50) flags.push('high-null');
      if (t.rows.length && nullCount === t.rows.length) flags.push('all-null');
      if (emptyCount > 0) flags.push('empty-strings');
      return { column: c.name, type: c.type, notNull: c.notNull, nullCount, nullPct,
        emptyCount, invalidCount: invalid, patternKind: kind, sampledCount: sampled.length, flags };
    });
    const orphans: QualityOrphan[] = (mockForeignKeys[table] ?? []).map((fk) => ({
      fromColumn: fk.fromColumn, toTable: fk.toTable, toColumn: fk.toColumn,
      orphans: table === 'orders' ? 2 : 0, checked: t.rows.length,
    }));
    return { table, rowCount: t.rows.length, columns, orphans,
      duplicateGroups: table === 'users' ? 1 : 0, duplicateRows: table === 'users' ? 1 : 0,
      method: 'Counts are exact aggregate queries; email/phone patterns checked on a capped sample; duplicates group on all non-key columns; orphans are anti-joins per foreign key. (mock sample data)',
      durationMs: 9 };
  },
  async ExportQualityReport(report, format) {
    if (format === 'csv') {
      const lines = ['column,type,null_count,null_pct,empty_count,invalid_count,pattern,flags'];
      for (const c of report.columns) {
        lines.push([c.column, c.type, c.nullCount, c.nullPct, c.emptyCount, c.invalidCount, c.patternKind, c.flags.join('|')].join(','));
      }
      return lines.join('\n') + '\n';
    }
    return JSON.stringify(report, null, 2);
  },
  async GenerateSchemaDoc(_sessionId, format) {
    const names = Object.keys(mockTables);
    if (format === 'html') {
      const body = names.map((n) => `<h2>${n}</h2><ul>${mockTables[n].columns.map((c) => `<li><code>${c.name}</code> ${c.type}${c.pk ? ' (PK)' : ''}</li>`).join('')}</ul>`).join('\n');
      return { format, filename: 'schema-docs.html', tableCount: names.length,
        content: `<!doctype html><html><head><meta charset="utf-8"><title>Schema documentation (mock)</title></head><body><h1>Schema documentation</h1>${body}</body></html>` };
    }
    const body = names.map((n) => `## ${n}\n\n| Column | Type | PK |\n| --- | --- | --- |\n${mockTables[n].columns.map((c) => `| ${c.name} | ${c.type} | ${c.pk ? 'yes' : ''} |`).join('\n')}`).join('\n\n');
    return { format: 'md', filename: 'schema-docs.md', tableCount: names.length,
      content: `# Schema documentation (mock sample data)\n\n${body}\n` };
  },
  async SaveNotebookFile(path, _nb) { return path || '/mock/notebook.dbqnb'; },
  async LoadNotebookFile(path) {
    return { version: 1, title: 'Loaded notebook (mock)', cells: [
      { id: 'c1', kind: 'markdown', source: `# Loaded from ${path || 'file'}\nSample notebook returned by the browser mock.` },
      { id: 'c2', kind: 'sql', source: 'SELECT city, COUNT(*) AS users FROM users GROUP BY city;' },
      { id: 'c3', kind: 'chart', source: 'SELECT city, COUNT(*) AS users FROM users GROUP BY city;', chartType: 'bar' },
    ] };
  },
  async ExportNotebookHTML(nb, results) {
    const cells = nb.cells.map((c) => {
      const r = results.find((x) => x.cellId === c.id);
      const out = r?.error ? `<p>Error: ${r.error}</p>`
        : r && r.columns.length ? `<table border="1"><tr>${r.columns.map((h) => `<th>${h}</th>`).join('')}</tr>${r.rows.map((row) => `<tr>${row.map((v) => `<td>${v.kind === 'null' ? 'NULL' : v.value}</td>`).join('')}</tr>`).join('')}</table>` : '';
      return `<section><pre>${c.source}</pre>${out}</section>`;
    }).join('\n');
    return `<!doctype html><html><head><meta charset="utf-8"><title>${nb.title}</title></head><body><h1>${nb.title}</h1>${cells}</body></html>`;
  },
  async FormatAndLint(sql) {
    const warnings: LintWarning[] = [];
    if (/\bselect\s+\*/i.test(sql)) warnings.push({ rule: 'select-star', severity: 'warning', position: sql.toLowerCase().indexOf('select'), message: 'SELECT * reads every column — name the columns you need.' });
    if (/\b(delete|update)\b/i.test(sql) && !/\bwhere\b/i.test(sql)) warnings.push({ rule: 'missing-where', severity: 'error', position: -1, message: 'DELETE/UPDATE without WHERE affects every row.' });
    if (/\bdrop\s+table\b/i.test(sql)) warnings.push({ rule: 'drop-table', severity: 'error', position: -1, message: 'DROP TABLE permanently removes the table and its data.' });
    if (!/\blimit\b/i.test(sql) && /^\s*select\b/i.test(sql)) warnings.push({ rule: 'no-limit', severity: 'info', position: -1, message: 'No LIMIT — a large table will return every row.' });
    const formatted = sql.trim()
      .replace(/\s+/g, ' ')
      .replace(/\b(select|from|where|group by|order by|having|limit|join|left join|inner join|union all|union)\b/gi, (m) => '\n' + m.toUpperCase())
      .replace(/^\n/, '')
      .replace(/,\s*/g, ', ');
    return { formatted, warnings };
  },
  async GetGeoPreview(_sessionId, table, column, _limit) {
    const pt = (x: number, y: number): GeoPoint => ({ x, y });
    const rows: GeoRow[] = [
      { rowKey: [{ column: 'id', value: { isNull: false, value: '1' } }], raw: 'POINT(96.17 16.84)',
        geometry: { type: 'Point', parts: 1, rings: [[pt(96.17, 16.84)]] } },
      { rowKey: [{ column: 'id', value: { isNull: false, value: '2' } }], raw: 'POINT(96.12 16.78)',
        geometry: { type: 'Point', parts: 1, rings: [[pt(96.12, 16.78)]] } },
      { rowKey: [{ column: 'id', value: { isNull: false, value: '3' } }], raw: 'LINESTRING(96.10 16.75, 96.17 16.84, 96.22 16.90)',
        geometry: { type: 'LineString', parts: 1, rings: [[pt(96.10, 16.75), pt(96.17, 16.84), pt(96.22, 16.90)]] } },
      { rowKey: [{ column: 'id', value: { isNull: false, value: '4' } }], raw: 'POLYGON((96.08 16.72, 96.26 16.72, 96.26 16.94, 96.08 16.94, 96.08 16.72))',
        geometry: { type: 'Polygon', parts: 1, rings: [[pt(96.08, 16.72), pt(96.26, 16.72), pt(96.26, 16.94), pt(96.08, 16.94), pt(96.08, 16.72)]] } },
    ];
    return { table, column, rows, bbox: { minX: 96.08, minY: 16.72, maxX: 96.26, maxY: 16.94 },
      scanned: 5, skipped: 1,
      method: 'WKT/GeoJSON text parsed in Go; PostGIS geometry read as text. Offline SVG map — no tiles. (mock sample data: Yangon area)' };
  },
  async VectorSimilarity(req) {
    const matches: VectorMatch[] = [1, 2, 3, 4, 5].map((i) => ({
      rowKey: [{ column: 'id', value: { isNull: false, value: String(i) } }],
      distance: Math.round((req.metric === 'l2' ? 0.12 * i : 0.03 * i) * 1000) / 1000,
      preview: `[0.${i}1, -0.0${i}, 0.42, …]`,
    }));
    return { table: req.table, column: req.column, metric: req.metric || 'cosine', dimensions: 384,
      matches: matches.slice(0, req.limit || 20), rowsScanned: 128, skipped: 2, truncated: false,
      method: 'Distances computed in Go over up to 5,000 scanned rows; lower distance = closer. (mock sample data)',
      durationMs: 7 };
  },
  async GitSyncStatus(dir) {
    return { dir, isRepo: Boolean(dir), branch: 'main', remote: 'git@github.com:hidecard/saved-queries.git',
      dirty: true, changedFiles: ['users-by-city.sql'], ahead: 1, behind: 0, sqlFiles: 12,
      detail: dir ? 'Mock status — sample data.' : 'Choose a folder first.' };
  },
  async GitSyncInit(dir, remote) {
    return { ok: true, count: 0, files: [], message: `Initialized git repo in ${dir}${remote ? ' with remote ' + remote : ''} (mock)` };
  },
  async GitSyncPull(dir) {
    return { ok: true, count: 2, files: ['orders-daily.sql', 'users-by-city.sql'], message: `Pulled latest saved queries into ${dir} — fast-forward only, never forced (mock)` };
  },
  async GitSyncPush(dir, message) {
    return { ok: true, count: 1, files: ['users-by-city.sql'], message: `Committed "${message || 'Update saved queries'}" and pushed from ${dir} (mock)` };
  },
  async ExportSavedQueriesToDir(dir) {
    return { ok: true, count: 3, files: ['users-by-city.sql', 'orders-daily.sql', 'revenue.sql'], message: `Exported 3 saved queries to ${dir} (mock)` };
  },
  async ImportSavedQueriesFromDir(dir) {
    return { ok: true, count: 2, files: ['orders-daily.sql', 'revenue.sql'], message: `Imported 2 saved queries from ${dir} (mock)` };
  },
  async RedisScan(_profileId, pattern, cursor, _count) {
    const all = Object.entries(mockRedis).map(([key, v]) => ({ key, type: v.type, ttlSeconds: v.ttl }));
    const rx = new RegExp('^' + (pattern || '*').replace(/[.+^${}()|[\]\\]/g, '\\$&').replace(/\*/g, '.*').replace(/\?/g, '.') + '$');
    const matched = all.filter((k) => rx.test(k.key));
    const start = Number(cursor) || 0;
    const page = matched.slice(start, start + 4);
    const next = start + 4 < matched.length ? start + 4 : 0;
    return { keys: page, nextCursor: next, pattern: pattern || '*', database: 0 };
  },
  async RedisGetKey(_profileId, key) {
    const v = mockRedis[key];
    if (!v) return { key, type: 'none', exists: false, ttlSeconds: -2, value: '', entries: [], size: -1, truncated: false, note: 'Key does not exist (mock).' };
    return { key, type: v.type, exists: true, ttlSeconds: v.ttl,
      value: v.type === 'string' ? v.value : '', entries: v.entries ?? [],
      size: v.type === 'string' ? v.value.length : (v.entries?.length ?? 0),
      truncated: false, note: 'Mock sample data.' };
  },
  async RedisSetString(profileId, key, value, confirm) {
    mockGuardNoSQL(profileId, confirm, 'setting a Redis key');
    mockRedis[key] = { type: 'string', ttl: mockRedis[key]?.ttl ?? -1, value };
    return { ok: true, key, affected: 1, message: `Set ${key} (mock)` };
  },
  async RedisDeleteKey(profileId, key, confirm) {
    mockGuardNoSQL(profileId, confirm, 'deleting a Redis key');
    const existed = key in mockRedis;
    delete mockRedis[key];
    return { ok: true, key, affected: existed ? 1 : 0, message: existed ? `Deleted ${key} (mock)` : `${key} did not exist (mock)` };
  },
  async RedisSetTTL(profileId, key, ttlSeconds, confirm) {
    mockGuardNoSQL(profileId, confirm, 'changing a Redis TTL');
    if (mockRedis[key]) mockRedis[key].ttl = ttlSeconds;
    return { ok: true, key, affected: mockRedis[key] ? 1 : 0, message: `TTL of ${key} set to ${ttlSeconds}s (mock)` };
  },
  async MongoListCollections(_profileId) {
    return Object.entries(mockMongo).map(([name, docs]) => ({
      name, type: 'collection', estimatedDocs: docs.length,
    }));
  },
  async MongoFind(_profileId, collection, filterJSON, limit) {
    const docs = mockMongo[collection] ?? [];
    let filter: Record<string, unknown> = {};
    try { filter = JSON.parse(filterJSON || '{}') as Record<string, unknown>; }
    catch { throw new Error('invalid_filter: Filter is not valid JSON — fix the filter and try again'); }
    const matched = docs.filter((d) => Object.entries(filter).every(([k, v]) => {
      const got = (d as Record<string, unknown>)[k];
      return JSON.stringify(got) === JSON.stringify(v);
    }));
    const lim = Math.min(200, Math.max(1, limit || 50));
    return { collection, documents: matched.slice(0, lim).map((d) => JSON.stringify(d)),
      count: matched.length, limit: lim, truncated: matched.length > lim };
  },
  async MongoInsertDocument(profileId, collection, docJSON, confirm) {
    mockGuardNoSQL(profileId, confirm, 'inserting a MongoDB document');
    let doc: Record<string, unknown>;
    try { doc = JSON.parse(docJSON) as Record<string, unknown>; }
    catch { throw new Error('invalid_document: Document is not valid JSON — fix it and try again'); }
    if (!doc._id) doc._id = { $oid: 'mock' + Date.now().toString(16) };
    (mockMongo[collection] ??= []).push(doc);
    return { ok: true, collection, affected: 1, insertedId: JSON.stringify(doc._id), message: `Inserted into ${collection} (mock)` };
  },
  async MongoUpdateDocument(profileId, collection, idJSON, docJSON, confirm) {
    mockGuardNoSQL(profileId, confirm, 'updating a MongoDB document');
    let doc: Record<string, unknown>;
    try { doc = JSON.parse(docJSON) as Record<string, unknown>; }
    catch { throw new Error('invalid_document: Document is not valid JSON — fix it and try again'); }
    const docs = mockMongo[collection] ?? [];
    const i = docs.findIndex((d) => JSON.stringify((d as Record<string, unknown>)._id) === idJSON);
    if (i >= 0) docs[i] = { ...docs[i], ...doc, _id: (docs[i] as Record<string, unknown>)._id };
    return { ok: true, collection, affected: i >= 0 ? 1 : 0, insertedId: '', message: i >= 0 ? `Updated document in ${collection} (mock)` : 'No document matched that _id (mock)' };
  },
  async MongoDeleteDocument(profileId, collection, idJSON, confirm) {
    mockGuardNoSQL(profileId, confirm, 'deleting a MongoDB document');
    const docs = mockMongo[collection] ?? [];
    const before = docs.length;
    mockMongo[collection] = docs.filter((d) => JSON.stringify((d as Record<string, unknown>)._id) !== idJSON);
    const affected = before - mockMongo[collection].length;
    return { ok: true, collection, affected, insertedId: '', message: affected ? `Deleted document from ${collection} (mock)` : 'No document matched that _id (mock)' };
  },
  async PickDataFile() { return '~/Downloads/sales-2026.parquet'; },
  async OpenDataFile(path) {
    const base = path.split(/[\\/]/).pop() ?? 'data';
    const table = base.replace(/\.[^.]+$/, '').replace(/[^a-z0-9]+/gi, '_').toLowerCase() || 'data';
    const format = /\.parquet|\.pq$/i.test(path) ? 'parquet' : /\.csv|\.tsv$/i.test(path) ? 'csv' : 'json';
    const profile: Profile = { ...mockProfileBase, id: Math.max(0, ...mockProfiles.map((x) => x.id)) + 1,
      name: 'File: ' + base, driver: 'sqlite', path: '/tmp/db-quick-browser-files/' + table + '.db',
      group: 'Data files', color: 'local', readOnly: true };
    mockProfiles = [...mockProfiles, profile];
    return { profileId: profile.id, profile, sourcePath: path,
      tempDbPath: profile.path, table: 'users', rowCount: 1284,
      columns: [{ name: 'id', type: 'INTEGER' }, { name: 'name', type: 'TEXT' }, { name: 'city', type: 'TEXT' }],
      format, truncated: false,
      note: `Imported ${base} into a temporary read-only SQLite database — query it like any table; the original file is untouched. (mock sample data)` };
  },
  async GetPerfStats(_sessionId) {
    const driver = mockSessionProfile?.driver ?? 'sqlite';
    const sqlite = driver === 'sqlite';
    const threshold = mockSettings.longQueryThresholdSec || 30;
    const tableSizes = Object.entries(mockTables).map(([table, t]) => ({
      table, rows: t.rows.length, sizeBytes: t.rows.length * 4096, indexBytes: Math.round(t.rows.length * 4096 * 0.3),
    })).sort((a, b) => b.sizeBytes - a.sizeBytes);
    const now = Date.now();
    const sizeHistory = [30, 21, 14, 7, 0].map((daysAgo, i) => ({
      capturedAt: new Date(now - daysAgo * 86400000).toISOString(),
      databaseSizeBytes: Math.round(48 * 1024 * 1024 * (0.82 + i * 0.045)),
      tables: tableSizes.map((t) => ({
        ...t, sizeBytes: Math.round(t.sizeBytes * (0.82 + i * 0.045)),
        rows: Math.round(t.rows * (0.82 + i * 0.045)),
      })),
    }));
    return { driver, serverVersion: `${mockVersions[driver] ?? '0.0.0'} (mock)`,
      database: mockSessionProfile?.database || mockSessionProfile?.path || 'atuthin.db',
      databaseSizeBytes: 48 * 1024 * 1024,
      tableSizes,
      activeConnections: sqlite ? -1 : 7,
      uptimeSec: sqlite ? -1 : 86400 * 3 + 3600,
      cacheHitRatio: sqlite ? -1 : 0.982,
      slowQueries: [
        { sql: 'SELECT * FROM orders JOIN users ON users.id = orders.user_id WHERE orders.total > 100000', calls: 42, avgMs: 640, totalMs: 26880, source: 'local history' },
        { sql: 'SELECT city, COUNT(*) FROM users GROUP BY city', calls: 128, avgMs: 85, totalMs: 10880, source: 'local history' },
      ],
      notes: sqlite
        ? ['SQLite has no server connections, uptime or cache ratio — shown as n/a.', 'Slow queries come from local history on this machine. (mock sample data)']
        : ['Slow queries come from local history on this machine. (mock sample data)'],
      durationMs: 11,
      longRunning: sqlite ? [] : [
        { id: '8123', user: 'app_user', database: 'shop', state: 'active',
          sql: 'SELECT * FROM orders WHERE total > 100000 ORDER BY created_at',
          durationSec: threshold + 42, waitEvent: 'IO: DataFileRead' },
        { id: '8124', user: 'report_ro', database: 'shop', state: 'active',
          sql: 'SELECT city, COUNT(*) FROM users GROUP BY city',
          durationSec: 3, waitEvent: '' },
      ],
      longQueryThresholdSec: threshold,
      pool: { open: 4, inUse: 1, idle: 3, waitCount: 0, waitDurationMs: 0,
        maxOpen: 0, serverMaxConns: sqlite ? -1 : 100,
        note: "This app's connection pool to the server. (mock sample data)" },
      deadlocks: sqlite
        ? { available: false, count: -1, source: '', note: 'Deadlocks are n/a for a local SQLite file. (mock)' }
        : { available: true, count: 2, source: driver === 'mysql' ? 'Innodb_deadlocks status' : driver === 'sqlserver' ? 'sys.dm_os_performance_counters' : 'pg_stat_database',
            note: 'Cumulative since the last statistics reset. (mock sample data)' },
      sizeHistory,
      snapshotNote: 'Size snapshot recorded (view); history keeps the newest 200 points per profile in app.db (sizes only, never row data). (mock sample data)',
      health: { score: sqlite ? 72 : 68,
        formula: 'Overall = mean of the measured category scores (n/a categories are excluded, never guessed). Connection: 100 at <=70% of the server connection limit, falling linearly to 0 at 100%. Index: 100 - 40*(tables without a primary key / tables) - 30*(unused indexes / indexes, when usage stats exist). Data quality: 100 with no orphan foreign-key rows, else 100 - 10 per foreign key with orphans - orphan rows (capped deduction 50). Slow queries: 100/80/60/40/20 for a worst average of <=100ms/<=500ms/<=1s/<=5s/>5s, minus 10 per query currently running past the long-query threshold (max -30). Size: 100 at <=10% database growth across the stored snapshots, falling linearly to 0 at 100% growth.',
        categories: [
          { id: 'connection', label: 'Connection', status: sqlite ? 'na' : 'ok',
            score: sqlite ? -1 : 100,
            evidence: sqlite ? ['local file: no server connection limit (mock)']
              : ['7 active connections', 'server limit 100 connections', '7% of the connection limit in use (mock)'] },
          { id: 'index', label: 'Index', status: 'warn', score: 63,
            evidence: ['12 tables, 2 without a primary key', '18 indexes', '3 unused non-unique indexes (usage stats) (mock)'] },
          { id: 'dataQuality', label: 'Data quality', status: 'ok', score: 100,
            evidence: ['0 orphan rows across 9 of 9 foreign keys checked (cap 20, first column each) (mock)'] },
          { id: 'slow', label: 'Slow queries', status: 'warn', score: 50,
            evidence: ['worst average 640 ms over 42 calls (local history)',
              `1 queries currently running past the ${threshold}s threshold (mock)`] },
          { id: 'size', label: 'Size growth', status: 'ok', score: 86,
            evidence: ['database size grew about 22% across 5 snapshots (mock)'] },
        ] },
    };
  },
  async GetPerfAnalysis(sessionId) {
    const stats = await mockApi.GetPerfStats(sessionId);
    const sqlite = stats.driver === 'sqlite';
    const bottlenecks: PerfBottleneck[] = [
      ...stats.slowQueries.map((q, i) => ({ id: 'slow-' + i, kind: 'slow-query',
        title: `Slow query — ${Math.round(q.totalMs)} ms total`, severity: i === 0 ? 'high' : 'medium',
        score: 85 - i * 15,
        evidence: `Source ${q.source}: ${q.calls} calls, avg ${Math.round(q.avgMs)} ms, total ${Math.round(q.totalMs)} ms. ${q.sql} (mock)`,
        recommendation: 'Run EXPLAIN on this statement; look for sequential/full scans before adding any index.' })),
      ...stats.longRunning.filter((q) => q.durationSec >= stats.longQueryThresholdSec)
        .map((q) => ({ id: 'running-' + q.id, kind: 'running-query',
          title: `Query running for ${Math.round(q.durationSec)}s`, severity: 'high', score: 75,
          evidence: `Running ${Math.round(q.durationSec)}s (threshold ${stats.longQueryThresholdSec}s), user ${q.user}, state ${q.state}: ${q.sql} (mock)`,
          recommendation: 'Check whether it is blocked or scanning; this app never kills queries.' })),
      ...(stats.deadlocks.available && stats.deadlocks.count > 0
        ? [{ id: 'deadlocks', kind: 'deadlocks', title: 'Deadlocks recorded', severity: 'medium', score: 65,
            evidence: `${stats.deadlocks.count} deadlocks (${stats.deadlocks.source}). (mock)`,
            recommendation: 'Touch tables/rows in a consistent order and keep transactions short.' }] : []),
    ].sort((a, b) => b.score - a.score);
    return { stats, bottlenecks,
      queryStats: { source: 'local history', count: 128, errors: 3, avgMs: 42, p95Ms: 310,
        maxMs: 1240, slowestSql: stats.slowQueries[0]?.sql ?? '',
        note: 'Execution times recorded by this app for queries run here. (mock sample data)' },
      capabilities: sqlite
        ? ['available: EXPLAIN QUERY PLAN (scan/search tree; no costs or actual times — SQLite does not report them)',
           'available: table/index sizes via dbstat when compiled in, else names only',
           'n/a: index usage statistics — SQLite does not track per-index scans',
           'n/a: connections, uptime, cache hit ratio — local file; slow queries come from local history']
        : ['available: EXPLAIN + EXPLAIN ANALYZE where the server supports it',
           'available: table/index sizes and index usage from server catalogs',
           'available: slow queries from server statement stats when readable, else local history',
           'available: connections, cache hit ratio, deadlocks, running queries'] };
  },
  async PickBackupFolder(){ return '~/Backups'; },
  async CreateBackup(_sessionId, req){
    if (req.encrypt && (req.passphrase ?? '').length < 8)
      throw new Error('validation: Encryption passphrase must be at least 8 characters');
    const tables = req.scope === 'table'
      ? [{ name: req.table, rows: 1284 }]
      : [{name:'courses',rows:385},{name:'lessons',rows:39736},{name:'users',rows:1284}];
    const ext = (req.scope === 'full' ? '.db' : '.sql') + (req.compress ? '.gz' : '') + (req.encrypt ? '.enc' : '');
    const entry: BackupEntry = {
      id: mockBackupSeq++, jobId: 0, profileId: 1, profileName: 'atuthin-local',
      driver: 'sqlite', scope: req.scope, table: req.table || undefined,
      filePath: `${req.destDir || '~/Backups'}/atuthin-backup-${Date.now()}${ext}`,
      kind: req.scope === 'full' ? 'sqlite-file' : 'sql', bytes: 1048576,
      sha256: 'd4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3',
      compressed: req.compress, encrypted: req.encrypt, status: 'unverified',
      verifyDetail: '', tables, totalRows: tables.reduce((n,t)=>n+t.rows,0),
      fileExists: true, createdAt: new Date().toISOString(),
    };
    mockBackups = [entry, ...mockBackups];
    return entry;
  },
  async ListBackups(){ return [...mockBackups]; },
  async VerifyBackup(id, passphrase, restoreTest){
    const entry = mockBackups.find((b)=>b.id===id);
    if (!entry) throw new Error('not_found: Backup not found in the catalogue');
    if (entry.encrypted && !passphrase)
      throw new Error('passphrase_required: This backup is encrypted — enter its passphrase to continue');
    const passed = entry.id !== 1;
    entry.status = passed ? 'verified' : 'failed';
    entry.verifiedAt = new Date().toISOString();
    entry.verifyDetail = passed
      ? 'Checksum, integrity and restore test passed. (mock sample data)'
      : 'Verification failed — see checks. (mock sample data)';
    return { backupId:id, filePath:entry.filePath, passed, checksumOk:passed,
      integrityOk:passed, restoreTest: restoreTest ? (passed ? 'pass' : 'fail') : 'not-run',
      checks: passed
        ? ['OK SHA-256 checksum matches manifest','OK SQLite integrity_check ok',
           ...(restoreTest ? ['OK restore test: tables and row counts match manifest'] : [])]
        : ['FAIL checksum mismatch — file changed since backup'],
      tables: entry.tables, detail: entry.verifyDetail, verifiedAt: entry.verifiedAt };
  },
  async CompareBackups(idA, idB){
    const a = mockBackups.find((b)=>b.id===idA); const b = mockBackups.find((x)=>x.id===idB);
    if (!a || !b) throw new Error('not_found: Backup not found in the catalogue');
    const names = [...new Set([...a.tables.map(t=>t.name), ...b.tables.map(t=>t.name)])].sort();
    const rows = names.map((name)=>{
      const ta = a.tables.find(t=>t.name===name); const tb = b.tables.find(t=>t.name===name);
      const change = !ta ? 'added' : !tb ? 'removed' : ta.rows!==tb.rows ? 'rows-changed' : 'same';
      return { table:name, change, rowsA:ta?.rows??0, rowsB:tb?.rows??0, delta:(tb?.rows??0)-(ta?.rows??0) };
    });
    return { aName:a.filePath.split('/').pop()??'', bName:b.filePath.split('/').pop()??'', rows,
      added:rows.filter(r=>r.change==='added').length, removed:rows.filter(r=>r.change==='removed').length,
      changed:rows.filter(r=>r.change==='rows-changed').length, same:rows.filter(r=>r.change==='same').length,
      note:'Manifest diff: table set and row counts only — row contents are not compared.' };
  },
  async DeleteBackup(id, confirmText){
    if (confirmText.trim() !== 'DELETE')
      throw new Error('confirm_required: Type DELETE to confirm deleting this backup file');
    mockBackups = mockBackups.filter((b)=>b.id!==id);
  },
  async PreviewBackupRestore(_sessionId, id){
    const entry = mockBackups.find((b)=>b.id===id);
    if (!entry) throw new Error('not_found: Backup not found in the catalogue');
    return { filePath:entry.filePath, bytes:entry.bytes, statementCount:entry.tables.length,
      tables:entry.tables.map(t=>t.name), destructiveCount:entry.tables.length,
      destructivePreview:entry.tables.map(t=>`Replace table ${t.name} (${t.rows} rows in backup)`),
      kinds:[`${entry.kind}: ${entry.scope}`],
      warnings:[...(entry.encrypted?['Encrypted backup — the passphrase is required to restore and is never stored.']:[]),
        ...(entry.status!=='verified'?[`This backup is ${entry.status} — run Verify before relying on it.`]:[])],
      targetProfile:'atuthin-local', targetReadOnly:false, targetProduction:false,
      requiresExtraConfirm:false };
  },
  async RestoreBackupIntoSession(_sessionId, id, _passphrase, confirmText, _extraConfirm){
    const entry = mockBackups.find((b)=>b.id===id);
    if (!entry) throw new Error('not_found: Backup not found in the catalogue');
    if (confirmText.trim() !== 'atuthin-local')
      return { filePath:entry.filePath, executed:0, total:entry.tables.length, durationMs:0,
        error:'confirm_required: Type the target profile name (atuthin-local) to confirm the restore' };
    return { filePath:entry.filePath, executed:entry.tables.length, total:entry.tables.length, durationMs:120 };
  },
  async RestoreBackupToNewDB(id, _passphrase, destPath, confirmText){
    const entry = mockBackups.find((b)=>b.id===id);
    if (!entry) throw new Error('not_found: Backup not found in the catalogue');
    const base = destPath.split('/').pop() ?? '';
    if (confirmText.trim() !== base)
      throw new Error(`confirm_required: Type the new database file name (${base}) to confirm`);
    return { filePath:destPath, executed:entry.tables.length, total:entry.tables.length, durationMs:90 };
  },
  async ListBackupJobs(){ return [...mockBackupJobs]; },
  async SaveBackupJob(job){
    const saved = { ...job, id: job.id || Math.max(0,...mockBackupJobs.map(j=>j.id))+1,
      nextRunAt:'2026-12-18T02:00:00Z', createdAt: job.createdAt || new Date().toISOString() };
    mockBackupJobs = [...mockBackupJobs.filter(j=>j.id!==saved.id), saved];
    return saved;
  },
  async DeleteBackupJob(id){ mockBackupJobs = mockBackupJobs.filter(j=>j.id!==id); },
  async RunBackupJobNow(id){
    const job = mockBackupJobs.find(j=>j.id===id);
    if (!job) throw new Error('not_found: Backup job not found');
    const entry = await mockApi.CreateBackup('', { scope:job.scope, table:job.table,
      destDir:job.folder, compress:job.compress, encrypt:false });
    entry.jobId = id;
    job.lastRunAt = new Date().toISOString();
    job.lastStatus = 'ok: ' + entry.filePath.split('/').pop();
    return entry;
  },
  async PreviewRetention(jobId){
    const job = mockBackupJobs.find(j=>j.id===jobId);
    if (!job) throw new Error('not_found: Backup job not found');
    const mine = mockBackups.filter(b=>b.jobId===jobId);
    return { jobId, keepN:job.keepN, keepDays:job.keepDays, keep:mine, delete:[],
      note:'Kept when among the newest KeepN OR younger than KeepDays (0 disables a rule). Only backups created by this job are considered.' };
  },
  async ApplyRetentionNow(_jobId, confirmText){
    if (confirmText.trim() !== 'DELETE')
      throw new Error('confirm_required: Type DELETE to confirm applying retention (files are removed)');
    return 0;
  },
  async PickProjectFolder(){ return '~/projects/atuthin-db'; },
  async CreateProject(dir, name, _sessionId){
    const info: ProjectInfo = { ...mockProject, path: dir || '~/projects/new-project',
      config: { ...mockProject.config, name: name || 'New Project' } };
    mockRecents = [{ path: info.path, name: info.config.name,
      lastOpenedAt: new Date().toISOString(), exists: true },
      ...mockRecents.filter(r=>r.path!==info.path)];
    return info;
  },
  async OpenProject(dir){
    const info = { ...mockProject, path: dir || mockProject.path };
    mockRecents = [{ path: info.path, name: info.config.name,
      lastOpenedAt: new Date().toISOString(), exists: true },
      ...mockRecents.filter(r=>r.path!==info.path)];
    return info;
  },
  async SaveProjectConfig(dir, cfg){
    return { ...mockProject, path: dir, config: { ...cfg, updatedAt: new Date().toISOString() } };
  },
  async ListRecentProjects(){ return [...mockRecents]; },
  async ForgetRecentProject(path){ mockRecents = mockRecents.filter(r=>r.path!==path); },
  async ProjectGitStatus(_dir){ return mockProject.git; },
  async ExportProjectArtifacts(dir, _sessionId){
    return { path: dir, snapshots:1, migrations:1, queries:1, diagrams:1,
      files:['database/schema/atuthin-local-snapshot.json',
        'database/migrations/202612150001_add_lessons.up.sql',
        'database/migrations/202612150001_add_lessons.down.sql',
        'queries/top-courses.sql','diagrams/atuthin-erd.json'],
      note:'Schema metadata, migration SQL, saved queries and diagram layouts only — no row data, no secrets. (mock sample data)' };
  },

  // Studio Phases 9+10 mocks (sample data)
  async ListPipelines(){ return mockPipelines.map(p=>({ ...p })); },
  async SavePipeline(p){
    if (!p.name.trim()) throw new Error('invalid_pipeline: Pipeline name is required');
    if (!p.mappings.length) throw new Error('invalid_pipeline: Add at least one column mapping');
    const now = new Date().toISOString();
    if (p.id) {
      const saved = { ...p, updatedAt: now };
      mockPipelines = mockPipelines.map(x=>x.id===p.id ? saved : x);
      return saved;
    }
    const saved = { ...p, id: mockPipelineSeq++, createdAt: now, updatedAt: now };
    mockPipelines = [saved, ...mockPipelines];
    return saved;
  },
  async DeletePipeline(id){ mockPipelines = mockPipelines.filter(p=>p.id!==id); },
  async ListPipelineRuns(pipelineId){
    return mockPipelineRuns.filter(r=>!pipelineId || r.pipelineId===pipelineId).map(r=>({ ...r }));
  },
  async PreviewPipeline(p){
    const cols = p.mappings.map(m=>m.target);
    const sample: Record<string,string> = { id:'101', title:'Python loops in depth', course_id:'12',
      name:'Aung Khant', email:'aung@example.com' };
    const rows = [0,1,2].map(i=>cols.map(c=> c==='id' ? String(101+i) : (sample[c] ?? 'value')));
    return { sourceColumns: p.mappings.map(m=>m.source), targetColumns: cols, rows,
      scanned: 1204, valid: 1198, invalid: 4, duplicates: 2,
      errors:[{ row: 57, column: cols[1] ?? cols[0], message: (cols[1] ?? cols[0]) + ' is required but empty' }],
      typeMapping: p.mappings.map(m=>({ sourceColumn:m.source,
        sourceType: m.type==='int' ? 'INTEGER' : 'TEXT', targetColumn:m.target,
        targetType: m.type || 'text', note:'' })),
      insertSql: p.target.kind==='file'
        ? 'Write ' + (p.target.fileFormat || 'csv').toUpperCase() + ' file: ' + (p.target.filePath || '')
        : 'INSERT INTO "' + (p.target.table || 'target') + '" (' + cols.map(c=>'"'+c+'"').join(', ') +
          ') VALUES (' + cols.map(()=>'?').join(', ') + ')  -- one per row, batched in a transaction',
      note:'Mock sample data — the desktop app previews the real source.' };
  },
  async RunPipeline(_jobId, p, _src, _tgt, confirm){
    if (!confirm) throw new Error('confirm_required: Preview the pipeline and confirm before running');
    const preview = await mockApi.PreviewPipeline(p, '', '');
    const run: PipelineRun = { id: mockPipelineRuns.length + 3, pipelineId: p.id ?? 0,
      pipeline: p.name, status:'ok', scanned: preview.scanned, inserted: preview.valid,
      skipped: preview.invalid + preview.duplicates, duplicates: preview.duplicates,
      batches:[{ index:0, status:'ok', rows: preview.valid, inserted: preview.valid }],
      startedAt: new Date().toISOString(), finishedAt: new Date().toISOString(), durationMs: 1200 };
    mockPipelineRuns = [run, ...mockPipelineRuns];
    return run;
  },
  async PausePipeline(_jobId, _paused){},
  async RetryPipelineBatch(runId, batchIndex, _tgt, confirm){
    if (!confirm) throw new Error('confirm_required: Confirm the explicit retry of the failed batch');
    const run = mockPipelineRuns.find(r=>r.id===runId);
    if (!run) throw new Error('pipeline_run_not_found: Pipeline run no longer exists');
    const batch = run.batches[batchIndex];
    if (batch) { run.inserted += batch.rows; batch.inserted = batch.rows; batch.status = 'ok'; batch.error = ''; }
    if (!run.batches.some(b=>b.status==='failed')) { run.status = 'ok'; run.error = ''; }
    return { ...run };
  },
  async ExportPipelineToProject(projectDir, p){
    return projectDir.replace(/\/$/,'') + '/pipelines/' + p.name.toLowerCase().replace(/[^a-z0-9]+/g,'-') + '.json';
  },
  async ImportPipelineFromProject(path){
    const name = (path.split('/').pop() || 'imported-pipeline').replace(/\.json$/,'');
    return mockApi.SavePipeline({ name, source:{ kind:'file', filePath:'~/Downloads/data.csv' },
      target:{ kind:'table', table:'lessons' },
      mappings:[{ source:'id', target:'id', type:'int' }],
      cleaning:{ trim:true, collapseSpace:false, dedupe:false }, batchSize:500, onValidationError:'skip' });
  },
  async PickPipelineFile(){ return '~/Downloads/lessons.csv'; },
  async ListTestSuites(){ return mockSuites.map(s=>({ ...s })); },
  async SaveTestSuite(suite){
    if (!suite.name.trim()) throw new Error('invalid_suite: Test suite name is required');
    const now = new Date().toISOString();
    if (suite.id) {
      const saved = { ...suite, updatedAt: now };
      mockSuites = mockSuites.map(x=>x.id===suite.id ? saved : x);
      return saved;
    }
    const saved = { ...suite, id: mockSuiteSeq++, createdAt: now, updatedAt: now };
    mockSuites = [saved, ...mockSuites];
    return saved;
  },
  async DeleteTestSuite(id){ mockSuites = mockSuites.filter(s=>s.id!==id); },
  async ListTestReports(suiteId){
    return mockReports.filter(r=>!suiteId || r.suiteId===suiteId).map(r=>({ ...r }));
  },
  async RunTestSuite(_sessionId, suite){
    const results = suite.tests.map(t=> !t.enabled
      ? { name:t.name, kind:t.kind, status:'skip', detail:'Disabled', durationMs:0 }
      : t.kind==='sql' && !/^\s*select\b/i.test(t.sql || '')
        ? { name:t.name, kind:t.kind, status:'error', detail:'SQL assertions run read-only — refused and not executed', durationMs:1 }
        : { name:t.name, kind:t.kind, status:'pass', detail:'Check passed (mock sample data)', durationMs:5 });
    const report: TestReport = { id: mockReports.length + 2, suiteId: suite.id ?? 0,
      suite: suite.name, profile:'atuthin-local',
      passed: results.filter(r=>r.status==='pass').length,
      failed: results.filter(r=>r.status==='fail').length,
      skipped: results.filter(r=>r.status==='skip').length,
      errors: results.filter(r=>r.status==='error').length,
      results, startedAt: new Date().toISOString(), finishedAt: new Date().toISOString(), durationMs: 42 };
    mockReports = [report, ...mockReports];
    return report;
  },
  async ExportTestReport(report, format){
    if (format === 'html') {
      return '<!doctype html><html><head><meta charset="utf-8"><title>Test report — ' + report.suite +
        '</title></head><body><h1>Test report — ' + report.suite + '</h1><p>Passed ' + report.passed +
        ' · Failed ' + report.failed + ' · Skipped ' + report.skipped + ' · Errors ' + report.errors +
        '</p></body></html>';
    }
    return JSON.stringify(report, null, 2);
  },
  async ExportTestSuiteToProject(projectDir, suite){
    return projectDir.replace(/\/$/,'') + '/tests/' + suite.name.toLowerCase().replace(/[^a-z0-9]+/g,'-') + '.json';
  },
  async ImportTestSuiteFromProject(path){
    const name = (path.split('/').pop() || 'imported-suite').replace(/\.json$/,'');
    return mockApi.SaveTestSuite({ name, tests:[
      { name:'row count', kind:'sql', enabled:true, sql:'SELECT COUNT(*) > 0 FROM users', expect:'truthy' }], seeds:[] });
  },
  async PreviewSeed(_sessionId, seed){
    const names = ['Aung Khant','Thiri Nanda','Zaw Min','May Thazin','Ko Phyo'];
    const rows = names.slice(0, Math.min(5, seed.count)).map((n,i)=>
      [String(i+1), n, n.toLowerCase().replace(/\s+/g,'.') + '@example.com']);
    return { table: seed.table, columns:['id','name','email'], plans:[], rows };
  },
  async InsertSeed(_sessionId, seed, confirm){
    if (!confirm) throw new Error('confirm_required: Preview the seed rows and confirm before inserting');
    return { inserted: seed.count, durationMs: 25 };
  },
  async ListUsersGrants(_sessionId) {
    const driver = mockSessionProfile?.driver ?? 'sqlite';
    if (driver === 'sqlite') {
      return { supported: false, driver, users: [],
        note: 'SQLite has no database users or grants — file permissions control access. Connect to MySQL, PostgreSQL or SQL Server to see users here. (mock)' };
    }
    return { supported: true, driver, note: 'Read-only view. (mock sample data)', users: [
      { name: 'app_user', host: '%', roles: ['readwrite'], grants: ['SELECT, INSERT, UPDATE, DELETE on app.*'] },
      { name: 'report_ro', host: '10.0.0.%', roles: ['readonly'], grants: ['SELECT on app.*'] },
      { name: 'admin', host: 'localhost', roles: ['db_owner'], grants: ['ALL PRIVILEGES'] },
    ] };
  },
  // --- v0.8.0 mocks ---
  async InspectSSHKey(path) {
    const p = path.trim();
    if (!p) return { path: p, exists: false, valid: false, encrypted: false, message: 'No key path given — the SSH agent will be used. (mock)' };
    if (/missing|notfound|nope/i.test(p)) return { path: p, exists: false, valid: false, encrypted: false, message: 'Key file not found. (mock)' };
    const encrypted = /encrypt|protected|passphrase|id_ed25519|id_rsa/i.test(p) && !/plain|unencrypted/i.test(p);
    return { path: p, exists: true, valid: true, encrypted,
      message: encrypted
        ? 'Private key is passphrase-protected — enter its passphrase below. (mock)'
        : 'Private key found, no passphrase needed. (mock)' };
  },
  async ClearSSHKeyPassphrase(profileId) {
    const profile = mockProfiles.find((x) => x.id === profileId);
    if (!profile) throw new Error('profile_not_found: Profile not found');
    const saved = { ...profile, sshHasKeyPassphrase: false };
    mockProfiles = mockProfiles.map((x) => (x.id === profileId ? saved : x));
    return saved;
  },
  async DiffQueryResults(req) {
    const started = Date.now();
    const runSide = (sql: string, label: string): QueryResult => {
      if (mockSplit(sql).length !== 1 || mockClassify(sql).kind !== 'select') {
        throw new Error(`invalid_query: ${label} must be a single SELECT statement`);
      }
      const r = mockSelect(sql);
      if (!r) throw new Error(`unsupported_query: The browser mock cannot evaluate the ${label} query — try a plain SELECT from a sample table`);
      return r;
    };
    if (!req.keyColumns.length) throw new Error('invalid_key: Pick at least one key column');
    const src = runSide(req.sourceSql, 'source');
    const tgt = runSide(req.targetSql, 'target');
    for (const k of req.keyColumns) {
      if (!src.columns.includes(k) || !tgt.columns.includes(k)) {
        throw new Error(`invalid_key: Key column "${k}" must exist in both results`);
      }
    }
    const cap = req.limit > 0 ? req.limit : 50000;
    const columns = src.columns.filter((c) => tgt.columns.includes(c));
    const project = (r: QueryResult) => r.rows.slice(0, cap).map((row) =>
      columns.map((c) => row[r.columns.indexOf(c)]));
    const keyOfRow = (row: Cell[]) => req.keyColumns.map((k) => {
      const c = row[columns.indexOf(k)];
      if (!c || c.kind === 'null') throw new Error(`invalid_key: Key column "${k}" contains NULL`);
      return c.value;
    }).join('\u0001');
    const srcRows = project(src); const tgtRows = project(tgt);
    const srcMap = new Map<string, Cell[]>(); const tgtMap = new Map<string, Cell[]>();
    for (const r of srcRows) { const k = keyOfRow(r); if (srcMap.has(k)) throw new Error('invalid_key: Duplicate key in source result'); srcMap.set(k, r); }
    for (const r of tgtRows) { const k = keyOfRow(r); if (tgtMap.has(k)) throw new Error('invalid_key: Duplicate key in target result'); tgtMap.set(k, r); }
    const keyValues = (row: Cell[]): KeyValue[] => req.keyColumns.map((k) => ({
      column: k, value: { isNull: false, value: row[columns.indexOf(k)].value },
    }));
    const rows: DiffRow[] = []; let added = 0; let removed = 0; let changed = 0; let unchanged = 0;
    for (const [k, sRow] of srcMap) {
      const tRow = tgtMap.get(k);
      if (!tRow) { added++; rows.push({ kind: 'added', key: keyValues(sRow), row: sRow }); continue; }
      const changes = columns
        .map((c, i) => ({ column: c, old: tRow[i], new: sRow[i] }))
        .filter((ch) => ch.old.kind !== ch.new.kind || ch.old.value !== ch.new.value);
      if (changes.length) { changed++; rows.push({ kind: 'changed', key: keyValues(sRow), changes, row: sRow }); }
      else unchanged++;
    }
    for (const [k, tRow] of tgtMap) {
      if (!srcMap.has(k)) { removed++; rows.push({ kind: 'removed', key: keyValues(tRow), row: tRow }); }
    }
    return {
      columns, keyColumns: req.keyColumns, sourceColumns: src.columns, targetColumns: tgt.columns,
      added, removed, changed, unchanged,
      sourceScanned: srcRows.length, targetScanned: tgtRows.length,
      truncated: src.rows.length > cap || tgt.rows.length > cap,
      rows: rows.slice(0, 5000), durationMs: Math.max(1, Date.now() - started),
    };
  },
  async BuildVisualQuery(req) {
    return mockBuildVisualQuery(req);
  },
  async BuildVisualQueryForSession(_sessionId, req) {
    const driver = mockSessionProfile?.driver ?? 'sqlite';
    return mockBuildVisualQuery({ ...req, dialect: driver === 'postgres' ? 'postgres' : driver });
  },
  async ListPlugins(){ return {dir:'~/db-quick-browser/plugins (mock)',plugins:mockPlugins.map(p=>({...p}))}; },
  async InstallPlugin(sourcePath){
    const sample=MOCK_PLUGIN_SAMPLES.find(p=>sourcePath.includes(p.id));
    if(!sample) throw new Error('invalid_plugin: Mock install only knows the examples/plugins samples (xml-exporter, markdown-exporter, thai-faker, midnight-teal-theme) — the desktop app validates any folder/.zip manifest');
    if(mockPlugins.some(p=>p.id===sample.id)) throw new Error(`plugin_exists: Plugin "${sample.name}" (${sample.id}) is already installed`);
    const installed={...sample,enabled:true};
    mockPlugins=[...mockPlugins,installed]; lsSet('plugins',mockPlugins);
    return {...installed};
  },
  async PickPluginZip(){ return 'examples/plugins/markdown-exporter.zip'; },
  async PickPluginFolder(){ return 'examples/plugins/markdown-exporter'; },
  async SetPluginEnabled(id,enabled){
    const plugin=mockPlugins.find(p=>p.id===id);
    if(!plugin) throw new Error(`plugin_not_found: Plugin "${id}" is not installed`);
    if(plugin.error) throw new Error(plugin.error);
    mockPlugins=mockPlugins.map(p=>p.id===id?{...p,enabled}:p); lsSet('plugins',mockPlugins);
  },
  async RemovePlugin(id){
    if(!mockPlugins.some(p=>p.id===id)) throw new Error(`plugin_not_found: Plugin "${id}" is not installed`);
    mockPlugins=mockPlugins.filter(p=>p.id!==id); lsSet('plugins',mockPlugins);
  },
  async OpenPluginsFolder(){ return '~/db-quick-browser/plugins (mock)'; },
};

// Mock visual-builder SQL generation (mirrors the backend shapes:
// runnable SQL with escaped literals + parameterized SQL + params).
function mockBuildVisualQuery(req: QueryBuilderRequest): QueryBuilderResult {
  const dialect = req.dialect || 'sqlite';
  if (!req.table.trim()) throw new Error('invalid_query: Pick a main table first');
  const q = (name: string): string => dialect === 'mysql'
    ? '`' + name.replace(/`/g, '``') + '`'
    : dialect === 'sqlserver' ? '[' + name.replace(/]/g, ']]') + ']'
    : '"' + name.replace(/"/g, '""') + '"';
  const qual = (table: string, column: string): string =>
    column === '*' ? (table ? `${q(table)}.*` : '*') : table ? `${q(table)}.${q(column)}` : q(column);
  const aggSql = (c: QBColumn): string => {
    if (!c.aggregate) return qual(c.table, c.column);
    if (c.aggregate === 'count-distinct') return `COUNT(DISTINCT ${qual(c.table, c.column)})`;
    return `${c.aggregate.toUpperCase()}(${qual(c.table, c.column)})`;
  };
  const params: QBValue[] = [];
  const literal = (v: QBValue): string => {
    if (v.kind === 'null') return 'NULL';
    if (v.kind === 'number') {
      if (!/^-?\d+(\.\d+)?$/.test(v.value.trim())) throw new Error(`invalid_value: "${v.value}" is not a number`);
      return v.value.trim();
    }
    if (v.kind === 'bool') return /^(true|1)$/i.test(v.value) ? (dialect === 'mysql' ? '1' : 'TRUE') : (dialect === 'mysql' ? '0' : 'FALSE');
    return "'" + v.value.replace(/'/g, "''") + "'";
  };
  const placeholder = (): string => dialect === 'postgres' ? `$${params.length}` : '?';
  const condSql = (c: QBCondition, parameterized: boolean): string => {
    const lhs = aggSql({ table: c.table, column: c.column, alias: '', aggregate: c.aggregate });
    const val = (v: QBValue): string => {
      if (!parameterized) return literal(v);
      params.push(v); return placeholder();
    };
    switch (c.operator) {
      case 'isnull': return `${lhs} IS NULL`;
      case 'notnull': return `${lhs} IS NOT NULL`;
      case 'in': return `${lhs} IN (${(c.values ?? []).map(val).join(', ')})`;
      case 'between': return `${lhs} BETWEEN ${val(c.value)} AND ${val(c.value2)}`;
      case 'like': return `${lhs} LIKE ${val(c.value)}`;
      case 'ilike': return dialect === 'postgres' ? `${lhs} ILIKE ${val(c.value)}` : `${lhs} LIKE ${val(c.value)}`;
      case 'contains': return `${lhs} LIKE ${parameterized ? val({ kind: 'text', value: `%${c.value.value}%` }) : literal({ kind: 'text', value: `%${c.value.value}%` })}`;
      case 'startswith': return `${lhs} LIKE ${parameterized ? val({ kind: 'text', value: `${c.value.value}%` }) : literal({ kind: 'text', value: `${c.value.value}%` })}`;
      default: {
        const op = { eq: '=', ne: '<>', gt: '>', gte: '>=', lt: '<', lte: '<=' }[c.operator] ?? '=';
        return `${lhs} ${op} ${val(c.value)}`;
      }
    }
  };
  const render = (parameterized: boolean): string => {
    params.length = 0;
    const cols = req.columns.length
      ? req.columns.map((c) => aggSql(c) + (c.alias ? ` AS ${q(c.alias)}` : '')).join(', ')
      : '*';
    const schemaPrefix = req.schema ? `${q(req.schema)}.` : '';
    let sql = `SELECT ${req.distinct ? 'DISTINCT ' : ''}${cols}\nFROM ${schemaPrefix}${q(req.table)}${req.tableAlias ? ` AS ${q(req.tableAlias)}` : ''}`;
    for (const j of req.joins) {
      const joinSchema = j.schema ? `${q(j.schema)}.` : schemaPrefix;
      sql += `\n${j.type.toUpperCase()} JOIN ${joinSchema}${q(j.table)}${j.alias ? ` AS ${q(j.alias)}` : ''}`;
      if (j.type !== 'cross') sql += ` ON ${qual(j.leftTable, j.leftColumn)} ${j.operator || '='} ${qual(j.rightTable, j.rightColumn)}`;
    }
    const where = (req.where ?? []).filter((c) => c.column);
    if (where.length) sql += `\nWHERE ${where.map((c, i) => (i ? `${(c.connector || 'and').toUpperCase()} ` : '') + condSql(c, parameterized)).join(' ')}`;
    if (req.groupBy?.length) sql += `\nGROUP BY ${req.groupBy.map((c) => qual(c.table, c.column)).join(', ')}`;
    const having = (req.having ?? []).filter((c) => c.column);
    if (having.length) sql += `\nHAVING ${having.map((c, i) => (i ? `${(c.connector || 'and').toUpperCase()} ` : '') + condSql(c, parameterized)).join(' ')}`;
    if (req.orderBy?.length) {
      sql += `\nORDER BY ${req.orderBy.map((o) => aggSql({ table: o.table, column: o.column, alias: '', aggregate: o.aggregate }) + (o.desc ? ' DESC' : '')).join(', ')}`;
    }
    if (req.limit > 0) {
      sql += dialect === 'sqlserver'
        ? `\nOFFSET ${req.offset || 0} ROWS FETCH NEXT ${req.limit} ROWS ONLY`
        : `\nLIMIT ${req.limit}${req.offset ? ` OFFSET ${req.offset}` : ''}`;
    }
    return sql + ';';
  };
  const sql = render(false);
  const parameterizedSql = render(true);
  return { dialect, sql, parameterizedSql, params: [...params] };
}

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

/** True when an error means the connection dropped (server restart,
 * network, tunnel) rather than a SQL/auth error. Mirrors
 * internal/recovery.Classify — keep the pattern list in sync. */
export function isConnectionLost(err: unknown): boolean {
  const msg = errorMessage(err).toLowerCase();
  if (msg.includes('connection_lost') || msg.includes('session_not_found')) return true;
  return [
    'connection reset', 'connection refused', 'broken pipe', 'connection closed',
    'closed network connection', 'server closed the connection',
    'terminating connection', 'connection terminated', 'unexpected eof',
    'i/o timeout', 'dial tcp', 'no such host', 'network is unreachable',
    'connection timed out', 'server has gone away', 'lost connection',
    'bad connection', 'reset by peer', 'forcibly closed',
    'database system is starting up', 'in recovery mode',
    'admin shutdown', 'crash shutdown', 'could not connect to server',
    'session is not connected',
  ].some((p) => msg.includes(p));
}

/** Backoff before auto-reconnect attempt n (0-based): 1s,2s,4s,8s. */
export const reconnectBackoffMs = (attempt: number): number =>
  Math.min(1000 * 2 ** Math.max(0, attempt), 15000);
export const MAX_AUTO_RECONNECTS = 4;
