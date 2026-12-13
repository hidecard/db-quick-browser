// Explore section list shared by App (palette/sidebar) and the lazy
// Explore view, so the palette does not pull the whole Explore chunk.
import type { IconName } from './Icon';

export const EXPLORE_SECTIONS: [string, string, IconName][] = [
  ['search', 'Global search', 'search'],
  ['quality', 'Data quality', 'check'],
  ['docs', 'Schema docs', 'file'],
  ['notebook', 'Notebook', 'notebook'],
  ['format', 'Format & lint', 'sparkles'],
  ['geo', 'Geo map', 'map'],
  ['vector', 'Vector search', 'compass'],
  ['git', 'Git sync', 'git'],
  ['redis', 'Redis', 'layers'],
  ['mongo', 'MongoDB', 'leaf'],
  ['files', 'Data files', 'package'],
  ['perf', 'Performance', 'chart-line'],
  ['users', 'Users & grants', 'users'],
  ['querydiff', 'Query diff', 'compare'],
  ['crossdb', 'Cross-database', 'layers'],
];
