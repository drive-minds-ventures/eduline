import type { Persona } from '../shared/perms';

export interface Env {
  ASSETS: Fetcher;
  DB: D1Database;
  CACHE: KVNamespace;
  GATEWAY: DurableObjectNamespace<import('./bitrix/gateway').BitrixGateway>;

  // vars (wrangler.jsonc)
  PORTAL_URL: string;           // https://eduline.bitrix24.com
  PUBLIC_BASE_URL: string;      // https://edulineteam.cyberiomn.workers.dev
  OWNER_EMAILS: string;         // comma-separated; always admin
  ACCESS_TEAM_DOMAIN?: string;  // e.g. eduline.cloudflareaccess.com
  ACCESS_AUD?: string;          // Access application AUD tag
  WRITE_MODE?: string;          // 'user-preferred' (default) | 'user-required'
  DEMO?: string;                // '1': fake Bitrix24 with demo students, no real Bitrix24 calls (.dev.vars, or wrangler.jsonc while the live site is a demo)
  DEV_EMAIL?: string;
  APP_API_URL?: string;         // the app backend (backend/ in the eduline repo), e.g. https://api.eduline.mn
  APP_API_EMAIL?: string;       // the dashboard's service account there (an app admin: eduline grant-staff <email> admin)           // only in .dev.vars: who you are when running locally

  // secrets (wrangler secret put ...)
  BITRIX_WEBHOOK_URL?: string;  // inbound webhook, ends with /rest/<user>/<key>/
  BITRIX_CLIENT_ID?: string;    // local application (per-person sign-in)
  BITRIX_CLIENT_SECRET?: string;
  EVENTS_TOKEN?: string;        // outbound webhook application token
  KR_PAID_EMAIL_BP_ID?: string; // optional: id of the "Хураамж баталгаажсан и-мэйл" business process (found by name otherwise)
  APP_API_PASSWORD?: string;    // that service account's password
  TOKEN_KEY?: string;           // base64url 32 bytes; encrypts people's Bitrix24 tokens
}

export interface StaffRow {
  email: string;
  name: string;
  teams: string;        // comma-separated team ids
  role: string;
  bitrix_user_id: number | null;
  active: number;
  lang: string | null;
}

export type Vars = {
  actual: StaffRow & { isOwner: boolean };
  persona: Persona;
};

export type AppEnv = { Bindings: Env; Variables: Vars };
