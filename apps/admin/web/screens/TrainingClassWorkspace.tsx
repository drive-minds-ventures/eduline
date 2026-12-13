// Class Workspace Modal:
//   - Tab 1 (Сурагчид): Roster, Direct Enroll, Same-Level Transfer, Bulk Chapter Pacing, Exam Grading, Per-student Chapter
//   - Tab 2 (Хичээл ба ирц): Unified chronological Sessions list — expand any session to mark attendance right inside it.
// All sub-forms render as inline panels inside the modal (never nested <Modal>) so Escape and overlays behave cleanly.
import { useEffect, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  ArrowRightLeft, CalendarPlus, Check, ChevronDown, Pencil, Plus, Repeat, Trash2, UserPlus, X,
} from 'lucide-react';
import { api, qs } from '../api';
import { useAppT } from '../appText';
import { useTrainingT } from '../trainingText';
import { useT } from '../i18n';
import { shortDate, toLocalInput } from '../lib';
import { Badge, Callout, Modal, Segmented, Skeleton, useToast } from '../components/ui';
import { AppError } from '../components/AppPanel';
import type {
  AdminTrainingClass, AdminTrainingClassDetail, AttendanceMark, BulkProgressResult,
  ClassSessionItem, Page, SessionAttendance, TrainingEnrollment, TrainingStudentOption, TrainingTeacher,
} from '../../shared/appapi';

const ENROLL_TONE: Record<string, 'success' | 'warning' | 'brand' | 'neutral' | 'danger'> = {
  active: 'success', pending: 'warning', paused: 'neutral', completed: 'brand', failed: 'danger', withdrawn: 'neutral', rejected: 'danger', cancelled: 'neutral',
};
const SESSION_TONE: Record<string, 'success' | 'warning' | 'brand' | 'neutral' | 'danger'> = {
  scheduled: 'brand', in_progress: 'warning', completed: 'success', cancelled: 'neutral',
};
const LOW_RATE = 0.8;
const MARKS: AttendanceMark[] = ['present', 'late', 'absent', 'excused'];

const todayYmd = () => {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
};

export function ClassWorkspaceModal({ classId, initialTitle, readOnly, onClose }: {
  classId: string; initialTitle?: string; readOnly: boolean; onClose: () => void;
}) {
  const a = useAppT();
  const tr = useTrainingT();
  const [tab, setTab] = useState<'people' | 'sessions'>('people');
  const detailQ = useQuery({
    queryKey: ['training', 'class', classId],
    queryFn: () => api.get<AdminTrainingClassDetail>(`/api/app/training/classes/${classId}`),
  });
  const detail = detailQ.data;

  return (
    <Modal title={detail?.name || initialTitle || tr.tabs.classes} onClose={onClose} size="lg">
      {detailQ.isLoading ? (
        <Skeleton lines={4} />
      ) : detailQ.error ? (
        <AppError error={detailQ.error} onRetry={() => detailQ.refetch()} />
      ) : detail ? (
        <div className="stack">
          <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8, alignItems: 'center', fontSize: 12 }}>
            <Badge tone="brand">{detail.levelCode || detail.courseTitle}</Badge>
            <span className="xtag">{tr.pinnedCurriculum(detail.curriculumVersion, detail.steps.length)}</span>
            {detail.teacherName && <span className="muted">{a.teacher}: {detail.teacherName}</span>}
          </div>
          <Segmented value={tab} onChange={setTab} options={[
            { value: 'people', label: a.tabPeople },
            { value: 'sessions', label: `${tr.tabSessions} (${detail.sessionCount})` },
          ]} />
          {tab === 'people'
            ? <ClassPeople detail={detail} readOnly={readOnly} />
            : <ClassSessionsAndAttendance detail={detail} readOnly={readOnly} />}
        </div>
      ) : null}
    </Modal>
  );
}

/* ───────────── Tab 1: Roster, Direct Enroll, Transfer & Bulk Pacing ───────────── */

function ClassPeople({ detail, readOnly }: { detail: AdminTrainingClassDetail; readOnly: boolean }) {
  const a = useAppT();
  const tr = useTrainingT();
  const { lang } = useT();
  const toast = useToast();
  const qc = useQueryClient();

  const [showEnroll, setShowEnroll] = useState(false);
  const [transferStudent, setTransferStudent] = useState<TrainingEnrollment | null>(null);
  const [bulkStepId, setBulkStepId] = useState('');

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
    onSuccess: () => { invalidateRoster(); toast(tr.enrollUpdated); },
    onError: (e) => toast(e instanceof Error ? e.message : String(e), 'error'),
  });

  const patchProgress = useMutation({
    mutationFn: ({ studentId, lastCompletedStepId }: { studentId: string; lastCompletedStepId: string | null }) =>
      api.patch(`/api/app/training/classes/${detail.id}/students/${studentId}/progress`, { lastCompletedStepId }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['training', 'roster', detail.id] });
      toast(tr.progressSaved);
    },
    onError: (e) => toast(e instanceof Error ? e.message : String(e), 'error'),
  });

  const bulkProgress = useMutation({
    mutationFn: (lastCompletedStepId: string | null) =>
      api.patch<BulkProgressResult>(`/api/app/training/classes/${detail.id}/progress`, { lastCompletedStepId }),
    onSuccess: (res) => {
      qc.invalidateQueries({ queryKey: ['training', 'roster', detail.id] });
      toast(tr.bulkPacingSaved(res.updatedCount));
    },
    onError: (e) => toast(e instanceof Error ? e.message : String(e), 'error'),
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
          <span className="muted" style={{ fontSize: 12 }}>{tr.bulkPacingLabel}</span>
          <select
            className="input"
            style={{ flex: 1, minWidth: 180, height: 32, padding: '0 8px' }}
            value={bulkStepId}
            disabled={busy}
            onChange={(e) => setBulkStepId(e.target.value)}>
            <option value="">{tr.chapterNone}</option>
            {steps.map((s) => (
              <option key={s.id} value={s.id}>{s.stepOrder}. {s.title}</option>
            ))}
          </select>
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
                        <button type="button" className="btn btn-primary btn-sm" disabled={busy}
                          onClick={() => patchEnroll.mutate({ studentId: e.accountId, body: { status: 'active' } })}>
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
                      </>
                    )}
                  </span>
                )}
                {canEditProgress ? (
                  <label className="att-reason" style={{ display: 'flex', alignItems: 'center', gap: 8, fontSize: 12 }}>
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
                  <span className="att-reason muted" style={{ fontSize: 12 }}>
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
  const { t } = useT();
  const toast = useToast();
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
    onError: (e) => toast(e instanceof Error ? e.message : String(e), 'error'),
  });

  const items = studentsQ.data?.items || [];

  return (
    <div style={{ border: '1px solid var(--border)', borderRadius: 10, padding: 12, display: 'flex', flexDirection: 'column', gap: 10 }}>
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
        <b style={{ fontSize: 13 }}>{tr.addStudent}</b>
        <button type="button" className="btn btn-ghost btn-sm" onClick={onClose} aria-label={t.close}><X size={14} /></button>
      </div>
      <input
        className="input"
        placeholder={tr.searchStudentPh}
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
    </div>
  );
}

function TransferStudentPanel({ detail, student, onClose, onTransferred }: {
  detail: AdminTrainingClassDetail; student: TrainingEnrollment; onClose: () => void; onTransferred: (targetClassId: string) => void;
}) {
  const tr = useTrainingT();
  const a = useAppT();
  const { t } = useT();
  const toast = useToast();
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
    mutationFn: () => api.post<TrainingEnrollment>(`/api/app/training/classes/${detail.id}/enrollments/${student.accountId}/transfer`, {
      targetClassId: targetId,
      note: note.trim(),
    }),
    onSuccess: () => { toast(tr.transferredOk); onTransferred(targetId); },
    onError: (e) => toast(e instanceof Error ? e.message : String(e), 'error'),
  });

  const targetClass = candidates.find((c) => c.id === targetId);

  return (
    <div style={{ border: '1px solid var(--border)', borderRadius: 10, padding: 12, display: 'flex', flexDirection: 'column', gap: 10 }}>
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
        <b style={{ fontSize: 13 }}>{tr.transferTitle(student.fullName)}</b>
        <button type="button" className="btn btn-ghost btn-sm" onClick={onClose} aria-label={t.close}><X size={14} /></button>
      </div>
      {sameCourseQ.isLoading ? <Skeleton lines={2} /> : sameCourseQ.error ? (
        <AppError error={sameCourseQ.error} onRetry={() => sameCourseQ.refetch()} />
      ) : candidates.length === 0 ? (
        <p className="muted small">{tr.transferNone}</p>
      ) : (
        <>
          <label className="form-row">
            <span className="form-label">{tr.transferTarget} *</span>
            <select className="input" value={targetId} onChange={(e) => setTargetId(e.target.value)}>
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
            <input className="input" value={note} onChange={(e) => setNote(e.target.value)} />
          </label>
          <div className="row-actions" style={{ justifyContent: 'flex-end' }}>
            <button type="button" className="btn btn-sm" onClick={onClose}>{a.cancel}</button>
            <button
              type="button"
              className="btn btn-primary btn-sm"
              disabled={!targetId || transfer.isPending}
              onClick={() => {
                if (targetClass && window.confirm(tr.transferConfirm(student.fullName, targetClass.name))) {
                  transfer.mutate();
                }
              }}>
              <ArrowRightLeft size={13} /> {tr.transferSubmit}
            </button>
          </div>
        </>
      )}
    </div>
  );
}

/* ───────────── Tab 2: Unified Expandable Sessions & Inline Attendance ───────────── */

function ClassSessionsAndAttendance({ detail, readOnly }: { detail: AdminTrainingClassDetail; readOnly: boolean }) {
  const a = useAppT();
  const tr = useTrainingT();
  const { lang } = useT();
  const toast = useToast();
  const qc = useQueryClient();

  const [panel, setPanel] = useState<'none' | 'generate' | 'create' | { edit: ClassSessionItem }>('none');
  const [expandedId, setExpandedId] = useState<string | null>(null);

  const q = useQuery({
    queryKey: ['training', 'sessions', detail.id],
    queryFn: () => api.get<Page<ClassSessionItem>>(`/api/app/training/classes/${detail.id}/sessions`),
  });
  const teachers = useQuery({
    queryKey: ['training', 'teachers'],
    queryFn: () => api.get<Page<TrainingTeacher>>('/api/app/training/teachers'),
  });

  const invalidateSessions = () => {
    qc.invalidateQueries({ queryKey: ['training', 'sessions', detail.id] });
    qc.invalidateQueries({ queryKey: ['training', 'class', detail.id] });
    qc.invalidateQueries({ queryKey: ['training', 'classes'] });
  };

  const delMut = useMutation({
    mutationFn: (id: string) => api.del(`/api/app/training/sessions/${id}`),
    onSuccess: (_, id) => {
      if (expandedId === id) setExpandedId(null);
      invalidateSessions();
      toast(tr.sessionDeleted);
    },
    onError: (e) => toast(e instanceof Error ? e.message : String(e), 'error'),
  });

  const items = q.data?.items || [];
  const fmtRange = (s: ClassSessionItem) => {
    const start = new Date(s.startsAt);
    const end = new Date(s.endsAt);
    const datePart = start.toLocaleDateString(lang, { month: 'short', day: 'numeric', weekday: 'short' });
    const t1 = start.toLocaleTimeString(lang, { hour: '2-digit', minute: '2-digit', hour12: false });
    const t2 = end.toLocaleTimeString(lang, { hour: '2-digit', minute: '2-digit', hour12: false });
    return `${datePart} · ${t1}–${t2}`;
  };

  return (
    <div className="stack">
      {!readOnly && (
        <div className="row-actions" style={{ justifyContent: 'flex-end', flexWrap: 'wrap' }}>
          <button type="button" className="btn btn-sm" onClick={() => setPanel(panel === 'create' ? 'none' : 'create')}>
            <CalendarPlus size={14} /> {tr.addSession}
          </button>
          <button type="button" className="btn btn-primary btn-sm" onClick={() => setPanel(panel === 'generate' ? 'none' : 'generate')}>
            <Repeat size={14} /> {tr.generateSessions}
          </button>
        </div>
      )}

      {panel === 'generate' && (
        <GenerateSessionsPanel
          detail={detail}
          teachers={teachers.data?.items || []}
          onClose={() => setPanel('none')}
          onDone={() => { invalidateSessions(); setPanel('none'); }}
        />
      )}
      {panel === 'create' && (
        <SessionFormPanel
          detail={detail}
          session={null}
          teachers={teachers.data?.items || []}
          onClose={() => setPanel('none')}
          onSaved={() => { invalidateSessions(); setPanel('none'); }}
        />
      )}
      {typeof panel === 'object' && 'edit' in panel && (
        <SessionFormPanel
          key={panel.edit.id}
          detail={detail}
          session={panel.edit}
          teachers={teachers.data?.items || []}
          onClose={() => setPanel('none')}
          onSaved={() => { invalidateSessions(); setPanel('none'); }}
        />
      )}

      {q.isLoading ? <Skeleton lines={3} /> : q.error ? <AppError error={q.error} onRetry={() => q.refetch()} /> : items.length === 0 ? (
        <Callout tone="info">{tr.noSessions}</Callout>
      ) : (
        <div className="tr-sessions">
          {items.map((s) => {
            const isOpen = expandedId === s.id;
            return (
              <section key={s.id} className={`tr-session ${isOpen ? 'tr-session-open' : ''}`}>
                <div className="tr-session-head">
                  <button
                    type="button"
                    className="tr-session-toggle"
                    aria-expanded={isOpen}
                    onClick={() => setExpandedId(isOpen ? null : s.id)}>
                    <span className="att-who" style={{ gap: 3, flex: 1, minWidth: 0 }}>
                      <span style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                        <b>{s.title}</b>
                        <Badge tone={SESSION_TONE[s.status] || 'neutral'}>{tr.sessionStatus[s.status] || s.status}</Badge>
                        {s.attendanceCount > 0 ? (
                          <Badge tone="success">{tr.hasAttendanceHint(s.attendanceCount)}</Badge>
                        ) : (
                          <span className="xtag">{a.unmarked}</span>
                        )}
                      </span>
                      <small className="muted">
                        {[fmtRange(s), s.teacherName, s.locationOrLink].filter(Boolean).join(' · ')}
                      </small>
                    </span>
                    <ChevronDown size={16} className="tr-session-chev" />
                  </button>
                  {!readOnly && (
                    <span className="row-actions" style={{ flexShrink: 0 }}>
                      <button type="button" className="btn btn-ghost btn-sm" onClick={() => setPanel({ edit: s })} aria-label={a.edit}>
                        <Pencil size={13} />
                      </button>
                      <button
                        type="button"
                        className="btn btn-ghost btn-sm"
                        disabled={s.attendanceCount > 0 || delMut.isPending}
                        aria-label={tr.removeStep}
                        title={s.attendanceCount > 0 ? tr.hasAttendanceHint(s.attendanceCount) : tr.removeStep}
                        onClick={() => { if (window.confirm(tr.deleteSessionConfirm(s.title))) delMut.mutate(s.id); }}>
                        <Trash2 size={13} />
                      </button>
                    </span>
                  )}
                </div>
                {isOpen && (
                  <SessionAttendanceBody
                    session={s}
                    readOnly={readOnly || s.status === 'cancelled'}
                    onSaved={invalidateSessions}
                  />
                )}
              </section>
            );
          })}
        </div>
      )}
    </div>
  );
}

function SessionAttendanceBody({ session, readOnly, onSaved }: {
  session: ClassSessionItem; readOnly: boolean; onSaved: () => void;
}) {
  const a = useAppT();
  const tr = useTrainingT();
  const toast = useToast();
  const qc = useQueryClient();
  const key = ['training', 'session-attendance', session.id];

  const q = useQuery({
    queryKey: key,
    queryFn: () => api.get<SessionAttendance>(`/api/app/training/sessions/${session.id}/attendance`),
  });
  const [draft, setDraft] = useState<Record<string, { mark: AttendanceMark; reason: string }>>({});

  const items = q.data?.items || [];
  const baseOf = (id: string) => items.find((x) => x.accountId === id);
  const markOf = (id: string) => draft[id]?.mark ?? baseOf(id)?.mark ?? null;
  const reasonOf = (id: string) => draft[id]?.reason ?? baseOf(id)?.reason ?? '';
  const set = (id: string, patch: Partial<{ mark: AttendanceMark; reason: string }>) =>
    setDraft((d) => {
      const prev = d[id];
      const base = baseOf(id);
      return {
        ...d,
        [id]: {
          mark: patch.mark ?? prev?.mark ?? base?.mark ?? 'present',
          reason: patch.reason ?? prev?.reason ?? base?.reason ?? '',
        },
      };
    });
  const markAllPresent = () =>
    setDraft((d) => {
      const next = { ...d };
      for (const x of items) {
        if (!next[x.accountId]?.mark && !x.mark) {
          next[x.accountId] = { mark: 'present', reason: '' };
        }
      }
      return next;
    });

  const save = useMutation({
    mutationFn: () => api.put<SessionAttendance>(`/api/app/training/sessions/${session.id}/attendance`, {
      marks: Object.entries(draft).map(([accountId, x]) => ({
        accountId,
        mark: x.mark,
        reason: x.mark === 'present' ? null : x.reason || null,
      })),
    }),
    onSuccess: (d) => {
      qc.setQueryData(key, d);
      qc.invalidateQueries({ queryKey: ['training', 'session-attendance'] });
      setDraft({});
      onSaved();
      toast(a.attendanceSaved);
    },
    onError: (e) => toast(e instanceof Error ? e.message : String(e), 'error'),
  });

  const came = items.filter((x) => ['present', 'late'].includes(markOf(x.accountId) || '')).length;

  return (
    <div className="tr-session-body">
      {session.status === 'cancelled' && <Callout tone="info">{tr.cancelledSessionAtt}</Callout>}
      {q.isLoading ? <Skeleton lines={3} /> : q.error ? <AppError error={q.error} onRetry={() => q.refetch()} /> : items.length === 0 ? (
        <p className="muted small" style={{ margin: 0 }}>{a.nobodyYet}</p>
      ) : (
        <>
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8, flexWrap: 'wrap' }}>
            <span className="muted small">{a.tabAttendance}: <b>{came}/{items.length}</b></span>
            {!readOnly && (
              <button type="button" className="btn btn-ghost btn-sm" onClick={markAllPresent}>
                {a.allPresent}
              </button>
            )}
          </div>
          <ul className="att-list">
            {items.map((x) => {
              const m = markOf(x.accountId);
              const low = x.rate !== null && x.rate < LOW_RATE;
              return (
                <li key={x.accountId} className="att-row">
                  <span className="att-who">
                    <b>{x.fullName}</b>
                    {x.rate !== null && <small className={low ? 'text-danger' : 'muted'} title={low ? a.lowRate : undefined}>{a.rate(Math.round(x.rate * 100))}</small>}
                  </span>
                  <span className="att-marks" role="group" aria-label={x.fullName}>
                    {MARKS.map((k) => (
                      <button key={k} type="button" disabled={readOnly} className={`chip att-${k} ${m === k ? 'chip-on' : ''}`} aria-pressed={m === k} onClick={() => set(x.accountId, { mark: k })}>
                        {a.marks[k]}
                      </button>
                    ))}
                  </span>
                  {m && m !== 'present' && (
                    <input className="input att-reason" disabled={readOnly} value={reasonOf(x.accountId)} placeholder={a.reasonPh} aria-label={a.reason}
                      onChange={(e) => set(x.accountId, { reason: e.target.value })} />
                  )}
                </li>
              );
            })}
          </ul>
          {!readOnly && Object.keys(draft).length > 0 && (
            <div className="row-actions att-save">
              <button type="button" className="btn btn-ghost" onClick={() => setDraft({})}>{a.cancel}</button>
              <button type="button" className="btn btn-primary" disabled={save.isPending} onClick={() => save.mutate()}>{a.saveAttendance}</button>
            </div>
          )}
        </>
      )}
    </div>
  );
}

function GenerateSessionsPanel({ detail, teachers, onClose, onDone }: {
  detail: AdminTrainingClassDetail; teachers: TrainingTeacher[]; onClose: () => void; onDone: () => void;
}) {
  const tr = useTrainingT();
  const a = useAppT();
  const { t } = useT();
  const toast = useToast();
  const defaultLoc = typeof detail.schedule?.location === 'string' ? detail.schedule.location : '';
  const defaultDays = detail.scheduleType?.code === '5day' ? [1, 2, 3, 4, 5] : detail.scheduleType?.code === 'evening' ? [1, 2, 3, 4] : [1, 3, 5];

  const [startDate, setStartDate] = useState(detail.startsOn || todayYmd());
  const [weekdays, setWeekdays] = useState<number[]>(defaultDays);
  const [startTime, setStartTime] = useState(detail.scheduleType?.code === 'evening' ? '18:30' : '10:00');
  const [endTime, setEndTime] = useState(detail.scheduleType?.code === 'evening' ? '20:30' : '12:00');
  const [count, setCount] = useState('12');
  const [locationOrLink, setLocationOrLink] = useState(defaultLoc);
  const [titlePrefix, setTitlePrefix] = useState('');
  const [teacherId, setTeacherId] = useState(detail.teacherId || '');

  const toggleDay = (d: number) =>
    setWeekdays((cur) => (cur.includes(d) ? cur.filter((x) => x !== d) : [...cur, d].sort((x, y) => x - y)));

  const parsedCount = Number(count);
  const canGenerate = Boolean(
    startDate && weekdays.length > 0 && startTime && endTime && endTime > startTime
    && Number.isInteger(parsedCount) && parsedCount >= 1 && parsedCount <= 60,
  );

  const gen = useMutation({
    mutationFn: () => api.post<{ created: number; skipped: number }>(`/api/app/training/classes/${detail.id}/sessions/generate`, {
      startDate,
      weekdays,
      startTime,
      endTime,
      count: parsedCount,
      locationOrLink: locationOrLink.trim(),
      titlePrefix: titlePrefix.trim(),
      ...(teacherId ? { teacherId } : {}),
    }),
    onSuccess: (res) => { toast(tr.genResult(res.created, res.skipped)); onDone(); },
    onError: (e) => toast(e instanceof Error ? e.message : String(e), 'error'),
  });

  return (
    <div style={{ border: '1px solid var(--border)', borderRadius: 10, padding: 12, display: 'flex', flexDirection: 'column', gap: 10 }}>
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
        <b style={{ fontSize: 13 }}>{tr.generateSessions}</b>
        <button type="button" className="btn btn-ghost btn-sm" onClick={onClose} aria-label={t.close}><X size={14} /></button>
      </div>
      <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr 1fr 1fr', gap: 8 }}>
        <label className="form-row"><span className="form-label">{tr.genStartDate}</span>
          <input className="input" type="date" value={startDate} onChange={(e) => setStartDate(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{tr.genStartTime}</span>
          <input className="input" type="time" value={startTime} onChange={(e) => setStartTime(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{tr.genEndTime}</span>
          <input className="input" type="time" value={endTime} onChange={(e) => setEndTime(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{tr.genCount}</span>
          <input className="input" type="number" min={1} max={60} value={count} onChange={(e) => setCount(e.target.value)} /></label>
      </div>
      <div className="form-row">
        <span className="form-label">{tr.genWeekdays}</span>
        <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
          {tr.weekdays.map((wd) => (
            <button
              key={wd.value}
              type="button"
              className={`chip ${weekdays.includes(wd.value) ? 'chip-on' : ''}`}
              aria-pressed={weekdays.includes(wd.value)}
              onClick={() => toggleDay(wd.value)}>
              {wd.label}
            </button>
          ))}
        </div>
      </div>
      <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr 1fr', gap: 8 }}>
        <label className="form-row"><span className="form-label">{tr.sessionLocation}</span>
          <input className="input" value={locationOrLink} placeholder={tr.scheduleLocationPh} onChange={(e) => setLocationOrLink(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{tr.genPrefix}</span>
          <input className="input" value={titlePrefix} placeholder={tr.genPrefixPh} onChange={(e) => setTitlePrefix(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{tr.teacher}</span>
          <select className="input" value={teacherId} onChange={(e) => setTeacherId(e.target.value)}>
            <option value="">{tr.teacherNone}</option>
            {detail.teacherId && !teachers.some((t) => t.id === detail.teacherId) && (
              <option value={detail.teacherId}>{detail.teacherName || detail.teacherId}</option>
            )}
            {teachers.map((t) => <option key={t.id} value={t.id}>{t.fullName}</option>)}
          </select></label>
      </div>
      <div className="row-actions" style={{ justifyContent: 'flex-end' }}>
        <button type="button" className="btn btn-sm" onClick={onClose}>{a.cancel}</button>
        <button type="button" className="btn btn-primary btn-sm" disabled={!canGenerate || gen.isPending} onClick={() => gen.mutate()}>
          <Plus size={13} /> {tr.genSubmit}
        </button>
      </div>
    </div>
  );
}

function SessionFormPanel({ detail, session, teachers, onClose, onSaved }: {
  detail: AdminTrainingClassDetail; session: ClassSessionItem | null; teachers: TrainingTeacher[]; onClose: () => void; onSaved: () => void;
}) {
  const tr = useTrainingT();
  const a = useAppT();
  const { t } = useT();
  const toast = useToast();
  const defaultLoc = typeof detail.schedule?.location === 'string' ? detail.schedule.location : '';

  const [title, setTitle] = useState(session?.title || '');
  const [startsAt, setStartsAt] = useState(session ? toLocalInput(session.startsAt) : `${todayYmd()}T18:30`);
  const [endsAt, setEndsAt] = useState(session ? toLocalInput(session.endsAt) : `${todayYmd()}T20:30`);
  const [locationOrLink, setLocationOrLink] = useState(session ? session.locationOrLink : defaultLoc);
  const [teacherId, setTeacherId] = useState(session?.teacherId || detail.teacherId || '');
  const [status, setStatus] = useState<string>(session?.status || 'scheduled');

  const startMs = Date.parse(startsAt);
  const endMs = Date.parse(endsAt);
  const validRange = !Number.isNaN(startMs) && !Number.isNaN(endMs) && endMs > startMs;

  const save = useMutation({
    mutationFn: () => {
      const body: Record<string, unknown> = {
        title: title.trim(),
        startsAt: new Date(startMs).toISOString(),
        endsAt: new Date(endMs).toISOString(),
        locationOrLink: locationOrLink.trim(),
        status,
        ...(teacherId ? { teacherId } : {}),
      };
      return session
        ? api.patch<ClassSessionItem>(`/api/app/training/sessions/${session.id}`, body)
        : api.post<ClassSessionItem>(`/api/app/training/classes/${detail.id}/sessions`, body);
    },
    onSuccess: () => { toast(tr.sessionSaved); onSaved(); },
    onError: (e) => toast(e instanceof Error ? e.message : String(e), 'error'),
  });

  return (
    <div style={{ border: '1px solid var(--border)', borderRadius: 10, padding: 12, display: 'flex', flexDirection: 'column', gap: 10 }}>
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
        <b style={{ fontSize: 13 }}>{session ? a.edit : tr.addSession}</b>
        <button type="button" className="btn btn-ghost btn-sm" onClick={onClose} aria-label={t.close}><X size={14} /></button>
      </div>
      <div style={{ display: 'grid', gridTemplateColumns: '2fr 1fr', gap: 8 }}>
        <label className="form-row"><span className="form-label">{tr.sessionTitle}</span>
          <input className="input" value={title} placeholder={tr.sessionTitlePh} onChange={(e) => setTitle(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{tr.status}</span>
          <select className="input" value={status} onChange={(e) => setStatus(e.target.value)}>
            {(['scheduled', 'in_progress', 'completed', 'cancelled'] as const).map((s) => (
              <option key={s} value={s}>{tr.sessionStatus[s]}</option>
            ))}
          </select></label>
      </div>
      <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 8 }}>
        <label className="form-row"><span className="form-label">{tr.sessionStarts} *</span>
          <input className="input" type="datetime-local" value={startsAt} onChange={(e) => setStartsAt(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{tr.sessionEnds} *</span>
          <input className="input" type="datetime-local" value={endsAt} onChange={(e) => setEndsAt(e.target.value)} /></label>
      </div>
      <div style={{ display: 'grid', gridTemplateColumns: '2fr 1fr', gap: 8 }}>
        <label className="form-row"><span className="form-label">{tr.sessionLocation}</span>
          <input className="input" value={locationOrLink} placeholder={tr.scheduleLocationPh} onChange={(e) => setLocationOrLink(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{tr.teacher}</span>
          <select className="input" value={teacherId} onChange={(e) => setTeacherId(e.target.value)}>
            {!session && <option value="">{tr.teacherNone}</option>}
            {session?.teacherId && !teachers.some((t) => t.id === session.teacherId) && (
              <option value={session.teacherId}>{session.teacherName}</option>
            )}
            {!session && detail.teacherId && !teachers.some((t) => t.id === detail.teacherId) && (
              <option value={detail.teacherId}>{detail.teacherName || detail.teacherId}</option>
            )}
            {teachers.map((t) => <option key={t.id} value={t.id}>{t.fullName}</option>)}
          </select></label>
      </div>
      <div className="row-actions" style={{ justifyContent: 'flex-end' }}>
        <button type="button" className="btn btn-sm" onClick={onClose}>{a.cancel}</button>
        <button type="button" className="btn btn-primary btn-sm" disabled={!validRange || save.isPending} onClick={() => save.mutate()}>
          {a.save}
        </button>
      </div>
    </div>
  );
}
