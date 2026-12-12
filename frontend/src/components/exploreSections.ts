// Explore section list shared by App (palette/sidebar) and the lazy
// Explore view, so the palette does not pull the whole Explore chunk.
export const EXPLORE_SECTIONS: [string, string][] = [
  ['search', '🔍 Global search'],
  ['quality', '✓ Data quality'],
  ['docs', '📄 Schema docs'],
  ['notebook', '📓 Notebook'],
  ['format', '✨ Format & lint'],
  ['geo', '🗺 Geo map'],
  ['vector', '🧭 Vector search'],
  ['git', '🔀 Git sync'],
  ['redis', '🟥 Redis'],
  ['mongo', '🍃 MongoDB'],
  ['files', '📦 Data files'],
  ['perf', '📈 Performance'],
  ['users', '👥 Users & grants'],
];
