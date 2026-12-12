// Top-level Сургалт (/training) workspace for teachers (surgalt staff), managers, and admins.
// Teachers run daily operations (assessments, class roster activation/grading, chapter progress, daily attendance);
// surgalt managers and admins also manage dynamic courses, classes, and schedule types.
import { useEffect, useState } from 'react';
import { NavLink, Navigate, Route, Routes } from 'react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  Archive, ArrowRight, Calendar, CalendarClock, Check, ChevronDown, ClipboardCheck, ExternalLink, GraduationCap, Pencil, Plus, SlidersHorizontal, X,
} from 'lucide-react';
import { api, qs } from '../api';
import { useAppT } from '../appText';
import { useTrainingT } from '../trainingText';
import { useT } from '../i18n';
import { shortDate, type Me } from '../lib';
import { Badge, Callout, EmptyState, ErrorBox, Modal, PageHeader, Progress, Segmented, Skeleton, useToast } from '../components/ui';
import { AppError, useAppAccess } from '../components/AppPanel';
import type {
  AttendanceDay, AttendanceMark, Page, PlacementAssessment,
  TrainingClass, TrainingCourse, TrainingDetail, TrainingEnrollment, TrainingOverview, TrainingScheduleType, TrainingTeacher,
} from '../../shared/appapi';

const CLASS_TONE: Record<string, 'success' | 'warning' | 'brand' | 'neutral' | 'danger'> = {
  open: 'success', full: 'warning', in_progress: 'brand', completed: 'neutral', cancelled: 'danger',
};
const ENROLL_TONE: Record<string, 'success' | 'warning' | 'brand' | 'neutral' | 'danger'> = {
  active: 'success', pending: 'warning', paused: 'neutral', completed: 'brand', failed: 'danger', withdrawn: 'neutral', rejected: 'danger', cancelled: 'neutral',
};
const ASSESS_TONE: Record<string, 'success' | 'warning' | 'brand' | 'neutral' | 'danger'> = {
  requested: 'warning', scheduled: 'brand', completed: 'success', cancelled: 'neutral',
};
const LOW_RATE = 0.8;
const MARKS: AttendanceMark[] = ['present', 'late', 'absent', 'excused'];
const todayYmd = () => {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
};
const toLocalInput = (iso: string | null) => {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
};

export function useOpenAssessments(enabled: boolean) {
  return useQuery({
    queryKey: ['training', 'assessments', 'open'],
    enabled,
    refetchInterval: 60_000,
    queryFn: () => api.get<Page<PlacementAssessment>>('/api/app/training/assessments?status=open'),
  });
}

export function TrainingScreen({ me }: { me: Me }) {
  const tr = useTrainingT();
  const access = useAppAccess();
  const openAssess = useOpenAssessments(!!access.data?.training);
  if (access.isLoading) return <div className="page"><Skeleton lines={4} /></div>;
  if (access.error) return <div className="page"><ErrorBox error={access.error} /></div>;
  if (!access.data?.training) {
    return (
      <div className="page">
        <EmptyState icon={<GraduationCap size={24} />} title={tr.forbiddenTitle}>{tr.forbiddenBody}</EmptyState>
      </div>
    );
  }
  const canManage = me.persona.role === 'admin' || (me.persona.role === 'manager' && me.persona.teams.includes('surgalt'));
  const readOnly = me.actual.appRole === 'viewer';
  const openCount = openAssess.data?.items.length || 0;

  return (
    <div className="page">
      <PageHeader title={tr.title} subtitle={tr.sub} />
      {readOnly && <Callout tone="info">{tr.readOnly}</Callout>}
      <nav className="tabs tabs-nav" aria-label={tr.title}>
        <NavLink to="/training/courses"><GraduationCap size={15} /> {tr.tabs.courses}</NavLink>
        <NavLink to="/training/assessments">
          <ClipboardCheck size={15} /> {tr.tabs.assessments}
          {openCount > 0 && <span className="xtab-badge">{openCount}</span>}
        </NavLink>
        {canManage && <NavLink to="/training/schedules"><SlidersHorizontal size={15} /> {tr.tabs.schedules}</NavLink>}
      </nav>
      <Routes>
        <Route index element={<Navigate to="/training/courses" replace />} />
        <Route path="courses" element={<CoursesTab canManage={canManage && !readOnly} readOnly={readOnly} />} />
        <Route path="assessments" element={<AssessmentsTab readOnly={readOnly} />} />
        {canManage && <Route path="schedules" element={<SchedulesTab readOnly={readOnly} />} />}
        <Route path="*" element={<Navigate to="/training/courses" replace />} />
      </Routes>
    </div>
  );
}

/* ───────────── Tab 1: Courses & Classes ───────────── */

function CoursesTab({ canManage, readOnly }: { canManage: boolean; readOnly: boolean }) {
  const a = useAppT();
  const tr = useTrainingT();
  const list = useQuery({ queryKey: ['training', 'courses'], queryFn: () => api.get<TrainingOverview>('/api/app/training/courses') });
  const [open, setOpen] = useState<string | null>(null);
  const [courseModal, setCourseModal] = useState<TrainingCourse | 'new' | null>(null);
  const [addClassCourse, setAddClassCourse] = useState<TrainingCourse | null>(null);

  if (list.isLoading) return <Skeleton lines={4} />;
  if (list.error) return <AppError error={list.error} onRetry={() => list.refetch()} />;
  const items = list.data!.items;
  const byId = new Map(items.map((c) => [c.id, c]));

  return (
    <div className="stack">
      <div className="xbar">
        <p className="xbar-text">{a.intro.training}</p>
        {canManage && (
          <button className="btn btn-primary" onClick={() => setCourseModal('new')}>
            <Plus size={16} /> {tr.newCourse}
          </button>
        )}
      </div>
      {items.length === 0 ? (
        <EmptyState
          icon={<GraduationCap size={22} />}
          title={a.noCourses}
          action={canManage ? <button className="btn btn-primary" onClick={() => setCourseModal('new')}><Plus size={16} /> {tr.newCourse}</button> : undefined}
        />
      ) : (
        <div className="xcourses">
          {items.map((c) => {
            const on = open === c.id;
            const next = c.nextCourseId ? byId.get(c.nextCourseId) : undefined;
            return (
              <section key={c.id} className={`xcourse ${on ? 'xcourse-open' : ''}`}>
                <div className="xcourse-head" style={{ cursor: 'default' }}>
                  <button
                    type="button"
                    style={{ display: 'flex', alignItems: 'center', gap: 14, flex: 1, minWidth: 0, border: 0, background: 'none', font: 'inherit', color: 'inherit', textAlign: 'left', cursor: 'pointer', padding: 0 }}
                    aria-expanded={on}
                    onClick={() => setOpen(on ? null : c.id)}>
                    <span className="xcourse-level">{c.levelCode || c.level || '–'}</span>
                    <span className="xrow-text">
                      <span className="xrow-name">{c.title}</span>
                      {c.description && <span className="xpost-summary">{c.description}</span>}
                      <span className="xrow-sub">
                        {!c.active && <Badge tone="neutral">{tr.hidden}</Badge>}
                        {c.mode && <span className="xtag">{a.modes[c.mode] || c.mode}</span>}
                        {next && <span className="xtag"><ArrowRight size={11} /> {next.levelCode || next.title}</span>}
                        <Badge tone={c.openClassCount ? 'success' : 'neutral'}>{a.openClasses(c.openClassCount)}</Badge>
                      </span>
                    </span>
                    <span className="xcourse-cta">{on ? a.x.hideClasses : a.x.showClasses} <ChevronDown size={15} className="xrow-chev" /></span>
                  </button>
                  {canManage && (
                    <span className="row-actions" style={{ flexShrink: 0 }}>
                      <button type="button" className="btn btn-ghost btn-sm" onClick={() => setCourseModal(c)} title={tr.editCourse}>
                        <Pencil size={14} /> {a.edit}
                      </button>
                      <button type="button" className="btn btn-sm" onClick={() => setAddClassCourse(c)}>
                        <Plus size={14} /> {tr.addClass}
                      </button>
                    </span>
                  )}
                </div>
                {on && <CourseClasses courseId={c.id} canManage={canManage} readOnly={readOnly} />}
              </section>
            );
          })}
        </div>
      )}
      {courseModal && (
        <CourseModal
          course={courseModal === 'new' ? null : courseModal}
          courses={items}
          onClose={() => setCourseModal(null)}
        />
      )}
      {addClassCourse && (
        <ClassModal courseId={addClassCourse.id} cls={null} onClose={() => setAddClassCourse(null)} />
      )}
    </div>
  );
}

function CourseClasses({ courseId, canManage, readOnly }: { courseId: string; canManage: boolean; readOnly: boolean }) {
  const a = useAppT();
  const tr = useTrainingT();
  const { lang } = useT();
  const q = useQuery({ queryKey: ['training', 'course', courseId], queryFn: () => api.get<TrainingDetail>(`/api/app/training/courses/${courseId}`) });
  const [clsId, setClsId] = useState<string | null>(null);
  const [editCls, setEditCls] = useState<TrainingClass | null>(null);

  if (q.isLoading) return <div className="app-classes"><Skeleton lines={2} /></div>;
  if (q.error) return <div className="app-classes"><AppError error={q.error} onRetry={() => q.refetch()} /></div>;
  const detail = q.data!;
  const classes = detail.classes;
  const cls = clsId ? classes.find((k) => k.id === clsId) ?? null : null;

  return (
    <div className="app-classes">
      {classes.length === 0 ? <p className="muted small">{a.noClasses}</p> : classes.map((k) => (
        <div key={k.id} style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
          <button className="app-class" style={{ flex: 1 }} onClick={() => setClsId(k.id)}>
            <span className="app-class-main">
              <b>{k.name}</b>
              <small className="muted">
                {[
                  k.scheduleType?.label,
                  k.teacherName && `${a.teacher}: ${k.teacherName}`,
                  k.startsOn && `${a.starts} ${shortDate(k.startsOn, lang)}`,
                ].filter(Boolean).join(' · ')}
              </small>
            </span>
            <span className="app-class-seats">
              {k.seats ? <Progress value={k.seatsTaken} total={k.seats} tone={k.seatsTaken >= k.seats ? 'warning' : 'brand'} label={a.seatsOf(k.seatsTaken, k.seats)} /> : null}
              <small>{a.seatsOf(k.seatsTaken, k.seats)}</small>
            </span>
            <Badge tone={CLASS_TONE[k.status] || 'neutral'}>{a.classStatus[k.status] || k.status}</Badge>
          </button>
          {canManage && (
            <button type="button" className="btn btn-ghost btn-sm" onClick={() => setEditCls(k)} aria-label={tr.editClass}>
              <Pencil size={14} />
            </button>
          )}
        </div>
      ))}
      {cls && <ClassRoster cls={cls} steps={detail.steps} readOnly={readOnly} onClose={() => setClsId(null)} />}
      {editCls && <ClassModal courseId={courseId} cls={editCls} onClose={() => setEditCls(null)} />}
    </div>
  );
}

/** Class modal: Roster (activate/grade/chapter progress) + Live Daily Attendance. */
function ClassRoster({ cls, steps, readOnly, onClose }: { cls: TrainingClass; steps: TrainingDetail['steps']; readOnly: boolean; onClose: () => void }) {
  const a = useAppT();
  const [tab, setTab] = useState<'people' | 'attendance'>('people');
  return (
    <Modal title={cls.name} onClose={onClose} size="lg">
      <div className="stack">
        <Segmented value={tab} onChange={setTab} options={[
          { value: 'people', label: a.tabPeople },
          { value: 'attendance', label: a.tabAttendance },
        ]} />
        {tab === 'people'
          ? <ClassPeople cls={cls} steps={steps} readOnly={readOnly} />
          : <ClassAttendance cls={cls} readOnly={readOnly} />}
      </div>
    </Modal>
  );
}

function ClassPeople({ cls, steps, readOnly }: { cls: TrainingClass; steps: TrainingDetail['steps']; readOnly: boolean }) {
  const a = useAppT();
  const tr = useTrainingT();
  const { lang } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: ['training', 'roster', cls.id],
    queryFn: () => api.get<Page<TrainingEnrollment>>(`/api/app/training/classes/${cls.id}/enrollments`),
  });

  const patchEnroll = useMutation({
    mutationFn: ({ studentId, body }: { studentId: string; body: Record<string, unknown> }) =>
      api.patch<TrainingEnrollment>(`/api/app/training/classes/${cls.id}/enrollments/${studentId}`, body),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['training', 'roster', cls.id] });
      qc.invalidateQueries({ queryKey: ['training', 'attendance', cls.id] });
      qc.invalidateQueries({ queryKey: ['training', 'course', cls.courseId] });
      qc.invalidateQueries({ queryKey: ['training', 'courses'] });
      toast(tr.enrollUpdated);
    },
    onError: (e) => toast(e instanceof Error ? e.message : String(e), 'error'),
  });

  const patchProgress = useMutation({
    mutationFn: ({ studentId, lastCompletedStepId }: { studentId: string; lastCompletedStepId: string | null }) =>
      api.patch(`/api/app/training/classes/${cls.id}/students/${studentId}/progress`, { lastCompletedStepId }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['training', 'roster', cls.id] });
      toast(tr.progressSaved);
    },
    onError: (e) => toast(e instanceof Error ? e.message : String(e), 'error'),
  });

  const busy = patchEnroll.isPending || patchProgress.isPending;

  return (
    <>
      <div className="form-label">{a.whoIsIn} · {a.seatsOf(cls.seatsTaken, cls.seats)}</div>
      {q.isLoading ? <Skeleton lines={3} /> : q.error ? <AppError error={q.error} onRetry={() => q.refetch()} /> : q.data!.items.length === 0 ? (
        <p className="muted">{a.nobodyYet}</p>
      ) : (
        <ul className="att-list">
          {q.data!.items.map((e) => {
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
                          onClick={() => patchEnroll.mutate({ studentId: e.accountId, body: { status: 'paused' } })}>
                          {tr.pause}
                        </button>
                      </>
                    )}
                    {e.status === 'paused' && (
                      <button type="button" className="btn btn-primary btn-sm" disabled={busy}
                        onClick={() => patchEnroll.mutate({ studentId: e.accountId, body: { status: 'active' } })}>
                        {tr.resume}
                      </button>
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
                ) : readOnly && e.lastCompletedStepId ? (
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
    </>
  );
}

/** One day's attendance: a mark per student (optional reason when late/absent/excused), then one Save. */
function ClassAttendance({ cls, readOnly }: { cls: TrainingClass; readOnly: boolean }) {
  const a = useAppT();
  const toast = useToast();
  const qc = useQueryClient();
  const [date, setDate] = useState(todayYmd);
  const key = ['training', 'attendance', cls.id, date];
  const q = useQuery({ queryKey: key, queryFn: () => api.get<AttendanceDay>(`/api/app/training/classes/${cls.id}/attendance?${qs({ date })}`) });
  const [draft, setDraft] = useState<Record<string, { mark: AttendanceMark; reason: string }>>({});
  useEffect(() => { setDraft({}); }, [date]);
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
    mutationFn: () => {
      const targetDate = date;
      return api.put<AttendanceDay>(`/api/app/training/classes/${cls.id}/attendance`, {
        date: targetDate,
        marks: Object.entries(draft).map(([accountId, x]) => ({ accountId, mark: x.mark, reason: x.mark === 'present' ? null : x.reason || null })),
      });
    },
    onSuccess: (d) => {
      qc.setQueryData(['training', 'attendance', cls.id, d.date], d);
      if (d.date === date) setDraft({});
      toast(a.attendanceSaved);
    },
    onError: (e) => toast(e instanceof Error ? e.message : String(e), 'error'),
  });
  const came = items.filter((x) => ['present', 'late'].includes(markOf(x.accountId) || '')).length;

  return (
    <>
      <div className="att-head">
        <label className="att-date"><span>{a.day}</span><input type="date" disabled={save.isPending} value={date} max={todayYmd()} onChange={(e) => e.target.value && setDate(e.target.value)} /></label>
        {items.length > 0 && <span className="muted small">{came}/{items.length}</span>}
        {!readOnly && items.length > 0 && (
          <button type="button" className="btn btn-ghost btn-sm" onClick={markAllPresent}>
            {a.allPresent}
          </button>
        )}
      </div>
      {q.isLoading ? <Skeleton lines={4} /> : q.error ? <AppError error={q.error} onRetry={() => q.refetch()} /> : items.length === 0 ? (
        <p className="muted">{a.nobodyYet}</p>
      ) : (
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
      )}
      {!readOnly && Object.keys(draft).length > 0 && (
        <div className="row-actions att-save">
          <button className="btn btn-ghost" onClick={() => setDraft({})}>{a.cancel}</button>
          <button className="btn btn-primary" disabled={save.isPending} onClick={() => save.mutate()}>{a.saveAttendance}</button>
        </div>
      )}
    </>
  );
}

/* ───────────── Course & Class Modals (Manager / Admin) ───────────── */

function CourseModal({ course, courses, onClose }: { course: TrainingCourse | null; courses: TrainingCourse[]; onClose: () => void }) {
  const a = useAppT();
  const tr = useTrainingT();
  const toast = useToast();
  const qc = useQueryClient();
  const [levelCode, setLevelCode] = useState(course?.levelCode || '');
  const [title, setTitle] = useState(course?.title || '');
  const [level, setLevel] = useState(course?.level != null ? String(course.level) : '');
  const [sortOrder, setSortOrder] = useState(String(course?.sortOrder ?? (courses.length + 1) * 100));
  const [nextCourseId, setNextCourseId] = useState(course?.nextCourseId || '');
  const [mode, setMode] = useState<string>(course?.mode || 'hybrid');
  const [description, setDescription] = useState(course?.description || '');
  const [active, setActive] = useState(course ? course.active : true);
  const [stepsText, setStepsText] = useState('');

  const save = useMutation({
    mutationFn: () => {
      const parsedLevel = level.trim() ? Number(level) : undefined;
      const body: Record<string, unknown> = {
        levelCode: levelCode.trim(),
        title: title.trim(),
        ...(parsedLevel !== undefined && !Number.isNaN(parsedLevel) ? { level: parsedLevel } : {}),
        sortOrder: Number(sortOrder) || 0,
        nextCourseId: nextCourseId || '',
        mode,
        description: description.trim(),
        active,
      };
      if (course) {
        return api.patch<TrainingCourse>(`/api/app/training/courses/${course.id}`, body);
      }
      const steps = stepsText.split('\n').map((s) => s.trim()).filter(Boolean).map((t) => ({ title: t }));
      return api.post<TrainingCourse>('/api/app/training/courses', { ...body, ...(steps.length ? { steps } : {}) });
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['training', 'courses'] });
      if (course) qc.invalidateQueries({ queryKey: ['training', 'course', course.id] });
      toast(a.saved);
      onClose();
    },
    onError: (e) => toast(e instanceof Error ? e.message : String(e), 'error'),
  });

  const archive = useMutation({
    mutationFn: () => api.patch(`/api/app/training/courses/${course!.id}`, { archived: true }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['training', 'courses'] });
      toast(tr.archived);
      onClose();
    },
    onError: (e) => toast(e instanceof Error ? e.message : String(e), 'error'),
  });

  const busy = save.isPending || archive.isPending;

  return (
    <Modal title={course ? tr.editCourse : tr.newCourse} onClose={onClose}
      footer={
        <>
          {course && (
            <button type="button" className="btn btn-ghost" style={{ marginRight: 'auto', color: 'var(--danger)' }} disabled={busy}
              onClick={() => { if (window.confirm(tr.archiveConfirm(course.title))) archive.mutate(); }}>
              <Archive size={14} /> {tr.archiveCourse}
            </button>
          )}
          <button type="button" className="btn" onClick={onClose}>{a.cancel}</button>
          <button type="button" className="btn btn-primary" disabled={!title.trim() || busy} onClick={() => save.mutate()}>{a.save}</button>
        </>
      }>
      <div className="stack">
        <div style={{ display: 'grid', gridTemplateColumns: '1fr 2fr', gap: 10 }}>
          <label className="form-row"><span className="form-label">{tr.levelCode}</span>
            <input className="input" value={levelCode} placeholder={tr.levelCodePh} onChange={(e) => setLevelCode(e.target.value)} /></label>
          <label className="form-row"><span className="form-label">{tr.courseTitle} *</span>
            <input className="input" value={title} placeholder={tr.courseTitlePh} onChange={(e) => setTitle(e.target.value)} autoFocus /></label>
        </div>
        <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr 1fr', gap: 10 }}>
          <label className="form-row"><span className="form-label">{tr.levelNum}</span>
            <input className="input" type="number" min={1} max={12} value={level} onChange={(e) => setLevel(e.target.value)} /></label>
          <label className="form-row"><span className="form-label">{tr.sortOrder}</span>
            <input className="input" type="number" value={sortOrder} onChange={(e) => setSortOrder(e.target.value)} /></label>
          <label className="form-row"><span className="form-label">{tr.mode}</span>
            <select className="input" value={mode} onChange={(e) => setMode(e.target.value)}>
              {(['offline', 'online', 'hybrid'] as const).map((m) => <option key={m} value={m}>{a.modes[m]}</option>)}
            </select></label>
        </div>
        <label className="form-row"><span className="form-label">{tr.nextCourse}</span>
          <select className="input" value={nextCourseId} onChange={(e) => setNextCourseId(e.target.value)}>
            <option value="">{tr.nextCourseNone}</option>
            {courses.filter((c) => c.id !== course?.id).map((c) => (
              <option key={c.id} value={c.id}>{c.levelCode ? `${c.levelCode} · ${c.title}` : c.title}</option>
            ))}
          </select>
        </label>
        <label className="form-row"><span className="form-label">{tr.description}</span>
          <textarea className="input" rows={2} value={description} onChange={(e) => setDescription(e.target.value)} /></label>
        {!course && (
          <label className="form-row"><span className="form-label">{tr.initialSteps}</span>
            <textarea className="input" rows={4} value={stepsText} placeholder={tr.initialStepsPh} onChange={(e) => setStepsText(e.target.value)} /></label>
        )}
        <label style={{ display: 'flex', alignItems: 'center', gap: 8, fontSize: 13 }}>
          <input type="checkbox" checked={active} onChange={(e) => setActive(e.target.checked)} />
          <span>{tr.active}</span>
        </label>
      </div>
    </Modal>
  );
}

function ClassModal({ courseId, cls, onClose }: { courseId: string; cls: TrainingClass | null; onClose: () => void }) {
  const a = useAppT();
  const tr = useTrainingT();
  const toast = useToast();
  const qc = useQueryClient();
  const scheds = useQuery({ queryKey: ['training', 'schedules'], queryFn: () => api.get<Page<TrainingScheduleType>>('/api/app/training/schedule-types') });
  const teachers = useQuery({ queryKey: ['training', 'teachers'], queryFn: () => api.get<Page<TrainingTeacher>>('/api/app/training/teachers') });

  const [name, setName] = useState(cls?.name || '');
  const [scheduleTypeId, setScheduleTypeId] = useState(cls?.scheduleType?.id || '');
  const [teacherId, setTeacherId] = useState(cls?.teacherId || '');
  const [startsOn, setStartsOn] = useState(cls?.startsOn || '');
  const [seats, setSeats] = useState(cls ? (cls.seats != null ? String(cls.seats) : '') : '15');
  const [status, setStatus] = useState<string>(cls?.status || 'open');

  const save = useMutation({
    mutationFn: () => {
      const parsedSeats = seats.trim() ? Number(seats) : undefined;
      const body: Record<string, unknown> = {
        name: name.trim(),
        scheduleTypeId: scheduleTypeId || '',
        teacherId: teacherId || '',
        startsOn: startsOn || '',
        ...(parsedSeats !== undefined && !Number.isNaN(parsedSeats) ? { seats: parsedSeats } : {}),
        status,
      };
      return cls
        ? api.patch<TrainingClass>(`/api/app/training/classes/${cls.id}`, body)
        : api.post<TrainingClass>(`/api/app/training/courses/${courseId}/classes`, body);
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['training', 'course', courseId] });
      qc.invalidateQueries({ queryKey: ['training', 'courses'] });
      toast(a.saved);
      onClose();
    },
    onError: (e) => toast(e instanceof Error ? e.message : String(e), 'error'),
  });

  return (
    <Modal title={cls ? tr.editClass : tr.addClass} onClose={onClose}
      footer={
        <>
          <button type="button" className="btn" onClick={onClose}>{a.cancel}</button>
          <button type="button" className="btn btn-primary" disabled={!name.trim() || save.isPending} onClick={() => save.mutate()}>{a.save}</button>
        </>
      }>
      <div className="stack">
        <label className="form-row"><span className="form-label">{tr.className} *</span>
          <input className="input" value={name} placeholder={tr.classNamePh} onChange={(e) => setName(e.target.value)} autoFocus /></label>
        <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
          <label className="form-row"><span className="form-label">{tr.scheduleType}</span>
            <select className="input" value={scheduleTypeId} onChange={(e) => setScheduleTypeId(e.target.value)}>
              <option value="">{tr.scheduleNone}</option>
              {(scheds.data?.items || []).map((s) => (
                <option key={s.id} value={s.id}>{s.label}{s.comingSoon ? ` (${tr.comingSoon})` : ''}</option>
              ))}
            </select></label>
          <label className="form-row"><span className="form-label">{tr.teacher}</span>
            <select className="input" value={teacherId} onChange={(e) => setTeacherId(e.target.value)}>
              <option value="">{tr.teacherNone}</option>
              {cls?.teacherId && !(teachers.data?.items || []).some((t) => t.id === cls.teacherId) && (
                <option value={cls.teacherId}>{cls.teacherName || cls.teacherId}</option>
              )}
              {(teachers.data?.items || []).map((t) => (
                <option key={t.id} value={t.id}>{t.fullName}</option>
              ))}
            </select></label>
        </div>
        <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr 1fr', gap: 10 }}>
          <label className="form-row"><span className="form-label">{tr.startsOn}</span>
            <input className="input" type="date" value={startsOn} onChange={(e) => setStartsOn(e.target.value)} /></label>
          <label className="form-row"><span className="form-label">{tr.seats}</span>
            <input className="input" type="number" min={1} value={seats} onChange={(e) => setSeats(e.target.value)} /></label>
          <label className="form-row"><span className="form-label">{tr.status}</span>
            <select className="input" value={status} onChange={(e) => setStatus(e.target.value)}>
              {(['open', 'full', 'in_progress', 'completed', 'cancelled'] as const).map((s) => (
                <option key={s} value={s}>{a.classStatus[s] || s}</option>
              ))}
            </select></label>
        </div>
      </div>
    </Modal>
  );
}

/* ───────────── Tab 2: Placement Assessments Queue ───────────── */

function AssessmentsTab({ readOnly }: { readOnly: boolean }) {
  const tr = useTrainingT();
  const { lang } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const [filter, setFilter] = useState<'open' | '' | 'requested' | 'scheduled' | 'completed' | 'cancelled'>('open');
  const q = useQuery({
    queryKey: ['training', 'assessments', filter],
    queryFn: () => api.get<Page<PlacementAssessment>>(`/api/app/training/assessments${filter ? `?${qs({ status: filter })}` : ''}`),
  });
  const courses = useQuery({ queryKey: ['training', 'courses'], queryFn: () => api.get<TrainingOverview>('/api/app/training/courses') });
  const [modal, setModal] = useState<{ item: PlacementAssessment; mode: 'schedule' | 'complete' } | null>(null);

  const cancelMut = useMutation({
    mutationFn: (id: string) => api.patch(`/api/app/training/assessments/${id}`, { status: 'cancelled' }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['training', 'assessments'] });
      toast(tr.assessSaved);
    },
    onError: (e) => toast(e instanceof Error ? e.message : String(e), 'error'),
  });

  const filters: { value: typeof filter; label: string }[] = [
    { value: 'open', label: `${tr.assessStatus.requested} / ${tr.assessStatus.scheduled}` },
    { value: '', label: tr.all },
    { value: 'requested', label: tr.assessStatus.requested },
    { value: 'scheduled', label: tr.assessStatus.scheduled },
    { value: 'completed', label: tr.assessStatus.completed },
    { value: 'cancelled', label: tr.assessStatus.cancelled },
  ];

  const items = q.data?.items || [];

  return (
    <div className="stack">
      <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
        {filters.map((f) => (
          <button key={f.value || 'all'} type="button" className={`chip ${filter === f.value ? 'chip-on' : ''}`} onClick={() => setFilter(f.value)}>
            {f.label}
          </button>
        ))}
      </div>
      {q.isLoading ? <Skeleton lines={4} /> : q.error ? <AppError error={q.error} onRetry={() => q.refetch()} /> : items.length === 0 ? (
        <EmptyState icon={<ClipboardCheck size={22} />} title={tr.noAssessments} />
      ) : (
        <ul className="att-list">
          {items.map((x) => (
            <li key={x.id} className="att-row" style={{ gridTemplateColumns: 'minmax(200px, 1fr) auto', padding: '12px 14px' }}>
              <span className="att-who" style={{ gap: 4 }}>
                <span style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                  <b>{x.studentName || x.studentId}</b>
                  <Badge tone={ASSESS_TONE[x.status] || 'neutral'}>{tr.assessStatus[x.status] || x.status}</Badge>
                  <span className="xtag">{tr.assessFormat[x.format] || x.format}</span>
                  {x.placedLevelCode && <Badge tone="success">{x.placedLevelCode} · {x.placedCourseTitle}</Badge>}
                </span>
                <small className="muted">
                  {[
                    shortDate(x.createdAt, lang),
                    x.scheduledAt && `${tr.scheduledAt}: ${new Date(x.scheduledAt).toLocaleString(lang, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })}`,
                    x.note,
                  ].filter(Boolean).join(' · ')}
                </small>
                {x.testUrl && (
                  <a href={x.testUrl} target="_blank" rel="noopener noreferrer" style={{ display: 'inline-flex', alignItems: 'center', gap: 4, fontSize: 12 }}>
                    <ExternalLink size={12} /> {tr.openTest}
                  </a>
                )}
              </span>
              {!readOnly && x.status !== 'cancelled' && (
                <span className="row-actions" style={{ flexWrap: 'wrap', justifyContent: 'flex-end' }}>
                  {(x.status === 'requested' || x.status === 'scheduled') && (
                    <>
                      <button type="button" className="btn btn-sm" onClick={() => setModal({ item: x, mode: 'schedule' })}>
                        <CalendarClock size={14} /> {tr.scheduleAssess}
                      </button>
                      <button type="button" className="btn btn-primary btn-sm" onClick={() => setModal({ item: x, mode: 'complete' })}>
                        <Check size={14} /> {tr.placeStudent}
                      </button>
                      <button type="button" className="btn btn-ghost btn-sm" disabled={cancelMut.isPending}
                        onClick={() => { if (window.confirm(tr.cancelAssessConfirm(x.studentName || x.studentId))) cancelMut.mutate(x.id); }}>
                        <X size={14} /> {tr.cancelAssess}
                      </button>
                    </>
                  )}
                  {x.status === 'completed' && (
                    <button type="button" className="btn btn-sm" onClick={() => setModal({ item: x, mode: 'complete' })}>
                      <Pencil size={14} /> {tr.changePlacement}
                    </button>
                  )}
                </span>
              )}
            </li>
          ))}
        </ul>
      )}
      {modal && (
        <AssessmentModal
          item={modal.item}
          mode={modal.mode}
          courses={(courses.data?.items || []).filter((c) => c.active)}
          onClose={() => setModal(null)}
        />
      )}
    </div>
  );
}

function AssessmentModal({ item, mode, courses, onClose }: {
  item: PlacementAssessment; mode: 'schedule' | 'complete'; courses: TrainingCourse[]; onClose: () => void;
}) {
  const a = useAppT();
  const tr = useTrainingT();
  const toast = useToast();
  const qc = useQueryClient();
  const [scheduledAt, setScheduledAt] = useState(toLocalInput(item.scheduledAt));
  const [testUrl, setTestUrl] = useState(item.testUrl || '');
  const [placedCourseId, setPlacedCourseId] = useState(
    item.placedCourseId && courses.some((c) => c.id === item.placedCourseId) ? item.placedCourseId : (courses[0]?.id || ''),
  );
  const [note, setNote] = useState(item.note || '');

  const save = useMutation({
    mutationFn: () => {
      const body: Record<string, unknown> = {
        status: mode === 'schedule' ? 'scheduled' : 'completed',
        note: note.trim(),
      };
      if (mode === 'schedule') {
        if (scheduledAt) body.scheduledAt = new Date(scheduledAt).toISOString();
        body.testUrl = testUrl.trim();
      } else {
        body.placedCourseId = placedCourseId;
      }
      return api.patch<PlacementAssessment>(`/api/app/training/assessments/${item.id}`, body);
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['training', 'assessments'] });
      toast(tr.assessSaved);
      onClose();
    },
    onError: (e) => toast(e instanceof Error ? e.message : String(e), 'error'),
  });

  return (
    <Modal title={`${mode === 'schedule' ? tr.scheduleAssess : tr.placeStudent} · ${item.studentName || ''}`} onClose={onClose}
      footer={
        <>
          <button type="button" className="btn" onClick={onClose}>{a.cancel}</button>
          <button type="button" className="btn btn-primary" disabled={(mode === 'complete' && !placedCourseId) || save.isPending} onClick={() => save.mutate()}>
            {a.save}
          </button>
        </>
      }>
      <div className="stack">
        {mode === 'schedule' ? (
          <>
            <label className="form-row"><span className="form-label">{tr.scheduledAt}</span>
              <input className="input" type="datetime-local" value={scheduledAt} onChange={(e) => setScheduledAt(e.target.value)} /></label>
            <label className="form-row"><span className="form-label">{tr.testUrl}</span>
              <input className="input" type="url" value={testUrl} placeholder="https://..." onChange={(e) => setTestUrl(e.target.value)} /></label>
          </>
        ) : (
          <label className="form-row"><span className="form-label">{tr.placedCourse} *</span>
            <select className="input" value={placedCourseId} onChange={(e) => setPlacedCourseId(e.target.value)}>
              <option value="">{tr.pickCourse}</option>
              {courses.map((c) => (
                <option key={c.id} value={c.id}>{c.levelCode ? `${c.levelCode} · ${c.title}` : c.title}</option>
              ))}
            </select></label>
        )}
        <label className="form-row"><span className="form-label">{tr.note}</span>
          <textarea className="input" rows={3} value={note} onChange={(e) => setNote(e.target.value)} /></label>
      </div>
    </Modal>
  );
}

/* ───────────── Tab 3: Dynamic Schedule Types (Manager / Admin) ───────────── */

function SchedulesTab({ readOnly }: { readOnly: boolean }) {
  const a = useAppT();
  const tr = useTrainingT();
  const toast = useToast();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ['training', 'schedules'], queryFn: () => api.get<Page<TrainingScheduleType>>('/api/app/training/schedule-types') });
  const [modal, setModal] = useState<TrainingScheduleType | 'new' | null>(null);

  const toggle = useMutation({
    mutationFn: ({ id, body }: { id: string; body: Record<string, unknown> }) => api.patch<TrainingScheduleType>(`/api/app/training/schedule-types/${id}`, body),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['training', 'schedules'] });
      qc.invalidateQueries({ queryKey: ['training', 'course'] });
      toast(a.saved);
    },
    onError: (e) => toast(e instanceof Error ? e.message : String(e), 'error'),
  });

  if (q.isLoading) return <Skeleton lines={4} />;
  if (q.error) return <AppError error={q.error} onRetry={() => q.refetch()} />;
  const items = q.data?.items || [];

  return (
    <div className="stack">
      <div className="xbar">
        <p className="xbar-text">{tr.tabs.schedules}</p>
        {!readOnly && (
          <button className="btn btn-primary" onClick={() => setModal('new')}>
            <Plus size={16} /> {tr.newSchedule}
          </button>
        )}
      </div>
      {items.length === 0 ? (
        <EmptyState icon={<Calendar size={22} />} title={tr.noSchedules} />
      ) : (
        <ul className="att-list">
          {items.map((s) => (
            <li key={s.id} className="att-row" style={{ gridTemplateColumns: 'minmax(180px, 1fr) auto', padding: '12px 14px' }}>
              <span className="att-who" style={{ gap: 4 }}>
                <span style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                  <b>{s.label}</b>
                  <span className="xtag">{s.code}</span>
                  <Badge tone={s.comingSoon ? 'warning' : 'success'}>{s.comingSoon ? tr.comingSoon : tr.available}</Badge>
                  {!s.active && <Badge tone="neutral">{tr.hidden}</Badge>}
                </span>
                {s.description && <small className="muted">{s.description}</small>}
              </span>
              {!readOnly && (
                <span className="row-actions">
                  <button type="button" className="btn btn-ghost btn-sm" disabled={toggle.isPending}
                    onClick={() => toggle.mutate({ id: s.id, body: { comingSoon: !s.comingSoon } })}>
                    {s.comingSoon ? tr.available : tr.comingSoon}
                  </button>
                  <button type="button" className="btn btn-ghost btn-sm" disabled={toggle.isPending}
                    onClick={() => toggle.mutate({ id: s.id, body: { active: !s.active } })}>
                    {s.active ? a.hide : a.show}
                  </button>
                  <button type="button" className="btn btn-sm" onClick={() => setModal(s)}>
                    <Pencil size={14} /> {a.edit}
                  </button>
                </span>
              )}
            </li>
          ))}
        </ul>
      )}
      {modal && <ScheduleModal item={modal === 'new' ? null : modal} nextOrder={(items.length + 1) * 10} onClose={() => setModal(null)} />}
    </div>
  );
}

function ScheduleModal({ item, nextOrder, onClose }: { item: TrainingScheduleType | null; nextOrder: number; onClose: () => void }) {
  const a = useAppT();
  const tr = useTrainingT();
  const toast = useToast();
  const qc = useQueryClient();
  const [code, setCode] = useState(item?.code || '');
  const [label, setLabel] = useState(item?.label || '');
  const [description, setDescription] = useState(item?.description || '');
  const [sortOrder, setSortOrder] = useState(String(item?.sortOrder ?? nextOrder));
  const [comingSoon, setComingSoon] = useState(item?.comingSoon ?? false);
  const [active, setActive] = useState(item ? item.active : true);
  const [bitrixOptionId, setBitrixOptionId] = useState(item?.bitrixOptionId != null ? String(item.bitrixOptionId) : '');

  const save = useMutation({
    mutationFn: () => {
      const bitrixNum = bitrixOptionId.trim() ? Number(bitrixOptionId) : undefined;
      const body: Record<string, unknown> = {
        code: code.trim(),
        label: label.trim(),
        description: description.trim(),
        sortOrder: Number(sortOrder) || 0,
        comingSoon,
        active,
        ...(bitrixNum !== undefined && !Number.isNaN(bitrixNum) ? { bitrixOptionId: bitrixNum } : item ? { bitrixOptionId: 0 } : {}),
      };
      return item
        ? api.patch<TrainingScheduleType>(`/api/app/training/schedule-types/${item.id}`, body)
        : api.post<TrainingScheduleType>('/api/app/training/schedule-types', body);
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['training', 'schedules'] });
      qc.invalidateQueries({ queryKey: ['training', 'course'] });
      toast(a.saved);
      onClose();
    },
    onError: (e) => toast(e instanceof Error ? e.message : String(e), 'error'),
  });

  return (
    <Modal title={item ? tr.editSchedule : tr.newSchedule} onClose={onClose}
      footer={
        <>
          <button type="button" className="btn" onClick={onClose}>{a.cancel}</button>
          <button type="button" className="btn btn-primary" disabled={!code.trim() || !label.trim() || save.isPending} onClick={() => save.mutate()}>
            {a.save}
          </button>
        </>
      }>
      <div className="stack">
        <div style={{ display: 'grid', gridTemplateColumns: '1fr 2fr', gap: 10 }}>
          <label className="form-row"><span className="form-label">{tr.code} *</span>
            <input className="input" value={code} placeholder={tr.codePh} onChange={(e) => setCode(e.target.value)} /></label>
          <label className="form-row"><span className="form-label">{tr.label} *</span>
            <input className="input" value={label} placeholder={tr.labelPh} onChange={(e) => setLabel(e.target.value)} autoFocus /></label>
        </div>
        <label className="form-row"><span className="form-label">{tr.description}</span>
          <input className="input" value={description} onChange={(e) => setDescription(e.target.value)} /></label>
        <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
          <label className="form-row"><span className="form-label">{tr.sortOrder}</span>
            <input className="input" type="number" value={sortOrder} onChange={(e) => setSortOrder(e.target.value)} /></label>
          <label className="form-row"><span className="form-label">{tr.bitrixOptionId}</span>
            <input className="input" type="number" value={bitrixOptionId} onChange={(e) => setBitrixOptionId(e.target.value)} /></label>
        </div>
        <label style={{ display: 'flex', alignItems: 'center', gap: 8, fontSize: 13 }}>
          <input type="checkbox" checked={comingSoon} onChange={(e) => setComingSoon(e.target.checked)} />
          <span>{tr.comingSoon}</span>
        </label>
        <label style={{ display: 'flex', alignItems: 'center', gap: 8, fontSize: 13 }}>
          <input type="checkbox" checked={active} onChange={(e) => setActive(e.target.checked)} />
          <span>{tr.active}</span>
        </label>
      </div>
    </Modal>
  );
}
