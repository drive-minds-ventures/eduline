import { router } from 'expo-router';

import type { LanguageSchool } from '@/data/types';

/** Two/three-letter badges for the city avatar row (M14). */
export const cityBadge: Record<string, string> = { Сөүл: 'Сө', Пусан: 'Пу', Тэжон: 'Тэ', Инчон: 'Ин', Тэгү: 'Тэг', Кванжу: 'Кв' };

/** Genitive form for "Хаврын элсэлт нээлттэй". */
export const termGenitive: Record<string, string> = { Хавар: 'Хаврын', Зун: 'Зуны', Намар: 'Намрын', Өвөл: 'Өвлийн' };

export type SchoolQuick = 'dorm' | 'installments' | 'spring';
export const schoolQuickOptions: { value: SchoolQuick; label: string }[] = [
  { value: 'dorm', label: 'Дотуур байртай' },
  { value: 'installments', label: 'Хуваан төлөх' },
  { value: 'spring', label: 'Хаврын элсэлт' },
];

export const openTerm = (s: LanguageSchool) => s.terms.find((t) => t.open) ?? null;

const quickMatches: Record<SchoolQuick, (s: LanguageSchool) => boolean> = {
  dorm: (s) => !!s.hasDorm,
  installments: (s) => s.installments,
  spring: (s) => openTerm(s)?.term === 'Хавар',
};

/** The quick filters worth offering: those at least one centre in the list matches (staff may not have filled
 *  in the dorm, payment or open intake yet, and a filter that always finds nothing only confuses). */
export const quickOptionsFor = (list: LanguageSchool[]) => schoolQuickOptions.filter((o) => list.some(quickMatches[o.value]));

export function openIntakeLabel(s: LanguageSchool) {
  const t = openTerm(s);
  return t ? `${termGenitive[t.term] ?? t.term} элсэлт нээлттэй` : null;
}

export function filterSchools(list: LanguageSchool[], query: string, city: string | null, quick: SchoolQuick[]) {
  const q = query.trim().toLowerCase();
  return list.filter(
    (s) =>
      (!city || s.city === city) &&
      quick.every((k) => quickMatches[k](s)) &&
      (!q || [s.name, s.shortName, s.fullName, s.city, s.district].some((x) => x.toLowerCase().includes(q))),
  );
}

export function goToSchool(id: string) {
  router.push({ pathname: '/language-schools/[id]', params: { id } });
}
