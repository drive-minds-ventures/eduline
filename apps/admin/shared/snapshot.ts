// The export snapshot (scripts/import-schema.mjs, scripts/import-config.mjs). The demo portal
// (demo/fake.ts) and tests read it; the web app gets the portal from the API (/admin/v1/crm/portal).
import snapshot from './portal.generated.json';
import type { Portal } from './portal';

export const SNAPSHOT = snapshot as unknown as Portal;
