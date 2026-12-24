import AsyncStorage from '@react-native-async-storage/async-storage';
import { create } from 'zustand';

/** What can be bookmarked (heart). M48 lists them. */
export type SavedKind = 'university' | 'program' | 'course' | 'school';

type SavedState = {
  /** Keys are `${kind}:${id}`, newest last. */
  keys: string[];
  /** Whose list this is; null while nobody is signed in. */
  owner: string | null;
  toggle: (kind: SavedKind, id: string) => void;
  /** Shows the account's list, kept on this phone. */
  load: (accountId: string) => Promise<void>;
  /** Signed out: the list is no longer shown, but stays on the phone for the next sign-in. */
  reset: () => void;
  /** The account was deleted: its list goes too. */
  forget: () => void;
};

export const savedKey = (kind: SavedKind, id: string) => `${kind}:${id}`;

const storageKey = (accountId: string) => `eduline.saved.${accountId}`;

/** Bookmarks for the current user, kept on this phone per account (the server doesn't have them). */
export const useSaved = create<SavedState>((set, get) => ({
  keys: [],
  owner: null,
  toggle: (kind, id) => {
    const k = savedKey(kind, id);
    const { keys, owner } = get();
    const next = keys.includes(k) ? keys.filter((x) => x !== k) : [...keys, k];
    set({ keys: next });
    if (owner) void AsyncStorage.setItem(storageKey(owner), JSON.stringify(next)).catch(() => undefined);
  },
  load: async (accountId) => {
    if (get().owner === accountId) return;
    const stored = await AsyncStorage.getItem(storageKey(accountId)).catch(() => null);
    let keys: string[] = [];
    try {
      const parsed: unknown = JSON.parse(stored ?? '[]');
      if (Array.isArray(parsed)) keys = parsed.filter((k): k is string => typeof k === 'string');
    } catch {
      // unreadable: start with an empty list
    }
    set({ owner: accountId, keys });
  },
  reset: () => set({ keys: [], owner: null }),
  forget: () => {
    const { owner } = get();
    if (owner) void AsyncStorage.removeItem(storageKey(owner)).catch(() => undefined);
    set({ keys: [], owner: null });
  },
}));

/** Ids saved for one kind, newest first. */
export function useSavedIds(kind: SavedKind) {
  const keys = useSaved((s) => s.keys);
  const prefix = `${kind}:`;
  return keys.filter((k) => k.startsWith(prefix)).map((k) => k.slice(prefix.length)).reverse();
}

export const useIsSaved = (kind: SavedKind, id: string) => useSaved((s) => s.keys.includes(savedKey(kind, id)));
