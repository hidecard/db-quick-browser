import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

export default defineConfig({
  plugins: [react()],
  build: {
    // Wails webviews are modern (WebView2 / WebKitGTK 4.1 /
    // current WKWebView), so skip down-level transpilation.
    target: 'es2022',
    rollupOptions: {
      output: {
        // Split stable vendor code out of the app chunk so the
        // webview parses it as separate, cacheable units instead
        // of one ~830 kB entry. (Vim mode is already a dynamic
        // import and lands in its own chunk automatically.)
        manualChunks(id) {
          if (!id.includes('node_modules')) return undefined;
          // Vim mode stays a dynamic-import chunk: forcing it
          // into a manual chunk would load it eagerly.
          if (id.includes('@replit')) return undefined;
          // React Flow (Schema Designer, Studio Phase 4) likewise:
          // it must stay inside the lazy designer chunk, never in
          // an eagerly-loaded vendor chunk. Spike evidence:
          // docs/STUDIO_SPEC.md §7.2.
          if (
            id.includes('@xyflow') || id.includes('zustand') ||
            id.includes('/d3-') || id.includes('classcat')
          ) return undefined;
          if (
            id.includes('@codemirror') || id.includes('@lezer') ||
            id.includes('@marijn') || id.includes('crelt') ||
            id.includes('style-mod') || id.includes('w3c-keyname')
          ) return 'codemirror';
          if (id.includes('react') || id.includes('scheduler')) return 'react';
          return 'vendor';
        },
      },
    },
  },
});
