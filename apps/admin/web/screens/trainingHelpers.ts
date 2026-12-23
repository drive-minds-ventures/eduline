// Pure helpers shared by the /training screens (tested directly in test/training.test.ts).
import type { AdminTrainingClass, AttendanceMark, ClassSessionItem } from '../../shared/appapi';
import { todayIn } from '../../shared/dates';
import type { Lang } from '../i18n';
import type { Me, Row } from '../lib';
import { studentKey } from '../components/WorkList';
import { SP } from '../../shared/teams';

export type AttendanceDraft = Record<string, { mark: AttendanceMark; reason: string }>;

export type ClassStatus = AdminTrainingClass['status'];

export interface ClassLifecycleAction {
  targetStatus: ClassStatus;
  kind: 'primary' | 'secondary' | 'danger';
  disabled?: boolean;
  disabledReason?: 'seats_full';
  confirmKind?: 'complete_with_pending' | 'cancel_class';
}

/** Explicit class lifecycle transitions for managers and admins. Teachers and viewers get none. */
export function classLifecycleActions(
  cls: Pick<AdminTrainingClass, 'status' | 'seats' | 'seatsTaken' | 'pendingCount'>,
  canManageClass: boolean,
): ClassLifecycleAction[] {
  if (!canManageClass) return [];
  const full = cls.seats != null && cls.seatsTaken >= cls.seats;
  const openAction: ClassLifecycleAction = {
    targetStatus: 'open',
    kind: 'secondary',
    ...(full ? { disabled: true, disabledReason: 'seats_full' as const } : {}),
  };
  switch (cls.status) {
    case 'open':
      return [
        { targetStatus: 'in_progress', kind: 'primary' },
        { targetStatus: 'full', kind: 'secondary' },
        { targetStatus: 'cancelled', kind: 'danger', confirmKind: 'cancel_class' },
      ];
    case 'full':
      return [
        { targetStatus: 'in_progress', kind: 'primary' },
        openAction,
        { targetStatus: 'cancelled', kind: 'danger', confirmKind: 'cancel_class' },
      ];
    case 'in_progress':
      return [
        {
          targetStatus: 'completed',
          kind: 'primary',
          ...(cls.pendingCount > 0 ? { confirmKind: 'complete_with_pending' as const } : {}),
        },
        openAction,
        { targetStatus: 'cancelled', kind: 'danger', confirmKind: 'cancel_class' },
      ];
    case 'completed':
      return [
        { targetStatus: 'in_progress', kind: 'secondary' },
        openAction,
      ];
    default:
      return [];
  }
}

export type EnrollmentActionId =
  | 'markPaid'
  | 'activate'
  | 'reject'
  | 'passExam'
  | 'failExam'
  | 'transfer'
  | 'pause'
  | 'resume'
  | 'withdraw';

/** Allowed enrollment actions for the given enrollment + class status and caller permission. */
export function enrollmentActions(
  enrollmentStatus: string,
  classStatus: string,
  canOperate: boolean,
  paidAt: string | null | undefined,
): EnrollmentActionId[] {
  if (!canOperate || classStatus === 'cancelled') return [];
  const classAcceptsActive = classStatus === 'open' || classStatus === 'in_progress' || classStatus === 'full';
  const classAcceptsTransfer = classStatus === 'open' || classStatus === 'in_progress';
  switch (enrollmentStatus) {
    case 'pending':
      if (!classAcceptsActive) return [];
      return [...(!paidAt ? (['markPaid'] as const) : []), 'activate', 'reject'];
    case 'active':
      return [
        ...(!paidAt ? (['markPaid'] as const) : []),
        'passExam',
        'failExam',
        ...(classAcceptsTransfer ? (['transfer'] as const) : []),
        'pause',
        'withdraw',
      ];
    case 'paused':
      return [
        ...(classAcceptsActive ? (['resume'] as const) : []),
        ...(classAcceptsTransfer ? (['transfer'] as const) : []),
        'withdraw',
      ];
    case 'completed':
      return ['failExam'];
    case 'failed':
      return ['passExam'];
    default:
      return [];
  }
}

/** Group classes into lifecycle sections, keeping caller-owned classes first within each section. */
export function groupClassesByStage(items: AdminTrainingClass[]): {
  inProgress: AdminTrainingClass[];
  registration: AdminTrainingClass[];
  finished: AdminTrainingClass[];
} {
  const mineFirst = (a: AdminTrainingClass, b: AdminTrainingClass) => Number(b.isMine) - Number(a.isMine);
  const inProgress: AdminTrainingClass[] = [];
  const registration: AdminTrainingClass[] = [];
  const finished: AdminTrainingClass[] = [];
  for (const c of items) {
    if (c.status === 'in_progress') inProgress.push(c);
    else if (c.status === 'open' || c.status === 'full') registration.push(c);
    else finished.push(c);
  }
  return {
    inProgress: inProgress.sort(mineFirst),
    registration: registration.sort(mineFirst),
    finished: finished.sort(mineFirst),
  };
}

export const todayUlatYmd = () => todayIn('Asia/Ulaanbaatar');

export function trainingPerms(me: Me) {
  const canManage = me.persona.role === 'admin' || (me.persona.role === 'manager' && me.persona.teams.includes('surgalt'));
  const readOnly = me.actual.appRole === 'viewer' || me.persona.role === 'accountant';
  return {
    canManage,
    readOnly,
    canManageClass: canManage && !readOnly,
    canViewAll: canManage || readOnly,
  };
}

/** Mirror teacher scoping (own class students + unplaced) during admin View-As. */
/** Students in our copy of the CRM (deals and levels) whom the app's training list doesn't have: they never signed up
 *  in the app, or their account isn't in training. One row each: their level if they have one, else their deal.
 *  `seesAll`: the person gets the whole training list. When they don't, an account missing from it is a colleague's
 *  student, so only students without an account count. */
export function crmOnlyStudents(rows: Row[], listed: { accountId: string }[], seesAll: boolean): Row[] {
  const inList = new Set(listed.map((s) => s.accountId));
  const by = new Map<string, Row>();
  for (const r of rows) {
    if (r.entityTypeId !== 2 && r.entityTypeId !== SP.SURGALT) continue; // classes and refunds aren't students
    if (r.accountId && (!seesAll || inList.has(r.accountId))) continue;
    const k = studentKey(r);
    const prev = by.get(k);
    if (!prev || (prev.entityTypeId === 2 && r.entityTypeId !== 2)) by.set(k, r);
  }
  return [...by.values()].sort((a, b) => crmStudentName(a).localeCompare(crmStudentName(b)));
}

export const crmStudentName = (r: Row) => r.contact?.name || (r.title || `#${r.id}`).split(' — ')[0];

export function scopeStudentsForCaller<T extends { isMyStudent: boolean; eligibleCourseId: string | null }>(
  items: T[],
  canViewAll: boolean,
): T[] {
  if (canViewAll) return items;
  return items.some((s) => s.isMyStudent)
    ? items.filter((s) => s.isMyStudent || !s.eligibleCourseId)
    : items;
}

/** Expand FullCalendar's end time to 24:00 when any timed event ends at/past 22:00 or crosses midnight in `timeZone`. */
export function computeCalendarSlotMaxTime(
  events: { startsAt: string; endsAt: string }[],
  timeZone: string,
): '22:00:00' | '24:00:00' {
  const dayFmt = new Intl.DateTimeFormat('en-CA', { timeZone });
  const hourFmt = new Intl.DateTimeFormat('en-GB', { timeZone, hour: '2-digit', hour12: false });
  for (const ev of events) {
    const sd = new Date(ev.startsAt);
    const ed = new Date(ev.endsAt);
    if (Number.isNaN(sd.getTime()) || Number.isNaN(ed.getTime())) continue;
    if (dayFmt.format(ed) > dayFmt.format(sd)) return '24:00:00';
    const eh = Number(hourFmt.format(ed));
    if (eh >= 22 || (eh === 0 && ed.getTime() > sd.getTime())) return '24:00:00';
  }
  return '22:00:00';
}

export function sessionUlatYmd(iso: string): string {
  return new Date(iso).toLocaleDateString('en-CA', { timeZone: 'Asia/Ulaanbaatar' });
}

/**
 * Split sessions for the Class Drawer attendance tab:
 *   - Picks ONE `current` session to auto-expand (explicit initialSessionId -> today -> latest unmarked past -> next upcoming -> latest non-cancelled).
 *   - Collapses remaining `past` sessions (newest-first) and `future` sessions (soonest-first).
 *   - Surfaces any other session with unsaved drafts in `draftExtras` so drafts are never hidden.
 */
export function splitSessionsForAttendance(
  items: ClassSessionItem[],
  nowMs: number,
  draftSessionIds: Set<string>,
  initialSessionId?: string | null,
): {
  current: ClassSessionItem | null;
  past: ClassSessionItem[];
  future: ClassSessionItem[];
  draftExtras: ClassSessionItem[];
} {
  if (items.length === 0) return { current: null, past: [], future: [], draftExtras: [] };
  const sorted = [...items].sort((a, b) => Date.parse(a.startsAt) - Date.parse(b.startsAt));
  const todayYmd = new Date(nowMs).toLocaleDateString('en-CA', { timeZone: 'Asia/Ulaanbaatar' });

  let current: ClassSessionItem | null = null;
  if (initialSessionId) {
    current = sorted.find((s) => s.id === initialSessionId) || null;
  }
  const active = sorted.filter((s) => s.status !== 'cancelled');
  if (!current && active.length > 0) {
    const todaySessions = active.filter((s) => sessionUlatYmd(s.startsAt) === todayYmd);
    if (todaySessions.length > 0) {
      const unmarkedToday = todaySessions.filter((s) => s.attendanceCount === 0);
      const pool = unmarkedToday.length > 0 ? unmarkedToday : todaySessions;
      current = [...pool].sort((a, b) => Math.abs(Date.parse(a.startsAt) - nowMs) - Math.abs(Date.parse(b.startsAt) - nowMs))[0];
    }
  }
  if (!current && active.length > 0) {
    const unmarkedPast = active.filter((s) => Date.parse(s.endsAt) <= nowMs && s.attendanceCount === 0);
    if (unmarkedPast.length > 0) current = unmarkedPast[unmarkedPast.length - 1];
  }
  if (!current && active.length > 0) {
    const upcoming = active.filter((s) => Date.parse(s.endsAt) > nowMs);
    if (upcoming.length > 0) current = upcoming[0];
  }
  if (!current && active.length > 0) {
    current = active[active.length - 1];
  }
  if (!current) {
    current = sorted[sorted.length - 1];
  }

  const past: ClassSessionItem[] = [];
  const future: ClassSessionItem[] = [];
  const draftExtras: ClassSessionItem[] = [];
  for (const s of sorted) {
    if (s.id === current.id) continue;
    if (draftSessionIds.has(s.id)) {
      draftExtras.push(s);
      continue;
    }
    const endsMs = Date.parse(s.endsAt);
    if (endsMs <= nowMs || s.status === 'completed' || s.status === 'cancelled') past.push(s);
    else future.push(s);
  }
  past.reverse();
  return { current, past, future, draftExtras };
}

const EXAM_TITLE_RE = /шалгалт|exam|final|시험/i;
const MIDTERM_TITLE_RE = /дунд|явцын|midterm|quiz|중간|쪽지/i;
const isFinalExamTitle = (title: string) => EXAM_TITLE_RE.test(title) && !MIDTERM_TITLE_RE.test(title);

/**
 * Determine whether final exam grading should be prominently highlighted for a class:
 * false early/mid-class or with 0 active enrollments; true when class is completed,
 * all curriculum topics are finished, an exam-titled session has ended, or the last session has ended.
 */
export function isClassReadyForGrading(
  detail: { status: string; steps: { id: string; stepOrder: number; title: string }[] },
  sessions: ClassSessionItem[],
  activeEnrollments: { lastCompletedStepId: string | null }[],
  nowMs = Date.now(),
): boolean {
  if (activeEnrollments.length === 0) return false;
  if (detail.status === 'cancelled' || detail.status === 'open' || detail.status === 'full') return false;
  if (detail.status === 'completed') return true;
  if (detail.steps.length > 0) {
    const prog = nextCurriculumStep(detail.steps, classCurrentStep(activeEnrollments, detail.steps).stepId);
    if (prog.done) return true;
  }
  const nonCancelled = sessions.filter((s) => s.status !== 'cancelled');
  if (nonCancelled.some((s) => isFinalExamTitle(s.title) && (s.status === 'completed' || Date.parse(s.endsAt) <= nowMs))) {
    return true;
  }
  if (nonCancelled.length > 0) {
    const last = [...nonCancelled].sort((a, b) => Date.parse(a.endsAt) - Date.parse(b.endsAt))[nonCancelled.length - 1];
    if (last.status === 'completed' || Date.parse(last.endsAt) <= nowMs) return true;
  }
  return false;
}

/** Return the current step, next step, and counts for a class's pinned curriculum steps. */
export function nextCurriculumStep<T extends { id: string; stepOrder: number; title: string }>(
  steps: T[],
  currentStepId: string | null | undefined,
): { current: T | null; next: T | null; completedCount: number; total: number; done: boolean } {
  if (steps.length === 0) return { current: null, next: null, completedCount: 0, total: 0, done: false };
  const idx = currentStepId ? steps.findIndex((s) => s.id === currentStepId) : -1;
  if (idx < 0) return { current: null, next: steps[0], completedCount: 0, total: steps.length, done: false };
  const next = steps[idx + 1] ?? null;
  return { current: steps[idx], next, completedCount: idx + 1, total: steps.length, done: next === null };
}

/** Determine the representative current step for a class's active enrollments (majority, tie-broken by highest stepOrder). */
export function classCurrentStep(
  enrollments: { lastCompletedStepId: string | null }[],
  steps: { id: string; stepOrder: number; title: string }[],
): { stepId: string | null; mixed: boolean } {
  if (enrollments.length === 0 || steps.length === 0) return { stepId: null, mixed: false };
  const orderOf = new Map(steps.map((s) => [s.id, s.stepOrder]));
  const counts = new Map<string, number>();
  for (const e of enrollments) {
    const key = e.lastCompletedStepId && orderOf.has(e.lastCompletedStepId) ? e.lastCompletedStepId : '';
    counts.set(key, (counts.get(key) || 0) + 1);
  }
  let bestKey = '';
  let bestCount = -1;
  let bestOrder = -2;
  for (const [key, count] of counts) {
    const order = key ? (orderOf.get(key) ?? -1) : -1;
    if (count > bestCount || (count === bestCount && order > bestOrder)) {
      bestKey = key;
      bestCount = count;
      bestOrder = order;
    }
  }
  return { stepId: bestKey || null, mixed: counts.size > 1 };
}

/** Strict integer parser for optional numeric form inputs: empty string = valid null, invalid/decimal/out-of-bounds = false. */
export function parseOptionalInt(raw: string, min: number, max = Number.MAX_SAFE_INTEGER): { ok: true; value: number | null } | { ok: false } {
  const s = raw.trim();
  if (!s) return { ok: true, value: null };
  const n = Number(s);
  if (!Number.isInteger(n) || n < min || n > max) return { ok: false };
  return { ok: true, value: n };
}

/** Build the PUT /sessions/{id}/attendance marks payload, always stripping reason when mark is 'present'. */
export function buildAttendanceMarksPayload(draft: AttendanceDraft) {
  return Object.entries(draft).map(([accountId, x]) => ({
    accountId,
    mark: x.mark,
    reason: x.mark === 'present' ? null : x.reason || null,
  }));
}

/** Merge days/time/location edits into a class schedule object while preserving unknown keys. */
export function mergeClassSchedule(
  prev: Record<string, unknown> | undefined,
  fields: { days: string; time: string; location: string },
): Record<string, unknown> {
  const next: Record<string, unknown> = { ...(prev || {}) };
  for (const [k, v] of Object.entries(fields)) {
    const trimmed = v.trim();
    if (trimmed) next[k] = trimmed;
    else delete next[k];
  }
  return next;
}

/** Validate recurring session generation inputs (mirrors backend adminGenerateClassSessions). */
export function validateGenerateSessions(input: {
  startDate: string;
  weekdays: number[];
  startTime: string;
  endTime: string;
  count: string;
}): boolean {
  const n = Number(input.count);
  return Boolean(
    input.startDate
    && input.weekdays.length > 0
    && input.startTime
    && input.endTime
    && input.endTime > input.startTime
    && Number.isInteger(n)
    && n >= 1
    && n <= 60,
  );
}

export function canManuallyEnrollStudent(
  st: { eligibleCourseId: string | null; eligibleForCourse: boolean; activeClassId: string | null },
  canManageClass: boolean,
): { allowed: boolean; needsOverride: boolean; isUnplaced: boolean } {
  const isUnplaced = !st.eligibleCourseId;
  const needsOverride = !st.eligibleForCourse;
  const canOverride = canManageClass || isUnplaced;
  return {
    allowed: !st.activeClassId && (!needsOverride || canOverride),
    needsOverride,
    isUnplaced,
  };
}

/** 4-step training journey stage index (0=Placement, 1=Enrollment, 2=In Class, 3=Exam & Next Level). */
export function studentTrainingJourneyStep(input: {
  eligibleCourseId: string | null | undefined;
  enrollmentStatus: string | null | undefined;
  classStatus: string | null | undefined;
  examResult: string | null | undefined;
}): { active: 0 | 1 | 2 | 3; completedAll: boolean } {
  if (!input.eligibleCourseId) return { active: 0, completedAll: false };
  if (!input.enrollmentStatus || input.enrollmentStatus === 'withdrawn' || input.enrollmentStatus === 'rejected' || input.enrollmentStatus === 'cancelled') {
    return { active: 1, completedAll: false };
  }
  if (input.enrollmentStatus === 'pending') return { active: 1, completedAll: false };
  if (input.enrollmentStatus === 'completed' || input.enrollmentStatus === 'failed' || input.examResult) {
    return { active: 3, completedAll: input.examResult === 'passed' || input.enrollmentStatus === 'completed' };
  }
  if (input.classStatus === 'completed') return { active: 3, completedAll: false };
  return { active: 2, completedAll: false };
}

/** Build ordered level progression chains from active courses' nextCourseId pointers (cycle-safe). */
export function buildProgressionChains<T extends { id: string; nextCourseId: string | null; active: boolean; sortOrder: number }>(
  courses: T[],
): { chains: T[][]; hasCycle: boolean } {
  const active = [...courses].filter((c) => c.active).sort((a, b) => a.sortOrder - b.sortOrder);
  const byId = new Map(active.map((c) => [c.id, c]));
  const hasIncoming = new Set<string>();
  for (const c of active) {
    if (c.nextCourseId && byId.has(c.nextCourseId)) hasIncoming.add(c.nextCourseId);
  }
  const visited = new Set<string>();
  const chains: T[][] = [];
  let hasCycle = false;

  const walk = (start: T) => {
    const chain: T[] = [];
    const pathSet = new Set<string>();
    let cur: T | undefined = start;
    while (cur) {
      if (pathSet.has(cur.id)) { hasCycle = true; break; }
      if (visited.has(cur.id)) break;
      pathSet.add(cur.id);
      visited.add(cur.id);
      chain.push(cur);
      cur = cur.nextCourseId ? byId.get(cur.nextCourseId) : undefined;
    }
    if (chain.length > 0) chains.push(chain);
  };

  for (const c of active) {
    if (!hasIncoming.has(c.id)) walk(c);
  }
  // Catch any nodes that are part of a pure cycle with no root.
  for (const c of active) {
    if (!visited.has(c.id)) {
      hasCycle = true;
      walk(c);
    }
  }
  return { chains, hasCycle };
}

/** Compute waiting students vs open seats per course level for demand-vs-supply indicators. */
export function computeLevelCapacity(
  courses: { id: string }[],
  classes: { courseId: string; status: string; seats: number | null; seatsTaken: number }[],
  students: { eligibleCourseId: string | null; activeClassId: string | null }[],
): Map<string, { waiting: number; openSeats: number; unlimitedSeats: boolean; openClasses: number; shortage: boolean }> {
  const map = new Map<string, { waiting: number; openSeats: number; unlimitedSeats: boolean; openClasses: number; shortage: boolean }>();
  for (const c of courses) {
    map.set(c.id, { waiting: 0, openSeats: 0, unlimitedSeats: false, openClasses: 0, shortage: false });
  }
  for (const cl of classes) {
    if (cl.status !== 'open') continue;
    const entry = map.get(cl.courseId);
    if (!entry) continue;
    entry.openClasses += 1;
    if (cl.seats == null) entry.unlimitedSeats = true;
    else entry.openSeats += Math.max(0, cl.seats - cl.seatsTaken);
  }
  for (const st of students) {
    if (!st.eligibleCourseId || st.activeClassId) continue;
    const entry = map.get(st.eligibleCourseId);
    if (entry) entry.waiting += 1;
  }
  for (const entry of map.values()) {
    entry.shortage = entry.waiting > 0 && !entry.unlimitedSeats && entry.waiting > entry.openSeats;
  }
  return map;
}

export interface PagedResult<T> { items: T[]; truncated: boolean }

/** Fetches cursor-paginated pages until nextCursor is null or maxPages is reached. */
export async function fetchAllPages<T>(
  fetchPage: (cursor?: string) => Promise<{ items: T[]; nextCursor?: string | null }>,
  maxPages = 25,
): Promise<PagedResult<T>> {
  const items: T[] = [];
  let cursor: string | undefined;
  for (let page = 0; page < maxPages; page++) {
    const res = await fetchPage(cursor);
    items.push(...(res.items || []));
    if (!res.nextCursor) return { items, truncated: false };
    cursor = res.nextCursor;
  }
  return { items, truncated: true };
}

/** Cycles a matrix attendance cell on click: empty -> present -> late -> absent -> excused -> empty. */
export function nextAttendanceMarkCycle(current?: AttendanceMark | null): AttendanceMark | null {
  switch (current) {
    case 'present': return 'late';
    case 'late': return 'absent';
    case 'absent': return 'excused';
    case 'excused': return null;
    default: return 'present';
  }
}

export function localeFor(lang: Lang): string {
  return lang === 'ko' ? 'ko-KR' : lang === 'en' ? 'en-GB' : 'mn-MN';
}
