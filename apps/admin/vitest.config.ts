import { defineConfig } from 'vitest/config';

// Tests run in Node against the fake portal; Cloudflare-only modules are stubbed.
export default defineConfig({
  test: { include: ['test/**/*.test.ts'], environment: 'node' },
  resolve: { alias: { 'cloudflare:workers': new URL('./test/stubs/cloudflare-workers.ts', import.meta.url).pathname } },
});
