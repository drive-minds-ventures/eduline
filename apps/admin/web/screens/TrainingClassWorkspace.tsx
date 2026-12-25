// Class Side Card Drawer (follows RecordView's sticky .record-head + .actzone + .ref-fold pattern).
//   - Managers / admins land on Roster with explicit lifecycle controls in .actzone.
//   - Teachers land on Sessions & Attendance.
//   - Unsaved attendance drafts live here so switching tabs never discards marks.
import { useEffect, useRef, useState, type Dispatch, type MutableRefObject, type ReactNode, type SetStateAction } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowRight, BookOpen, Check, ChevronRight, Info, Pencil, Play, SlidersHorizontal, X } from 'lucide-react';
import { api } from '../api';
import { useAppT } from '../appText';
import { useTrainingError, useTrainingT } from '../trainingText';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import { Badge, Callout, Progress, Segmented, Skeleton, useMode, useToast } from '../components/ui';
import { AppError } from '../components/AppPanel';
import { ConfirmButton, TrainingConfirmModal } from '../components/TrainingConfirm';
import { useOpenTraining } from '../components/TrainingDrawerHost';
import { CLASS_TONE, ClassModal } from './TrainingClasses';
import { useClassPay } from '../classPayText';
import { ClassPayments } from './TrainingPayments';
import { ClassPeople } from './TrainingClassRoster';
import { ClassSessionsAndAttendance } from './TrainingClassSessions';
import {
  activeClassCount, classCurrentStep, classLifecycleActions, isClassAttendanceOpen, isClassReadyForGrading, isClassStartOverdue, nextCurriculumStep,
  type AttendanceDraft, type ClassLifecycleAction,
} from './trainingHelpers';
import { levelColor } from './trainingColors';
import type {
  AdminTrainingClassDetail, BulkProgressResult, ClassSessionItem, Page, TrainingClass, TrainingEnrollment,
} from '../../shared/appapi';

export function InlinePanel({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  const { t } = useT();
  return (
    <div className="tr-panel">
      <div className="tr-panel-head">
        <b style={{ fontSize: 13 }}>{title}</b>
        <button type="button" className="btn btn-ghost btn-sm" onClick={onClose} aria-label={t.close}><X size={14} /></button>
      </div>
      {children}
    </div>
  );
}

export function TrainingClassDrawer({
  classId,
  initialSessionId,
  canManage,
  canManageClass,
  readOnly,
  draftBySession,
  setDraftBySession,
  onOpenStudent,
  onClose,
  closePanelRef,
}: {
  classId: string;
  initialSessionId?: string | null;
  canManage: boolean;
  canManageClass: boolean;
  readOnly: boolean;
  draftBySession: Record<string, AttendanceDraft>;
  setDraftBySession: Dispatch<SetStateAction<Record<string, AttendanceDraft>>>;
  onOpenStudent: (studentId: string) => void;
  onClose: () => void;
  closePanelRef: MutableRefObject<(() => boolean) | null>;
}) {
  const a = useAppT();
  const tr = useTrainingT();
  const pay = useClassPay();
  const { lang } = useT();
  const toast = useToast();
  const errText = useTrainingError();
  const qc = useQueryClient();
  const headingRef = useRef<HTMLHeadingElement>(null);

  const advanced = useMode().mode === 'advanced';
  const { startStudentFocus } = useOpenTraining();
  const [tab, setTab] = useState<'roster' | 'sessions' | 'payments'>(initialSessionId || !canManage ? 'sessions' : 'roster');
  const [tabPicked, setTabPicked] = useState(false);
  const [editing, setEditing] = useState(false);
  const [openCurriculum, setOpenCurriculum] = useState(false);
  const [openDetails, setOpenDetails] = useState(false);
  const [showManualPacing, setShowManualPacing] = useState(false);
  const [manualStepId, setManualStepId] = useState<string | null>(null);
  const [confirmAct, setConfirmAct] = useState<{ act: ClassLifecycleAction; msg: string; danger?: boolean } | null>(null);

  useEffect(() => {
    setTabPicked(false);
    setTab(initialSessionId || !canManage ? 'sessions' : 'roster');
    setShowManualPacing(false);
    setManualStepId(null);
    headingRef.current?.focus();
  }, [classId, initialSessionId, canManage]);

  const detailQ = useQuery({
    queryKey: ['training', 'class', classId],
    queryFn: () => api.get<AdminTrainingClassDetail>(`/api/app/training/classes/${classId}`),
  });
  const rosterQ = useQuery({
    queryKey: ['training', 'roster', classId],
    queryFn: () => api.get<Page<TrainingEnrollment>>(`/api/app/training/classes/${classId}/enrollments`),
  });
  const sessionsQ = useQuery({
    queryKey: ['training', 'sessions', classId],
    queryFn: () => api.get<Page<ClassSessionItem>>(`/api/app/training/classes/${classId}/sessions`),
  });

  // Default tab follows the class lifecycle stage once detail loads.
  useEffect(() => {
    if (tabPicked || initialSessionId || !detailQ.data) return;
    const st = detailQ.data.status;
    if (st === 'in_progress') setTab('sessions');
    else if (st === 'completed') setTab(activeClassCount(detailQ.data) > 0 ? 'roster' : 'sessions');
    else setTab('roster');
  }, [detailQ.data, initialSessionId, tabPicked]);

  const bulkProgress = useMutation({
    mutationFn: (lastCompletedStepId: string | null) =>
      api.patch<BulkProgressResult>(`/api/app/training/classes/${classId}/progress`, { lastCompletedStepId }),
    onSuccess: (res) => {
      setManualStepId(null);
      qc.invalidateQueries({ queryKey: ['training', 'roster', classId] });
      qc.invalidateQueries({ queryKey: ['training', 'student'] });
      toast(tr.bulkPacingSaved(res.updatedCount));
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  const statusMut = useMutation({
    mutationFn: (status: ClassLifecycleAction['targetStatus']) =>
      api.patch<TrainingClass>(`/api/app/training/classes/${classId}`, { status }),
    onSuccess: (saved) => {
      qc.invalidateQueries({ queryKey: ['training', 'class', classId] });
      qc.invalidateQueries({ queryKey: ['training', 'classes'] });
      qc.invalidateQueries({ queryKey: ['training', 'roster', classId] });
      qc.invalidateQueries({ queryKey: ['training', 'course', saved.courseId] });
      qc.invalidateQueries({ queryKey: ['training', 'courses'] });
      qc.invalidateQueries({ queryKey: ['training', 'student'] });
      toast(a.saved);
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  const detail = detailQ.data;
  const locked = readOnly || !detail?.canOperate;
  const hasOperableSession = (sessionsQ.data?.items || []).some((s) => s.canOperate);
  const attendanceOpen = !!detail && isClassAttendanceOpen(detail.status);
  const lifecycleActs = detail ? classLifecycleActions(detail, canManageClass) : [];
  const unsavedCount = attendanceOpen ? Object.keys(draftBySession).length : 0;
  const activeEnrollments = (rosterQ.data?.items || []).filter((e) => e.status === 'active');
  const steps = detail?.steps || [];
  const classProgState = classCurrentStep(activeEnrollments, steps);
  const classProg = nextCurriculumStep(steps, classProgState.stepId);
  const selectedManualStepId = manualStepId ?? (classProgState.stepId || '');
  const showTopPacing = !!detail && detail.status === 'in_progress' && !locked && steps.length > 0 && activeEnrollments.length > 0;
  const readyForGrading = !!detail && !locked && isClassReadyForGrading(detail, sessionsQ.data?.items || [], activeEnrollments);

  useEffect(() => {
    if (detail && !isClassAttendanceOpen(detail.status) && Object.keys(draftBySession).length > 0) {
      setDraftBySession({});
    }
  }, [detail, draftBySession, setDraftBySession]);

  const schedDays = typeof detail?.schedule?.days === 'string' ? detail.schedule.days : '';
  const schedTime = typeof detail?.schedule?.time === 'string' ? detail.schedule.time : '';
  const schedLoc = typeof detail?.schedule?.location === 'string' ? detail.schedule.location : '';

  const trackStep = detail?.status === 'completed' ? 2 : detail?.status === 'in_progress' ? 1 : 0;

  const handleLifecycleClick = (act: ClassLifecycleAction) => {
    if (!detail || act.disabled) return;
    if (act.confirmKind === 'complete_with_pending') {
      setConfirmAct({ act, msg: tr.completePendingConfirm(detail.pendingCount), danger: true });
      return;
    }
    if (act.confirmKind === 'cancel_class' && detail.seatsTaken > 0) {
      setConfirmAct({ act, msg: tr.cancelClassConfirm(detail.seatsTaken), danger: true });
      return;
    }
    statusMut.mutate(act.targetStatus);
  };

  return (
    <div className="record record-drawer tr-drawer">
      <header className="record-head record-head-compact">
        <span className="xcourse-level tr-head-level tr-level-pill" style={{ '--lc': levelColor(detail?.levelCode) } as React.CSSProperties}>{detail?.levelCode || '–'}</span>
        <div className="record-title">
          <div className="eyebrow eyebrow-row">
            <span>{detail?.courseTitle || tr.tabs.classes}</span>
            {detail && advanced && <span className="xtag">{tr.versionBadge(detail.curriculumVersion)}</span>}
            {detail?.isMine && <Badge tone="brand">{tr.myClassTag}</Badge>}
          </div>
          <h1 ref={headingRef} tabIndex={-1}>{detail?.name || tr.tabs.classes}</h1>
          {detail && (
            <div className="record-badges">
              <Badge tone={CLASS_TONE[detail.status] || 'neutral'}>{a.classStatus[detail.status] || detail.status}</Badge>
              {detail.teacherName && <span className="muted small">{a.teacher}: {detail.teacherName}</span>}
              <span className="muted small">{a.seatsOf(detail.seatsTaken, detail.seats)}</span>
              {detail.pendingCount > 0 && <Badge tone="warning">{tr.pendingBadge(detail.pendingCount)}</Badge>}
            </div>
          )}
        </div>
        <div className="record-head-actions">
          {canManageClass && detail && (
            <button type="button" className="icon-btn" onClick={() => setEditing(true)} title={tr.editClass} aria-label={tr.editClass}>
              <Pencil size={17} />
            </button>
          )}
          <button type="button" className="icon-btn" onClick={onClose} aria-label={a.cancel}>
            <X size={20} />
          </button>
        </div>
      </header>

      {/* Curriculum pacing moved near the top bar so teachers can advance topics without switching tabs */}
      {showTopPacing && (
        <div className="tr-head-pacing">
          <div className="tr-head-pacing-row">
            <span className="tr-head-pacing-meta">
              <b className="tnum">{classProg.completedCount}/{classProg.total}</b>
              <span className="tr-head-pacing-title">
                {classProg.current ? `${classProg.current.stepOrder}. ${classProg.current.title}` : tr.chapterNone}
              </span>
            </span>
            <div className="row-actions" style={{ flexWrap: 'wrap' }}>
              {classProg.next ? (
                <ConfirmButton
                  tone="primary"
                  busy={bulkProgress.isPending}
                  label={<>{tr.nextTopic(`${classProg.next.stepOrder}. ${classProg.next.title}`)} <ArrowRight size={13} /></>}
                  onConfirm={() => bulkProgress.mutate(classProg.next!.id)}
                />
              ) : (
                <Badge tone="success"><Check size={12} /> {tr.allTopicsDone}</Badge>
              )}
              {advanced && (
                <button
                  type="button"
                  className="btn btn-ghost btn-sm"
                  aria-expanded={showManualPacing}
                  aria-label={tr.pickTopicManual}
                  title={tr.pickTopicManual}
                  onClick={() => setShowManualPacing((v) => !v)}>
                  <SlidersHorizontal size={13} />
                </button>
              )}
            </div>
          </div>
          <Progress value={classProg.completedCount} total={classProg.total} tone={classProg.done ? 'success' : 'brand'} />
          {advanced && showManualPacing && (
            <div className="tr-bulk-bar">
              <label className="tr-bulk-label">
                <span className="muted small">{tr.bulkPacingLabel}</span>
                <select
                  className="input tr-compact-select"
                  aria-label={tr.bulkPacingLabel}
                  value={selectedManualStepId}
                  disabled={bulkProgress.isPending}
                  onChange={(e) => setManualStepId(e.target.value)}>
                  <option value="">{tr.chapterNone}</option>
                  {steps.map((s) => (
                    <option key={s.id} value={s.id}>{s.stepOrder}. {s.title}</option>
                  ))}
                </select>
              </label>
              <ConfirmButton
                tone="default"
                busy={bulkProgress.isPending}
                label={tr.bulkPacingApply}
                onConfirm={() => bulkProgress.mutate(selectedManualStepId || null)}
              />
            </div>
          )}
        </div>
      )}

      <div className="record-body">
        {detailQ.isLoading ? (
          <Skeleton lines={5} />
        ) : detailQ.error ? (
          <AppError error={detailQ.error} onRetry={() => detailQ.refetch()} />
        ) : detail ? (
          <>
            {/* 3-step lifecycle progress bar */}
            <div className="track">
              {detail.status === 'cancelled' ? (
                <div className="track-meta">
                  <span className="track-failed">{a.classStatus.cancelled}</span>
                  <span className="muted small">{tr.lifecycleHints.cancelled}</span>
                </div>
              ) : (
                <>
                  <div className="track-bar" aria-hidden="true">
                    {tr.lifecycleTrack.map((label, i) => (
                      <span
                        key={label}
                        className={`track-step ${i < trackStep ? 'done' : i === trackStep ? 'now' : ''}`}
                      />
                    ))}
                  </div>
                  <div className="track-meta">
                    <span><b>{tr.lifecycleTrack[trackStep]}</b> · {tr.lifecycleHints[detail.status] || ''}</span>
                    <span className="tnum">{detail.seats ? `${detail.seatsTaken}/${detail.seats}` : detail.seatsTaken}</span>
                  </div>
                </>
              )}
            </div>

            {/* Manager/Admin explicit lifecycle controls */}
            {detail && isClassStartOverdue(detail) && (
              <Callout tone="warning">{tr.ws.startOverdueDrawerHint(detail.startsOn!)}</Callout>
            )}
            {canManageClass && lifecycleActs.length > 0 && (
              <section className="actzone tr-act-card">
                <div className="tr-lifecycle-btns">
                  {lifecycleActs.map((act) => (
                    <button
                      key={act.targetStatus}
                      type="button"
                      disabled={act.disabled || statusMut.isPending}
                      title={act.disabledReason === 'seats_full' ? tr.seatsFullHint : undefined}
                      className={`btn btn-sm ${act.kind === 'primary' ? 'btn-primary' : act.kind === 'danger' ? 'btn-danger-soft' : ''}`}
                      onClick={() => handleLifecycleClick(act)}>
                      {tr.lifecycleActions[act.targetStatus]}
                    </button>
                  ))}
                </div>
                {lifecycleActs.some((x) => x.disabledReason === 'seats_full') && (
                  <small className="muted">{tr.seatsFullHint}</small>
                )}
                {detail.status === 'open' && (activeEnrollments.length === 0 || detail.sessionCount === 0) && (
                  <small className="muted">{tr.startReadinessHint(activeEnrollments.length, detail.sessionCount)}</small>
                )}
              </section>
            )}

            {!readOnly && !detail.canOperate && !hasOperableSession && <Callout tone="info">{tr.notYourClass}</Callout>}

            {/* Contextual final grading banner — only shown once the class wraps up, topics finish, or exam/last session ends */}
            {readyForGrading && (
              <section className="actzone tr-grading-callout">
                <div style={{ display: 'grid', gap: 2 }}>
                  <b style={{ fontSize: 13.5 }}>{tr.ws.gradingReadyTitle}</b>
                  <span className="muted small">{tr.ws.gradingReadySub(activeEnrollments.length)}</span>
                </div>
                <button
                  type="button"
                  className="btn btn-primary btn-sm"
                  onClick={() => startStudentFocus(activeEnrollments.map((e) => e.accountId), { classId: detail.id, label: tr.ws.gradingReadyTitle })}>
                  <Play size={13} /> {tr.ws.gradingStartBtn} ({activeEnrollments.length})
                </button>
              </section>
            )}

            <Segmented
              value={tab}
              onChange={(v) => { setTabPicked(true); setTab(v); }}
              options={[
                { value: 'sessions', label: `${attendanceOpen ? tr.tabSessions : tr.tabScheduleOnly} (${detail.sessionCount})${unsavedCount > 0 ? ' *' : ''}` },
                { value: 'roster', label: `${a.tabPeople} (${detail.seatsTaken})` },
                { value: 'payments', label: pay.tab },
              ]}
            />

            {/* Keep both tabs mounted so switching tabs never drops unsaved attendance drafts. */}
            <div hidden={tab !== 'roster'}>
              <ClassPeople
                detail={detail}
                readOnly={locked}
                readyForGrading={readyForGrading}
                onOpenStudent={onOpenStudent}
                closePanelRef={tab === 'roster' ? closePanelRef : undefined}
              />
            </div>
            <div hidden={tab !== 'sessions'}>
              <ClassSessionsAndAttendance
                detail={detail}
                active={tab === 'sessions'}
                initialSessionId={initialSessionId}
                readOnly={readOnly}
                canManageSessions={!locked}
                draftBySession={draftBySession}
                setDraftBySession={setDraftBySession}
                closePanelRef={tab === 'sessions' ? closePanelRef : undefined}
              />
            </div>

            {tab === 'payments' && <ClassPayments classId={detail.id} onOpenStudent={onOpenStudent} />}

            {/* Folded reference info matching RecordView's .refzone */}
            <section className="refzone">
              <section className={`ref-fold ref-indigo ${openDetails ? 'ref-open' : ''}`}>
                <button type="button" className="ref-fold-head" aria-expanded={openDetails} onClick={() => setOpenDetails((v) => !v)}>
                  <ChevronRight size={16} className="ref-chev" />
                  <span className="ref-ico" aria-hidden><Info size={16} /></span>
                  <span className="ref-title">{tr.classDetailsFold}</span>
                  <span className="ref-sum">{[detail.scheduleType?.label, schedDays, schedTime].filter(Boolean).join(' · ')}</span>
                </button>
                {openDetails && (
                  <div className="ref-body">
                    <dl className="fin-dl">
                      <dt>{tr.scheduleType}</dt><dd>{detail.scheduleType?.label || '—'}</dd>
                      <dt>{tr.scheduleDays}</dt><dd>{[schedDays, schedTime].filter(Boolean).join(' · ') || '—'}</dd>
                      <dt>{tr.scheduleLocation}</dt><dd>{schedLoc || '—'}</dd>
                      <dt>{tr.startsOn}</dt><dd>{detail.startsOn ? shortDate(detail.startsOn, lang) : '—'}</dd>
                      <dt>{tr.seats}</dt><dd>{a.seatsOf(detail.seatsTaken, detail.seats)}</dd>
                      <dt>{tr.monthlyFee}</dt><dd>{detail.monthlyFee != null ? `${detail.monthlyFee.toLocaleString('en-US')}₮` : tr.monthlyFeeMissing}</dd>
                      <dt>{tr.teacher}</dt><dd>{detail.teacherName || tr.teacherNone}</dd>
                    </dl>
                    {detail.seats ? <Progress value={detail.seatsTaken} total={detail.seats} tone={detail.seatsTaken >= detail.seats ? 'warning' : 'brand'} /> : null}
                  </div>
                )}
              </section>
              <section className={`ref-fold ref-teal ${openCurriculum ? 'ref-open' : ''}`}>
                <button type="button" className="ref-fold-head" aria-expanded={openCurriculum} onClick={() => setOpenCurriculum((v) => !v)}>
                  <ChevronRight size={16} className="ref-chev" />
                  <span className="ref-ico" aria-hidden><BookOpen size={16} /></span>
                  <span className="ref-title">{tr.curriculumTitle}</span>
                  <span className="ref-sum">{tr.versionBadge(detail.curriculumVersion)} · {tr.stepsCount(detail.steps.length)}</span>
                </button>
                {openCurriculum && (
                  <div className="ref-body">
                    {detail.steps.length === 0 ? (
                      <p className="muted small" style={{ margin: 0 }}>{tr.curriculumNoSteps}</p>
                    ) : (
                      <ol className="tr-steps-ol">
                        {detail.steps.map((s) => (
                          <li key={s.id}><b>{s.title}</b>{s.description && <span className="muted"> — {s.description}</span>}</li>
                        ))}
                      </ol>
                    )}
                  </div>
                )}
              </section>
            </section>
          </>
        ) : null}
      </div>

      {editing && detail && (
        <ClassModal courseId={detail.courseId} cls={detail} lockCourse onClose={() => setEditing(false)} />
      )}
      <TrainingConfirmModal
        open={!!confirmAct}
        message={confirmAct?.msg || ''}
        danger={confirmAct?.danger}
        busy={statusMut.isPending}
        onClose={() => setConfirmAct(null)}
        onConfirm={() => {
          const target = confirmAct?.act.targetStatus;
          setConfirmAct(null);
          if (target) statusMut.mutate(target);
        }}
      />
    </div>
  );
}
