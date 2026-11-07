import { create } from 'zustand';

import type { Degree } from '@/data/types';
import { emptyFilters, type UniFilters } from '@/features/universities/logic';

type UniversityUiState = {
  filters: UniFilters;
  /** null = follow the user's degree from onboarding. */
  degree: Degree | null;
  /** Saved (bookmarked) university ids. */
  saved: string[];

  setFilters: (patch: Partial<UniFilters>) => void;
  toggleIn: <K extends 'cities' | 'fields'>(key: K, value: UniFilters[K][number]) => void;
  clearFilters: () => void;
  setDegree: (d: Degree) => void;
  toggleSaved: (id: string) => void;
  reset: () => void;
};

/** University browsing state (filters, degree tab, saved). Reset on sign-out / profile switch. */
export const useUniversityUi = create<UniversityUiState>((set) => ({
  filters: emptyFilters,
  degree: null,
  saved: [],

  setFilters: (patch) => set((s) => ({ filters: { ...s.filters, ...patch } })),
  toggleIn: (key, value) =>
    set((s) => {
      const list = s.filters[key] as string[];
      const next = list.includes(value) ? list.filter((v) => v !== value) : [...list, value];
      return { filters: { ...s.filters, [key]: next } };
    }),
  clearFilters: () => set((s) => ({ filters: { ...emptyFilters, query: s.filters.query } })),
  setDegree: (degree) => set({ degree }),
  toggleSaved: (id) => set((s) => ({ saved: s.saved.includes(id) ? s.saved.filter((x) => x !== id) : [...s.saved, id] })),
  reset: () => set({ filters: emptyFilters, degree: null, saved: [] }),
}));
