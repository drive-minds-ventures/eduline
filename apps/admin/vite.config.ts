import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import { cloudflare } from '@cloudflare/vite-plugin';

export default defineConfig({
  root: '.',
  plugins: [react(), cloudflare()],
  build: { outDir: 'dist', sourcemap: false },
  // 8082: the student app's web build uses 8081 and the Go API 8080 (see the repo README)
  server: { port: 8082 },
});
