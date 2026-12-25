import { describe, expect, it } from 'vitest';
import {
  activeClassCount,
  autoFillPlacementBands,
  buildAttendanceMarksPayload,
  buildProgressionChains,
  canManuallyEnrollStudent,
  classCurrentStep,
  classLifecycleActions,
  computeCalendarSlotMaxTime,
  computeLevelCapacity,
  crmOnlyStudents,
  enrollmentActions,
  fetchAllPages,
  groupClassesByStage,
  isBlockedPendingActivation,
  isClassAttendanceOpen,
  isClassReadyForGrading,
  isClassStartOverdue,
  isReturningTrainingStudent,
  isSessionAttendanceOpen,
  isStudyingTrainingStudent,
  localeFor,
  mergeClassSchedule,
  nextAttendanceMarkCycle,
  nextCurriculumStep,
  parseOptionalInt,
  sortTrainingDealStudents,
  splitSessionsForAttendance,
  trainingDealStage,
  trainingStudentFlowSteps,
  validateGenerateSessions,
  validatePlacementBands,
  validatePlacementDraft,
} from '../web/screens/trainingHelpers';
import { toLocalInput, type Row } from '../web/lib';
import { attendanceTone, isReadyForAbroadLevel, levelColor, UNPLACED_COLOR } from '../web/screens/trainingColors';
import { filterTrainingStudentsForPreset } from '../web/screens/TrainingSheet';
import type { AdminTrainingClass, ClassSessionItem, TrainingStudentOption } from '../shared/appapi';

function makeClass(over: Partial<AdminTrainingClass> = {}): AdminTrainingClass {
  return {
    id: 'c1',
    courseId: 'course1',
    name: '1A Evening',
    startsOn: null,
    schedule: {},
    scheduleType: null,
    seats: 10,
    seatsTaken: 5,
    status: 'open',
    curriculumVersion: 1,
    teacherId: null,
    teacherName: null,
    enrollmentStatus: null,
    courseTitle: 'Level 1A',
    levelCode: '1A',
    monthlyFee: 330000,
    sessionCount: 0,
    upcomingSessionCount: 0,
    pendingCount: 0,
    unmarkedSessionCount: 0,
    isMine: false,
    canOperate: true,
    ...over,
  };
}

function makeSession(over: Partial<ClassSessionItem> = {}): ClassSessionItem {
  return {
    id: 's1',
    classId: 'c1',
    teacherId: 't1',
    teacherName: 'Teacher',
    title: 'Lesson 1',
    startsAt: '2026-12-20T10:00:00Z',
    endsAt: '2026-12-20T12:00:00Z',
    locationOrLink: '',
    status: 'scheduled',
    attendanceCount: 0,
    ...over,
  };
}

describe('trainingHelpers', () => {
  it('parseOptionalInt allows empty and valid integers in range, rejects decimals and out-of-range', () => {
    expect(parseOptionalInt('', 1, 6)).toEqual({ ok: true, value: null });
    expect(parseOptionalInt('   ', 1, 6)).toEqual({ ok: true, value: null });
    expect(parseOptionalInt('1', 1, 6)).toEqual({ ok: true, value: 1 });
    expect(parseOptionalInt('6', 1, 6)).toEqual({ ok: true, value: 6 });
    expect(parseOptionalInt('0', 1, 6)).toEqual({ ok: false });
    expect(parseOptionalInt('7', 1, 6)).toEqual({ ok: false });
    expect(parseOptionalInt('2.5', 1, 6)).toEqual({ ok: false });
    expect(parseOptionalInt('abc', 1, 6)).toEqual({ ok: false });
  });

  it('buildAttendanceMarksPayload strips reason for present and preserves non-empty reasons otherwise', () => {
    const out = buildAttendanceMarksPayload({
      s1: { mark: 'present', reason: 'stale note' },
      s2: { mark: 'late', reason: 'Bus delayed' },
      s3: { mark: 'absent', reason: '' },
    });
    expect(out).toEqual([
      { accountId: 's1', mark: 'present', reason: null },
      { accountId: 's2', mark: 'late', reason: 'Bus delayed' },
      { accountId: 's3', mark: 'absent', reason: null },
    ]);
  });

  it('mergeClassSchedule preserves unknown keys while updating or deleting days/time/location', () => {
    expect(mergeClassSchedule(
      { roomCode: 'A3', days: 'Mon', time: '10:00' },
      { days: 'Mon, Wed', time: '  ', location: 'Room 302' },
    )).toEqual({ roomCode: 'A3', days: 'Mon, Wed', location: 'Room 302' });
  });

  it('validateGenerateSessions enforces count bounds, weekdays, and time order', () => {
    const base = { startDate: '2027-01-04', weekdays: [1, 3, 5], startTime: '10:00', endTime: '12:00', count: '12' };
    expect(validateGenerateSessions(base)).toBe(true);
    expect(validateGenerateSessions({ ...base, weekdays: [] })).toBe(false);
    expect(validateGenerateSessions({ ...base, endTime: '10:00' })).toBe(false);
    expect(validateGenerateSessions({ ...base, count: '0' })).toBe(false);
    expect(validateGenerateSessions({ ...base, count: '61' })).toBe(false);
    expect(validateGenerateSessions({ ...base, count: '1.5' })).toBe(false);
  });

  it('localeFor maps dashboard language codes to BCP-47 tags', () => {
    expect(localeFor('mn')).toBe('mn-MN');
    expect(localeFor('en')).toBe('en-GB');
    expect(localeFor('ko')).toBe('ko-KR');
  });

  it('toLocalInput handles null, invalid ISO, and formats valid timestamps', () => {
    expect(toLocalInput(null)).toBe('');
    expect(toLocalInput(undefined)).toBe('');
    expect(toLocalInput('not-a-date')).toBe('');
    expect(toLocalInput('2027-01-05T03:04:00.000Z')).toMatch(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/);
  });

  it('classLifecycleActions enforces manager gate, full-seat guard, and destructive confirmations', () => {
    expect(classLifecycleActions(makeClass({ status: 'open' }), false)).toEqual([]);

    const openActs = classLifecycleActions(makeClass({ status: 'open' }), true);
    expect(openActs.map((a) => a.targetStatus)).toEqual(['in_progress', 'full', 'cancelled']);
    expect(openActs[2].confirmKind).toBe('cancel_class');

    const fullActs = classLifecycleActions(makeClass({ status: 'full', seats: 10, seatsTaken: 10 }), true);
    expect(fullActs.find((a) => a.targetStatus === 'open')).toEqual({
      targetStatus: 'open',
      kind: 'secondary',
      disabled: true,
      disabledReason: 'seats_full',
    });

    const inProgPending = classLifecycleActions(makeClass({ status: 'in_progress', pendingCount: 2 }), true);
    expect(inProgPending.find((a) => a.targetStatus === 'completed')?.confirmKind).toBe('complete_with_pending');
    const inProgNoPending = classLifecycleActions(makeClass({ status: 'in_progress', pendingCount: 0 }), true);
    expect(inProgNoPending.find((a) => a.targetStatus === 'completed')?.confirmKind).toBeUndefined();

    expect(classLifecycleActions(makeClass({ status: 'completed', seats: 10, seatsTaken: 5 }), true).map((a) => a.targetStatus))
      .toEqual(['in_progress', 'open']);
    expect(classLifecycleActions(makeClass({ status: 'cancelled' }), true)).toEqual([]);
  });

  it('enrollmentActions gates admissions/billing on managers and grading on class readiness', () => {
    expect(enrollmentActions('active', 'in_progress', false, null)).toEqual([]);
    expect(enrollmentActions('active', 'cancelled', true, null)).toEqual([]);
    // Manager on ready in_progress class
    expect(enrollmentActions('active', 'in_progress', true, null, true, true))
      .toEqual(['markPaid', 'passExam', 'failExam', 'transfer', 'pause', 'withdraw']);
    expect(enrollmentActions('active', 'in_progress', true, '2026-12-01T00:00:00Z', true, true))
      .toEqual(['passExam', 'failExam', 'transfer', 'pause', 'withdraw']);
    // Manager on unready in_progress class or open class cannot grade yet
    expect(enrollmentActions('active', 'in_progress', true, null, true, false))
      .toEqual(['markPaid', 'transfer', 'pause', 'withdraw']);
    expect(enrollmentActions('active', 'open', true, null, true, true))
      .toEqual(['markPaid', 'transfer', 'pause', 'withdraw']);
    // Teacher only sees grading when ready, never admissions/transfer/pause/withdraw/markPaid
    expect(enrollmentActions('active', 'in_progress', true, null, false, false)).toEqual([]);
    expect(enrollmentActions('active', 'in_progress', true, null, false, true)).toEqual(['passExam', 'failExam']);
    expect(enrollmentActions('pending', 'open', true, null, false)).toEqual([]);
    expect(enrollmentActions('paused', 'in_progress', true, null, false)).toEqual([]);
    // Manager paused/pending/re-grade
    expect(enrollmentActions('paused', 'in_progress', true, null)).toEqual(['resume', 'transfer', 'withdraw']);
    expect(enrollmentActions('paused', 'completed', true, null)).toEqual(['withdraw']);
    expect(enrollmentActions('pending', 'completed', true, null)).toEqual([]);
    expect(enrollmentActions('pending', 'open', true, null)).toEqual(['markPaid', 'activate', 'reject']);
    expect(enrollmentActions('completed', 'completed', true, null)).toEqual(['failExam']);
    expect(enrollmentActions('failed', 'in_progress', true, null)).toEqual(['passExam']);
    expect(enrollmentActions('completed', 'open', true, null)).toEqual([]);
    expect(enrollmentActions('withdrawn', 'open', true, null)).toEqual([]);
  });

  it('activeClassCount, isClassAttendanceOpen, and isSessionAttendanceOpen gate pre-start and future attendance', () => {
    expect(activeClassCount({ seatsTaken: 8, pendingCount: 3 })).toBe(5);
    expect(activeClassCount({ seatsTaken: 1, pendingCount: 3 })).toBe(0);
    expect(isClassAttendanceOpen('open')).toBe(false);
    expect(isClassAttendanceOpen('full')).toBe(false);
    expect(isClassAttendanceOpen('in_progress')).toBe(true);
    expect(isClassAttendanceOpen('completed')).toBe(true);
    expect(isClassAttendanceOpen('cancelled')).toBe(false);
    const todaySess = { startsAt: '2026-12-22T10:00:00Z', status: 'scheduled' };
    const futureSess = { startsAt: '2026-12-24T10:00:00Z', status: 'scheduled' };
    expect(isSessionAttendanceOpen(todaySess, 'open', '2026-12-22')).toBe(false);
    expect(isSessionAttendanceOpen(todaySess, 'in_progress', '2026-12-22')).toBe(true);
    expect(isSessionAttendanceOpen(futureSess, 'in_progress', '2026-12-22')).toBe(false);
    expect(isSessionAttendanceOpen({ ...todaySess, status: 'cancelled' }, 'in_progress', '2026-12-22')).toBe(false);
  });

  it('groupClassesByStage buckets by lifecycle and sorts caller-owned classes first', () => {
    const a = makeClass({ id: 'a', status: 'in_progress', isMine: false });
    const b = makeClass({ id: 'b', status: 'in_progress', isMine: true });
    const c = makeClass({ id: 'c', status: 'open', isMine: false });
    const d = makeClass({ id: 'd', status: 'full', isMine: true });
    const e = makeClass({ id: 'e', status: 'completed', isMine: false });
    const f = makeClass({ id: 'f', status: 'cancelled', isMine: true });
    const grouped = groupClassesByStage([a, b, c, d, e, f]);
    expect(grouped.inProgress.map((x) => x.id)).toEqual(['b', 'a']);
    expect(grouped.registration.map((x) => x.id)).toEqual(['d', 'c']);
    expect(grouped.finished.map((x) => x.id)).toEqual(['f', 'e']);
  });

  it('nextCurriculumStep handles empty, unstarted, middle, last, and unknown IDs', () => {
    const steps = [
      { id: 's1', stepOrder: 1, title: 'Hangul' },
      { id: 's2', stepOrder: 2, title: 'Greetings' },
      { id: 's3', stepOrder: 3, title: 'Final' },
    ];
    expect(nextCurriculumStep([], null)).toEqual({ current: null, next: null, completedCount: 0, total: 0, done: false });
    expect(nextCurriculumStep(steps, null)).toEqual({ current: null, next: steps[0], completedCount: 0, total: 3, done: false });
    expect(nextCurriculumStep(steps, 'unknown')).toEqual({ current: null, next: steps[0], completedCount: 0, total: 3, done: false });
    expect(nextCurriculumStep(steps, 's1')).toEqual({ current: steps[0], next: steps[1], completedCount: 1, total: 3, done: false });
    expect(nextCurriculumStep(steps, 's3')).toEqual({ current: steps[2], next: null, completedCount: 3, total: 3, done: true });
  });

  it('classCurrentStep returns majority step, detects mixed progress, and tie-breaks by highest stepOrder', () => {
    const steps = [
      { id: 's1', stepOrder: 1, title: 'Hangul' },
      { id: 's2', stepOrder: 2, title: 'Greetings' },
    ];
    expect(classCurrentStep([], steps)).toEqual({ stepId: null, mixed: false });
    expect(classCurrentStep([{ lastCompletedStepId: 's1' }, { lastCompletedStepId: 's1' }], steps)).toEqual({ stepId: 's1', mixed: false });
    expect(classCurrentStep([{ lastCompletedStepId: 's1' }, { lastCompletedStepId: 's2' }, { lastCompletedStepId: 's1' }], steps))
      .toEqual({ stepId: 's1', mixed: true });
    expect(classCurrentStep([{ lastCompletedStepId: 's1' }, { lastCompletedStepId: 's2' }], steps))
      .toEqual({ stepId: 's2', mixed: true });
  });

  it('canManuallyEnrollStudent checks active class and eligibility flags', () => {
    expect(canManuallyEnrollStudent({ eligibleCourseId: 'c1', eligibleForCourse: true, activeClassId: null }))
      .toEqual({ allowed: true, needsOverride: false, isUnplaced: false });
    expect(canManuallyEnrollStudent({ eligibleCourseId: null, eligibleForCourse: false, activeClassId: null }))
      .toEqual({ allowed: true, needsOverride: true, isUnplaced: true });
    expect(canManuallyEnrollStudent({ eligibleCourseId: 'c2', eligibleForCourse: false, activeClassId: null }))
      .toEqual({ allowed: true, needsOverride: true, isUnplaced: false });
    expect(canManuallyEnrollStudent({ eligibleCourseId: 'c2', eligibleForCourse: false, activeClassId: 'cls-1' }))
      .toEqual({ allowed: false, needsOverride: true, isUnplaced: false });
  });

  it('levelColor, attendanceTone, and isReadyForAbroadLevel classify dynamic levels cleanly', () => {
    expect(levelColor(null)).toBe(UNPLACED_COLOR);
    expect(levelColor('1A')).toBe(levelColor('1B'));
    expect(levelColor('1A')).not.toBe(levelColor('2A'));
    expect(levelColor('6B')).toBe('#7c3aed');
    expect(attendanceTone(null)).toBe('none');
    expect(attendanceTone(0.65)).toBe('bad');
    expect(attendanceTone(0.75)).toBe('wait');
    expect(attendanceTone(0.9)).toBe('good');
    expect(isReadyForAbroadLevel(null)).toBe(false);
    expect(isReadyForAbroadLevel('1A')).toBe(false);
    expect(isReadyForAbroadLevel('2B')).toBe(false);
    expect(isReadyForAbroadLevel('3A')).toBe(true);
    expect(isReadyForAbroadLevel('6B')).toBe(true);
  });

  it('filterTrainingStudentsForPreset filters all built-in training sheet presets', () => {
    const base: TrainingStudentOption = {
      accountId: 's1', fullName: 'A', phone: null, trainingStatus: 'active',
      eligibleCourseId: null, eligibleLevelCode: null, eligibilitySource: null,
      activeClassId: null, activeClassName: null, activeClassCourseId: null,
      activeClassLevelCode: null, enrollmentStatus: null, paidAt: null,
      contractStatus: null, attendanceRate: null, teacherName: null,
      completedSteps: 0, totalSteps: 0, openAssessmentId: null,
      openAssessmentStatus: null, isMyStudent: false, eligibleForCourse: false,
    };
    const rows: TrainingStudentOption[] = [
      { ...base, accountId: 'unplaced' },
      { ...base, accountId: 'waiting', eligibleCourseId: 'c1', eligibleLevelCode: '1A' },
      { ...base, accountId: 'low', eligibleCourseId: 'c1', eligibleLevelCode: '1A', activeClassId: 'cl1', attendanceRate: 0.65, paidAt: '2026-01-01T00:00:00Z', contractStatus: 'signed' },
      { ...base, accountId: 'unpaid', eligibleCourseId: 'c3', eligibleLevelCode: '3A', activeClassId: 'cl3', attendanceRate: 0.95, paidAt: null, contractStatus: 'unsigned' },
    ];
    expect(filterTrainingStudentsForPreset(rows, 'allStudents').map((r) => r.accountId)).toEqual(['unplaced', 'waiting', 'low', 'unpaid']);
    expect(filterTrainingStudentsForPreset(rows, 'unplaced').map((r) => r.accountId)).toEqual(['unplaced']);
    expect(filterTrainingStudentsForPreset(rows, 'noClass').map((r) => r.accountId)).toEqual(['waiting']);
    expect(filterTrainingStudentsForPreset(rows, 'lowAtt').map((r) => r.accountId)).toEqual(['low']);
    expect(filterTrainingStudentsForPreset(rows, 'unpaidUnsigned').map((r) => r.accountId)).toEqual(['unpaid']);
    expect(filterTrainingStudentsForPreset(rows, 'abroad').map((r) => r.accountId)).toEqual(['unpaid']);
  });

  it('isStudyingTrainingStudent matches Phase 2 active/paused enrollments including early-activated students', () => {
    expect(isStudyingTrainingStudent({ activeClassId: null, enrollmentStatus: 'active' })).toBe(false);
    expect(isStudyingTrainingStudent({ activeClassId: 'cl1', enrollmentStatus: 'pending' })).toBe(false);
    expect(isStudyingTrainingStudent({ activeClassId: 'cl1', enrollmentStatus: 'completed' })).toBe(false);
    expect(isStudyingTrainingStudent({ activeClassId: 'cl1', enrollmentStatus: 'active' })).toBe(true);
    expect(isStudyingTrainingStudent({ activeClassId: 'cl1', enrollmentStatus: 'paused' })).toBe(true);
  });

  it('buildProgressionChains builds ordered ladders and handles cycles safely', () => {
    const courses = [
      { id: '1a', nextCourseId: '1b', active: true, sortOrder: 1 },
      { id: '1b', nextCourseId: '2a', active: true, sortOrder: 2 },
      { id: '2a', nextCourseId: null, active: true, sortOrder: 3 },
      { id: 'off', nextCourseId: null, active: false, sortOrder: 4 },
    ];
    const res = buildProgressionChains(courses);
    expect(res.hasCycle).toBe(false);
    expect(res.chains.map((ch) => ch.map((c) => c.id))).toEqual([['1a', '1b', '2a']]);

    const cyc = buildProgressionChains([
      { id: 'x', nextCourseId: 'y', active: true, sortOrder: 1 },
      { id: 'y', nextCourseId: 'x', active: true, sortOrder: 2 },
    ]);
    expect(cyc.hasCycle).toBe(true);
    expect(cyc.chains[0].map((c) => c.id)).toEqual(['x', 'y']);
  });

  it('computeLevelCapacity detects seat shortages and nextAttendanceMarkCycle cycles cleanly', () => {
    const cap = computeLevelCapacity(
      [{ id: '1a' }, { id: '2a' }],
      [{ courseId: '1a', status: 'open', seats: 10, seatsTaken: 9 }],
      [
        { eligibleCourseId: '1a', activeClassId: null },
        { eligibleCourseId: '1a', activeClassId: null },
        { eligibleCourseId: '2a', activeClassId: 'cl2' },
      ],
    );
    expect(cap.get('1a')).toEqual({ waiting: 2, openSeats: 1, unlimitedSeats: false, openClasses: 1, shortage: true });
    expect(cap.get('2a')).toEqual({ waiting: 0, openSeats: 0, unlimitedSeats: false, openClasses: 0, shortage: false });

    expect(nextAttendanceMarkCycle(null)).toBe('present');
    expect(nextAttendanceMarkCycle('present')).toBe('late');
    expect(nextAttendanceMarkCycle('late')).toBe('absent');
    expect(nextAttendanceMarkCycle('absent')).toBe('excused');
    expect(nextAttendanceMarkCycle('excused')).toBeNull();
  });

  it('fetchAllPages collects all cursor pages and flags truncation at maxPages', async () => {
    const pages: Record<string, { items: number[]; nextCursor: string | null }> = {
      start: { items: [1, 2], nextCursor: 'c2' },
      c2: { items: [3, 4], nextCursor: 'c3' },
      c3: { items: [5], nextCursor: null },
    };
    const seen: string[] = [];
    const full = await fetchAllPages(async (cursor) => {
      const k = cursor || 'start';
      seen.push(k);
      return pages[k];
    });
    expect(full).toEqual({ items: [1, 2, 3, 4, 5], truncated: false });
    expect(seen).toEqual(['start', 'c2', 'c3']);

    const cut = await fetchAllPages(async (cursor) => pages[cursor || 'start'], 2);
    expect(cut).toEqual({ items: [1, 2, 3, 4], truncated: true });
  });

  it('splitSessionsForAttendance keeps future days schedule-only and respects attendanceOpen', () => {
    const now = Date.parse('2026-12-22T08:00:00Z'); // 2026-12-22 16:00 ULAT
    const pastDone = makeSession({ id: 'p1', startsAt: '2026-12-18T10:30:00Z', endsAt: '2026-12-18T12:30:00Z', status: 'completed', attendanceCount: 5 });
    const pastUnmarked = makeSession({ id: 'p2', startsAt: '2026-12-20T10:30:00Z', endsAt: '2026-12-20T12:30:00Z', status: 'scheduled', attendanceCount: 0 });
    const todaySess = makeSession({ id: 't1', startsAt: '2026-12-22T10:30:00Z', endsAt: '2026-12-22T12:30:00Z', status: 'scheduled', attendanceCount: 0 });
    const fut1 = makeSession({ id: 'f1', startsAt: '2026-12-24T10:30:00Z', endsAt: '2026-12-24T12:30:00Z', status: 'scheduled', attendanceCount: 0 });
    const fut2 = makeSession({ id: 'f2', startsAt: '2026-12-26T10:30:00Z', endsAt: '2026-12-26T12:30:00Z', status: 'scheduled', attendanceCount: 0 });

    // 1. Explicit initialSessionId on a future day never becomes current attendance target
    const byInit = splitSessionsForAttendance([pastDone, pastUnmarked, todaySess, fut1, fut2], now, new Set(), 'f2');
    expect(byInit.current?.id).toBe('t1');
    expect(byInit.future.map((s) => s.id)).toEqual(['f1', 'f2']);

    // 2. Pre-start class (attendanceOpen=false) keeps current null
    const preStart = splitSessionsForAttendance([pastDone, todaySess, fut1], now, new Set(), null, false);
    expect(preStart.current).toBeNull();

    // 3. Today's session wins over unmarked past
    const byToday = splitSessionsForAttendance([pastDone, pastUnmarked, todaySess, fut1, fut2], now, new Set());
    expect(byToday.current?.id).toBe('t1');
    expect(byToday.past.map((s) => s.id)).toEqual(['p2', 'p1']);
    expect(byToday.future.map((s) => s.id)).toEqual(['f1', 'f2']);

    // 4. Without today, latest unmarked past wins
    const byUnmarked = splitSessionsForAttendance([pastDone, pastUnmarked, fut1, fut2], now, new Set());
    expect(byUnmarked.current?.id).toBe('p2');
    expect(byUnmarked.past.map((s) => s.id)).toEqual(['p1']);
    expect(byUnmarked.future.map((s) => s.id)).toEqual(['f1', 'f2']);

    // 5. Without today or unmarked past, latest past session wins (future stays collapsed)
    const byLatestPast = splitSessionsForAttendance([pastDone, fut1, fut2], now, new Set(['pastDone_none']));
    expect(byLatestPast.current?.id).toBe('p1');
    expect(byLatestPast.past).toEqual([]);
    expect(byLatestPast.future.map((s) => s.id)).toEqual(['f1', 'f2']);

    // 6. Draft sessions surface in draftExtras
    const withDraft = splitSessionsForAttendance([pastDone, todaySess, fut1], now, new Set(['p1']));
    expect(withDraft.draftExtras.map((s) => s.id)).toEqual(['p1']);
    expect(withDraft.past).toEqual([]);
  });

  it('isClassReadyForGrading hides grading mid-class and triggers on end/topics/exam/last session', () => {
    const now = Date.parse('2026-12-22T15:00:00Z');
    const steps = [
      { id: 's1', stepOrder: 1, title: 'Ch 1' },
      { id: 's2', stepOrder: 2, title: 'Ch 2' },
    ];
    const activeMid = [{ lastCompletedStepId: 's1' }];
    const activeDone = [{ lastCompletedStepId: 's2' }];
    const futLesson = makeSession({ id: 'l1', title: 'Ch 2', endsAt: '2026-12-25T12:00:00Z', status: 'scheduled' });
    const pastLesson = makeSession({ id: 'l0', title: 'Ch 1', endsAt: '2026-12-20T12:00:00Z', status: 'completed' });
    const pastExam = makeSession({ id: 'ex', title: '1B түвшний төгсөлтийн шалгалт', endsAt: '2026-12-21T12:00:00Z', status: 'scheduled' });

    // False mid-class
    expect(isClassReadyForGrading({ status: 'in_progress', steps }, [pastLesson, futLesson], activeMid, now)).toBe(false);
    // False when 0 active enrollments
    expect(isClassReadyForGrading({ status: 'completed', steps }, [pastLesson], [], now)).toBe(false);
    // False when class is still open/full
    expect(isClassReadyForGrading({ status: 'open', steps }, [pastLesson], activeDone, now)).toBe(false);
    // True when class completed
    expect(isClassReadyForGrading({ status: 'completed', steps }, [futLesson], activeMid, now)).toBe(true);
    // True when all curriculum steps completed
    expect(isClassReadyForGrading({ status: 'in_progress', steps }, [futLesson], activeDone, now)).toBe(true);
    // True when exam-titled session ended
    expect(isClassReadyForGrading({ status: 'in_progress', steps }, [pastExam, futLesson], activeMid, now)).toBe(true);
    // True when last non-cancelled session ended
    expect(isClassReadyForGrading({ status: 'in_progress', steps }, [pastLesson], activeMid, now)).toBe(true);
    // False when all sessions are cancelled
    const cancelledPast = makeSession({ id: 'c0', title: 'Final exam', endsAt: '2026-12-20T12:00:00Z', status: 'cancelled' });
    expect(isClassReadyForGrading({ status: 'in_progress', steps }, [cancelledPast], activeMid, now)).toBe(false);
    // False on midterm/quiz titles even if ended
    const pastMidtermMn = makeSession({ id: 'm1', title: 'Дунд шалгалт', endsAt: '2026-12-20T12:00:00Z', status: 'completed' });
    const pastMidtermEn = makeSession({ id: 'm2', title: 'Midterm exam', endsAt: '2026-12-20T12:00:00Z', status: 'completed' });
    expect(isClassReadyForGrading({ status: 'in_progress', steps }, [pastMidtermMn, pastMidtermEn, futLesson], activeMid, now)).toBe(false);
    // True on final exam titles
    const pastFinalEn = makeSession({ id: 'fn', title: 'Final exam', endsAt: '2026-12-20T12:00:00Z', status: 'completed' });
    expect(isClassReadyForGrading({ status: 'in_progress', steps }, [pastFinalEn, futLesson], activeMid, now)).toBe(true);
  });

  it('splitSessionsForAttendance handles ULAT midnight, empty, all-cancelled, same-day tie-break, and unknown initialSessionId', () => {
    expect(splitSessionsForAttendance([], Date.now(), new Set())).toEqual({ current: null, past: [], future: [], draftExtras: [] });

    // 2026-12-21T16:30:00Z == 2026-12-22 00:30 ULAT (same ULAT day as 2026-12-22 18:30 ULAT)
    const nowUlatMidnight = Date.parse('2026-12-21T16:30:00Z');
    const todayMarked = makeSession({ id: 'tm', startsAt: '2026-12-22T02:00:00Z', endsAt: '2026-12-22T04:00:00Z', status: 'completed', attendanceCount: 4 });
    const todayUnmarked = makeSession({ id: 'tu', startsAt: '2026-12-22T10:30:00Z', endsAt: '2026-12-22T12:30:00Z', status: 'scheduled', attendanceCount: 0 });
    expect(splitSessionsForAttendance([todayMarked, todayUnmarked], nowUlatMidnight, new Set(), 'nonexistent').current?.id).toBe('tu');

    const onlyCancelled = makeSession({ id: 'cx', startsAt: '2026-12-20T10:00:00Z', endsAt: '2026-12-20T12:00:00Z', status: 'cancelled' });
    expect(splitSessionsForAttendance([onlyCancelled], nowUlatMidnight, new Set()).current).toBeNull();
  });

  it('computeLevelCapacity handles unlimited seats, overbooking, and ignores non-open classes', () => {
    const cap = computeLevelCapacity(
      [{ id: 'unl' }, { id: 'over' }],
      [
        { courseId: 'unl', status: 'open', seats: null, seatsTaken: 10 },
        { courseId: 'over', status: 'open', seats: 5, seatsTaken: 7 },
        { courseId: 'over', status: 'in_progress', seats: 20, seatsTaken: 1 },
      ],
      [
        { eligibleCourseId: 'unl', activeClassId: null },
        { eligibleCourseId: 'over', activeClassId: null },
      ],
    );
    expect(cap.get('unl')).toEqual({ waiting: 1, openSeats: 0, unlimitedSeats: true, openClasses: 1, shortage: false });
    expect(cap.get('over')).toEqual({ waiting: 1, openSeats: 0, unlimitedSeats: false, openClasses: 1, shortage: true });
  });

  it('computeCalendarSlotMaxTime expands to 24:00 at or after 22:00 ULAT and for overnight events', () => {
    expect(computeCalendarSlotMaxTime([{ startsAt: '2026-12-22T11:59:00Z', endsAt: '2026-12-22T13:59:00Z' }], 'Asia/Ulaanbaatar')).toBe('22:00:00');
    expect(computeCalendarSlotMaxTime([{ startsAt: '2026-12-22T12:00:00Z', endsAt: '2026-12-22T14:00:00Z' }], 'Asia/Ulaanbaatar')).toBe('24:00:00');
    expect(computeCalendarSlotMaxTime([{ startsAt: '2026-12-22T15:00:00Z', endsAt: '2026-12-22T16:30:00Z' }], 'Asia/Ulaanbaatar')).toBe('24:00:00');
  });

  it('isClassStartOverdue flags open/full classes on or after their start date', () => {
    expect(isClassStartOverdue({ status: 'open', startsOn: '2026-12-22' }, '2026-12-23')).toBe(true);
    expect(isClassStartOverdue({ status: 'full', startsOn: '2026-12-23' }, '2026-12-23')).toBe(true);
    expect(isClassStartOverdue({ status: 'open', startsOn: '2026-12-24' }, '2026-12-23')).toBe(false);
    expect(isClassStartOverdue({ status: 'open', startsOn: null }, '2026-12-23')).toBe(false);
    expect(isClassStartOverdue({ status: 'in_progress', startsOn: '2026-12-01' }, '2026-12-23')).toBe(false);
    expect(isClassStartOverdue({ status: 'completed', startsOn: '2026-12-01' }, '2026-12-23')).toBe(false);
    expect(isClassStartOverdue({ status: 'cancelled', startsOn: '2026-12-01' }, '2026-12-23')).toBe(false);
  });

  it('trainingDealStage classifies all 4 stages, early activation, blocked activation, 6B graduate, and returning students', () => {
    const base: TrainingStudentOption = {
      accountId: 's1',
      fullName: 'Test Student',
      phone: null,
      trainingStatus: 'active',
      graduated: false,
      eligibleCourseId: null,
      eligibleLevelCode: null,
      eligibilitySource: null,
      activeClassId: null,
      activeClassName: null,
      activeClassCourseId: null,
      activeClassLevelCode: null,
      enrollmentStatus: null,
      paidAt: null,
      paymentReportedAt: null,
      contractStatus: null,
      enrolledAt: null,
      stageSince: null,
      completedCycles: 0,
      academyBitrixDealId: null,
      attendanceRate: null,
      teacherName: null,
      completedSteps: 0,
      totalSteps: 0,
      openAssessmentId: null,
      openAssessmentStatus: null,
      isMyStudent: false,
      eligibleForCourse: false,
    };
    expect(trainingDealStage(base)).toBe('account');
    expect(trainingDealStage({ ...base, openAssessmentStatus: 'requested' })).toBe('account');
    expect(trainingDealStage({ ...base, eligibleCourseId: 'c1', eligibleLevelCode: '1A' })).toBe('placed');
    expect(trainingDealStage({ ...base, eligibleCourseId: 'c1', activeClassId: 'cl1', enrollmentStatus: 'pending', contractStatus: 'unsigned' })).toBe('contract');
    expect(trainingDealStage({ ...base, eligibleCourseId: 'c1', activeClassId: 'cl1', enrollmentStatus: 'pending', contractStatus: 'pending_guardian' })).toBe('contract');
    expect(trainingDealStage({ ...base, eligibleCourseId: 'c1', activeClassId: 'cl1', enrollmentStatus: 'pending', contractStatus: 'signed', paidAt: null })).toBe('payment');
    // Active + paid -> Phase 2 (null)
    expect(trainingDealStage({ ...base, eligibleCourseId: 'c1', activeClassId: 'cl1', enrollmentStatus: 'active', contractStatus: 'signed', paidAt: '2026-12-01T00:00:00Z' })).toBeNull();
    // Early-activated unsigned -> surfaces in contract
    expect(trainingDealStage({ ...base, eligibleCourseId: 'c1', activeClassId: 'cl1', enrollmentStatus: 'active', contractStatus: 'unsigned', paidAt: null })).toBe('contract');
    // Early-activated signed unpaid -> surfaces in payment
    expect(trainingDealStage({ ...base, eligibleCourseId: 'c1', activeClassId: 'cl1', enrollmentStatus: 'active', contractStatus: 'signed', paidAt: null })).toBe('payment');
    // Blocked pending activation (signed + paid + still pending) -> surfaces in payment with blocked flag
    const blocked = { ...base, eligibleCourseId: 'c1', activeClassId: 'cl1', enrollmentStatus: 'pending' as const, contractStatus: 'signed' as const, paidAt: '2026-12-01T00:00:00Z' };
    expect(trainingDealStage(blocked)).toBe('payment');
    expect(isBlockedPendingActivation(blocked)).toBe(true);
    // Passed course whose next course is inactive (graduated=false, no eligibleCourseId) stays in admissions ('account')
    expect(trainingDealStage({ ...base, eligibilitySource: 'exam_passed', graduated: false })).toBe('account');
    // Terminal 6B graduate (graduated=true) or completed trainingStatus -> null
    expect(trainingDealStage({ ...base, eligibilitySource: 'exam_passed', graduated: true })).toBeNull();
    expect(trainingDealStage({ ...base, eligibleCourseId: 'c6', trainingStatus: 'completed' })).toBeNull();
    // Returning student detection
    expect(isReturningTrainingStudent(base)).toBe(false);
    expect(isReturningTrainingStudent({ ...base, completedCycles: 1 })).toBe(true);
    expect(isReturningTrainingStudent({ ...base, eligibilitySource: 'repeat_required' })).toBe(true);
  });

  it('sortTrainingDealStudents puts paymentReportedAt rows first, then oldest stageSince', () => {
    const mk = (id: string, name: string, over: Partial<TrainingStudentOption>): TrainingStudentOption => ({
      accountId: id, fullName: name, phone: null, trainingStatus: 'active', graduated: false,
      eligibleCourseId: 'c1', eligibleLevelCode: '1A', eligibilitySource: 'assessment',
      activeClassId: 'cl1', activeClassName: 'C1', activeClassCourseId: 'c1', activeClassLevelCode: '1A',
      enrollmentStatus: 'pending', paidAt: null, paymentReportedAt: null, contractStatus: 'signed',
      enrolledAt: null, stageSince: '2026-12-20T00:00:00Z', completedCycles: 0, academyBitrixDealId: null,
      attendanceRate: null, teacherName: null, completedSteps: 0, totalSteps: 0,
      openAssessmentId: null, openAssessmentStatus: null, isMyStudent: false, eligibleForCourse: false,
      ...over,
    });
    const out = sortTrainingDealStudents([
      mk('a', 'New', { stageSince: '2026-12-22T00:00:00Z' }),
      mk('b', 'Old', { stageSince: '2026-12-10T00:00:00Z' }),
      mk('c', 'RepLate', { paymentReportedAt: '2026-12-22T10:00:00Z' }),
      mk('d', 'RepEarly', { paymentReportedAt: '2026-12-21T10:00:00Z' }),
    ], 'wait');
    expect(out.map((x) => x.accountId)).toEqual(['d', 'c', 'b', 'a']);
  });

  it('trainingStudentFlowSteps and billing action gating match the 4-step drawer lifecycle', () => {
    expect(enrollmentActions('pending', 'open', true, null, false)).toEqual([]);
    expect(enrollmentActions('pending', 'open', true, null, true)).toEqual(['markPaid', 'activate', 'reject']);
    expect(enrollmentActions('active', 'in_progress', true, null, false)).not.toContain('markPaid');

    const unplaced = trainingStudentFlowSteps({ eligibility: { eligibleCourseId: null, eligibleLevelCode: null, eligibleCourseTitle: null, source: null, updatedAt: null } }, null);
    expect(unplaced).toEqual({ allDone: false, steps: { placement: 'active', class: 'idle', contract: 'idle', payment: 'idle' } });

    const returning = trainingStudentFlowSteps({ eligibility: { eligibleCourseId: 'c2', eligibleLevelCode: '2A', eligibleCourseTitle: '2A', source: 'exam_passed', updatedAt: null } }, null);
    expect(returning).toEqual({ allDone: false, steps: { placement: 'done', class: 'active', contract: 'idle', payment: 'idle' } });

    const contractStep = trainingStudentFlowSteps(
      { eligibility: { eligibleCourseId: 'c2', eligibleLevelCode: '2A', eligibleCourseTitle: '2A', source: 'exam_passed', updatedAt: null } },
      { enrollmentStatus: 'pending', contractStatus: 'pending_guardian', paidAt: null },
    );
    expect(contractStep).toEqual({ allDone: false, steps: { placement: 'done', class: 'done', contract: 'active', payment: 'idle' } });

    const done = trainingStudentFlowSteps(
      { eligibility: { eligibleCourseId: 'c2', eligibleLevelCode: '2A', eligibleCourseTitle: '2A', source: 'exam_passed', updatedAt: null } },
      { enrollmentStatus: 'active', contractStatus: 'signed', paidAt: '2026-12-22T00:00:00Z' },
    );
    expect(done?.allDone).toBe(true);

    const inactiveNext = trainingStudentFlowSteps(
      {
        graduated: false,
        profile: { trainingStatus: 'active' },
        eligibility: { eligibleCourseId: null, eligibleLevelCode: null, eligibleCourseTitle: null, source: 'exam_passed', updatedAt: null },
      },
      null,
    );
    expect(inactiveNext).toEqual({ allDone: false, steps: { placement: 'active', class: 'idle', contract: 'idle', payment: 'idle' } });

    const terminalGrad = trainingStudentFlowSteps(
      {
        graduated: true,
        profile: { trainingStatus: 'active' },
        eligibility: { eligibleCourseId: null, eligibleLevelCode: null, eligibleCourseTitle: null, source: 'exam_passed', updatedAt: null },
      },
      null,
    );
    expect(terminalGrad).toBeNull();

    const completedStudent = trainingStudentFlowSteps(
      {
        profile: { trainingStatus: 'completed' },
        eligibility: { eligibleCourseId: 'c6', eligibleLevelCode: '6B', eligibleCourseTitle: '6B', source: 'assessment', updatedAt: null },
      },
      null,
    );
    expect(completedStudent).toBeNull();
  });
});

describe('crmOnlyStudents', () => {
  const row = (over: Partial<Row>): Row => ({
    key: `${over.entityTypeId ?? 2}:${over.id}`, entityTypeId: 2, id: 1, title: '', stageId: 'C3:NEW', categoryId: 3,
    assignedById: null, updatedTime: '', contactId: null, canEdit: true, ...over,
  });
  const rows = [
    row({ id: 1, contactId: 10, contact: { id: 10, name: 'Бат', phone: '', email: '' } }),
    row({ entityTypeId: 1038, id: 2, contactId: 10, contact: { id: 10, name: 'Бат', phone: '', email: '' } }),
    row({ id: 3, contactId: 11, accountId: 'in-list' }),
    row({ id: 4, contactId: 12, accountId: 'not-in-training', title: 'Анар — Сургалт' }),
    row({ entityTypeId: 1062, id: 5 }),
    row({ entityTypeId: 1080, id: 6, contactId: 13 }),
  ];
  it('gives each student missing from the training list once, by their level before their deal', () => {
    expect(crmOnlyStudents(rows, [{ accountId: 'in-list' }], true).map((r) => r.key)).toEqual(['2:4', '1038:2']);
  });
  it("leaves out accounts the person's own list doesn't have", () => {
    expect(crmOnlyStudents(rows, [], false).map((r) => r.key)).toEqual(['1038:2']);
  });
});

describe('placement test score bands', () => {
  it('validates contiguous bands covering 0..maxScore and catches gaps/overlaps/missing courses', () => {
    expect(validatePlacementBands([
      { minScore: 0, maxScore: 2, courseId: 'c1' },
      { minScore: 3, maxScore: 5, courseId: 'c2' },
    ], 5)).toEqual({ ok: true, expectedMax: 5 });

    expect(validatePlacementBands([], 5).reason).toBe('empty');
    expect(validatePlacementBands([{ minScore: 0, maxScore: 5, courseId: '' }], 5).reason).toBe('missing_course');
    expect(validatePlacementBands([{ minScore: 3, maxScore: 1, courseId: 'c1' }], 5).reason).toBe('invalid_range');
    expect(validatePlacementBands([{ minScore: 1, maxScore: 5, courseId: 'c1' }], 5).reason).toBe('must_start_zero');
    expect(validatePlacementBands([
      { minScore: 0, maxScore: 2, courseId: 'c1' },
      { minScore: 4, maxScore: 5, courseId: 'c2' },
    ], 5).reason).toBe('gap_or_overlap');
    expect(validatePlacementBands([
      { minScore: 0, maxScore: 3, courseId: 'c1' },
      { minScore: 3, maxScore: 5, courseId: 'c2' },
    ], 5).reason).toBe('gap_or_overlap');
    expect(validatePlacementBands([{ minScore: 0, maxScore: 4, courseId: 'c1' }], 5).reason).toBe('max_mismatch');
  });

  it('autoFillPlacementBands distributes 0..maxScore evenly without gaps', () => {
    const filled = autoFillPlacementBands([
      { minScore: 0, maxScore: 0, courseId: 'c1' },
      { minScore: 0, maxScore: 0, courseId: 'c2' },
      { minScore: 0, maxScore: 0, courseId: 'c3' },
      { minScore: 0, maxScore: 0, courseId: 'c4' },
    ], 8);
    expect(filled).toEqual([
      { minScore: 0, maxScore: 2, courseId: 'c1' },
      { minScore: 3, maxScore: 4, courseId: 'c2' },
      { minScore: 5, maxScore: 6, courseId: 'c3' },
      { minScore: 7, maxScore: 8, courseId: 'c4' },
    ]);
    expect(validatePlacementBands(filled, 8).ok).toBe(true);
  });

  it('keeps all bands when bands.length exceeds maxScore + 1 and flags inactive courses', () => {
    const many = [
      { minScore: 0, maxScore: 0, courseId: 'c1' },
      { minScore: 1, maxScore: 1, courseId: 'c2' },
      { minScore: 2, maxScore: 2, courseId: 'c3' },
      { minScore: 3, maxScore: 3, courseId: 'c4' },
    ];
    expect(autoFillPlacementBands(many, 2)).toEqual(many);
    expect(validatePlacementBands(many, 3, new Set(['c1', 'c2', 'c3'])).reason).toBe('inactive_course');
  });

  it('validatePlacementDraft returns 0-based question index for blank prompts, options, or correct count', () => {
    const qOk = {
      prompt: 'Q1',
      points: 1,
      options: [
        { text: 'A', isCorrect: true },
        { text: 'B', isCorrect: false },
      ],
    };
    expect(validatePlacementDraft({ title: '', questions: [qOk], bands: [{ minScore: 0, maxScore: 1, courseId: 'c1' }] })).toEqual({ code: 'missing_title' });
    expect(validatePlacementDraft({ title: 'T', questions: [], bands: [] })).toEqual({ code: 'no_questions' });
    expect(validatePlacementDraft({
      title: 'T',
      questions: [qOk, { prompt: '   ', points: 1, options: [{ text: 'A', isCorrect: true }, { text: 'B', isCorrect: false }] }],
      bands: [{ minScore: 0, maxScore: 2, courseId: 'c1' }],
    })).toEqual({ questionIndex: 1, code: 'question_empty' });
    expect(validatePlacementDraft({
      title: 'T',
      questions: [{ prompt: 'Q1', points: 1, options: [{ text: 'A', isCorrect: false }, { text: 'B', isCorrect: false }] }],
      bands: [{ minScore: 0, maxScore: 1, courseId: 'c1' }],
    })).toEqual({ questionIndex: 0, code: 'correct_count' });
    expect(validatePlacementDraft({
      title: 'T',
      questions: [qOk],
      bands: [{ minScore: 0, maxScore: 1, courseId: 'c1' }],
    }, new Set(['c1']))).toBeNull();
  });
});
