import { create } from 'zustand';

import type { UniLevel } from '@/data/types';
import { emptyFilters, type UniFilters } from '@/features/universities/logic';

type ListKey = 'regions' | 'statuses' | 'categories';

type UniversityUiState = {
  filters: UniFilters;
  /** null = follow the user's degree from onboarding. */
  level: UniLevel | null;

  setFilters: (patch: Partial<UniFilters>) => void;
  toggleIn: <K extends ListKey>(key: K, value: UniFilters[K][number]) => void;
  /** Keeps the search text and sort order. */
  clearFilters: () => void;
  setLevel: (l: UniLevel) => void;
  reset: () => void;
};

/** University browsing state (filters, level tab). Reset on sign-out / profile switch. */
export const useUniversityUi = create<UniversityUiState>((set) => ({
  filters: emptyFilters,
  level: null,

  setFilters: (patch) => set((s) => ({ filters: { ...s.filters, ...patch } })),
  toggleIn: (key, value) =>
    set((s) => {
      const list = s.filters[key] as string[];
      const next = list.includes(value) ? list.filter((v) => v !== value) : [...list, value];
      return { filters: { ...s.filters, [key]: next } };
    }),
  clearFilters: () => set((s) => ({ filters: { ...emptyFilters, query: s.filters.query, sort: s.filters.sort } })),
  setLevel: (level) => set({ level }),
  reset: () => set({ filters: emptyFilters, level: null }),
}));
