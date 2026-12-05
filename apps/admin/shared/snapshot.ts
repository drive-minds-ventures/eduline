// The export snapshot (scripts/import-schema.mjs, scripts/import-config.mjs). Worker-only: the web app gets the
// portal from /api/portal.
import snapshot from './portal.generated.json';
import type { Portal } from './portal';

export const SNAPSHOT = snapshot as unknown as Portal;
