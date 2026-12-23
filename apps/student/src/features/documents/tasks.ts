import type { AdvisorFormSummary } from '@eduline/api';

import type { User } from '@/data/types';
import { advisorState } from '@/features/chat/advisorFields';
import { documentsDue, formsForStep } from '@/features/step3/definitions';

import type { DocumentBox, DocumentLine } from './box';

/** Why something is asked for now, most pressing first. */
export type Reason = 'correction' | 'requested' | 'step';
export type Task = { id: string; reason?: Reason } & ({ form: AdvisorFormSummary } | { line: DocumentLine });
export type TaskGroup = { id: string; title: string; hint: string; tasks: Task[]; done: number; total: number; now: boolean; later: boolean };

const rank: Record<Reason, number> = { correction: 0, requested: 1, step: 2 };
const aboutStudent = ['admission_personal', 'admission_education', 'admission_family', 'admission_language', 'admission_finance', 'admission_history'];
// contract_*: what the student's contract needs (crm/contract_info.go); `due` when the contract is their next stage.
const isAbout = (f: AdvisorFormSummary) => f.key.startsWith('contract_') || aboutStudent.includes(f.key);

/**
 * The student's forms and documents as one list: `now` is what to do next (a correction, then what the consultant
 * asked for, then what the current step needs), `groups` is everything, the group needed now first and finished ones
 * last.
 */
export function studentTasks(user: User, forms: AdvisorFormSummary[], box: DocumentBox | null) {
  const needed = formsForStep(user);
  const due = documentsDue(user);
  const formTask = (form: AdvisorFormSummary): Task => {
    const reason: Reason | undefined =
      form.status === 'correction' ? 'correction'
      : form.status === 'requested' ? 'requested'
      : advisorState(form.status).editable && (form.due || needed.includes(form.key)) ? 'step'
      : undefined;
    return { id: `form:${form.key}`, form, reason };
  };
  const formGroup = (id: string, title: string, list: AdvisorFormSummary[]): TaskGroup => ({
    id, title, hint: '', later: false, now: false, tasks: list.map(formTask), total: list.length,
    done: list.filter((f) => !advisorState(f.status).editable && !advisorState(f.status).unknown).length,
  });
  const groups: TaskGroup[] = [
    formGroup('forms', 'Миний мэдээлэл', forms.filter(isAbout)),
    formGroup('school-forms', 'Сургуулийн бүртгэл', forms.filter((f) => !isAbout(f))),
    ...(box?.groups ?? []).map((g): TaskGroup => {
      // The app's own group without a hint holds files sent earlier: nothing in it is due (documents.go).
      const history = g.id === 'app' && !g.hint;
      const required = g.items.filter((l) => !l.optional);
      return {
        id: g.id, title: g.title, hint: g.hint, later: g.later, now: false, total: required.length,
        done: required.filter(lineDone).length,
        tasks: g.items.map((line) => ({
          id: line.id, line,
          reason: line.requested ? 'requested' : due && !history && !g.later && !line.optional && !lineDone(line) ? 'step' : undefined,
        })),
      };
    }),
  ].filter((g) => g.tasks.length > 0);
  for (const g of groups) g.now = g.tasks.some((t) => t.reason);
  const place = (g: TaskGroup) => (g.now ? 0 : g.done === g.total ? 3 : g.later ? 2 : 1);
  groups.sort((a, b) => place(a) - place(b));
  const now = groups.flatMap((g) => g.tasks).filter((t) => t.reason).sort((a, b) => rank[a.reason!] - rank[b.reason!]);
  return { now, groups };
}

export const lineDone = (l: DocumentLine) => l.received || (l.files.length > 0 && !l.requested);
