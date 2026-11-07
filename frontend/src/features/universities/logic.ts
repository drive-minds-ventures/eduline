import type { ApplyFrom, City, Degree, FieldOfStudy, ProgramRequirement, University, User } from '@/data/types';

/* ───────────── Filters (M16 chips + M18 sheet) ───────────── */

export type LanguageFilter = 'none' | 'topikUpTo3' | 'topik4' | 'ielts';

export type UniFilters = {
  query: string;
  cities: City[];
  fields: FieldOfStudy[];
  language: LanguageFilter | null;
  scholarship: boolean;
  dorm: boolean;
  /** Only meaningful when applying from Mongolia (D-2 visa). */
  accredited: boolean;
  english: boolean;
};

export const emptyFilters: UniFilters = {
  query: '',
  cities: [],
  fields: [],
  language: null,
  scholarship: false,
  dorm: false,
  accredited: false,
  english: false,
};

export const cityOptions: City[] = ['Сөүл', 'Кёнги', 'Пусан', 'Тэжон', 'Бусад'];

export const fieldOptions: { value: FieldOfStudy; label: string }[] = [
  { value: 'business', label: 'Бизнес' },
  { value: 'engineering', label: 'Инженер' },
  { value: 'it', label: 'IT' },
  { value: 'arts', label: 'Урлаг, дизайн' },
  { value: 'social', label: 'Нийгмийн ухаан' },
  { value: 'medicine', label: 'Анагаах' },
];

export const languageOptions: { value: LanguageFilter; label: string }[] = [
  { value: 'none', label: 'Шаардлагагүй' },
  { value: 'topikUpTo3', label: 'TOPIK 3 хүртэл' },
  { value: 'topik4', label: 'TOPIK 4+' },
  { value: 'ielts', label: 'IELTS' },
];

export const degreeOptions: { value: Degree; label: string }[] = [
  { value: 'ba', label: 'Бакалавр' },
  { value: 'ma', label: 'Магистр' },
  { value: 'phd', label: 'Доктор' },
];

export const degreeLabel: Record<Degree, string> = { ba: 'Бакалавр', ma: 'Магистр', phd: 'Доктор' };

/** Number of active filter groups — shown as the badge on the filter button. */
export function activeFilterCount(f: UniFilters, applyFrom: ApplyFrom) {
  return [
    f.cities.length > 0,
    f.fields.length > 0,
    f.language != null,
    f.scholarship,
    f.dorm,
    applyFrom === 'mn' && f.accredited,
    f.english,
  ].filter(Boolean).length;
}

export function filterUniversities(list: University[], f: UniFilters, degree: Degree, applyFrom: ApplyFrom) {
  const q = f.query.trim().toLowerCase();
  return list.filter((u) => {
    if (!u.degrees.includes(degree)) return false;
    if (q && ![u.name, u.city, u.district].some((s) => s.toLowerCase().includes(q))) return false;
    if (f.cities.length && !f.cities.includes(u.city)) return false;
    if (f.fields.length && !f.fields.some((x) => u.fields.includes(x))) return false;
    if (f.language === 'none' && u.topikMin != null) return false;
    if (f.language === 'topikUpTo3' && (u.topikMin == null || u.topikMin > 3)) return false;
    if (f.language === 'topik4' && (u.topikMin == null || u.topikMin < 4)) return false;
    if (f.language === 'ielts' && u.ieltsMin == null) return false;
    if (f.scholarship && !u.hasScholarship) return false;
    if (f.dorm && !u.hasDorm) return false;
    if (applyFrom === 'mn' && f.accredited && !u.accredited) return false;
    if (f.english && !u.englishTaught) return false;
    return true;
  });
}

/* ───────────── Matching to the student ───────────── */

/** "TOPIK 3–4" → 3 · "TOPIK 1–2" → 1 · "Мэдэхгүй" → 0 */
export function userTopikLevel(user: User) {
  const m = user.topik.match(/(\d)/);
  return m ? Number(m[1]) : 0;
}

/** "Танд тохирно" — the student's TOPIK already meets the university minimum. */
export function isMatched(u: University, user: User) {
  const level = userTopikLevel(user);
  return level > 0 && u.topikMin != null && u.topikMin <= level;
}

/** Sort: matched first, then accredited (from Mongolia), then by name. */
export function sortForUser(list: University[], user: User) {
  return [...list].sort((a, b) => {
    const m = Number(isMatched(b, user)) - Number(isMatched(a, user));
    if (m) return m;
    if (user.applyFrom === 'mn') {
      const acc = Number(b.accredited) - Number(a.accredited);
      if (acc) return acc;
    }
    return a.name.localeCompare(b.name);
  });
}

export function languageRequirementLabel(u: University) {
  const parts = [u.topikMin != null ? `TOPIK ${u.topikMin}+` : null, u.ieltsMin != null ? `IELTS ${u.ieltsMin}+` : null].filter(Boolean);
  return parts.length ? parts.join(' · ') : 'Шаардлагагүй';
}

/* ───────────── Program requirements vs the student (M20) ───────────── */

export type RequirementStatus = 'ok' | 'warn' | 'pending';

export function requirementStatus(req: ProgramRequirement, user: User): { status: RequirementStatus; detail: string } {
  switch (req.kind) {
    case 'education':
      return { status: 'ok', detail: req.detail };
    case 'topik': {
      const level = userTopikLevel(user);
      const need = req.level ?? 0;
      if (level >= need) return { status: 'ok', detail: `Таных: TOPIK ${level} — шаардлага хангаж байна` };
      if (level === 0) return { status: 'warn', detail: 'Таны түвшин тодорхойгүй — TOPIK шалгалт өгөх хэрэгтэй' };
      return { status: 'warn', detail: `Таных: TOPIK ${level} — элсэхээс өмнө ${need - level} түвшин ахих хэрэгтэй` };
    }
    case 'ielts':
      return { status: 'pending', detail: 'IELTS оноогоо 3-р алхамд оруулна' };
    default:
      return { status: 'pending', detail: req.detail };
  }
}
