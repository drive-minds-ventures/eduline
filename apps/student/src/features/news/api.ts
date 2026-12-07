import type { FeedItem, Post } from '@eduline/api';
import { useCallback, useEffect, useState } from 'react';

import { api, ApiError } from '@/lib/api';

export type PostKind = FeedItem['kind'];

function errorText(e: unknown): string {
  if (e instanceof ApiError && e.status === 404) return 'Энэ нийтлэл олдсонгүй эсвэл танд харагдахгүй байна.';
  if (e instanceof ApiError) return e.message || 'Хүсэлт амжилтгүй боллоо.';
  return 'Сервертэй холбогдож чадсангүй. Дахин оролдоно уу.';
}

/** GET a path; reload() refetches (pull to refresh, retry). */
function useGet<T>(path: string | null) {
  const [state, setState] = useState<{ path: string; data: T | null; error: string | null } | null>(null);
  const [tick, setTick] = useState(0);
  const [refreshing, setRefreshing] = useState(false);

  useEffect(() => {
    if (!path) return;
    let active = true;
    api<T>(path)
      .then((data) => active && setState({ path, data, error: null }))
      .catch((e) => active && setState((s) => ({ path, data: s?.path === path ? s.data : null, error: errorText(e) })))
      .finally(() => active && setRefreshing(false));
    return () => {
      active = false;
    };
  }, [path, tick]);

  const reload = useCallback(() => {
    setRefreshing(true);
    setTick((t) => t + 1);
  }, []);

  const current = state?.path === path ? state : null;
  return { data: current?.data ?? null, error: current?.error ?? null, loading: !!path && !current, refreshing, reload };
}

/** M40: published posts the student may see (their group, KT only with a signed contract), newest first. */
export function useFeed(kind: PostKind | '' = '', limit = 50) {
  const q = new URLSearchParams({ limit: String(limit) });
  if (kind) q.set('kind', kind);
  const res = useGet<{ items: FeedItem[] }>(`/v1/feed?${q}`);
  return { ...res, items: res.data?.items ?? [] };
}

/** M41: one post. */
export function usePost(id: string | undefined) {
  return useGet<Post>(id ? `/v1/posts/${encodeURIComponent(id)}` : null);
}
