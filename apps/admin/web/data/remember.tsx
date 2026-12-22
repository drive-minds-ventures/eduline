// "Remember my filters": a useState that comes back tomorrow, on any computer. Never used for what someone typed in a
// search box or for a payroll month. An address with its own filters always wins over what was remembered.
import { useCallback, useMemo, useRef, useState, type ReactNode } from 'react';
import { useSearchParams, type URLSearchParamsInit } from 'react-router';
import { ListFilter, X } from 'lucide-react';
import { usePrefs } from '../prefs/store';
import { obj, putKept } from './clean';
import { useDT } from './text';

type Next<T> = T | ((now: T) => T);

export function useRemembered<T>(key: string, initial: T, opts: { valid?: (v: any) => boolean; /** this visit starts fresh and leaves nothing behind */ skip?: boolean } = {}): [T, (v: Next<T>) => void] {
  const [data, set] = usePrefs('data');
  const off = data.keep === false || !!opts.skip;
  const [local, setLocal] = useState<{ key: string; v: T } | null>(null);
  const saved = off ? undefined : obj(data.kept)[key];
  let value = initial;
  if (off) { if (local?.key === key) value = local.v; }
  else if (saved !== undefined && typeof saved === typeof initial && Array.isArray(saved) === Array.isArray(initial) && (!opts.valid || opts.valid(saved))) value = saved as T;
  const now = useRef({ value, initial, off, key });
  now.current = { value, initial, off, key };
  const put = useCallback((v: Next<T>) => {
    const c = now.current;
    const next = typeof v === 'function' ? (v as (x: T) => T)(c.value) : v;
    c.value = next;
    if (c.off) { setLocal({ key: c.key, v: next }); return; }
    set((d) => ({ kept: putKept(d.kept, c.key, JSON.stringify(next) === JSON.stringify(c.initial) ? undefined : next) }));
  }, [set]);
  return [value, put];
}

/** An address that carries choices of its own (a link from another page), looked at once, when the page opens. */
export function useCameWithChoices(ignore: string[] = []) {
  const [params] = useSearchParams();
  return useState(() => [...params.keys()].some((k) => !['r', 'focus', ...ignore].includes(k)))[0];
}

/** useSearchParams for pages that keep their choices in the address: the named ones are remembered too, and used when
 *  the address brings none of its own. */
export function useKeptParams(key: string, names: string[]): [URLSearchParams, (p: URLSearchParamsInit, o?: { replace?: boolean }) => void] {
  const [url, setUrl] = useSearchParams();
  const [kept, setKept] = useRemembered<Record<string, string>>(key, {});
  const own = [...url.keys()].some((k) => k !== 'r' && k !== 'focus');
  const text = url.toString();
  const keptText = JSON.stringify(kept);
  const params = useMemo(() => {
    const p = new URLSearchParams(text);
    if (!own) for (const n of names) if (typeof kept[n] === 'string') p.set(n, kept[n]);
    return p;
  }, [text, own, keptText]); // eslint-disable-line react-hooks/exhaustive-deps
  const setParams = (p: URLSearchParamsInit, o?: { replace?: boolean }) => {
    const next = new URLSearchParams(p instanceof URLSearchParams ? p : (p as Record<string, string>));
    setKept(Object.fromEntries(names.filter((n) => next.get(n)).map((n) => [n, next.get(n)!])));
    setUrl(next, o);
  };
  return [params, setParams];
}

/** "Your filters from last time are on", with one click to take them off. Shows only while they are the ones the page
 *  opened with: `on` is a short text of the filters that hide something, '' for none. */
export function KeptNote({ on, onClear, children }: { on: string; onClear: () => void; children?: ReactNode }) {
  const t = useDT();
  const first = useRef(on);
  if (!on || on !== first.current) return null;
  return (
    <div className="kept-note" role="status"><ListFilter size={14} aria-hidden /><span>{children || t.keptOn}</span>
      <button type="button" className="link-btn" onClick={onClear}><X size={14} aria-hidden /> {t.keptClear}</button>
    </div>
  );
}
