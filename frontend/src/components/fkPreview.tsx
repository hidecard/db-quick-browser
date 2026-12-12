// Inline FK hover preview: hovering or focusing a foreign-key cell
// shows a small popover with the parent row's key columns (PK plus
// name/email/title-like columns) without navigating away. The parent
// row is fetched with one structured FetchPage call (pageSize 2, eq
// filter — the same read path FK jump navigation uses), debounced
// ~250ms and cached per session+table+column+value so sweeping the
// mouse across the grid cannot storm the backend. Clicking the jump
// button still navigates; Esc closes the popover.
import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import { Icon } from './Icon';
import { api, errorMessage, type Cell, type ColumnInfo, type FKInfo, type Page } from '../lib/api';

const cache = new Map<string, Promise<Page>>();

function fetchParent(sessionId: string, fk: FKInfo, value: string): Promise<Page> {
  const key = `${sessionId}|${fk.toTable}|${fk.toColumn}|${value}`;
  let hit = cache.get(key);
  if (!hit) {
    hit = api.FetchPage(sessionId, {
      table: fk.toTable, page: 1, pageSize: 2, sortColumn: '', sortDesc: false,
      search: '', filters: [{ column: fk.toColumn, operator: 'eq', value }],
    });
    // Do not cache failures — a retry on next hover may succeed.
    hit.catch(() => cache.delete(key));
    cache.set(key, hit);
    if (cache.size > 200) {
      const oldest = cache.keys().next().value;
      if (oldest) cache.delete(oldest);
    }
  }
  return hit;
}

/** PK columns first, then human-identity columns, then the rest. */
export function previewColumns(columns: ColumnInfo[]): ColumnInfo[] {
  const identity = /^(name|full_name|title|label|email|username|code|slug|phone|city|status)$/i;
  const picked: ColumnInfo[] = [];
  const add = (c: ColumnInfo) => { if (!picked.includes(c) && picked.length < 6) picked.push(c); };
  columns.filter((c) => c.pk).forEach(add);
  columns.filter((c) => identity.test(c.name)).forEach(add);
  columns.forEach(add);
  return picked;
}

interface PreviewState {
  loading: boolean;
  error: string;
  page: Page | null;
}

export function FkPreview({
  sessionId, fk, value, children,
}: {
  sessionId: string;
  fk: FKInfo;
  value: string;
  children: ReactNode;
}) {
  const [open, setOpen] = useState(false);
  const [state, setState] = useState<PreviewState>({ loading: false, error: '', page: null });
  const [pos, setPos] = useState<{ left: number; top: number }>({ left: 0, top: 0 });
  const anchorRef = useRef<HTMLSpanElement | null>(null);
  const showTimer = useRef<number | undefined>(undefined);
  const hideTimer = useRef<number | undefined>(undefined);
  const popId = useRef(`fk-pop-${Math.random().toString(36).slice(2, 9)}`).current;

  const hide = useCallback(() => {
    window.clearTimeout(showTimer.current);
    setOpen(false);
  }, []);

  const scheduleShow = useCallback(() => {
    window.clearTimeout(hideTimer.current);
    window.clearTimeout(showTimer.current);
    showTimer.current = window.setTimeout(() => {
      const rect = anchorRef.current?.getBoundingClientRect();
      if (rect) {
        const width = 300;
        const left = Math.max(8, Math.min(rect.left, window.innerWidth - width - 8));
        const below = rect.bottom + 6;
        const top = below + 190 > window.innerHeight && rect.top > 200
          ? rect.top - 196
          : below;
        setPos({ left, top: Math.max(8, top) });
      }
      setOpen(true);
      setState((cur) => ({ ...cur, loading: true, error: '' }));
      void fetchParent(sessionId, fk, value)
        .then((page) => setState({ loading: false, error: '', page }))
        .catch((e) => setState({ loading: false, error: errorMessage(e), page: null }));
    }, 250);
  }, [sessionId, fk, value]);

  const scheduleHide = useCallback(() => {
    window.clearTimeout(showTimer.current);
    hideTimer.current = window.setTimeout(() => setOpen(false), 180);
  }, []);

  useEffect(() => () => {
    window.clearTimeout(showTimer.current);
    window.clearTimeout(hideTimer.current);
  }, []);

  useEffect(() => {
    if (!open) return undefined;
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') hide(); };
    const onScroll = () => hide();
    document.addEventListener('keydown', onKey, true);
    window.addEventListener('scroll', onScroll, true);
    return () => {
      document.removeEventListener('keydown', onKey, true);
      window.removeEventListener('scroll', onScroll, true);
    };
  }, [open, hide]);

  const row: Cell[] | undefined = state.page?.rows[0];
  const cols = state.page ? previewColumns(state.page.columns) : [];

  return (
    <span
      ref={anchorRef}
      className="fk-preview-anchor"
      onMouseEnter={scheduleShow}
      onMouseLeave={scheduleHide}
      onFocus={scheduleShow}
      onBlur={scheduleHide}
      aria-describedby={open ? popId : undefined}
    >
      {children}
      {open && (
        <span
          id={popId}
          role="tooltip"
          className="fk-popover"
          style={{ left: pos.left, top: pos.top }}
          onMouseEnter={() => window.clearTimeout(hideTimer.current)}
          onMouseLeave={scheduleHide}
        >
          <span className="fk-pop-head">
            <Icon name="link" size={13} /> {fk.toTable}
            <span className="meta"> where {fk.toColumn} = {value}</span>
          </span>
          {state.loading && <span className="fk-pop-note" role="status">Loading parent row…</span>}
          {!state.loading && state.error && (
            <span className="fk-pop-note fk-pop-error">Preview failed: {state.error}</span>
          )}
          {!state.loading && !state.error && state.page && !row && (
            <span className="fk-pop-note">No matching row in {fk.toTable} (orphan reference).</span>
          )}
          {!state.loading && row && state.page && (
            <>
              <span className="fk-pop-rows">
                {cols.map((col) => {
                  const idx = state.page?.columns.findIndex((c) => c.name === col.name) ?? -1;
                  const cell = idx >= 0 ? row[idx] : undefined;
                  return (
                    <span className="fk-pop-row" key={col.name}>
                      <span className="fk-pop-col">
                        {col.name}{col.pk ? <> <Icon name="key" size={11} /></> : ''}
                      </span>
                      <span className="fk-pop-val">
                        {!cell || cell.kind === 'null'
                          ? <span className="null">NULL</span>
                          : (cell.preview ?? cell.value)}
                      </span>
                    </span>
                  );
                })}
              </span>
              {(state.page.rows.length > 1 || state.page.hasMore) && (
                <span className="fk-pop-note">More than one matching row — showing the first.</span>
              )}
              <span className="fk-pop-note">Click the arrow to open {fk.toTable}. Esc closes.</span>
            </>
          )}
        </span>
      )}
    </span>
  );
}
