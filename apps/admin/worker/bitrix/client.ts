import type { Env } from '../env';
import type { BxRequest, BxResponse } from './gateway';
import { encode } from './qs';
import { demoPortal, type FakeBitrix } from './fake';

export class BitrixError extends Error {
  constructor(public code: string, message: string, public status = 502) { super(message); }
}

let testPortal: FakeBitrix | null = null;
/** Tests swap in their own fake portal. */
export const useTestPortal = (p: FakeBitrix | null) => { testPortal = p; };

export const isDemo = (env: Env) => env.DEMO === '1';

export async function raw(env: Env, req: BxRequest): Promise<BxResponse> {
  if (testPortal) return testPortal.call(req);
  if (isDemo(env)) return demoPortal().call(req);
  const stub = env.GATEWAY.get(env.GATEWAY.idFromName('portal'));
  return stub.call(req);
}

/** Bitrix24 answers most failures with HTTP 400; tell the dashboard what kind it was, so it can say so plainly. */
function statusOf(r: { error?: string; error_description?: string; status: number }) {
  const code = String(r.error || '').toUpperCase();
  if (code === 'NOT_FOUND' || /not found/i.test(r.error_description || '')) return 404;
  if (code === 'ACCESS_DENIED' || code === 'INSUFFICIENT_SCOPE' || code === 'FORBIDDEN') return 403;
  return r.status >= 400 ? r.status : 502;
}

/** One REST call. Throws BitrixError on failure. */
export async function bx<T = any>(env: Env, method: string, params: Record<string, unknown> = {}, token?: string): Promise<T> {
  const r = await raw(env, { method, params, token });
  if (r.error) throw new BitrixError(r.error, r.error_description || r.error, statusOf(r));
  return r.result as T;
}

export async function bxFull(env: Env, method: string, params: Record<string, unknown> = {}, token?: string) {
  const r = await raw(env, { method, params, token });
  if (r.error) throw new BitrixError(r.error, r.error_description || r.error, statusOf(r));
  return r;
}

/** Up to 50 calls in one request. Returns results by key; failed keys are in `errors`. */
export async function batch(env: Env, cmds: Record<string, [string, Record<string, unknown>]>, token?: string) {
  const out: Record<string, any> = {};
  const totals: Record<string, number> = {};
  const errors: Record<string, string> = {};
  const keys = Object.keys(cmds);
  for (let i = 0; i < keys.length; i += 50) {
    const cmd: Record<string, string> = {};
    for (const k of keys.slice(i, i + 50)) cmd[k] = `${cmds[k][0]}?${encode(cmds[k][1])}`;
    const r = await bx<{ result: Record<string, unknown>; result_error: Record<string, any>; result_total: Record<string, number> }>(env, 'batch', { halt: 0, cmd }, token);
    Object.assign(out, r.result || {});
    Object.assign(totals, r.result_total || {});
    for (const [k, e] of Object.entries(r.result_error || {})) errors[k] = e?.error_description || e?.error || 'error';
  }
  return { results: out, totals, errors };
}

/** All items matching a filter, fetching pages in batches. Stops at `max`. */
export async function listItems(env: Env, entityTypeId: number, filter: Record<string, unknown>, select: string[], opts: { order?: Record<string, string>; max?: number } = {}) {
  const max = opts.max ?? 500;
  const order = opts.order ?? { updatedTime: 'DESC' };
  const base = { entityTypeId, filter, select, order, useOriginalUfNames: 'Y' };
  const first = await bxFull(env, 'crm.item.list', { ...base, start: 0 });
  const items: any[] = [...((first.result as any)?.items || [])];
  const total = Math.min(first.total ?? items.length, max);
  if (items.length < total) {
    const cmds: Record<string, [string, Record<string, unknown>]> = {};
    for (let start = 50; start < total; start += 50) cmds[`p${start}`] = ['crm.item.list', { ...base, start }];
    const { results } = await batch(env, cmds);
    for (let start = 50; start < total; start += 50) items.push(...((results[`p${start}`] as any)?.items || []));
  }
  return { items: items.slice(0, max), total: first.total ?? items.length };
}
