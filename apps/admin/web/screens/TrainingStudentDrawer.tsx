// Training Student Side Card Drawer:
//   - Scoped to Postgres training records (academyBitrixDealId comes from app.student_programs, never D2/D4).
//   - Two focused cards: Level & Assessment, and Registered Class (registration status, actions, transfer, attendance).
import { useEffect, useRef, useState, type MutableRefObject } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  ArrowLeft, ArrowRightLeft, Check, ChevronDown, ChevronLeft, ChevronRight, CircleCheck, Copy, ExternalLink, FileText, History, Mail, Phone, UserPlus, X,
} from 'lucide-react';
import { api, qs } from '../api';
import { useAppT } from '../appText';
import { useTrainingError, useTrainingT } from '../trainingText';
import { useT } from '../i18n';
import { shortDate, toLocalInput } from '../lib';
import { Avatar, Badge, Callout, Skeleton, useMode, useToast } from '../components/ui';
import { AppError } from '../components/AppPanel';
import { ConfirmButton, TrainingConfirmModal } from '../components/TrainingConfirm';
import { PlacementAttemptModal } from './TrainingPlacementAttemptModal';
import { CLASS_TONE } from './TrainingClasses';
import { ENROLL_TONE, TransferStudentPanel } from './TrainingClassRoster';
import { TrainingContractModal } from './TrainingContractModal';
import { QuickEnrollModal } from './TrainingDeals';
import { levelColor } from './trainingColors';
import {
  enrollmentActions, isBlockedPendingActivation, isClassAttendanceOpen, isClassReadyForGrading, localeFor, trainingStudentFlowSteps,
  type EnrollmentActionId, type TrainingFlowStepKey, type TrainingFlowStepState,
} from './trainingHelpers';
import type {
  AdminStudentEnrollment,
  AdminTrainingClass,
  AdminTrainingClassDetail,
  AdminTrainingStudentDetail,
  AttendanceMark,
  AttendanceRecord,
  ClassSessionItem,
  Page,
  TrainingAttendanceHistory,
  TrainingEnrollment,
  TrainingOverview,
} from '../../shared/appapi';

const LOW_RATE = 0.8;
const MARK_TONE: Record<string, 'success' | 'warning' | 'danger' | 'neutral'> = {
  present: 'success', late: 'warning', absent: 'danger', excused: 'neutral',
};
const MARKS: AttendanceMark[] = ['present', 'late', 'absent', 'excused'];

export function TrainingStudentDrawer({
  studentId,
  classId,
  canManage,
  canManageClass,
  canViewAll = canManage,
  readOnly,
  focus,
  onBackToClass,
  onOpenClass,
  onTransferredToClass,
  onOpenCrmDeal,
  onClose,
  closePanelRef,
}: {
  studentId: string;
  classId?: string | null;
  canManage: boolean;
  canManageClass: boolean;
  canViewAll?: boolean;
  readOnly: boolean;
  focus?: {
    index: number;
    total: number;
    label: string;
    onPrev?: () => void;
    onNext?: () => void;
    onExit: () => void;
  };
  onBackToClass?: () => void;
  onOpenClass: (classId: string) => void;
  onTransferredToClass: (targetClassId: string) => void;
  onOpenCrmDeal: (dealId: number) => void;
  onClose: () => void;
  closePanelRef: MutableRefObject<(() => boolean) | null>;
}) {
  const a = useAppT();
  const tr = useTrainingT();
  const { lang } = useT();
  const advanced = useMode().mode === 'advanced';
  const toast = useToast();
  const errText = useTrainingError();
  const qc = useQueryClient();
  const headingRef = useRef<HTMLHeadingElement>(null);
  const [confirmState, setConfirmState] = useState<{ message: string; danger?: boolean; run: () => void } | null>(null);

  const [showTransfer, setShowTransfer] = useState(false);
  const [showContract, setShowContract] = useState(false);
  const [showEnroll, setShowEnroll] = useState(false);
  const [showDoneFlow, setShowDoneFlow] = useState(false);
  const [openStep, setOpenStep] = useState<TrainingFlowStepKey | 'none' | null>(null);
  const [reviewAttemptId, setReviewAttemptId] = useState<string | null>(null);
  const [showScheduleLegacy, setShowScheduleLegacy] = useState(false);
  const [legacyScheduledAt, setLegacyScheduledAt] = useState('');
  const [legacyTestUrl, setLegacyTestUrl] = useState('');
  const [attFilter, setAttFilter] = useState<'' | AttendanceMark>('');
  const [extraAtt, setExtraAtt] = useState<{ items: AttendanceRecord[]; nextCursor: string | null }>({ items: [], nextCursor: null });
  const [loadingMore, setLoadingMore] = useState(false);
  const [openPast, setOpenPast] = useState(false);

  useEffect(() => {
    headingRef.current?.focus();
    setShowTransfer(false);
    setShowContract(false);
    setShowEnroll(false);
    setShowDoneFlow(false);
    setOpenStep(null);
    setReviewAttemptId(null);
    setShowScheduleLegacy(false);
    setLegacyScheduledAt('');
    setLegacyTestUrl('');
    setConfirmState(null);
    setExtraAtt({ items: [], nextCursor: null });
  }, [studentId, classId]);

  useEffect(() => {
    setExtraAtt({ items: [], nextCursor: null });
  }, [attFilter]);

  useEffect(() => {
    closePanelRef.current = () => {
      if (showTransfer) { setShowTransfer(false); return true; }
      return false;
    };
    return () => { closePanelRef.current = null; };
  }, [closePanelRef, showTransfer]);

  const detailQ = useQuery({
    queryKey: ['training', 'student', studentId],
    queryFn: () => api.get<AdminTrainingStudentDetail>(`/api/app/training/students/${studentId}`),
  });
  const coursesQ = useQuery({
    queryKey: ['training', 'courses'],
    queryFn: () => api.get<TrainingOverview>('/api/app/training/courses'),
  });
  const classesQ = useQuery({
    queryKey: ['training', 'classes'],
    queryFn: () => api.get<Page<AdminTrainingClass>>('/api/app/training/classes'),
  });

  const detail = detailQ.data;
  const enrollments = detail?.enrollments || [];
  // Only bind focused to an open enrollment unless an explicit historical classId was requested.
  const focused: AdminStudentEnrollment | null = classId
    ? (enrollments.find((e) => e.classId === classId) || null)
    : (enrollments.find((e) => e.enrollmentStatus === 'active' || e.enrollmentStatus === 'pending' || e.enrollmentStatus === 'paused') || null);
  const activeClassId = classId || focused?.classId || null;
  const isFocusedOpen = !!focused && (focused.enrollmentStatus === 'pending' || focused.enrollmentStatus === 'active' || focused.enrollmentStatus === 'paused');
  const focusedAttAllowed = !!focused && focused.enrollmentStatus !== 'pending' && isClassAttendanceOpen(focused.classStatus);
  const checkGradingReady = !!focused && focused.enrollmentStatus === 'active' && focused.classStatus === 'in_progress';
  const focusedClassDetailQ = useQuery({
    queryKey: ['training', 'class', focused?.classId],
    enabled: checkGradingReady,
    queryFn: () => api.get<AdminTrainingClassDetail>(`/api/app/training/classes/${focused!.classId}`),
  });
  const focusedSessionsQ = useQuery({
    queryKey: ['training', 'sessions', focused?.classId],
    enabled: checkGradingReady,
    queryFn: () => api.get<Page<ClassSessionItem>>(`/api/app/training/classes/${focused!.classId}/sessions`),
  });
  const focusedReadyForGrading = !!focused && (
    focused.classStatus === 'completed'
    || (checkGradingReady && !!focusedClassDetailQ.data && isClassReadyForGrading(
      focusedClassDetailQ.data,
      focusedSessionsQ.data?.items || [],
      [{ lastCompletedStepId: focused.lastCompletedStepId }],
    ))
  );
  const attClassId = focused ? focused.classId : undefined;
  const attQ = useQuery({
    queryKey: ['training', 'student-attendance', studentId, attClassId || 'all', attFilter || 'all'],
    enabled: focusedAttAllowed,
    queryFn: () => api.get<TrainingAttendanceHistory>(
      `/api/app/training/students/${studentId}/attendance?${qs({ classId: attClassId, status: attFilter || undefined, limit: 20 })}`,
    ),
  });

  const invalidateAll = (cid?: string) => {
    qc.invalidateQueries({ queryKey: ['training', 'student', studentId] });
    qc.invalidateQueries({ queryKey: ['training', 'student-attendance', studentId] });
    qc.invalidateQueries({ queryKey: ['training', 'classes'] });
    qc.invalidateQueries({ queryKey: ['training', 'students'] });
    qc.invalidateQueries({ queryKey: ['training', 'assessments'] });
    qc.invalidateQueries({ queryKey: ['training', 'courses'] });
    qc.invalidateQueries({ queryKey: ['training', 'contract', studentId] });
    if (cid) {
      qc.invalidateQueries({ queryKey: ['training', 'roster', cid] });
      qc.invalidateQueries({ queryKey: ['training', 'class', cid] });
    }
    qc.invalidateQueries({ queryKey: ['training', 'session-attendance'] });
  };

  const patchEnroll = useMutation({
    mutationFn: ({ targetClassId, body }: { targetClassId: string; body: Record<string, unknown> }) =>
      api.patch<TrainingEnrollment>(`/api/app/training/classes/${targetClassId}/enrollments/${studentId}`, body),
    onSuccess: (_, vars) => {
      invalidateAll(vars.targetClassId);
      toast(tr.enrollUpdated);
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  const setEligibility = useMutation({
    mutationFn: (courseId: string | null) =>
      api.patch(`/api/app/training/students/${studentId}/eligibility`, { courseId }),
    onSuccess: () => {
      invalidateAll(activeClassId || undefined);
      toast(tr.levelUpdated);
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  const patchLegacyAssessment = useMutation({
    mutationFn: ({ id, body }: { id: string; body: Record<string, unknown> }) =>
      api.patch(`/api/app/training/assessments/${id}`, body),
    onSuccess: () => {
      setShowScheduleLegacy(false);
      invalidateAll(activeClassId || undefined);
      toast(a.saved);
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  const copy = (val: string) => {
    navigator.clipboard?.writeText(val).then(() => toast(`${tr.copyDone}: ${val}`));
  };

  // Clear paged extras whenever page 1 refreshes so rows never duplicate.
  useEffect(() => {
    setExtraAtt({ items: [], nextCursor: null });
  }, [attQ.dataUpdatedAt]);

  const loadMoreAtt = async () => {
    const cursor = extraAtt.nextCursor !== null ? extraAtt.nextCursor : (attQ.data?.nextCursor || '');
    if (!cursor || loadingMore) return;
    setLoadingMore(true);
    try {
      const next = await api.get<TrainingAttendanceHistory>(
        `/api/app/training/students/${studentId}/attendance?${qs({ classId: attClassId, status: attFilter || undefined, limit: 20, cursor })}`,
      );
      setExtraAtt((cur) => ({
        items: [...cur.items, ...next.items],
        nextCursor: next.nextCursor || '',
      }));
    } catch (e) {
      toast(errText(e), 'error');
    } finally {
      setLoadingMore(false);
    }
  };

  const name = detail?.profile.fullName || '';
  const canAct = !readOnly && !!focused?.canOperate;
  const actions: EnrollmentActionId[] = focused
    ? enrollmentActions(focused.enrollmentStatus, focused.classStatus, canAct, focused.paidAt, canManageClass, focusedReadyForGrading)
    : [];
  const busy = patchEnroll.isPending || setEligibility.isPending || patchLegacyAssessment.isPending;

  const runAction = (id: EnrollmentActionId) => {
    if (!focused || !detail) return;
    const cid = focused.classId;
    switch (id) {
      case 'markPaid':
        patchEnroll.mutate({ targetClassId: cid, body: { markPaid: true } });
        return;
      case 'activate': {
        const unsigned = focused.contractStatus !== 'signed';
        const unpaid = !focused.paidAt;
        if (unsigned || unpaid) {
          setConfirmState({
            message: tr.activateUnsignedConfirm(name, unsigned, unpaid),
            run: () => patchEnroll.mutate({ targetClassId: cid, body: { status: 'active' } }),
          });
          return;
        }
        patchEnroll.mutate({ targetClassId: cid, body: { status: 'active' } });
        return;
      }
      case 'reject':
        setConfirmState({
          message: tr.rejectConfirm(name),
          danger: true,
          run: () => patchEnroll.mutate({ targetClassId: cid, body: { status: 'rejected' } }),
        });
        return;
      case 'passExam':
        patchEnroll.mutate({ targetClassId: cid, body: { examResult: 'passed' } });
        return;
      case 'failExam':
        patchEnroll.mutate({ targetClassId: cid, body: { examResult: 'failed' } });
        return;
      case 'transfer':
        setShowTransfer((v) => !v);
        return;
      case 'pause':
        patchEnroll.mutate({ targetClassId: cid, body: { status: 'paused' } });
        return;
      case 'resume':
        patchEnroll.mutate({ targetClassId: cid, body: { status: 'active' } });
        return;
      case 'withdraw':
        setConfirmState({
          message: tr.withdrawConfirm(name),
          danger: true,
          run: () => patchEnroll.mutate({ targetClassId: cid, body: { status: 'withdrawn' } }),
        });
        return;
    }
  };

  const actionMeta: Record<EnrollmentActionId, { label: string; cls: string }> = {
    markPaid: { label: tr.markPaid, cls: 'btn btn-sm' },
    activate: { label: tr.activate, cls: 'btn btn-primary btn-sm' },
    reject: { label: tr.reject, cls: 'btn btn-ghost btn-sm' },
    passExam: { label: tr.passExam, cls: 'btn btn-primary btn-sm' },
    failExam: { label: tr.failExam, cls: 'btn btn-sm' },
    transfer: { label: tr.transfer, cls: 'btn btn-ghost btn-sm' },
    pause: { label: tr.pause, cls: 'btn btn-ghost btn-sm' },
    resume: { label: tr.resume, cls: 'btn btn-primary btn-sm' },
    withdraw: { label: tr.withdraw, cls: 'btn btn-danger-soft btn-sm' },
  };

  const activeCourses = (coursesQ.data?.items || []).filter((c) => c.active);
  const completedCourseIds = new Set((detail?.progress || []).filter((p) => p.status === 'completed').map((p) => p.courseId));
  const latestAssess = detail?.latestAssessment ?? null;
  const canPickLevel = canManageClass || (!readOnly && !detail?.eligibility.eligibleCourseId);
  const canClearLevel = canManageClass && !!detail?.eligibility.eligibleCourseId;
  const showLevelMismatch = !!(
    focused
    && (focused.enrollmentStatus === 'pending' || focused.enrollmentStatus === 'active' || focused.enrollmentStatus === 'paused')
    && detail?.eligibility.eligibleCourseId
    && detail.eligibility.eligibleCourseId !== focused.courseId
  );
  const otherEnrollments = enrollments.filter((e) => e.classId !== focused?.classId);
  const attSummary = attQ.data?.summary;
  const attRate = attSummary && attSummary.total > 0
    ? (attSummary.present + attSummary.late) / attSummary.total
    : null;
  const attItems = [...(attQ.data?.items || []), ...extraAtt.items];
  const nextAttCursor = extraAtt.nextCursor !== null ? extraAtt.nextCursor : (attQ.data?.nextCursor || '');
  const loc = localeFor(lang);
  const backLabel = focused?.className || tr.tabs.classes;

  const renderAttendanceBlock = () => {
    if (!focusedAttAllowed) return null;
    if (!attQ.isLoading && !attQ.error && !attFilter && (attSummary?.total ?? 0) === 0) {
      return (
        <div className="tr-card-sep">
          <b className="small">{tr.attendanceHistory}</b>
          <p className="muted small" style={{ margin: 0 }}>{tr.noAttendanceHistory}</p>
        </div>
      );
    }
    return (
      <div className="tr-card-sep">
        <div className="tr-att-head">
          <span style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
            <b className="small">{tr.attendanceHistory}</b>
            {attRate != null && (
              <Badge tone={attRate < LOW_RATE ? 'danger' : 'success'} title={attRate < LOW_RATE ? tr.lowAttendanceHint : undefined}>
                {Math.round(attRate * 100)}%
              </Badge>
            )}
          </span>
          {attSummary && (
            <div className="tr-att-inline-stats tnum">
              {MARKS.map((m) => (
                <span key={m}>{a.marks[m]}: <b>{attSummary[m]}</b></span>
              ))}
            </div>
          )}
        </div>
        <div className="tr-chips">
          <button type="button" className={`chip ${attFilter === '' ? 'chip-on' : ''}`} aria-pressed={attFilter === ''} onClick={() => setAttFilter('')}>{tr.all}</button>
          {MARKS.map((m) => (
            <button key={m} type="button" className={`chip ${attFilter === m ? 'chip-on' : ''}`} aria-pressed={attFilter === m} onClick={() => setAttFilter(m)}>
              {a.marks[m]}
            </button>
          ))}
        </div>
        {attQ.isLoading ? <Skeleton lines={2} /> : attQ.error ? <AppError error={attQ.error} onRetry={() => attQ.refetch()} /> : attItems.length === 0 ? (
          <p className="muted small" style={{ margin: 0 }}>{tr.noAttendanceHistory}</p>
        ) : (
          <ul className="att-list">
            {attItems.map((rec) => (
              <li key={rec.id} className="att-row" style={{ gridTemplateColumns: 'minmax(0, 1fr) auto' }}>
                <span className="att-who" style={{ gap: 2 }}>
                  <b>{rec.sessionTitle}</b>
                  <small className="muted">
                    {[
                      new Date(rec.startsAt).toLocaleDateString(loc, { month: 'short', day: 'numeric', weekday: 'short' }),
                      !focused ? rec.className : '',
                      rec.note,
                    ].filter(Boolean).join(' · ')}
                  </small>
                </span>
                <Badge tone={MARK_TONE[rec.status] || 'neutral'}>{a.marks[rec.status] || rec.status}</Badge>
              </li>
            ))}
          </ul>
        )}
        {nextAttCursor && (
          <button type="button" className="btn btn-sm" disabled={loadingMore} onClick={() => { void loadMoreAtt(); }}>
            {tr.loadMore}
          </button>
        )}
      </div>
    );
  };

  const flowState = detail ? trainingStudentFlowSteps(detail, focused) : null;
  const d = tr.ws.deals;
  const isBlocked = focused ? isBlockedPendingActivation({
    enrollmentStatus: focused.enrollmentStatus,
    contractStatus: focused.contractStatus,
    paidAt: focused.paidAt,
  }) : false;
  const eligibleOpenClasses = detail?.eligibility.eligibleCourseId
    ? (classesQ.data?.items || []).filter((c) => c.courseId === detail.eligibility.eligibleCourseId && (c.status === 'open' || c.status === 'in_progress'))
    : [];

  const isStepOpen = (key: TrainingFlowStepKey, state: TrainingFlowStepState) =>
    openStep === key || (openStep === null && state === 'active');
  const toggleStep = (key: TrainingFlowStepKey, state: TrainingFlowStepState) => {
    setOpenStep((cur) => (cur === key || (cur === null && state === 'active') ? 'none' : key));
  };

  const renderLevelBody = () => detail && (
    <div className="stack">
      {activeCourses.length > 0 && (
        <div className="tr-level-strip" role="group" aria-label={tr.levelSectionTitle}>
          {activeCourses.map((c) => {
            const isCurrent = detail.eligibility.eligibleCourseId === c.id;
            const isDone = completedCourseIds.has(c.id);
            const label = c.levelCode || c.title;
            if (canPickLevel) {
              const color = levelColor(c.levelCode, c.sortOrder);
              return (
                <button
                  key={c.id}
                  type="button"
                  disabled={busy || isCurrent}
                  aria-pressed={isCurrent}
                  title={c.title}
                  style={{ '--lc': color } as React.CSSProperties}
                  className={`chip tr-color-chip ${isCurrent ? 'chip-on' : ''}`}
                  onClick={() => {
                    const fullLabel = c.levelCode ? `${c.levelCode} · ${c.title}` : c.title;
                    const msg = detail.eligibility.eligibleCourseId
                      ? tr.moveLevelConfirm(name, fullLabel)
                      : tr.setLevelConfirm(name, fullLabel);
                    setConfirmState({ message: msg, run: () => setEligibility.mutate(c.id) });
                  }}>
                  {isDone && <Check size={12} />} {label}
                </button>
              );
            }
            return (
              <span key={c.id} className={`chip ${isCurrent ? 'chip-on' : ''}`} style={{ cursor: 'default' }} title={c.title}>
                {isDone && <Check size={12} />} {label}
              </span>
            );
          })}
          {canClearLevel && (() => {
            const hasOpenEnrollment = enrollments.some((e) => e.enrollmentStatus === 'pending' || e.enrollmentStatus === 'active' || e.enrollmentStatus === 'paused');
            const isTestPlaced = !hasOpenEnrollment && (latestAssess?.method === 'auto_test' || latestAssess?.method === 'self_beginner');
            const label = isTestPlaced ? tr.placementTest.retakeBtn : tr.clearLevel;
            const msg = isTestPlaced ? tr.placementTest.retakeConfirm(name) : tr.clearLevelConfirm(name);
            return (
              <button
                type="button"
                className="btn btn-ghost btn-sm"
                disabled={busy}
                onClick={() => setConfirmState({ message: msg, danger: true, run: () => setEligibility.mutate(null) })}>
                <X size={13} /> {label}
              </button>
            );
          })()}
        </div>
      )}
      {canManageClass ? (
        <small className="muted">{tr.adminLevelHint}</small>
      ) : (!readOnly && !detail.eligibility.eligibleCourseId) ? (
        <small className="muted">{tr.teacherPlaceHint}</small>
      ) : null}
      {showLevelMismatch && focused && (
        <Callout tone="info">{tr.levelMismatchHint(focused.levelCode || focused.courseTitle)}</Callout>
      )}
      {!detail.eligibility.eligibleCourseId && detail.hasExpiredPlacementAttempt && (
        <Callout tone="warning">
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
            <span>{tr.placementTest.expiredAttemptCallout}</span>
            {canManageClass && !readOnly && (
              <button
                type="button"
                className="btn btn-sm"
                disabled={busy}
                onClick={() => setConfirmState({
                  message: tr.placementTest.retakeConfirm(name),
                  run: () => setEligibility.mutate(null),
                })}
              >
                {tr.placementTest.retakeBtn}
              </button>
            )}
          </div>
        </Callout>
      )}
      {latestAssess && (() => {
        const isEarlier = !detail.eligibility.eligibleCourseId && latestAssess.status === 'completed';
        const isLegacyOpen = (!latestAssess.method || latestAssess.method === 'manual')
          && (latestAssess.status === 'requested' || latestAssess.status === 'scheduled');
        return (
          <div className="tr-assess-inline" style={isEarlier ? { opacity: 0.72 } : undefined}>
            <div className="tr-progress-head">
              <span className="tr-badge-row" style={{ marginTop: 0 }}>
                <b className="small">{tr.latestAssessmentTitle}</b>
                {isEarlier && <Badge tone="neutral">{tr.placementTest.earlierAttempt}</Badge>}
                {isLegacyOpen && <Badge tone="warning">{tr.placementTest.legacyRequestBadge}</Badge>}
                <Badge tone={isEarlier ? 'neutral' : 'info'}>
                  {tr.placementTest.methodLabels[latestAssess.method || 'manual'] || tr.placementTest.methodLabels.manual}
                </Badge>
                {latestAssess.score != null && latestAssess.maxScore != null && (
                  <Badge tone={isEarlier ? 'neutral' : 'success'}>{latestAssess.score} / {latestAssess.maxScore}</Badge>
                )}
                {latestAssess.placedLevelCode && (
                  <Badge tone={isEarlier ? 'neutral' : 'success'}>{latestAssess.placedLevelCode}</Badge>
                )}
              </span>
              <span className="row-actions">
                {latestAssess.attemptId && (
                  <button type="button" className="btn btn-sm" onClick={() => setReviewAttemptId(latestAssess.attemptId!)}>
                    <FileText size={13} /> {tr.placementTest.reviewAnswersBtn}
                  </button>
                )}
                {isLegacyOpen && canManageClass && !readOnly && (
                  <>
                    <button
                      type="button"
                      className="btn btn-sm"
                      disabled={busy}
                      onClick={() => {
                        setShowScheduleLegacy((v) => !v);
                        setLegacyScheduledAt(toLocalInput(latestAssess.scheduledAt));
                        setLegacyTestUrl(latestAssess.testUrl || '');
                      }}
                    >
                      {tr.placementTest.legacyScheduleBtn}
                    </button>
                    <button
                      type="button"
                      className="btn btn-ghost btn-sm"
                      disabled={busy}
                      onClick={() => setConfirmState({
                        message: tr.placementTest.legacyCancelConfirm(name),
                        danger: true,
                        run: () => patchLegacyAssessment.mutate({ id: latestAssess.id, body: { status: 'cancelled' } }),
                      })}
                    >
                      {tr.placementTest.legacyCancelBtn}
                    </button>
                  </>
                )}
              </span>
            </div>
            {isLegacyOpen && showScheduleLegacy && canManageClass && !readOnly && (
              <div className="stack-sm" style={{ marginTop: 8, paddingTop: 8, borderTop: '1px solid var(--border)' }}>
                <div className="tr-grid-2">
                  <label className="form-row">
                    <span className="form-label">{tr.placementTest.legacyScheduledAtLabel}</span>
                    <input
                      className="input"
                      type="datetime-local"
                      value={legacyScheduledAt}
                      onChange={(e) => setLegacyScheduledAt(e.target.value)}
                    />
                  </label>
                  <label className="form-row">
                    <span className="form-label">{tr.placementTest.legacyTestUrlLabel}</span>
                    <input
                      className="input"
                      type="url"
                      value={legacyTestUrl}
                      placeholder="https://..."
                      onChange={(e) => setLegacyTestUrl(e.target.value)}
                    />
                  </label>
                </div>
                <div>
                  <button
                    type="button"
                    className="btn btn-primary btn-sm"
                    disabled={busy || !legacyScheduledAt}
                    onClick={() => {
                      const iso = new Date(legacyScheduledAt).toISOString();
                      patchLegacyAssessment.mutate({
                        id: latestAssess.id,
                        body: { status: 'scheduled', scheduledAt: iso, testUrl: legacyTestUrl.trim() },
                      });
                    }}
                  >
                    {tr.placementTest.legacySaveSchedule}
                  </button>
                </div>
              </div>
            )}
            <small className="muted">
              {[
                latestAssess.scheduledAt ? new Date(latestAssess.scheduledAt).toLocaleString(loc, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' }) : shortDate(latestAssess.evaluatedAt || latestAssess.createdAt, lang),
                latestAssess.testUrl,
                latestAssess.note,
              ].filter(Boolean).join(' · ')}
            </small>
          </div>
        );
      })()}
    </div>
  );

  const renderStepCards = () => {
    if (!detail || !flowState) return null;
    const { steps } = flowState;
    const sCard = (key: TrainingFlowStepKey, n: number, status: string | null, children: React.ReactNode) => {
      const state = steps[key];
      const open = isStepOpen(key, state);
      return (
        <section className={`scard scard-${state} ${open ? 'scard-open' : ''}`}>
          <button type="button" className="scard-head" aria-expanded={open} onClick={() => toggleStep(key, state)}>
            <span className="scard-n" aria-hidden>{state === 'done' ? <Check size={14} strokeWidth={3} /> : n}</span>
            <span className="scard-title">{d.stepTitles[key]}</span>
            <span className="scard-status">{status}</span>
            <span className="scard-fold">{open ? <ChevronDown size={16} /> : <ChevronRight size={16} />}</span>
          </button>
          {open && <div className="scard-body">{children}</div>}
        </section>
      );
    };

    const placementSummary = detail.eligibility.eligibleLevelCode
      ? `${detail.eligibility.eligibleLevelCode}${detail.eligibility.source ? ` · ${tr.eligibilitySources[detail.eligibility.source] || detail.eligibility.source}` : ''}`
      : tr.unplacedLabel;
    const classSummary = focused && isFocusedOpen ? focused.className : null;
    const contractSummary = focused && isFocusedOpen
      ? (focused.contractStatus === 'signed'
        ? `${tr.contractSigned}${focused.contractSignedAt ? ` · ${shortDate(focused.contractSignedAt, lang)}` : ''}`
        : focused.contractStatus === 'pending_guardian' ? tr.contractPendingGuardian : tr.contractUnsigned)
      : null;
    const paymentSummary = focused && isFocusedOpen
      ? (focused.paidAt ? `${tr.paid} · ${shortDate(focused.paidAt, lang)}` : focused.paymentReportedAt ? d.reportedChip : tr.unpaid)
      : null;

    return (
      <div className="sflow-cards">
        {sCard('placement', 1, placementSummary, renderLevelBody())}
        {sCard('class', 2, classSummary, (
          <div className="stack">
            {focused && isFocusedOpen ? (
              <p className="muted small" style={{ margin: 0 }}>{focused.className}{focused.startsOn ? ` · ${shortDate(focused.startsOn, lang)}` : ''}</p>
            ) : canManageClass && detail.eligibility.eligibleCourseId ? (
              <>
                <p className="muted small" style={{ margin: 0 }}>{d.enrollPendingHint}</p>
                {eligibleOpenClasses.length === 0 ? (
                  <p className="muted small" style={{ margin: 0 }}>{d.noOpenClassesForLevel}</p>
                ) : (
                  <div className="row-actions" style={{ flexWrap: 'wrap' }}>
                    <button type="button" className="btn btn-primary btn-sm" onClick={() => setShowEnroll(true)}>
                      <UserPlus size={14} /> {d.enrollBtn} ({eligibleOpenClasses.length})
                    </button>
                  </div>
                )}
              </>
            ) : (
              <p className="muted small" style={{ margin: 0 }}>{tr.noActiveEnrollment}</p>
            )}
          </div>
        ))}
        {sCard('contract', 3, contractSummary, (
          <div className="stack">
            {focused && isFocusedOpen ? (
              <>
                <p className="muted small" style={{ margin: 0 }}>
                  {focused.contractStatus === 'signed' ? tr.contractSigned
                    : focused.contractStatus === 'pending_guardian' ? d.waitingContractGuardian
                      : d.waitingContractStudent}
                </p>
                {focused.contractStatus !== 'unsigned' && (
                  <div>
                    <button type="button" className="btn btn-sm" onClick={() => setShowContract(true)}>
                      <FileText size={14} /> {d.viewContract}
                    </button>
                  </div>
                )}
              </>
            ) : (
              <p className="muted small" style={{ margin: 0 }}>{tr.noActiveEnrollment}</p>
            )}
          </div>
        ))}
        {sCard('payment', 4, paymentSummary, (
          <div className="stack">
            {focused && isFocusedOpen ? (
              <>
                {isBlocked && (
                  <>
                    <Callout tone="warning">{d.blockedHint}</Callout>
                    {canManageClass && !readOnly && (
                      <div>
                        <button type="button" className="btn btn-primary btn-sm" disabled={busy} onClick={() => runAction('activate')}>
                          <Check size={14} /> {tr.activate}
                        </button>
                      </div>
                    )}
                  </>
                )}
                {focused.paymentReportedAt && !focused.paidAt && (
                  <Callout tone="warning">
                    {d.reportedBanner} ({new Date(focused.paymentReportedAt).toLocaleString(loc, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })})
                  </Callout>
                )}
                {!focused.paidAt && !isBlocked && !focused.paymentReportedAt && (
                  <p className="muted small" style={{ margin: 0 }}>{d.waitingPaymentHint}</p>
                )}
                {canManageClass && !readOnly && !focused.paidAt && !isBlocked && (
                  <div>
                    <button
                      type="button"
                      className="btn btn-primary btn-sm"
                      disabled={busy}
                      onClick={() => setConfirmState({
                        message: d.confirmMarkPaid(name),
                        run: () => patchEnroll.mutate({ targetClassId: focused.classId, body: { markPaid: true } }),
                      })}
                    >
                      <Check size={14} /> {tr.markPaid}
                    </button>
                  </div>
                )}
              </>
            ) : (
              <p className="muted small" style={{ margin: 0 }}>{tr.noActiveEnrollment}</p>
            )}
          </div>
        ))}
      </div>
    );
  };

  return (
    <div className="record record-drawer tr-drawer">
      {focus && (
        <div className="tr-focus-bar">
          <span className="small">
            <b>{focus.label}</b> · <span className="tnum">{tr.ws.focusOf(focus.index + 1, focus.total)}</span>
          </span>
          <span className="row-actions">
            <button type="button" className="btn btn-sm" disabled={!focus.onPrev} onClick={focus.onPrev} aria-label={tr.ws.focusPrev}>
              <ChevronLeft size={14} /> {tr.ws.focusPrev}
            </button>
            <button type="button" className="btn btn-sm" disabled={!focus.onNext} onClick={focus.onNext} aria-label={tr.ws.focusNext}>
              {tr.ws.focusNext} <ChevronRight size={14} />
            </button>
            <button type="button" className="icon-btn" onClick={focus.onExit} aria-label={a.cancel}>
              <X size={15} />
            </button>
          </span>
        </div>
      )}
      {classId && onBackToClass && !focus && (
        <div className="tr-back-bar">
          <button type="button" className="btn btn-ghost btn-sm" onClick={onBackToClass}>
            <ArrowLeft size={14} /> {tr.backToClass(backLabel)}
          </button>
        </div>
      )}

      <header className="record-head record-head-compact">
        <Avatar name={name || '?'} size={44} />
        <div className="record-title">
          <div className="eyebrow eyebrow-row">
            <span>{tr.nav}</span>
            {detail?.eligibility.eligibleLevelCode && (
              <Badge tone="brand">{detail.eligibility.eligibleLevelCode}</Badge>
            )}
            {detail && (
              <Badge tone={detail.profile.trainingStatus === 'active' ? 'success' : detail.profile.trainingStatus === 'withdrawn' ? 'danger' : 'neutral'}>
                {tr.studentTrainingStatus[detail.profile.trainingStatus] || detail.profile.trainingStatus}
              </Badge>
            )}
          </div>
          <h1 ref={headingRef} tabIndex={-1}>{name || '…'}</h1>
          {detail && (
            <div className="contact-actions">
              {detail.phone && (
                <button type="button" className="contact-pill" onClick={() => copy(detail.phone!)} title={tr.copyDone}>
                  <Phone size={13} /> {detail.phone} <Copy size={12} className="muted" />
                </button>
              )}
              {detail.email && (
                <button type="button" className="contact-pill" onClick={() => copy(detail.email!)} title={tr.copyDone}>
                  <Mail size={13} /> {detail.email} <Copy size={12} className="muted" />
                </button>
              )}
              {canViewAll && detail.academyBitrixDealId != null && (
                <button type="button" className="btn btn-sm" onClick={() => onOpenCrmDeal(detail.academyBitrixDealId!)}>
                  <ExternalLink size={13} /> {tr.openCrmCard}
                </button>
              )}
              {canViewAll && detail.academyBitrixDealId == null && advanced && (
                <span className="xtag">{tr.studentNotLinked}</span>
              )}
            </div>
          )}
        </div>
        <div className="record-head-actions">
          <button type="button" className="icon-btn" onClick={onClose} aria-label={a.cancel}>
            <X size={20} />
          </button>
        </div>
      </header>

      <div className="record-body">
        {detailQ.isLoading ? (
          <Skeleton lines={5} />
        ) : detailQ.error ? (
          <AppError error={detailQ.error} onRetry={() => detailQ.refetch()} />
        ) : detail ? (
          <>
            {/* Managers / Accountants / Viewers: 4-step .scard admissions flow (or Level card for graduates). Teachers: Level card when unplaced or when a placement assessment exists. */}
            {canViewAll ? (
              flowState ? (
                flowState.allDone ? (
                  <section className="sflow-done">
                    <button type="button" className="sflow-done-head" aria-expanded={showDoneFlow} onClick={() => setShowDoneFlow((v) => !v)}>
                      <CircleCheck size={18} className="text-success" />
                      <span><b>{d.allDoneTitle}</b><span className="muted small"> · {d.allDoneHint}</span></span>
                      {showDoneFlow ? <ChevronDown size={18} /> : <ChevronRight size={18} />}
                    </button>
                    {showDoneFlow && renderStepCards()}
                  </section>
                ) : (
                  <section className="actzone">
                    {renderStepCards()}
                  </section>
                )
              ) : (
                <section className="card">
                  <header className="card-head"><h2>{tr.levelSectionTitle}</h2></header>
                  {renderLevelBody()}
                </section>
              )
            ) : !detail.eligibility.eligibleCourseId || Boolean(latestAssess) ? (
              <section className="card">
                <header className="card-head"><h2>{tr.levelSectionTitle}</h2></header>
                {renderLevelBody()}
              </section>
            ) : null}

            {/* Card 2: Unified Registered Class Card (shown only when an enrollment is focused) */}
            {focused && (
            <section className="card">
              <header className="card-head">
                <span style={{ display: 'inline-flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                  <h2>{focused.className}</h2>
                  <Badge tone={CLASS_TONE[focused.classStatus] || 'neutral'}>{a.classStatus[focused.classStatus] || focused.classStatus}</Badge>
                  <Badge tone={ENROLL_TONE[focused.enrollmentStatus] || 'neutral'}>{a.enrollStatus[focused.enrollmentStatus] || focused.enrollmentStatus}</Badge>
                </span>
                {!classId && (
                  <button type="button" className="btn btn-ghost btn-sm" onClick={() => onOpenClass(focused.classId)}>
                    {tr.openClassCard}
                  </button>
                )}
              </header>
              <div className="stack">
                <div className="muted small">
                  {[focused.levelCode || focused.courseTitle, focused.teacherName, focused.enrolledAt && shortDate(focused.enrolledAt, lang)].filter(Boolean).join(' · ')}
                </div>
                {(focused.examResult || (canViewAll && focused.enrollmentStatus !== 'pending' && !focused.paidAt)) && (
                  <div className="tr-badge-row" style={{ marginTop: 0 }}>
                    {canViewAll && focused.enrollmentStatus !== 'pending' && !focused.paidAt && (
                      <Badge tone="warning">
                        {focused.paymentReportedAt
                          ? `${tr.paymentReported} · ${shortDate(focused.paymentReportedAt, lang)}`
                          : tr.unpaid}
                      </Badge>
                    )}
                    {focused.examResult && (
                      <Badge tone={focused.examResult === 'passed' ? 'success' : 'danger'}>
                        {focused.examResult === 'passed' ? tr.examPassed : tr.examFailed}
                      </Badge>
                    )}
                  </div>
                )}
                {focused.note && <p className="muted small" style={{ margin: 0 }}>{focused.note}</p>}

                {(() => {
                  // For managers, avoid duplicating markPaid (Step 4) or activate when Step 4 already shows it for blocked students.
                  const visibleActions = canViewAll
                    ? actions.filter((actId) => {
                      if (actId === 'markPaid') return false;
                      if (actId === 'activate' && isBlocked) return false;
                      return true;
                    })
                    : actions;
                  if (visibleActions.length === 0) return null;
                  return (
                    <div className="tr-lifecycle-btns">
                      {visibleActions.map((actId) => {
                        if (actId === 'passExam' || actId === 'failExam') {
                          return (
                            <ConfirmButton
                              key={actId}
                              tone={actId === 'passExam' ? 'primary' : 'default'}
                              label={actionMeta[actId].label}
                              busy={busy}
                              onConfirm={() => runAction(actId)}
                            />
                          );
                        }
                        return (
                          <button
                            key={actId}
                            type="button"
                            className={actionMeta[actId].cls}
                            disabled={busy}
                            onClick={() => runAction(actId)}>
                            {actId === 'transfer' && <ArrowRightLeft size={13} />}
                            {actId === 'activate' && <Check size={13} />}
                            {actId === 'reject' && <X size={13} />}
                            {actionMeta[actId].label}
                          </button>
                        );
                      })}
                    </div>
                  );
                })()}

                {showTransfer && (
                  <TransferStudentPanel
                    sourceClassId={focused.classId}
                    courseId={focused.courseId}
                    studentId={studentId}
                    studentName={name}
                    onClose={() => setShowTransfer(false)}
                    onTransferred={(targetClassId) => {
                      invalidateAll(focused.classId);
                      invalidateAll(targetClassId);
                      setShowTransfer(false);
                      onTransferredToClass(targetClassId);
                    }}
                  />
                )}

                {!readOnly && !focused.canOperate && <Callout tone="info">{tr.notYourClass}</Callout>}

                {renderAttendanceBlock()}
              </div>
            </section>
            )}

            {/* Reference folds */}
            {otherEnrollments.length > 0 && (
              <section className="refzone">
                <section className={`ref-fold ref-neutral ${openPast ? 'ref-open' : ''}`}>
                  <button type="button" className="ref-fold-head" aria-expanded={openPast} onClick={() => setOpenPast((v) => !v)}>
                    <ChevronRight size={16} className="ref-chev" />
                    <span className="ref-ico" aria-hidden><History size={16} /></span>
                    <span className="ref-title">{tr.pastEnrollments}</span>
                    <span className="ref-sum">{otherEnrollments.length}</span>
                  </button>
                  {openPast && (
                    <div className="ref-body">
                      <ul className="att-list">
                        {otherEnrollments.map((en) => (
                          <li key={en.classId}>
                            <button type="button" className="tr-student-row" onClick={() => onOpenClass(en.classId)}>
                              <span className="xcourse-level tr-head-level">{en.levelCode || '–'}</span>
                              <span className="att-who">
                                <b>{en.className}</b>
                                <small className="muted">{[shortDate(en.enrolledAt, lang), en.note].filter(Boolean).join(' · ')}</small>
                              </span>
                              <span className="tr-row-right">
                                <Badge tone={ENROLL_TONE[en.enrollmentStatus] || 'neutral'}>{a.enrollStatus[en.enrollmentStatus] || en.enrollmentStatus}</Badge>
                                <ChevronRight size={15} className="muted" aria-hidden />
                              </span>
                            </button>
                          </li>
                        ))}
                      </ul>
                    </div>
                  )}
                </section>
              </section>
            )}
          </>
        ) : null}
      </div>

      {showContract && focused && (
        <TrainingContractModal
          studentId={studentId}
          studentName={name}
          classId={focused.classId}
          canVoid={canManageClass}
          onClose={() => setShowContract(false)}
        />
      )}
      {showEnroll && detail?.eligibility.eligibleCourseId && (
        <QuickEnrollModal
          student={{ accountId: studentId, fullName: name, eligibleLevelCode: detail.eligibility.eligibleLevelCode }}
          classes={eligibleOpenClasses}
          onClose={() => setShowEnroll(false)}
          onEnrolled={(cid) => {
            invalidateAll(cid);
            setShowEnroll(false);
            toast(tr.enrolledOk);
          }}
        />
      )}
      {reviewAttemptId && (
        <PlacementAttemptModal attemptId={reviewAttemptId} onClose={() => setReviewAttemptId(null)} />
      )}
      <TrainingConfirmModal
        open={!!confirmState}
        message={confirmState?.message || ''}
        danger={confirmState?.danger}
        busy={busy}
        onClose={() => setConfirmState(null)}
        onConfirm={() => {
          const fn = confirmState?.run;
          setConfirmState(null);
          fn?.();
        }}
      />
    </div>
  );
}
