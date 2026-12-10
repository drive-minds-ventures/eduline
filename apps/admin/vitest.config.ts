import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vitest/config';

// Tests run in Node: the shared rules, the demo portal's data and the web app's pure helpers.
export default defineConfig({
  test: { include: ['test/**/*.test.ts'], environment: 'node' },
  resolve: {
    alias: {
      '@eduline/api': fileURLToPath(new URL('../../packages/api/src/types.ts', import.meta.url)),
    },
  },
});
