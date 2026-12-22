import type { Tokens } from './types';

/**
 * Client for the Eduline Go API (backend/). Plain fetch: no React, React Native or browser APIs, so the
 * student app (Expo) and the admin app (React web) both use it and plug in their own token storage.
 *
 *  - access token: 15 min JWT, sent as `Authorization: Bearer …`
 *  - refresh token: 30 days, single use. Every refresh returns a new pair, so refreshes are serialized.
 *  - errors: the API always answers `{"error": {"code", "message"}}`; they are thrown as ApiError.
 *  - app build: the phone app names its build on every request (`headers`: X-App-Version, X-App-Platform). A build
 *    the server no longer supports gets 426 `update_required`; onUpdateRequired tells the app, the session is kept.
 */

export class ApiError extends Error {
  status: number;
  code: string;

  constructor(status: number, code: string, message?: string) {
    super(message || code);
    this.status = status;
    this.code = code;
    this.name = 'ApiError';
  }
}

/** Where tokens are kept: AsyncStorage / SecureStore in the app, localStorage in the browser, memory in tests. */
export interface TokenStorage {
  get(key: string): Promise<string | null> | string | null;
  set(key: string, value: string): Promise<void> | void;
  remove(key: string): Promise<void> | void;
}

export function memoryStorage(): TokenStorage {
  const m = new Map<string, string>();
  return { get: (k) => m.get(k) ?? null, set: (k, v) => void m.set(k, v), remove: (k) => void m.delete(k) };
}

export type ClientOptions = {
  /** API base URL without a trailing slash, e.g. http://localhost:8080 */
  baseUrl: string;
  storage: TokenStorage;
  /** Storage key; give each app its own. */
  storageKey?: string;
  fetch?: typeof fetch;
  /** Sent with every request, sign-in and refresh included: the app's build (X-App-Version, X-App-Platform). */
  headers?: Record<string, string>;
};

/** What a 426 `update_required` answer carries: the oldest build the server still serves and where to get a newer one. */
export type UpdateRequired = { minVersion: string | null; storeUrl: string | null };

export type RequestOptions = Omit<RequestInit, 'body'> & {
  body?: unknown;
  query?: Record<string, string | number | boolean | undefined>;
  /** Public endpoints (login, groups…) don't need a token. Default true. */
  auth?: boolean;
};

export type ApiClient = ReturnType<typeof createApiClient>;

export function createApiClient(opts: ClientOptions) {
  const baseUrl = opts.baseUrl.replace(/\/$/, '');
  const key = opts.storageKey ?? 'eduline.auth.v1';
  const doFetch = opts.fetch ?? ((...a: Parameters<typeof fetch>) => fetch(...a));

  let tokens: Tokens | null = null;
  let loaded = false;
  let refreshing: Promise<Tokens | null> | null = null;
  const signedOutListeners = new Set<() => void>();
  const updateRequiredListeners = new Set<(u: UpdateRequired) => void>();
  const baseHeaders = opts.headers ?? {};

  async function load() {
    if (loaded) return;
    loaded = true;
    try {
      const raw = await opts.storage.get(key);
      tokens = raw ? (JSON.parse(raw) as Tokens) : null;
    } catch {
      tokens = null;
    }
  }

  async function setTokens(next: Tokens | null) {
    tokens = next;
    loaded = true;
    if (next) await opts.storage.set(key, JSON.stringify(next));
    else await opts.storage.remove(key);
  }

  async function hasSession() {
    await load();
    return tokens !== null;
  }

  /** Called when the session ends without the user asking (refresh token expired, revoked or reused). */
  function onSignedOut(fn: () => void) {
    signedOutListeners.add(fn);
    return () => {
      signedOutListeners.delete(fn);
    };
  }

  /** Called when the API refuses this build as too old (426 update_required). The session is not ended. */
  function onUpdateRequired(fn: (u: UpdateRequired) => void) {
    updateRequiredListeners.add(fn);
    return () => {
      updateRequiredListeners.delete(fn);
    };
  }

  function noteUpdateRequired(status: number, json: unknown) {
    const e = (json as { error?: { code?: string; minVersion?: string | null; storeUrl?: string | null } } | null)?.error;
    if (status !== 426 || e?.code !== 'update_required') return;
    const u = { minVersion: e.minVersion ?? null, storeUrl: e.storeUrl ?? null };
    updateRequiredListeners.forEach((fn) => fn(u));
  }

  /** Exchanges the refresh token for a new pair; one request at a time. Null = signed out, or someone else signed in
   *  meanwhile: then this answer is about the old session, and must not touch or stand in for the new one. */
  function refresh(): Promise<Tokens | null> {
    if (!refreshing) {
      refreshing = (async () => {
        await load();
        const current = tokens;
        if (!current) return null;
        try {
          const res = await doFetch(`${baseUrl}/v1/auth/refresh`, {
            method: 'POST',
            headers: { ...baseHeaders, 'Content-Type': 'application/json' },
            body: JSON.stringify({ refreshToken: current.refreshToken }),
          });
          if (tokens !== current) return null;
          if (res.status === 401 || res.status === 400) {
            await setTokens(null);
            signedOutListeners.forEach((fn) => fn());
            return null;
          }
          if (!res.ok) {
            noteUpdateRequired(res.status, await res.json().catch(() => null));
            return current; // server trouble, or a build too old: keep the session, try again later
          }
          const next = (await res.json()) as Tokens;
          if (tokens !== current) return null;
          await setTokens(next);
          return next;
        } catch {
          return tokens === current ? current : null; // offline
        } finally {
          refreshing = null;
        }
      })();
    }
    return refreshing;
  }

  /** A valid access token, refreshed first if it expires within 30 s. Null = signed out. */
  async function getAccessToken(): Promise<string | null> {
    await load();
    if (!tokens) return null;
    if (new Date(tokens.accessExpiresAt).getTime() - Date.now() > 30_000) return tokens.accessToken;
    return (await refresh())?.accessToken ?? null;
  }

  /** Best-effort work can use the current session without reading storage or refreshing credentials. */
  function getCachedAccessToken(accountId: string): string | null {
    if (tokens?.accountId !== accountId || !(Date.parse(tokens.accessExpiresAt) > Date.now())) return null;
    return tokens.accessToken;
  }

  function send(path: string, { body, query, headers, auth: _auth, ...init }: RequestOptions, token: string | null) {
    const qs = query
      ? '?' +
        new URLSearchParams(
          Object.entries(query)
            .filter((e): e is [string, string | number | boolean] => e[1] !== undefined)
            .map(([k, v]) => [k, String(v)]),
        ).toString()
      : '';
    const multipart = typeof FormData !== 'undefined' && body instanceof FormData;
    return doFetch(`${baseUrl}${path}${qs}`, {
      ...init,
      headers: {
        ...baseHeaders,
        ...(body !== undefined && !multipart ? { 'Content-Type': 'application/json' } : {}),
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
        ...(headers as Record<string, string> | undefined),
      },
      body: multipart ? body : body !== undefined ? JSON.stringify(body) : undefined,
    });
  }

  async function parse<T>(res: Response): Promise<T> {
    if (res.status === 204) return undefined as T;
    const json = await res.json().catch(() => ({}));
    if (!res.ok) {
      noteUpdateRequired(res.status, json);
      throw new ApiError(res.status, json?.error?.code ?? 'http_error', json?.error?.message);
    }
    return json as T;
  }

  /** Calls the API. The token is added (and refreshed) automatically; a 401 triggers one refresh + retry. */
  async function request<T>(path: string, o: RequestOptions = {}): Promise<T> {
    const authed = o.auth !== false;
    const res = await send(path, o, authed ? await getAccessToken() : null);
    if (res.status === 401 && authed) {
      const next = await refresh();
      if (next) return parse<T>(await send(path, o, next.accessToken));
    }
    return parse<T>(res);
  }

  /** Signs in and stores the tokens. */
  async function login(email: string, password: string) {
    const t = await request<Tokens>('/v1/auth/login', { method: 'POST', auth: false, body: { email: email.trim(), password } });
    await setTokens(t);
    return t;
  }

  /** Creates a student account and stores the tokens. */
  async function signup(email: string, password: string) {
    const t = await request<Tokens>('/v1/auth/signup', { method: 'POST', auth: false, body: { email: email.trim(), password } });
    await setTokens(t);
    return t;
  }

  /** Forgets the tokens at once, then ends the session on the server (best effort). pushToken: this phone's, so it
   *  stops getting the account's pushes; it may still be on its way, the next sign-in doesn't wait for it. */
  async function logout(pushToken?: Promise<string | null>) {
    await load();
    const current = tokens;
    await setTokens(null);
    if (current) {
      const push = await pushToken;
      doFetch(`${baseUrl}/v1/auth/logout`, {
        method: 'POST',
        headers: { ...baseHeaders, 'Content-Type': 'application/json' },
        body: JSON.stringify({ refreshToken: current.refreshToken, ...(push ? { pushToken: push } : {}) }),
      }).catch(() => {});
    }
  }

  /** Browsers and React Native can offer protocols without putting a token in the URL. program: which of the
   *  student's programs' chat (one per program); without it the main program's. */
  async function chatSocketConnection(program?: string) {
    const token = await getAccessToken();
    if (!token) throw new ApiError(401, 'unauthorized');
    return {
      url: `${baseUrl.replace(/^http/, 'ws')}/v1/chat/ws${program ? `?program=${encodeURIComponent(program)}` : ''}`,
      protocols: ['eduline-chat', `eduline-auth.${token}`],
    };
  }

  return { baseUrl, request, login, signup, logout, refresh, getAccessToken, getCachedAccessToken, hasSession, setTokens, onSignedOut, onUpdateRequired, chatSocketConnection };
}
