import { fileURLToPath } from 'node:url';
import { defineConfig, loadEnv } from 'vite';
import react from '@vitejs/plugin-react';

// The staff dashboard. The Go API serves the built app at /admin (backend/Dockerfile copies dist/ in);
// `npm run dev` serves it on :8082 with hot reload and passes the API's paths to API_URL: from the shell,
// else apps/admin/.env (gitignored, never in the Docker image), else the local Go API.
export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, fileURLToPath(new URL('.', import.meta.url)), '');
  const api = env.API_URL || 'http://localhost:8080';
  return {
    root: '.',
    base: '/admin/',
    plugins: [react()],
    // The shared API package (packages/api). Only its types are used today, so nothing from it reaches the bundle.
    resolve: { alias: { '@eduline/api': fileURLToPath(new URL('../../packages/api/src/types.ts', import.meta.url)) } },
    // Fonts stay files: the page's rules (CSP) refuse a font written into the stylesheet
    build: { outDir: 'dist', sourcemap: false, assetsInlineLimit: (file: string) => (file.endsWith('.woff2') ? false : undefined) },
    // Loaded only when someone imports a PDF or Word file into a post (web/screens/postImport.ts). Listed so the dev
    // server prepares them at start: found later, mid-session, they make that first import fail and the page reload.
    optimizeDeps: { include: ['pdfjs-dist/legacy/build/pdf.mjs', 'mammoth'] },
    // 8082: the student app's web build uses 8081 and the Go API 8080 (see the repo README)
    server: {
      port: 8082,
      proxy: { '/admin/v1': { target: api, ws: true }, '/v1': api },
    },
  };
});
