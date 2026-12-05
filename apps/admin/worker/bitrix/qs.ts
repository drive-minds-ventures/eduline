// PHP-style query strings, as Bitrix24 expects inside `batch` commands: a[b][0]=c
export function encode(params: unknown, prefix = ''): string {
  const parts: string[] = [];
  const add = (key: string, v: unknown) => {
    if (v === undefined) return;
    if (v === null) { parts.push(`${encodeURIComponent(key)}=`); return; }
    if (typeof v === 'object') {
      const entries = Array.isArray(v) ? v.map((x, i) => [String(i), x] as const) : Object.entries(v as object);
      if (entries.length === 0) { parts.push(`${encodeURIComponent(key)}=`); return; }
      for (const [k, x] of entries) add(`${key}[${k}]`, x);
      return;
    }
    if (typeof v === 'boolean') { parts.push(`${encodeURIComponent(key)}=${v ? 'Y' : 'N'}`); return; }
    parts.push(`${encodeURIComponent(key)}=${encodeURIComponent(String(v))}`);
  };
  if (params && typeof params === 'object' && !prefix) {
    for (const [k, v] of Object.entries(params as object)) add(k, v);
  } else add(prefix, params);
  return parts.join('&');
}

/** The reverse of encode, for the fake portal and for Bitrix24's form-encoded event posts. */
export function decode(query: string): Record<string, unknown> {
  const root: Record<string, unknown> = {};
  for (const pair of query.split('&')) {
    if (!pair) continue;
    const eq = pair.indexOf('=');
    const rawKey = decodeURIComponent((eq < 0 ? pair : pair.slice(0, eq)).replace(/\+/g, ' '));
    const value = eq < 0 ? '' : decodeURIComponent(pair.slice(eq + 1).replace(/\+/g, ' '));
    const keys = rawKey.replace(/\]/g, '').split('[');
    let node: Record<string, unknown> = root;
    keys.forEach((k, i) => {
      if (i === keys.length - 1) node[k] = value;
      else node = (node[k] ||= {}) as Record<string, unknown>;
    });
  }
  return arrays(root) as Record<string, unknown>;
}

function arrays(v: unknown): unknown {
  if (!v || typeof v !== 'object') return v;
  const o = v as Record<string, unknown>;
  const keys = Object.keys(o);
  const isArr = keys.length > 0 && keys.every((k, i) => k === String(i));
  if (isArr) return keys.map((k) => arrays(o[k]));
  for (const k of keys) o[k] = arrays(o[k]);
  return o;
}
