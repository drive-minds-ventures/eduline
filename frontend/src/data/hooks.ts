/**
 * Data access for screens. Shaped like async queries ({ data, isLoading }) so a real API can replace
 * the mock fixtures later without touching screens.
 */
import { academyCourses, languageSchools, latestNews, matchedUniversities } from './mock/home';
import type { Group } from './types';

type Query<T> = { data: T; isLoading: false };
const ok = <T>(data: T): Query<T> => ({ data, isLoading: false });

export const useAcademyCourses = () => ok(academyCourses);
export const useLanguageSchools = (city?: string) =>
  ok(city ? languageSchools.filter((s) => s.city === city) : languageSchools);
export const useMatchedUniversities = () => ok(matchedUniversities);
export const useLatestNews = (group: Group) => ok(group === 'academy' ? latestNews.academy : latestNews.default);
