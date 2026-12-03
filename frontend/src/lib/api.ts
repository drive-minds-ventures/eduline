import { API_URL, getAccessToken, refresh } from '@/lib/auth';

/**
 * Client for the Eduline Go API (backend/). The app never talks to the database or Bitrix24 directly:
 * every read and write goes through here, with the access token from lib/auth as the bearer token.
 * Errors come back as `{"error": {"code", "message"}}` and are thrown as ApiError.
 */
export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message?: string,
  ) {
    super(message || code);
  }
}

type Options = Omit<RequestInit, 'body'> & {
  body?: unknown;
  query?: Record<string, string | undefined>;
  /** Public endpoints (sign-in, groups…) don't need a token. */
  auth?: boolean;
};

export async function api<T>(path: string, opts: Options = {}): Promise<T> {
  const res = await send(path, opts, await (opts.auth === false ? null : getAccessToken()));
  // The token was revoked or expired early: refresh once and retry.
  if (res.status === 401 && opts.auth !== false) {
    const next = await refresh();
    if (next) return parse<T>(await send(path, opts, next.accessToken));
  }
  return parse<T>(res);
}

function send(path: string, { body, query, headers, auth: _auth, ...init }: Options, token: string | null) {
  const qs = query
    ? '?' + new URLSearchParams(Object.entries(query).filter((e): e is [string, string] => e[1] !== undefined)).toString()
    : '';
  return fetch(`${API_URL}${path}${qs}`, {
    ...init,
    headers: {
      ...(body !== undefined ? { 'Content-Type': 'application/json' } : {}),
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      ...headers,
    },
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });
}

async function parse<T>(res: Response): Promise<T> {
  if (res.status === 204) return undefined as T;
  const json = await res.json().catch(() => ({}));
  if (!res.ok) throw new ApiError(res.status, json?.error?.code ?? 'http_error', json?.error?.message);
  return json as T;
}

/** WebSocket URL with the token in the query (React Native can't set WS headers on every platform). */
export async function apiSocketUrl(path: string) {
  const token = await getAccessToken();
  return `${API_URL.replace(/^http/, 'ws')}${path}?access_token=${encodeURIComponent(token ?? '')}`;
}
