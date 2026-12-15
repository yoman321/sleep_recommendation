// Vite for the web app (plans/web-app.md, Design 1). Vite 8 turns TSX into
// JS with oxc, so React needs no plugin: oxc's automatic JSX runtime imports
// from "react". The dev server and preview listen on this machine only.
import { defineConfig } from "vite";

export default defineConfig({
  oxc: { jsx: { runtime: "automatic", importSource: "react" } },
  server: { host: "localhost", port: 5173, strictPort: true },
  preview: { host: "localhost", port: 5173, strictPort: true },
  // One page, one bundle; Recharts makes it about 700 kB (200 kB gzipped).
  build: { outDir: "dist", sourcemap: false, chunkSizeWarningLimit: 800 },
});
