// Ctrl+K command palette: fuzzy match over tables/views, columns of
// described tables (cache passed in; App describes top table matches on
// demand), saved queries, recent tables and actions.
import { useEffect, useMemo, useRef, useState } from 'react';
import { Icon, type IconName } from './Icon';
import type { SavedQuery, TableInfo } from '../lib/api';

export interface PaletteAction {
  id: string;
  label: string;
  hint: string;
}

interface Item {
  key: string;
  kind: 'table' | 'column' | 'saved' | 'recent' | 'action';
  label: string;
  detail: string;
  score: number;
  table?: string;
  column?: string;
  saved?: SavedQuery;
  pinned?: boolean;
  actionId?: string;
}

/** Subsequence fuzzy score; higher is better, -1 = no match. */
export function fuzzyScore(query: string, text: string): number {
  const q = query.toLowerCase();
  const t = text.toLowerCase();
  if (!q) return 1;
  if (t === q) return 1000;
  if (t.startsWith(q)) return 800 - t.length;
  const idx = t.indexOf(q);
  if (idx >= 0) return 600 - idx * 4 - t.length;
  let ti = 0;
  let score = 0;
  let streak = 0;
  for (const ch of q) {
    const found = t.indexOf(ch, ti);
    if (found < 0) return -1;
    streak = found === ti ? streak + 1 : 0;
    score += 10 + streak * 5 - (found - ti);
    ti = found + 1;
  }
  return score;
}

export function Palette({
  tables, columnsByTable, savedQueries, recentTables, actions,
  onOpenTable, onInsertSaved, onAction, onNeedColumns, onClose,
}: {
  tables: TableInfo[];
  columnsByTable: Record<string, string[]>;
  savedQueries: SavedQuery[];
  recentTables: string[]; // table names for current profile, newest first
  actions: PaletteAction[];
  onOpenTable(table: string): void;
  onInsertSaved(q: SavedQuery): void;
  onAction(id: string): void;
  /** Ask App to describe these tables so their columns become searchable. */
  onNeedColumns(tables: string[]): void;
  onClose(): void;
}) {
  const [query, setQuery] = useState('');
  const [cursor, setCursor] = useState(0);
  const inputRef = useRef<HTMLInputElement | null>(null);
  const listRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    const opener = document.activeElement as HTMLElement | null;
    inputRef.current?.focus();
    return () => opener?.focus?.();
  }, []);

  const items = useMemo<Item[]>(() => {
    const out: Item[] = [];
    const q = query.trim();
    for (const t of tables) {
      const score = fuzzyScore(q, t.name);
      if (score >= 0) {
        out.push({
          key: `t:${t.name}`, kind: 'table', label: t.name,
          detail: t.type === 'view' ? 'view' : `table · ${t.rowEstimate >= 0 ? t.rowEstimate.toLocaleString() + ' rows' : ''}`,
          score: score + 50, table: t.name,
        });
      }
    }
    for (const [table, cols] of Object.entries(columnsByTable)) {
      for (const col of cols) {
        const score = Math.max(fuzzyScore(q, col), fuzzyScore(q, `${table}.${col}`) - 20);
        if (q && score >= 0) {
          out.push({
            key: `c:${table}.${col}`, kind: 'column', label: `${table}.${col}`,
            detail: 'column — open table', score, table, column: col,
          });
        }
      }
    }
    for (const s of savedQueries) {
      const score = Math.max(fuzzyScore(q, s.name), fuzzyScore(q, s.sql) - 100);
      if (score >= 0) {
        out.push({
          key: `s:${s.id}`, kind: 'saved', label: s.name, pinned: s.pinned,
          detail: 'saved query — insert into editor', score: score + 20, saved: s,
        });
      }
    }
    if (!q) {
      recentTables.slice(0, 5).forEach((name, i) => {
        if (tables.some((t) => t.name === name)) {
          out.push({
            key: `r:${name}`, kind: 'recent', label: name,
            detail: 'recent table', score: 900 - i * 10, table: name,
          });
        }
      });
    }
    for (const a of actions) {
      const score = fuzzyScore(q, a.label);
      if (score >= 0) {
        out.push({
          key: `a:${a.id}`, kind: 'action', label: a.label,
          detail: a.hint, score: score + 10, actionId: a.id,
        });
      }
    }
    // Dedupe recent vs table rows for the same table when query is empty.
    const seen = new Set<string>();
    return out
      .sort((a, b) => b.score - a.score)
      .filter((item) => {
        const dedupe = item.kind === 'table' || item.kind === 'recent' ? `tbl:${item.table}` : item.key;
        if (seen.has(dedupe)) return false;
        seen.add(dedupe);
        return true;
      })
      .slice(0, 30);
  }, [query, tables, columnsByTable, savedQueries, recentTables, actions]);

  // Describe top table matches on demand so column search fills in.
  const needKey = items.filter((i) => i.kind === 'table').slice(0, 5)
    .map((i) => i.table).filter((t): t is string => Boolean(t) && !columnsByTable[t as string])
    .join(',');
  useEffect(() => {
    if (needKey) onNeedColumns(needKey.split(','));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [needKey]);

  useEffect(() => { setCursor(0); }, [query]);
  useEffect(() => {
    listRef.current?.querySelector('.palette-item.on')?.scrollIntoView({ block: 'nearest' });
  }, [cursor]);

  const pick = (item: Item | undefined) => {
    if (!item) return;
    if (item.kind === 'saved' && item.saved) onInsertSaved(item.saved);
    else if (item.kind === 'action' && item.actionId) onAction(item.actionId);
    else if (item.table) onOpenTable(item.table);
    onClose();
  };

  const icon = (item: Item): IconName =>
    item.pinned ? 'pin' : item.kind === 'table' ? 'grid' : item.kind === 'column' ? 'table'
      : item.kind === 'saved' ? 'save' : item.kind === 'recent' ? 'history' : 'zap';

  return (
    <div className="modal-backdrop palette-backdrop" onClick={onClose}>
      <div className="palette" role="dialog" aria-modal="true" aria-label="Command palette"
        onClick={(e) => e.stopPropagation()}>
        <input
          ref={inputRef}
          className="palette-input"
          role="combobox" aria-expanded="true" aria-controls="palette-listbox"
          aria-activedescendant={items[cursor] ? `palette-opt-${cursor}` : undefined}
          aria-label="Search tables, columns, saved queries, actions"
          placeholder="Search tables, columns, saved queries, actions…"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'ArrowDown') { e.preventDefault(); setCursor((c) => Math.min(c + 1, items.length - 1)); }
            else if (e.key === 'ArrowUp') { e.preventDefault(); setCursor((c) => Math.max(c - 1, 0)); }
            else if (e.key === 'Enter') { e.preventDefault(); pick(items[cursor]); }
            else if (e.key === 'Home') { e.preventDefault(); setCursor(0); }
            else if (e.key === 'End') { e.preventDefault(); setCursor(Math.max(0, items.length - 1)); }
            else if (e.key === 'Escape') { e.preventDefault(); onClose(); }
          }}
        />
        <div className="palette-list" ref={listRef} role="listbox" id="palette-listbox" aria-label="Results">
          {items.length === 0 && <p className="hint" style={{ padding: 12 }}>No matches.</p>}
          {items.map((item, i) => (
            <div
              key={item.key}
              id={`palette-opt-${i}`} role="option" aria-selected={i === cursor}
              className={i === cursor ? 'palette-item on' : 'palette-item'}
              onMouseEnter={() => setCursor(i)}
              onClick={() => pick(item)}
            >
              <span><Icon name={icon(item)} size={15} /></span>
              <span className="palette-label">{item.label}</span>
              <span className="meta">{item.detail}</span>
            </div>
          ))}
        </div>
        <div className="palette-foot">Arrow keys navigate · Enter open · Esc close</div>
      </div>
    </div>
  );
}
