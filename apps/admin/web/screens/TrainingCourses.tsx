// Курс & Хөтөлбөр (/training/courses): Course templates, versioned curriculum editor, and course-scoped class list.
import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  Archive, ArrowDown, ArrowRight, ArrowUp, BookOpen, ChevronDown, GraduationCap, Pencil, Plus, Trash2,
} from 'lucide-react';
import { api } from '../api';
import { useAppT } from '../appText';
import { useTrainingT } from '../trainingText';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import { Badge, Callout, EmptyState, Modal, Progress, Skeleton, useToast } from '../components/ui';
import { AppError } from '../components/AppPanel';
import { CLASS_TONE, ClassModal } from './TrainingClasses';
import { ClassWorkspaceModal } from './TrainingClassWorkspace';
import type {
  CourseStepsResult, TrainingClass, TrainingCourse, TrainingDetail, TrainingOverview,
} from '../../shared/appapi';

export function CoursesTab({ canManage, readOnly }: { canManage: boolean; readOnly: boolean }) {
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
        <p className="xbar-text">{tr.coursesIntro}</p>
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
                        <span className="xtag">{tr.versionBadge(c.curriculumVersion)} · {tr.stepsCount(c.stepCount)}</span>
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
                {on && <CourseTemplatePanel course={c} canManage={canManage} readOnly={readOnly} onAddClass={() => setAddClassCourse(c)} />}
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
        <ClassModal courseId={addClassCourse.id} cls={null} lockCourse onClose={() => setAddClassCourse(null)} />
      )}
    </div>
  );
}

function CourseTemplatePanel({ course, canManage, readOnly, onAddClass }: {
  course: TrainingCourse; canManage: boolean; readOnly: boolean; onAddClass: () => void;
}) {
  const a = useAppT();
  const tr = useTrainingT();
  const { lang } = useT();
  const q = useQuery({
    queryKey: ['training', 'course', course.id],
    queryFn: () => api.get<TrainingDetail>(`/api/app/training/courses/${course.id}`),
  });
  const [openClass, setOpenClass] = useState<{ id: string; name: string } | null>(null);
  const [editCls, setEditCls] = useState<TrainingClass | null>(null);
  const [editSteps, setEditSteps] = useState(false);

  if (q.isLoading) return <div className="app-classes"><Skeleton lines={3} /></div>;
  if (q.error) return <div className="app-classes"><AppError error={q.error} onRetry={() => q.refetch()} /></div>;
  const detail = q.data!;
  const classes = detail.classes;

  return (
    <div className="app-classes" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      {/* Template curriculum steps section */}
      <div style={{ display: 'flex', flexDirection: 'column', gap: 8, paddingBottom: 10, borderBottom: '1px solid var(--border)' }}>
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8, flexWrap: 'wrap' }}>
          <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6, fontSize: 13, fontWeight: 600 }}>
            <BookOpen size={14} /> {tr.curriculumTitle}
            <span className="xtag">{tr.versionBadge(detail.curriculumVersion)}</span>
          </span>
          {canManage && (
            <button type="button" className="btn btn-sm" onClick={() => setEditSteps(true)}>
              <Pencil size={13} /> {tr.editCurriculum}
            </button>
          )}
        </div>
        {detail.steps.length === 0 ? (
          <p className="muted small" style={{ margin: 0 }}>{tr.curriculumNoSteps}</p>
        ) : (
          <ol style={{ margin: 0, paddingLeft: 20, display: 'flex', flexDirection: 'column', gap: 4, fontSize: 13 }}>
            {detail.steps.map((s) => (
              <li key={s.id}>
                <b>{s.title}</b>
                {s.description && <span className="muted"> — {s.description}</span>}
              </li>
            ))}
          </ol>
        )}
      </div>

      {/* Instantiated classes under this course */}
      <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
          <span style={{ fontSize: 13, fontWeight: 600 }}>{tr.tabs.classes} ({classes.length})</span>
          {canManage && (
            <button type="button" className="btn btn-ghost btn-sm" onClick={onAddClass}>
              <Plus size={13} /> {tr.addClass}
            </button>
          )}
        </div>
        {classes.length === 0 ? <p className="muted small" style={{ margin: 0 }}>{a.noClasses}</p> : classes.map((k) => (
          <div key={k.id} style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
            <button type="button" className="app-class" style={{ flex: 1 }} onClick={() => setOpenClass({ id: k.id, name: k.name })}>
              <span className="app-class-main">
                <span style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
                  <b>{k.name}</b>
                  <span className="xtag">{tr.versionBadge(k.curriculumVersion)}</span>
                </span>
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
      </div>

      {openClass && (
        <ClassWorkspaceModal
          classId={openClass.id}
          initialTitle={openClass.name}
          readOnly={readOnly}
          onClose={() => setOpenClass(null)}
        />
      )}
      {editCls && <ClassModal courseId={course.id} cls={editCls} lockCourse onClose={() => setEditCls(null)} />}
      {editSteps && <CurriculumEditorModal detail={detail} onClose={() => setEditSteps(false)} />}
    </div>
  );
}

function CurriculumEditorModal({ detail, onClose }: { detail: TrainingDetail; onClose: () => void }) {
  const a = useAppT();
  const tr = useTrainingT();
  const toast = useToast();
  const qc = useQueryClient();
  const [rows, setRows] = useState<{ key: string; title: string; description: string }[]>(() =>
    detail.steps.map((s) => ({ key: s.id, title: s.title, description: s.description })),
  );

  const addRow = () => setRows((cur) => [...cur, { key: `new-${Date.now()}-${cur.length}`, title: '', description: '' }]);
  const updateRow = (idx: number, patch: Partial<{ title: string; description: string }>) =>
    setRows((cur) => cur.map((r, i) => (i === idx ? { ...r, ...patch } : r)));
  const moveRow = (idx: number, dir: -1 | 1) =>
    setRows((cur) => {
      const target = idx + dir;
      if (target < 0 || target >= cur.length) return cur;
      const next = [...cur];
      [next[idx], next[target]] = [next[target], next[idx]];
      return next;
    });
  const removeRow = (idx: number) => setRows((cur) => cur.filter((_, i) => i !== idx));

  const hasEmptyTitle = rows.some((r) => !r.title.trim());
  const isDirty = rows.length !== detail.steps.length || rows.some((r, i) => (
    r.title.trim() !== detail.steps[i].title || r.description.trim() !== detail.steps[i].description
  ));

  const save = useMutation({
    mutationFn: () => api.put<CourseStepsResult>(`/api/app/training/courses/${detail.id}/steps`, {
      steps: rows.map((r) => ({ title: r.title.trim(), description: r.description.trim() })),
    }),
    onSuccess: (res) => {
      qc.invalidateQueries({ queryKey: ['training', 'course', detail.id] });
      qc.invalidateQueries({ queryKey: ['training', 'courses'] });
      toast(tr.curriculumSaved(res.curriculumVersion));
      onClose();
    },
    onError: (e) => toast(e instanceof Error ? e.message : String(e), 'error'),
  });

  const handleSave = () => {
    if (rows.length === 0 && detail.steps.length > 0 && !window.confirm(tr.clearCurriculumConfirm)) return;
    save.mutate();
  };

  return (
    <Modal title={`${tr.editCurriculum} · ${detail.levelCode || detail.title}`} onClose={onClose} size="lg"
      footer={
        <>
          <button type="button" className="btn btn-ghost" style={{ marginRight: 'auto' }} disabled={rows.length >= 50 || save.isPending} onClick={addRow}>
            <Plus size={14} /> {tr.addStep}
          </button>
          <button type="button" className="btn" onClick={onClose}>{a.cancel}</button>
          <button type="button" className="btn btn-primary" disabled={!isDirty || hasEmptyTitle || save.isPending} onClick={handleSave}>
            {a.save}
          </button>
        </>
      }>
      <div className="stack">
        <Callout tone="info">{tr.curriculumVersionNote}</Callout>
        {rows.length === 0 ? (
          <p className="muted small">{tr.curriculumNoSteps}</p>
        ) : (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
            {rows.map((r, idx) => (
              <div key={r.key} style={{ display: 'grid', gridTemplateColumns: '28px 1fr auto', gap: 8, alignItems: 'start', padding: 10, border: '1px solid var(--border)', borderRadius: 8 }}>
                <span className="muted" style={{ fontWeight: 600, paddingTop: 6 }}>{idx + 1}.</span>
                <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                  <input
                    className="input"
                    value={r.title}
                    placeholder={tr.stepTitlePh}
                    onChange={(e) => updateRow(idx, { title: e.target.value })}
                  />
                  <input
                    className="input"
                    value={r.description}
                    placeholder={tr.stepDescPh}
                    onChange={(e) => updateRow(idx, { description: e.target.value })}
                  />
                </div>
                <span className="row-actions">
                  <button type="button" className="btn btn-ghost btn-sm" disabled={idx === 0} onClick={() => moveRow(idx, -1)} aria-label={tr.moveUp}>
                    <ArrowUp size={13} />
                  </button>
                  <button type="button" className="btn btn-ghost btn-sm" disabled={idx === rows.length - 1} onClick={() => moveRow(idx, 1)} aria-label={tr.moveDown}>
                    <ArrowDown size={13} />
                  </button>
                  <button type="button" className="btn btn-ghost btn-sm" onClick={() => removeRow(idx)} aria-label={tr.removeStep}>
                    <Trash2 size={13} />
                  </button>
                </span>
              </div>
            ))}
          </div>
        )}
      </div>
    </Modal>
  );
}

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
      qc.invalidateQueries({ queryKey: ['training', 'classes'] });
      qc.invalidateQueries({ queryKey: ['training', 'class'] });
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
      qc.invalidateQueries({ queryKey: ['training', 'classes'] });
      qc.invalidateQueries({ queryKey: ['training', 'class'] });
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
