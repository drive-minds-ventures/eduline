import type { User } from '@/data/types';

/**
 * Higher-ed splits its paperwork across two journey steps: step 3 asks about the student, step 4 for the sponsor and
 * the visa documents, with the consultant. Other groups do it all in step 3.
 */
export const splitsVisa = (user: User) => user.group === 'higher';

/** The shared forms (/v1/advisor-forms) each step needs. The rest can wait, unless the consultant asks. */
const stepForms: Partial<Record<User['group'], Record<number, string[]>>> = {
  language: { 3: ['admission_personal', 'admission_finance'] },
  higher: { 3: ['admission_personal', 'admission_education', 'admission_language'], 4: ['admission_finance'] },
};
export const formsForStep = (user: User) => stepForms[user.group]?.[user.journeyStep] ?? [];

/** Whether the document box's required lines are due by the student's current step. */
export const documentsDue = (user: User) => user.group !== 'academy' && user.journeyStep >= (splitsVisa(user) ? 4 : 3);

/** The advisor's role on M29. No name: the app doesn't know who is assigned yet. */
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
  return { role, reply: 'ихэвчлэн 1 цагийн дотор хариулдаг' };
}
