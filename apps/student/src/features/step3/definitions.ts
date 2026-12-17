import { academyCourses } from '@/data/mock/academy';
import { languageSchools } from '@/data/mock/languageSchools';
import { findProgram } from '@/data/universityData';
import { programName } from '@/features/universities/logic';
import type { User } from '@/data/types';

/**
 * Step 3 "Information" (M25 academy · M26 language · M27 higher-ed) and documents (M28), declared as data.
 * Each group has 4 sections; section 1 (personal info) is prefilled from the profile.
 * Field keys are shared across groups so answers survive re-renders; the backend will define the real schema.
 */

export type Field =
  | { kind: 'text'; key: string; label: string; placeholder?: string; keyboard?: 'default' | 'numeric' | 'phone-pad'; optional?: boolean }
  | { kind: 'chips'; key: string; label: string; options: string[]; multi?: boolean }
  | { kind: 'row'; fields: Field[] }
  /** Dashed upload tile, attaches a file to document `docId` (shared with M28). */
  | { kind: 'upload'; docId: string; title: string }
  /** Link card to the documents screen (M28). */
  | { kind: 'documents'; title: string; subtitle: string };

export type Values = Record<string, string | string[]>;

export type Section = {
  title: string;
  /** Shown when collapsed and not done. */
  subtitle: string;
  fields: Field[];
  /** Shown when done, eg. "Анужин · 2006.04.12 · +976 9911 2233". */
  summary: (v: Values) => string;
};

export type DocDef = { id: string; title: string };

/**
 * Higher-ed splits its form across two journey steps: step 3 asks only about the student (personal info,
 * education and language scores); the sponsor and visa documents (sections 3–4) are done in step 4, with
 * the consultant. Other groups keep all four sections in step 3. Section indexes stay global (0–3), so
 * saved answers don't move.
 */
export type FormPart = 'info' | 'visa';

export const splitsVisa = (user: User) => user.group === 'higher';

/** Which of the four sections (0-based) a part shows. */
export function partSections(user: User, part: FormPart): number[] {
  if (!splitsVisa(user)) return part === 'info' ? [0, 1, 2, 3] : [];
  return part === 'info' ? [0, 1] : [2, 3];
}

const str = (v: Values, k: string) => {
  const x = v[k];
  return Array.isArray(x) ? x.join(', ') : (x ?? '');
};
const join = (...parts: string[]) => parts.filter(Boolean).join(' · ');

const sponsor = (subtitle: string, docTitle = 'Банкны хуулга оруулах'): Section => ({
  title: 'Санхүүгийн батлан даагч',
  subtitle,
  fields: [
    { kind: 'chips', key: 'sponsorRelation', label: 'Таны хэн болох вэ?', options: ['Аав', 'Ээж', 'Ах, эгч', 'Бусад'] },
    { kind: 'text', key: 'sponsorName', label: 'Овог нэр', placeholder: 'Батлан даагчийн овог нэр' },
    { kind: 'text', key: 'sponsorWork', label: 'Ажлын газар, албан тушаал', placeholder: 'Жишээ нь: Хаан банк, менежер' },
    { kind: 'upload', docId: 'bank', title: docTitle },
  ],
  summary: (v) => join(str(v, 'sponsorRelation'), str(v, 'sponsorName')),
});

export function formSections(user: User): Section[] {
  if (user.group === 'academy') {
    return [
      {
        title: 'Хувийн мэдээлэл',
        subtitle: 'Нэр, төрсөн он, утас',
        fields: [
          { kind: 'text', key: 'name', label: 'Нэр', placeholder: 'Таны нэр' },
          { kind: 'row', fields: [
            { kind: 'text', key: 'birth', label: 'Төрсөн огноо', placeholder: '2009.02.21', keyboard: 'numeric' },
            { kind: 'text', key: 'phone', label: 'Утас', keyboard: 'phone-pad' },
          ] },
        ],
        summary: (v) => join(str(v, 'name'), str(v, 'birth').slice(0, 4), str(v, 'phone')),
      },
      {
        title: 'Одоогийн сургалт',
        subtitle: 'Сургууль, хэлний түвшин',
        fields: [
          { kind: 'text', key: 'currentSchool', label: 'Одоо суралцаж буй сургууль, анги', placeholder: 'Жишээ нь: 98-р сургууль, 11-р анги' },
          { kind: 'chips', key: 'koreanLevel', label: 'Солонгос хэлний түвшин', options: ['Огт мэдэхгүй', 'Анхан', 'Дунд'] },
        ],
        summary: (v) => join(str(v, 'currentSchool'), str(v, 'koreanLevel')),
      },
      {
        title: 'Хичээлийн хуваарь',
        subtitle: 'Тохиромжтой цаг, хэлбэр',
        fields: [
          { kind: 'chips', key: 'times', label: 'Тохиромжтой цаг', options: ['Өглөө', 'Өдөр', 'Орой', 'Амралтын өдөр'], multi: true },
          { kind: 'chips', key: 'format', label: 'Хэлбэр', options: ['Танхим', 'Онлайн'] },
        ],
        summary: (v) => join(str(v, 'times'), str(v, 'format')),
      },
      {
        title: 'Эцэг эх / асран хамгаалагч',
        subtitle: '18 нас хүрээгүй бол заавал',
        fields: [
          { kind: 'chips', key: 'parentRelation', label: 'Таны хэн болох вэ?', options: ['Аав', 'Ээж', 'Асран хамгаалагч'] },
          { kind: 'text', key: 'parentName', label: 'Овог нэр', placeholder: 'Эцэг эхийн овог нэр' },
          { kind: 'text', key: 'parentPhone', label: 'Утас', placeholder: '+976 ', keyboard: 'phone-pad' },
        ],
        summary: (v) => join(str(v, 'parentRelation'), str(v, 'parentName')),
      },
    ];
  }

  if (user.group === 'language') {
    return [
      {
        title: 'Хувийн мэдээлэл, паспорт',
        subtitle: 'Нэр, төрсөн огноо, паспорт',
        fields: [
          { kind: 'text', key: 'name', label: 'Нэр', placeholder: 'Паспорт дээрх нэр' },
          { kind: 'text', key: 'birth', label: 'Төрсөн огноо', placeholder: '2005.09.03', keyboard: 'numeric' },
          { kind: 'upload', docId: 'passport', title: 'Паспортын зураг оруулах' },
        ],
        summary: (v) => join(str(v, 'name'), 'паспорт оруулсан'),
      },
      {
        title: 'Сургууль, улирал',
        subtitle: 'Сонгосон хэлний төв, элсэх улирал',
        fields: [{ kind: 'chips', key: 'intake', label: 'Элсэх улирал', options: ['Хавар', 'Зун', 'Намар', 'Өвөл'] }],
        summary: (v) => join(schoolName(user), str(v, 'intake') ? `2027 ${str(v, 'intake').toLowerCase()}` : ''),
      },
      sponsor('D-4 визэд заавал хэрэгтэй'),
      {
        title: 'Байр',
        subtitle: 'Дотуур байр эсвэл өөрөө хайх',
        fields: [{ kind: 'chips', key: 'housing', label: 'Хаана амьдрах вэ?', options: ['Дотуур байр', 'Өөрөө хайх', 'Хамаатны гэрт'] }],
        summary: (v) => str(v, 'housing'),
      },
    ];
  }

  const fromKorea = user.applyFrom === 'kr';
  return [
    {
      title: 'Хувийн мэдээлэл',
      subtitle: 'Нэр, төрсөн огноо, утас',
      fields: [
        { kind: 'text', key: 'name', label: 'Нэр', placeholder: 'Таны нэр' },
        { kind: 'row', fields: [
          { kind: 'text', key: 'birth', label: 'Төрсөн огноо', placeholder: '2006.04.12', keyboard: 'numeric' },
          { kind: 'text', key: 'phone', label: 'Утас', keyboard: 'phone-pad' },
        ] },
      ],
      summary: (v) => join(str(v, 'name'), str(v, 'birth'), str(v, 'phone')),
    },
    {
      title: 'Боловсрол ба хэлний оноо',
      subtitle: 'Сургууль, голч, TOPIK',
      fields: [
        { kind: 'text', key: 'highSchool', label: 'Төгссөн / төгсөх сургууль', placeholder: 'Жишээ нь: Шинэ Эхлэл сургууль' },
        { kind: 'row', fields: [
          { kind: 'text', key: 'gradYear', label: 'Төгсөх он', placeholder: '2026', keyboard: 'numeric' },
          { kind: 'text', key: 'gpa', label: 'Голч дүн', placeholder: '3.4', keyboard: 'numeric' },
        ] },
        { kind: 'row', fields: [
          { kind: 'text', key: 'topikScore', label: 'Хэлний оноо', placeholder: 'TOPIK 3' },
          { kind: 'text', key: 'ielts', label: 'IELTS', placeholder: '6.0', keyboard: 'numeric', optional: true },
        ] },
        { kind: 'upload', docId: 'topik', title: 'TOPIK гэрчилгээ оруулах' },
      ],
      summary: (v) => join(str(v, 'highSchool'), str(v, 'gpa') && `голч ${str(v, 'gpa')}`, str(v, 'topikScore')),
    },
    sponsor(fromKorea ? 'Өргөдөлд шаардлагатай' : 'D-2 визэд шаардлагатай'),
    {
      title: fromKorea ? 'Бичиг баримт' : 'Визийн бичиг баримт',
      subtitle: fromKorea ? 'Гэрчилгээ, тодорхойлолт' : 'Паспорт, гэрчилгээ, тодорхойлолт',
      fields: [{ kind: 'documents', title: 'Бичиг баримтаа оруулах', subtitle: 'Жагсаалтыг нэг дор харах' }],
      summary: () => 'Бичиг баримт илгээсэн',
    },
  ];
}

/** Values the form starts with — taken from the profile and the step 2 choice. */
export function initialValues(user: User): Values {
  const v: Values = { name: user.firstName, phone: user.phone, birth: user.birthDate ?? '' };
  if (user.group === 'higher' && user.topik.startsWith('TOPIK')) v.topikScore = user.topik.replace(/–\d/, '');
  return { ...v, ...choiceValues(user) };
}

/** The answers that come from the step 2 choice; a new choice replaces them. */
export function choiceValues(user: User): Values {
  const v: Values = {};
  if (user.choice?.kind === 'school') v.intake = user.choice.intake;
  if (user.choice?.kind === 'course') {
    const { courseId, slotId } = user.choice;
    const course = academyCourses.find((c) => c.id === courseId);
    const slot = course?.slots.find((s) => s.id === slotId);
    if (slot) v.times = [slot.label];
    if (course) v.format = course.format === 'Онлайн' ? 'Онлайн' : 'Танхим';
  }
  return v;
}

/** Sections already complete when the form opens. */
export function initialDone(user: User): number[] {
  const done: number[] = [];
  if (user.firstName) done.push(0);
  if (user.group === 'language' && user.choice?.kind === 'school') done.push(1);
  return done;
}

/* ───────────── Documents (M28) ───────────── */

export function documentList(user: User): { title: string; docs: DocDef[] } {
  if (user.group === 'language') {
    return {
      title: 'D-4 визийн жагсаалт',
      docs: [
        { id: 'passport', title: 'Гадаад паспорт' },
        { id: 'diploma', title: 'Боловсролын гэрчилгээ' },
        { id: 'bank', title: 'Банкны хуулга' },
        { id: 'sponsorWork', title: 'Батлан даагчийн ажлын тодорхойлолт' },
        { id: 'photo', title: '3×4 цээж зураг' },
      ],
    };
  }
  if (user.applyFrom === 'kr') {
    return {
      title: 'Өргөдлийн жагсаалт',
      docs: [
        { id: 'passport', title: 'Гадаад паспорт' },
        { id: 'diploma', title: 'Боловсролын гэрчилгээ' },
        { id: 'topik', title: 'TOPIK гэрчилгээ' },
        { id: 'langSchool', title: 'Хэлний сургуулийн тодорхойлолт' },
        { id: 'bank', title: 'Банкны хуулга' },
      ],
    };
  }
  return {
    title: 'D-2 визийн жагсаалт',
    docs: [
      { id: 'passport', title: 'Гадаад паспорт' },
      { id: 'diploma', title: 'Боловсролын гэрчилгээ (апостиль)' },
      { id: 'topik', title: 'TOPIK гэрчилгээ' },
      { id: 'bank', title: 'Банкны хуулга' },
      { id: 'sponsorWork', title: 'Батлан даагчийн ажлын тодорхойлолт' },
    ],
  };
}

/** Academy has no documents step: the form goes straight to M29. Higher-ed's documents are in step 4. */
export function hasDocuments(user: User, part: FormPart = 'info') {
  if (splitsVisa(user)) return part === 'visa';
  return user.group !== 'academy';
}

/** Step-3 header kicker, eg. "3-Р АЛХАМ · ҮНДСЭН АНГИ · МОНГОЛООС". */
export function formKicker(user: User, part: FormPart = 'info') {
  if (part === 'visa') return `4-р алхам · Зөвлөгөө · ${user.applyFrom === 'kr' ? 'Солонгосоос' : 'Монголоос'}`;
  if (user.group === 'academy') return '3-р алхам · Сургалтын төв';
  if (user.group === 'language') return '3-р алхам · Хэлний бэлтгэл';
  return `3-р алхам · Үндсэн анги · ${user.applyFrom === 'kr' ? 'Солонгосоос' : 'Монголоос'}`;
}

export function formTitle(user: User, part: FormPart = 'info') {
  if (part === 'visa') return user.applyFrom === 'kr' ? 'Санхүү ба өргөдлийн бичиг баримт' : 'Санхүү ба визийн бичиг баримт';
  if (user.group === 'academy') return 'Бүртгэлийн мэдээлэл';
  if (user.group === 'language') return 'Элсэлтийн мэдээлэл';
  return 'Мэдээлэл ба бичиг баримт';
}

/** The short intro under the header, mentioning what was chosen in step 2. */
export function formIntro(user: User, part: FormPart = 'info') {
  if (part === 'visa') {
    return user.applyFrom === 'kr'
      ? 'Батлан даагч болон өргөдлийн бичиг баримтаа зөвлөхтэйгөө хамт бүрдүүлнэ. Бөглөсөн мэдээлэл зөвлөхөд харагдана.'
      : 'Батлан даагч болон визийн бичиг баримтаа зөвлөхтэйгөө хамт бүрдүүлнэ. Бөглөсөн мэдээлэл зөвлөхөд харагдана.';
  }
  if (user.group === 'academy') return 'Энэ мэдээллээр танд тохирох анги, цагийг санал болгоно. Зөвхөн Eduline-ийн зөвлөхүүдэд харагдана.';
  if (user.group === 'language') return 'D-4 визэд батлан даагчийн мэдээлэл заавал хэрэгтэй. Бөглөсөн мэдээлэл хадгалагдана.';
  const choice = user.choice?.kind === 'program' ? user.choice : null;
  const found = choice && findProgram(choice.programId);
  const target = found ? `${found.university.name} · ${programName(found.program)}` : 'Таны сонгосон хөтөлбөр';
  return `${target}-д шаардлагатай мэдээллийг л асууна.`;
}

function schoolName(user: User) {
  if (user.choice?.kind !== 'school') return '';
  const id = user.choice.schoolId;
  return languageSchools.find((s) => s.id === id)?.shortName ?? '';
}

/** Advisor shown on M29 / chat. Static until the backend assigns one. */
export function advisorFor(user: User) {
  const role =
    user.group === 'academy'
      ? 'Академийн зөвлөх'
      : user.group === 'language'
        ? 'Хэлний сургуулийн зөвлөх'
        : user.degree === 'ma'
          ? 'Магистрын зөвлөх'
          : user.degree === 'phd'
            ? 'Докторын зөвлөх'
            : 'Бакалаврын зөвлөх';
  return { name: 'Сараа', initial: 'С', role, reply: 'ихэвчлэн 1 цагийн дотор хариулдаг' };
}
