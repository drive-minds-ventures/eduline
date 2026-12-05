// A Worker environment for tests: SQLite stands in for D1, a Map for KV, and the fake portal for Bitrix24.
import { DatabaseSync } from 'node:sqlite';
import { readFileSync } from 'node:fs';
import type { Env } from '../worker/env';

class Stmt {
  private args: unknown[] = [];
  constructor(private db: DatabaseSync, private sql: string) {}
  bind(...a: unknown[]) { this.args = a.map((x) => (x === undefined ? null : typeof x === 'boolean' ? Number(x) : x)); return this; }
  private st() {
    // D1 accepts ?1 numbered params; node:sqlite does too.
    return this.db.prepare(this.sql);
  }
  async first<T>() { return ((this.st().get(...(this.args as any[])) as T) ?? null); }
  async all<T>() { return { results: this.st().all(...(this.args as any[])) as T[] }; }
  async run() { this.st().run(...(this.args as any[])); return { success: true }; }
}

export function makeEnv(over: Partial<Env> = {}): Env {
  const db = new DatabaseSync(':memory:');
  for (const f of ['0001_init.sql', '0002_view_audience.sql', '0003_student_flow.sql']) db.exec(readFileSync(new URL(`../migrations/${f}`, import.meta.url), 'utf8'));
  const kv = new Map<string, string>();
  const D1 = { prepare: (sql: string) => new Stmt(db, sql) } as unknown as D1Database;
  const KV = {
    get: async (k: string, type?: string) => { const v = kv.get(k); return v === undefined ? null : type === 'json' ? JSON.parse(v) : v; },
    put: async (k: string, v: string) => { kv.set(k, v); },
    delete: async (k: string) => { kv.delete(k); },
  } as unknown as KVNamespace;
  return {
    ASSETS: { fetch: async () => new Response('app') } as unknown as Fetcher,
    DB: D1, CACHE: KV, GATEWAY: {} as any,
    PORTAL_URL: 'https://eduline.bitrix24.com', PUBLIC_BASE_URL: 'http://localhost',
    OWNER_EMAILS: 'owner@example.com', DEV_EMAIL: 'owner@example.com', BITRIX_WEBHOOK_URL: 'https://fake/rest/1/x/',
    ...over,
  };
}

export const H = { 'x-requested-with': 'edulineteam', 'content-type': 'application/json' };
