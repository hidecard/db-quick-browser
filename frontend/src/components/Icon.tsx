// Hand-written inline SVG icon set (24px viewBox, stroke style, currentColor).
// Dependency-free replacement for all emoji/symbol icons in the UI.
import type { ReactNode } from 'react';

export type IconName =
  | 'search' | 'lock' | 'lock-key' | 'sparkles' | 'pin' | 'map-pin' | 'save'
  | 'zap' | 'key' | 'file' | 'gear' | 'compass' | 'bookmark' | 'dot' | 'dna'
  | 'notebook' | 'map' | 'chart-line' | 'chart-bar' | 'users' | 'rocket'
  | 'trash' | 'dice' | 'eye' | 'mask' | 'folder' | 'database' | 'server'
  | 'leaf' | 'layers' | 'window' | 'wave' | 'check' | 'warn' | 'x' | 'info'
  | 'arrow-right' | 'arrow-up' | 'arrow-down' | 'arrow-up-right' | 'download'
  | 'upload' | 'play' | 'stop' | 'refresh' | 'chevron-down' | 'chevron-up'
  | 'chevron-right' | 'chevron-left' | 'plus' | 'minus' | 'link' | 'undo' | 'redo'
  | 'copy' | 'edit' | 'menu' | 'palette' | 'keyboard' | 'package' | 'clock'
  | 'history' | 'grid' | 'hexagon' | 'compare' | 'sliders' | 'git' | 'shuffle'
  | 'calendar-clock' | 'tools' | 'table' | 'code' | 'home'
  | 'bell' | 'gauge' | 'flask' | 'archive' | 'activity' | 'branch' | 'camera'
  | 'shield' | 'panel-right' | 'panel-bottom' | 'star' | 'sun' | 'moon';

const P: Record<IconName, ReactNode> = {
  home: <><path d="m3 11 9-8 9 8" /><path d="M5 9.5V21h14V9.5" /><path d="M9.5 21v-6h5v6" /></>,
  search: <><circle cx="11" cy="11" r="7" /><path d="m21 21-4.3-4.3" /></>,
  lock: <><rect x="4" y="11" width="16" height="10" rx="2" /><path d="M8 11V7a4 4 0 0 1 8 0v4" /></>,
  'lock-key': <><rect x="4" y="11" width="16" height="10" rx="2" /><path d="M8 11V7a4 4 0 0 1 8 0v4" /><circle cx="12" cy="16" r="1.6" /></>,
  sparkles: <><path d="M12 3l1.9 5.1L19 10l-5.1 1.9L12 17l-1.9-5.1L5 10l5.1-1.9z" /><path d="M19 15l.8 2.2L22 18l-2.2.8L19 21l-.8-2.2L16 18l2.2-.8z" /></>,
  pin: <><path d="M12 17v5" /><path d="M9 3h6l-1 7 3 3H7l3-3z" /></>,
  'map-pin': <><path d="M12 21s-7-5.5-7-11a7 7 0 0 1 14 0c0 5.5-7 11-7 11z" /><circle cx="12" cy="10" r="2.6" /></>,
  save: <><path d="M5 3h12l4 4v14H5z" /><path d="M8 3v5h8V3M8 21v-7h8v7" /></>,
  zap: <path d="M13 2 4 14h6l-1 8 9-12h-6z" />,
  key: <><circle cx="8" cy="15" r="4.5" /><path d="m11.2 11.8 8.3-8.3M17 6l3 3M14 9l2.5 2.5" /></>,
  file: <><path d="M6 2h8l5 5v15H6z" /><path d="M14 2v5h5" /></>,
  gear: <><circle cx="12" cy="12" r="3.2" /><path d="M12 2v3M12 19v3M2 12h3M19 12h3M4.9 4.9l2.2 2.2M16.9 16.9l2.2 2.2M19.1 4.9l-2.2 2.2M7.1 16.9l-2.2 2.2" /></>,
  compass: <><circle cx="12" cy="12" r="9.5" /><path d="m15.5 8.5-2 5-5 2 2-5z" /></>,
  bookmark: <path d="M6 3h12v18l-6-4.5L6 21z" />,
  dot: <circle cx="12" cy="12" r="6" fill="currentColor" stroke="none" />,
  dna: <><path d="M7 3c0 6 10 6 10 12M17 3c0 6-10 6-10 12M7 21c0-2 .8-3.4 2-4.5M17 21c0-2-.8-3.4-2-4.5M8.5 6h7M8.5 18h7M10 12h4" /></>,
  notebook: <><path d="M5 3h14v18H5z" /><path d="M9 3v18M5 8H3M5 13H3M5 18H3" /></>,
  map: <><path d="m3 6 6-2 6 2 6-2v14l-6 2-6-2-6 2z" /><path d="M9 4v14M15 6v14" /></>,
  'chart-line': <><path d="M3 3v18h18" /><path d="m7 14 4-4 3 3 5-6" /></>,
  'chart-bar': <><path d="M3 3v18h18" /><path d="M8 17v-6M13 17V7M18 17v-9" /></>,
  users: <><circle cx="9" cy="8" r="3.5" /><path d="M2.5 20c.8-3.2 3.4-5 6.5-5s5.7 1.8 6.5 5M16 5.2a3.5 3.5 0 0 1 0 5.9M17.8 15.4c2 .7 3.3 2.2 3.8 4.6" /></>,
  rocket: <><path d="M12 15c5-4 7-9 7-13-4 0-9 2-13 7l-2 6 6-2z" /><circle cx="14.5" cy="9.5" r="1.8" /><path d="M5 15c-1.5.5-2.5 2-3 5 3-.5 4.5-1.5 5-3" /></>,
  trash: <><path d="M4 7h16M9 7V3h6v4M6 7l1 14h10l1-14M10 11v6M14 11v6" /></>,
  dice: <><rect x="3" y="3" width="18" height="18" rx="4" /><circle cx="8" cy="8" r="1.4" fill="currentColor" stroke="none" /><circle cx="16" cy="8" r="1.4" fill="currentColor" stroke="none" /><circle cx="12" cy="12" r="1.4" fill="currentColor" stroke="none" /><circle cx="8" cy="16" r="1.4" fill="currentColor" stroke="none" /><circle cx="16" cy="16" r="1.4" fill="currentColor" stroke="none" /></>,
  eye: <><path d="M2 12s3.5-6.5 10-6.5S22 12 22 12s-3.5 6.5-10 6.5S2 12 2 12z" /><circle cx="12" cy="12" r="3" /></>,
  mask: <><path d="M3 5c6 2 12 2 18 0v6c0 5-4 8-9 8s-9-3-9-8z" /><circle cx="8.5" cy="11" r="1.3" fill="currentColor" stroke="none" /><circle cx="15.5" cy="11" r="1.3" fill="currentColor" stroke="none" /></>,
  folder: <path d="M3 5a2 2 0 0 1 2-2h4l2 3h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z" />,
  database: <><ellipse cx="12" cy="5.5" rx="7.5" ry="3" /><path d="M4.5 5.5v13c0 1.7 3.4 3 7.5 3s7.5-1.3 7.5-3v-13" /><path d="M4.5 12c0 1.7 3.4 3 7.5 3s7.5-1.3 7.5-3" /></>,
  server: <><rect x="3" y="4" width="18" height="7" rx="2" /><rect x="3" y="13" width="18" height="7" rx="2" /><circle cx="7" cy="7.5" r="1.2" fill="currentColor" stroke="none" /><circle cx="7" cy="16.5" r="1.2" fill="currentColor" stroke="none" /></>,
  leaf: <><path d="M5 19C5 10 11 4 20 4c0 9-6 15-15 15z" /><path d="M5 19c3-6 7-10 12-12" /></>,
  layers: <><path d="m12 3 9 5-9 5-9-5z" /><path d="m3 13 9 5 9-5" /></>,
  window: <><rect x="3" y="4" width="18" height="16" rx="2" /><path d="M3 12h18M12 4v16" /></>,
  wave: <><path d="M2 8c2.5-2.5 5-2.5 7.5 0s5 2.5 7.5 0 4-2 5-1" /><path d="M2 15c2.5-2.5 5-2.5 7.5 0s5 2.5 7.5 0 4-2 5-1" /></>,
  check: <path d="m4 12.5 5 5L20 6.5" />,
  warn: <><path d="M12 3 22 20H2z" /><path d="M12 10v4.5" /><circle cx="12" cy="17.2" r="1.1" fill="currentColor" stroke="none" /></>,
  x: <path d="M5 5l14 14M19 5L5 19" />,
  info: <><circle cx="12" cy="12" r="9.5" /><path d="M12 11v5" /><circle cx="12" cy="7.8" r="1.2" fill="currentColor" stroke="none" /></>,
  'arrow-right': <><path d="M4 12h15M13 5l7 7-7 7" /></>,
  'arrow-up': <><path d="M12 20V5M5 11l7-7 7 7" /></>,
  'arrow-down': <><path d="M12 4v15M5 13l7 7 7-7" /></>,
  'arrow-up-right': <><path d="M6 18 18 6M9 6h9v9" /></>,
  download: <><path d="M12 3v12M6 10l6 6 6-6M4 21h16" /></>,
  upload: <><path d="M12 15V3M6 8l6-6 6 6M4 21h16" /></>,
  play: <path d="M7 4.5v15l13-7.5z" fill="currentColor" stroke="none" />,
  stop: <rect x="6" y="6" width="12" height="12" rx="1.5" fill="currentColor" stroke="none" />,
  refresh: <><path d="M20 12a8 8 0 1 1-2.3-5.6M20 3v5h-5" /></>,
  'chevron-down': <path d="m5 9 7 7 7-7" />,
  'chevron-up': <path d="m5 15 7-7 7 7" />,
  'chevron-right': <path d="m9 5 7 7-7 7" />,
  'chevron-left': <path d="m15 5-7 7 7 7" />,
  plus: <path d="M12 5v14M5 12h14" />,
  minus: <path d="M5 12h14" />,
  link: <><path d="M10 14a5 5 0 0 0 7 0l3-3a5 5 0 0 0-7-7l-1.7 1.7" /><path d="M14 10a5 5 0 0 0-7 0l-3 3a5 5 0 0 0 7 7l1.7-1.7" /></>,
  undo: <><path d="M8 5 4 9l4 4" /><path d="M4 9h10a6 6 0 0 1 0 12h-3" /></>,
  redo: <><path d="m16 5 4 4-4 4" /><path d="M20 9H10a6 6 0 0 0 0 12h3" /></>,
  copy: <><rect x="9" y="9" width="12" height="12" rx="2" /><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" /></>,
  edit: <><path d="M16.5 4.5 19.5 7.5 8 19H5v-3z" /><path d="m14.5 6.5 3 3" /></>,
  menu: <path d="M4 6h16M4 12h16M4 18h16" />,
  palette: <><circle cx="12" cy="12" r="9.5" /><circle cx="7.5" cy="10" r="1.3" fill="currentColor" stroke="none" /><circle cx="12" cy="7" r="1.3" fill="currentColor" stroke="none" /><circle cx="16.5" cy="10" r="1.3" fill="currentColor" stroke="none" /><path d="M12 21.5c4 0 9.5-4.3 9.5-9.5" /></>,
  keyboard: <><rect x="2" y="6" width="20" height="12" rx="2" /><path d="M6 10h.01M10 10h.01M14 10h.01M18 10h.01M7 14h10" /></>,
  package: <><path d="m12 3 9 4.5v9L12 21l-9-4.5v-9z" /><path d="M3 7.5 12 12l9-4.5M12 12v9" /></>,
  clock: <><circle cx="12" cy="12" r="9.5" /><path d="M12 7v5l3.5 2" /></>,
  history: <><path d="M3.5 12a8.5 8.5 0 1 1 2.5 6" /><path d="M3.5 22v-5h5M12 8v4.5l3 1.8" /></>,
  grid: <><rect x="3" y="3" width="18" height="18" rx="2" /><path d="M3 9h18M3 15h18M9 3v18M15 3v18" /></>,
  hexagon: <path d="M12 2.5 21 7.5v9l-9 5-9-5v-9z" />,
  compare: <><path d="M7 4 3 8l4 4M3 8h14M17 12l4 4-4 4M21 16H7" /></>,
  sliders: <><path d="M5 7h9M18 7h1M5 17h3M12 17h7" /><circle cx="16" cy="7" r="2.2" /><circle cx="10" cy="17" r="2.2" /></>,
  git: <><circle cx="6" cy="6" r="2.5" /><circle cx="6" cy="18" r="2.5" /><circle cx="18" cy="8" r="2.5" /><path d="M6 8.5v7M18 10.5c0 4-5 3.5-8.5 5" /></>,
  shuffle: <><path d="M3 7h4l10 10h4M3 17h4l2.5-2.5M13.5 9.5 17 6h4" /><path d="m18 3 3 3-3 3M18 14l3 3-3 3" /></>,
  'calendar-clock': <><rect x="3" y="5" width="18" height="16" rx="2" /><path d="M3 10h18M8 3v4M16 3v4" /><circle cx="15.5" cy="15.5" r="3.5" /><path d="M15.5 13.8v1.7l1.2.8" /></>,
  tools: <><path d="M14.5 6.5a4.5 4.5 0 0 1 5.8-4.3l-3 3 1.2 2.6 2.6-1.2a4.5 4.5 0 0 1-5.9 4.1L7 19.1a2.1 2.1 0 0 1-3-3l8.4-8.2a4.5 4.5 0 0 1 2.1-1.4z" /></>,
  code: <><path d="m8 7-5 5 5 5M16 7l5 5-5 5" /></>,
  bell: <><path d="M6 16v-5a6 6 0 0 1 12 0v5l1.5 3h-15z" /><path d="M10 21a2.2 2.2 0 0 0 4 0" /></>,
  gauge: <><path d="M4 14a8 8 0 1 1 16 0" /><path d="M12 14l4-4" /><path d="M2.5 19h19" /></>,
  flask: <><path d="M10 3h4M10 3v6l-5.5 9.5A2 2 0 0 0 6.2 21h11.6a2 2 0 0 0 1.7-2.5L14 9V3" /><path d="M7.5 15h9" /></>,
  archive: <><rect x="3" y="4" width="18" height="5" rx="1" /><path d="M5 9v10a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V9M10 13h4" /></>,
  activity: <path d="M3 12h4l2.5-6 4 12L16 12h5" />,
  branch: <><circle cx="6" cy="6" r="2.5" /><circle cx="6" cy="18" r="2.5" /><circle cx="18" cy="18" r="2.5" /><path d="M6 8.5v7M18 15.5V12a4 4 0 0 0-4-4H8.5" /></>,
  shield: <><path d="M12 3l7 3v5c0 5-3 8.5-7 10-4-1.5-7-5-7-10V6z" /><path d="m9 12 2 2 4-4" /></>,
  'panel-right': <><rect x="3" y="4" width="18" height="16" rx="2" /><path d="M15 4v16" /></>,
  'panel-bottom': <><rect x="3" y="4" width="18" height="16" rx="2" /><path d="M3 15h18" /></>,
  star: <path d="m12 3.5 2.6 5.3 5.9.9-4.3 4.1 1 5.8-5.2-2.7-5.2 2.7 1-5.8L3.5 9.7l5.9-.9z" />,
  sun: <><circle cx="12" cy="12" r="4" /><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" /></>,
  moon: <path d="M20 14.5A8.5 8.5 0 1 1 9.5 4a7 7 0 0 0 10.5 10.5z" />,
  table: <><rect x="3" y="4" width="18" height="16" rx="2" /><path d="M3 10h18M9 10v10M15 10v10" /></>,
  camera: <><path d="M4 8h3l2-3h6l2 3h3a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V9a1 1 0 0 1 1-1z" /><circle cx="12" cy="14" r="3.5" /></>,
};

export function Icon({ name, size = 16, className = '' }: { name: IconName; size?: number; className?: string }) {
  return (
    <svg className={`icon ${className}`} width={size} height={size} viewBox="0 0 24 24"
      fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"
      aria-hidden="true" focusable="false">{P[name]}</svg>
  );
}

/** Distinct shape + color per driver (replaces animal/leaf emoji). */
export function DriverIcon({ driver, size = 16 }: { driver: string; size?: number }) {
  const map: Record<string, [IconName, string]> = {
    mysql: ['wave', 'drv-mysql'],
    postgres: ['database', 'drv-pg'],
    sqlserver: ['window', 'drv-mssql'],
    oracle: ['database', 'drv-oracle'],
    redis: ['layers', 'drv-redis'],
    mongodb: ['leaf', 'drv-mongo'],
    sqlite: ['database', 'drv-sqlite'],
  };
  const [name, cls] = map[driver] ?? ['database', 'drv-sqlite'];
  return <Icon name={name} size={size} className={cls} />;
}
