import type { FeedItem, Post } from '@eduline/api';

import { useGet } from '@/lib/useGet';

export type PostKind = FeedItem['kind'];

/** M40: published posts the student may see (their group, KT only with a signed contract), newest first; no news from before they registered. */
export function useFeed(kind: PostKind | '' = '', limit = 50) {
  const q = new URLSearchParams({ limit: String(limit) });
  if (kind) q.set('kind', kind);
  const res = useGet<{ items: FeedItem[] }>(`/v1/feed?${q}`);
  return { ...res, items: res.data?.items ?? [] };
}

/** M41: one post. */
export function usePost(id: string | undefined) {
  return useGet<Post>(id ? `/v1/posts/${encodeURIComponent(id)}` : null, { notFound: 'Энэ нийтлэл олдсонгүй эсвэл танд харагдахгүй байна.' });
}
