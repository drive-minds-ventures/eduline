import type { RequestOptions } from '@eduline/api';

import { client } from '@/lib/auth';

/**
 * Calls the Eduline Go API (backend/) through the shared client in packages/api. The app never talks to the
 * database or Bitrix24 directly. Errors come back as `{"error": {"code", "message"}}` and are thrown as ApiError.
 * Response types: import them from '@eduline/api' (generated from backend/api/openapi.yaml).
 */
export { ApiError } from '@eduline/api';

export function api<T>(path: string, opts?: RequestOptions): Promise<T> {
  return client.request<T>(path, opts);
}

/** WebSocket URL with the token in the query (React Native can't set WS headers on every platform). */
export const apiSocketUrl = (path: string) => client.socketUrl(path);
