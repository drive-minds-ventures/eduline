import { celebrateWrite } from './celebrate';
import { goPath } from './backend';

export class ApiError extends Error {
  constructor(public status: number, public code: string, message: string, public data: any = {}) { super(message); }
}

/** The Go API answers {error: {code, message, …}} (a few older paths {error, message}). Either becomes an ApiError
 *  whose data has the details (missing, items, owner) at the top. A route the API hasn't built yet (501) is
 *  "app_not_ready", and the screens show "not built yet" with its owner. */
function toError(status: number, data: any): ApiError {
  const nested = !!data && typeof data.error === 'object' && data.error !== null;
  const details: Record<string, any> = nested ? { ...data.error } : { ...(data || {}) };
  const code: string = (nested ? details.code : details.error) || 'error';
  if ((status === 501 || status === 405 || code === 'not_implemented')) {
    const owner = /TODO\(([^)]+)\)/.exec(String(details.message || ''))?.[1];
    return new ApiError(501, 'app_not_ready', 'This part of the app server is not built yet.', { ...details, owner });
  }
  return new ApiError(status, code, details.message || code || `HTTP ${status}`, details);
}

let refreshing: Promise<boolean> | null = null;

/** The sign-in cookie lasts 15 minutes; the refresh cookie gets a new one. One refresh at a time. False = signed out;
 *  a server that doesn't answer (a deploy) throws instead: the person is still signed in. */
export function refreshSession(): Promise<boolean> {
  refreshing ??= fetch('/v1/auth/staff/refresh', { method: 'POST', credentials: 'same-origin', headers: { 'x-requested-with': 'eduline-admin' } })
    .then((r) => { if (r.status >= 500) throw toError(r.status, {}); return r.ok; }).finally(() => { setTimeout(() => { refreshing = null; }, 0); });
  return refreshing;
}

/** Authenticated fetch returning the raw Response (for binary previews, uploads, and downloads). */
export async function fetchAuthed(path: string, init: RequestInit = {}, retried = false): Promise<Response> {
  const headers = new Headers(init.headers);
  if (!headers.has('x-requested-with')) headers.set('x-requested-with', 'eduline-admin');
  const res = await fetch(goPath(path), {
    ...init,
    credentials: 'same-origin',
    headers,
  });
  if (res.status === 401 && !retried && await refreshSession()) return fetchAuthed(path, init, true);
  return res;
}

/** Asks a manager whether to go on in spite of a refusal: resolves to their reason, or null to leave it (Override.tsx). */
type AskOverride = (refusal: ApiError) => Promise<string | null>;
let askOverride: AskOverride | null = null;
export const onOverride = (f: AskOverride | null) => { askOverride = f; };

/** A change the server refuses but this manager may still make is sent again with their written reason. */
async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  try { return await send<T>(method, path, body); } catch (e) {
    if (!(e instanceof ApiError) || !e.data?.override || !askOverride || !body || body instanceof FormData) throw e;
    const reason = await askOverride(e);
    if (!reason) throw e;
    return send<T>(method, path, { ...body, force: true, reason });
  }
}

async function send<T>(method: string, path: string, body?: unknown): Promise<T> {
  const multipart = body instanceof FormData;
  const res = await fetchAuthed(path, {
    method,
    headers: body !== undefined && !multipart ? { 'content-type': 'application/json' } : undefined,
    body: multipart ? body : body !== undefined ? JSON.stringify(body) : undefined,
  });
  const text = await res.text();
  let data: any = {};
  try { data = text ? JSON.parse(text) : {}; } catch { data = { error: 'bad_response', message: text.slice(0, 200) }; }
  if (!res.ok) throw toError(res.status, data);
  return data as T;
}

export const api = {
  get: <T>(p: string) => call<T>('GET', p),
  post: async <T>(p: string, b: unknown = {}) => {
    const out = await call<T>('POST', p, b);
    celebrateWrite(p, b);
    return out;
  },
  put: <T>(p: string, b: unknown) => call<T>('PUT', p, b),
  patch: <T>(p: string, b: unknown) => call<T>('PATCH', p, b),
  del: <T>(p: string) => call<T>('DELETE', p),
};

export const qs = (o: Record<string, unknown>) =>
  Object.entries(o).filter(([, v]) => v !== undefined && v !== '' && v !== null && v !== false)
    .map(([k, v]) => `${k}=${encodeURIComponent(v === true ? '1' : String(v))}`).join('&');
