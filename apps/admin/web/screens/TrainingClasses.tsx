// Top-level Ангиуд (/training/classes) tab + reusable ClassModal (create/edit class instance from a course template).
import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { GraduationCap, Pencil, Plus } from 'lucide-react';
import { api, qs } from '../api';
import { useAppT } from '../appText';
import { useTrainingT } from '../trainingText';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import { Badge, EmptyState, Modal, Progress, Skeleton, useToast } from '../components/ui';
import { AppError } from '../components/AppPanel';
import { ClassWorkspaceModal } from './TrainingClassWorkspace';
import type {
  AdminTrainingClass, Page, TrainingClass, TrainingCourse, TrainingOverview, TrainingScheduleType, TrainingTeacher,
} from '../../shared/appapi';

export const CLASS_TONE: Record<string, 'success' | 'warning' | 'brand' | 'neutral' | 'danger'> = {
  open: 'success', full: 'warning', in_progress: 'brand', completed: 'neutral', cancelled: 'danger',
};

export function ClassesTab({ canManage, readOnly }: { canManage: boolean; readOnly: boolean }) {
  const a = useAppT();
  const tr = useTrainingT();
  const { lang } = useT();
  const [courseFilter, setCourseFilter] = useState('');
  const [statusFilter, setStatusFilter] = useState('');
  const [openClass, setOpenClass] = useState<{ id: string; name: string } | null>(null);
  const [editModal, setEditModal] = useState<{ cls: TrainingClass | null; courseId?: string } | null>(null);

  const coursesQ = useQuery({
    queryKey: ['training', 'courses'],
    queryFn: () => api.get<TrainingOverview>('/api/app/training/courses'),
  });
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
        <div className="app-classes" style={{ padding: 0 }}>
          {items.map((k) => {
            const schedDays = typeof k.schedule?.days === 'string' ? k.schedule.days : '';
            const schedTime = typeof k.schedule?.time === 'string' ? k.schedule.time : '';
            return (
              <div key={k.id} style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                <button type="button" className="app-class" style={{ flex: 1 }} onClick={() => setOpenClass({ id: k.id, name: k.name })}>
                  <span className="xcourse-level" style={{ minWidth: 44, fontSize: 13 }}>{k.levelCode || '–'}</span>
                  <span className="app-class-main">
                    <span style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
                      <b>{k.name}</b>
                      <span className="xtag">{tr.versionBadge(k.curriculumVersion)}</span>
                      <span className="xtag">{tr.sessionsN(k.sessionCount)}</span>
                    </span>
                    <small className="muted">
                      {[
                        k.scheduleType?.label,
                        [schedDays, schedTime].filter(Boolean).join(' '),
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
                  <button type="button" className="btn btn-ghost btn-sm" onClick={() => setEditModal({ cls: k, courseId: k.courseId })} aria-label={tr.editClass}>
                    <Pencil size={14} />
                  </button>
                )}
              </div>
            );
          })}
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
  const qc = useQueryClient();

  const scheds = useQuery({ queryKey: ['training', 'schedules'], queryFn: () => api.get<Page<TrainingScheduleType>>('/api/app/training/schedule-types') });
  const teachers = useQuery({ queryKey: ['training', 'teachers'], queryFn: () => api.get<Page<TrainingTeacher>>('/api/app/training/teachers') });
  const coursesFallback = useQuery({
    queryKey: ['training', 'courses'],
    enabled: !cls && !lockCourse && !courses,
    queryFn: () => api.get<TrainingOverview>('/api/app/training/courses'),
  });
  const courseList = courses ?? coursesFallback.data?.items ?? [];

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

  const save = useMutation({
    mutationFn: () => {
      const parsedSeats = seats.trim() ? Number(seats) : undefined;
      // Preserve any unknown keys already stored in cls.schedule while updating days/time/location.
      const mergedSchedule: Record<string, unknown> = { ...(cls?.schedule || {}) };
      if (schedDays.trim()) mergedSchedule.days = schedDays.trim(); else delete mergedSchedule.days;
      if (schedTime.trim()) mergedSchedule.time = schedTime.trim(); else delete mergedSchedule.time;
      if (schedLocation.trim()) mergedSchedule.location = schedLocation.trim(); else delete mergedSchedule.location;

      const body: Record<string, unknown> = {
        name: name.trim(),
        scheduleTypeId: scheduleTypeId || '',
        teacherId: teacherId || '',
        startsOn: startsOn || '',
        schedule: mergedSchedule,
        ...(parsedSeats !== undefined && !Number.isNaN(parsedSeats) ? { seats: parsedSeats } : {}),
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
      toast(a.saved);
      onClose();
    },
    onError: (e) => toast(e instanceof Error ? e.message : String(e), 'error'),
  });

  const pickedCourse = courseList.find((c) => c.id === selectedCourseId);

  return (
    <Modal title={cls ? tr.editClass : tr.addClass} onClose={onClose}
      footer={
        <>
          <button type="button" className="btn" onClick={onClose}>{a.cancel}</button>
          <button type="button" className="btn btn-primary" disabled={!name.trim() || !targetCourseId || save.isPending} onClick={() => save.mutate()}>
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
        <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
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
