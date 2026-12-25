// Whose move a record is waiting for after the contract, so staff and the student read the same thing: the student's
// app says "Таны ээлж" at STUDENT_STAGES and "Хариу хүлээж байна" at ANSWER_STAGES. The app's own table is
// backend/internal/modules/crm/spa_steps.go; a Go test (TestTurnsMatchTheApp) fails when the two differ.

/** The student has something to do: send papers, pay, go to an interview. */
export const STUDENT_STAGES: string[] = [
  'DT1042_19:UC_RSS1BZ', 'DT1042_19:CLIENT', 'DT1042_19:UC_SA20MK', 'DT1042_19:UC_0NQF10',
  'DT1042_19:UC_0CK6X6', 'DT1042_19:UC_C8L9ZE', 'DT1042_21:NEW', 'DT1042_21:PREPARATION', 'DT1042_21:UC_PPYECO', 'DT1042_41:UC_605N4R',
  'DT1046_25:UC_DGBEVJ', 'DT1046_25:PREPARATION', 'DT1046_25:UC_67QD00', 'DT1046_25:CLIENT', 'DT1046_25:UC_N5RWDO',
  'DT1046_31:NEW', 'DT1046_31:PREPARATION', 'DT1046_31:UC_1U747V', 'DT1050_33:NEW', 'DT1050_33:UC_0E6F5U', 'DT1050_27:NEW',
  'DT1050_27:UC_LCDFHV', 'DT1050_27:CLIENT', 'DT1050_27:UC_O5ALGL', 'DT1050_35:NEW', 'DT1038_15:UC_4N0719',
  'DT1038_29:UC_M3UG4Z', 'DT1038_49:UC_16O5PO', 'DT1038_51:UC_RPMVKQ', 'DT1038_53:UC_Q9ILE8', 'DT1038_55:UC_EMTMM4',
];

/** The school, the embassy or immigration has to answer. */
export const ANSWER_STAGES: string[] = [
  'DT1042_19:UC_T9JOE9', 'DT1042_21:UC_DKSYXZ', 'DT1046_25:UC_D3WEKG', 'DT1046_25:UC_EP0QW9', 'DT1046_31:UC_N7DNTQ',
  'DT1050_27:UC_658QFR', 'DT1050_35:CLIENT',
];

export type Turn = 'student' | 'answer';

/** What the company changed (Settings → Rules, "messages.steps"): stage → its words and whose turn it is. */
export type StepWords = Record<string, { label: string; waitingOn: string }>;

export function turnOf(stageId: string | undefined, changed: StepWords = {}): Turn | null {
  if (!stageId) return null;
  const now = changed[stageId]?.waitingOn;
  if (now) return now === 'you' ? 'student' : now === 'them' ? 'answer' : null;
  return STUDENT_STAGES.includes(stageId) ? 'student' : ANSWER_STAGES.includes(stageId) ? 'answer' : null;
}
