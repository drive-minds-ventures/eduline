import { supabase } from '@/lib/supabase';

/**
 * Client for the Eduline Go API (backend/). Sends the Supabase access token as the bearer token;
 * the API verifies it and decides roles itself. Set EXPO_PUBLIC_API_URL in frontend/.env
 * (e.g. http://<your-LAN-ip>:8080 when testing on a phone).
 *
 * Migration: screens move off `supabase.functions.invoke` / direct table reads one at a time.
 * Auth (sign-in, sign-up, password reset, OTP) stays on `supabase.auth`.
 */
const baseUrl = process.env.EXPO_PUBLIC_API_URL ?? 'http://localhost:8080';

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message?: string,
  ) {
    super(message || code);
  }
}

type Options = Omit<RequestInit, 'body'> & { body?: unknown; query?: Record<string, string | undefined> };

export async function api<T>(path: string, { body, query, headers, ...init }: Options = {}): Promise<T> {
  const { data } = await supabase.auth.getSession();
  const token = data.session?.access_token;
  const qs = query
    ? '?' + new URLSearchParams(Object.entries(query).filter((e): e is [string, string] => e[1] !== undefined)).toString()
    : '';
  const res = await fetch(`${baseUrl}${path}${qs}`, {
    ...init,
    headers: {
      ...(body !== undefined ? { 'Content-Type': 'application/json' } : {}),
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      ...headers,
    },
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });
  if (res.status === 204) return undefined as T;
  const json = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new ApiError(res.status, json?.error?.code ?? 'http_error', json?.error?.message);
  }
  return json as T;
}

/** WebSocket URL with the token in the query (React Native can't set WS headers on every platform). */
export async function apiSocketUrl(path: string) {
  const { data } = await supabase.auth.getSession();
  const ws = baseUrl.replace(/^http/, 'ws');
  return `${ws}${path}?access_token=${encodeURIComponent(data.session?.access_token ?? '')}`;
}
