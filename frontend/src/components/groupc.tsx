// Hardening Group C UI: schema snapshot/versioning (Compare tab) and
// the advanced query workspace panels (SQL Runner): presets with
// bookmarks/tags/templates + parameterized prompt, plan comparison,
// execution timeline. English UI, SVG icons, theme tokens.
import { useCallback, useEffect, useMemo, useState } from 'react';
import { Icon } from './Icon';
import {
  api, errorMessage,
  type ExecutionTimeline, type MigrationResult, type PlanComparison, type PlanLine,
  type ParamValue, type Profile, type QueryParameter, type QueryPreset, type SchemaCompareResult,
  type SchemaSnapshotMeta, type SessionInfo,
} from '../lib/api';

const fmtDate = (iso: string) => {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString();
};
const shortHash = (hash: string) => (hash ? hash.slice(0, 10) : '—');

async function copyText(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    return false;
  }
}

// ---------------------------------------------------------- Snapshots

export function SnapshotView({
  profiles, session, onError, onNotice,
}: {
  profiles: Profile[];
  session: SessionInfo | null;
  onError: (msg: string) => void;
  onNotice: (msg: string) => void;
}) {
  const [snapshots, setSnapshots] = useState<SchemaSnapshotMeta[]>([]);
  const [filterProfile, setFilterProfile] = useState(0);
  const [name, setName] = useState('');
  const [busy, setBusy] = useState(false);
  const [sourceId, setSourceId] = useState(0); // A desired
  const [targetId, setTargetId] = useState(0); // B target
  const [diff, setDiff] = useState<SchemaCompareResult | null>(null);
  const [format, setFormat] = useState('sql');
  const [migration, setMigration] = useState<MigrationResult | null>(null);
  const [importText, setImportText] = useState('');
  const [showImport, setShowImport] = useState(false);
  const [renamingId, setRenamingId] = useState(0);

  const refresh = useCallback(async () => {
    try {
      setSnapshots(await api.ListSchemaSnapshots(0) ?? []);
    } catch (e) {
      onError(errorMessage(e));
    }
  }, [onError]);

  useEffect(() => { void refresh(); }, [refresh]);

  const visible = useMemo(
    () => snapshots.filter((s) => !filterProfile || s.profileId === filterProfile),
    [snapshots, filterProfile]);

  // "No change" marker: same hash as the previous snapshot of the
  // same profile in the timeline (list is newest first).
  const unchangedIds = useMemo(() => {
    const seen = new Set<number>();
    const lastHash = new Map<number, string>();
    for (const s of [...snapshots].reverse()) {
      if (lastHash.get(s.profileId) === s.hash && s.hash) seen.add(s.id);
      lastHash.set(s.profileId, s.hash);
    }
    return seen;
  }, [snapshots]);

  const run = async (fn: () => Promise<void>) => {
    setBusy(true);
    try {
      await fn();
    } catch (e) {
      onError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  const capture = () => run(async () => {
    if (!session) {
      onError('Connect to a database first — a snapshot captures the live session schema (metadata only, read-only is fine).');
      return;
    }
    const meta = await api.CaptureSchemaSnapshot(session.id, name.trim());
    setName('');
    onNotice(`Snapshot saved: ${meta.name} (${meta.tableCount} tables, hash ${shortHash(meta.hash)})`);
    await refresh();
  });

  const doDiff = () => run(async () => {
    if (!sourceId || !targetId) {
      onError('Pick A (desired) and B (target) snapshots in the timeline first.');
      return;
    }
    setMigration(null);
    setDiff(await api.DiffSchemaSnapshots(sourceId, targetId));
  });

  const doMigration = () => run(async () => {
    if (!sourceId || !targetId) {
      onError('Pick A (desired) and B (target) snapshots first.');
      return;
    }
    setMigration(await api.SnapshotMigration({ sourceId, targetId, format, name: '' }));
  });

  const exportOne = (s: SchemaSnapshotMeta) => run(async () => {
    const json = await api.ExportSchemaSnapshot(s.id);
    const filename = `schema-snapshot-${s.name.replace(/[^a-z0-9]+/gi, '-').toLowerCase()}.json`;
    const path = await api.SaveTextFile(filename, json);
    if (path) onNotice(`Snapshot exported to ${path}`);
  });

  const importFromFile = () => run(async () => {
    const path = await api.PickSnapshotFile();
    if (!path) return;
    const meta = await api.ImportSchemaSnapshotFile(path, filterProfile);
    onNotice(`Snapshot imported: ${meta.name} (hash ${shortHash(meta.hash)})`);
    await refresh();
  });

  const importFromText = () => run(async () => {
    const meta = await api.ImportSchemaSnapshotJSON(importText, filterProfile);
    setImportText('');
    setShowImport(false);
    onNotice(`Snapshot imported: ${meta.name} (hash ${shortHash(meta.hash)})`);
    await refresh();
  });

  const byId = (id: number) => snapshots.find((s) => s.id === id);

  return (
    <section aria-label="Schema snapshots" style={{ marginTop: 28 }}>
      <div className="toolbar">
        <span className="name"><Icon name="layers" size={15} /> Schema snapshots</span>
        <span className="meta">
          Named, timestamped, hashed schema versions per profile (metadata only — never row data).
          Diff two snapshots or preview a migration between them; nothing is auto-applied.
        </span>
      </div>

      <div className="toolbar" style={{ alignItems: 'flex-end', flexWrap: 'wrap' }}>
        <div className="field" style={{ flex: 1, minWidth: 220 }}>
          <label htmlFor="snap-name">Snapshot name</label>
          <input id="snap-name" value={name} placeholder="e.g. before orders migration"
            onChange={(e) => setName(e.target.value)}
            onKeyDown={(e) => { if (e.key === 'Enter') void capture(); }} />
        </div>
        <button className="btn primary" disabled={busy || !session} onClick={() => void capture()}
          title={session ? `Capture ${session.profileName} schema now` : 'Connect first'}>
          <Icon name="save" size={15} /> Capture snapshot
        </button>
        <div className="field" style={{ minWidth: 180 }}>
          <label htmlFor="snap-filter">Timeline filter</label>
          <select id="snap-filter" value={filterProfile}
            onChange={(e) => setFilterProfile(Number(e.target.value))}>
            <option value={0}>All profiles</option>
            {profiles.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
          </select>
        </div>
        <button className="btn" disabled={busy} onClick={() => void importFromFile()}>
          <Icon name="upload" size={15} /> Import file
        </button>
        <button className="btn" aria-pressed={showImport} onClick={() => setShowImport((v) => !v)}>
          <Icon name="copy" size={15} /> Paste JSON
        </button>
      </div>
      {!session && (
        <p className="hint">Not connected — capture needs a live session (read-only profiles can capture). Existing snapshots below still diff and export offline.</p>
      )}
      {showImport && (
        <div className="card" style={{ marginBottom: 12 }}>
          <label htmlFor="snap-import-text">Paste exported snapshot JSON</label>
          <textarea id="snap-import-text" rows={6} style={{ width: '100%' }} value={importText}
            onChange={(e) => setImportText(e.target.value)}
            placeholder='{"format":"dbqb-schema-snapshot", …}' />
          <div className="toolbar" style={{ marginTop: 8 }}>
            <button className="btn primary" disabled={busy || !importText.trim()}
              onClick={() => void importFromText()}>Import snapshot</button>
            <span className="meta">
              Imports land {filterProfile ? 'on the filtered profile' : 'unlinked (pick a profile filter to link)'}; the hash is recomputed from the contents.
            </span>
          </div>
        </div>
      )}

      {visible.length === 0 && (
        <p className="hint">No snapshots yet. Connect and capture one — before a migration is a good time. History keeps the newest 100 per profile.</p>
      )}
      <div className="snap-timeline" role="list" aria-label="Snapshot history timeline">
        {visible.map((s) => (
          <div key={s.id} role="listitem"
            className={`snap-row${s.id === sourceId ? ' is-a' : ''}${s.id === targetId ? ' is-b' : ''}`}>
            <span className="snap-dot" aria-hidden="true"><Icon name="database" size={14} /></span>
            <div className="snap-main">
              {renamingId === s.id ? (
                <input autoFocus defaultValue={s.name} aria-label="Rename snapshot"
                  onBlur={(e) => {
                    setRenamingId(0);
                    const next = e.target.value.trim();
                    if (next && next !== s.name) {
                      void run(async () => { await api.RenameSchemaSnapshot(s.id, next); await refresh(); });
                    }
                  }}
                  onKeyDown={(e) => { if (e.key === 'Enter') (e.target as HTMLInputElement).blur(); }} />
              ) : (
                <b>{s.name}</b>
              )}
              <span className="meta">
                {fmtDate(s.createdAt)} · {s.profileName || 'unlinked'} ({s.driver}
                {s.database ? ` · ${s.database}` : ''}) · {s.tableCount} tables · {s.columnCount} columns ·
                hash <code title={s.hash}>{shortHash(s.hash)}</code>
                {unchangedIds.has(s.id) && <> · <span className="badge">no schema change</span></>}
                {s.importedFrom && <> · {s.importedFrom}</>}
              </span>
            </div>
            <div className="snap-actions">
              <button className={s.id === sourceId ? 'btn small primary' : 'btn small'}
                aria-pressed={s.id === sourceId} title="Use as A — desired schema"
                onClick={() => setSourceId(s.id === sourceId ? 0 : s.id)}>A</button>
              <button className={s.id === targetId ? 'btn small primary' : 'btn small'}
                aria-pressed={s.id === targetId} title="Use as B — target to change"
                onClick={() => setTargetId(s.id === targetId ? 0 : s.id)}>B</button>
              <button className="btn small" title="Export JSON" aria-label={`Export snapshot ${s.name}`}
                onClick={() => void exportOne(s)}><Icon name="download" size={14} /></button>
              <button className="btn small" title="Rename" aria-label={`Rename snapshot ${s.name}`}
                onClick={() => setRenamingId(s.id)}><Icon name="edit" size={14} /></button>
              <button className="btn small danger" title="Delete snapshot" aria-label={`Delete snapshot ${s.name}`}
                onClick={() => void run(async () => {
                  await api.DeleteSchemaSnapshot(s.id);
                  if (sourceId === s.id) setSourceId(0);
                  if (targetId === s.id) setTargetId(0);
                  await refresh();
                })}><Icon name="trash" size={14} /></button>
            </div>
          </div>
        ))}
      </div>

      <div className="toolbar" style={{ marginTop: 12, flexWrap: 'wrap' }}>
        <span className="meta" aria-live="polite">
          A (desired): <b>{byId(sourceId)?.name ?? '—'}</b> · B (target): <b>{byId(targetId)?.name ?? '—'}</b>
        </span>
        <span className="sp" />
        <button className="btn" disabled={busy || !sourceId || !targetId} onClick={() => void doDiff()}>
          <Icon name="compare" size={15} /> Diff snapshots
        </button>
        <label className="meta">Migration
          <select className="pagesize" value={format} onChange={(e) => setFormat(e.target.value)}
            aria-label="Migration format">
            <option value="sql">Plain SQL</option>
            <option value="laravel">Laravel</option>
            <option value="goose">Goose</option>
            <option value="golang-migrate">golang-migrate</option>
          </select>
        </label>
        <button className="btn" disabled={busy || !sourceId || !targetId} onClick={() => void doMigration()}>
          <Icon name="eye" size={15} /> Migration preview
        </button>
      </div>

      {diff && (
        <div aria-live="polite">
          <p className="meta" style={{ marginBottom: 8 }}>
            {diff.sourceTables} tables in A · {diff.targetTables} in B ·{' '}
            <span className="diff-added-text">{diff.tablesAdded.length} added</span> ·{' '}
            <span className="diff-removed-text">{diff.tablesRemoved.length} removed</span> ·{' '}
            <span className="diff-changed-text">{diff.tablesChanged.length} changed</span>
            {diff.tablesAdded.length === 0 && diff.tablesRemoved.length === 0 && diff.tablesChanged.length === 0 &&
              <> — <Icon name="check" size={13} className="ok" /> snapshots match</>}
          </p>
          {diff.tablesAdded.map((t) => (
            <div key={`a-${t}`} className="diff-table diff-added"><b>{t}</b>
              <span className="meta"> — in A, missing in B</span></div>
          ))}
          {diff.tablesRemoved.map((t) => (
            <div key={`r-${t}`} className="diff-table diff-removed"><b>{t}</b>
              <span className="meta"> — in B, not in A (drop is commented out)</span></div>
          ))}
          {diff.tablesChanged.map((t) => (
            <details key={t.name} className="diff-table diff-changed" open>
              <summary><b>{t.name}</b><span className="sr-only"> (changed)</span></summary>
              {(t.columnsAdded ?? []).map((c) => (
                <div key={`ca-${c.name}`} className="diff-item diff-added">+ column {c.name} {c.type}</div>
              ))}
              {(t.columnsRemoved ?? []).map((c) => (
                <div key={`cr-${c.name}`} className="diff-item diff-removed">− column {c.name} {c.type}</div>
              ))}
              {(t.columnsChanged ?? []).map((c) => (
                <div key={`cc-${c.name}`} className="diff-item diff-changed">
                  ~ column {c.name}: B {c.targetType} to A {c.sourceType}
                </div>
              ))}
              {(t.indexesAdded ?? []).map((i) => (
                <div key={`ia-${i.name}`} className="diff-item diff-added">+ index {i.name} ({i.columns.join(', ')})</div>
              ))}
              {(t.indexesRemoved ?? []).map((i) => (
                <div key={`ir-${i.name}`} className="diff-item diff-removed">− index {i.name} ({i.columns.join(', ')})</div>
              ))}
              {(t.foreignKeysAdded ?? []).map((fk, i) => (
                <div key={`fa-${i}`} className="diff-item diff-added">+ FK {fk.fromColumn} to {fk.toTable}.{fk.toColumn}</div>
              ))}
              {(t.foreignKeysRemoved ?? []).map((fk, i) => (
                <div key={`fr-${i}`} className="diff-item diff-removed">− FK {fk.fromColumn} to {fk.toTable}.{fk.toColumn}</div>
              ))}
            </details>
          ))}
          <h3 className="section-h">MIGRATION SQL PREVIEW (B to A) — NEVER AUTO-APPLIED</h3>
          <div className="toolbar" style={{ marginBottom: 6 }}>
            <button className="btn small" onClick={() => void copyText(diff.migrationSql)
              .then((ok) => onNotice(ok ? 'Migration SQL copied' : 'Copy failed'))}>
              <Icon name="copy" size={13} /> Copy SQL
            </button>
          </div>
          <pre className="stmt-sql block codegen" aria-label="Snapshot migration SQL preview">
            {diff.migrationSql || '-- No migration needed.'}
          </pre>
        </div>
      )}

      {migration && (
        <div aria-live="polite">
          <h3 className="section-h">MIGRATION FILES (PREVIEW ONLY)</h3>
          {migration.notes.map((n, i) => <p key={i} className="hint">{n}</p>)}
          {migration.files.map((f) => (
            <div key={f.filename} style={{ marginBottom: 10 }}>
              <div className="toolbar" style={{ marginBottom: 6 }}>
                <code>{f.filename}</code>
                <span className="sp" />
                <button className="btn small" onClick={() => void copyText(f.content)
                  .then((ok) => onNotice(ok ? `Copied ${f.filename}` : 'Copy failed'))}>
                  <Icon name="copy" size={13} /> Copy
                </button>
                <button className="btn small" onClick={() => void run(async () => {
                  const path = await api.SaveTextFile(f.filename, f.content);
                  if (path) onNotice(`Saved to ${path}`);
                })}>
                  <Icon name="download" size={13} /> Save file
                </button>
              </div>
              <pre className="stmt-sql block codegen" aria-label={`Migration file ${f.filename}`}>{f.content}</pre>
            </div>
          ))}
        </div>
      )}
    </section>
  );
}

// ------------------------------------------------- Query workspace

const BUILTIN_TEMPLATES: { name: string; sql: string; tags: string[] }[] = [
  {
    name: 'Rows since date',
    sql: 'SELECT *\nFROM :table_name\nWHERE created_at >= :since\nORDER BY created_at DESC\nLIMIT 100;',
    tags: ['template', 'recent'],
  },
  {
    name: 'Count by group',
    sql: 'SELECT :group_column, COUNT(*) AS rows_count\nFROM :table_name\nGROUP BY :group_column\nORDER BY rows_count DESC;',
    tags: ['template', 'aggregate'],
  },
  {
    name: 'Search text column',
    sql: "SELECT *\nFROM :table_name\nWHERE :text_column LIKE :term\nLIMIT 100;",
    tags: ['template', 'search'],
  },
];

export interface WorkspacePanelProps {
  profileId: number;
  currentSql: string;
  onInsert(sql: string): void;
  onRun(sql: string): void;
  /** Bound-parameter run (Studio Phase 3): values bind as driver
   *  arguments, never interpolated into the SQL text. */
  onRunParams?(sql: string, params: ParamValue[]): void;
  getSessionId(): Promise<string | null>;
  onError(msg: string): void;
  onNotice(msg: string): void;
}

export function WorkspacePanel(props: WorkspacePanelProps) {
  const [section, setSection] = useState<'presets' | 'plans' | 'timeline'>('presets');
  return (
    <div className="card workspace-panel" style={{ marginTop: 12 }}>
      <div className="toolbar" style={{ marginBottom: 8 }}>
        <span className="name"><Icon name="layers" size={15} /> Query workspace</span>
        <span className="sp" />
        {([
          ['presets', 'Presets', 'bookmark'],
          ['plans', 'Plan compare', 'compare'],
          ['timeline', 'Timeline', 'chart-bar'],
        ] as const).map(([id, label, icon]) => (
          <button key={id} className={section === id ? 'btn small primary' : 'btn small'}
            aria-pressed={section === id} onClick={() => setSection(id)}>
            <Icon name={icon} size={14} /> {label}
          </button>
        ))}
      </div>
      {section === 'presets' && <PresetsSection {...props} />}
      {section === 'plans' && <PlanCompareSection {...props} />}
      {section === 'timeline' && <TimelineSection {...props} />}
    </div>
  );
}

function PresetsSection(props: WorkspacePanelProps) {
  const [presets, setPresets] = useState<QueryPreset[]>([]);
  const [search, setSearch] = useState('');
  const [tagFilter, setTagFilter] = useState('');
  const [onlyBookmarked, setOnlyBookmarked] = useState(false);
  const [onlyTemplates, setOnlyTemplates] = useState(false);
  const [form, setForm] = useState<{ id: number; name: string; tags: string; bookmarked: boolean; template: boolean }>(
    { id: 0, name: '', tags: '', bookmarked: false, template: false });
  const [prompt, setPrompt] = useState<{ preset: QueryPreset; values: Record<string, string> } | null>(null);
  const [rendered, setRendered] = useState('');

  const refresh = useCallback(async () => {
    try {
      setPresets(await api.ListQueryPresets() ?? []);
    } catch (e) {
      props.onError(errorMessage(e));
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  useEffect(() => { void refresh(); }, [refresh]);

  const allTags = useMemo(
    () => [...new Set(presets.flatMap((p) => p.tags))].sort(), [presets]);
  const visible = presets.filter((p) =>
    (!onlyBookmarked || p.bookmarked)
    && (!onlyTemplates || p.template)
    && (!tagFilter || p.tags.includes(tagFilter))
    && (!search.trim()
      || p.name.toLowerCase().includes(search.toLowerCase())
      || p.sql.toLowerCase().includes(search.toLowerCase())));

  const saveCurrent = async () => {
    if (!props.currentSql.trim()) {
      props.onError('Nothing to save — the query tab is empty');
      return;
    }
    try {
      const saved = await api.SaveQueryPreset({
        id: form.id,
        name: form.name.trim() || 'Untitled preset',
        sql: props.currentSql,
        profileId: props.profileId,
        tags: form.tags.split(',').map((t) => t.trim()).filter(Boolean),
        parameters: [],
        bookmarked: form.bookmarked,
        template: form.template,
        createdAt: '', updatedAt: '',
      });
      setForm({ id: 0, name: '', tags: '', bookmarked: false, template: false });
      props.onNotice(`Preset saved: ${saved.name}${saved.parameters.length ? ` (${saved.parameters.length} parameter(s))` : ''}`);
      await refresh();
    } catch (e) {
      props.onError(errorMessage(e));
    }
  };

  const openPrompt = (preset: QueryPreset) => {
    if (preset.parameters.length === 0) {
      props.onRun(preset.sql);
      return;
    }
    const values: Record<string, string> = {};
    for (const p of preset.parameters) values[p.name] = p.defaultValue;
    setPrompt({ preset, values });
    setRendered('');
  };

  const renderPrompt = async (): Promise<string> => {
    if (!prompt) return '';
    const out = await api.RenderQueryPreset({
      sql: prompt.preset.sql, parameters: prompt.preset.parameters, values: prompt.values,
    });
    setRendered(out.sql);
    return out.sql;
  };

  return (
    <div>
      <p className="hint" style={{ marginTop: 0 }}>
        Bookmarks pin to the top, tags filter, templates are starting points.
        Use <code>:name</code> in SQL for prompted parameters — values bind as driver
        parameters (never interpolated into the SQL text).
      </p>
      <div className="preset-form">
        <input value={form.name} placeholder="Preset name for current tab…" aria-label="Preset name"
          onChange={(e) => setForm({ ...form, name: e.target.value })} />
        <input value={form.tags} placeholder="Tags, comma separated" aria-label="Preset tags"
          onChange={(e) => setForm({ ...form, tags: e.target.value })} />
        <label className="check-label">
          <input type="checkbox" checked={form.bookmarked}
            onChange={(e) => setForm({ ...form, bookmarked: e.target.checked })} /> Bookmark
        </label>
        <label className="check-label">
          <input type="checkbox" checked={form.template}
            onChange={(e) => setForm({ ...form, template: e.target.checked })} /> Template
        </label>
        <button className="btn" onClick={() => void saveCurrent()}>
          <Icon name="save" size={14} /> {form.id ? 'Update preset' : 'Save current tab'}
        </button>
        {form.id !== 0 && (
          <button className="btn small" onClick={() =>
            setForm({ id: 0, name: '', tags: '', bookmarked: false, template: false })}>Cancel edit</button>
        )}
      </div>

      <div className="toolbar" style={{ flexWrap: 'wrap', marginTop: 10 }}>
        <input className="search" placeholder="Search presets…" aria-label="Search presets"
          value={search} onChange={(e) => setSearch(e.target.value)} />
        <select className="pagesize" value={tagFilter} aria-label="Filter by tag"
          onChange={(e) => setTagFilter(e.target.value)}>
          <option value="">All tags</option>
          {allTags.map((t) => <option key={t} value={t}>#{t}</option>)}
        </select>
        <label className="check-label">
          <input type="checkbox" checked={onlyBookmarked}
            onChange={(e) => setOnlyBookmarked(e.target.checked)} /> Bookmarked
        </label>
        <label className="check-label">
          <input type="checkbox" checked={onlyTemplates}
            onChange={(e) => setOnlyTemplates(e.target.checked)} /> Templates
        </label>
      </div>

      {visible.length === 0 && <p className="hint">No presets match. Save the current tab above, or start from a built-in template below.</p>}
      {visible.map((p) => (
        <div key={p.id} className="preset-row" title={p.sql}>
          <button className="btn small" aria-pressed={p.bookmarked}
            title={p.bookmarked ? 'Remove bookmark' : 'Bookmark'}
            aria-label={`${p.bookmarked ? 'Remove bookmark from' : 'Bookmark'} preset ${p.name}`}
            onClick={() => void api.SaveQueryPreset({ ...p, bookmarked: !p.bookmarked })
              .then(refresh).catch((e) => props.onError(errorMessage(e)))}>
            <Icon name="bookmark" size={14} className={p.bookmarked ? 'ok' : ''} />
          </button>
          <div className="preset-main">
            <b>{p.name}</b>
            {p.template && <span className="badge">template</span>}
            {p.tags.map((t) => (
              <button key={t} className="tag-chip" onClick={() => setTagFilter(t)}>#{t}</button>
            ))}
            {p.parameters.length > 0 && (
              <span className="meta">params: {p.parameters.map((x) => `:${x.name}`).join(' ')}</span>
            )}
            <code>{p.sql.replace(/\s+/g, ' ').slice(0, 90)}</code>
          </div>
          <div className="snap-actions">
            <button className="btn small" onClick={() => props.onInsert(p.sql)}>Insert</button>
            <button className="btn small primary" onClick={() => openPrompt(p)}>
              <Icon name="play" size={12} /> {p.parameters.length ? 'Run…' : 'Run'}
            </button>
            <button className="btn small" title="Edit name/tags (SQL from current tab on save)"
              aria-label={`Edit preset ${p.name}`}
              onClick={() => {
                props.onInsert(p.sql);
                setForm({ id: p.id, name: p.name, tags: p.tags.join(', '), bookmarked: p.bookmarked, template: p.template });
              }}>
              <Icon name="edit" size={14} />
            </button>
            <button className="btn small danger" aria-label={`Delete preset ${p.name}`}
              onClick={() => void api.DeleteQueryPreset(p.id).then(refresh)
                .catch((e) => props.onError(errorMessage(e)))}>
              <Icon name="trash" size={14} />
            </button>
          </div>
        </div>
      ))}

      <h3 className="section-h">BUILT-IN TEMPLATES</h3>
      <div className="toolbar" style={{ flexWrap: 'wrap' }}>
        {BUILTIN_TEMPLATES.map((t) => (
          <span key={t.name} className="builtin-template">
            <b>{t.name}</b>
            <button className="btn small" onClick={() => props.onInsert(t.sql)}>Insert</button>
            <button className="btn small" onClick={() => void api.SaveQueryPreset({
              id: 0, name: t.name, sql: t.sql, profileId: props.profileId, tags: t.tags,
              parameters: [], bookmarked: false, template: true, createdAt: '', updatedAt: '',
            }).then(() => { props.onNotice(`Template saved: ${t.name}`); return refresh(); })
              .catch((e) => props.onError(errorMessage(e)))}>
              Save as template
            </button>
          </span>
        ))}
      </div>
      <p className="hint">Built-in templates use :table_name-style placeholders for identifiers too — replace those by hand after inserting; prompted values are for literals.</p>

      {prompt && (
        <div className="modal-backdrop" role="presentation"
          onClick={(e) => { if (e.target === e.currentTarget) setPrompt(null); }}>
          <div className="modal" role="dialog" aria-modal="true" style={{ padding: 16 }}
            aria-label={`Parameters for ${prompt.preset.name}`}>
            <h3>Run preset: {prompt.preset.name}</h3>
            {prompt.preset.parameters.map((param) => (
              <ParamField key={param.name} param={param}
                value={prompt.values[param.name] ?? ''}
                onChange={(v) => {
                  setPrompt({ ...prompt, values: { ...prompt.values, [param.name]: v } });
                  setRendered('');
                }} />
            ))}
            {rendered && (
              <>
                <h3 className="section-h">RENDERED SQL (REVIEW BEFORE RUNNING)</h3>
                <pre className="stmt-sql block codegen">{rendered}</pre>
              </>
            )}
            <div className="toolbar" style={{ marginTop: 10, flexWrap: 'wrap' }}>
              <button className="btn" onClick={() => void renderPrompt()
                .catch((e) => props.onError(errorMessage(e)))}>
                <Icon name="eye" size={14} /> Preview rendered SQL
              </button>
              <button className="btn" onClick={() => void renderPrompt()
                .then((sql) => { if (sql) { props.onInsert(sql); setPrompt(null); } })
                .catch((e) => props.onError(errorMessage(e)))}>
                Insert rendered
              </button>
              <span className="sp" />
              <button className="btn" onClick={() => setPrompt(null)}>Cancel</button>
              <button className="btn primary" onClick={() => {
                if (props.onRunParams) {
                  const params: ParamValue[] = prompt.preset.parameters.map((param) => ({
                    name: param.name, position: 0, type: param.type || 'text',
                    value: prompt.values[param.name] ?? param.defaultValue ?? '',
                    isNull: false,
                  }));
                  const sql = prompt.preset.sql;
                  setPrompt(null);
                  props.onRunParams(sql, params);
                  return;
                }
                void renderPrompt()
                  .then((sql) => { if (sql) { setPrompt(null); props.onRun(sql); } })
                  .catch((e) => props.onError(errorMessage(e)));
              }}>
                <Icon name="play" size={13} /> Run (bound parameters)
              </button>
            </div>
            <p className="hint">Run binds values as driver parameters — they never enter the SQL text, history or audit log. Preview/Insert rendered shows an escaped-literal rendering for review only. Classifier and read-only checks still apply.</p>
          </div>
        </div>
      )}
    </div>
  );
}

function ParamField({
  param, value, onChange,
}: {
  param: QueryParameter;
  value: string;
  onChange(v: string): void;
}) {
  const id = `param-${param.name}`;
  return (
    <div className="field" style={{ marginBottom: 8 }}>
      <label htmlFor={id}>:{param.name} <span className="meta">({param.type})</span></label>
      {param.type === 'bool' ? (
        <select id={id} value={value} onChange={(e) => onChange(e.target.value)}>
          <option value="">(choose)</option>
          <option value="true">true</option>
          <option value="false">false</option>
        </select>
      ) : (
        <input id={id} value={value}
          type={param.type === 'number' ? 'number' : param.type === 'date' ? 'date' : 'text'}
          placeholder={param.defaultValue ? `default: ${param.defaultValue}` : `value for :${param.name}`}
          onChange={(e) => onChange(e.target.value)} />
      )}
    </div>
  );
}

function PlanLines({ title, lines, sql }: { title: string; lines: PlanLine[]; sql: string }) {
  return (
    <div className="plan-col">
      <h3 className="section-h">{title}</h3>
      <code className="stmt-sql stmt-preview">{sql.replace(/\s+/g, ' ').trim().slice(0, 120)}</code>
      {lines.length === 0 && <p className="hint">No plan nodes returned.</p>}
      {lines.map((line, i) => (
        <div key={i} className={`plan-line plan-${line.status}`}
          style={{ paddingLeft: 8 + line.depth * 16 }}
          title={line.detail || line.label}>
          <span>{line.warning && <Icon name="warn" size={12} className="warn" />} {line.label}</span>
          <span className="meta">
            {line.cost > 0 && <>cost {line.cost.toFixed(2)} · </>}
            {line.rows > 0 && <>rows {Math.round(line.rows)} · </>}
            {line.status !== 'same' && <b>{line.status}</b>}
          </span>
          {line.detail && <div className="meta plan-detail">{line.detail}</div>}
        </div>
      ))}
    </div>
  );
}

function PlanCompareSection(props: WorkspacePanelProps) {
  const [sqlA, setSqlA] = useState('');
  const [sqlB, setSqlB] = useState('');
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<PlanComparison | null>(null);

  const compare = async () => {
    const a = sqlA.trim() || props.currentSql.trim();
    const b = sqlB.trim();
    if (!a || !b) {
      props.onError('Plan compare needs two statements: A (defaults to the current tab) and B.');
      return;
    }
    setBusy(true);
    try {
      const sessionId = await props.getSessionId();
      if (!sessionId) return;
      setResult(await api.CompareQueryPlans(sessionId, a, b));
    } catch (e) {
      props.onError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div>
      <p className="hint" style={{ marginTop: 0 }}>
        Two plain EXPLAINs side by side (never ANALYZE — nothing executes).
        Lines only in A, only in B, or changed in cost/rows are highlighted.
      </p>
      <div className="plan-inputs">
        <div className="field">
          <label htmlFor="plan-a">Statement A (empty = current tab)</label>
          <textarea id="plan-a" rows={4} value={sqlA} onChange={(e) => setSqlA(e.target.value)}
            placeholder={props.currentSql.slice(0, 140) || 'SELECT …'} />
        </div>
        <div className="field">
          <label htmlFor="plan-b">Statement B</label>
          <textarea id="plan-b" rows={4} value={sqlB} onChange={(e) => setSqlB(e.target.value)}
            placeholder="SELECT … (variant to compare)" />
        </div>
      </div>
      <div className="toolbar" style={{ marginTop: 8 }}>
        <button className="btn small" onClick={() => setSqlB(props.currentSql)}>
          Copy current tab to B
        </button>
        <span className="sp" />
        <button className="btn primary" disabled={busy} onClick={() => void compare()}>
          <Icon name="compare" size={14} /> {busy ? 'Explaining…' : 'Compare plans'}
        </button>
      </div>
      {result && (
        <div aria-live="polite">
          <p className="meta" style={{ marginTop: 10 }}>
            <b>{result.summary}</b>
            {(result.a.warnings.length > 0 || result.b.warnings.length > 0) && (
              <> Warnings: {[...result.a.warnings, ...result.b.warnings].join('; ')}</>
            )}
          </p>
          <div className="plan-grid">
            <PlanLines title="PLAN A" lines={result.linesA ?? []} sql={result.a.sql} />
            <PlanLines title="PLAN B" lines={result.linesB ?? []} sql={result.b.sql} />
          </div>
          <details style={{ marginTop: 8 }}>
            <summary>Raw plans</summary>
            <div className="plan-grid">
              <pre className="stmt-sql block codegen" aria-label="Raw plan A">{result.a.raw}</pre>
              <pre className="stmt-sql block codegen" aria-label="Raw plan B">{result.b.raw}</pre>
            </div>
          </details>
        </div>
      )}
    </div>
  );
}

function TimelineSection(props: WorkspacePanelProps) {
  const [timeline, setTimeline] = useState<ExecutionTimeline | null>(null);
  const [allProfiles, setAllProfiles] = useState(false);

  const refresh = useCallback(async () => {
    try {
      setTimeline(await api.ExecutionTimeline(allProfiles ? 0 : props.profileId, 100));
    } catch (e) {
      props.onError(errorMessage(e));
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [allProfiles, props.profileId]);
  useEffect(() => { void refresh(); }, [refresh]);

  const entries = timeline?.entries ?? [];
  const max = Math.max(1, timeline?.maxMs ?? 1);
  const width = 640;
  const height = 120;
  const barW = entries.length ? Math.max(2, width / entries.length - 1) : 4;

  return (
    <div>
      <div className="toolbar" style={{ flexWrap: 'wrap' }}>
        <span className="meta">
          {timeline
            ? `${timeline.totalRuns} runs · ${timeline.errors} errors · avg ${timeline.avgMs} ms · p95 ${timeline.p95Ms} ms · max ${timeline.maxMs} ms (local history)`
            : 'Loading timeline…'}
        </span>
        <span className="sp" />
        <label className="check-label">
          <input type="checkbox" checked={allProfiles}
            onChange={(e) => setAllProfiles(e.target.checked)} /> All profiles
        </label>
        <button className="btn small" onClick={() => void refresh()}>
          <Icon name="refresh" size={13} /> Refresh
        </button>
      </div>
      {entries.length === 0 && (
        <p className="hint">No executions recorded yet for this profile — run a query and it appears here.</p>
      )}
      {entries.length > 0 && (
        <>
          <svg className="timeline-chart" viewBox={`0 0 ${width} ${height}`} role="img"
            aria-label={`Execution duration chart, ${entries.length} runs, max ${timeline?.maxMs} milliseconds`}>
            {entries.map((e, i) => {
              const h = Math.max(2, (e.durationMs / max) * (height - 18));
              const x = entries.length === 1 ? width / 2 - barW / 2 : (i / (entries.length - 1)) * (width - barW);
              return (
                <rect key={e.id} x={x} y={height - h} width={barW} height={h} rx={1}
                  className={e.success ? 'timeline-bar' : 'timeline-bar error'}>
                  <title>{`${fmtDate(e.createdAt)} · ${e.durationMs} ms · ${e.sql.slice(0, 80)}`}</title>
                </rect>
              );
            })}
            <line x1={0} y1={height - 1} x2={width} y2={height - 1} className="timeline-axis" />
          </svg>
          <div className="timeline-list">
            {[...entries].reverse().slice(0, 12).map((e) => (
              <button type="button" key={e.id} className="history-row" title="Insert into editor"
                onClick={() => props.onInsert(e.sql)}>
                <span aria-hidden="true">
                  {e.success
                    ? <Icon name="check" size={13} className="ok" />
                    : <Icon name="x" size={13} className="danger" />}
                </span>
                <code>{e.sql.replace(/\s+/g, ' ').slice(0, 72)}</code>
                <span className="meta">{e.kind} · {e.durationMs} ms · {fmtDate(e.createdAt)}</span>
              </button>
            ))}
          </div>
        </>
      )}
    </div>
  );
}
