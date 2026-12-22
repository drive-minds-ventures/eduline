// Which pages a saved setting may open: only pages in this person's sidebar, never outside the dashboard, and never a
// student's own page (these settings can be sent to a colleague).
const pathOf = (p: string) => p.split(/[?#]/)[0];

export function safePlace(p: unknown): p is string {
  if (typeof p !== 'string' || !/^\/(?!\/)/.test(p) || p.length > 200 || p.includes('\\')) return false;
  const [path, query = ''] = p.split('?');
  const q = new URLSearchParams(query);
  return !/^\/(r|search)(\/|$)/.test(path) && !q.has('r') && !q.has('q');
}

/** The sidebar button a page belongs to. */
export function rootOf<T extends { to: string }>(p: string, items: T[]): T | undefined {
  const path = pathOf(p);
  return items.filter((x) => path === x.to || (x.to !== '/' && path.startsWith(`${x.to}/`))).sort((a, b) => b.to.length - a.to.length)[0];
}

export const allowedPlace = (p: unknown, items: { to: string }[]): p is string => safePlace(p) && !!rootOf(p, items);

/** The page as an address without the open student card. */
export function placeOf(loc: { pathname: string; search: string }) {
  const q = new URLSearchParams(loc.search);
  q.delete('r');
  const s = q.toString();
  return loc.pathname + (s ? `?${s}` : '');
}
export const pinKind = (path: string) => (/^\/r\//.test(path) ? 'student' : /^\/sheet/.test(path) ? 'view' : /^\/finance\/reports/.test(path) ? 'report' : /^\/files\/./.test(path) || /^\/files\?/.test(path) ? 'folder' : 'page') as 'student' | 'view' | 'report' | 'folder' | 'page';
