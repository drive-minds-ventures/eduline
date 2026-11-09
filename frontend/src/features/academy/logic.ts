import type { AcademyCourse, CourseLevel, User } from '@/data/types';

export type LevelFilter = 'all' | CourseLevel;

export const levelOptions: { value: LevelFilter; label: string }[] = [
  { value: 'all', label: 'Бүгд' },
  { value: 'beginner', label: 'Анхан' },
  { value: 'intermediate', label: 'Дунд' },
  { value: 'topik', label: 'TOPIK' },
];

export type CourseQuick = 'evening' | 'weekend' | 'installments' | 'online';

export const quickOptions: { value: CourseQuick; label: string }[] = [
  { value: 'evening', label: 'Оройн анги' },
  { value: 'weekend', label: 'Амралтын өдөр' },
  { value: 'installments', label: 'Хуваан төлөх' },
  { value: 'online', label: 'Онлайн' },
];

/** The level that fits the student's self-reported TOPIK (M07). */
export function recommendedLevel(user: User): CourseLevel {
  if (user.topik.includes('5') || user.topik.includes('6')) return 'topik';
  if (user.topik.includes('3') || user.topik.includes('4')) return 'intermediate';
  return 'beginner';
}

export const isRecommended = (c: AcademyCourse, user: User) => c.level === recommendedLevel(user);

export function filterCourses(list: AcademyCourse[], query: string, level: LevelFilter, quick: CourseQuick[]) {
  const q = query.trim().toLowerCase();
  return list.filter(
    (c) =>
      (level === 'all' || c.level === level) &&
      quick.every((k) => c[k]) &&
      (!q || [c.title, c.subtitle, c.times, c.location].some((s) => s.toLowerCase().includes(q))),
  );
}

/** Recommended level first, then the rest in catalogue order. */
export function sortCourses(list: AcademyCourse[], user: User) {
  return [...list].sort((a, b) => Number(isRecommended(b, user)) - Number(isRecommended(a, user)));
}

export const goToCourse = (id: string) => ({ pathname: '/academy/[id]', params: { id } }) as const;

/** Short target label for a level, eg. "Танд тохирно · TOPIK 3–4". */
export const levelTarget: Record<CourseLevel, string> = {
  beginner: 'Эхнээс нь',
  intermediate: 'TOPIK 3–4',
  topik: 'TOPIK 5–6',
};
