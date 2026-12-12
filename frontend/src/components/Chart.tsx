// Hand-rolled SVG bar/line chart for query results with a numeric column.
// Download as SVG, or PNG via canvas serialization of the SVG.
import { useMemo, useRef, useState } from 'react';
import { Icon } from './Icon';
import type { Cell } from '../lib/api';

export function numericColumns(columns: string[], rows: Cell[][]): number[] {
  const out: number[] = [];
  columns.forEach((_, j) => {
    let numeric = 0;
    let seen = 0;
    for (const row of rows) {
      const c = row[j];
      if (!c || c.kind === 'null') continue;
      seen += 1;
      if (['int', 'float', 'decimal'].includes(c.kind) || (c.value.trim() !== '' && !Number.isNaN(Number(c.value)))) numeric += 1;
    }
    if (seen > 0 && numeric === seen) out.push(j);
  });
  return out;
}

const W = 720;
const H = 320;
const PAD = { l: 64, r: 16, t: 16, b: 44 };

export function ResultChart({ columns, rows, initialKind = 'bar' }: { columns: string[]; rows: Cell[][]; initialKind?: 'bar' | 'line' }) {
  const numeric = useMemo(() => numericColumns(columns, rows), [columns, rows]);
  const [kind, setKind] = useState<'bar' | 'line'>(initialKind);
  const [xIdx, setXIdx] = useState(0);
  const [yIdx, setYIdx] = useState<number | null>(null);
  const svgRef = useRef<SVGSVGElement | null>(null);
  const y = yIdx !== null && numeric.includes(yIdx) ? yIdx : numeric[0];
  const x = xIdx < columns.length && xIdx !== y ? xIdx : columns.findIndex((_, j) => j !== y);

  if (numeric.length === 0 || rows.length === 0) {
    return <p className="hint">Chart needs at least one numeric column.</p>;
  }

  const points = rows.slice(0, 200).map((row) => ({
    label: x >= 0 ? row[x]?.value ?? '' : '',
    value: Number(row[y]?.value ?? 0) || 0,
  }));
  const max = Math.max(0, ...points.map((p) => p.value));
  const min = Math.min(0, ...points.map((p) => p.value));
  const span = max - min || 1;
  const iw = W - PAD.l - PAD.r;
  const ih = H - PAD.t - PAD.b;
  const yPos = (v: number) => PAD.t + ih - ((v - min) / span) * ih;
  const xPos = (i: number) => PAD.l + (points.length <= 1 ? iw / 2 : (i / (points.length - 1)) * iw);
  const barW = Math.max(2, (iw / Math.max(points.length, 1)) * 0.7);
  const ticks = [0, 0.25, 0.5, 0.75, 1].map((f) => min + span * f);
  const fmt = (v: number) => (Math.abs(v) >= 1000 ? v.toLocaleString(undefined, { maximumFractionDigits: 0 }) : String(Math.round(v * 100) / 100));

  const download = (blob: Blob, name: string) => {
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = name;
    a.click();
    window.setTimeout(() => URL.revokeObjectURL(url), 2000);
  };

  const serializedSvg = (): string | null => {
    const node = svgRef.current;
    if (!node) return null;
    const clone = node.cloneNode(true) as SVGSVGElement;
    clone.setAttribute('xmlns', 'http://www.w3.org/2000/svg');
    // Inline computed colors: CSS vars don't travel into a saved file.
    const style = getComputedStyle(document.documentElement);
    const bg = style.getPropertyValue('--surface').trim() || '#131922';
    const text = style.getPropertyValue('--muted').trim() || '#7d8ea3';
    const accent = style.getPropertyValue('--accent-bright').trim() || '#5eead4';
    let markup = new XMLSerializer().serializeToString(clone);
    markup = markup
      .replace(/var\(--surface\)/g, bg)
      .replace(/var\(--muted\)/g, text)
      .replace(/var\(--accent-bright\)/g, accent)
      .replace(/var\(--border\)/g, text);
    return markup;
  };

  const downloadSvg = () => {
    const markup = serializedSvg();
    if (markup) download(new Blob([markup], { type: 'image/svg+xml' }), 'chart.svg');
  };

  const downloadPng = () => {
    const markup = serializedSvg();
    if (!markup) return;
    const img = new Image();
    const url = URL.createObjectURL(new Blob([markup], { type: 'image/svg+xml;charset=utf-8' }));
    img.onload = () => {
      const canvas = document.createElement('canvas');
      canvas.width = W * 2;
      canvas.height = H * 2;
      const ctx = canvas.getContext('2d');
      if (!ctx) { downloadSvg(); return; }
      ctx.drawImage(img, 0, 0, canvas.width, canvas.height);
      URL.revokeObjectURL(url);
      canvas.toBlob((blob) => {
        if (blob) download(blob, 'chart.png');
        else downloadSvg(); // fallback
      }, 'image/png');
    };
    img.onerror = () => { URL.revokeObjectURL(url); downloadSvg(); };
    img.src = url;
  };

  return (
    <div className="chart-box">
      <div className="toolbar" style={{ marginBottom: 8 }}>
        <button className={kind === 'bar' ? 'btn small primary' : 'btn small'} onClick={() => setKind('bar')}>Bar</button>
        <button className={kind === 'line' ? 'btn small primary' : 'btn small'} onClick={() => setKind('line')}>Line</button>
        <label className="meta">X
          <select className="pagesize" value={x} onChange={(e) => setXIdx(Number(e.target.value))}>
            {columns.map((c, j) => <option key={c + j} value={j}>{c}</option>)}
          </select>
        </label>
        <label className="meta">Y
          <select className="pagesize" value={y} onChange={(e) => setYIdx(Number(e.target.value))}>
            {numeric.map((j) => <option key={j} value={j}>{columns[j]}</option>)}
          </select>
        </label>
        <span className="sp" />
        <button className="btn small" onClick={downloadSvg}><Icon name="download" size={15} /> SVG</button>
        <button className="btn small" onClick={downloadPng}><Icon name="download" size={15} /> PNG</button>
      </div>
      <svg ref={svgRef} viewBox={`0 0 ${W} ${H}`} className="chart-svg" role="img"
        aria-label={`${kind} chart of ${columns[y]} by ${x >= 0 ? columns[x] : 'row'}`}>
        <rect x={0} y={0} width={W} height={H} fill="var(--surface)" />
        {ticks.map((t, i) => (
          <g key={i}>
            <line x1={PAD.l} x2={W - PAD.r} y1={yPos(t)} y2={yPos(t)} stroke="var(--border)" strokeWidth={t === 0 ? 1.5 : 0.5} />
            <text x={PAD.l - 8} y={yPos(t) + 4} textAnchor="end" fontSize={11} fill="var(--muted)">{fmt(t)}</text>
          </g>
        ))}
        {kind === 'bar'
          ? points.map((p, i) => {
              const cx = PAD.l + ((i + 0.5) / points.length) * iw;
              const top = yPos(Math.max(p.value, 0));
              const bottom = yPos(Math.min(p.value, 0));
              return (
                <rect key={i} x={cx - barW / 2} y={top} width={barW} height={Math.max(1, bottom - top)}
                  fill="var(--accent-bright)" rx={2}>
                  <title>{p.label}: {fmt(p.value)}</title>
                </rect>
              );
            })
          : (
            <>
              <polyline
                fill="none" stroke="var(--accent-bright)" strokeWidth={2}
                points={points.map((p, i) => `${xPos(i)},${yPos(p.value)}`).join(' ')}
              />
              {points.map((p, i) => (
                <circle key={i} cx={xPos(i)} cy={yPos(p.value)} r={3} fill="var(--accent-bright)">
                  <title>{p.label}: {fmt(p.value)}</title>
                </circle>
              ))}
            </>
          )}
        {points.map((p, i) => {
          if (points.length > 12 && i % Math.ceil(points.length / 12) !== 0) return null;
          const cx = kind === 'bar' ? PAD.l + ((i + 0.5) / points.length) * iw : xPos(i);
          return (
            <text key={i} x={cx} y={H - PAD.b + 16} textAnchor="middle" fontSize={11} fill="var(--muted)">
              {p.label.length > 12 ? p.label.slice(0, 11) + '…' : p.label}
            </text>
          );
        })}
        <text x={PAD.l} y={H - 6} fontSize={11} fill="var(--muted)">
          {x >= 0 ? columns[x] : ''} <Icon name="arrow-right" size={13} /> {columns[y]}{rows.length > 200 ? ' · first 200 rows' : ''}
        </text>
      </svg>
    </div>
  );
}
