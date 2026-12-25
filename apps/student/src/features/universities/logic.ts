import { getUniFields } from '@/data/universityData';
import type {
  AdmissionRound,
  AdmissionStatus,
  Degree,
  FieldCategory,
  LanguageRequirement,
  Region,
  ScholarshipSection,
  UniLevel,
  University,
  UniversityDetail,
  UniProgram,
  User,
} from '@/data/types';

/* ───────────── Formatting ───────────── */

export const krw = (n: number | null | undefined) => (n == null ? '-' : `₩${n.toLocaleString('en-US')}`);

/** 4198000 → "₩4.2 сая" */
export function krwShort(n: number | null | undefined) {
  if (n == null) return '-';
  const m = n / 1e6;
  return `₩${m.toFixed(m >= 10 ? 1 : 2).replace(/\.?0+$/, '')} сая`;
}

/** "₩3.83–5.89 сая" */
export function tuitionRange(u: Pick<University, 'tuitionMin' | 'tuitionMax'>) {
  if (!u.tuitionMin) return 'Заагаагүй';
  if (!u.tuitionMax || u.tuitionMax <= u.tuitionMin) return krwShort(u.tuitionMin);
  return `${krwShort(u.tuitionMin).replace(' сая', '')}–${krwShort(u.tuitionMax).slice(1)}`;
}

/** "2026-12-02" → "12-р сарын 2" (or with year). */
export function fmtDate(iso: string | null | undefined, withYear = false) {
  if (!iso) return '-';
  const [y, m, d] = iso.split('-').map(Number);
  return `${withYear ? `${y} оны ` : ''}${m}-р сарын ${d}`;
}

const pad2 = (n: number) => String(n).padStart(2, '0');
export function todayIso(now = new Date()) {
  return `${now.getFullYear()}-${pad2(now.getMonth() + 1)}-${pad2(now.getDate())}`;
}

export function daysTo(iso: string | null | undefined, today = todayIso()) {
  if (!iso) return null;
  return Math.round((Date.parse(`${iso}T00:00:00`) - Date.parse(`${today}T00:00:00`)) / 864e5);
}

export function daysLeftLabel(iso: string | null | undefined) {
  const d = daysTo(iso);
  if (d == null || d < 0) return '';
  return d === 0 ? 'Өнөөдөр хаагдана' : `${d} хоног үлдсэн`;
}

/* ───────────── Labels ───────────── */

export const levelLabel: Record<UniLevel, string> = { undergrad: 'Бакалавр', grad: 'Магистр, доктор', college: 'Коллеж' };

export const levelOptions: { value: UniLevel; label: string }[] = [
  { value: 'undergrad', label: 'Бакалавр' },
  { value: 'grad', label: 'Магистр, доктор' },
  { value: 'college', label: 'Коллеж' },
];

/** Onboarding degree → which university pages to show first. */
export const levelForDegree = (d: Degree): UniLevel => (d === 'ba' ? 'undergrad' : 'grad');

export const regionLabel: Record<Region, string> = {
  Seoul: 'Сөүл',
  Incheon: 'Инчон',
  Gyeonggi: 'Кёнги',
  Daegu: 'Тэгү',
  Busan: 'Пусан',
  Daejeon: 'Тэжон',
  Chungnam: 'Чүннам',
  Gyeongbuk: 'Кёнбук',
};
export const regionOptions = Object.keys(regionLabel) as Region[];

export const statusLabel: Record<AdmissionStatus, string> = { open: 'Одоо нээлттэй', upcoming: 'Удахгүй нээгдэнэ', closed: 'Хаагдсан' };
export const statusTone = { open: 'success', upcoming: 'warning', closed: 'neutral' } as const;

export const interviewLabel: Record<University['interview'], string> = {
  yes: 'Бүх өргөдөл гаргагчид ярилцлагатай',
  some: 'Заримд нь ярилцлага / шалгалт',
  no: 'Ярилцлага заагаагүй',
};

export const categoryLabel: Record<FieldCategory, string> = {
  eng: 'Инженер, IT',
  sci: 'Байгалийн ухаан',
  health: 'Эрүүл мэнд, спорт',
  biz: 'Бизнес, эдийн засаг',
  soc: 'Нийгэм, хууль',
  hum: 'Хүмүүнлэг, хэл',
  art: 'Урлаг, дизайн',
  arch: 'Архитектур',
  edu: 'Боловсрол',
  svc: 'Аялал, хоол, гоо сайхан',
  other: 'Чөлөөт сонголт',
};
export const categoryOptions = (Object.keys(categoryLabel) as FieldCategory[]).filter((c) => c !== 'other');

export const agencyLabel = (u: University) => (u.agencyFee == null ? '-' : u.agencyFee === 0 ? 'Үнэгүй' : krw(u.agencyFee));

export const scholarshipSections: { value: ScholarshipSection; title: string; description: string }[] = [
  { value: 'new', title: 'Шинэ элсэгчдэд', description: 'Элсэн орохдоо авах тэтгэлэг – ихэвчлэн эхний улиралд, элсэх үеийн хэлний оноо, үнэлгээгээр олгоно.' },
  { value: 'enrolled', title: 'Суралцаж буй оюутнуудад', description: 'Улирал бүр голч дүн болон TOPIK түвшингээр дахин тогтоогдоно.' },
  { value: 'both', title: 'Элсэлт болон суралцах хугацаанд', description: 'Эхний улирлаас эхлэн улирал бүр үргэлжилнэ.' },
  { value: 'other', title: 'Бусад тэтгэлэг, дэмжлэг', description: 'Гэр бүлийн гишүүд, төгсөгч, зөвлөмж, TOPIK ахиулсны урамшуулал г.м.' },
];

/** Labels and grouping for UniversityDetail.overview (keys are the guide's English labels). */
export const overviewGroups: { title: string; keys: [key: string, label: string][] }[] = [
  {
    title: 'Элсэлтийн үндсэн мэдээлэл',
    keys: [
      ['Intake', 'Элсэлт'],
      ['Campus / location', 'Кампус / байршил'],
      ['Degree levels offered', 'Санал болгох зэрэг'],
      ['Semester start', 'Хичээл эхлэх'],
      ['Application fee (KRW)', 'Өргөдлийн хураамж (вон)'],
      ['Tuition payment / registration', 'Төлбөр төлөх / бүртгэл'],
    ],
  },
  {
    title: 'Шалгаруулалт',
    keys: [
      ['Selection method', 'Шалгаруулалтын арга'],
      ['Interview / entrance exam?', 'Ярилцлага / элсэлтийн шалгалт'],
      ['Gender restriction', 'Хүйсийн хязгаарлалт'],
    ],
  },
  {
    title: 'Тавигдах шаардлага',
    keys: [
      ['Nationality requirement', 'Иргэншил'],
      ['Academic eligibility – Freshman', 'Боловсрол – 1-р курс'],
      ['Academic eligibility – Transfer', 'Боловсрол – шилжилт'],
      ["Academic eligibility – Master's", 'Боловсрол – магистр'],
      ['Academic eligibility – PhD', 'Боловсрол – доктор'],
      ['Professor contact / recommendation', 'Багштай холбогдох / тодорхойлолт'],
    ],
  },
  {
    title: 'Хэлний шаардлага',
    keys: [
      ['TOPIK requirement', 'TOPIK'],
      ['Korean language institute alternative', 'Хэлний сургуулийн хувилбар'],
      ['English-track requirement', 'Англи хөтөлбөр'],
      ['Other accepted language scores / proofs', 'Бусад хүлээн авах оноо'],
      ['Language exceptions & post-admission obligations', 'Үл хамаарах тохиолдол, элссэний дараах үүрэг'],
    ],
  },
  {
    title: 'Бичиг баримт, санхүү',
    keys: [
      ['Financial requirement', 'Санхүүгийн шаардлага'],
      ['Key document rules', 'Бичиг баримтын гол дүрэм'],
      ['Where to apply / submit', 'Хаана өргөдөл гаргах'],
      ['Contact', 'Холбоо барих'],
    ],
  },
  { title: 'Тэмдэглэл', keys: [['Notes / recent changes', 'Сүүлийн өөрчлөлт']] },
];

/* ───────────── Admission status (recomputed from today's date) ───────────── */

export type RoundState = 'open' | 'upcoming' | 'closed' | 'other';

export function roundState(r: AdmissionRound, today = todayIso()): RoundState {
  if (r.otherIntake) return 'other';
  const closed = r.closed || (r.end != null && r.end < today);
  if (closed || r.end == null) return 'closed';
  return r.start != null && r.start > today ? 'upcoming' : 'open';
}

export function admission(u: University, today = todayIso()): { status: AdmissionStatus; nextDeadline: string | null } {
  const states = u.rounds.map((r) => roundState(r, today));
  const ends = u.rounds
    .filter((r, i) => states[i] === 'open' || states[i] === 'upcoming')
    .map((r) => r.end as string)
    .sort();
  const status: AdmissionStatus = states.includes('open') ? 'open' : states.includes('upcoming') ? 'upcoming' : 'closed';
  return { status, nextDeadline: ends[0] ?? null };
}

/** "Одоо нээлттэй · 12-р сарын 2 (24 хоног)" */
export function admissionLine(u: University) {
  const { status, nextDeadline } = admission(u);
  if (!nextDeadline) return statusLabel[status];
  const d = daysTo(nextDeadline);
  return `${statusLabel[status]} · ${fmtDate(nextDeadline)}${d != null && d <= 14 ? ` (${d === 0 ? 'өнөөдөр' : `${d} хоног`})` : ''}`;
}

/* ───────────── Language ───────────── */

/** Short value for a tile: "TOPIK 3+", "Дурын", "TOPIK 4*" (only at graduation), "—". */
export function topikShort(L: LanguageRequirement) {
  if (L.topik == null) return L.level != null ? `Хэлний сург. ${L.level}+` : L.ielts != null ? `IELTS ${L.ielts.toFixed(1)}+` : '-';
  if (L.topik === 0) return L.grad ? `TOPIK ${L.grad} (төгсөхөд)` : 'Дурын түвшин';
  return `TOPIK ${L.topik}+`;
}

/** "TOPIK 3+ · Хэлний сургууль 4+ · IELTS 5.5+" — any one route is enough. */
export function languageRoutes(L: LanguageRequirement) {
  return [
    L.topik != null ? (L.topik === 0 ? (L.grad ? `TOPIK ${L.grad} (төгсөхөд)` : 'TOPIK дурын') : `TOPIK ${L.topik}+`) : null,
    L.level != null ? (L.level === 0 ? 'Хэлний сургууль төгссөн' : `Хэлний сургууль ${L.level}+`) : null,
    L.ielts != null ? (L.ielts === 0 ? 'IELTS дурын' : `IELTS ${L.ielts.toFixed(1)}+`) : null,
  ]
    .filter(Boolean)
    .join(' · ');
}

/** Admission possible without a TOPIK score (language institute level, own exam, or no score). */
export const noTopikRoute = (u: University) => u.lang.level != null || !!u.lang.route || u.lang.noScore || u.topikNotRequired;

/** "TOPIK 3–4" → 3 · "TOPIK 1–2" → 1 · "Мэдэхгүй" → 0 */
export function userTopikLevel(user: User) {
  const m = user.topik.match(/(\d)/);
  return m ? Number(m[1]) : 0;
}

/** Meets at least one language route with the given TOPIK (exam / no-score routes count too). */
export function topikEligible(u: University, topik: number) {
  const L = u.lang;
  if (L.topik != null && topik >= L.topik) return true;
  return !!L.route || L.noScore;
}

/** "Танд тохирно" — the student's TOPIK already meets the TOPIK route. */
export function isMatched(u: University, user: User) {
  const level = userTopikLevel(user);
  return level > 0 && u.lang.topik != null && u.lang.topik <= level;
}

/* ───────────── Filters (M16 chips + M18 sheet) ───────────── */

export type SortKey = 'deadline' | 'name' | 'tuition' | 'scholarship' | 'topik';
export type InterviewFilter = 'any' | 'notAll' | 'none';
export type GenderFilter = 'any' | 'coed' | 'women';

export type UniFilters = {
  query: string;
  regions: Region[];
  statuses: AdmissionStatus[];
  categories: FieldCategory[];
  /** Show where I meet a language route with this TOPIK. */
  myTopik: number | null;
  noTopik: boolean;
  english: boolean;
  /** Max tuition per semester in KRW. */
  tuitionMax: number | null;
  scholMin: number;
  interview: InterviewFilter;
  gender: GenderFilter;
  dorm: boolean;
  agencyFree: boolean;
  sort: SortKey;
};

export const emptyFilters: UniFilters = {
  query: '',
  regions: [],
  statuses: [],
  categories: [],
  myTopik: null,
  noTopik: false,
  english: false,
  tuitionMax: null,
  scholMin: 0,
  interview: 'any',
  gender: 'any',
  dorm: false,
  agencyFree: false,
  sort: 'deadline',
};

export const statusOptions: AdmissionStatus[] = ['open', 'upcoming', 'closed'];
export const tuitionOptions = [3_000_000, 4_000_000, 5_000_000, 6_000_000];
export const scholarshipOptions = [30, 50, 100];
export const sortOptions: { value: SortKey; label: string }[] = [
  { value: 'deadline', label: 'Эцсийн хугацаа' },
  { value: 'name', label: 'Нэр' },
  { value: 'tuition', label: 'Төлбөр бага' },
  { value: 'scholarship', label: 'Тэтгэлэг их' },
  { value: 'topik', label: 'TOPIK бага' },
];
export const interviewOptions: { value: InterviewFilter; label: string }[] = [
  { value: 'any', label: 'Дурын' },
  { value: 'notAll', label: 'Бүгдэд заавал биш' },
  { value: 'none', label: 'Ярилцлагагүй' },
];
export const genderOptions: { value: GenderFilter; label: string }[] = [
  { value: 'any', label: 'Дурын' },
  { value: 'coed', label: 'Холимог' },
  { value: 'women', label: 'Зөвхөн эмэгтэй' },
];

/** Number of active filter groups — shown as the badge on the filter button. */
export function activeFilterCount(f: UniFilters) {
  return [
    f.regions.length > 0,
    f.statuses.length > 0,
    f.categories.length > 0,
    f.myTopik != null,
    f.noTopik,
    f.english,
    f.tuitionMax != null,
    f.scholMin > 0,
    f.interview !== 'any',
    f.gender !== 'any',
    f.dorm,
    f.agencyFree,
  ].filter(Boolean).length;
}

const fieldCategory = (key: string) => getUniFields()[key]?.cat ?? 'other';

/** How many schools the pages belong to: a school's bachelor's and graduate pages share its slug. */
export const schoolCount = (pages: University[]) => new Set(pages.map((u) => u.slug)).size;

export function filterUniversities(list: University[], f: UniFilters, level: UniLevel, today = todayIso()) {
  const words = f.query.trim().toLowerCase().split(/\s+/).filter(Boolean);
  return list.filter((u) => {
    if (u.level !== level) return false;
    if (words.length) {
      const text = `${u.name} ${u.koreanName ?? ''} ${u.campus ?? ''} ${regionLabel[u.region]} ${u.region} ${u.search}`.toLowerCase();
      if (!words.every((w) => text.includes(w))) return false;
    }
    if (f.regions.length && !f.regions.includes(u.region)) return false;
    if (f.statuses.length && !f.statuses.includes(admission(u, today).status)) return false;
    if (f.categories.length && !u.fields.some((k) => f.categories.includes(fieldCategory(k)))) return false;
    if (f.myTopik != null && !topikEligible(u, f.myTopik)) return false;
    if (f.noTopik && !noTopikRoute(u)) return false;
    if (f.english && !u.english) return false;
    if (f.tuitionMax != null && u.tuitionMin != null && u.tuitionMin > f.tuitionMax) return false;
    if (f.scholMin > 0 && u.scholMax < f.scholMin) return false;
    if (f.interview === 'notAll' && u.interview === 'yes') return false;
    if (f.interview === 'none' && u.interview !== 'no') return false;
    if (f.gender === 'coed' && u.womenOnly) return false;
    if (f.gender === 'women' && !u.womenOnly) return false;
    if (f.dorm && !u.hasDormFees) return false;
    if (f.agencyFree && u.agencyFee !== 0) return false;
    return true;
  });
}

export function sortUniversities(list: University[], sort: SortKey, today = todayIso()) {
  const deadline = (u: University) => admission(u, today).nextDeadline ?? '9999';
  const cmp: Record<SortKey, (a: University, b: University) => number> = {
    deadline: (a, b) => deadline(a).localeCompare(deadline(b)) || a.name.localeCompare(b.name),
    name: (a, b) => a.name.localeCompare(b.name),
    tuition: (a, b) => (a.tuitionMin ?? 1e12) - (b.tuitionMin ?? 1e12),
    scholarship: (a, b) => b.scholMax - a.scholMax || a.name.localeCompare(b.name),
    topik: (a, b) => (a.lang.topik ?? 9) - (b.lang.topik ?? 9) || (a.lang.level ?? 9) - (b.lang.level ?? 9),
  };
  return [...list].sort(cmp[sort]);
}

/** Home carousel: the student's level, open/upcoming first, matched first. */
export function homePicks(list: University[], user: User, count = 6) {
  const level = levelForDegree(user.degree);
  const rank = (u: University) => {
    const s = admission(u).status;
    return (s === 'open' ? 0 : s === 'upcoming' ? 2 : 4) + (isMatched(u, user) ? 0 : 1);
  };
  return sortUniversities(
    list.filter((u) => u.level === level),
    'deadline',
  )
    .sort((a, b) => rank(a) - rank(b))
    .slice(0, count);
}

/* ───────────── Programs ───────────── */

export const programName = (p: UniProgram) => p.nameMn ?? p.name;

/** Program's own requirement text, else the university's routes. */
export const programLanguage = (u: University, p: UniProgram) => p.language ?? (languageRoutes(u.lang) || '-');

export const programTuition = (u: University, p: UniProgram) => (p.tuition != null ? krw(p.tuition) : (p.tuitionText ?? tuitionRange(u)));

const degreeName = { M: 'Магистр', D: 'Доктор', I: 'Нэгдсэн' } as const;
export const programDegrees = (p: UniProgram) => p.degrees.map((d) => degreeName[d]).join(' · ');

export type TrackFilter = 'all' | 'ko' | 'en' | 'zh';

export function filterPrograms(programs: UniProgram[], query: string, track: TrackFilter) {
  const q = query.trim().toLowerCase();
  return programs.filter((p) => {
    if (track !== 'all' && !p.langs.includes(track)) return false;
    if (!q) return true;
    return `${p.name} ${p.nameMn ?? ''} ${p.college ?? ''}`.toLowerCase().includes(q);
  });
}

/* ───────────── Requirements vs the student (M20) ───────────── */

export type RequirementStatus = 'ok' | 'warn' | 'pending';
export type RequirementCheck = { title: string; status: RequirementStatus; detail: string };

export function programRequirements(u: University, detail: UniversityDetail | null, p: UniProgram, user: User): RequirementCheck[] {
  const out: RequirementCheck[] = [];
  const ov = detail?.overview ?? {};
  const education =
    u.level === 'grad'
      ? p.degrees.includes('D') && !p.degrees.includes('M')
        ? ov['Academic eligibility – PhD']
        : ov["Academic eligibility – Master's"]
      : ov['Academic eligibility – Freshman'];
  out.push({
    title: u.level === 'grad' ? 'Боловсрол' : 'Бүрэн дунд боловсрол',
    status: 'pending',
    detail: education ?? (u.level === 'grad' ? 'Бакалавр (магистрт) / магистр (докторт)' : 'Ахлах сургууль төгссөн байх'),
  });

  const L = u.lang;
  const level = userTopikLevel(user);
  const alt = [L.level != null ? `хэлний сургуулийн ${L.level || ''}${L.level ? '+ түвшин' : 'төгсөлт'}` : null, L.route ? 'сургуулийн шалгалт' : null]
    .filter(Boolean)
    .join(', ');
  if (L.topik == null) {
    out.push({ title: 'Хэлний шаардлага', status: 'pending', detail: programLanguage(u, p) });
  } else if (L.topik === 0 || level >= L.topik) {
    out.push({
      title: `TOPIK ${L.topik || 'дурын'}${L.topik ? '+' : ''}`,
      status: 'ok',
      detail: level > 0 ? `Таных: TOPIK ${level}, шаардлага хангаж байна` : 'Элсэхэд TOPIK оноо шаардахгүй',
    });
  } else {
    out.push({
      title: `TOPIK ${L.topik}+`,
      status: 'warn',
      detail:
        (level === 0 ? 'Таны түвшин тодорхойгүй. TOPIK шалгалт өгөх хэрэгтэй' : `Таных: TOPIK ${level}, ${L.topik - level} түвшин ахих хэрэгтэй`) +
        (alt ? ` · Эсвэл: ${alt}` : ''),
    });
  }
  if (p.langs.includes('en') && L.ielts != null) {
    out.push({ title: `IELTS ${L.ielts ? `${L.ielts.toFixed(1)}+` : 'дурын'}`, status: 'pending', detail: 'Англи хөтөлбөрт · оноогоо 3-р алхамд оруулна' });
  }
  if (p.selection) out.push({ title: 'Шалгаруулалт', status: 'pending', detail: p.selection });
  return out;
}
