/**
 * Data access for screens. Shaped like async queries ({ data, isLoading }) so a real API can replace
 * the mock fixtures later without touching screens.
 */
import { academyCourses } from './mock/academy';
import { latestNews } from './mock/home';
import { languageSchools } from './mock/languageSchools';
import { findProgram, findUniversity, loadUniversityDetail, uniFields, universities } from './universityData';
import type { Group } from './types';

type Query<T> = { data: T; isLoading: false };
const ok = <T>(data: T): Query<T> => ({ data, isLoading: false });

export const useLatestNews = (group: Group) => ok(group === 'academy' ? latestNews.academy : latestNews.default);

/* Academy courses (M09, M12, M13) */
export const useAcademyCourses = () => ok(academyCourses);
export const useAcademyCourse = (id: string | undefined) => ok(academyCourses.find((c) => c.id === id) ?? null);

/* Language schools (M10, M14, M15) */
export const useLanguageSchools = (city?: string) =>
  ok(city ? languageSchools.filter((s) => s.city === city) : languageSchools);
export const useLanguageSchool = (id: string | undefined) => ok(languageSchools.find((s) => s.id === id) ?? null);

/* Universities (University Finder data) — filtering/sorting for the student happens in
   src/features/universities/logic.ts so the backend can later take over with query params. */
export const useUniversities = () => ok(universities);
export const useUniversity = (id: string | undefined) => ok(findUniversity(id));
export const useUniversityDetail = (id: string | undefined) => ok(loadUniversityDetail(id));
export const useProgram = (id: string | undefined) => ok(findProgram(id));
export const useUniFields = () => ok(uniFields);
