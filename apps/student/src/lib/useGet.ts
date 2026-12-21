import { useFocusEffect } from 'expo-router';
import { useCallback, useEffect, useRef, useState } from 'react';

import { api, ApiError } from '@/lib/api';

function errorText(e: unknown, notFound: string): string {
  if (e instanceof ApiError && e.status === 404) return notFound;
  if (e instanceof ApiError) return e.message || 'Хүсэлт амжилтгүй боллоо.';
  return 'Сервертэй холбогдож чадсангүй. Дахин оролдоно уу.';
}

/**
 * GET a path; reload() refetches (pull to refresh, retry). Null path = nothing to load yet. notFound is the
 * message for a 404, which callers word for what they load (a post, a contract).
 */
export function useGet<T>(
  path: string | null,
  {
    notFound = 'Олдсонгүй эсвэл танд харагдахгүй байна.',
    externalTick = 0,
    formatError,
  }: { notFound?: string; externalTick?: number; formatError?: (e: unknown) => string } = {},
) {
  const [state, setState] = useState<{ path: string; data: T | null; error: string | null } | null>(null);
  const [tick, setTick] = useState(0);
  const [refreshingPath, setRefreshingPath] = useState<string | null>(null);

  useEffect(() => {
    if (!path) return;
    let active = true;
    api<T>(path)
      .then((data) => active && setState({ path, data, error: null }))
      .catch(
        (e) =>
          active &&
          setState((s) => ({
            path,
            data: s?.path === path ? s.data : null,
            error: formatError ? formatError(e) : errorText(e, notFound),
          })),
      )
      .finally(() => active && setRefreshingPath((p) => (p === path ? null : p)));
    return () => {
      active = false;
    };
  }, [path, tick, externalTick, notFound, formatError]);

  const reload = useCallback(() => {
    if (!path) return;
    setRefreshingPath(path);
    setTick((t) => t + 1);
  }, [path]);

  const current = state?.path === path ? state : null;
  const refreshing = !!path && refreshingPath === path;
  return { data: current?.data ?? null, error: current?.error ?? null, loading: !!path && !current, refreshing, reload };
}

/** Reloads when the screen comes back into focus (eg. after signing), not on the first focus or path changes. */
export function useReloadOnFocus(reload: () => void) {
  const first = useRef(true);
  const reloadRef = useRef(reload);
  useEffect(() => {
    reloadRef.current = reload;
  });
  useFocusEffect(
    useCallback(() => {
      if (first.current) {
        first.current = false;
        return;
      }
      reloadRef.current();
    }, []),
  );
}
