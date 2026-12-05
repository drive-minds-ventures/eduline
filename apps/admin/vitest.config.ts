import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vitest/config';

// Tests run in Node against the fake portal; Cloudflare-only modules are stubbed.
export default defineConfig({
  test: { include: ['test/**/*.test.ts'], environment: 'node' },
  resolve: {
    alias: {
      'cloudflare:workers': fileURLToPath(new URL('./test/stubs/cloudflare-workers.ts', import.meta.url)),
      '@eduline/api': fileURLToPath(new URL('../../packages/api/src/types.ts', import.meta.url)),
    },
  },
});
