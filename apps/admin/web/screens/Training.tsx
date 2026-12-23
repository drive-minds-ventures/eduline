// Top-level Сургалт (/training) workspace shell for teachers (surgalt staff), managers, and admins.
// Organized left-to-right around the training flow:
//   - Ангиуд (/training/classes): live class cohorts grouped by lifecycle stage
//   - Түвшин тогтоох (/training/assessments): placement assessment queue
//   - Хөтөлбөр & Тохиргоо (/training/setup): course templates & schedule types (read-only curriculum for teachers)
// A single URL-driven right-hand <Drawer> (?class=<id>&student=<id>) hosts Class and Student side cards.
import { useState } from 'react';
import { NavLink, Navigate, Route, Routes, useSearchParams } from 'react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  BookOpen, Calendar, CalendarClock, Check, ClipboardCheck, ExternalLink, GraduationCap, Pencil, Plus, Users, X,
} from 'lucide-react';
import { api, qs } from '../api';
import { useAppT } from '../appText';
import { useTrainingError, useTrainingT } from '../trainingText';
import { useT } from '../i18n';
import { shortDate, toLocalInput, type Me } from '../lib';
import { Badge, Callout, EmptyState, ErrorBox, Modal, PageHeader, Segmented, Skeleton, useToast } from '../components/ui';
import { AppError, useAppAccess } from '../components/AppPanel';
import { TrainingConfirmModal } from '../components/TrainingConfirm';
import { useOpenTraining } from '../components/TrainingDrawerHost';
import { ClassesTab } from './TrainingClasses';
import { CoursesTab } from './TrainingCourses';
import { LevelsBoard } from './TrainingStudentsHub';
import { fetchAllPages, localeFor, parseOptionalInt, trainingPerms } from './trainingHelpers';
import type {
  AdminTrainingSession, Page, PlacementAssessment, TrainingCourse, TrainingOverview, TrainingScheduleType,
} from '../../shared/appapi';

const ASSESS_TONE: Record<string, 'success' | 'warning' | 'brand' | 'neutral' | 'danger'> = {
  requested: 'warning', scheduled: 'brand', completed: 'success', cancelled: 'neutral',
};

export function useOpenAssessments(enabled: boolean) {
  return useQuery({
    queryKey: ['training', 'assessments', 'open'],
    enabled,
    refetchInterval: 60_000,
    queryFn: () => api.get<Page<PlacementAssessment>>('/api/app/training/assessments?status=open'),
  });
}

export function useUnmarkedSessions(enabled: boolean, mine: boolean) {
  return useQuery({
    queryKey: ['training', 'sessions', 'unmarked', mine ? 'mine' : 'all'],
    enabled,
    refetchInterval: 60_000,
    queryFn: () => fetchAllPages<AdminTrainingSession>(
      (cursor) => api.get<Page<AdminTrainingSession>>(`/api/app/training/sessions?${qs({ unmarked: 1, ...(mine ? { mine: 1 } : {}), limit: 100, cursor })}`),
    ),
  });
}

export function TrainingScreen({ me }: { me: Me }) {
  const tr = useTrainingT();
  const access = useAppAccess();
  const openAssess = useOpenAssessments(!!access.data?.training);
  const { openClass, openStudent } = useOpenTraining();

  if (access.isLoading) return <div className="page"><Skeleton lines={4} /></div>;
  if (access.error) return <div className="page"><ErrorBox error={access.error} /></div>;
  if (!access.data?.training) {
    return (
      <div className="page">
        <EmptyState icon={<GraduationCap size={24} />} title={tr.forbiddenTitle}>{tr.forbiddenBody}</EmptyState>
      </div>
    );
  }

  const { canManage, readOnly, canManageClass, canViewAll } = trainingPerms(me);
  const openCount = openAssess.data?.items.length || 0;

  return (
    <div className="page">
      <PageHeader title={tr.title} subtitle={tr.sub} />
      {readOnly && <Callout tone="info">{tr.readOnly}</Callout>}
      <nav className="tabs tabs-nav" aria-label={tr.title}>
        <NavLink to="/training/classes"><Users size={15} /> {tr.tabs.classes}</NavLink>
        <NavLink to="/training/assessments">
          <ClipboardCheck size={15} /> {tr.tabs.assessments}
          {openCount > 0 && <span className="xtab-badge">{openCount}</span>}
        </NavLink>
        <NavLink to="/training/setup">
          <BookOpen size={15} /> {canManage ? tr.tabs.setup : tr.tabs.curriculum}
        </NavLink>
      </nav>
      <Routes>
        <Route index element={<Navigate to="/training/classes" replace />} />
        <Route
          path="classes"
          element={<ClassesTab canManageClass={canManageClass} canViewAll={canViewAll} openAssessCount={openCount} onOpenClass={openClass} />}
        />
        <Route
          path="assessments"
          element={<AssessmentsTab canViewAll={canViewAll} canManageClass={canManageClass} readOnly={readOnly} openCount={openCount} onOpenStudent={(id) => openStudent(id)} />}
        />
        <Route
          path="setup"
          element={<SetupTab canManage={canManage} canManageClass={canManageClass} readOnly={readOnly} classesPath="/training/classes" />}
        />
        <Route path="courses" element={<Navigate to="/training/setup" replace />} />
        <Route path="schedules" element={<Navigate to={canManage ? '/training/setup?sub=schedules' : '/training/setup'} replace />} />
        <Route path="*" element={<Navigate to="/training/classes" replace />} />
      </Routes>
    </div>
  );
}

/* ───────────── Setup Tab (Courses & Curriculum + Schedule Types) ───────────── */

export function TrainingCurriculumPage({ me }: { me: Me }) {
  const tr = useTrainingT();
  const { canManage, canManageClass, readOnly } = trainingPerms(me);
  return (
    <div className="page">
      <PageHeader title={canManage ? tr.tabs.setup : tr.tabs.curriculum} subtitle={tr.coursesIntro} />
      <SetupTab canManage={canManage} canManageClass={canManageClass} readOnly={readOnly} />
    </div>
  );
}

export function SetupTab({ canManage, canManageClass, readOnly, classesPath = '/classes' }: {
  canManage: boolean; canManageClass: boolean; readOnly: boolean; classesPath?: string;
}) {
  const tr = useTrainingT();
  const [params, setParams] = useSearchParams();
  const sub = canManage && params.get('sub') === 'schedules' ? 'schedules' : 'courses';
  const setSub = (nextSub: 'courses' | 'schedules') => {
    const next = new URLSearchParams(params);
    if (nextSub === 'schedules') next.set('sub', 'schedules');
    else next.delete('sub');
    setParams(next, { replace: true });
  };

  if (!canManage) {
    return <CoursesTab canManage={false} classesPath={classesPath} />;
  }

  return (
    <div className="tr-setup-panel">
      <Segmented
        value={sub}
        onChange={setSub}
        options={[
          { value: 'courses', label: tr.tabs.courses },
          { value: 'schedules', label: tr.tabs.schedules },
        ]}
      />
      {sub === 'courses'
        ? <CoursesTab canManage={canManageClass} classesPath={classesPath} />
        : <SchedulesTab readOnly={readOnly} />}
    </div>
  );
}

/* ───────────── Students & Levels + Placement Appointments Hub ───────────── */

function AssessmentsTab({ canViewAll, canManageClass, readOnly, openCount, onOpenStudent }: {
  canViewAll: boolean;
  canManageClass: boolean;
  readOnly: boolean;
  openCount: number;
  onOpenStudent: (studentId: string) => void;
}) {
  const tr = useTrainingT();
  const [params, setParams] = useSearchParams();
  const view = params.get('view') === 'appointments' ? 'appointments' : 'levels';
  const setView = (nextView: 'levels' | 'appointments') => {
    const next = new URLSearchParams(params);
    if (nextView === 'appointments') next.set('view', 'appointments');
    else next.delete('view');
    setParams(next, { replace: true });
  };

  return (
    <div className="stack">
      <Segmented
        value={view}
        onChange={setView}
        options={[
          { value: 'levels', label: tr.assessSubTabs.levels },
          { value: 'appointments', label: `${tr.assessSubTabs.appointments}${openCount > 0 ? ` (${openCount})` : ''}` },
        ]}
      />
      {view === 'levels' ? (
        <LevelsBoard canViewAll={canViewAll} canManageClass={canManageClass} readOnly={readOnly} />
      ) : (
        <AppointmentsSubTab readOnly={readOnly} onOpenStudent={onOpenStudent} />
      )}
    </div>
  );
}

export function AppointmentsSubTab({ readOnly, onOpenStudent }: { readOnly: boolean; onOpenStudent: (studentId: string) => void }) {
  const tr = useTrainingT();
  const { lang } = useT();
  const toast = useToast();
  const errText = useTrainingError();
  const qc = useQueryClient();
  const [filter, setFilter] = useState<'open' | '' | 'requested' | 'scheduled' | 'completed' | 'cancelled'>('open');
  const q = useQuery({
    queryKey: ['training', 'assessments', filter],
    queryFn: () => api.get<Page<PlacementAssessment>>(`/api/app/training/assessments${filter ? `?${qs({ status: filter })}` : ''}`),
  });
  const courses = useQuery({ queryKey: ['training', 'courses'], queryFn: () => api.get<TrainingOverview>('/api/app/training/courses') });
  const [modal, setModal] = useState<{ item: PlacementAssessment; mode: 'schedule' | 'complete' } | null>(null);
  const [confirmCancel, setConfirmCancel] = useState<PlacementAssessment | null>(null);

  const cancelMut = useMutation({
    mutationFn: (id: string) => api.patch(`/api/app/training/assessments/${id}`, { status: 'cancelled' }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['training', 'assessments'] });
      toast(tr.assessSaved);
    },
    onError: (e) => toast(errText(e), 'error'),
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
      <div className="tr-chips">
        {filters.map((f) => (
          <button key={f.value || 'all'} type="button" className={`chip ${filter === f.value ? 'chip-on' : ''}`} aria-pressed={filter === f.value} onClick={() => setFilter(f.value)}>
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
                  <button type="button" className="link-btn" onClick={() => onOpenStudent(x.studentId)}>
                    <b>{x.studentName || x.studentId}</b>
                  </button>
                  <Badge tone={ASSESS_TONE[x.status] || 'neutral'}>{tr.assessStatus[x.status] || x.status}</Badge>
                  <span className="xtag">{tr.assessFormat[x.format] || x.format}</span>
                  {x.placedLevelCode && <Badge tone="success">{x.placedLevelCode} · {x.placedCourseTitle}</Badge>}
                </span>
                <small className="muted">
                  {[
                    shortDate(x.createdAt, lang),
                    x.scheduledAt && `${tr.scheduledAt}: ${new Date(x.scheduledAt).toLocaleString(localeFor(lang), { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })}`,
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
                        onClick={() => setConfirmCancel(x)}>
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
          coursesLoading={courses.isLoading}
          coursesError={courses.error}
          onRetryCourses={() => courses.refetch()}
          onClose={() => setModal(null)}
        />
      )}
      <TrainingConfirmModal
        open={!!confirmCancel}
        danger
        message={confirmCancel ? tr.cancelAssessConfirm(confirmCancel.studentName || confirmCancel.studentId) : ''}
        busy={cancelMut.isPending}
        onClose={() => setConfirmCancel(null)}
        onConfirm={() => {
          const id = confirmCancel?.id;
          setConfirmCancel(null);
          if (id) cancelMut.mutate(id);
        }}
      />
    </div>
  );
}

export function AssessmentModal({ item, mode, courses, coursesLoading, coursesError, onRetryCourses, onClose }: {
  item: PlacementAssessment;
  mode: 'schedule' | 'complete';
  courses: TrainingCourse[];
  coursesLoading: boolean;
  coursesError: unknown;
  onRetryCourses: () => void;
  onClose: () => void;
}) {
  const a = useAppT();
  const tr = useTrainingT();
  const toast = useToast();
  const errText = useTrainingError();
  const qc = useQueryClient();
  const [scheduledAt, setScheduledAt] = useState(toLocalInput(item.scheduledAt));
  const [testUrl, setTestUrl] = useState(item.testUrl || '');
  const [pickedCourseId, setPickedCourseId] = useState<string | null>(null);
  const [note, setNote] = useState(item.note || '');

  const defaultCourseId = item.placedCourseId && courses.some((c) => c.id === item.placedCourseId)
    ? item.placedCourseId
    : (courses[0]?.id || '');
  const effectiveCourseId = pickedCourseId ?? defaultCourseId;
  const scheduledValid = !scheduledAt || !Number.isNaN(Date.parse(scheduledAt));

  const save = useMutation({
    mutationFn: () => {
      const body: Record<string, unknown> = {
        status: mode === 'schedule' ? 'scheduled' : 'completed',
        note: note.trim(),
      };
      if (mode === 'schedule') {
        if (scheduledAt && !Number.isNaN(Date.parse(scheduledAt))) body.scheduledAt = new Date(scheduledAt).toISOString();
        body.testUrl = testUrl.trim();
      } else {
        body.placedCourseId = effectiveCourseId;
      }
      return api.patch<PlacementAssessment>(`/api/app/training/assessments/${item.id}`, body);
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['training', 'assessments'] });
      qc.invalidateQueries({ queryKey: ['training', 'students'] });
      qc.invalidateQueries({ queryKey: ['training', 'student', item.studentId] });
      toast(tr.assessSaved);
      onClose();
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  return (
    <Modal title={`${mode === 'schedule' ? tr.scheduleAssess : tr.placeStudent} · ${item.studentName || ''}`} onClose={onClose}
      footer={
        <>
          <button type="button" className="btn" onClick={onClose}>{a.cancel}</button>
          <button type="button" className="btn btn-primary" disabled={(mode === 'complete' && !effectiveCourseId) || (mode === 'schedule' && !scheduledValid) || save.isPending} onClick={() => save.mutate()}>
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
        ) : coursesLoading ? (
          <Skeleton lines={2} />
        ) : coursesError ? (
          <AppError error={coursesError} onRetry={onRetryCourses} />
        ) : (
          <label className="form-row"><span className="form-label">{tr.placedCourse} *</span>
            <select className="input" value={effectiveCourseId} onChange={(e) => setPickedCourseId(e.target.value)}>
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

/* ───────────── Dynamic Schedule Types (Manager / Admin) ───────────── */

export function SchedulesTab({ readOnly }: { readOnly: boolean }) {
  const a = useAppT();
  const tr = useTrainingT();
  const toast = useToast();
  const errText = useTrainingError();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ['training', 'schedules'], queryFn: () => api.get<Page<TrainingScheduleType>>('/api/app/training/schedule-types') });
  const [modal, setModal] = useState<TrainingScheduleType | 'new' | null>(null);

  const toggle = useMutation({
    mutationFn: ({ id, body }: { id: string; body: Record<string, unknown> }) => api.patch<TrainingScheduleType>(`/api/app/training/schedule-types/${id}`, body),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['training', 'schedules'] });
      qc.invalidateQueries({ queryKey: ['training', 'classes'] });
      qc.invalidateQueries({ queryKey: ['training', 'class'] });
      qc.invalidateQueries({ queryKey: ['training', 'course'] });
      toast(a.saved);
    },
    onError: (e) => toast(errText(e), 'error'),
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
  const errText = useTrainingError();
  const qc = useQueryClient();
  const [code, setCode] = useState(item?.code || '');
  const [label, setLabel] = useState(item?.label || '');
  const [description, setDescription] = useState(item?.description || '');
  const [sortOrder, setSortOrder] = useState(String(item?.sortOrder ?? nextOrder));
  const [comingSoon, setComingSoon] = useState(item?.comingSoon ?? false);
  const [active, setActive] = useState(item ? item.active : true);
  const [bitrixOptionId, setBitrixOptionId] = useState(item?.bitrixOptionId != null ? String(item.bitrixOptionId) : '');

  const sortParsed = parseOptionalInt(sortOrder, -10000, 100000);
  const bitrixParsed = parseOptionalInt(bitrixOptionId, 1);

  const save = useMutation({
    mutationFn: () => {
      const bitrixNum = bitrixParsed.ok ? bitrixParsed.value : null;
      const body: Record<string, unknown> = {
        code: code.trim(),
        label: label.trim(),
        description: description.trim(),
        sortOrder: sortParsed.ok && sortParsed.value !== null ? sortParsed.value : 0,
        comingSoon,
        active,
        ...(bitrixNum !== null ? { bitrixOptionId: bitrixNum } : item ? { bitrixOptionId: 0 } : {}),
      };
      return item
        ? api.patch<TrainingScheduleType>(`/api/app/training/schedule-types/${item.id}`, body)
        : api.post<TrainingScheduleType>('/api/app/training/schedule-types', body);
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['training', 'schedules'] });
      qc.invalidateQueries({ queryKey: ['training', 'classes'] });
      qc.invalidateQueries({ queryKey: ['training', 'class'] });
      qc.invalidateQueries({ queryKey: ['training', 'course'] });
      toast(a.saved);
      onClose();
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  return (
    <Modal title={item ? tr.editSchedule : tr.newSchedule} onClose={onClose}
      footer={
        <>
          <button type="button" className="btn" onClick={onClose}>{a.cancel}</button>
          <button type="button" className="btn btn-primary" disabled={!code.trim() || !label.trim() || !sortParsed.ok || !bitrixParsed.ok || save.isPending} onClick={() => save.mutate()}>
            {a.save}
          </button>
        </>
      }>
      <div className="stack">
        <div className="tr-grid-2">
          <label className="form-row"><span className="form-label">{tr.code} *</span>
            <input className="input" value={code} placeholder={tr.codePh} onChange={(e) => setCode(e.target.value)} /></label>
          <label className="form-row"><span className="form-label">{tr.label} *</span>
            <input className="input" value={label} placeholder={tr.labelPh} onChange={(e) => setLabel(e.target.value)} autoFocus /></label>
        </div>
        <label className="form-row"><span className="form-label">{tr.description}</span>
          <input className="input" value={description} onChange={(e) => setDescription(e.target.value)} /></label>
        <div className="tr-grid-2">
          <label className="form-row"><span className="form-label">{tr.sortOrder}</span>
            <input className="input" type="number" step={1} value={sortOrder} onChange={(e) => setSortOrder(e.target.value)} /></label>
          <label className="form-row"><span className="form-label">{tr.bitrixOptionId}</span>
            <input className="input" type="number" min={1} step={1} value={bitrixOptionId} onChange={(e) => setBitrixOptionId(e.target.value)} /></label>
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
