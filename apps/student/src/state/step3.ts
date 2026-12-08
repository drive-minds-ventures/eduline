import { create } from 'zustand';

import type { User } from '@/data/types';
import { initialDone, initialValues, type Values } from '@/features/step3/definitions';

export type DocStatus = 'missing' | 'uploading' | 'reviewing' | 'verified';
export type DocState = { status: DocStatus; fileName?: string; size?: string; progress?: number };

type Step3State = {
  /** False until the form is first opened (values depend on the step 2 choice). */
  started: boolean;
  values: Values;
  /** Completed section indexes (0-based). */
  done: number[];
  /** Expanded section, or null when all are collapsed. */
  open: number | null;
  docs: Record<string, DocState>;

  start: (user: User) => void;
  setValue: (key: string, value: string) => void;
  /** Single-choice chips replace, multi-choice chips toggle. */
  pick: (key: string, option: string, multi?: boolean) => void;
  openSection: (i: number | null) => void;
  /** Mark section `i` done and open the next unfinished one. */
  complete: (i: number, total: number) => void;
  /** Simulated upload: progress → "Шалгаж байна". The backend upload replaces this. */
  attach: (docId: string, fileName: string, size: string) => void;
  reset: () => void;
};

const empty = { started: false, values: {}, done: [] as number[], open: null, docs: {} };
let timers: ReturnType<typeof setInterval>[] = [];

/** Demo profiles start with a couple of documents already handled, so M28 shows every status. */
export function seedDocs(user: User): Record<string, DocState> {
  if (!user.id.startsWith('demo-') || user.group === 'academy') return {};
  return {
    passport: { status: 'verified', fileName: 'passport.pdf', size: '1.2MB' },
    diploma: { status: 'reviewing', fileName: 'diploma.jpg', size: '3.4MB' },
  };
}

export const useStep3 = create<Step3State>((set, get) => ({
  ...empty,

  start: (user) => {
    if (get().started) return;
    const done = initialDone(user);
    const open = [0, 1, 2, 3].find((i) => !done.includes(i)) ?? null;
    set({ started: true, values: initialValues(user), done, open, docs: seedDocs(user) });
  },

  setValue: (key, value) => set((s) => ({ values: { ...s.values, [key]: value } })),

  pick: (key, option, multi) =>
    set((s) => {
      if (!multi) return { values: { ...s.values, [key]: option } };
      const list = Array.isArray(s.values[key]) ? (s.values[key] as string[]) : [];
      const next = list.includes(option) ? list.filter((o) => o !== option) : [...list, option];
      return { values: { ...s.values, [key]: next } };
    }),

  openSection: (open) => set({ open }),

  complete: (i, total) =>
    set((s) => {
      const done = s.done.includes(i) ? s.done : [...s.done, i];
      const next = Array.from({ length: total }, (_, k) => (i + 1 + k) % total).find((k) => !done.includes(k));
      return { done, open: next ?? null };
    }),

  attach: (docId, fileName, size) => {
    set((s) => ({ docs: { ...s.docs, [docId]: { status: 'uploading', fileName, size, progress: 0 } } }));
    const timer = setInterval(() => {
      const doc = get().docs[docId];
      if (!doc || doc.status !== 'uploading') return clearInterval(timer);
      const progress = Math.min(100, (doc.progress ?? 0) + 17);
      set((s) => ({
        docs: { ...s.docs, [docId]: progress >= 100 ? { ...doc, status: 'reviewing', progress: undefined } : { ...doc, progress } },
      }));
      if (progress >= 100) clearInterval(timer);
    }, 300);
    timers.push(timer);
  },

  reset: () => {
    timers.forEach(clearInterval);
    timers = [];
    set(empty);
  },
}));

/** Indexes of the form sections done, for the Journey progress ("1/2 хэсэг") — works before the form was opened. */
export function useStep3Progress(user: User | null): number[] {
  const started = useStep3((s) => s.started);
  const done = useStep3((s) => s.done);
  if (!user) return [];
  return started ? done : initialDone(user);
}
