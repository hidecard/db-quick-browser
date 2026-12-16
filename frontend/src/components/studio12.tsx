// Studio Phase 12: Projects (docs/STUDIO_SPEC.md §4.14) — a
// git-friendly folder workspace: project.json (connection references
// only, secrets rejected by the backend), database/{schema,
// migrations,seeds}, queries/, diagrams/, pipelines/, tests/.
// Environment profiles dev/staging/prod map to saved profiles by
// name; git status is read-only reporting (the app never commits
// without user action); recent projects; artifact export of schema
// snapshots, migrations, saved queries and ERD diagrams.
import { useCallback, useEffect, useState } from 'react';
import { Icon } from './Icon';
import {
  api, errorMessage,
  type Profile, type ProjectExportResult, type ProjectInfo,
  type RecentProject, type SessionInfo,
} from '../lib/api';

const KIND_LABEL: Record<string, string> = {
  config: 'Config', snapshot: 'Schema snapshot', migration: 'Migration',
  seed: 'Seed', query: 'Query', diagram: 'Diagram', pipeline: 'Pipeline',
  test: 'Test', other: 'File',
};

export function ProjectsView({ profiles, session, onError, onNotice, initialPath }: {
  profiles: Profile[];
  session: SessionInfo | null;
  onError: (msg: string) => void;
  onNotice: (msg: string) => void;
  initialPath?: string;
}) {
  const [recents, setRecents] = useState<RecentProject[]>([]);
  const [project, setProject] = useState<ProjectInfo | null>(null);
  const [busy, setBusy] = useState(false);
  const [dir, setDir] = useState(initialPath ?? '');
  const [name, setName] = useState('');
  const [exportResult, setExportResult] = useState<ProjectExportResult | null>(null);
  // Editable config copy
  const [cfgName, setCfgName] = useState('');
  const [cfgDesc, setCfgDesc] = useState('');
  const [envMap, setEnvMap] = useState<Record<string, string>>({});

  const refreshRecents = useCallback(async () => {
    try { setRecents(await api.ListRecentProjects()); }
    catch (err) { onError(errorMessage(err)); }
  }, [onError]);

  const adopt = useCallback((info: ProjectInfo) => {
    setProject(info);
    setDir(info.path);
    setCfgName(info.config.name);
    setCfgDesc(info.config.description ?? '');
    const map: Record<string, string> = {};
    for (const env of info.config.environments) {
      map[env.name] = env.connection.profileName;
    }
    setEnvMap(map);
  }, []);

  useEffect(() => { void refreshRecents(); }, [refreshRecents]);
  useEffect(() => {
    if (initialPath) {
      api.OpenProject(initialPath).then(adopt).catch((err) => onError(errorMessage(err)));
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [initialPath]);

  const run = async (fn: () => Promise<void>) => {
    setBusy(true);
    try { await fn(); } catch (err) { onError(errorMessage(err)); }
    finally { setBusy(false); }
  };

  const create = () => run(async () => {
    const info = await api.CreateProject(dir, name, session?.id ?? '');
    adopt(info);
    onNotice(`Project created at ${info.path} — layout + project.json (connection references only, no secrets)`);
    await refreshRecents();
  });

  const open = (path: string) => run(async () => {
    const info = await api.OpenProject(path);
    adopt(info);
    onNotice(`Opened project ${info.config.name}`);
    await refreshRecents();
  });

  const saveConfig = () => run(async () => {
    if (!project) return;
    const environments = project.config.environments.map((env) => {
      const profileName = envMap[env.name] ?? '';
      const prof = profiles.find((p) => p.name === profileName);
      return {
        name: env.name,
        connection: {
          profileName,
          profileId: prof?.id,
          driver: prof?.driver ?? env.connection.driver,
        },
      };
    });
    const info = await api.SaveProjectConfig(project.path, {
      ...project.config, name: cfgName, description: cfgDesc, environments,
    });
    adopt(info);
    onNotice('project.json saved — connection references only, no secrets');
    await refreshRecents();
  });

  const exportArtifacts = () => run(async () => {
    if (!project) return;
    const result = await api.ExportProjectArtifacts(project.path, session?.id ?? '');
    setExportResult(result);
    onNotice(`Exported ${result.files.length} artifact file(s) into the project`);
    adopt(await api.OpenProject(project.path));
  });

  const refreshGit = () => run(async () => {
    if (!project) return;
    const git = await api.ProjectGitStatus(project.path);
    setProject({ ...project, git });
  });

  return (
    <section className="tools-view" aria-label="Projects">
      <div className="home-head">
        <div>
          <h2>Projects</h2>
          <p className="hint">
            A project is a git-friendly folder: <code>project.json</code> with
            environment profiles (dev/staging/prod) mapped to connections
            <strong> by reference only — passwords stay in the OS keyring and
            secret-shaped fields are rejected</strong>, plus
            {' '}<code>database/schema|migrations|seeds</code>, <code>queries/</code>,
            {' '}<code>diagrams/</code>, <code>pipelines/</code> and <code>tests/</code>.
            Git status is read-only reporting; the app never commits without
            your action.
          </p>
        </div>
      </div>

      <div className="card">
        <h3><Icon name="folder" size={16} /> Create or open a project</h3>
        <div className="form-grid" style={{ display: 'flex', gap: 12, flexWrap: 'wrap' }}>
          <div className="field" style={{ flex: '2 1 260px' }}>
            <label htmlFor="proj-dir">Project folder</label>
            <div style={{ display: 'flex', gap: 8 }}>
              <input id="proj-dir" value={dir} placeholder="~/projects/my-db"
                onChange={(e) => setDir(e.target.value)} />
              <button type="button" className="btn" onClick={() => void run(async () => {
                const picked = await api.PickProjectFolder();
                if (picked) setDir(picked);
              })}>Browse…</button>
            </div>
          </div>
          <div className="field" style={{ flex: '1 1 180px' }}>
            <label htmlFor="proj-name">Project name (create)</label>
            <input id="proj-name" value={name} placeholder="My DB"
              onChange={(e) => setName(e.target.value)} />
          </div>
        </div>
        <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
          <button className="btn primary" disabled={busy || !dir} onClick={create}>
            <Icon name="plus" size={15} /> Create project
          </button>
          <button className="btn" disabled={busy || !dir} onClick={() => open(dir)}>
            <Icon name="folder" size={15} /> Open project
          </button>
        </div>
        {session && (
          <p className="hint">Creating maps the connected profile
            ({session.profileName}) to the <strong>dev</strong> environment by name.</p>
        )}
      </div>

      <h3 className="tools-group">Recent projects</h3>
      {recents.length === 0 ? (
        <p className="hint">No recent projects yet.</p>
      ) : (
        <div className="conn-cards">
          {recents.map((r) => (
            <article key={r.path} className="conn-card">
              <div className="conn-card-top">
                <Icon name="folder" size={18} />
                <div className="conn-card-name">
                  <h3>{r.name}</h3>
                  <span className="hint">{r.path}</span>
                </div>
                <span className={r.exists ? 'pill local' : 'pill prod'}>
                  {r.exists ? 'EXISTS' : 'MISSING'}
                </span>
              </div>
              <p className="hint">Last opened {new Date(r.lastOpenedAt).toLocaleString()}</p>
              <div className="conn-card-actions">
                <button className="btn" disabled={busy || !r.exists}
                  onClick={() => open(r.path)}>Open</button>
                <button className="btn" disabled={busy} onClick={() => void run(async () => {
                  await api.ForgetRecentProject(r.path);
                  await refreshRecents();
                })}>Forget</button>
              </div>
            </article>
          ))}
        </div>
      )}

      {project && (
        <>
          <div className="card" aria-label="Project configuration">
            <h3><Icon name="gear" size={16} /> {project.config.name}</h3>
            <p className="hint">{project.path} · created {new Date(project.config.createdAt).toLocaleString()}
              {' '}· updated {new Date(project.config.updatedAt).toLocaleString()}</p>
            <div className="form-grid" style={{ display: 'flex', gap: 12, flexWrap: 'wrap' }}>
              <div className="field" style={{ flex: '1 1 200px' }}>
                <label htmlFor="cfg-name">Name</label>
                <input id="cfg-name" value={cfgName} onChange={(e) => setCfgName(e.target.value)} />
              </div>
              <div className="field" style={{ flex: '2 1 260px' }}>
                <label htmlFor="cfg-desc">Description</label>
                <input id="cfg-desc" value={cfgDesc} onChange={(e) => setCfgDesc(e.target.value)} />
              </div>
            </div>
            <h4 className="tools-group">Environment profiles → connection references</h4>
            <div className="form-grid" style={{ display: 'flex', gap: 12, flexWrap: 'wrap' }}>
              {project.config.environments.map((env) => (
                <div className="field" key={env.name} style={{ flex: '1 1 200px' }}>
                  <label htmlFor={`env-${env.name}`}>
                    {env.name}{env.name === 'prod' ? ' (production)' : ''}
                  </label>
                  <select id={`env-${env.name}`} value={envMap[env.name] ?? ''}
                    onChange={(e) => setEnvMap({ ...envMap, [env.name]: e.target.value })}>
                    <option value="">Not mapped</option>
                    {profiles.map((p) => (
                      <option key={p.id} value={p.name}>{p.name} ({p.driver})</option>
                    ))}
                    {envMap[env.name] && !profiles.some((p) => p.name === envMap[env.name]) && (
                      <option value={envMap[env.name]}>{envMap[env.name]} (not saved here)</option>
                    )}
                  </select>
                </div>
              ))}
            </div>
            <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
              <button className="btn primary" disabled={busy} onClick={saveConfig}>
                <Icon name="save" size={15} /> Save project.json
              </button>
              <button className="btn" disabled={busy} onClick={exportArtifacts}>
                <Icon name="upload" size={15} /> Export artifacts into project
              </button>
            </div>
            <p className="hint">
              Export writes the connected schema snapshot, saved migrations
              (up/down + checksum), saved queries and ERD diagrams into the
              layout. Metadata and SQL only — no row data, no secrets.
              {!session ? ' Connect first for the schema snapshot + diagrams.' : ''}
            </p>
            {exportResult && (
              <div role="status">
                <p className="hint"><strong>Exported:</strong> {exportResult.snapshots} snapshot(s),
                  {' '}{exportResult.migrations} migration(s), {exportResult.queries} quer(ies),
                  {' '}{exportResult.diagrams} diagram(s). {exportResult.note}</p>
                <ul className="bottom-list">
                  {exportResult.files.map((f) => <li key={f}><code>{f}</code></li>)}
                </ul>
              </div>
            )}
          </div>

          <div className="card" aria-label="Project git status">
            <h3><Icon name="git" size={16} /> Git status</h3>
            {project.git.isRepo ? (
              <>
                <p className="hint">
                  Branch <strong>{project.git.branch}</strong>
                  {project.git.ahead >= 0
                    ? ` · ahead ${project.git.ahead} · behind ${project.git.behind}`
                    : ' · no upstream (ahead/behind unknown)'}
                  {project.git.lastCommit ? ` · last commit ${project.git.lastCommit}` : ''}
                </p>
                <p className="hint">{project.git.note}</p>
                {project.git.dirtyFiles.length > 0 && (
                  <ul className="bottom-list">
                    {project.git.dirtyFiles.map((f) => <li key={f}><code>{f}</code></li>)}
                  </ul>
                )}
              </>
            ) : (
              <p className="hint">{project.git.note}</p>
            )}
            <button className="btn" disabled={busy} onClick={refreshGit}>
              <Icon name="refresh" size={14} /> Refresh git status
            </button>
          </div>

          <h3 className="tools-group">Project files</h3>
          {project.files.length === 0 ? (
            <p className="hint">No files yet.</p>
          ) : (
            <ul className="bottom-list">
              {project.files.map((f) => (
                <li key={f.path}>
                  <code>{f.path}</code>{' '}
                  <span className="hint">{KIND_LABEL[f.kind] ?? f.kind} · {f.bytes.toLocaleString()} B</span>
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </section>
  );
}
