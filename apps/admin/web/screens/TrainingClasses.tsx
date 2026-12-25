// Top-level Ангиуд (/training/classes) tab + reusable ClassModal (create/edit class instance from a course template).
// Single unfiltered /classes query powers the flow summary strip and collapsible lifecycle stage groups.
import { useState } from 'react';
import { useSearchParams } from 'react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ChevronRight, GraduationCap, Pencil, Play, Plus, Search } from 'lucide-react';
import { api } from '../api';
import { useAppT } from '../appText';
import { useTrainingError, useTrainingT } from '../trainingText';
import { useT } from '../i18n';
import { shortDate, type Me } from '../lib';
import { Badge, EmptyState, Modal, PageHeader, Progress, Skeleton, Stat, useToast } from '../components/ui';
import { AppError } from '../components/AppPanel';
import { TrainingConfirmModal } from '../components/TrainingConfirm';
import { useOpenTraining } from '../components/TrainingDrawerHost';
import { activeClassCount, groupClassesByStage, isClassStartOverdue, mergeClassSchedule, parseOptionalInt, todayUlatYmd, trainingPerms, validateGenerateSessions } from './trainingHelpers';
import { levelColor } from './trainingColors';
import type {
  AdminTrainingClass, Page, TrainingClass, TrainingCourse, TrainingOverview, TrainingScheduleType, TrainingTeacher,
} from '../../shared/appapi';

export const CLASS_TONE: Record<string, 'success' | 'warning' | 'brand' | 'neutral' | 'danger'> = {
  open: 'success', full: 'warning', in_progress: 'brand', completed: 'neutral', cancelled: 'danger',
};

export function TeacherSelect({ value, onChange, teachers, fallbackId, fallbackName, emptyLabel, disabled }: {
  value: string;
  onChange: (id: string) => void;
  teachers: TrainingTeacher[];
  fallbackId?: string | null;
  fallbackName?: string | null;
  emptyLabel: string;
  disabled?: boolean;
}) {
  return (
    <select className="input" value={value} disabled={disabled} onChange={(e) => onChange(e.target.value)}>
      <option value="">{emptyLabel}</option>
      {fallbackId && !teachers.some((t) => t.id === fallbackId) && (
        <option value={fallbackId}>{fallbackName || fallbackId}</option>
      )}
      {teachers.map((t) => (
        <option key={t.id} value={t.id}>{t.fullName}</option>
      ))}
    </select>
  );
}

export function ClassCard({ cls, canManage, hideTeacher, startBusy, onOpen, onEdit, onStart }: {
  cls: AdminTrainingClass;
  canManage: boolean;
  hideTeacher?: boolean;
  startBusy?: boolean;
  onOpen: () => void;
  onEdit: () => void;
  onStart?: () => void;
}) {
  const a = useAppT();
  const tr = useTrainingT();
  const { lang } = useT();
  const schedDays = typeof cls.schedule?.days === 'string' ? cls.schedule.days : '';
  const schedTime = typeof cls.schedule?.time === 'string' ? cls.schedule.time : '';
  const schedLine = [cls.scheduleType?.label, [schedDays, schedTime].filter(Boolean).join(' ')].filter(Boolean).join(' · ');
  const activeCount = activeClassCount(cls);
  const isCancelled = cls.status === 'cancelled';
  const isCompleted = cls.status === 'completed';
  const isInProgress = cls.status === 'in_progress';
  const isStartOverdue = isClassStartOverdue(cls);
  const showUnmarked = isInProgress && cls.unmarkedSessionCount > 0;
  const showPending = canManage && !isCompleted && !isCancelled && cls.pendingCount > 0;
  const showGrading = isCompleted && activeCount > 0;
  const showNoFee = canManage && !isCompleted && !isCancelled && cls.monthlyFee == null;
  const hasAlerts = showNoFee || isStartOverdue || showUnmarked || showPending || showGrading;

  return (
    <article
      className={`tr-class-card ${isCancelled ? 'tr-class-card-cancelled' : ''}`}
      style={{ '--lc': levelColor(cls.levelCode) } as React.CSSProperties}>
      <button type="button" className="tr-class-card-btn" onClick={onOpen}>
        <div className="tr-class-card-top">
          <div className="row-actions" style={{ gap: 6, flexWrap: 'wrap' }}>
            <span className="tr-mini-level" style={{ '--lc': levelColor(cls.levelCode) } as React.CSSProperties}>
              {cls.levelCode || '–'}
            </span>
            <Badge tone={CLASS_TONE[cls.status] || 'neutral'}>{a.classStatus[cls.status] || cls.status}</Badge>
          </div>
          {canManage && <span className="tr-class-card-edit-spacer" aria-hidden />}
        </div>

        <div className="tr-class-card-body">
          <h3 className="tr-class-card-title">{cls.name}</h3>
          <p className="muted small tr-class-card-meta">
            {[
              schedLine,
              !hideTeacher && cls.teacherName && `${a.teacher}: ${cls.teacherName}`,
              cls.startsOn && `${a.starts} ${shortDate(cls.startsOn, lang)}`,
            ].filter(Boolean).join(' · ') || '—'}
          </p>
        </div>

        {hasAlerts && (
          <div className="tr-class-card-alerts">
            {isStartOverdue && <Badge tone="danger">{tr.ws.startOverdueBadge}</Badge>}
            {showUnmarked && <Badge tone="danger">{tr.ws.unmarkedBadge(cls.unmarkedSessionCount)}</Badge>}
            {showPending && <Badge tone="warning">{tr.pendingBadge(cls.pendingCount)}</Badge>}
            {showNoFee && <Badge tone="warning">{tr.monthlyFeeMissing}</Badge>}
            {showGrading && <Badge tone="brand">{tr.ws.gradingBadge(activeCount)}</Badge>}
          </div>
        )}

        {!isCancelled && (
          <div className="tr-class-card-foot">
            <div className="tr-class-card-seats">
              {!isCompleted && cls.seats ? (
                <Progress
                  value={cls.seatsTaken}
                  total={cls.seats}
                  tone={cls.seatsTaken >= cls.seats ? 'warning' : 'brand'}
                  label={a.seatsOf(cls.seatsTaken, cls.seats)}
                />
              ) : null}
              <div className="tr-class-card-foot-row">
                <small className="tnum">
                  {isCompleted ? `${activeCount || cls.seatsTaken} ${tr.ws.colStudents.toLowerCase()}` : a.seatsOf(cls.seatsTaken, cls.seats)}
                </small>
                <small className="muted tnum">{tr.sessionsN(cls.sessionCount)}</small>
              </div>
            </div>
          </div>
        )}
      </button>
      {canManage && isStartOverdue && onStart && (
        <div className="tr-class-card-overdue-bar">
          <button
            type="button"
            className="btn btn-primary btn-sm"
            disabled={startBusy}
            onClick={(e) => { e.stopPropagation(); onStart(); }}>
            <Play size={13} /> {tr.ws.startClassBtn}
          </button>
        </div>
      )}
      {canManage && (
        <button
          type="button"
          className="icon-btn icon-btn-sm tr-class-card-edit"
          onClick={(e) => { e.stopPropagation(); onEdit(); }}
          aria-label={tr.editClass}
          title={tr.editClass}>
          <Pencil size={14} />
        </button>
      )}
    </article>
  );
}

export function TrainingClassesPage({ me }: { me: Me }) {
  const tr = useTrainingT();
  const { openClass } = useOpenTraining();
  const { canManageClass, canViewAll } = trainingPerms(me);
  return (
    <div className="page">
      <PageHeader title={tr.ws.classes} subtitle={tr.classesIntro} />
      <ClassesTab
        canManageClass={canManageClass}
        canViewAll={canViewAll}
        showKpis={canViewAll}
        onOpenClass={openClass}
      />
    </div>
  );
}

export function ClassesTab({
  canManageClass,
  canViewAll = canManageClass,
  showKpis = true,
  onOpenClass,
}: {
  canManageClass: boolean;
  canViewAll?: boolean;
  showKpis?: boolean;
  onOpenClass: (classId: string) => void;
}) {
  const a = useAppT();
  const tr = useTrainingT();
  const toast = useToast();
  const errText = useTrainingError();
  const qc = useQueryClient();
  const [params, setParams] = useSearchParams();
  const courseFilter = params.get('courseId') || '';
  const teacherFilter = params.get('teacherId') || '';
  const [statusFilter, setStatusFilter] = useState('');
  const [scheduleFilter, setScheduleFilter] = useState('');
  const [search, setSearch] = useState('');
  const [pendingOnly, setPendingOnly] = useState(params.get('pending') === '1');
  const [unmarkedOnly, setUnmarkedOnly] = useState(params.get('unmarked') === '1');
  const [gradingOnly, setGradingOnly] = useState(params.get('grading') === '1');
  const [openFinished, setOpenFinished] = useState(false);
  const [editModal, setEditModal] = useState<{ cls: AdminTrainingClass | null; courseId?: string } | null>(null);

  const setCourseFilter = (id: string) => {
    const next = new URLSearchParams(params);
    if (id) next.set('courseId', id);
    else next.delete('courseId');
    setParams(next, { replace: true });
  };
  const setTeacherFilter = (id: string) => {
    const next = new URLSearchParams(params);
    if (id) next.set('teacherId', id);
    else next.delete('teacherId');
    setParams(next, { replace: true });
  };

  const coursesQ = useQuery({
    queryKey: ['training', 'courses'],
    queryFn: () => api.get<TrainingOverview>('/api/app/training/courses'),
  });
  const classesQ = useQuery({
    queryKey: ['training', 'classes'],
    queryFn: () => api.get<Page<AdminTrainingClass>>('/api/app/training/classes'),
  });
  const teachersQ = useQuery({
    queryKey: ['training', 'teachers'],
    queryFn: () => api.get<Page<TrainingTeacher>>('/api/app/training/teachers'),
  });
  const schedQ = useQuery({
    queryKey: ['training', 'schedules'],
    queryFn: () => api.get<Page<TrainingScheduleType>>('/api/app/training/schedule-types'),
  });
  const startClassMut = useMutation({
    mutationFn: (id: string) => api.patch<TrainingClass>(`/api/app/training/classes/${id}`, { status: 'in_progress' }),
    onSuccess: (_, id) => {
      qc.invalidateQueries({ queryKey: ['training', 'classes'] });
      qc.invalidateQueries({ queryKey: ['training', 'class', id] });
      qc.invalidateQueries({ queryKey: ['training', 'sessions'] });
      qc.invalidateQueries({ queryKey: ['training', 'courses'] });
      toast(a.saved);
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  if (classesQ.isLoading) return <Skeleton lines={4} />;
  if (classesQ.error) return <AppError error={classesQ.error} onRetry={() => classesQ.refetch()} />;

  const allItems = classesQ.data?.items || [];
  // Teachers see their own classes plus unassigned classes (which backend allows them to operate on).
  const visibleItems = canViewAll ? allItems : allItems.filter((c) => c.isMine || !c.teacherId);
  const courses = coursesQ.data?.items || [];
  const teachers = teachersQ.data?.items || [];
  const schedules = schedQ.data?.items || [];
  const courseCounts = new Map<string, number>();
  for (const cl of visibleItems) courseCounts.set(cl.courseId, (courseCounts.get(cl.courseId) || 0) + 1);
  const openClassCount = visibleItems.filter((c) => c.status === 'open').length;
  const inProgressCount = visibleItems.filter((c) => c.status === 'in_progress').length;
  const unmarkedClassCount = visibleItems.filter((c) => c.status === 'in_progress' && c.unmarkedSessionCount > 0).length;
  const gradingClassCount = visibleItems.filter((c) => c.status === 'completed' && activeClassCount(c) > 0).length;
  const needle = search.trim().toLowerCase();

  const filtered = visibleItems.filter((c) => (
    (!courseFilter || c.courseId === courseFilter)
    && (!teacherFilter || c.teacherId === teacherFilter)
    && (!scheduleFilter || c.scheduleType?.id === scheduleFilter)
    && (!statusFilter || c.status === statusFilter)
    && (!pendingOnly || c.pendingCount > 0)
    && (!unmarkedOnly || (c.status === 'in_progress' && c.unmarkedSessionCount > 0))
    && (!gradingOnly || (c.status === 'completed' && activeClassCount(c) > 0))
    && (!needle || `${c.name} ${c.levelCode || ''} ${c.teacherName || ''}`.toLowerCase().includes(needle))
  ));

  const grouped = groupClassesByStage(filtered);
  const activeGridItems = [...grouped.inProgress, ...grouped.registration];
  const finishedItems = grouped.finished;
  const showFinishedOpen = openFinished || statusFilter === 'completed' || statusFilter === 'cancelled';

  const renderCardGrid = (list: AdminTrainingClass[]) => (
    <div className="tr-class-grid">
      {list.map((k) => (
        <ClassCard
          key={k.id}
          cls={k}
          canManage={canManageClass}
          hideTeacher={!canViewAll}
          startBusy={startClassMut.isPending}
          onOpen={() => onOpenClass(k.id)}
          onEdit={() => setEditModal({ cls: k, courseId: k.courseId })}
          onStart={() => startClassMut.mutate(k.id)}
        />
      ))}
    </div>
  );

  return (
    <div className="stack">
      {/* Class-focused KPI strip (managers/admins) */}
      {showKpis && (
        <div className="tr-kpi-strip">
          <Stat
            label={tr.flowKpi.inProgress}
            value={inProgressCount}
            tone="brand"
            active={statusFilter === 'in_progress' && !unmarkedOnly && !gradingOnly && !pendingOnly}
            onClick={() => { setPendingOnly(false); setUnmarkedOnly(false); setGradingOnly(false); setStatusFilter((s) => (s === 'in_progress' ? '' : 'in_progress')); }}
          />
          <Stat
            label={tr.flowKpi.openClasses}
            value={openClassCount}
            tone="success"
            active={statusFilter === 'open' && !unmarkedOnly && !gradingOnly && !pendingOnly}
            onClick={() => { setPendingOnly(false); setUnmarkedOnly(false); setGradingOnly(false); setStatusFilter((s) => (s === 'open' ? '' : 'open')); }}
          />
          <Stat
            label={tr.unmarkedKpi}
            value={unmarkedClassCount}
            tone={unmarkedClassCount > 0 ? 'danger' : 'neutral'}
            active={unmarkedOnly}
            onClick={() => { setStatusFilter(''); setPendingOnly(false); setGradingOnly(false); setUnmarkedOnly((v) => !v); }}
          />
          <Stat
            label={tr.gradingKpi}
            value={gradingClassCount}
            tone={gradingClassCount > 0 ? 'warning' : 'neutral'}
            active={gradingOnly}
            onClick={() => { setStatusFilter(''); setPendingOnly(false); setUnmarkedOnly(false); setGradingOnly((v) => !v); }}
          />
        </div>
      )}

      {canManageClass && (
        <div className="xbar" style={{ justifyContent: 'flex-end' }}>
          <button type="button" className="btn btn-primary" onClick={() => setEditModal({ cls: null, courseId: courseFilter || undefined })}>
            <Plus size={16} /> {tr.newClass}
          </button>
        </div>
      )}

      {/* Dynamic color-coded level chips */}
      <div className="tr-chips">
        <button type="button" className={`chip ${courseFilter === '' ? 'chip-on' : ''}`} aria-pressed={courseFilter === ''} onClick={() => setCourseFilter('')}>
          {tr.allCourses} <span className="chip-n">{visibleItems.length}</span>
        </button>
        {courses.map((c) => {
          const color = levelColor(c.levelCode, c.sortOrder);
          const n = courseCounts.get(c.id) || 0;
          if (!canViewAll && n === 0) return null;
          return (
            <button
              key={c.id}
              type="button"
              className={`chip tr-color-chip ${courseFilter === c.id ? 'chip-on' : ''}`}
              style={{ '--lc': color } as React.CSSProperties}
              aria-pressed={courseFilter === c.id}
              onClick={() => setCourseFilter(courseFilter === c.id ? '' : c.id)}>
              <span className="tr-dot" style={{ background: color }} aria-hidden />
              {c.levelCode || c.title}
              <span className="chip-n">{n}</span>
            </button>
          );
        })}
      </div>

      <div className="tr-filters">
        <label className="students-find" style={{ maxWidth: 230 }}>
          <Search size={15} aria-hidden />
          <input type="search" value={search} onChange={(e) => setSearch(e.target.value)} placeholder={tr.ws.classesSearchPh} aria-label={tr.ws.classesSearchPh} />
        </label>
        {canViewAll && schedules.length > 0 && (
          <select className="input" style={{ width: 'auto', minWidth: 150 }} aria-label={tr.scheduleType} value={scheduleFilter} onChange={(e) => setScheduleFilter(e.target.value)}>
            <option value="">{tr.ws.allScheduleTypes}</option>
            {schedules.map((s) => <option key={s.id} value={s.id}>{s.label}</option>)}
          </select>
        )}
        {canViewAll && teachers.length > 0 && (
          <select className="input" style={{ width: 'auto', minWidth: 150 }} aria-label={tr.teacher} value={teacherFilter} onChange={(e) => setTeacherFilter(e.target.value)}>
            <option value="">{tr.ws.attAllTeachers}</option>
            {teachers.map((t) => <option key={t.id} value={t.id}>{t.fullName}</option>)}
          </select>
        )}
        <div className="tr-chips">
          {(['', 'in_progress', 'open', 'completed'] as const).map((st) => (
            <button
              key={st || 'all'}
              type="button"
              className={`chip ${statusFilter === st && !pendingOnly ? 'chip-on' : ''}`}
              aria-pressed={statusFilter === st && !pendingOnly}
              onClick={() => { setPendingOnly(false); setStatusFilter(st); }}>
              {st ? (a.classStatus[st] || st) : tr.allStatuses}
            </button>
          ))}
          {statusFilter === 'full' || statusFilter === 'cancelled' ? (
            <button type="button" className="chip chip-on" aria-pressed onClick={() => setStatusFilter('')}>
              {a.classStatus[statusFilter] || statusFilter}
            </button>
          ) : null}
          {pendingOnly && (
            <button type="button" className="chip chip-on" aria-pressed onClick={() => setPendingOnly(false)}>
              {tr.filterPendingOnly}
            </button>
          )}
          {unmarkedOnly && (
            <button type="button" className="chip chip-on" aria-pressed onClick={() => setUnmarkedOnly(false)}>
              {tr.unmarkedKpi}
            </button>
          )}
          {gradingOnly && (
            <button type="button" className="chip chip-on" aria-pressed onClick={() => setGradingOnly(false)}>
              {tr.gradingKpi}
            </button>
          )}
        </div>
      </div>

      {allItems.length >= 200 && <small className="muted">{tr.classesLimitNote}</small>}

      {filtered.length === 0 ? (
        <EmptyState
          icon={<GraduationCap size={22} />}
          title={a.noClasses}
          action={canManageClass ? (
            <button type="button" className="btn btn-primary" onClick={() => setEditModal({ cls: null, courseId: courseFilter || undefined })}>
              <Plus size={16} /> {tr.newClass}
            </button>
          ) : undefined}
        />
      ) : (statusFilter || unmarkedOnly || gradingOnly || pendingOnly) ? (
        renderCardGrid(filtered)
      ) : (
        <div className="stack">
          {activeGridItems.length > 0 && renderCardGrid(activeGridItems)}
          {finishedItems.length > 0 && (
            <section className={`tr-stage-group ${showFinishedOpen ? 'tr-stage-open' : ''}`}>
              <button
                type="button"
                className="tr-stage-head"
                aria-expanded={showFinishedOpen}
                onClick={() => setOpenFinished((v) => !v)}>
                <ChevronRight size={16} className="tr-stage-chev" />
                <h3>{tr.stageGroups.finished}</h3>
                <span className="count">{finishedItems.length}</span>
              </button>
              {showFinishedOpen && renderCardGrid(finishedItems)}
            </section>
          )}
        </div>
      )}

      {editModal && (
        <ClassModal
          courseId={editModal.courseId}
          courses={courses}
          cls={editModal.cls}
          onClose={() => setEditModal(null)}
        />
      )}
    </div>
  );
}

export function ClassModal({ courseId, courses, cls, lockCourse, onClose }: {
  courseId?: string; courses?: TrainingCourse[]; cls: AdminTrainingClass | null; lockCourse?: boolean; onClose: () => void;
}) {
  const a = useAppT();
  const tr = useTrainingT();
  const toast = useToast();
  const errText = useTrainingError();
  const qc = useQueryClient();

  const scheds = useQuery({ queryKey: ['training', 'schedules'], queryFn: () => api.get<Page<TrainingScheduleType>>('/api/app/training/schedule-types') });
  const teachers = useQuery({ queryKey: ['training', 'teachers'], queryFn: () => api.get<Page<TrainingTeacher>>('/api/app/training/teachers') });
  const courseList = courses ?? [];

  const [selectedCourseId, setSelectedCourseId] = useState(cls?.courseId || courseId || '');
  const [name, setName] = useState(cls?.name || '');
  const [scheduleTypeId, setScheduleTypeId] = useState(cls?.scheduleType?.id || '');
  const [teacherId, setTeacherId] = useState(cls?.teacherId || '');
  const [startsOn, setStartsOn] = useState(cls?.startsOn || '');
  const [seats, setSeats] = useState(cls ? (cls.seats != null ? String(cls.seats) : '') : '15');
  const [fee, setFee] = useState(cls?.monthlyFee != null ? cls.monthlyFee.toLocaleString('en-US') : '');
  const [status, setStatus] = useState<string>(cls?.status || 'open');
  const [schedDays, setSchedDays] = useState(typeof cls?.schedule?.days === 'string' ? cls.schedule.days : '');
  const [schedTime, setSchedTime] = useState(typeof cls?.schedule?.time === 'string' ? cls.schedule.time : '');
  const [schedLocation, setSchedLocation] = useState(typeof cls?.schedule?.location === 'string' ? cls.schedule.location : '');
  const [genNow, setGenNow] = useState(false);
  const [weekdays, setWeekdays] = useState<number[]>([1, 3, 5]);
  const [genStart, setGenStart] = useState('18:30');
  const [genEnd, setGenEnd] = useState('20:30');
  const [genCount, setGenCount] = useState('12');
  const [confirmCancel, setConfirmCancel] = useState(false);

  const targetCourseId = cls?.courseId || selectedCourseId;
  // Seats can't go below the students already in the class, and a limit can't be cleared once set (the API keeps it).
  const minSeats = Math.max(1, cls?.seatsTaken ?? 0);
  const seatsParsed = parseOptionalInt(seats, minSeats);
  const seatsOk = seatsParsed.ok && !(cls?.seats != null && seatsParsed.value === null);
  // The contract prints the fee, so a new class needs one. An older class can still be saved without, and a fee can't be cleared.
  const feeParsed = parseOptionalInt(fee.replace(/[\s,₮]/g, ''), 1000, 100_000_000);
  const feeOk = feeParsed.ok && (feeParsed.value !== null || (!!cls && cls.monthlyFee == null));
  const effectiveStartDate = startsOn || todayUlatYmd();
  const genNeedsTeacher = !cls && genNow && !teacherId;
  const genOk = !genNow || (!genNeedsTeacher && validateGenerateSessions({ startDate: effectiveStartDate, weekdays, startTime: genStart, endTime: genEnd, count: genCount }));

  const toggleWeekday = (wd: number) => {
    const next = weekdays.includes(wd) ? weekdays.filter((x) => x !== wd) : [...weekdays, wd].sort((x, y) => x - y);
    setWeekdays(next);
    if (!cls) {
      setSchedDays(next.map((d) => tr.weekdays.find((w) => w.value === d)?.label || String(d)).join(', '));
      setSchedTime(`${genStart}–${genEnd}`);
    }
  };

  const save = useMutation({
    mutationFn: async () => {
      const mergedSchedule = mergeClassSchedule(cls?.schedule, { days: schedDays, time: schedTime, location: schedLocation });
      const body: Record<string, unknown> = {
        name: name.trim(),
        scheduleTypeId: scheduleTypeId || '',
        teacherId: teacherId || '',
        startsOn: startsOn || '',
        schedule: mergedSchedule,
        ...(seatsParsed.ok && seatsParsed.value !== null ? { seats: seatsParsed.value } : {}),
        ...(feeParsed.ok && feeParsed.value !== null ? { monthlyFee: feeParsed.value } : {}),
        status,
      };
      const saved = cls
        ? await api.patch<TrainingClass>(`/api/app/training/classes/${cls.id}`, body)
        : await api.post<TrainingClass>(`/api/app/training/courses/${targetCourseId}/classes`, body);
      let genCreated = 0;
      let genError: unknown = null;
      if (!cls && genNow) {
        try {
          const res = await api.post<{ created: number; skipped: number }>(`/api/app/training/classes/${saved.id}/sessions/generate`, {
            startDate: effectiveStartDate,
            weekdays,
            startTime: genStart,
            endTime: genEnd,
            count: Number(genCount),
            titlePrefix: name.trim(),
            locationOrLink: schedLocation.trim(),
            ...(teacherId ? { teacherId } : {}),
          });
          genCreated = res.created;
        } catch (e) {
          genError = e;
        }
      }
      return { saved, genCreated, genError };
    },
    onSuccess: ({ saved, genCreated, genError }) => {
      qc.invalidateQueries({ queryKey: ['training', 'classes'] });
      qc.invalidateQueries({ queryKey: ['training', 'sessions'] });
      qc.invalidateQueries({ queryKey: ['training', 'class', saved.id] });
      qc.invalidateQueries({ queryKey: ['training', 'course', targetCourseId] });
      qc.invalidateQueries({ queryKey: ['training', 'courses'] });
      qc.invalidateQueries({ queryKey: ['training', 'students'] });
      qc.invalidateQueries({ queryKey: ['training', 'student'] });
      if (genError) {
        toast(`${a.saved} · ${errText(genError)}`, 'error');
      } else {
        toast(genCreated > 0 ? tr.genResult(genCreated, 0) : a.saved);
      }
      onClose();
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  const pickedCourse = courseList.find((c) => c.id === selectedCourseId);

  return (
    <>
    <Modal title={cls ? tr.editClass : tr.addClass} onClose={onClose}
      footer={
        <>
          <button type="button" className="btn" onClick={onClose}>{a.cancel}</button>
          <button type="button" className="btn btn-primary" disabled={!name.trim() || !targetCourseId || !seatsOk || !feeOk || !genOk || save.isPending} onClick={() => {
              // Cancelling a class withdraws its students and cancels its requests (the API does it in the same save).
              if (cls && status === 'cancelled' && cls.status !== 'cancelled' && cls.seatsTaken > 0) {
                setConfirmCancel(true);
                return;
              }
              save.mutate();
            }}>
            {a.save}
          </button>
        </>
      }>
      <div className="stack">
        {!cls && !lockCourse && (
          <label className="form-row">
            <span className="form-label">{tr.courseTemplate} *</span>
            <select className="input" value={selectedCourseId} onChange={(e) => setSelectedCourseId(e.target.value)}>
              <option value="">{tr.pickCourseTemplate}</option>
              {courseList.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.levelCode ? `${c.levelCode} · ${c.title}` : c.title} ({tr.versionBadge(c.curriculumVersion)} · {tr.stepsCount(c.stepCount)}{!c.active ? ` · ${tr.hidden}` : ''})
                </option>
              ))}
            </select>
            {pickedCourse && (
              <small className="muted">{tr.pinnedCurriculum(pickedCourse.curriculumVersion, pickedCourse.stepCount)}</small>
            )}
          </label>
        )}
        <label className="form-row"><span className="form-label">{tr.className} *</span>
          <input className="input" value={name} placeholder={tr.classNamePh} onChange={(e) => setName(e.target.value)} autoFocus /></label>
        <div className="tr-grid-2">
          <label className="form-row"><span className="form-label">{tr.scheduleType}</span>
            <select className="input" value={scheduleTypeId} onChange={(e) => setScheduleTypeId(e.target.value)}>
              <option value="">{tr.scheduleNone}</option>
              {(scheds.data?.items || []).map((s) => (
                <option key={s.id} value={s.id}>{s.label}{s.comingSoon ? ` (${tr.comingSoon})` : ''}</option>
              ))}
            </select></label>
          <label className="form-row"><span className="form-label">{tr.teacher}</span>
            <TeacherSelect
              value={teacherId}
              onChange={setTeacherId}
              teachers={teachers.data?.items || []}
              fallbackId={cls?.teacherId}
              fallbackName={cls?.teacherName}
              emptyLabel={tr.teacherNone}
            />
          </label>
        </div>
        <div className="tr-grid-3">
          <label className="form-row"><span className="form-label">{tr.startsOn}</span>
            <input className="input" type="date" value={startsOn} onChange={(e) => setStartsOn(e.target.value)} /></label>
          <label className="form-row"><span className="form-label">{tr.seats}</span>
            <input className="input" type="number" min={minSeats} step={1} value={seats} onChange={(e) => setSeats(e.target.value)}
              aria-invalid={!seatsOk} />
            {!seatsOk && <small className="muted">{tr.seatsMin(minSeats)}</small>}</label>
          <label className="form-row"><span className="form-label">{tr.monthlyFee}{cls ? '' : ' *'}</span>
            <input className="input" inputMode="numeric" value={fee} placeholder="330,000" onChange={(e) => setFee(e.target.value)}
              onBlur={() => { if (feeParsed.ok && feeParsed.value !== null) setFee(feeParsed.value.toLocaleString('en-US')); }}
              aria-invalid={fee.trim() !== '' && !feeOk} />
            <small className="muted">{fee.trim() !== '' && !feeOk ? tr.monthlyFeeWrong : tr.monthlyFeeHint}</small></label>
          <label className="form-row"><span className="form-label">{tr.status}</span>
            <select className="input" value={status} onChange={(e) => setStatus(e.target.value)}>
              {(cls ? (['open', 'full', 'in_progress', 'completed', 'cancelled'] as const) : (['open', 'in_progress'] as const)).map((s) => (
                <option key={s} value={s}>{a.classStatus[s] || s}</option>
              ))}
            </select></label>
        </div>
        <div className="tr-grid-2">
          <label className="form-row"><span className="form-label">{tr.scheduleDays}</span>
            <input className="input" value={schedDays} placeholder={tr.scheduleDaysPh} onChange={(e) => setSchedDays(e.target.value)} /></label>
          <label className="form-row"><span className="form-label">{tr.scheduleTime}</span>
            <input className="input" value={schedTime} placeholder={tr.scheduleTimePh} onChange={(e) => setSchedTime(e.target.value)} /></label>
        </div>
        <label className="form-row"><span className="form-label">{tr.scheduleLocation}</span>
          <input className="input" value={schedLocation} placeholder={tr.scheduleLocationPh} onChange={(e) => setSchedLocation(e.target.value)} /></label>
        {!cls && (
          <div className="tr-panel" style={{ gap: 10 }}>
            <label className="check" style={{ fontWeight: 600 }}>
              <input type="checkbox" checked={genNow} onChange={(e) => setGenNow(e.target.checked)} />
              <span>{tr.ws.genSessionsNow}</span>
            </label>
            <small className="muted">{tr.ws.genSessionsHint}</small>
            {genNeedsTeacher && <small className="text-warning">{tr.genTeacherRequired}</small>}
            {genNow && (
              <div className="stack-sm">
                <div className="tr-chips">
                  {tr.weekdays.map((wd) => (
                    <button
                      key={wd.value}
                      type="button"
                      className={`chip ${weekdays.includes(wd.value) ? 'chip-on' : ''}`}
                      aria-pressed={weekdays.includes(wd.value)}
                      onClick={() => toggleWeekday(wd.value)}>
                      {wd.label}
                    </button>
                  ))}
                </div>
                <div className="tr-grid-3">
                  <label className="form-row"><span className="form-label">{tr.genStartTime}</span>
                    <input className="input" type="time" value={genStart} onChange={(e) => { setGenStart(e.target.value); setSchedTime(`${e.target.value}–${genEnd}`); }} /></label>
                  <label className="form-row"><span className="form-label">{tr.genEndTime}</span>
                    <input className="input" type="time" value={genEnd} onChange={(e) => { setGenEnd(e.target.value); setSchedTime(`${genStart}–${e.target.value}`); }} /></label>
                  <label className="form-row"><span className="form-label">{tr.genCount}</span>
                    <input className="input" type="number" min={1} max={60} value={genCount} onChange={(e) => setGenCount(e.target.value)} /></label>
                </div>
              </div>
            )}
          </div>
        )}
      </div>
    </Modal>
    <TrainingConfirmModal
      open={confirmCancel}
      message={tr.cancelClassConfirm(cls?.seatsTaken || 0)}
      danger
      busy={save.isPending}
      onClose={() => setConfirmCancel(false)}
      onConfirm={() => { setConfirmCancel(false); save.mutate(); }}
    />
    </>
  );
}
