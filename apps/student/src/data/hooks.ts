/**
 * Data access for screens. Shaped like async queries ({ data, isLoading }) so a real API can replace
 * the mock fixtures later without touching screens.
 */
import { useEffect } from 'react';

import { academyCourses } from './mock/academy';
import { languageSchools } from './mock/languageSchools';
import type { University } from './types';
import { findProgram, loadDetail, loadUniversities, useUniversityData } from './universityData';

type Query<T> = { data: T; isLoading: boolean };
const ok = <T>(data: T): Query<T> => ({ data, isLoading: false });

/* Academy courses (M09, M12, M13) */
export const useAcademyCourses = () => ok(academyCourses);
export const useAcademyCourse = (id: string | undefined) => ok(academyCourses.find((c) => c.id === id) ?? null);

/* Language schools (M10, M14, M15) */
export const useLanguageSchools = (city?: string) =>
  ok(city ? languageSchools.filter((s) => s.city === city) : languageSchools);
export const useLanguageSchool = (id: string | undefined) => ok(languageSchools.find((s) => s.id === id) ?? null);

/* Universities (University Finder data, from the backend: see ./universityData.ts) — filtering/sorting for the
   student happens in src/features/universities/logic.ts so the backend can later take over with query params. */
function useList() {
  useEffect(() => {
    void loadUniversities();
  }, []);
  const status = useUniversityData((s) => s.status);
  return status === 'idle' || status === 'loading';
}

function useDetail(id: string | undefined) {
  useEffect(() => {
    if (id) void loadDetail(id);
  }, [id]);
  return useUniversityData((s) => (id ? (s.details[id] ?? null) : null));
}

/** error: the list couldn't be read at all (offline on first launch); retry() tries again. */
export function useUniversities(): Query<University[]> & { error: boolean; retry: () => void } {
  const isLoading = useList();
  const error = useUniversityData((s) => s.status === 'error');
  return { data: useUniversityData((s) => s.universities), isLoading, error, retry: () => void loadUniversities(true) };
}

/** error: the list couldn't be read at all (offline on first launch). */
export function useUniversity(id: string | undefined) {
  const isLoading = useList();
  const failed = useUniversityData((s) => s.status === 'error');
  const u = useUniversityData((s) => (id ? (s.byId.get(id) ?? null) : null));
  return { data: u, isLoading: isLoading && !u, error: failed && !u };
}

/** error: not_found (no such page) or error (couldn't be read). */
export function useUniversityDetail(id: string | undefined) {
  const d = useDetail(id);
  const error = useUniversityData((s) => (id ? (s.detailErrors[id] ?? null) : null));
  return { data: d, isLoading: !!id && !d && !error, error: d ? null : error };
}

/** error: not_found (no such university page or programme) or error (couldn't be read). */
export function useProgram(id: string | undefined) {
  const listLoading = useList();
  const uid = id?.split('~')[0];
  const detail = useDetail(uid);
  useUniversityData((s) => s.version);
  const listFailed = useUniversityData((s) => s.status === 'error');
  const detailError = useUniversityData((s) => (uid ? (s.detailErrors[uid] ?? null) : null));
  const found = findProgram(id);
  const waiting = listLoading || (!detail && !detailError);
  const error = found || !id ? null : listFailed ? 'error' : (detailError ?? (waiting ? null : 'not_found'));
  return { data: found, isLoading: !!id && !found && !error && waiting, error };
}

export function useUniFields() {
  const isLoading = useList();
  return { data: useUniversityData((s) => s.fields), isLoading };
}

/** When the pages last changed ("2026-10-22"), or null before the list is read. */
export function useUniversitiesUpdated() {
  useList();
  return useUniversityData((s) => s.updated);
}
