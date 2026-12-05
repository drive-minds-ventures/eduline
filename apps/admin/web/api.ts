import { celebrateWrite } from './celebrate';

export class ApiError extends Error {
  constructor(public status: number, public code: string, message: string, public data: any = {}) { super(message); }
}

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await fetch(path, {
    method,
    credentials: 'same-origin',
    headers: { 'x-requested-with': 'edulineteam', ...(body !== undefined ? { 'content-type': 'application/json' } : {}) },
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });
  const text = await res.text();
  let data: any = {};
  try { data = text ? JSON.parse(text) : {}; } catch { data = { error: 'bad_response', message: text.slice(0, 200) }; }
  if (!res.ok) throw new ApiError(res.status, data.error || 'error', data.message || data.error || `HTTP ${res.status}`, data);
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
