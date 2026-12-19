import type { StudentForm, StudentFormSection } from '@eduline/api';
import { create } from 'zustand';

import type { User } from '@/data/types';
import { choiceValues, formSections, initialDone, initialValues, type Field, type Values } from '@/features/step3/definitions';
import { api, ApiError } from '@/lib/api';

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

  /** Starts the form once. `newChoice`: the student just picked a school or course, whose answers replace the old ones. */
  start: (user: User, newChoice?: boolean) => void;
  setValue: (key: string, value: string) => void;
  /** Single-choice chips replace, multi-choice chips toggle. */
  pick: (key: string, option: string, multi?: boolean) => void;
  openSection: (i: number | null) => void;
  /** Mark section `i` done and open the next unfinished one. */
  complete: (i: number, total: number) => void;
  /** Simulated upload: progress → "Шалгаж байна". The backend upload replaces this. */
  attach: (docId: string, fileName: string, size: string) => void;
  /** Saves the form now (real accounts); submit marks it sent to the consultant. Resolves to an error text or null. */
  save: (submit?: 'info' | 'visa') => Promise<string | null>;
  reset: () => void;
};

const empty = { started: false, values: {}, done: [] as number[], open: null, docs: {} };
let timers: ReturnType<typeof setInterval>[] = [];

/**
 * Saving (Module: backend forms, PUT /v1/me/form). Real accounts keep the form on the server, so it survives a
 * restart and the consultant sees it on the student's card; demo profiles (no account) stay in memory. The first
 * save starts step 3, which also opens the document box. Typing saves after a pause; finishing a section and
 * sending save at once.
 */
let owner: User | null = null; // whose form is loaded: the account that started it
let pending: ReturnType<typeof setTimeout> | null = null;
let loaded = false; // the server's copy has been read, so a save can't overwrite answers not shown yet
let loading: Promise<boolean> | null = null;
const changed = new Set<string>(); // answers given on this phone before the server's copy was read: they win over it

const MISSING_ERROR = 'Шаардлагатай бичиг баримтаа бүгдийг нь оруулсны дараа илгээнэ үү.';
const SAVE_ERROR = 'Мэдээлэл хадгалагдсангүй. Интернэтээ шалгаад дахин оролдоно уу.';
const firstUnfinished = (done: number[]) => [0, 1, 2, 3].find((i) => !done.includes(i)) ?? null;

const syncs = (user: User | null): user is User => !!user?.account;

/** The questions as the student sees them, for the dashboard: section titles and each field's key and label. */
export function questionSnapshot(user: User): StudentFormSection[] {
  const flat = (f: Field): { key: string; label: string }[] =>
    f.kind === 'row' ? f.fields.flatMap(flat) : f.kind === 'text' || f.kind === 'chips' ? [{ key: f.key, label: f.label }] : [];
  return formSections(user).map((s) => ({ title: s.title, fields: s.fields.flatMap(flat) }));
}

/** Saved answers over the starting values; only strings and lists of strings are kept. */
function merge(user: User, answers: StudentForm['answers']): Values {
  const v: Values = { ...initialValues(user) };
  for (const [k, x] of Object.entries(answers)) {
    if (typeof x === 'string' || (Array.isArray(x) && x.every((i) => typeof i === 'string'))) v[k] = x;
  }
  return v;
}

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

  start: (user, newChoice = false) => {
    const s = get();
    if (s.started && !newChoice) return;
    owner = user;
    const chosen = newChoice ? choiceValues(user) : {};
    Object.keys(chosen).forEach((k) => changed.add(k));
    if (s.started) {
      const done = [...new Set([...s.done, ...initialDone(user)])];
      set({ values: { ...s.values, ...chosen }, done, open: firstUnfinished(done) });
      void get().save();
      return;
    }
    const done = initialDone(user);
    set({ started: true, values: initialValues(user), done, open: firstUnfinished(done), docs: seedDocs(user) });
    if (syncs(user)) void load(user, set, get);
  },

  setValue: (key, value) => {
    changed.add(key);
    set((s) => ({ values: { ...s.values, [key]: value } }));
    later(get);
  },

  pick: (key, option, multi) => {
    changed.add(key);
    set((s) => {
      if (!multi) return { values: { ...s.values, [key]: option } };
      const list = Array.isArray(s.values[key]) ? (s.values[key] as string[]) : [];
      const next = list.includes(option) ? list.filter((o) => o !== option) : [...list, option];
      return { values: { ...s.values, [key]: next } };
    });
    later(get);
  },

  openSection: (open) => set({ open }),

  complete: (i, total) => {
    set((s) => {
      const done = s.done.includes(i) ? s.done : [...s.done, i];
      const next = Array.from({ length: total }, (_, k) => (i + 1 + k) % total).find((k) => !done.includes(k));
      return { done, open: next ?? null };
    });
    void get().save();
  },

  save: async (submit) => {
    if (pending) clearTimeout(pending);
    pending = null;
    const user = owner;
    if (!syncs(user)) return null;
    if (!loaded && !(await load(user, set, get))) return SAVE_ERROR;
    const { values, done } = get();
    try {
      await api<StudentForm>('/v1/me/form', {
        method: 'PUT',
        body: { answers: values, sections: questionSnapshot(user), done, ...(submit ? { submit } : {}) },
      });
      return null;
    } catch (e) {
      if (e instanceof ApiError && e.code === 'documents_missing') return MISSING_ERROR;
      console.warn('[step3] form not saved', e);
      return SAVE_ERROR;
    }
  },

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
    if (pending) clearTimeout(pending);
    pending = null;
    owner = null;
    loaded = false;
    loading = null;
    changed.clear();
    set(empty);
  },
}));

/**
 * Reads the server's copy under what the student did meanwhile. Resolves to false if it couldn't be read; the next
 * save tries again. Calls while one is running share it.
 */
function load(user: User, set: (s: Partial<Step3State>) => void, get: () => Step3State): Promise<boolean> {
  if (loading) return loading;
  const run = api<StudentForm>('/v1/me/form')
    .then((form) => {
      if (loading !== run) return false; // signed out or switched meanwhile
      loaded = true;
      const s = get();
      if (form.started) {
        const mine = Object.fromEntries(Object.entries(s.values).filter(([k]) => changed.has(k)));
        const done = [...new Set([...s.done, ...form.done])];
        // Leave the section the student is in open, unless the server has it finished.
        const open = s.open != null && (!done.includes(s.open) || s.done.includes(s.open)) ? s.open : firstUnfinished(done);
        set({ values: { ...merge(owner ?? user, form.answers), ...mine }, done, open });
      }
      // The first save (the student is on step 3 now), or what they answered while this was loading.
      if (!form.started || changed.size > 0) void get().save();
      return true;
    })
    .catch((e) => {
      console.warn('[step3] form not loaded', e);
      return false;
    })
    .finally(() => {
      if (loading === run) loading = null;
    });
  loading = run;
  return run;
}

/** Saves 1.5 s after the last keystroke or chip. */
function later(get: () => Step3State) {
  if (!syncs(owner)) return;
  if (pending) clearTimeout(pending);
  pending = setTimeout(() => void get().save(), 1500);
}

/** Indexes of the form sections done, for the Journey progress ("1/2 хэсэг") — works before the form was opened. */
export function useStep3Progress(user: User | null): number[] {
  const started = useStep3((s) => s.started);
  const done = useStep3((s) => s.done);
  if (!user) return [];
  return started ? done : initialDone(user);
}
