import type { AdvisorForm } from '@eduline/api';
import type { User } from '@/data/types';

// Keep section boundaries on the original question positions even when a branch is hidden.
const sections: Record<string, [number, string][]> = {
  school_application: [[10, 'Хувийн мэдээлэл'], [19, 'Холбоо барих'], [27, 'Бага, дунд сургууль'],
    [34, 'Ахлах сургууль'], [Infinity, 'Хэлний мэдлэг']],
  consultation: [[10, 'Хувийн мэдээлэл'], [Infinity, 'Суралцах төлөвлөгөө']],
  school_placement_test: [[4, 'Шалгалт'], [9, 'Хувийн мэдээлэл'], [Infinity, 'Банкны мэдээлэл']],
};

export function formPages(form: AdvisorForm, answers: AdvisorForm['answers']) {
  const groups = sections[form.key] ?? [[Infinity, '']];
  let start = 0;
  return groups.map(([end, title]) => {
    const fields = form.fields.slice(start, end).filter(({ showIf }) =>
      !showIf || answers[showIf.code]?.[0]?.toLowerCase() === showIf.value);
    start = end;
    return { title, fields };
  }).filter(page => page.fields.length);
}

export function profileAnswers(form: AdvisorForm, answers: AdvisorForm['answers'], user: Pick<User, 'firstName' | 'lastName' | 'birthDate' | 'phone' | 'email'>) {
  const date = user.birthDate?.replaceAll('.', '-');
  const available: Record<string, string | undefined> = form.key === 'consultation'
    ? { 'овог': user.lastName, 'нэр': user.firstName, 'төрсөн-өдөр': date, 'утасны-дугаар': user.phone, 'e-mail-хаяг': user.email }
    : { 'төрсөн-он-сар-өдөр': date, 'имэйл-хаяг': user.email };
  const additions: AdvisorForm['answers'] = {};
  for (const { code } of form.fields) {
    const value = available[code]?.trim();
    if (value && !answers[code]?.[0]?.trim()) additions[code] = [value];
  }
  return additions;
}
