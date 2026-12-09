import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import { cloudflare } from '@cloudflare/vite-plugin';

// Two builds of the same web app (web/backend.ts):
// - default: the Cloudflare Worker serves it at / with its /api routes (`npm run dev`, `npm run build`)
// - VITE_BACKEND=go: the Go API serves it at /admin (`npm run dev:go`, `npm run build:go` → dist-go, which the
//   API's Docker image copies in). The dev server passes the API's paths to API_URL.
const go = process.env.VITE_BACKEND === 'go';
const api = process.env.API_URL || 'http://localhost:8080';

export default defineConfig({
  root: '.',
  base: go ? '/admin/' : '/',
  plugins: go ? [react()] : [react(), cloudflare()],
  // The shared API package (packages/api). Only its types are used today, so nothing from it reaches the bundle.
  resolve: { alias: { '@eduline/api': fileURLToPath(new URL('../../packages/api/src/types.ts', import.meta.url)) } },
  build: { outDir: go ? 'dist-go' : 'dist', sourcemap: false },
  // 8082: the student app's web build uses 8081 and the Go API 8080 (see the repo README)
  server: {
    port: 8082,
    proxy: go ? { '/admin/v1': api, '/v1': api } : undefined,
  },
});
