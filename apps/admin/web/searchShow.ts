// Where the search lands inside a page: the setting, the guide's point or the typed text it was looking for.
import { useEffect } from 'react';
import { useSearchParams } from 'react-router';

/** Brings an element into view and lights it up for a moment. */
function light(el: Element) {
  for (let d = el.closest('details'); d; d = d.parentElement?.closest('details') ?? null) d.open = true;
  const calm = matchMedia('(prefers-reduced-motion: reduce)').matches;
  el.scrollIntoView({ block: 'center', behavior: calm ? 'auto' : 'smooth' });
  el.classList.remove('search-shown');
  void (el as HTMLElement).offsetWidth; // so the light starts again
  el.classList.add('search-shown');
  (el.querySelector('button, a') as HTMLElement | null)?.focus({ preventScroll: true });
}

/** ?show=: finds it once the page has it (ready), shows it, and takes the word out of the address. */
export function useShown(find: (what: string) => Element | null | undefined, ready: unknown) {
  const [params, setParams] = useSearchParams();
  const what = params.get('show');
  useEffect(() => {
    if (!what || !ready) return;
    const h = requestAnimationFrame(() => {
      const el = find(what);
      if (el) light(el);
      const next = new URLSearchParams(params);
      next.delete('show');
      setParams(next, { replace: true });
    });
    return () => cancelAnimationFrame(h);
  }, [what, ready]); // eslint-disable-line react-hooks/exhaustive-deps
}

/** ?q=: fills a list's own search field with what was found, once. */
export function useTyped(set: (text: string) => void) {
  const [params, setParams] = useSearchParams();
  const q = params.get('q');
  useEffect(() => {
    if (!q) return;
    set(q);
    const next = new URLSearchParams(params);
    next.delete('q');
    setParams(next, { replace: true });
  }, [q]); // eslint-disable-line react-hooks/exhaustive-deps
}
