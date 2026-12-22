// My private marks on students: a star, coloured labels, a note. Only I see them.
// A student is several records (a deal, then one item per university), so a mark sits on the student, not the record.
import { useMemo } from 'react';
import { usePrefs } from '../prefs/store';
import type { Star, StudentTag, Tint } from '../prefs/data';
import type { Row } from '../lib';
import { cleanTags, isObj, MAX_TAGS, newId, obj, strings } from './clean';

/** The student behind a record: the contact, else the deal, else the record itself. */
export const whoOf = (r: { entityTypeId: number; id: number; contactId?: number | null; contact?: { id: number } | null; parentId2?: number | null; parent?: { entityTypeId?: number; id: number } | null }) => {
  const contact = r.contactId || r.contact?.id;
  if (contact) return `c${contact}`;
  const deal = r.entityTypeId === 2 ? r.id : r.parentId2 || (r.parent && (r.parent.entityTypeId ?? 2) === 2 ? r.parent.id : 0);
  return deal ? `d${deal}` : `${r.entityTypeId}:${r.id}`;
};
type Rec = Parameters<typeof whoOf>[0];
export const markName = (r: { contact?: object | null; title: string }) => (r.contact as { name?: string } | null | undefined)?.name || r.title;

const MAX_STARS = 40;
const MAX_TAGGED = 600;
export const MAX_NOTE = 1000;
/** All notes together: the settings of one person have a size limit on the server. */
const MAX_NOTES = 30_000;

export function useMarks() {
  const [data, set] = usePrefs('data');
  return useMemo(() => {
    const stars = (Array.isArray(data.stars) ? data.stars : []).filter((x) => isObj(x) && Number.isFinite(x.et) && Number.isFinite(x.id));
    const tags = cleanTags(data.tags);
    const byTag = new Map(tags.map((x) => [x.id, x]));
    const tagged = obj(data.studentTags);
    const notes = obj(data.studentNotes);
    const same = (s: Star, r: Rec) => (s.et === r.entityTypeId && s.id === r.id) || (!!s.who && s.who === whoOf(r));
    const starred = (r: Rec) => stars.some((s) => same(s, r));
    const tagsOf = (r: Rec): StudentTag[] => strings(tagged[whoOf(r)]).map((id) => byTag.get(id)).filter((x): x is StudentTag => !!x);
    return {
      stars, tags, starred, tagsOf,
      any: stars.length > 0 || tags.length > 0,
      toggleStar: (r: Rec & { title: string }) => set({
        stars: starred(r) ? stars.filter((s) => !same(s, r)) : [{ et: r.entityTypeId, id: r.id, name: markName(r as Row).slice(0, 80), who: whoOf(r) }, ...stars].slice(0, MAX_STARS),
      }),
      toggleTag: (r: Rec, id: string) => set((d) => {
        const all = obj(d.studentTags); const who = whoOf(r); const cur = strings(all[who]);
        const { [who]: _was, ...rest } = all;
        const next = cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id];
        const out = next.length ? { ...rest, [who]: next } : rest;
        const keys = Object.keys(out);
        for (const k of keys.slice(0, Math.max(0, keys.length - MAX_TAGGED))) delete out[k];
        return { studentTags: Object.keys(out).length ? out : undefined };
      }),
      addTag: (name: string, tint: Tint) => {
        const id = newId();
        if (!name.trim() || tags.length >= MAX_TAGS) return '';
        set({ tags: [...tags, { id, name: name.trim().slice(0, 40), tint }] });
        return id;
      },
      saveTag: (id: string, patch: Partial<StudentTag>) => set({ tags: tags.map((x) => (x.id === id ? { ...x, ...patch } : x)) }),
      removeTag: (id: string) => set((d) => ({
        tags: cleanTags(d.tags).filter((x) => x.id !== id),
        studentTags: Object.fromEntries(Object.entries(obj(d.studentTags)).map(([k, v]) => [k, strings(v).filter((x) => x !== id)] as const).filter(([, v]) => v.length)),
      })),
      noteOf: (r: Rec) => (typeof notes[whoOf(r)] === 'string' ? (notes[whoOf(r)] as string) : ''),
      /** False when all notes together would be too long to save. */
      saveNote: (r: Rec, text: string) => {
        const who = whoOf(r); const { [who]: _was, ...rest } = notes;
        const next = text.trim() ? { ...rest, [who]: text.slice(0, MAX_NOTE) } : rest;
        if (text.trim() && JSON.stringify(next).length > MAX_NOTES) return false;
        set({ studentNotes: Object.keys(next).length ? next : undefined });
        return true;
      },
    };
  }, [data.stars, data.tags, data.studentTags, data.studentNotes, set]);
}
export type Marks = ReturnType<typeof useMarks>;

/** Which marks a list is narrowed to: "star" and label ids; a student with any of them stays. */
export const markOk = (m: Marks, filter: string[], r: Rec) => {
  const f = filter.filter((x) => x === 'star' || m.tags.some((g) => g.id === x));
  return !f.length || (f.includes('star') && m.starred(r)) || m.tagsOf(r).some((g) => f.includes(g.id));
};
