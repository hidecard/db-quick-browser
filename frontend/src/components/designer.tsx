// Studio Phase 4 — Schema Designer.
//
// Canvas: @xyflow/react (React Flow), lazy-loaded with this module so
// the main bundle does not grow; spike evidence in docs/STUDIO_SPEC.md
// §7.2 (60 tables, 60 fps pan/drag in headless Chromium, lazy chunk
// ~184 kB / ~59 kB gzip). Editing is draft-only: every drag/edit
// mutates the Diagram model, the backend diffs it against the live
// schema (PreviewDiagramDraft), and ApplyDiagramDraft re-plans,
// validates, confirms destructive changes, executes in a transaction
// where the dialect supports it, and audits. Read-only connections can
// design and preview but never apply.
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  ReactFlow, ReactFlowProvider, Background, Controls, MiniMap, Handle, Position,
  MarkerType, useNodesState, useReactFlow,
  type Node, type Edge, type Connection, type NodeProps,
} from '@xyflow/react';
import '@xyflow/react/dist/style.css';
import {
  api, errorMessage, DESIGNER_TYPES, emptyDesignerColumn,
  type Diagram, type DiagramTable, type DiagramColumn, type DraftPreview,
  type SavedDiagram, type SchemaSnapshotMeta, type SessionInfo,
} from '../lib/api';
import { Icon } from './Icon';
import { ModalShell } from './modals';

const NODE_W = 248;
const MAX_COLS_SHOWN = 12;
const DIALECTS = ['sqlite', 'postgres', 'mysql', 'sqlserver', 'oracle'];
let uidSeq = 0;
const uid = (prefix: string) => `${prefix}:${Date.now().toString(36)}-${(uidSeq += 1)}`;

type TableNodeData = {
  table: DiagramTable;
  issueCount: number;
  dim: boolean;
  changed: boolean;
};
type TableNode = Node<TableNodeData, 'table'>;

function columnBadges(table: DiagramTable, col: DiagramColumn): string[] {
  const badges: string[] = [];
  if (col.primaryKey) badges.push('PK');
  if (col.refTable) badges.push('FK');
  if (col.unique && !col.primaryKey) badges.push('UQ');
  if (table.indexes.some((ix) => ix.columns.includes(col.name))) badges.push('IX');
  return badges;
}

function TableNodeView({ data, selected }: NodeProps<TableNode>) {
  const { table, issueCount, dim, changed } = data;
  const shown = table.columns.slice(0, MAX_COLS_SHOWN);
  return (
    <div
      className={`designer-node${selected ? ' selected' : ''}${dim ? ' dim' : ''}${table.deleted ? ' deleted' : ''}`}
      style={{ width: NODE_W }}
    >
      <div className="designer-node-head">
        <Icon name={table.type === 'view' ? 'eye' : 'table'} size={14} />
        <span className="designer-node-name" title={table.name}>{table.name}</span>
        {table.type === 'view' && <span className="designer-badge">VIEW</span>}
        {table.originalName === '' && <span className="designer-badge new">NEW</span>}
        {table.originalName !== '' && table.originalName !== table.name && (
          <span className="designer-badge">RENAMED</span>
        )}
        {changed && table.originalName !== '' && table.originalName === table.name && (
          <span className="designer-badge draft">DRAFT</span>
        )}
        {issueCount > 0 && (
          <span className="designer-badge issue" title={`${issueCount} validation issue(s)`}>
            <Icon name="warn" size={11} /> {issueCount}
          </span>
        )}
      </div>
      <div className="designer-node-cols">
        {shown.map((col) => (
          <div key={col.id} className="designer-node-col">
            <Handle type="target" position={Position.Left} id={col.name} className="designer-handle" />
            <span className="designer-col-badges">
              {columnBadges(table, col).map((b) => (
                <span key={b} className={`designer-col-badge b-${b.toLowerCase()}`}>{b}</span>
              ))}
            </span>
            <span className="designer-col-name" title={col.name}>{col.name}</span>
            <span className="designer-col-type">
              {col.type}{col.length ? `(${col.length})` : ''}{!col.nullable || col.primaryKey ? ' · NN' : ''}
            </span>
            <Handle type="source" position={Position.Right} id={col.name} className="designer-handle" />
          </div>
        ))}
        {table.columns.length > MAX_COLS_SHOWN && (
          <div className="designer-node-more">+{table.columns.length - MAX_COLS_SHOWN} more columns</div>
        )}
        {table.columns.length === 0 && <div className="designer-node-more">No columns</div>}
      </div>
    </div>
  );
}

const nodeTypes = { table: TableNodeView };

function nodeHeight(table: DiagramTable): number {
  return 36 + Math.min(table.columns.length, MAX_COLS_SHOWN) * 21 + (table.columns.length > MAX_COLS_SHOWN ? 20 : 8);
}

/** Layered auto-layout: referenced tables left, dependents right. */
function autoLayout(diagram: Diagram): Diagram {
  const tables = diagram.tables.filter((t) => !t.deleted);
  const names = new Set(tables.map((t) => t.name.toLowerCase()));
  const depth = new Map(tables.map((t) => [t.id, 0]));
  const byName = new Map(tables.map((t) => [t.name.toLowerCase(), t]));
  for (let pass = 0; pass < tables.length; pass += 1) {
    let changed = false;
    for (const t of tables) {
      for (const c of t.columns) {
        if (!c.refTable || !names.has(c.refTable.toLowerCase())) continue;
        const target = byName.get(c.refTable.toLowerCase());
        if (!target || target.id === t.id) continue;
        const want = (depth.get(target.id) ?? 0) + 1;
        if (want > (depth.get(t.id) ?? 0) && want <= tables.length) {
          depth.set(t.id, want);
          changed = true;
        }
      }
    }
    if (!changed) break;
  }
  const layerY = new Map<number, number>();
  const pos = new Map<string, { x: number; y: number }>();
  const sorted = [...tables].sort((a, b) =>
    (depth.get(a.id) ?? 0) - (depth.get(b.id) ?? 0) || a.name.localeCompare(b.name));
  for (const t of sorted) {
    const d = depth.get(t.id) ?? 0;
    const y = layerY.get(d) ?? 0;
    pos.set(t.id, { x: 24 + d * (NODE_W + 72), y: 24 + y });
    layerY.set(d, y + nodeHeight(t) + 36);
  }
  return {
    ...diagram,
    tables: diagram.tables.map((t) => (pos.has(t.id) ? { ...t, ...pos.get(t.id) } : t)),
  };
}

function esc(s: string): string {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
}

/** Draft-aware SVG export built from the diagram model (not the live DB). */
function diagramSVG(diagram: Diagram): { svg: string; width: number; height: number } {
  const style = getComputedStyle(document.documentElement);
  const v = (name: string, fallback: string) => style.getPropertyValue(name).trim() || fallback;
  const bg = v('--surface', '#ffffff');
  const box = v('--surface-2', '#f4f4f5');
  const border = v('--border', '#cccccc');
  const text = v('--text', '#111111');
  const muted = v('--muted', '#666666');
  const head = v('--accent-soft-bg', '#e0e7ff');
  const fk = v('--fk', '#7c3aed');
  const tables = diagram.tables.filter((t) => !t.deleted);
  const byName = new Map(tables.map((t) => [t.name.toLowerCase(), t]));
  const width = Math.max(320, ...tables.map((t) => t.x + NODE_W + 24));
  const height = Math.max(240, ...tables.map((t) => t.y + nodeHeight(t) + 24));
  const parts: string[] = [
    `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="0 0 ${width} ${height}" font-family="ui-monospace, Consolas, monospace">`,
    `<rect width="100%" height="100%" fill="${esc(bg)}"/>`,
    `<defs><marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0,0 L10,5 L0,10 z" fill="${esc(fk)}"/></marker></defs>`,
  ];
  for (const t of tables) {
    for (const c of t.columns) {
      if (!c.refTable) continue;
      const target = byName.get(c.refTable.toLowerCase());
      if (!target) continue;
      const x1 = t.x; const y1 = t.y + nodeHeight(t) / 2;
      const x2 = target.x + NODE_W; const y2 = target.y + nodeHeight(target) / 2;
      const bend = Math.max(40, Math.abs(x1 - x2) / 2);
      const card = c.unique || c.primaryKey ? '1-1' : '1-N';
      parts.push(`<path d="M${x1},${y1} C${x1 - bend},${y1} ${x2 + bend},${y2} ${x2},${y2}" fill="none" stroke="${esc(fk)}" stroke-width="1.6" marker-end="url(#arrow)"/>`);
      parts.push(`<text x="${(x1 + x2) / 2}" y="${(y1 + y2) / 2 - 4}" text-anchor="middle" font-size="10.5" fill="${esc(muted)}">${esc(c.name)} ${card}</text>`);
    }
  }
  for (const t of tables) {
    const h = nodeHeight(t);
    parts.push(`<g transform="translate(${t.x},${t.y})">`);
    parts.push(`<rect width="${NODE_W}" height="${h}" rx="8" fill="${esc(box)}" stroke="${esc(border)}"/>`);
    parts.push(`<rect width="${NODE_W}" height="32" rx="8" fill="${esc(head)}"/>`);
    parts.push(`<text x="10" y="21" font-size="13.5" font-weight="700" fill="${esc(text)}">${esc(t.name)}${t.type === 'view' ? ' (view)' : ''}</text>`);
    t.columns.slice(0, MAX_COLS_SHOWN).forEach((c, i) => {
      const badges = columnBadges(t, c).join(' ');
      parts.push(`<text x="10" y="${32 + 15 + i * 21}" font-size="11.5" fill="${esc(text)}">${esc(badges ? badges + ' ' : '')}${esc(c.name)} <tspan fill="${esc(muted)}">${esc(c.type)}${!c.nullable || c.primaryKey ? ' · NN' : ''}</tspan></text>`);
    });
    if (t.columns.length > MAX_COLS_SHOWN) {
      parts.push(`<text x="10" y="${32 + 15 + MAX_COLS_SHOWN * 21}" font-size="11" fill="${esc(muted)}">+${t.columns.length - MAX_COLS_SHOWN} more columns</text>`);
    }
    parts.push('</g>');
  }
  parts.push('</svg>');
  return { svg: parts.join('\n'), width, height };
}

export function DesignerView(props: {
  session: SessionInfo | null;
  onOpenTable: (table: string) => void;
  onError: (msg: string) => void;
  onNotice: (msg: string) => void;
  onSchemaChanged: () => void;
}) {
  return (
    <ReactFlowProvider>
      <DesignerInner {...props} />
    </ReactFlowProvider>
  );
}

function DesignerInner({ session, onOpenTable, onError, onNotice, onSchemaChanged }: {
  session: SessionInfo | null;
  onOpenTable: (table: string) => void;
  onError: (msg: string) => void;
  onNotice: (msg: string) => void;
  onSchemaChanged: () => void;
}) {
  const flow = useReactFlow<TableNode, Edge>();
  const [diagram, setDiagram] = useState<Diagram | null>(null);
  const [baseline, setBaseline] = useState('');
  const [past, setPast] = useState<Diagram[]>([]);
  const [future, setFuture] = useState<Diagram[]>([]);
  const [preview, setPreview] = useState<DraftPreview | null>(null);
  const [previewBusy, setPreviewBusy] = useState(false);
  const [loading, setLoading] = useState(false);
  const [query, setQuery] = useState('');
  const [snap, setSnap] = useState(true);
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [selectedEdge, setSelectedEdge] = useState('');
  const [showPreview, setShowPreview] = useState(false);
  const [showRelationship, setShowRelationship] = useState(false);
  const [showSnapshots, setShowSnapshots] = useState(false);
  const [showChanges, setShowChanges] = useState(true);
  const [savedList, setSavedList] = useState<SavedDiagram[]>([]);
  const [savedPick, setSavedPick] = useState('');
  const [sqlDialect, setSqlDialect] = useState('sqlite');
  const [sqlText, setSqlText] = useState('');
  const [confirmText, setConfirmText] = useState('');
  const [snapshotBefore, setSnapshotBefore] = useState(true);
  const [applying, setApplying] = useState(false);
  const [dark, setDark] = useState(true);
  const previewSeq = useRef(0);
  const diagramRef = useRef<Diagram | null>(null);
  diagramRef.current = diagram;

  const driver = session?.driver ?? diagram?.driver ?? 'sqlite';
  const types = DESIGNER_TYPES[driver] ?? DESIGNER_TYPES.sqlite;

  useEffect(() => {
    const read = () => {
      const theme = document.documentElement.dataset.theme ?? '';
      setDark(theme !== 'light' && theme !== 'solarized-light');
    };
    read();
    const observer = new MutationObserver(read);
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
    return () => observer.disconnect();
  }, []);

  const refreshSaved = useCallback((profileId: number) => {
    void api.ListDiagrams(profileId).then(setSavedList).catch(() => setSavedList([]));
  }, []);

  const loadFromDB = useCallback((keepPositions?: Diagram) => {
    if (!session) return;
    setLoading(true);
    void api.LoadDiagram(session.id)
      .then((loaded) => {
        let next = loaded;
        if (keepPositions) {
          const posByName = new Map(keepPositions.tables.map((t) => [t.name.toLowerCase(), t]));
          next = {
            ...loaded,
            id: keepPositions.id,
            name: keepPositions.name,
            tables: loaded.tables.map((t) => {
              const prev = posByName.get(t.name.toLowerCase());
              return prev ? { ...t, x: prev.x, y: prev.y } : t;
            }),
          };
        }
        setDiagram(next);
        setBaseline(JSON.stringify(next));
        setPast([]);
        setFuture([]);
        setSelectedIds([]);
        setSqlDialect(session.driver in DESIGNER_TYPES ? session.driver : 'sqlite');
        refreshSaved(session.profileId);
      })
      .catch((e) => onError(errorMessage(e)))
      .finally(() => setLoading(false));
  }, [session, onError, refreshSaved]);

  const sessionId = session?.id ?? '';
  useEffect(() => {
    setDiagram(null);
    setPreview(null);
    if (sessionId) loadFromDB();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sessionId]);

  // Debounced draft preview: changes/issues drive the draft bar.
  useEffect(() => {
    if (!session || !diagram) return undefined;
    const seq = (previewSeq.current += 1);
    const timer = window.setTimeout(() => {
      setPreviewBusy(true);
      void api.PreviewDiagramDraft(session.id, diagram)
        .then((p) => { if (previewSeq.current === seq) setPreview(p); })
        .catch((e) => { if (previewSeq.current === seq) onError(errorMessage(e)); })
        .finally(() => { if (previewSeq.current === seq) setPreviewBusy(false); });
    }, 500);
    return () => window.clearTimeout(timer);
  }, [session, diagram, onError]);

  const commit = useCallback((next: Diagram) => {
    setDiagram((cur) => {
      if (cur) setPast((p) => [...p.slice(-49), cur]);
      return next;
    });
    setFuture([]);
  }, []);

  const update = useCallback((mutate: (draft: Diagram) => void) => {
    const cur = diagramRef.current;
    if (!cur) return;
    const next = structuredClone(cur) as Diagram;
    mutate(next);
    commit(next);
  }, [commit]);

  const undo = useCallback(() => {
    setPast((p) => {
      if (p.length === 0) return p;
      const prev = p[p.length - 1];
      setDiagram((cur) => {
        if (cur) setFuture((f) => [cur, ...f].slice(0, 50));
        return prev;
      });
      return p.slice(0, -1);
    });
  }, []);

  const redo = useCallback(() => {
    setFuture((f) => {
      if (f.length === 0) return f;
      const next = f[0];
      setDiagram((cur) => {
        if (cur) setPast((p) => [...p.slice(-49), cur]);
        return next;
      });
      return f.slice(1);
    });
  }, []);

  const issueCountByTable = useMemo(() => {
    const map = new Map<string, number>();
    for (const issue of preview?.issues ?? []) {
      if (issue.table) map.set(issue.table.toLowerCase(), (map.get(issue.table.toLowerCase()) ?? 0) + 1);
    }
    return map;
  }, [preview]);

  const changedTables = useMemo(() => {
    const set = new Set<string>();
    for (const change of preview?.changes ?? []) set.add(change.table.toLowerCase());
    return set;
  }, [preview]);

  const q = query.trim().toLowerCase();
  const derivedNodes: TableNode[] = useMemo(() => (diagram?.tables ?? [])
    .filter((t) => !t.deleted)
    .map((t) => ({
      id: t.id,
      type: 'table' as const,
      position: { x: t.x, y: t.y },
      data: {
        table: t,
        issueCount: issueCountByTable.get(t.name.toLowerCase()) ?? 0,
        dim: q !== '' && !t.name.toLowerCase().includes(q),
        changed: changedTables.has(t.name.toLowerCase()),
      },
    })), [diagram, selectedIds, issueCountByTable, changedTables, q]);

  const [nodes, setNodes, onNodesChange] = useNodesState<TableNode>([]);
  const draggingRef = useRef(false);
  useEffect(() => {
    if (draggingRef.current) return;
    // Preserve xyflow-managed selection flags; feeding `selected` back
    // through derived nodes loops with onSelectionChange (React #185).
    setNodes((cur) => {
      const selected = new Set(cur.filter((n) => n.selected).map((n) => n.id));
      return derivedNodes.map((n) => ({ ...n, selected: selected.has(n.id) }));
    });
  }, [derivedNodes, setNodes]);

  const edges: Edge[] = useMemo(() => {
    if (!diagram) return [];
    const visible = new Map(diagram.tables.filter((t) => !t.deleted).map((t) => [t.name.toLowerCase(), t]));
    const out: Edge[] = [];
    for (const t of diagram.tables) {
      if (t.deleted) continue;
      for (const c of t.columns) {
        if (!c.refTable) continue;
        const target = visible.get(c.refTable.toLowerCase());
        if (!target) continue;
        const card = c.unique || c.primaryKey ? '1-1' : '1-N';
        const id = `fk:${t.id}:${c.id}`;
        out.push({
          id,
          source: t.id,
          sourceHandle: c.name,
          target: target.id,
          targetHandle: c.refColumn,
          label: `${c.name} · ${card}`,
          selected: selectedEdge === id,
          markerEnd: { type: MarkerType.ArrowClosed },
          className: 'designer-edge',
        });
      }
    }
    return out;
  }, [diagram, selectedEdge]);

  const syncPositions = useCallback(() => {
    draggingRef.current = false;
    const cur = diagramRef.current;
    if (!cur) return;
    const pos = new Map(flow.getNodes().map((n) => [n.id, n.position]));
    let changed = false;
    const next = {
      ...cur,
      tables: cur.tables.map((t) => {
        const p = pos.get(t.id);
        if (p && (Math.abs(p.x - t.x) > 0.5 || Math.abs(p.y - t.y) > 0.5)) {
          changed = true;
          return { ...t, x: Math.round(p.x), y: Math.round(p.y) };
        }
        return t;
      }),
    };
    if (changed) commit(next);
  }, [flow, commit]);

  const selectedTable = diagram?.tables.find((t) => t.id === selectedIds[0]) ?? null;
  const changeCount = preview?.changes.length ?? 0;
  const errorCount = preview?.issues.filter((i) => i.severity === 'error').length ?? 0;
  const layoutDirty = diagram !== null && JSON.stringify(diagram) !== baseline;

  const addTable = () => {
    if (!diagram) return;
    const base = 'new_table';
    let name = base;
    let n = 1;
    const names = new Set(diagram.tables.map((t) => t.name.toLowerCase()));
    while (names.has(name)) { n += 1; name = `${base}_${n}`; }
    const id = uid('t');
    const center = flow.screenToFlowPosition({ x: window.innerWidth / 2, y: window.innerHeight / 2 });
    update((draft) => {
      draft.tables.push({
        id, originalName: '', name, type: 'table',
        x: Math.round(center.x - NODE_W / 2), y: Math.round(center.y - 60), deleted: false,
        columns: [
          { ...emptyDesignerColumn(), id: uid('c'), originalName: '', name: 'id', type: driver === 'sqlite' ? 'INTEGER' : 'BIGINT', nullable: false, primaryKey: true, autoIncrement: true },
          { ...emptyDesignerColumn(), id: uid('c'), originalName: '', name: 'name', type: driver === 'oracle' ? 'VARCHAR2' : driver === 'mysql' || driver === 'postgres' || driver === 'sqlserver' ? 'VARCHAR' : 'TEXT', length: 255, nullable: false },
        ],
        indexes: [],
      });
    });
    setSelectedIds([id]);
  };

  const stageDeleteSelected = useCallback(() => {
    if (selectedEdge && diagramRef.current) {
      const [, tableId, colId] = selectedEdge.split(':');
      update((draft) => {
        const t = draft.tables.find((x) => x.id === tableId);
        const c = t?.columns.find((x) => x.id === colId);
        if (c) { c.refTable = ''; c.refColumn = ''; c.onDelete = ''; c.onUpdate = ''; }
      });
      setSelectedEdge('');
      return;
    }
    if (selectedIds.length === 0) return;
    update((draft) => {
      for (const t of draft.tables) {
        if (selectedIds.includes(t.id) && t.type !== 'view') t.deleted = true;
      }
    });
    setSelectedIds([]);
  }, [selectedEdge, selectedIds, update]);

  const moveSelected = useCallback((dx: number, dy: number) => {
    if (selectedIds.length === 0) return;
    update((draft) => {
      for (const t of draft.tables) {
        if (selectedIds.includes(t.id)) { t.x += dx; t.y += dy; }
      }
    });
  }, [selectedIds, update]);

  const onConnect = useCallback((conn: Connection) => {
    if (!conn.source || !conn.target || !conn.sourceHandle || !conn.targetHandle) return;
    update((draft) => {
      const source = draft.tables.find((t) => t.id === conn.source);
      const target = draft.tables.find((t) => t.id === conn.target);
      const col = source?.columns.find((c) => c.name === conn.sourceHandle);
      if (!source || !target || !col) return;
      col.refTable = target.name;
      col.refColumn = conn.targetHandle ?? '';
      if (!col.onDelete) col.onDelete = 'NO ACTION';
      if (!col.onUpdate) col.onUpdate = 'NO ACTION';
    });
    onNotice('Relationship staged in draft — preview SQL before applying.');
  }, [update, onNotice]);

  const applyDraft = async () => {
    if (!session || !diagram || !preview) return;
    setApplying(true);
    try {
      const result = await api.ApplyDiagramDraft(session.id, {
        diagram, confirmText, snapshotBefore,
      });
      onNotice(`Draft applied: ${result.statements} statement(s) in ${result.durationMs} ms${result.snapshotName ? ` · snapshot "${result.snapshotName}" captured first` : ''}.`);
      setShowPreview(false);
      setConfirmText('');
      onSchemaChanged();
      loadFromDB(diagram);
    } catch (e) {
      onError(errorMessage(e));
    } finally {
      setApplying(false);
    }
  };

  const discardDraft = () => {
    if (!baseline) return;
    commit(JSON.parse(baseline) as Diagram);
    setSelectedIds([]);
    onNotice('Draft discarded — back to the loaded schema (undo can restore it).');
  };

  const saveDiagram = async () => {
    if (!diagram || !session) return;
    try {
      const saved = await api.SaveDiagram({ ...diagram, profileId: session.profileId });
      setDiagram(saved);
      setBaseline(JSON.stringify(saved));
      refreshSaved(session.profileId);
      onNotice(`Diagram "${saved.name}" saved for this connection.`);
    } catch (e) {
      onError(errorMessage(e));
    }
  };

  const loadSaved = async () => {
    if (!savedPick) return;
    try {
      const loaded = await api.GetDiagram(Number(savedPick));
      commit(loaded);
      setSelectedIds([]);
      onNotice(`Diagram "${loaded.name}" loaded — preview shows how it differs from the live schema.`);
    } catch (e) {
      onError(errorMessage(e));
    }
  };

  const deleteSaved = async () => {
    if (!savedPick || !session) return;
    try {
      await api.DeleteDiagram(Number(savedPick));
      setSavedPick('');
      refreshSaved(session.profileId);
      onNotice('Saved diagram deleted.');
    } catch (e) {
      onError(errorMessage(e));
    }
  };

  const exportSVG = () => {
    if (!diagram) return;
    const { svg } = diagramSVG(diagram);
    void api.SaveTextFile('schema-diagram.svg', svg)
      .then((path) => onNotice(`SVG exported: ${path}`))
      .catch((e) => onError(errorMessage(e)));
  };

  const exportPNG = () => {
    if (!diagram) return;
    const { svg, width, height } = diagramSVG(diagram);
    const img = new Image();
    img.onload = () => {
      const canvas = document.createElement('canvas');
      canvas.width = width * 2;
      canvas.height = height * 2;
      const ctx = canvas.getContext('2d');
      if (!ctx) return;
      ctx.scale(2, 2);
      ctx.drawImage(img, 0, 0);
      canvas.toBlob((blob) => {
        if (!blob) return;
        const a = document.createElement('a');
        a.href = URL.createObjectURL(blob);
        a.download = 'schema-diagram.png';
        a.click();
        URL.revokeObjectURL(a.href);
      }, 'image/png');
    };
    img.src = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg);
  };

  const exportPrintPDF = () => {
    if (!diagram) return;
    const { svg } = diagramSVG(diagram);
    const html = `<!doctype html><html><head><meta charset="utf-8"><title>${esc(diagram.name)}</title>` +
      `<style>@page{size:landscape;margin:12mm}body{font-family:sans-serif}h1{font-size:16px}svg{max-width:100%;height:auto}</style></head>` +
      `<body><h1>${esc(diagram.name)} — ${esc(session?.profileName ?? '')}</h1>${svg}` +
      `<p>Generated by DB Quick-Browser Schema Designer. Use Print → Save as PDF.</p></body></html>`;
    const frame = document.createElement('iframe');
    frame.style.position = 'fixed';
    frame.style.right = '0';
    frame.style.bottom = '0';
    frame.style.width = '0';
    frame.style.height = '0';
    frame.style.border = '0';
    frame.setAttribute('aria-hidden', 'true');
    document.body.appendChild(frame);
    const doc = frame.contentWindow?.document;
    if (!doc || !frame.contentWindow) {
      frame.remove();
      onError('Print view unavailable in this webview — export SVG/PNG instead.');
      return;
    }
    doc.open();
    doc.write(html);
    doc.close();
    window.setTimeout(() => {
      frame.contentWindow?.focus();
      frame.contentWindow?.print();
      window.setTimeout(() => frame.remove(), 1000);
    }, 250);
  };

  const generateSQL = async () => {
    if (!diagram) return;
    try {
      const out = await api.GenerateDiagramSQL(diagram, sqlDialect);
      setSqlText(out.sql + (out.issues.length
        ? '\n-- Issues:\n' + out.issues.map((i) => `-- [${i.severity}] ${i.message}`).join('\n') + '\n'
        : ''));
    } catch (e) {
      onError(errorMessage(e));
    }
  };

  if (!session) {
    return <p className="hint big">Connect to a database first — the Schema Designer reverse-engineers the connected schema into an editable draft diagram.</p>;
  }

  return (
    <section
      aria-label="Schema Designer"
      className="designer"
      onKeyDown={(e) => {
        const target = e.target as HTMLElement;
        if (target.tagName === 'INPUT' || target.tagName === 'SELECT' || target.tagName === 'TEXTAREA') return;
        if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'z' && !e.shiftKey) { e.preventDefault(); undo(); }
        else if ((e.ctrlKey || e.metaKey) && (e.key.toLowerCase() === 'y' || (e.key.toLowerCase() === 'z' && e.shiftKey))) { e.preventDefault(); redo(); }
        else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'a') {
          e.preventDefault();
          setSelectedIds(diagram?.tables.filter((t) => !t.deleted).map((t) => t.id) ?? []);
        } else if (e.key === 'Delete' || e.key === 'Backspace') { e.preventDefault(); stageDeleteSelected(); }
        else if (e.key.startsWith('Arrow')) {
          e.preventDefault();
          const step = e.shiftKey ? 1 : 16;
          moveSelected(
            e.key === 'ArrowLeft' ? -step : e.key === 'ArrowRight' ? step : 0,
            e.key === 'ArrowUp' ? -step : e.key === 'ArrowDown' ? step : 0,
          );
        }
      }}
    >
      <div className="toolbar">
        <h2 className="name">Schema Designer — {session.profileName}</h2>
        <span className="meta">
          {diagram ? `${diagram.tables.filter((t) => !t.deleted).length} tables · draft only, live DB unchanged until Apply` : ''}
          {session.readOnly ? ' · READ-ONLY (apply disabled)' : ''}
        </span>
        <input className="search" placeholder="Highlight table…" value={query}
          aria-label="Highlight table in designer" onChange={(e) => setQuery(e.target.value)}
          onKeyDown={(e) => {
            if (e.key !== 'Enter' || !diagram) return;
            const match = diagram.tables.find((t) => !t.deleted && t.name.toLowerCase().includes(q));
            if (match) {
              setSelectedIds([match.id]);
              void flow.setCenter(match.x + NODE_W / 2, match.y + 60, { zoom: 1, duration: 300 });
            }
          }} />
      </div>

      <div className="toolbar designer-tools" role="toolbar" aria-label="Designer tools">
        <button className="btn small" onClick={addTable} disabled={!diagram}><Icon name="plus" size={14} /> New table</button>
        <button className="btn small" onClick={() => setShowRelationship(true)} disabled={!diagram}><Icon name="link" size={14} /> Relationship</button>
        <button className="btn small" onClick={undo} disabled={past.length === 0} aria-label="Undo (Ctrl+Z)"><Icon name="undo" size={14} /> Undo</button>
        <button className="btn small" onClick={redo} disabled={future.length === 0} aria-label="Redo (Ctrl+Y)"><Icon name="redo" size={14} /> Redo</button>
        <button className="btn small" disabled={!diagram} onClick={() => { if (diagram) { commit(autoLayout(diagram)); window.setTimeout(() => void flow.fitView({ padding: 0.15, duration: 300 }), 50); } }}>
          <Icon name="layers" size={14} /> Auto-layout
        </button>
        <button className="btn small" onClick={() => void flow.fitView({ padding: 0.15, duration: 300 })}>Fit</button>
        <label className="designer-check">
          <input type="checkbox" checked={snap} onChange={(e) => setSnap(e.target.checked)} /> Grid snap
        </label>
        <span className="sp" />
        <button className="btn small" disabled={!diagram} onClick={exportSVG}><Icon name="download" size={14} /> SVG</button>
        <button className="btn small" disabled={!diagram} onClick={exportPNG}><Icon name="download" size={14} /> PNG</button>
        <button className="btn small" disabled={!diagram} title="Print-ready HTML — choose Save as PDF in the print dialog" onClick={exportPrintPDF}>
          <Icon name="download" size={14} /> PDF (via print)
        </button>
        <button className="btn small" disabled={loading} onClick={() => loadFromDB()}>
          <Icon name="refresh" size={14} /> {loading ? 'Loading…' : 'Reload from DB'}
        </button>
      </div>

      <div className={`designer-draftbar${changeCount > 0 ? ' dirty' : ''}`} role="status">
        <Icon name={errorCount > 0 ? 'warn' : changeCount > 0 ? 'edit' : 'check'} size={15} />
        <span>
          {previewBusy ? 'Checking draft…'
            : errorCount > 0 ? `Draft: ${changeCount} change(s), ${errorCount} validation error(s) — fix before applying`
              : changeCount > 0 ? `Draft: ${changeCount} staged change(s) — not applied yet`
                : layoutDirty ? 'Layout changed (no schema changes)'
                  : 'No draft changes'}
        </span>
        <span className="sp" />
        <button className="btn small" disabled={!diagram} onClick={() => setShowChanges((s) => !s)}>
          {showChanges ? 'Hide changes' : 'Show changes'}
        </button>
        <button className="btn small" disabled={changeCount === 0 && !layoutDirty} onClick={discardDraft}>Discard draft</button>
        <button className="btn small" disabled={!diagram} onClick={() => { setConfirmText(''); setShowPreview(true); }}>
          <Icon name="eye" size={14} /> Preview SQL
        </button>
        <button className="btn small primary" disabled={!diagram || changeCount === 0 || errorCount > 0 || session.readOnly}
          title={session.readOnly ? 'Read-only connection — designer changes cannot be applied' : undefined}
          onClick={() => { setConfirmText(''); setShowPreview(true); }}>
          Apply draft
        </button>
      </div>

      <div className="toolbar designer-savebar">
        <label className="meta" htmlFor="designer-name">Diagram</label>
        <input id="designer-name" className="designer-name-input" value={diagram?.name ?? ''}
          aria-label="Diagram name"
          onChange={(e) => setDiagram((d) => (d ? { ...d, name: e.target.value } : d))} />
        <button className="btn small" disabled={!diagram} onClick={() => void saveDiagram()}>
          <Icon name="save" size={14} /> Save diagram
        </button>
        <select className="pagesize" aria-label="Saved diagrams for this connection" value={savedPick}
          onChange={(e) => setSavedPick(e.target.value)}>
          <option value="">Saved diagrams…</option>
          {savedList.map((d) => (
            <option key={d.id} value={d.id}>{d.name} ({d.tableCount} tables)</option>
          ))}
        </select>
        <button className="btn small" disabled={!savedPick} onClick={() => void loadSaved()}>Load</button>
        <button className="btn small danger" disabled={!savedPick} onClick={() => void deleteSaved()}>Delete</button>
        <span className="sp" />
        <label className="meta" htmlFor="designer-sql-dialect">Diagram SQL</label>
        <select id="designer-sql-dialect" className="pagesize" value={sqlDialect}
          onChange={(e) => setSqlDialect(e.target.value)}>
          {DIALECTS.map((d) => <option key={d} value={d}>{d}</option>)}
        </select>
        <button className="btn small" disabled={!diagram} onClick={() => void generateSQL()}>
          <Icon name="code" size={14} /> Generate SQL
        </button>
        <button className="btn small" onClick={() => setShowSnapshots(true)}>
          <Icon name="history" size={14} /> Schema history
        </button>
      </div>

      {sqlText && (
        <div className="card">
          <div className="toolbar">
            <span className="name">Diagram SQL ({sqlDialect})</span>
            <span className="sp" />
            <button className="btn small" onClick={() => void navigator.clipboard.writeText(sqlText).then(() => onNotice('Diagram SQL copied.'))}>
              <Icon name="copy" size={14} /> Copy
            </button>
            <button className="btn small" onClick={() => void api.SaveTextFile(`schema-${sqlDialect}.sql`, sqlText).then((p) => onNotice(`SQL exported: ${p}`)).catch((e) => onError(errorMessage(e)))}>
              <Icon name="download" size={14} /> Save .sql
            </button>
            <button className="btn small" aria-label="Close diagram SQL" onClick={() => setSqlText('')}><Icon name="x" size={14} /></button>
          </div>
          <pre className="designer-sql" tabIndex={0}>{sqlText}</pre>
        </div>
      )}

      <div className="designer-main">
        <div className="designer-canvas" aria-label="Schema canvas. Use the table list and inspector for keyboard editing.">
          {diagram && (
            <ReactFlow<TableNode, Edge>
              nodes={nodes}
              edges={edges}
              nodeTypes={nodeTypes}
              onNodesChange={onNodesChange}
              onNodeDragStart={() => { draggingRef.current = true; }}
              onNodeDragStop={syncPositions}
              onSelectionDragStart={() => { draggingRef.current = true; }}
              onSelectionDragStop={syncPositions}
              onSelectionChange={({ nodes: sel }) => {
                const ids = sel.map((n) => n.id);
                setSelectedIds((cur) => (cur.length === ids.length && cur.every((id, i) => id === ids[i]) ? cur : ids));
              }}
              onEdgeClick={(_, edge) => setSelectedEdge(edge.id)}
              onPaneClick={() => setSelectedEdge('')}
              onConnect={onConnect}
              onNodeDoubleClick={(_, node) => {
                const t = diagram.tables.find((x) => x.id === node.id);
                if (t && t.originalName) onOpenTable(t.originalName);
              }}
              snapToGrid={snap}
              snapGrid={[16, 16]}
              multiSelectionKeyCode="Shift"
              selectionKeyCode="Shift"
              deleteKeyCode={null}
              fitView
              minZoom={0.1}
              maxZoom={2.5}
              colorMode={dark ? 'dark' : 'light'}
              onlyRenderVisibleElements={diagram.tables.length > 120}
              proOptions={{ hideAttribution: true }}
            >
              <Background gap={16} />
              <Controls showInteractive={false} />
              <MiniMap pannable zoomable ariaLabel="Diagram minimap" style={{ width: 132, height: 92 }} />
            </ReactFlow>
          )}
          {loading && !diagram && <p className="hint">Reverse-engineering schema…</p>}
          {diagram && diagram.tables.filter((t) => !t.deleted).length === 0 && (
            <p className="hint designer-empty">No tables yet — use New table to start designing, then Preview SQL and Apply.</p>
          )}
        </div>

        <DesignerInspector
          diagram={diagram}
          table={selectedTable}
          types={types}
          driver={driver}
          issues={preview?.issues ?? []}
          onSelect={(id) => {
            setSelectedIds(id ? [id] : []);
            setNodes((cur) => cur.map((n) => ({ ...n, selected: n.id === id })));
          }}
          onUpdate={update}
          onMove={moveSelected}
          onOpenTable={onOpenTable}
        />
      </div>

      {showChanges && preview && (preview.changes.length > 0 || preview.issues.length > 0) && (
        <div className="card designer-changes" aria-label="Draft changes and validation">
          <h3>Draft changes ({preview.changes.length})</h3>
          {preview.changes.map((change, i) => (
            <div key={i} className={`diff-item ${change.destructive ? 'diff-removed' : 'diff-added'}`}>
              <Icon name={change.destructive ? 'trash' : 'edit'} size={13} /> {change.detail}
              {change.destructive && <span className="designer-badge issue">DESTRUCTIVE</span>}
            </div>
          ))}
          {preview.issues.map((issue, i) => (
            <div key={`issue-${i}`} className={issue.severity === 'error' ? 'error-box' : 'warn-banner'} role={issue.severity === 'error' ? 'alert' : undefined}>
              <Icon name="warn" size={13} /> {issue.table ? `${issue.table}: ` : ''}{issue.message}
            </div>
          ))}
          {preview.warnings.map((warning, i) => (
            <p key={`warn-${i}`} className="hint"><Icon name="info" size={13} /> {warning}</p>
          ))}
        </div>
      )}

      {showPreview && diagram && (
        <ModalShell
          title="Preview draft SQL"
          danger={preview?.destructive}
          onClose={() => setShowPreview(false)}
          footer={(
            <>
              <button className="btn" onClick={() => setShowPreview(false)}>Close</button>
              <button className="btn primary" disabled={applying || !preview?.valid || changeCount === 0 || session.readOnly ||
                (preview?.confirmText !== '' && confirmText !== preview?.confirmText)}
                title={session.readOnly ? 'Read-only connection — designer changes cannot be applied' : undefined}
                onClick={() => void applyDraft()}>
                {applying ? 'Applying…' : `Apply ${changeCount} change(s)`}
              </button>
            </>
          )}
        >
          {!preview && <p className="hint">Checking draft…</p>}
          {preview && (
            <>
              <p className="hint">
                {preview.transactional
                  ? 'Statements run in one transaction — a failure rolls everything back.'
                  : `${driver} DDL implicitly commits — statements run sequentially and earlier ones remain applied if a later one fails.`}
                {session.readOnly ? ' This connection is read-only, so Apply is disabled.' : ''}
              </p>
              {preview.issues.map((issue, i) => (
                <div key={i} className={issue.severity === 'error' ? 'error-box' : 'warn-banner'}>
                  {issue.table ? `${issue.table}: ` : ''}{issue.message}
                </div>
              ))}
              {preview.changes.map((change, i) => (
                <div key={i} className={`diff-item ${change.destructive ? 'diff-removed' : 'diff-added'}`}>
                  <Icon name={change.destructive ? 'trash' : 'edit'} size={13} /> {change.detail}
                </div>
              ))}
              <pre className="designer-sql" tabIndex={0}>{preview.statements.length
                ? preview.statements.join('\n\n')
                : '-- No statements: fix validation errors or make a draft change.'}</pre>
              <label className="switch">
                <input type="checkbox" checked={snapshotBefore} onChange={(e) => setSnapshotBefore(e.target.checked)} />
                Capture schema snapshot before applying (version history checkpoint)
              </label>
              {preview.confirmText && (
                <div className="field">
                  <label htmlFor="designer-confirm">
                    Destructive changes delete data. Type {preview.confirmText} to confirm.
                  </label>
                  <input id="designer-confirm" value={confirmText} autoComplete="off"
                    onChange={(e) => setConfirmText(e.target.value)} />
                </div>
              )}
            </>
          )}
        </ModalShell>
      )}

      {showRelationship && diagram && (
        <RelationshipModal
          diagram={diagram}
          driver={driver}
          initialFrom={selectedTable?.id ?? ''}
          onClose={() => setShowRelationship(false)}
          onCreate={(mutate) => { update(mutate); setShowRelationship(false); }}
        />
      )}

      {showSnapshots && (
        <SnapshotHistoryModal
          session={session}
          onClose={() => setShowSnapshots(false)}
          onError={onError}
          onNotice={onNotice}
        />
      )}
    </section>
  );
}

// --- Inspector: precise property editor + keyboard alternatives ----------

function DesignerInspector({ diagram, table, types, driver, issues, onSelect, onUpdate, onMove, onOpenTable }: {
  diagram: Diagram | null;
  table: DiagramTable | null;
  types: string[];
  driver: string;
  issues: DraftPreview['issues'];
  onSelect: (id: string) => void;
  onUpdate: (mutate: (draft: Diagram) => void) => void;
  onMove: (dx: number, dy: number) => void;
  onOpenTable: (table: string) => void;
}) {
  if (!diagram) return <aside className="designer-inspector" aria-label="Designer inspector"><p className="hint">Loading…</p></aside>;
  const visible = diagram.tables.filter((t) => !t.deleted);
  const deleted = diagram.tables.filter((t) => t.deleted && t.originalName);
  const tableIssues = table ? issues.filter((i) => i.table?.toLowerCase() === table.name.toLowerCase()) : [];

  const patchTable = (mutate: (t: DiagramTable) => void) => {
    if (!table) return;
    onUpdate((draft) => {
      const t = draft.tables.find((x) => x.id === table.id);
      if (t) mutate(t);
    });
  };
  const patchColumn = (colId: string, patch: Partial<DiagramColumn>) => {
    patchTable((t) => {
      const c = t.columns.find((x) => x.id === colId);
      if (c) Object.assign(c, patch);
    });
  };

  return (
    <aside className="designer-inspector" aria-label="Designer inspector">
      <h3>Inspector</h3>
      <div className="field">
        <label htmlFor="designer-table-pick">Table (keyboard alternative to canvas)</label>
        <select id="designer-table-pick" value={table?.id ?? ''} onChange={(e) => onSelect(e.target.value)}>
          <option value="">Select a table…</option>
          {visible.map((t) => <option key={t.id} value={t.id}>{t.name}{t.type === 'view' ? ' (view)' : ''}</option>)}
        </select>
      </div>
      {deleted.length > 0 && (
        <>
          <h4>Staged for drop</h4>
          {deleted.map((t) => (
            <div key={t.id} className="designer-deleted-row">
              <span>{t.originalName}</span>
              <button className="btn small" onClick={() => onUpdate((draft) => {
                const x = draft.tables.find((y) => y.id === t.id);
                if (x) x.deleted = false;
              })}>Restore</button>
            </div>
          ))}
        </>
      )}
      {!table && (
        <p className="hint">
          Select a table on the canvas or from the list. Drag tables to arrange,
          Shift-click / Shift-drag for multi-select, drag from a column handle to
          another column to stage a relationship, arrow keys move the selection,
          Delete stages a drop. Everything is draft until Apply.
        </p>
      )}
      {table && (
        <>
          <div className="field">
            <label htmlFor="designer-table-name">Table name{table.originalName && table.originalName !== table.name ? ` (renaming ${table.originalName})` : ''}</label>
            <input id="designer-table-name" value={table.name} disabled={table.type === 'view'}
              onChange={(e) => {
                const next = e.target.value;
                const prev = table.name;
                onUpdate((draft) => {
                  const t = draft.tables.find((x) => x.id === table.id);
                  if (t) t.name = next;
                  for (const other of draft.tables) {
                    for (const c of other.columns) {
                      if (c.refTable === prev) c.refTable = next;
                    }
                  }
                });
              }} />
          </div>
          {table.type === 'view' && <p className="hint">Views are read-only in the designer; edit the definition in SQL Studio.</p>}
          {tableIssues.map((issue, i) => (
            <div key={i} className={issue.severity === 'error' ? 'error-box' : 'warn-banner'}>{issue.message}</div>
          ))}
          <div className="designer-inspector-actions">
            {table.originalName && (
              <button className="btn small" onClick={() => onOpenTable(table.originalName)}>
                <Icon name="grid" size={14} /> Open data
              </button>
            )}
            <span className="designer-nudge" role="group" aria-label="Move selected table">
              <button className="btn small" aria-label="Move left" onClick={() => onMove(-16, 0)}><Icon name="chevron-left" size={14} /></button>
              <button className="btn small" aria-label="Move up" onClick={() => onMove(0, -16)}><Icon name="chevron-up" size={14} /></button>
              <button className="btn small" aria-label="Move down" onClick={() => onMove(0, 16)}><Icon name="chevron-down" size={14} /></button>
              <button className="btn small" aria-label="Move right" onClick={() => onMove(16, 0)}><Icon name="chevron-right" size={14} /></button>
            </span>
            {table.type !== 'view' && (
              <button className="btn small danger" onClick={() => { patchTable((t) => { t.deleted = true; }); onSelect(''); }}>
                <Icon name="trash" size={14} /> {table.originalName ? 'Stage drop' : 'Remove table'}
              </button>
            )}
          </div>

          <h4>Columns ({table.columns.length})</h4>
          <div className="designer-columns">
            {table.columns.map((col) => (
              <fieldset key={col.id} className="designer-column" disabled={table.type === 'view'}>
                <legend className="sr-only">Column {col.name}</legend>
                <div className="designer-column-row">
                  <input aria-label="Column name" value={col.name}
                    onChange={(e) => patchColumn(col.id, { name: e.target.value })} />
                  <select aria-label="Column type" value={types.includes(col.type) ? col.type : ''}
                    onChange={(e) => patchColumn(col.id, { type: e.target.value })}>
                    {!types.includes(col.type) && <option value="">{col.type} (live)</option>}
                    {types.map((t) => <option key={t} value={t}>{t}</option>)}
                  </select>
                  <button className="btn small danger" aria-label={`Remove column ${col.name}`}
                    onClick={() => patchTable((t) => { t.columns = t.columns.filter((c) => c.id !== col.id); })}>
                    <Icon name="trash" size={13} />
                  </button>
                </div>
                <div className="designer-column-flags">
                  <label><input type="checkbox" checked={col.primaryKey}
                    onChange={(e) => patchColumn(col.id, { primaryKey: e.target.checked, nullable: e.target.checked ? false : col.nullable })} /> PK</label>
                  <label><input type="checkbox" checked={!col.nullable}
                    onChange={(e) => patchColumn(col.id, { nullable: !e.target.checked })} /> NOT NULL</label>
                  <label><input type="checkbox" checked={col.unique}
                    onChange={(e) => patchColumn(col.id, { unique: e.target.checked })} /> Unique</label>
                  <label><input type="checkbox" checked={col.autoIncrement}
                    onChange={(e) => patchColumn(col.id, { autoIncrement: e.target.checked })} /> Auto-inc</label>
                  {(col.type === 'VARCHAR' || col.type === 'CHAR' || col.type === 'NVARCHAR' || col.type === 'VARCHAR2') && (
                    <label>Len <input className="designer-num" type="number" min={0} max={65535} value={col.length || ''}
                      aria-label="Column length"
                      onChange={(e) => patchColumn(col.id, { length: Number(e.target.value) || 0 })} /></label>
                  )}
                </div>
                {col.refTable && (
                  <div className="designer-fk-row">
                    <Icon name="link" size={13} />
                    <span>{col.unique || col.primaryKey ? '1-1' : '1-N'} → {col.refTable}.{col.refColumn}</span>
                    <select aria-label="On delete action" value={col.onDelete || 'NO ACTION'}
                      onChange={(e) => patchColumn(col.id, { onDelete: e.target.value })}>
                      {['NO ACTION', 'CASCADE', 'RESTRICT', 'SET NULL', 'SET DEFAULT'].map((a) => (
                        <option key={a} value={a}>ON DELETE {a}</option>
                      ))}
                    </select>
                    <button className="btn small danger" aria-label={`Remove relationship ${col.name}`}
                      onClick={() => patchColumn(col.id, { refTable: '', refColumn: '', onDelete: '', onUpdate: '' })}>
                      <Icon name="x" size={13} />
                    </button>
                  </div>
                )}
                {col.originalName === '' && table.originalName !== '' && (
                  <span className="designer-badge new">NEW COLUMN</span>
                )}
              </fieldset>
            ))}
          </div>
          {table.type !== 'view' && (
            <button className="btn small" onClick={() => patchTable((t) => {
              t.columns.push({
                ...emptyDesignerColumn(), id: uid('c'), originalName: '',
                name: `column_${t.columns.length + 1}`,
                type: driver === 'oracle' ? 'VARCHAR2' : 'TEXT', length: driver === 'oracle' ? 255 : 0,
              });
            })}><Icon name="plus" size={14} /> Add column</button>
          )}

          <h4>Indexes ({table.indexes.length})</h4>
          {table.indexes.map((ix) => (
            <div key={ix.id} className="designer-index-row">
              <input aria-label="Index name" value={ix.name}
                onChange={(e) => patchTable((t) => {
                  const x = t.indexes.find((y) => y.id === ix.id);
                  if (x) x.name = e.target.value;
                })} />
              <input aria-label="Index columns (comma separated)" value={ix.columns.join(', ')}
                onChange={(e) => patchTable((t) => {
                  const x = t.indexes.find((y) => y.id === ix.id);
                  if (x) x.columns = e.target.value.split(',').map((s) => s.trim()).filter(Boolean);
                })} />
              <label><input type="checkbox" checked={ix.unique}
                onChange={(e) => patchTable((t) => {
                  const x = t.indexes.find((y) => y.id === ix.id);
                  if (x) x.unique = e.target.checked;
                })} /> Unique</label>
              <button className="btn small danger" aria-label={`Remove index ${ix.name}`}
                onClick={() => patchTable((t) => { t.indexes = t.indexes.filter((x) => x.id !== ix.id); })}>
                <Icon name="trash" size={13} />
              </button>
            </div>
          ))}
          {table.type !== 'view' && (
            <button className="btn small" onClick={() => patchTable((t) => {
              const first = t.columns[0]?.name ?? 'id';
              t.indexes.push({
                id: uid('i'), originalName: '',
                name: `idx_${t.name}_${first}`.replace(/[^A-Za-z0-9_]+/g, '_'),
                columns: [first], unique: false,
              });
            })}><Icon name="plus" size={14} /> Add index</button>
          )}
          <p className="hint designer-inspector-note">
            Existing-column type/nullability/default/PK changes and FK removal are
            blocked with a validation message — they need a table rebuild/migration,
            not a silent rewrite. New columns, renames, indexes, relationships and
            drops stage normally.
          </p>
        </>
      )}
    </aside>
  );
}

// --- Relationship modal (1-1 / 1-N / M-N junction) ------------------------

function RelationshipModal({ diagram, driver, initialFrom, onClose, onCreate }: {
  diagram: Diagram;
  driver: string;
  initialFrom: string;
  onClose: () => void;
  onCreate: (mutate: (draft: Diagram) => void) => void;
}) {
  const tables = diagram.tables.filter((t) => !t.deleted && t.type !== 'view');
  const [fromId, setFromId] = useState(initialFrom || tables[0]?.id || '');
  const [toId, setToId] = useState(tables.find((t) => t.id !== (initialFrom || tables[0]?.id))?.id ?? tables[0]?.id ?? '');
  const [cardinality, setCardinality] = useState<'1-N' | '1-1' | 'M-N'>('1-N');
  const [columnName, setColumnName] = useState('');
  const [onDelete, setOnDelete] = useState('NO ACTION');
  const from = tables.find((t) => t.id === fromId);
  const to = tables.find((t) => t.id === toId);
  const toPK = to?.columns.find((c) => c.primaryKey) ?? to?.columns[0];
  const fromPK = from?.columns.find((c) => c.primaryKey) ?? from?.columns[0];
  const defaultCol = to ? `${to.name.replace(/s$/, '')}_id` : 'ref_id';
  const junctionName = from && to ? `${from.name}_${to.name}` : '';
  const junctionExists = diagram.tables.some((t) => !t.deleted && t.name.toLowerCase() === junctionName.toLowerCase());
  const canCreate = Boolean(from && to && toPK && (cardinality !== 'M-N' || (fromPK && !junctionExists)));

  const create = () => {
    if (!from || !to || !toPK) return;
    onCreate((draft) => {
      const dFrom = draft.tables.find((t) => t.id === from.id);
      const dTo = draft.tables.find((t) => t.id === to.id);
      if (!dFrom || !dTo) return;
      if (cardinality === 'M-N') {
        if (!fromPK) return;
        draft.tables.push({
          id: uid('t'), originalName: '', name: junctionName, type: 'table',
          x: Math.round((dFrom.x + dTo.x) / 2), y: Math.max(dFrom.y, dTo.y) + 280, deleted: false,
          columns: [
            { ...emptyDesignerColumn(), id: uid('c'), originalName: '', name: `${dFrom.name.replace(/s$/, '')}_id`, type: fromPK.type, length: fromPK.length, nullable: false, primaryKey: true, refTable: dFrom.name, refColumn: fromPK.name, onDelete, onUpdate: 'NO ACTION' },
            { ...emptyDesignerColumn(), id: uid('c'), originalName: '', name: `${dTo.name.replace(/s$/, '')}_id`, type: toPK.type, length: toPK.length, nullable: false, primaryKey: true, refTable: dTo.name, refColumn: toPK.name, onDelete, onUpdate: 'NO ACTION' },
          ],
          indexes: [],
        });
        return;
      }
      const name = columnName.trim() || defaultCol;
      const existing = dFrom.columns.find((c) => c.name.toLowerCase() === name.toLowerCase());
      if (existing) {
        existing.refTable = dTo.name;
        existing.refColumn = toPK.name;
        existing.onDelete = onDelete;
        existing.onUpdate = 'NO ACTION';
        if (cardinality === '1-1') existing.unique = true;
      } else {
        dFrom.columns.push({
          ...emptyDesignerColumn(), id: uid('c'), originalName: '', name,
          type: toPK.type, length: toPK.length, nullable: cardinality !== '1-1',
          unique: cardinality === '1-1',
          refTable: dTo.name, refColumn: toPK.name, onDelete, onUpdate: 'NO ACTION',
        });
      }
    });
  };

  return (
    <ModalShell title="Add relationship (draft)" onClose={onClose} footer={(
      <>
        <button className="btn" onClick={onClose}>Cancel</button>
        <button className="btn primary" disabled={!canCreate} onClick={create}>Stage relationship</button>
      </>
    )}>
      <div className="form-grid">
        <div className="field">
          <label htmlFor="rel-from">From table (holds the FK{cardinality === 'M-N' ? ', junction side A' : ''})</label>
          <select id="rel-from" value={fromId} onChange={(e) => setFromId(e.target.value)}>
            {tables.map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}
          </select>
        </div>
        <div className="field">
          <label htmlFor="rel-to">To table (referenced{cardinality === 'M-N' ? ', junction side B' : ''})</label>
          <select id="rel-to" value={toId} onChange={(e) => setToId(e.target.value)}>
            {tables.map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}
          </select>
        </div>
        <div className="field">
          <label htmlFor="rel-card">Cardinality</label>
          <select id="rel-card" value={cardinality} onChange={(e) => setCardinality(e.target.value as typeof cardinality)}>
            <option value="1-N">1-N (many {from?.name ?? 'rows'} per {to?.name ?? 'row'})</option>
            <option value="1-1">1-1 (unique FK column)</option>
            <option value="M-N">M-N (junction table)</option>
          </select>
        </div>
        <div className="field">
          <label htmlFor="rel-ondelete">ON DELETE</label>
          <select id="rel-ondelete" value={onDelete} onChange={(e) => setOnDelete(e.target.value)}>
            {['NO ACTION', 'CASCADE', 'RESTRICT', 'SET NULL', 'SET DEFAULT'].map((a) => (
              <option key={a} value={a}>{a}</option>
            ))}
          </select>
        </div>
      </div>
      {cardinality !== 'M-N' ? (
        <div className="field">
          <label htmlFor="rel-col">FK column on {from?.name ?? 'from table'} (new, or existing column to link)</label>
          <input id="rel-col" value={columnName} placeholder={defaultCol}
            onChange={(e) => setColumnName(e.target.value)} />
          <p className="hint">
            References {to?.name}.{toPK?.name ?? 'id'} ({toPK?.type ?? driver}).
            {cardinality === '1-1' ? ' The column is UNIQUE, which is what makes it 1-1.' : ''}
          </p>
        </div>
      ) : (
        <p className="hint">
          Creates junction table <b>{junctionName}</b> with composite primary key
          ({from?.name.replace(/s$/, '')}_id, {to?.name.replace(/s$/, '')}_id) and two foreign keys.
          {junctionExists ? ' A table with that name already exists — rename it first.' : ''}
        </p>
      )}
    </ModalShell>
  );
}

// --- Schema version history (existing snapshots) --------------------------

function SnapshotHistoryModal({ session, onClose, onError, onNotice }: {
  session: SessionInfo;
  onClose: () => void;
  onError: (msg: string) => void;
  onNotice: (msg: string) => void;
}) {
  const [snapshots, setSnapshots] = useState<SchemaSnapshotMeta[]>([]);
  const [busy, setBusy] = useState(false);
  const refresh = useCallback(() => {
    void api.ListSchemaSnapshots(session.profileId)
      .then(setSnapshots)
      .catch((e) => onError(errorMessage(e)));
  }, [session.profileId, onError]);
  useEffect(refresh, [refresh]);
  return (
    <ModalShell title="Schema version history" onClose={onClose} footer={(
      <>
        <button className="btn" disabled={busy} onClick={() => {
          setBusy(true);
          void api.CaptureSchemaSnapshot(session.id, '')
            .then((meta) => { onNotice(`Snapshot "${meta.name}" captured (${meta.tableCount} tables).`); refresh(); })
            .catch((e) => onError(errorMessage(e)))
            .finally(() => setBusy(false));
        }}><Icon name="camera" size={14} /> Capture snapshot now</button>
        <button className="btn" onClick={onClose}>Close</button>
      </>
    )}>
      <p className="hint">
        Snapshots are schema checkpoints for this connection (also captured
        automatically before a designer apply when that option is on). Diff two
        snapshots or generate a migration from the Compare tab.
      </p>
      {snapshots.length === 0 && <p className="hint">No snapshots yet for this connection.</p>}
      {snapshots.map((s) => (
        <div key={s.id} className="profile-row">
          <div className="profile-main">
            <span>{s.name}</span>
            <span className="hint">{s.createdAt} · {s.tableCount} tables · {s.columnCount} columns · {s.hash.slice(0, 12)}</span>
          </div>
        </div>
      ))}
    </ModalShell>
  );
}
