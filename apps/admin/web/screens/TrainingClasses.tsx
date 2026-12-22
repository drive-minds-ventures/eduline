// Top-level Ангиуд (/training/classes) tab + reusable ClassModal (create/edit class instance from a course template).
import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { GraduationCap, Pencil, Plus } from 'lucide-react';
import { api, qs } from '../api';
import { KeptNote, useRemembered } from '../data/remember';
import { useAppT } from '../appText';
import { useTrainingError, useTrainingT } from '../trainingText';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import { Badge, EmptyState, Modal, Progress, Skeleton, useToast } from '../components/ui';
import { AppError } from '../components/AppPanel';
import { ClassWorkspaceModal } from './TrainingClassWorkspace';
import { mergeClassSchedule, parseOptionalInt } from './trainingHelpers';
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

export function ClassRow({ cls, levelCode, sessionCount, canManage, onOpen, onEdit }: {
  cls: TrainingClass;
  levelCode?: string | null;
  sessionCount?: number;
  canManage: boolean;
  onOpen: () => void;
  onEdit: () => void;
}) {
  const a = useAppT();
  const tr = useTrainingT();
  const { lang } = useT();
  const schedDays = typeof cls.schedule?.days === 'string' ? cls.schedule.days : '';
  const schedTime = typeof cls.schedule?.time === 'string' ? cls.schedule.time : '';
  const showLevel = levelCode !== undefined;

  return (
    <div className="tr-class-row">
      <button type="button" className={showLevel ? 'app-class app-class-with-level' : 'app-class'} onClick={onOpen}>
        {showLevel && <span className="xcourse-level">{levelCode || '–'}</span>}
        <span className="app-class-main">
          <span className="app-class-title">
            <b>{cls.name}</b>
            <span className="xtag">{tr.versionBadge(cls.curriculumVersion)}</span>
            {sessionCount !== undefined && <span className="xtag">{tr.sessionsN(sessionCount)}</span>}
          </span>
          <small className="muted">
            {[
              cls.scheduleType?.label,
              [schedDays, schedTime].filter(Boolean).join(' '),
              cls.teacherName && `${a.teacher}: ${cls.teacherName}`,
              cls.startsOn && `${a.starts} ${shortDate(cls.startsOn, lang)}`,
            ].filter(Boolean).join(' · ')}
          </small>
        </span>
        <span className="app-class-seats">
          {cls.seats ? <Progress value={cls.seatsTaken} total={cls.seats} tone={cls.seatsTaken >= cls.seats ? 'warning' : 'brand'} label={a.seatsOf(cls.seatsTaken, cls.seats)} /> : null}
          <small>{a.seatsOf(cls.seatsTaken, cls.seats)}</small>
        </span>
        <Badge tone={CLASS_TONE[cls.status] || 'neutral'}>{a.classStatus[cls.status] || cls.status}</Badge>
      </button>
      {canManage && (
        <button type="button" className="btn btn-ghost btn-sm" onClick={onEdit} aria-label={tr.editClass}>
          <Pencil size={14} />
        </button>
      )}
    </div>
  );
}

export function ClassesTab({ canManage, readOnly }: { canManage: boolean; readOnly: boolean }) {
  const a = useAppT();
  const tr = useTrainingT();
  const [keptCourse, setCourseFilter] = useRemembered('training/classes/course', '');
  const [statusFilter, setStatusFilter] = useRemembered('training/classes/status', '', { valid: (v) => ['in_progress', 'open', 'full', 'completed', 'cancelled'].includes(v) });
  const [openClass, setOpenClass] = useState<{ id: string; name: string } | null>(null);
  const [editModal, setEditModal] = useState<{ cls: TrainingClass | null; courseId?: string } | null>(null);

  const coursesQ = useQuery({
    queryKey: ['training', 'courses'],
    queryFn: () => api.get<TrainingOverview>('/api/app/training/courses'),
  });
  // A remembered course may be gone since
  const courseFilter = coursesQ.data && !coursesQ.data.items.some((x) => x.id === keptCourse) ? '' : keptCourse;
  const classesQ = useQuery({
    queryKey: ['training', 'classes', courseFilter, statusFilter],
    queryFn: () => api.get<Page<AdminTrainingClass>>(
      `/api/app/training/classes${courseFilter || statusFilter ? `?${qs({ courseId: courseFilter || undefined, status: statusFilter || undefined })}` : ''}`,
    ),
  });

  if (classesQ.isLoading) return <Skeleton lines={4} />;
  if (classesQ.error) return <AppError error={classesQ.error} onRetry={() => classesQ.refetch()} />;
  const items = classesQ.data?.items || [];
  const courses = coursesQ.data?.items || [];

  return (
    <div className="stack">
      <div className="xbar">
        <p className="xbar-text">{tr.classesIntro}</p>
        {canManage && (
          <button type="button" className="btn btn-primary" onClick={() => setEditModal({ cls: null, courseId: courseFilter || undefined })}>
            <Plus size={16} /> {tr.newClass}
          </button>
        )}
      </div>

      <KeptNote on={[courseFilter, statusFilter].filter(Boolean).join()} onClear={() => { setCourseFilter(''); setStatusFilter(''); }} />
      <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'center' }}>
        <select className="input" style={{ width: 'auto', minWidth: 180 }} aria-label={tr.allCourses} value={courseFilter} onChange={(e) => setCourseFilter(e.target.value)}>
          <option value="">{tr.allCourses}</option>
          {courses.map((c) => (
            <option key={c.id} value={c.id}>{c.levelCode ? `${c.levelCode} · ${c.title}` : c.title}</option>
          ))}
        </select>
        <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
          {(['', 'in_progress', 'open', 'full', 'completed', 'cancelled'] as const).map((st) => (
            <button
              key={st || 'all'}
              type="button"
              className={`chip ${statusFilter === st ? 'chip-on' : ''}`}
              aria-pressed={statusFilter === st}
              onClick={() => setStatusFilter(st)}>
              {st ? (a.classStatus[st] || st) : tr.allStatuses}
            </button>
          ))}
        </div>
      </div>

      {items.length === 0 ? (
        <EmptyState
          icon={<GraduationCap size={22} />}
          title={a.noClasses}
          action={canManage ? (
            <button type="button" className="btn btn-primary" onClick={() => setEditModal({ cls: null, courseId: courseFilter || undefined })}>
              <Plus size={16} /> {tr.newClass}
            </button>
          ) : undefined}
        />
      ) : (
        <div className="tr-class-list">
          {items.map((k) => (
            <ClassRow
              key={k.id}
              cls={k}
              levelCode={k.levelCode}
              sessionCount={k.sessionCount}
              canManage={canManage}
              onOpen={() => setOpenClass({ id: k.id, name: k.name })}
              onEdit={() => setEditModal({ cls: k, courseId: k.courseId })}
            />
          ))}
        </div>
      )}

      {openClass && (
        <ClassWorkspaceModal
          classId={openClass.id}
          initialTitle={openClass.name}
          readOnly={readOnly}
          onClose={() => setOpenClass(null)}
        />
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
  courseId?: string; courses?: TrainingCourse[]; cls: TrainingClass | null; lockCourse?: boolean; onClose: () => void;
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
  const [status, setStatus] = useState<string>(cls?.status || 'open');
  const [schedDays, setSchedDays] = useState(typeof cls?.schedule?.days === 'string' ? cls.schedule.days : '');
  const [schedTime, setSchedTime] = useState(typeof cls?.schedule?.time === 'string' ? cls.schedule.time : '');
  const [schedLocation, setSchedLocation] = useState(typeof cls?.schedule?.location === 'string' ? cls.schedule.location : '');

  const targetCourseId = cls?.courseId || selectedCourseId;
  // Seats can't go below the students already in the class, and a limit can't be cleared once set (the API keeps it).
  const minSeats = Math.max(1, cls?.seatsTaken ?? 0);
  const seatsParsed = parseOptionalInt(seats, minSeats);
  const seatsOk = seatsParsed.ok && !(cls?.seats != null && seatsParsed.value === null);

  const save = useMutation({
    mutationFn: () => {
      const mergedSchedule = mergeClassSchedule(cls?.schedule, { days: schedDays, time: schedTime, location: schedLocation });
      const body: Record<string, unknown> = {
        name: name.trim(),
        scheduleTypeId: scheduleTypeId || '',
        teacherId: teacherId || '',
        startsOn: startsOn || '',
        schedule: mergedSchedule,
        ...(seatsParsed.ok && seatsParsed.value !== null ? { seats: seatsParsed.value } : {}),
        status,
      };
      return cls
        ? api.patch<TrainingClass>(`/api/app/training/classes/${cls.id}`, body)
        : api.post<TrainingClass>(`/api/app/training/courses/${targetCourseId}/classes`, body);
    },
    onSuccess: (saved) => {
      qc.invalidateQueries({ queryKey: ['training', 'classes'] });
      qc.invalidateQueries({ queryKey: ['training', 'class', saved.id] });
      qc.invalidateQueries({ queryKey: ['training', 'course', targetCourseId] });
      qc.invalidateQueries({ queryKey: ['training', 'courses'] });
      qc.invalidateQueries({ queryKey: ['training', 'students'] });
      toast(a.saved);
      onClose();
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  const pickedCourse = courseList.find((c) => c.id === selectedCourseId);

  return (
    <Modal title={cls ? tr.editClass : tr.addClass} onClose={onClose}
      footer={
        <>
          <button type="button" className="btn" onClick={onClose}>{a.cancel}</button>
          <button type="button" className="btn btn-primary" disabled={!name.trim() || !targetCourseId || !seatsOk || save.isPending} onClick={() => {
              // Cancelling a class withdraws its students and cancels its requests (the API does it in the same save).
              if (cls && status === 'cancelled' && cls.status !== 'cancelled' && cls.seatsTaken > 0
                && !window.confirm(tr.cancelClassConfirm(cls.seatsTaken))) return;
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
          <label className="form-row"><span className="form-label">{tr.status}</span>
            <select className="input" value={status} onChange={(e) => setStatus(e.target.value)}>
              {(['open', 'full', 'in_progress', 'completed', 'cancelled'] as const).map((s) => (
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
      </div>
    </Modal>
  );
}
