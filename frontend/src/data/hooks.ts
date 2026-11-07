/**
 * Data access for screens. Shaped like async queries ({ data, isLoading }) so a real API can replace
 * the mock fixtures later without touching screens.
 */
import { academyCourses, languageSchools, latestNews } from './mock/home';
import { programs, universities } from './mock/universities';
import type { Degree, Group } from './types';

type Query<T> = { data: T; isLoading: false };
const ok = <T>(data: T): Query<T> => ({ data, isLoading: false });

export const useAcademyCourses = () => ok(academyCourses);
export const useLanguageSchools = (city?: string) =>
  ok(city ? languageSchools.filter((s) => s.city === city) : languageSchools);
export const useLatestNews = (group: Group) => ok(group === 'academy' ? latestNews.academy : latestNews.default);

/* Universities — filtering/sorting for the student happens in src/features/universities/logic.ts
   so the backend can later take over with query params. */
export const useUniversities = () => ok(universities);
export const useUniversity = (id: string | undefined) => ok(universities.find((u) => u.id === id) ?? null);
export const useUniversityPrograms = (universityId: string | undefined, degree: Degree) =>
  ok(programs.filter((p) => p.universityId === universityId && p.degree === degree));
export const useProgram = (id: string | undefined) => ok(programs.find((p) => p.id === id) ?? null);
