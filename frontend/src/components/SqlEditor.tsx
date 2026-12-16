// CodeMirror 6 SQL editor: dialect by driver, schema autocomplete,
// Ctrl+Enter run, selection/cursor access for run-selected /
// run-statement-under-cursor. Theme follows app CSS variables via
// [data-theme] on <html> (dark prop drives the CM theme facet).
import { forwardRef, useEffect, useImperativeHandle, useRef } from 'react';
import { EditorState, Compartment, type Extension } from '@codemirror/state';
import { EditorView, keymap, lineNumbers, highlightActiveLine, drawSelection } from '@codemirror/view';
import {
  defaultKeymap, history, historyKeymap, indentWithTab, toggleComment,
} from '@codemirror/commands';
import { sql, SQLite, MySQL, PostgreSQL, type SQLNamespace } from '@codemirror/lang-sql';
import {
  autocompletion, completionKeymap, closeBrackets, closeBracketsKeymap,
  type CompletionContext, type CompletionResult,
} from '@codemirror/autocomplete';
import {
  bracketMatching, codeFolding, foldGutter, foldKeymap, indentOnInput,
  syntaxHighlighting, HighlightStyle,
} from '@codemirror/language';
import { search, searchKeymap, highlightSelectionMatches } from '@codemirror/search';
import { tags } from '@lezer/highlight';
// Vim keybindings load on demand (Settings toggle) to keep the
// initial bundle lean.

export interface SqlEditorHandle {
  /** Selected text, or '' when nothing is selected. */
  getSelection(): string;
  /** Full document + cursor as JS string index (UTF-16 code units). */
  getCursor(): { doc: string; index: number };
  focus(): void;
  insertAtCursor(text: string): void;
}

/** Convert a rune (code point) offset from the Go backend to a JS string
 *  index. Go offsets count runes; JS indices count UTF-16 code units, so
 *  astral characters (emoji) count 1 rune but 2 JS units. */
export function runeOffsetToJsIndex(text: string, runeOffset: number): number {
  let runes = 0;
  let idx = 0;
  for (const ch of text) {
    if (runes >= runeOffset) break;
    runes += 1;
    idx += ch.length;
  }
  return idx;
}

/** Convert a JS string index to a rune offset (for comparing the cursor
 *  against backend SplitSQL spans). */
export function jsIndexToRuneOffset(text: string, jsIndex: number): number {
  return [...text.slice(0, jsIndex)].length;
}

function sqlExtension(driver: string, schema: Record<string, string[]>, tables: string[]) {
  // Tables without described columns still complete by name.
  const merged: Record<string, string[]> = {};
  for (const t of tables) merged[t] = schema[t] ?? [];
  Object.assign(merged, schema);
  return sql({
    dialect: dialectFor(driver),
    schema: merged as SQLNamespace,
    tables: tables.map((label) => ({ label, type: 'type' })),
  });
}

/** Common SQL functions offered by autocomplete alongside schema
 *  tables/columns (Studio Phase 3). Detail text only — inserting a
 *  function name never runs anything. */
const SQL_FUNCTIONS = [
  'COUNT', 'SUM', 'AVG', 'MIN', 'MAX', 'COALESCE', 'NULLIF', 'CASE',
  'CAST', 'LOWER', 'UPPER', 'LENGTH', 'TRIM', 'SUBSTRING', 'REPLACE',
  'ROUND', 'ABS', 'NOW', 'CURRENT_DATE', 'CURRENT_TIMESTAMP', 'DATE',
  'EXTRACT', 'ROW_NUMBER', 'RANK', 'DENSE_RANK', 'LAG', 'LEAD',
  'STRING_AGG', 'GROUP_CONCAT', 'JSON_EXTRACT', 'EXISTS',
];

function functionCompletions(context: CompletionContext): CompletionResult | null {
  const word = context.matchBefore(/[A-Za-z_]\w*/);
  if (!word || (word.from === word.to && !context.explicit)) return null;
  return {
    from: word.from,
    options: SQL_FUNCTIONS.map((name) => ({
      label: name, type: 'function', detail: 'function', apply: `${name}(`,
    })),
    validFor: /^\w*$/,
  };
}

function dialectFor(driver: string) {
  if (driver === 'mysql') return MySQL;
  if (driver === 'postgres') return PostgreSQL;
  return SQLite;
}

const highlight = HighlightStyle.define([
  { tag: tags.keyword, color: 'var(--cm-keyword)', fontWeight: '600' },
  { tag: [tags.string, tags.special(tags.string)], color: 'var(--cm-string)' },
  { tag: tags.number, color: 'var(--cm-number)' },
  { tag: tags.comment, color: 'var(--muted)', fontStyle: 'italic' },
  { tag: [tags.typeName, tags.className], color: 'var(--cm-type)' },
  { tag: tags.operator, color: 'var(--cm-operator)' },
  { tag: tags.punctuation, color: 'var(--muted)' },
]);

function themeExt(dark: boolean): Extension {
  return EditorView.theme(
    {
      '&': {
        backgroundColor: 'var(--editor-bg)',
        color: 'var(--text)',
        border: '1px solid var(--border)',
        borderRadius: '10px',
        fontSize: '13.5px',
      },
      '&.cm-focused': { outline: '1px solid var(--accent)' },
      '.cm-content': {
        fontFamily: 'ui-monospace, Consolas, monospace',
        lineHeight: '1.65',
        padding: '10px 0',
        caretColor: 'var(--accent-bright)',
      },
      '.cm-gutters': {
        backgroundColor: 'var(--editor-bg)',
        color: 'var(--muted)',
        border: 'none',
        borderRadius: '10px 0 0 10px',
      },
      '.cm-activeLine': { backgroundColor: 'var(--editor-active)' },
      '.cm-activeLineGutter': { backgroundColor: 'var(--editor-active)' },
      '.cm-selectionBackground, &.cm-focused .cm-selectionBackground': {
        backgroundColor: 'var(--editor-selection) !important',
      },
      '.cm-cursor': { borderLeftColor: 'var(--accent-bright)' },
      '.cm-tooltip': {
        backgroundColor: 'var(--surface)',
        border: '1px solid var(--border)',
        color: 'var(--text)',
        borderRadius: '8px',
      },
      '.cm-tooltip-autocomplete > ul > li[aria-selected]': {
        backgroundColor: 'var(--accent)',
        color: '#fff',
      },
      '.cm-searchMatch': { backgroundColor: 'var(--editor-selection)' },
    },
    { dark },
  );
}

export interface SqlEditorProps {
  value: string;
  onChange(value: string): void;
  onRun(): void; // Ctrl+Enter
  driver: string;
  dark: boolean;
  /** table -> column names, for schema-aware autocomplete */
  schema: Record<string, string[]>;
  tables: string[];
  vimMode?: boolean;
}

const SqlEditor = forwardRef<SqlEditorHandle, SqlEditorProps>(function SqlEditor(
  { value, onChange, onRun, driver, dark, schema, tables, vimMode },
  ref,
) {
  const hostRef = useRef<HTMLDivElement | null>(null);
  const viewRef = useRef<EditorView | null>(null);
  const langCompartment = useRef(new Compartment());
  const themeCompartment = useRef(new Compartment());
  const vimCompartment = useRef(new Compartment());
  // Latest callbacks/props for extensions created once.
  const cbRef = useRef({ onChange, onRun });
  cbRef.current = { onChange, onRun };
  const schemaKey = JSON.stringify(schema) + '|' + tables.join(',') + '|' + driver;

  useImperativeHandle(ref, () => ({
    getSelection() {
      const view = viewRef.current;
      if (!view) return '';
      const sel = view.state.selection.main;
      return sel.empty ? '' : view.state.sliceDoc(sel.from, sel.to);
    },
    getCursor() {
      const view = viewRef.current;
      if (!view) return { doc: value, index: value.length };
      return { doc: view.state.doc.toString(), index: view.state.selection.main.head };
    },
    focus() {
      viewRef.current?.focus();
    },
    insertAtCursor(text: string) {
      const view = viewRef.current;
      if (!view) return;
      const sel = view.state.selection.main;
      view.dispatch({
        changes: { from: sel.from, to: sel.to, insert: text },
        selection: { anchor: sel.from + text.length },
      });
      view.focus();
    },
  }));

  // Create the view once.
  useEffect(() => {
    if (!hostRef.current) return;
    const state = EditorState.create({
      doc: value,
      extensions: [
        lineNumbers(),
        foldGutter(),
        codeFolding(),
        search({ top: true }),
        EditorState.languageData.of(() => [{ autocomplete: functionCompletions }]),
        history(),
        drawSelection(),
        highlightActiveLine(),
        bracketMatching(),
        closeBrackets(),
        indentOnInput(),
        autocompletion(),
        highlightSelectionMatches(),
        syntaxHighlighting(highlight),
        keymap.of([
          {
            key: 'Mod-Enter',
            run: () => {
              cbRef.current.onRun();
              return true;
            },
          },
          { key: 'Mod-/', run: toggleComment },
          ...foldKeymap,
          ...closeBracketsKeymap,
          ...defaultKeymap,
          ...historyKeymap,
          ...completionKeymap,
          ...searchKeymap,
          indentWithTab,
        ]),
        langCompartment.current.of(
          sqlExtension(driver, schema, tables),
        ),
        themeCompartment.current.of(themeExt(dark)),
        vimCompartment.current.of([]),
        EditorView.updateListener.of((u) => {
          if (u.docChanged) cbRef.current.onChange(u.state.doc.toString());
        }),
        EditorView.lineWrapping,
        EditorView.contentAttributes.of({ 'aria-label': 'SQL editor' }),
      ],
    });
    const view = new EditorView({ state, parent: hostRef.current });
    viewRef.current = view;
    // Workspace stays mounted hidden; re-measure when it becomes visible
    // so gutters/line heights are correct after the tab switch.
    const io = new IntersectionObserver((entries) => {
      if (entries.some((e) => e.isIntersecting)) view.requestMeasure();
    });
    io.observe(hostRef.current);
    return () => {
      io.disconnect();
      view.destroy();
      viewRef.current = null;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Sync external value (tab switch / history insert) without cursor jumps:
  // only dispatch when the doc actually differs, and clamp the selection.
  useEffect(() => {
    const view = viewRef.current;
    if (!view) return;
    const current = view.state.doc.toString();
    if (current === value) return;
    const sel = view.state.selection.main;
    view.dispatch({
      changes: { from: 0, to: current.length, insert: value },
      selection: {
        anchor: Math.min(sel.anchor, value.length),
        head: Math.min(sel.head, value.length),
      },
    });
  }, [value]);

  // Reconfigure dialect/schema when driver or known schema changes.
  useEffect(() => {
    const view = viewRef.current;
    if (!view) return;
    view.dispatch({
      effects: langCompartment.current.reconfigure(
        sqlExtension(driver, schema, tables),
      ),
    });
    // schemaKey captures schema+tables+driver
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [schemaKey]);

  useEffect(() => {
    const view = viewRef.current;
    if (!view) return;
    view.dispatch({ effects: themeCompartment.current.reconfigure(themeExt(dark)) });
  }, [dark]);

  useEffect(() => {
    const view = viewRef.current;
    if (!view) return;
    if (!vimMode) {
      view.dispatch({ effects: vimCompartment.current.reconfigure([]) });
      return undefined;
    }
    let alive = true;
    void import('@replit/codemirror-vim').then((m) => {
      if (alive && viewRef.current) {
        viewRef.current.dispatch({
          effects: vimCompartment.current.reconfigure(m.vim()),
        });
      }
    }).catch(() => { /* vim is optional; editor keeps working */ });
    return () => { alive = false; };
  }, [vimMode]);

  return <div ref={hostRef} className="cm-host" />;
});

export default SqlEditor;
