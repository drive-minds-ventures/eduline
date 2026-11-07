import type { ProgramRequirement, University, UniProgram } from '../types';

/**
 * STATIC EXAMPLE DATA — replaced by the backend later.
 * Names are real universities; requirements/flags are illustrative only.
 * Money and dates stay as [placeholders] on purpose (see artboards M16–M20).
 */

const deadlines = [
  { label: 'Хаврын элсэлт — материал', date: '[огноо]' },
  { label: 'Намрын элсэлт — материал', date: '[огноо]' },
];

export const universities: University[] = [
  {
    id: 'yonsei',
    name: 'Ёнсэй их сургууль',
    city: 'Сөүл',
    district: 'Сэдэмүн',
    ownership: 'Хувийн их сургууль',
    accredited: true,
    topikMin: 3,
    ieltsMin: 5.5,
    hasScholarship: true,
    hasDorm: true,
    dormNote: 'кампус дотор',
    englishTaught: true,
    intakes: ['Хавар', 'Намар'],
    degrees: ['ba', 'ma', 'phd'],
    fields: ['business', 'social', 'it', 'engineering'],
    tuitionPerTerm: '₩ [төлбөр]',
    deadlines,
  },
  {
    id: 'kyunghee',
    name: 'Кёнхи их сургууль',
    city: 'Сөүл',
    district: 'Тондэмүн',
    ownership: 'Хувийн их сургууль',
    accredited: true,
    topikMin: 3,
    ieltsMin: 5.5,
    hasScholarship: true,
    hasDorm: true,
    englishTaught: false,
    intakes: ['Хавар', 'Намар'],
    degrees: ['ba', 'ma'],
    fields: ['business', 'arts', 'social'],
    tuitionPerTerm: '₩ [төлбөр]',
    deadlines,
  },
  {
    id: 'hanyang',
    name: 'Ханян их сургууль',
    city: 'Сөүл',
    district: 'Сондон',
    ownership: 'Хувийн их сургууль',
    accredited: true,
    topikMin: 4,
    ieltsMin: 6,
    hasScholarship: true,
    hasDorm: false,
    englishTaught: true,
    intakes: ['Хавар', 'Намар'],
    degrees: ['ba', 'ma', 'phd'],
    fields: ['engineering', 'it', 'business'],
    tuitionPerTerm: '₩ [төлбөр]',
    deadlines,
  },
  {
    id: 'sejong',
    name: 'Сэжун их сургууль',
    city: 'Сөүл',
    district: 'Кванжин',
    ownership: 'Хувийн их сургууль',
    accredited: false,
    topikMin: 3,
    ieltsMin: null,
    hasScholarship: true,
    hasDorm: true,
    englishTaught: false,
    intakes: ['Хавар', 'Намар'],
    degrees: ['ba', 'ma'],
    fields: ['arts', 'business', 'it'],
    tuitionPerTerm: '₩ [төлбөр]',
    deadlines,
  },
  {
    id: 'ajou',
    name: 'Ажү их сургууль',
    city: 'Кёнги',
    district: 'Сувон',
    ownership: 'Хувийн их сургууль',
    accredited: true,
    topikMin: 3,
    ieltsMin: 5.5,
    hasScholarship: false,
    hasDorm: true,
    englishTaught: true,
    intakes: ['Хавар', 'Намар'],
    degrees: ['ba', 'ma'],
    fields: ['engineering', 'it', 'business'],
    tuitionPerTerm: '₩ [төлбөр]',
    deadlines,
  },
  {
    id: 'pusan',
    name: 'Пусаны үндэсний их сургууль',
    city: 'Пусан',
    district: 'Кымжон',
    ownership: 'Улсын их сургууль',
    accredited: true,
    topikMin: 3,
    ieltsMin: null,
    hasScholarship: true,
    hasDorm: true,
    dormNote: 'кампус дотор',
    englishTaught: false,
    intakes: ['Хавар', 'Намар'],
    degrees: ['ba', 'ma', 'phd'],
    fields: ['engineering', 'medicine', 'social', 'business'],
    tuitionPerTerm: '₩ [төлбөр]',
    deadlines,
  },
  {
    id: 'chungnam',
    name: 'Чуннам их сургууль',
    city: 'Тэжон',
    district: 'Юсон',
    ownership: 'Улсын их сургууль',
    accredited: false,
    topikMin: 2,
    ieltsMin: null,
    hasScholarship: true,
    hasDorm: true,
    englishTaught: false,
    intakes: ['Намар'],
    degrees: ['ba', 'ma'],
    fields: ['engineering', 'social', 'medicine'],
    tuitionPerTerm: '₩ [төлбөр]',
    deadlines: [deadlines[1]],
  },
];

/* ───────────── Programs ───────────── */

const education: ProgramRequirement = { kind: 'education', title: 'Бүрэн дунд боловсрол', detail: 'Ерөнхий боловсролын 12 жил' };
const gpa: ProgramRequirement = { kind: 'gpa', title: 'Голч дүн', detail: '[шаардлага] · 3-р алхамд оруулна' };
const essay: ProgramRequirement = { kind: 'essay', title: 'Сургалтын төлөвлөгөө, эссэ', detail: 'Зөвлөх тань бичихэд туслана' };
const topik = (level: number): ProgramRequirement => ({ kind: 'topik', title: `TOPIK ${level} ба түүнээс дээш`, detail: '', level });
const ielts = (level: number): ProgramRequirement => ({ kind: 'ielts', title: `IELTS ${level.toFixed(1)} ба түүнээс дээш`, detail: '', level });

const scholarships = [
  { name: 'Гадаад оюутны элсэлтийн тэтгэлэг', value: '[__]%' },
  { name: 'TOPIK 5+ түвшний хөнгөлөлт', value: '[__]%' },
];

type ProgramSeed = Pick<UniProgram, 'name' | 'school' | 'field'> & { topik?: number; ielts?: number; quizMatch?: boolean };

function makePrograms(universityId: string, seeds: ProgramSeed[]): UniProgram[] {
  return seeds.map((s, i) => {
    const english = s.ielts != null && s.topik == null;
    return {
      id: `${universityId}-${i + 1}`,
      universityId,
      degree: 'ba',
      name: s.name,
      school: s.school,
      field: s.field,
      languageLabel: english ? `IELTS ${s.ielts!.toFixed(1)}+` : `TOPIK ${s.topik}+`,
      teachingLanguage: english ? 'Англи' : 'Солонгос',
      durationYears: 4,
      tuitionPerTerm: '₩ [дүн]',
      quizMatch: !!s.quizMatch,
      requirements: [education, english ? ielts(s.ielts!) : topik(s.topik!), gpa, essay],
      scholarships,
      scholarshipsUpdated: '[огноо]',
    };
  });
}

export const programs: UniProgram[] = [
  ...makePrograms('yonsei', [
    { name: 'Бизнесийн удирдлага', school: 'Бизнесийн сургууль', field: 'business', topik: 4, quizMatch: true },
    { name: 'Эдийн засаг', school: 'Нийгмийн ухааны сургууль', field: 'social', topik: 4 },
    { name: 'Компьютерийн ухаан', school: 'Инженерийн сургууль', field: 'it', topik: 3 },
    { name: 'Олон улсын харилцаа', school: 'Англи хэлээр', field: 'social', ielts: 6 },
  ]),
  ...makePrograms('kyunghee', [
    { name: 'Зочид буудал, аялал жуулчлал', school: 'Зочлохуйн сургууль', field: 'business', topik: 3, quizMatch: true },
    { name: 'Медиа ба харилцаа холбоо', school: 'Нийгмийн ухааны сургууль', field: 'social', topik: 4 },
    { name: 'Дизайн', school: 'Урлагийн сургууль', field: 'arts', topik: 3 },
  ]),
  ...makePrograms('hanyang', [
    { name: 'Механик инженер', school: 'Инженерийн сургууль', field: 'engineering', topik: 4 },
    { name: 'Програм хангамж', school: 'Компьютерийн сургууль', field: 'it', ielts: 6 },
    { name: 'Бизнесийн удирдлага', school: 'Бизнесийн сургууль', field: 'business', topik: 4, quizMatch: true },
  ]),
  ...makePrograms('sejong', [
    { name: 'Анимэйшн', school: 'Урлагийн сургууль', field: 'arts', topik: 3 },
    { name: 'Зочид буудлын менежмент', school: 'Бизнесийн сургууль', field: 'business', topik: 3 },
  ]),
  ...makePrograms('ajou', [
    { name: 'Мэдээллийн технологи', school: 'Инженерийн сургууль', field: 'it', ielts: 5.5 },
    { name: 'Олон улсын бизнес', school: 'Бизнесийн сургууль', field: 'business', topik: 3 },
  ]),
  ...makePrograms('pusan', [
    { name: 'Иргэний инженер', school: 'Инженерийн сургууль', field: 'engineering', topik: 3 },
    { name: 'Сувилахуй', school: 'Анагаахын сургууль', field: 'medicine', topik: 4 },
    { name: 'Олон улсын худалдаа', school: 'Бизнесийн сургууль', field: 'business', topik: 3 },
  ]),
  ...makePrograms('chungnam', [
    { name: 'Хими инженер', school: 'Инженерийн сургууль', field: 'engineering', topik: 3 },
    { name: 'Нийгмийн ажил', school: 'Нийгмийн ухааны сургууль', field: 'social', topik: 2 },
  ]),
];
