import { create } from 'zustand';

/** What can be bookmarked (heart). M48 lists them. */
export type SavedKind = 'university' | 'program' | 'course' | 'school';

type SavedState = {
  /** Keys are `${kind}:${id}`, newest last. */
  keys: string[];
  toggle: (kind: SavedKind, id: string) => void;
  reset: () => void;
};

export const savedKey = (kind: SavedKind, id: string) => `${kind}:${id}`;

/** Bookmarks for the current user. In memory; the backend will own this later. */
export const useSaved = create<SavedState>((set) => ({
  keys: [],
  toggle: (kind, id) =>
    set((s) => {
      const k = savedKey(kind, id);
      return { keys: s.keys.includes(k) ? s.keys.filter((x) => x !== k) : [...s.keys, k] };
    }),
  reset: () => set({ keys: [] }),
}));

/** Ids saved for one kind, newest first. */
export function useSavedIds(kind: SavedKind) {
  const keys = useSaved((s) => s.keys);
  const prefix = `${kind}:`;
  return keys.filter((k) => k.startsWith(prefix)).map((k) => k.slice(prefix.length)).reverse();
}

export const useIsSaved = (kind: SavedKind, id: string) => useSaved((s) => s.keys.includes(savedKey(kind, id)));
