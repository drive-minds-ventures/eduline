// Top-level Сургалт (/training) workspace shell for teachers (surgalt staff), managers, and admins.
// Organized left-to-right around the training flow:
//   - Ангиуд (/training/classes): live class cohorts grouped by lifecycle stage
//   - Хөтөлбөр & Тохиргоо (/training/setup): course templates, schedule types & automated placement test builder
// A single URL-driven right-hand <Drawer> (?class=<id>&student=<id>) hosts Class and Student side cards.
import { useState } from 'react';
import { NavLink, Navigate, Route, Routes, useSearchParams } from 'react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { BookOpen, Calendar, GraduationCap, Pencil, Plus, Users } from 'lucide-react';
import { api, qs } from '../api';
import { useAppT } from '../appText';
import { useTrainingError, useTrainingT } from '../trainingText';
import { type Me } from '../lib';
import { Badge, Callout, EmptyState, ErrorBox, Modal, PageHeader, Segmented, Skeleton, useToast } from '../components/ui';
import { AppError, useAppAccess } from '../components/AppPanel';
import { TrainingConfirmModal } from '../components/TrainingConfirm';
import { useOpenTraining } from '../components/TrainingDrawerHost';
import { ClassesTab } from './TrainingClasses';
import { CoursesTab } from './TrainingCourses';
import { TeachersTab } from './TrainingTeachers';
import { useClassPay } from '../classPayText';
import { PlacementTestTab } from './TrainingPlacementTest';
import { fetchAllPages, parseOptionalInt, trainingPerms } from './trainingHelpers';
import type { PlacementAssessment } from '@eduline/api';
import type { AdminTrainingSession, Page, TrainingScheduleType } from '../../shared/appapi';

/** Placement meetings students of an app before 1.4.0 asked for, not finished yet. */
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
  const { openClass } = useOpenTraining();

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

  return (
    <div className="page">
      <PageHeader title={tr.title} subtitle={tr.sub} />
      {readOnly && <Callout tone="info">{tr.readOnly}</Callout>}
      <nav className="tabs tabs-nav" aria-label={tr.title}>
        <NavLink to="/training/classes"><Users size={15} /> {tr.tabs.classes}</NavLink>
        <NavLink to="/training/setup">
          <BookOpen size={15} /> {canManage ? tr.tabs.setup : tr.tabs.curriculum}
        </NavLink>
      </nav>
      <Routes>
        <Route index element={<Navigate to="/training/classes" replace />} />
        <Route
          path="classes"
          element={<ClassesTab canManageClass={canManageClass} canViewAll={canViewAll} onOpenClass={openClass} />}
        />
        <Route
          path="setup"
          element={<SetupTab canManage={canManage} canManageClass={canManageClass} readOnly={readOnly} classesPath="/training/classes" />}
        />
        <Route path="assessments" element={<Navigate to="/training/setup?sub=placement-test" replace />} />
        <Route path="courses" element={<Navigate to="/training/setup" replace />} />
        <Route path="schedules" element={<Navigate to={canManage ? '/training/setup?sub=schedules' : '/training/setup'} replace />} />
        <Route path="*" element={<Navigate to="/training/classes" replace />} />
      </Routes>
    </div>
  );
}

/* ───────────── Setup Tab (Courses & Curriculum + Schedule Types + Placement Test) ───────────── */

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

type SetupSub = 'courses' | 'schedules' | 'placement-test' | 'teachers';

export function SetupTab({ canManage, canManageClass, readOnly, classesPath = '/classes' }: {
  canManage: boolean; canManageClass: boolean; readOnly: boolean; classesPath?: string;
}) {
  const pay = useClassPay();
  const tr = useTrainingT();
  const [params, setParams] = useSearchParams();
  const [placementDirty, setPlacementDirty] = useState(false);
  const [pendingSub, setPendingSub] = useState<SetupSub | null>(null);
  const rawSub = params.get('sub');
  const sub: SetupSub =
    rawSub === 'placement-test' ? 'placement-test' : canManage && (rawSub === 'schedules' || rawSub === 'teachers') ? rawSub : 'courses';
  const applySub = (nextSub: SetupSub) => {
    const next = new URLSearchParams(params);
    if (nextSub === 'courses') next.delete('sub');
    else next.set('sub', nextSub);
    setParams(next, { replace: true });
  };
  const setSub = (nextSub: SetupSub) => {
    if (nextSub === sub) return;
    if (sub === 'placement-test' && placementDirty) {
      setPendingSub(nextSub);
      return;
    }
    applySub(nextSub);
  };

  return (
    <div className="tr-setup-panel">
      <Segmented
        value={sub}
        onChange={setSub}
        options={[
          { value: 'courses', label: tr.tabs.courses },
          ...(canManage ? [{ value: 'schedules' as const, label: tr.tabs.schedules }] : []),
          { value: 'placement-test', label: tr.tabs.placementTest },
          ...(canManage ? [{ value: 'teachers' as const, label: pay.teachers }] : []),
        ]}
      />
      {sub === 'courses' ? (
        <CoursesTab canManage={canManage && canManageClass} classesPath={classesPath} />
      ) : sub === 'schedules' ? (
        <SchedulesTab readOnly={readOnly} />
      ) : sub === 'teachers' ? (
        <TeachersTab readOnly={readOnly} />
      ) : (
        <PlacementTestTab canManage={canManageClass} onDirtyChange={setPlacementDirty} />
      )}
      <TrainingConfirmModal
        open={pendingSub !== null}
        message={tr.placementTest.unsavedLeaveConfirm}
        onClose={() => setPendingSub(null)}
        onConfirm={() => {
          const target = pendingSub;
          setPendingSub(null);
          setPlacementDirty(false);
          if (target) applySub(target);
        }}
      />
    </div>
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
