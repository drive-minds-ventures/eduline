import type { AdvisorForm } from '@eduline/api';
import type { User } from '@/data/types';

import { metaFor, unknownTag } from '@/lib/known';

const states = {
  correction: { label: 'Засвар шаардлагатай', tone: 'danger', rank: 0 },
  draft: { label: 'Ноорог', tone: 'info', rank: 1 },
  new: { label: 'Эхлээгүй', tone: 'neutral', rank: 3 },
  requested: { label: 'Зөвлөх сануулсан', tone: 'warning', rank: 2 },
  submitted: { label: 'Шалгаж байна', tone: 'neutral', rank: 4 },
  approved: { label: 'Баталсан', tone: 'success', rank: 5 },
} as const;

const other = { ...unknownTag, rank: 6 };
type State = (typeof states)[keyof typeof states] | typeof other;

export function advisorState(value: string | null | undefined) {
  const state = metaFor<State>(states, value, other);
  return { ...state, editable: state.rank < states.submitted.rank, unknown: state === other };
}

// Keep section boundaries on the original question positions even when a branch is hidden.
const sections: Record<string, [number, string][]> = {
  admission_personal: [[6, 'Хувийн мэдээлэл'], [10, 'Бичиг баримт'], [Infinity, 'Холбоо барих']],
  admission_family: [[4, 'Эцэг'], [8, 'Эх'], [Infinity, 'Яаралтай үед холбоо барих']],
  school_application: [[10, 'Хувийн мэдээлэл'], [19, 'Холбоо барих'], [27, 'Бага, дунд сургууль'],
    [34, 'Ахлах сургууль'], [Infinity, 'Хэлний мэдлэг']],
  consultation: [[10, 'Хувийн мэдээлэл'], [Infinity, 'Суралцах төлөвлөгөө']],
  school_placement_test: [[4, 'Шалгалт'], [9, 'Хувийн мэдээлэл'], [Infinity, 'Банкны мэдээлэл']],
};

export function formPages(form: AdvisorForm, answers: AdvisorForm['answers']) {
  const groups = metaFor<[number, string][]>(sections, form.key, [[Infinity, '']]);
  let start = 0;
  return groups.map(([end, title]) => {
    const fields = form.fields.slice(start, end).filter(({ showIf }) =>
      !showIf || answers[showIf.code]?.[0]?.toLowerCase() === showIf.value);
    start = end;
    return { title, fields };
  }).filter(page => page.fields.length);
}

export function profileAnswers(form: AdvisorForm, answers: AdvisorForm['answers'], user: Pick<User, 'firstName' | 'lastName' | 'birthDate' | 'phone' | 'email'>, prior: Record<string, unknown> = {}) {
  const date = user.birthDate?.replaceAll('.', '-');
  const available: Record<string, string | undefined> = form.key === 'consultation'
    ? { 'овог': user.lastName, 'нэр': user.firstName, 'төрсөн-өдөр': date, 'утасны-дугаар': user.phone, 'e-mail-хаяг': user.email }
    : { birthDate: date, email: user.email, 'төрсөн-он-сар-өдөр': date, 'имэйл-хаяг': user.email };
  if (form.key.startsWith('admission_')) {
    const shared = { highSchool: 'highSchool', highSchoolYear: 'gradYear', highSchoolGpa: 'gpa',
      sponsorName: 'sponsorName', sponsorRelation: 'sponsorRelation', sponsorJob: 'sponsorWork' };
    for (const [code, source] of Object.entries(shared)) {
      const value = prior[source];
      if (typeof value === 'string') available[code] = value;
    }
  }
  const additions: AdvisorForm['answers'] = {};
  for (const { code } of form.fields) {
    const value = metaFor(available, code, undefined)?.trim();
    if (value && !answers[code]?.[0]?.trim()) additions[code] = [value];
  }
  return additions;
}
