// Orders people make by hand: a saved list of ids against what exists today. Unknown ids are skipped, new ones appear
// next to their usual neighbour, and ids that aren't here right now (another team's buttons) keep their place.
export const strings = (v: unknown): string[] => (Array.isArray(v) ? [...new Set(v.filter((x): x is string => typeof x === 'string'))] : []);

/** `lead`, plus what only `base` has, each after its nearest earlier neighbour in `base`. */
function weave(lead: string[], base: string[]) {
  const out = [...lead];
  base.forEach((id, i) => {
    if (out.includes(id)) return;
    let at = 0;
    for (let j = i - 1; j >= 0; j--) { const k = out.indexOf(base[j]); if (k >= 0) { at = k + 1; break; } }
    out.splice(at, 0, id);
  });
  return out;
}

/** What exists (in its usual order), in the person's order. */
export function inOrder<T extends string>(ids: T[], saved: unknown): T[] {
  const mine = strings(saved).filter((x) => (ids as string[]).includes(x));
  return mine.length ? (weave(mine, ids) as T[]) : ids;
}

/** The order to save after a change: saved ids that aren't on screen now are kept where they were. */
export const toSave = (shown: string[], saved: unknown) => weave(shown, strings(saved));

export function move<T>(list: T[], from: number, to: number): T[] {
  if (from < 0 || from >= list.length || to < 0 || to >= list.length) return list;
  const out = [...list];
  out.splice(to, 0, ...out.splice(from, 1));
  return out;
}
