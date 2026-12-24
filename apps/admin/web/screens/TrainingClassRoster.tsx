// Class Workspace Roster Tab: Pending approval queue, scannable Active student list, and folded history.
// Clicking any student opens the Training Student Side Card for full registration, attendance, transfer, and grading.
import { useEffect, useState, type MutableRefObject } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowRightLeft, Check, ChevronRight, Play, UserPlus, Users, X } from 'lucide-react';
import { api, qs } from '../api';
import { useAppT } from '../appText';
import { useTrainingError, useTrainingT } from '../trainingText';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import { Avatar, Badge, Skeleton, useToast } from '../components/ui';
import { AppError } from '../components/AppPanel';
import { ConfirmButton, TrainingConfirmModal } from '../components/TrainingConfirm';
import { useOpenTraining } from '../components/TrainingDrawerHost';
import { InlinePanel } from './TrainingClassWorkspace';
import { canManuallyEnrollStudent } from './trainingHelpers';
import type {
  AdminTrainingClass, AdminTrainingClassDetail, Page, TrainingEnrollment, TrainingStudentOption,
} from '../../shared/appapi';

export const ENROLL_TONE: Record<string, 'success' | 'warning' | 'brand' | 'neutral' | 'danger'> = {
  active: 'success', pending: 'warning', paused: 'neutral', completed: 'brand', failed: 'danger', withdrawn: 'neutral', rejected: 'danger', cancelled: 'neutral',
};

export const CONTRACT_TONE: Record<TrainingEnrollment['contractStatus'], 'success' | 'warning' | 'neutral'> = {
  signed: 'success',
  pending_guardian: 'warning',
  unsigned: 'neutral',
};

const LOW_RATE = 0.8;

export function ClassPeople({ detail, canManageClass, readOnly, readyForGrading = false, onOpenStudent, closePanelRef }: {
  detail: AdminTrainingClassDetail;
  canManageClass: boolean;
  readOnly: boolean;
  readyForGrading?: boolean;
  onOpenStudent: (studentId: string) => void;
  closePanelRef?: MutableRefObject<(() => boolean) | null>;
}) {
  const a = useAppT();
  const tr = useTrainingT();
  const { lang } = useT();
  const toast = useToast();
  const errText = useTrainingError();
  const qc = useQueryClient();
  const { startStudentFocus } = useOpenTraining();

  const [showEnroll, setShowEnroll] = useState(false);
  const [openOther, setOpenOther] = useState(false);
  const [selectedPending, setSelectedPending] = useState<string[]>([]);
  const [selectedActive, setSelectedActive] = useState<string[]>([]);
  const [bulkBusy, setBulkBusy] = useState(false);
  const [confirmState, setConfirmState] = useState<{ message: string; danger?: boolean; run: () => void } | null>(null);

  useEffect(() => {
    if (!closePanelRef) return;
    closePanelRef.current = () => {
      if (showEnroll) { setShowEnroll(false); return true; }
      return false;
    };
    return () => { closePanelRef.current = null; };
  }, [closePanelRef, showEnroll]);

  const q = useQuery({
    queryKey: ['training', 'roster', detail.id],
    queryFn: () => api.get<Page<TrainingEnrollment>>(`/api/app/training/classes/${detail.id}/enrollments`),
  });

  const invalidateRoster = () => {
    qc.invalidateQueries({ queryKey: ['training', 'roster', detail.id] });
    qc.invalidateQueries({ queryKey: ['training', 'session-attendance'] });
    qc.invalidateQueries({ queryKey: ['training', 'attendance-matrix', detail.id] });
    qc.invalidateQueries({ queryKey: ['training', 'class', detail.id] });
    qc.invalidateQueries({ queryKey: ['training', 'classes'] });
    qc.invalidateQueries({ queryKey: ['training', 'course', detail.courseId] });
    qc.invalidateQueries({ queryKey: ['training', 'courses'] });
    qc.invalidateQueries({ queryKey: ['training', 'students'] });
    qc.invalidateQueries({ queryKey: ['training', 'student'] });
    qc.invalidateQueries({ queryKey: ['training', 'assessments'] });
  };

  const patchEnroll = useMutation({
    mutationFn: ({ studentId, body }: { studentId: string; body: Record<string, unknown> }) =>
      api.patch<TrainingEnrollment>(`/api/app/training/classes/${detail.id}/enrollments/${studentId}`, body),
    onSuccess: () => {
      invalidateRoster();
      toast(tr.enrollUpdated);
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  const items = q.data?.items || [];
  const pending = items.filter((e) => e.status === 'pending');
  const active = items.filter((e) => e.status === 'active');
  const other = items.filter((e) => e.status !== 'pending' && e.status !== 'active');
  const pendingIds = new Set(pending.map((e) => e.accountId));
  const activeIds = new Set(active.map((e) => e.accountId));
  const effectiveSelectedPending = selectedPending.filter((id) => pendingIds.has(id));
  const effectiveSelectedActive = selectedActive.filter((id) => activeIds.has(id));
  const busy = patchEnroll.isPending;
  const canManageAdmissions = canManageClass && !readOnly;
  const canEnrollMore = canManageAdmissions && (detail.status === 'open' || detail.status === 'in_progress');
  const canHandlePending = canManageAdmissions && (detail.status === 'open' || detail.status === 'in_progress' || detail.status === 'full');

  const rateBadge = (rate: number | null | undefined) => {
    if (rate == null) return null;
    const pct = Math.round(rate * 100);
    return (
      <Badge tone={rate < LOW_RATE ? 'danger' : 'neutral'} title={rate < LOW_RATE ? tr.lowAttendanceHint : undefined}>
        {pct}%
      </Badge>
    );
  };

  const contractBadge = (e: TrainingEnrollment) => (
    <Badge tone={CONTRACT_TONE[e.contractStatus] || 'neutral'}>
      {e.contractStatus === 'signed' ? tr.contractSigned
        : e.contractStatus === 'pending_guardian' ? tr.contractPendingGuardian
          : tr.contractUnsigned}
    </Badge>
  );

  const toggleId = (list: string[], id: string) =>
    list.includes(id) ? list.filter((x) => x !== id) : [...list, id];

  const runBulk = async (ids: string[], body: Record<string, unknown>, target: 'pending' | 'active') => {
    setBulkBusy(true);
    let ok = 0;
    const failed: string[] = [];
    try {
      for (const sid of ids) {
        try {
          await api.patch(`/api/app/training/classes/${detail.id}/enrollments/${sid}`, body);
          ok++;
        } catch (e) {
          failed.push(sid);
          toast(errText(e), 'error');
        }
      }
      if (ok > 0) toast(tr.ws.bulkDone(ok));
      if (target === 'pending') setSelectedPending(failed);
      else setSelectedActive(failed);
      invalidateRoster();
    } finally {
      setBulkBusy(false);
    }
  };

  const canGrade = !readOnly && readyForGrading;

  return (
    <div className="stack">
      <div className="tr-roster-bar">
        <span className="form-label" style={{ margin: 0 }}>{a.whoIsIn} · {a.seatsOf(detail.seatsTaken, detail.seats)}</span>
        <div className="row-actions" style={{ flexWrap: 'wrap' }}>
          {canHandlePending && pending.length > 0 && (
            <button
              type="button"
              className="btn btn-sm"
              onClick={() => startStudentFocus(pending.map((e) => e.accountId), { classId: detail.id, label: tr.rosterPendingTitle })}>
              <Play size={13} /> {tr.ws.reviewPending(pending.length)}
            </button>
          )}
          {canGrade && active.length > 0 && (
            <button
              type="button"
              className="btn btn-sm"
              onClick={() => startStudentFocus(active.map((e) => e.accountId), { classId: detail.id, label: tr.rosterActiveTitle })}>
              <Play size={13} /> {tr.ws.gradeActive(active.length)}
            </button>
          )}
          {canEnrollMore && (
            <button type="button" className="btn btn-primary btn-sm" onClick={() => setShowEnroll((v) => !v)}>
              <UserPlus size={14} /> {tr.addStudent}
            </button>
          )}
        </div>
      </div>

      {showEnroll && (
        <EnrollStudentPanel
          detail={detail}
          canManageClass={canManageClass}
          onClose={() => setShowEnroll(false)}
          onEnrolled={() => { invalidateRoster(); setShowEnroll(false); }}
        />
      )}

      {q.isLoading ? <Skeleton lines={3} /> : q.error ? <AppError error={q.error} onRetry={() => q.refetch()} /> : items.length === 0 ? (
        <p className="muted">{a.nobodyYet}</p>
      ) : (
        <>
          {/* 1. Pending registrations queue (full controls for managers; quiet summary for teachers) */}
          {pending.length > 0 && canManageAdmissions && (
            <section className="tr-roster-group tr-roster-pending">
              <div className="tr-group-head">
                <span className="form-label" style={{ margin: 0 }}>{tr.rosterPendingTitle}</span>
                <span className="count">{pending.length}</span>
              </div>
              <ul className="att-list">
                {pending.map((e) => (
                  <li key={e.accountId} className="att-row tr-pending-row">
                    <div style={{ display: 'flex', alignItems: 'center', gap: 8, minWidth: 0 }}>
                      {canHandlePending && (
                        <input
                          type="checkbox"
                          checked={selectedPending.includes(e.accountId)}
                          aria-label={e.fullName}
                          onChange={() => setSelectedPending((cur) => toggleId(cur, e.accountId))}
                        />
                      )}
                      <button type="button" className="tr-student-btn" onClick={() => onOpenStudent(e.accountId)}>
                        <Avatar name={e.fullName} size={30} />
                        <span className="att-who">
                          <span><b>{e.fullName}</b> <small className="muted">· {shortDate(e.enrolledAt, lang)}</small></span>
                          <span className="tr-badge-row">
                            {contractBadge(e)}
                            <Badge tone={e.paidAt ? 'success' : 'warning'}>{e.paidAt ? tr.paid : e.paymentReportedAt ? tr.paymentReported : tr.unpaid}</Badge>
                          </span>
                        </span>
                      </button>
                    </div>
                    {canHandlePending && (
                      <span className="row-actions" style={{ justifyContent: 'flex-end', flexWrap: 'wrap' }}>
                        {!e.paidAt && (
                          <button type="button" className="btn btn-sm" disabled={busy || bulkBusy}
                            onClick={() => patchEnroll.mutate({ studentId: e.accountId, body: { markPaid: true } })}>
                            <Check size={13} /> {tr.markPaid}
                          </button>
                        )}
                        <button type="button" className="btn btn-primary btn-sm" disabled={busy || bulkBusy}
                          onClick={() => {
                            const unsigned = e.contractStatus !== 'signed';
                            const unpaid = !e.paidAt;
                            if (unsigned || unpaid) {
                              setConfirmState({
                                message: tr.activateUnsignedConfirm(e.fullName, unsigned, unpaid),
                                run: () => patchEnroll.mutate({ studentId: e.accountId, body: { status: 'active' } }),
                              });
                              return;
                            }
                            patchEnroll.mutate({ studentId: e.accountId, body: { status: 'active' } });
                          }}>
                          <Check size={13} /> {tr.activate}
                        </button>
                        <button type="button" className="btn btn-ghost btn-sm" disabled={busy || bulkBusy}
                          onClick={() => setConfirmState({
                            message: tr.rejectConfirm(e.fullName),
                            danger: true,
                            run: () => patchEnroll.mutate({ studentId: e.accountId, body: { status: 'rejected' } }),
                          })}>
                          <X size={13} /> {tr.reject}
                        </button>
                      </span>
                    )}
                  </li>
                ))}
              </ul>
              {effectiveSelectedPending.length > 0 && (
                <div className="tr-bulk-float">
                  <span className="small"><b>{tr.ws.bulkSelected(effectiveSelectedPending.length)}</b></span>
                  <div className="row-actions">
                    <button type="button" className="btn btn-ghost btn-sm" onClick={() => setSelectedPending([])}>{a.cancel}</button>
                    <ConfirmButton
                      tone="primary"
                      busy={bulkBusy}
                      label={tr.ws.bulkApprove}
                      onConfirm={() => void runBulk(effectiveSelectedPending, { status: 'active' }, 'pending')}
                    />
                  </div>
                </div>
              )}
            </section>
          )}
          {pending.length > 0 && !canManageAdmissions && (detail.status === 'open' || detail.status === 'full') && (
            <div className="tr-group-head">
              <Badge tone="warning">{tr.pendingBadge(pending.length)}</Badge>
            </div>
          )}

          {/* 2. Active students (scannable rows opening the Training Student Side Card) */}
          <section className="tr-roster-group">
            <div className="tr-group-head">
              <span className="form-label" style={{ margin: 0 }}>{tr.rosterActiveTitle}</span>
              <span className="count">{active.length}</span>
            </div>
            {active.length === 0 ? (
              <p className="muted small" style={{ margin: 0 }}>{a.nobodyYet}</p>
            ) : (
              <ul className="att-list">
                {active.map((e) => (
                  <li key={e.accountId} style={{ display: 'flex', alignItems: 'center', gap: 8, paddingLeft: canGrade ? 8 : 0 }}>
                    {canGrade && (
                      <input
                        type="checkbox"
                        checked={selectedActive.includes(e.accountId)}
                        aria-label={e.fullName}
                        onChange={() => setSelectedActive((cur) => toggleId(cur, e.accountId))}
                      />
                    )}
                    <button type="button" className="tr-student-row" style={{ flex: 1 }} onClick={() => onOpenStudent(e.accountId)}>
                      <Avatar name={e.fullName} size={30} />
                      <span className="att-who">
                        <span className="tr-student-name">
                          <b>{e.fullName}</b>
                          {canManageClass && !e.paidAt && <Badge tone="warning">{tr.unpaid}</Badge>}
                          {canManageClass && e.contractStatus !== 'signed' && contractBadge(e)}
                        </span>
                        <small className="muted">{shortDate(e.enrolledAt, lang)}</small>
                      </span>
                      <span className="tr-row-right">
                        {rateBadge(e.attendanceRate)}
                        <ChevronRight size={16} className="muted" aria-hidden />
                      </span>
                    </button>
                    {canGrade && (
                      <span className="row-actions" style={{ flexShrink: 0 }}>
                        <ConfirmButton
                          tone="primary"
                          busy={busy || bulkBusy}
                          label={tr.passExam}
                          onConfirm={() => patchEnroll.mutate({ studentId: e.accountId, body: { examResult: 'passed' } })}
                        />
                        <ConfirmButton
                          tone="default"
                          busy={busy || bulkBusy}
                          label={tr.failExam}
                          onConfirm={() => patchEnroll.mutate({ studentId: e.accountId, body: { examResult: 'failed' } })}
                        />
                      </span>
                    )}
                  </li>
                ))}
              </ul>
            )}
            {canGrade && effectiveSelectedActive.length > 0 && (
              <div className="tr-bulk-float">
                <span className="small"><b>{tr.ws.bulkSelected(effectiveSelectedActive.length)}</b></span>
                <div className="row-actions">
                  <button type="button" className="btn btn-ghost btn-sm" onClick={() => setSelectedActive([])}>{a.cancel}</button>
                  <ConfirmButton
                    tone="default"
                    busy={bulkBusy}
                    label={tr.ws.bulkFailExam}
                    onConfirm={() => void runBulk(effectiveSelectedActive, { examResult: 'failed' }, 'active')}
                  />
                  <ConfirmButton
                    tone="primary"
                    busy={bulkBusy}
                    label={tr.ws.bulkPassExam}
                    onConfirm={() => void runBulk(effectiveSelectedActive, { examResult: 'passed' }, 'active')}
                  />
                </div>
              </div>
            )}
          </section>

          {/* 3. Folded other statuses (paused / completed / failed / withdrawn / rejected / cancelled) */}
          {other.length > 0 && (
            <section className={`ref-fold ref-neutral ${openOther ? 'ref-open' : ''}`}>
              <button type="button" className="ref-fold-head" aria-expanded={openOther} onClick={() => setOpenOther((v) => !v)}>
                <ChevronRight size={16} className="ref-chev" />
                <span className="ref-ico" aria-hidden><Users size={16} /></span>
                <span className="ref-title">{tr.rosterOtherTitle}</span>
                <span className="ref-sum">{other.length}</span>
              </button>
              {openOther && (
                <div className="ref-body">
                  <ul className="att-list">
                    {other.map((e) => (
                      <li key={e.accountId}>
                        <button type="button" className="tr-student-row" onClick={() => onOpenStudent(e.accountId)}>
                          <Avatar name={e.fullName} size={28} />
                          <span className="att-who">
                            <b>{e.fullName}</b>
                            <small className="muted">{shortDate(e.enrolledAt, lang)}</small>
                          </span>
                          <span className="tr-row-right">
                            <Badge tone={ENROLL_TONE[e.status] || 'neutral'}>{a.enrollStatus[e.status] || e.status}</Badge>
                            {e.examResult && (
                              <Badge tone={e.examResult === 'passed' ? 'success' : 'danger'}>
                                {e.examResult === 'passed' ? tr.examPassed : tr.examFailed}
                              </Badge>
                            )}
                            {rateBadge(e.attendanceRate)}
                            <ChevronRight size={15} className="muted" aria-hidden />
                          </span>
                        </button>
                      </li>
                    ))}
                  </ul>
                </div>
              )}
            </section>
          )}
        </>
      )}
      <TrainingConfirmModal
        open={!!confirmState}
        message={confirmState?.message || ''}
        danger={confirmState?.danger}
        busy={busy || bulkBusy}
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

function EnrollStudentPanel({ detail, canManageClass, onClose, onEnrolled }: {
  detail: AdminTrainingClassDetail; canManageClass: boolean; onClose: () => void; onEnrolled: () => void;
}) {
  const tr = useTrainingT();
  const a = useAppT();
  const toast = useToast();
  const errText = useTrainingError();
  const [search, setSearch] = useState('');
  const [debounced, setDebounced] = useState('');
  const [confirmOverride, setConfirmOverride] = useState<{ msg: string; studentId: string; status: 'active' | 'pending' } | null>(null);
  useEffect(() => {
    const timer = setTimeout(() => setDebounced(search.trim()), 200);
    return () => clearTimeout(timer);
  }, [search]);

  const studentsQ = useQuery({
    queryKey: ['training', 'students', detail.courseId, debounced],
    queryFn: () => api.get<Page<TrainingStudentOption>>(`/api/app/training/students?${qs({ courseId: detail.courseId, q: debounced || undefined })}`),
  });

  const enroll = useMutation({
    mutationFn: ({ studentId, status, overrideEligibility }: {
      studentId: string; status: 'active' | 'pending'; overrideEligibility?: boolean;
    }) =>
      api.post<TrainingEnrollment>(`/api/app/training/classes/${detail.id}/enrollments`, {
        studentId,
        status,
        ...(overrideEligibility ? { overrideEligibility: true } : {}),
      }),
    onSuccess: () => { toast(tr.enrolledOk); onEnrolled(); },
    onError: (e) => toast(errText(e), 'error'),
  });

  const targetLevel = detail.levelCode || detail.courseTitle;

  const handleEnroll = (st: TrainingStudentOption, status: 'active' | 'pending') => {
    const check = canManuallyEnrollStudent(st);
    if (!check.allowed) return;
    if (check.needsOverride) {
      const msg = check.isUnplaced
        ? tr.enrollPlaceConfirm(st.fullName, targetLevel)
        : tr.enrollOverrideConfirm(st.fullName, st.eligibleLevelCode || '—', targetLevel);
      setConfirmOverride({ msg, studentId: st.accountId, status });
      return;
    }
    enroll.mutate({ studentId: st.accountId, status });
  };

  const items = studentsQ.data?.items || [];

  return (
    <InlinePanel title={tr.addStudent} onClose={onClose}>
      <input
        className="input"
        placeholder={tr.searchStudentPh}
        aria-label={tr.searchStudentPh}
        value={search}
        onChange={(e) => setSearch(e.target.value)}
        autoFocus
      />
      {studentsQ.isLoading ? <Skeleton lines={2} /> : studentsQ.error ? <AppError error={studentsQ.error} onRetry={() => studentsQ.refetch()} /> : items.length === 0 ? (
        <p className="muted small">{tr.noMatchingStudents}</p>
      ) : (
        <ul className="att-list" style={{ maxHeight: 220, overflowY: 'auto' }}>
          {items.map((st) => {
            const { allowed } = canManuallyEnrollStudent(st);
            const blocked = !allowed;
            return (
              <li key={st.accountId} className="att-row" style={{ gridTemplateColumns: '1fr auto', padding: '8px 10px' }}>
                <span className="att-who" style={{ gap: 2 }}>
                  <span><b>{st.fullName}</b>{st.phone && <small className="muted"> · {st.phone}</small>}</span>
                  <span className="tr-badge-row">
                    {st.eligibleForCourse ? (
                      <Badge tone="success">{tr.eligibleBadge}</Badge>
                    ) : st.eligibleLevelCode ? (
                      <Badge tone="neutral">{tr.ineligibleBadge}: {st.eligibleLevelCode}</Badge>
                    ) : (
                      <Badge tone="warning">{tr.unplacedBadge}</Badge>
                    )}
                    {st.activeClassName && <Badge tone="brand">{tr.inAnotherClass(st.activeClassName)}</Badge>}
                  </span>
                </span>
                <span className="row-actions">
                  <button type="button" className="btn btn-primary btn-sm" disabled={blocked || enroll.isPending}
                    onClick={() => handleEnroll(st, 'active')}>
                    {tr.enrollActive}
                  </button>
                  <button type="button" className="btn btn-ghost btn-sm" disabled={blocked || enroll.isPending}
                    onClick={() => handleEnroll(st, 'pending')}>
                    {a.enrollStatus.pending}
                  </button>
                </span>
              </li>
            );
          })}
        </ul>
      )}
      <TrainingConfirmModal
        open={!!confirmOverride}
        message={confirmOverride?.msg || ''}
        busy={enroll.isPending}
        onClose={() => setConfirmOverride(null)}
        onConfirm={() => {
          const target = confirmOverride;
          setConfirmOverride(null);
          if (target) enroll.mutate({ studentId: target.studentId, status: target.status, overrideEligibility: true });
        }}
      />
    </InlinePanel>
  );
}

/** Reusable inline transfer panel used by TrainingStudentDrawer. Filters targets by caller's canOperate. */
export function TransferStudentPanel({ sourceClassId, courseId, studentId, studentName, onClose, onTransferred }: {
  sourceClassId: string;
  courseId: string;
  studentId: string;
  studentName: string;
  onClose: () => void;
  onTransferred: (targetClassId: string) => void;
}) {
  const tr = useTrainingT();
  const a = useAppT();
  const toast = useToast();
  const errText = useTrainingError();
  const [targetId, setTargetId] = useState('');
  const [note, setNote] = useState('');

  const sameCourseQ = useQuery({
    queryKey: ['training', 'classes', 'transfer-options', courseId],
    queryFn: () => api.get<Page<AdminTrainingClass>>(`/api/app/training/classes?${qs({ courseId })}`),
  });
  // Filter to classes this caller can actually operate on so teachers never hit a 403 on transfer.
  const candidates = (sameCourseQ.data?.items || []).filter(
    (c) => c.id !== sourceClassId && c.canOperate && (c.status === 'open' || c.status === 'in_progress'),
  );

  const transfer = useMutation({
    mutationFn: (chosenTargetId: string) =>
      api.post<TrainingEnrollment>(`/api/app/training/classes/${sourceClassId}/enrollments/${studentId}/transfer`, {
        targetClassId: chosenTargetId,
        note: note.trim(),
      }),
    onSuccess: (_, chosenTargetId) => { toast(tr.transferredOk); onTransferred(chosenTargetId); },
    onError: (e) => toast(errText(e), 'error'),
  });

  const targetClass = candidates.find((c) => c.id === targetId);

  return (
    <InlinePanel title={tr.transferTitle(studentName)} onClose={onClose}>
      {sameCourseQ.isLoading ? <Skeleton lines={2} /> : sameCourseQ.error ? (
        <AppError error={sameCourseQ.error} onRetry={() => sameCourseQ.refetch()} />
      ) : candidates.length === 0 ? (
        <p className="muted small">{tr.transferNone}</p>
      ) : (
        <>
          <label className="form-row">
            <span className="form-label">{tr.transferTarget} *</span>
            <select className="input" disabled={transfer.isPending} value={targetId} onChange={(e) => setTargetId(e.target.value)}>
              <option value="">{tr.transferPick}</option>
              {candidates.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name} ({a.seatsOf(c.seatsTaken, c.seats)} · {tr.versionBadge(c.curriculumVersion)})
                </option>
              ))}
            </select>
          </label>
          <label className="form-row">
            <span className="form-label">{tr.note}</span>
            <input className="input" disabled={transfer.isPending} value={note} onChange={(e) => setNote(e.target.value)} />
          </label>
          <div className="row-actions" style={{ justifyContent: 'flex-end' }}>
            <button type="button" className="btn btn-sm" disabled={transfer.isPending} onClick={onClose}>{a.cancel}</button>
            <ConfirmButton
              tone="primary"
              busy={!targetId || transfer.isPending}
              label={<><ArrowRightLeft size={13} /> {tr.transferSubmit}</>}
              confirmLabel={tr.ws.confirmBtn}
              onConfirm={() => { if (targetClass) transfer.mutate(targetId); }}
            />
          </div>
        </>
      )}
    </InlinePanel>
  );
}
