// Bitrix24 Lists (schools, programs, years…): their options, cached for an hour.
import type { Env } from './env';
import type { Portal } from '../shared/portal';
import { bx } from './bitrix/client';
import { OTHER_SCHOOL_NAME, isOtherOption } from '../shared/fieldmeta';

export async function listOptions(env: Env, iblockId: number): Promise<{ id: string; value: string }[]> {
  const key = `iblock:${iblockId}`;
  const cached = await env.CACHE.get(key, 'json').catch(() => null);
  if (cached) return cached as { id: string; value: string }[];
  const out: { id: string; value: string }[] = [];
  for (let start = 0; start < 2000; start += 50) {
    const r = await bx<any[]>(env, 'lists.element.get', { IBLOCK_TYPE_ID: 'lists', IBLOCK_ID: iblockId, start });
    out.push(...r.map((x) => ({ id: String(x.ID), value: String(x.NAME) })));
    if (r.length < 50) break;
  }
  out.sort((a, b) => a.value.localeCompare(b.value));
  await env.CACHE.put(key, JSON.stringify(out), { expirationTtl: 3600 }).catch(() => undefined);
  return out;
}

/** Answers "is this school value the list's Бусад option?" for every school field that has a name field.
 *  Lists that can't be read count as "not Бусад", so a Bitrix24 hiccup never blocks anyone. */
export async function otherChecker(env: Env, portal: Portal, entityTypeIds?: number[]) {
  const iblocks = new Map<string, number>();
  for (const [et, map] of Object.entries(OTHER_SCHOOL_NAME)) {
    if (entityTypeIds && !entityTypeIds.includes(Number(et))) continue;
    for (const school of Object.keys(map)) {
      const id = portal.fields[et]?.[school]?.iblockId;
      if (id) iblocks.set(school, id);
    }
  }
  const other = new Map<number, Set<string>>();
  await Promise.all([...new Set(iblocks.values())].map(async (id) => {
    try { other.set(id, new Set((await listOptions(env, id)).filter((o) => isOtherOption(o.value)).map((o) => o.id))); }
    catch { other.set(id, new Set()); }
  }));
  return (code: string, value: unknown) => {
    const id = iblocks.get(code);
    return !!id && !!other.get(id)?.has(String(value));
  };
}
