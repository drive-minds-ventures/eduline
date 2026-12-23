import type { StudentForm } from '@eduline/api';
import { create } from 'zustand';

import { academyCourses } from '@/data/mock/academy';
import type { User } from '@/data/types';
import { api, ApiError } from '@/lib/api';

/**
 * Where the student is in steps 3 and 4 (PUT /v1/me/form). The questions themselves are the shared forms
 * (/v1/advisor-forms); this record only says the step has started (which opens the document box), what step 2's
 * choice means for the consultant, and when each part was sent. Answers an older build saved are kept as they are.
 */
const MISSING_ERROR = 'Шаардлагатай бичиг баримтаа бүгдийг нь оруулсны дараа илгээнэ үү.';
const SAVE_ERROR = 'Мэдээлэл хадгалагдсангүй. Интернэтээ шалгаад дахин оролдоно уу.';
const choiceLabels: Record<string, string> = { intake: 'Элсэх улирал', times: 'Тохиромжтой цаг', format: 'Хэлбэр' };

/** The answers that come from the step 2 choice; a new choice replaces them. */
function choiceAnswers(user: User): StudentForm['answers'] {
  if (user.choice?.kind === 'school') return { intake: user.choice.intake };
  if (user.choice?.kind !== 'course') return {};
  const { courseId, slotId } = user.choice;
  const course = academyCourses.find((c) => c.id === courseId);
  const slot = course?.slots.find((s) => s.id === slotId);
  return {
    ...(slot ? { times: [slot.label] } : {}),
    ...(course ? { format: course.format === 'Онлайн' ? 'Онлайн' : 'Танхим' } : {}),
  };
}

type Step3State = {
  /** Higher-ed's step 4 part was sent; the step itself ends when the consultant moves the deal. */
  visaSent: boolean;
  /** Saves the step (real accounts). `submit` marks a part sent to the consultant. Resolves to an error text or null. */
  save: (user: User, submit?: 'info' | 'visa') => Promise<string | null>;
  load: (user: User) => Promise<void>;
  reset: () => void;
};

let queue: Promise<unknown> = Promise.resolve(); // one save at a time: each one reads the saved form first
let session = 0; // a sign-out drops what an earlier account's requests bring back

export const useStep3 = create<Step3State>((set) => ({
  visaSent: false,

  save: (user, submit) => {
    if (!user.account) return Promise.resolve(null);
    const mine = session;
    const run = queue.then(async () => {
      if (mine !== session) return null;
      try {
        const form = await api<StudentForm>('/v1/me/form');
        if (mine !== session) return null;
        const chosen = form.submittedAt ? {} : choiceAnswers(user);
        const fields = Object.keys(chosen).map((key) => ({ key, label: choiceLabels[key] }));
        const saved = await api<StudentForm>('/v1/me/form', {
          method: 'PUT',
          body: {
            answers: { ...form.answers, ...chosen },
            sections: form.sections.length || !fields.length ? form.sections : [{ title: 'Сонголт', fields }],
            done: form.done,
            ...(submit ? { submit } : {}),
          },
        });
        if (mine === session) set({ visaSent: !!saved.visaSubmittedAt });
        return null;
      } catch (e) {
        if (e instanceof ApiError && e.code === 'documents_missing') return MISSING_ERROR;
        console.warn('[step3] form not saved', e);
        return SAVE_ERROR;
      }
    });
    queue = run;
    return run;
  },

  load: async (user) => {
    if (!user.account) return;
    const mine = session;
    try {
      const form = await api<StudentForm>('/v1/me/form');
      if (mine === session) set({ visaSent: !!form.visaSubmittedAt });
    } catch (e) {
      console.warn('[step3] form not loaded', e);
    }
  },

  reset: () => {
    session++;
    set({ visaSent: false });
  },
}));
