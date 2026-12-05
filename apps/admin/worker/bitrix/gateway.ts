import { DurableObject } from 'cloudflare:workers';
import type { Env } from '../env';

export interface BxRequest {
  method: string;
  params?: Record<string, unknown>;
  /** A person's OAuth access token. Without it the inbound webhook is used. */
  token?: string;
}

export interface BxResponse {
  result?: unknown;
  total?: number;
  next?: number;
  error?: string;
  error_description?: string;
  status: number;
}

// Bitrix24 allows short bursts and then about 2 requests a second per portal. Every call from the dashboard goes
// through this one object, so the whole team shares one queue and the portal never answers "too many requests".
const DRAIN_PER_SEC = 2;
const BURST = 40;

export class BitrixGateway extends DurableObject<Env> {
  private level = 0;
  private last = Date.now();
  private running = 0;
  private waiting: (() => void)[] = [];

  /** At most 3 calls in flight; the rest wait their turn. */
  async call(req: BxRequest): Promise<BxResponse> {
    if (this.running >= 3) await new Promise<void>((r) => this.waiting.push(r));
    this.running++;
    try {
      return await this.send(req);
    } finally {
      this.running--;
      this.waiting.shift()?.();
    }
  }

  private async slot() {
    const now = Date.now();
    this.level = Math.max(0, this.level - ((now - this.last) / 1000) * DRAIN_PER_SEC);
    this.last = now;
    if (this.level >= BURST) {
      const wait = ((this.level - BURST + 1) / DRAIN_PER_SEC) * 1000;
      await new Promise((r) => setTimeout(r, wait));
      this.level -= (wait / 1000) * DRAIN_PER_SEC;
      this.last = Date.now();
    }
    this.level += 1;
  }

  private async send(req: BxRequest): Promise<BxResponse> {
    const env = this.env;
    let url: string;
    const body: Record<string, unknown> = { ...(req.params || {}) };
    if (req.token) {
      url = `${env.PORTAL_URL.replace(/\/$/, '')}/rest/${req.method}.json`;
      body.auth = req.token;
    } else {
      if (!env.BITRIX_WEBHOOK_URL) return { status: 500, error: 'NO_WEBHOOK', error_description: 'BITRIX_WEBHOOK_URL secret is not set' };
      url = `${env.BITRIX_WEBHOOK_URL.replace(/\/?$/, '/')}${req.method}.json`;
    }
    for (let attempt = 0; attempt < 4; attempt++) {
      await this.slot();
      let res: Response;
      try {
        res = await fetch(url, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(body) });
      } catch (e) {
        if (attempt === 3) return { status: 502, error: 'NETWORK', error_description: String(e) };
        await new Promise((r) => setTimeout(r, 500 * (attempt + 1)));
        continue;
      }
      const text = await res.text();
      let json: Record<string, unknown> = {};
      try { json = JSON.parse(text); } catch { json = { error: 'BAD_RESPONSE', error_description: text.slice(0, 200) }; }
      if (json.error === 'QUERY_LIMIT_EXCEEDED' && attempt < 3) {
        this.level = BURST;
        await new Promise((r) => setTimeout(r, 1000 * (attempt + 1)));
        continue;
      }
      return { status: res.status, ...(json as object) } as BxResponse;
    }
    return { status: 503, error: 'QUERY_LIMIT_EXCEEDED' };
  }
}
