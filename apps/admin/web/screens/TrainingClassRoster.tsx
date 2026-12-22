// Class Workspace Tab 1: Roster, Direct Enroll, Same-Level Transfer, Bulk Chapter Pacing, Exam Grading.
import { useEffect, useState, type MutableRefObject } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowRightLeft, Check, UserPlus, X } from 'lucide-react';
import { api, qs } from '../api';
import { useAppT } from '../appText';
import { useTrainingError, useTrainingT } from '../trainingText';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import { Badge, Skeleton, useToast } from '../components/ui';
import { AppError } from '../components/AppPanel';
import { InlinePanel } from './TrainingClassWorkspace';
import type {
  AdminTrainingClass, AdminTrainingClassDetail, BulkProgressResult, Page, TrainingEnrollment, TrainingStudentOption,
} from '../../shared/appapi';

const ENROLL_TONE: Record<string, 'success' | 'warning' | 'brand' | 'neutral' | 'danger'> = {
  active: 'success', pending: 'warning', paused: 'neutral', completed: 'brand', failed: 'danger', withdrawn: 'neutral', rejected: 'danger', cancelled: 'neutral',
};

const CONTRACT_TONE: Record<TrainingEnrollment['contractStatus'], 'success' | 'warning' | 'neutral'> = {
  signed: 'success',
  pending_guardian: 'warning',
  unsigned: 'neutral',
};

export function ClassPeople({ detail, readOnly, closePanelRef }: {
  detail: AdminTrainingClassDetail; readOnly: boolean; closePanelRef: MutableRefObject<(() => boolean) | null>;
}) {
  const a = useAppT();
  const tr = useTrainingT();
  const { lang } = useT();
  const toast = useToast();
  const errText = useTrainingError();
  const qc = useQueryClient();

  const [showEnroll, setShowEnroll] = useState(false);
  const [transferStudent, setTransferStudent] = useState<TrainingEnrollment | null>(null);
  const [bulkStepId, setBulkStepId] = useState('');

  closePanelRef.current = () => {
    if (showEnroll) { setShowEnroll(false); return true; }
    if (transferStudent) { setTransferStudent(null); return true; }
    return false;
  };

  const q = useQuery({
    queryKey: ['training', 'roster', detail.id],
    queryFn: () => api.get<Page<TrainingEnrollment>>(`/api/app/training/classes/${detail.id}/enrollments`),
  });

  const invalidateRoster = () => {
    qc.invalidateQueries({ queryKey: ['training', 'roster', detail.id] });
    qc.invalidateQueries({ queryKey: ['training', 'session-attendance'] });
    qc.invalidateQueries({ queryKey: ['training', 'class', detail.id] });
    qc.invalidateQueries({ queryKey: ['training', 'classes'] });
    qc.invalidateQueries({ queryKey: ['training', 'course', detail.courseId] });
    qc.invalidateQueries({ queryKey: ['training', 'courses'] });
    qc.invalidateQueries({ queryKey: ['training', 'students'] });
  };

  const patchEnroll = useMutation({
    mutationFn: ({ studentId, body }: { studentId: string; body: Record<string, unknown> }) =>
      api.patch<TrainingEnrollment>(`/api/app/training/classes/${detail.id}/enrollments/${studentId}`, body),
    onSuccess: (_, vars) => {
      setTransferStudent((cur) => (cur?.accountId === vars.studentId ? null : cur));
      invalidateRoster();
      toast(tr.enrollUpdated);
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  const patchProgress = useMutation({
    mutationFn: ({ studentId, lastCompletedStepId }: { studentId: string; lastCompletedStepId: string | null }) =>
      api.patch(`/api/app/training/classes/${detail.id}/students/${studentId}/progress`, { lastCompletedStepId }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['training', 'roster', detail.id] });
      toast(tr.progressSaved);
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  const bulkProgress = useMutation({
    mutationFn: (lastCompletedStepId: string | null) =>
      api.patch<BulkProgressResult>(`/api/app/training/classes/${detail.id}/progress`, { lastCompletedStepId }),
    onSuccess: (res) => {
      qc.invalidateQueries({ queryKey: ['training', 'roster', detail.id] });
      toast(tr.bulkPacingSaved(res.updatedCount));
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  const items = q.data?.items || [];
  const activeCount = items.filter((e) => e.status === 'active').length;
  const steps = detail.steps;
  const busy = patchEnroll.isPending || patchProgress.isPending || bulkProgress.isPending;
  const canEnrollMore = !readOnly && (detail.status === 'open' || detail.status === 'in_progress');

  return (
    <div className="stack">
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8, flexWrap: 'wrap' }}>
        <span className="form-label" style={{ margin: 0 }}>{a.whoIsIn} · {a.seatsOf(detail.seatsTaken, detail.seats)}</span>
        {canEnrollMore && (
          <button type="button" className="btn btn-primary btn-sm" onClick={() => { setShowEnroll((v) => !v); setTransferStudent(null); }}>
            <UserPlus size={14} /> {tr.addStudent}
          </button>
        )}
      </div>

      {showEnroll && (
        <EnrollStudentPanel
          detail={detail}
          onClose={() => setShowEnroll(false)}
          onEnrolled={() => { invalidateRoster(); setShowEnroll(false); }}
        />
      )}

      {transferStudent && (
        <TransferStudentPanel
          key={transferStudent.accountId}
          detail={detail}
          student={transferStudent}
          onClose={() => setTransferStudent(null)}
          onTransferred={(targetId) => {
            invalidateRoster();
            qc.invalidateQueries({ queryKey: ['training', 'roster', targetId] });
            qc.invalidateQueries({ queryKey: ['training', 'class', targetId] });
            setTransferStudent(null);
          }}
        />
      )}

      {!readOnly && activeCount > 0 && steps.length > 0 && (
        <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap', padding: '8px 10px', borderRadius: 8, background: 'var(--surface-2)' }}>
          <label style={{ display: 'flex', alignItems: 'center', gap: 8, flex: 1, minWidth: 220 }}>
            <span className="muted" style={{ fontSize: 'calc(12px * var(--fs))', whiteSpace: 'nowrap' }}>{tr.bulkPacingLabel}</span>
            <select
              className="input"
              style={{ flex: 1, minWidth: 160, height: 32, padding: '0 8px' }}
              aria-label={tr.bulkPacingLabel}
              value={bulkStepId}
              disabled={busy}
              onChange={(e) => setBulkStepId(e.target.value)}>
              <option value="">{tr.chapterNone}</option>
              {steps.map((s) => (
                <option key={s.id} value={s.id}>{s.stepOrder}. {s.title}</option>
              ))}
            </select>
          </label>
          <button
            type="button"
            className="btn btn-sm"
            disabled={busy}
            onClick={() => {
              const targetStep = steps.find((s) => s.id === bulkStepId);
              const label = targetStep ? `${targetStep.stepOrder}. ${targetStep.title}` : tr.chapterNone;
              if (window.confirm(tr.bulkPacingConfirm(activeCount, label))) {
                bulkProgress.mutate(bulkStepId || null);
              }
            }}>
            {tr.bulkPacingApply}
          </button>
        </div>
      )}

      {q.isLoading ? <Skeleton lines={3} /> : q.error ? <AppError error={q.error} onRetry={() => q.refetch()} /> : items.length === 0 ? (
        <p className="muted">{a.nobodyYet}</p>
      ) : (
        <ul className="att-list">
          {items.map((e) => {
            const canEditProgress = !readOnly && (e.status === 'active' || e.status === 'paused') && steps.length > 0;
            return (
              <li key={e.accountId} className="att-row" style={{ gridTemplateColumns: 'minmax(180px, 1fr) auto', gap: '8px 12px' }}>
                <span className="att-who">
                  <span>
                    <b>{e.fullName}</b> <small className="muted">· {shortDate(e.enrolledAt, lang)}</small>
                  </span>
                  <span style={{ display: 'flex', gap: 6, flexWrap: 'wrap', marginTop: 4 }}>
                    <Badge tone={ENROLL_TONE[e.status] || 'neutral'}>{a.enrollStatus[e.status] || e.status}</Badge>
                    {(e.status === 'pending' || e.status === 'active' || e.status === 'paused') && (
                      <>
                        <Badge tone={CONTRACT_TONE[e.contractStatus] || 'neutral'}>
                          {e.contractStatus === 'signed'
                            ? tr.contractSigned
                            : e.contractStatus === 'pending_guardian'
                              ? tr.contractPendingGuardian
                              : tr.contractUnsigned}
                        </Badge>
                        <Badge tone={e.paidAt ? 'success' : 'warning'}>
                          {e.paidAt ? tr.paid : e.paymentReportedAt ? tr.paymentReported : tr.unpaid}
                        </Badge>
                      </>
                    )}
                    {e.examResult && (
                      <Badge tone={e.examResult === 'passed' ? 'success' : 'danger'}>
                        {e.examResult === 'passed' ? tr.examPassed : tr.examFailed}
                      </Badge>
                    )}
                  </span>
                </span>
                {!readOnly && (
                  <span className="row-actions" style={{ justifyContent: 'flex-end', flexWrap: 'wrap' }}>
                    {e.status === 'pending' && (
                      <>
                        {!e.paidAt && (
                          <button type="button" className="btn btn-sm" disabled={busy}
                            onClick={() => patchEnroll.mutate({ studentId: e.accountId, body: { markPaid: true } })}>
                            <Check size={13} /> {tr.markPaid}
                          </button>
                        )}
                        <button type="button" className="btn btn-primary btn-sm" disabled={busy}
                          onClick={() => {
                            const unsigned = e.contractStatus !== 'signed';
                            const unpaid = !e.paidAt;
                            if ((unsigned || unpaid) && !window.confirm(tr.activateUnsignedConfirm(e.fullName, unsigned, unpaid))) {
                              return;
                            }
                            patchEnroll.mutate({ studentId: e.accountId, body: { status: 'active' } });
                          }}>
                          <Check size={13} /> {tr.activate}
                        </button>
                        <button type="button" className="btn btn-ghost btn-sm" disabled={busy}
                          onClick={() => { if (window.confirm(tr.rejectConfirm(e.fullName))) patchEnroll.mutate({ studentId: e.accountId, body: { status: 'rejected' } }); }}>
                          <X size={13} /> {tr.reject}
                        </button>
                      </>
                    )}
                    {e.status === 'active' && (
                      <>
                        {!e.paidAt && (
                          <button type="button" className="btn btn-sm" disabled={busy}
                            onClick={() => patchEnroll.mutate({ studentId: e.accountId, body: { markPaid: true } })}>
                            <Check size={13} /> {tr.markPaid}
                          </button>
                        )}
                        <button type="button" className="btn btn-primary btn-sm" disabled={busy}
                          onClick={() => { if (window.confirm(tr.passExamConfirm(e.fullName))) patchEnroll.mutate({ studentId: e.accountId, body: { examResult: 'passed' } }); }}>
                          {tr.passExam}
                        </button>
                        <button type="button" className="btn btn-sm" disabled={busy}
                          onClick={() => { if (window.confirm(tr.failExamConfirm(e.fullName))) patchEnroll.mutate({ studentId: e.accountId, body: { examResult: 'failed' } }); }}>
                          {tr.failExam}
                        </button>
                        <button type="button" className="btn btn-ghost btn-sm" disabled={busy}
                          onClick={() => { setTransferStudent(e); setShowEnroll(false); }}>
                          <ArrowRightLeft size={13} /> {tr.transfer}
                        </button>
                        <button type="button" className="btn btn-ghost btn-sm" disabled={busy}
                          onClick={() => patchEnroll.mutate({ studentId: e.accountId, body: { status: 'paused' } })}>
                          {tr.pause}
                        </button>
                      </>
                    )}
                    {e.status === 'paused' && (
                      <>
                        <button type="button" className="btn btn-primary btn-sm" disabled={busy}
                          onClick={() => patchEnroll.mutate({ studentId: e.accountId, body: { status: 'active' } })}>
                          {tr.resume}
                        </button>
                        <button type="button" className="btn btn-ghost btn-sm" disabled={busy}
                          onClick={() => { setTransferStudent(e); setShowEnroll(false); }}>
                          <ArrowRightLeft size={13} /> {tr.transfer}
                        </button>
                        <button type="button" className="btn btn-ghost btn-sm" disabled={busy}
                          onClick={() => { if (window.confirm(tr.withdrawConfirm(e.fullName))) patchEnroll.mutate({ studentId: e.accountId, body: { status: 'withdrawn' } }); }}>
                          <X size={13} /> {tr.withdraw}
                        </button>
                      </>
                    )}
                  </span>
                )}
                {canEditProgress ? (
                  <label className="att-reason" style={{ display: 'flex', alignItems: 'center', gap: 8, fontSize: 'calc(12px * var(--fs))' }}>
                    <span className="muted">{tr.chapter}:</span>
                    <select
                      className="input"
                      style={{ flex: 1, height: 32, padding: '0 8px' }}
                      disabled={busy}
                      value={e.lastCompletedStepId || ''}
                      onChange={(ev) => patchProgress.mutate({ studentId: e.accountId, lastCompletedStepId: ev.target.value || null })}>
                      <option value="">{tr.chapterNone}</option>
                      {steps.map((s) => (
                        <option key={s.id} value={s.id}>{s.stepOrder}. {s.title}</option>
                      ))}
                    </select>
                  </label>
                ) : e.lastCompletedStepId ? (
                  <span className="att-reason muted" style={{ fontSize: 'calc(12px * var(--fs))' }}>
                    {tr.chapter}: {(() => {
                      const s = steps.find((st) => st.id === e.lastCompletedStepId);
                      return s ? `${s.stepOrder}. ${s.title}` : e.lastCompletedStepId;
                    })()}
                  </span>
                ) : null}
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}

function EnrollStudentPanel({ detail, onClose, onEnrolled }: {
  detail: AdminTrainingClassDetail; onClose: () => void; onEnrolled: () => void;
}) {
  const tr = useTrainingT();
  const a = useAppT();
  const toast = useToast();
  const errText = useTrainingError();
  const [search, setSearch] = useState('');
  const [debounced, setDebounced] = useState('');
  useEffect(() => {
    const timer = setTimeout(() => setDebounced(search.trim()), 200);
    return () => clearTimeout(timer);
  }, [search]);

  const studentsQ = useQuery({
    queryKey: ['training', 'students', detail.courseId, debounced],
    queryFn: () => api.get<Page<TrainingStudentOption>>(`/api/app/training/students?${qs({ courseId: detail.courseId, q: debounced || undefined })}`),
  });

  const enroll = useMutation({
    mutationFn: ({ studentId, status }: { studentId: string; status: 'active' | 'pending' }) =>
      api.post<TrainingEnrollment>(`/api/app/training/classes/${detail.id}/enrollments`, { studentId, status }),
    onSuccess: () => { toast(tr.enrolledOk); onEnrolled(); },
    onError: (e) => toast(errText(e), 'error'),
  });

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
            const blocked = !st.eligibleForCourse || !!st.activeClassId;
            return (
              <li key={st.accountId} className="att-row" style={{ gridTemplateColumns: '1fr auto', padding: '8px 10px' }}>
                <span className="att-who" style={{ gap: 2 }}>
                  <span><b>{st.fullName}</b>{st.phone && <small className="muted"> · {st.phone}</small>}</span>
                  <span style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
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
                    onClick={() => enroll.mutate({ studentId: st.accountId, status: 'active' })}>
                    {tr.enrollActive}
                  </button>
                  <button type="button" className="btn btn-ghost btn-sm" disabled={blocked || enroll.isPending}
                    onClick={() => enroll.mutate({ studentId: st.accountId, status: 'pending' })}>
                    {a.enrollStatus.pending}
                  </button>
                </span>
              </li>
            );
          })}
        </ul>
      )}
    </InlinePanel>
  );
}

function TransferStudentPanel({ detail, student, onClose, onTransferred }: {
  detail: AdminTrainingClassDetail; student: TrainingEnrollment; onClose: () => void; onTransferred: (targetClassId: string) => void;
}) {
  const tr = useTrainingT();
  const a = useAppT();
  const toast = useToast();
  const errText = useTrainingError();
  const [targetId, setTargetId] = useState('');
  const [note, setNote] = useState('');

  const sameCourseQ = useQuery({
    queryKey: ['training', 'classes', 'transfer-options', detail.courseId],
    queryFn: () => api.get<Page<AdminTrainingClass>>(`/api/app/training/classes?${qs({ courseId: detail.courseId })}`),
  });
  const candidates = (sameCourseQ.data?.items || []).filter(
    (c) => c.id !== detail.id && (c.status === 'open' || c.status === 'in_progress'),
  );

  const transfer = useMutation({
    mutationFn: (chosenTargetId: string) =>
      api.post<TrainingEnrollment>(`/api/app/training/classes/${detail.id}/enrollments/${student.accountId}/transfer`, {
        targetClassId: chosenTargetId,
        note: note.trim(),
      }),
    onSuccess: (_, chosenTargetId) => { toast(tr.transferredOk); onTransferred(chosenTargetId); },
    onError: (e) => toast(errText(e), 'error'),
  });

  const targetClass = candidates.find((c) => c.id === targetId);

  return (
    <InlinePanel title={tr.transferTitle(student.fullName)} onClose={onClose}>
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
            <button
              type="button"
              className="btn btn-primary btn-sm"
              disabled={!targetId || transfer.isPending}
              onClick={() => {
                if (targetClass && window.confirm(tr.transferConfirm(student.fullName, targetClass.name))) {
                  transfer.mutate(targetId);
                }
              }}>
              <ArrowRightLeft size={13} /> {tr.transferSubmit}
            </button>
          </div>
        </>
      )}
    </InlinePanel>
  );
}
