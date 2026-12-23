// Integrated Levels & Students Hub (/students for the surgalt workspace).
// Replaces both the CRM StudentsScreen and the hardcoded Bitrix24 SP 1038 Levels 1–6 FlowScreen.
// Features dynamic color-coded level lanes, built-in filter chips, sort, group-by-level folds,
// two-tier inline level controls, and the Placement Appointments sub-tab.
import { useMemo, useState } from 'react';
import { Link, useSearchParams } from 'react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { FileSpreadsheet, Layers, Search, Users, X } from 'lucide-react';
import { api, qs } from '../api';
import { useTrainingError, useTrainingT } from '../trainingText';
import { usePortal, type Me, type Row } from '../lib';
import { Avatar, Badge, Callout, EmptyState, PageHeader, Segmented, Skeleton, useToast } from '../components/ui';
import { AppError } from '../components/AppPanel';
import { TrainingConfirmModal } from '../components/TrainingConfirm';
import { useOpenTraining } from '../components/TrainingDrawerHost';
import { NewStudentButton } from '../components/NewStudent';
import { useOpenRecord } from '../components/RecordView';
import { Fold, TodayRow } from './Homes';
import { AppointmentsSubTab, useOpenAssessments } from './Training';
import { ClassModal } from './TrainingClasses';
import { attendanceTone, isReadyForAbroadLevel, levelColor, UNPLACED_COLOR } from './trainingColors';
import {
  computeLevelCapacity, crmOnlyStudents, crmStudentName, fetchAllPages, scopeStudentsForCaller, trainingPerms,
} from './trainingHelpers';
import { stageSections } from '../stageSections';
import { phoneMatches } from '../../shared/text';
import { teamById, type Team } from '../../shared/teams';
import type { AdminTrainingClass, Page, TrainingOverview, TrainingStudentOption } from '../../shared/appapi';

type StatusFilter = '' | 'unplaced' | 'noClass' | 'inClass' | 'lowAtt' | 'appointment' | 'abroad' | 'crmOnly';
const JOURNEY = teamById('surgalt')!.scopes.map((s) => (s.entityTypeId === 2 ? 'deal' : `${s.entityTypeId}:${s.categoryId}`));

type SortMode = 'name' | 'level' | 'attendance' | 'status';

export function TrainingStudentsHub({ me, team }: { me: Me; team: Team }) {
  const tr = useTrainingT();
  const [params, setParams] = useSearchParams();
  const { openStudent } = useOpenTraining();
  const openAssess = useOpenAssessments(true);
  const openCount = openAssess.data?.items.length || 0;

  const { canViewAll, readOnly, canManageClass } = trainingPerms(me);

  const view = params.get('view') === 'appointments' ? 'appointments' : 'levels';
  const setView = (nextView: 'levels' | 'appointments') => {
    const p = new URLSearchParams(params);
    if (nextView === 'appointments') p.set('view', 'appointments');
    else p.delete('view');
    setParams(p, { replace: true });
  };

  return (
    <div className="page">
      <PageHeader
        title={tr.ws.hubTitle}
        subtitle={tr.ws.hubSub}
        actions={
          <>
            <Link className="btn btn-sm" to="/sheet">
              <FileSpreadsheet size={15} /> {tr.ws.hubOpenSheet}
            </Link>
            {!readOnly && <NewStudentButton me={me} team={team} />}
          </>
        }
      />
      <Segmented
        value={view}
        onChange={setView}
        options={[
          { value: 'levels', label: tr.assessSubTabs.levels },
          { value: 'appointments', label: `${tr.assessSubTabs.appointments}${openCount > 0 ? ` (${openCount})` : ''}` },
        ]}
      />
      <div style={{ marginTop: 14 }}>
        {view === 'levels' ? (
          <LevelsBoard canViewAll={canViewAll} canManageClass={canManageClass} readOnly={readOnly} />
        ) : (
          <AppointmentsSubTab readOnly={readOnly} onOpenStudent={(id) => openStudent(id)} />
        )}
      </div>
    </div>
  );
}

export function LevelsBoard({ canViewAll, canManageClass, readOnly }: { canViewAll: boolean; canManageClass: boolean; readOnly: boolean }) {
  const tr = useTrainingT();
  const toast = useToast();
  const errText = useTrainingError();
  const qc = useQueryClient();
  const { openClass, openStudent } = useOpenTraining();
  const [params, setParams] = useSearchParams();

  const courseFilter = params.get('courseId') || '';
  const filterParam = (params.get('filter') || '') as StatusFilter;
  const [search, setSearch] = useState('');
  const [sortMode, setSortMode] = useState<SortMode>('name');
  const [groupByLevel, setGroupByLevel] = useState(params.get('group') !== 'flat');
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [bulkCourseId, setBulkCourseId] = useState('');
  const [bulkBusy, setBulkBusy] = useState(false);
  const [newClassCourseId, setNewClassCourseId] = useState<string | null>(null);
  const [confirmState, setConfirmState] = useState<{ message: string; danger?: boolean; run: () => void } | null>(null);

  const setCourseFilter = (id: string) => {
    const p = new URLSearchParams(params);
    if (id) p.set('courseId', id);
    else p.delete('courseId');
    setParams(p, { replace: true });
  };
  const setStatusFilter = (f: StatusFilter) => {
    const p = new URLSearchParams(params);
    if (f) p.set('filter', f);
    else p.delete('filter');
    setParams(p, { replace: true });
  };

  const studentsQ = useQuery({
    queryKey: ['training', 'students', 'levels', canViewAll ? 'all' : 'mine'],
    queryFn: () => fetchAllPages<TrainingStudentOption>(
      (cursor) => api.get<Page<TrainingStudentOption>>(
        `/api/app/training/students?${qs({ limit: 200, ...(canViewAll ? {} : { mine: 1 }), cursor })}`,
      ),
    ),
  });
  const coursesQ = useQuery({
    queryKey: ['training', 'courses'],
    queryFn: () => api.get<TrainingOverview>('/api/app/training/courses'),
  });
  const classesQ = useQuery({
    queryKey: ['training', 'classes'],
    queryFn: () => api.get<Page<AdminTrainingClass>>('/api/app/training/classes'),
  });

  // Our own copy of the CRM: the students who aren't in the app's training list
  const portal = usePortal().data;
  const openRecord = useOpenRecord();
  const crmQuery = qs({ team: 'surgalt', accounts: 1 });
  const crmQ = useQuery({
    queryKey: ['records', crmQuery],
    queryFn: () => api.get<{ rows: Row[]; truncated: boolean }>(`/api/records?${crmQuery}`),
    refetchInterval: 120_000,
  });
  const crmOnly = useMemo(
    () => (studentsQ.data && crmQ.data ? crmOnlyStudents(crmQ.data.rows, studentsQ.data.items, canViewAll) : []),
    [studentsQ.data, crmQ.data, canViewAll],
  );
  // They have no level or class in the app, so only "All" and their own button show them
  const crmShown = useMemo(() => {
    if (courseFilter || (filterParam && filterParam !== 'crmOnly')) return [];
    const needle = search.trim().toLowerCase();
    return needle ? crmOnly.filter((r) => crmStudentName(r).toLowerCase().includes(needle) || phoneMatches(r.contact?.phone, needle)) : crmOnly;
  }, [crmOnly, courseFilter, filterParam, search]);
  const crmSections = useMemo(() => stageSections(crmShown, portal, JOURNEY), [crmShown, portal]);

  const setLevel = useMutation({
    mutationFn: ({ studentId, courseId }: { studentId: string; courseId: string | null }) =>
      api.patch(`/api/app/training/students/${studentId}/eligibility`, { courseId }),
    onSuccess: (_, vars) => {
      qc.invalidateQueries({ queryKey: ['training', 'students'] });
      qc.invalidateQueries({ queryKey: ['training', 'student', vars.studentId] });
      qc.invalidateQueries({ queryKey: ['training', 'assessments'] });
      qc.invalidateQueries({ queryKey: ['training', 'classes'] });
      qc.invalidateQueries({ queryKey: ['training', 'roster'] });
      toast(tr.levelUpdated);
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  const activeCourses = (coursesQ.data?.items || []).filter((c) => c.active);
  const allClasses = classesQ.data?.items || [];
  const courseOrder = useMemo(() => new Map(activeCourses.map((c, i) => [c.id, i])), [activeCourses]);
  const baseItems = scopeStudentsForCaller(studentsQ.data?.items || [], canViewAll);
  const capacityMap = useMemo(
    () => computeLevelCapacity(activeCourses, allClasses, baseItems),
    [activeCourses, allClasses, baseItems],
  );

  const toggleSelect = (id: string) =>
    setSelectedIds((cur) => (cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id]));

  const runBulkMove = async (ids: string[]) => {
    if (!bulkCourseId || ids.length === 0) return;
    setBulkBusy(true);
    let ok = 0;
    const failed: string[] = [];
    try {
      for (const sid of ids) {
        try {
          await api.patch(`/api/app/training/students/${sid}/eligibility`, { courseId: bulkCourseId });
          ok++;
        } catch (e) {
          failed.push(sid);
          toast(errText(e), 'error');
        }
      }
      if (ok > 0) toast(tr.ws.bulkDone(ok));
      setSelectedIds(failed);
      if (failed.length === 0) setBulkCourseId('');
      qc.invalidateQueries({ queryKey: ['training', 'students'] });
      qc.invalidateQueries({ queryKey: ['training', 'student'] });
      qc.invalidateQueries({ queryKey: ['training', 'assessments'] });
      qc.invalidateQueries({ queryKey: ['training', 'classes'] });
      qc.invalidateQueries({ queryKey: ['training', 'roster'] });
    } finally {
      setBulkBusy(false);
    }
  };

  const counts = useMemo(() => {
    const byCourse = new Map<string, { n: number; waiting: number }>();
    let unplaced = 0; let unplacedAppt = 0; let noClass = 0; let inClass = 0; let lowAtt = 0; let appt = 0; let abroad = 0;
    for (const s of baseItems) {
      if (!s.eligibleCourseId) {
        unplaced++;
        if (s.openAssessmentStatus) unplacedAppt++;
      } else {
        const g = byCourse.get(s.eligibleCourseId) || { n: 0, waiting: 0 };
        g.n++;
        if (!s.activeClassId) g.waiting++;
        byCourse.set(s.eligibleCourseId, g);
      }
      if (!s.activeClassId && s.eligibleCourseId) noClass++;
      if (s.activeClassId) inClass++;
      if (s.attendanceRate != null && s.attendanceRate < 0.8) lowAtt++;
      if (s.openAssessmentStatus) appt++;
      if (isReadyForAbroadLevel(s.eligibleLevelCode)) abroad++;
    }
    return { byCourse, unplaced, unplacedAppt, noClass, inClass, lowAtt, appt, abroad };
  }, [baseItems]);

  const filtered = useMemo(() => {
    const needle = search.trim().toLowerCase();
    const list = baseItems.filter((s) => {
      if (filterParam === 'crmOnly') return false;
      if (courseFilter === '__unplaced__' && s.eligibleCourseId) return false;
      if (courseFilter && courseFilter !== '__unplaced__' && s.eligibleCourseId !== courseFilter) return false;
      if (filterParam === 'unplaced' && s.eligibleCourseId) return false;
      if (filterParam === 'noClass' && (!!s.activeClassId || !s.eligibleCourseId)) return false;
      if (filterParam === 'inClass' && !s.activeClassId) return false;
      if (filterParam === 'lowAtt' && !(s.attendanceRate != null && s.attendanceRate < 0.8)) return false;
      if (filterParam === 'appointment' && !s.openAssessmentStatus) return false;
      if (filterParam === 'abroad' && !isReadyForAbroadLevel(s.eligibleLevelCode)) return false;
      if (needle) {
        const hay = `${s.fullName} ${s.phone || ''} ${s.activeClassName || ''} ${s.teacherName || ''}`.toLowerCase();
        if (!hay.includes(needle)) return false;
      }
      return true;
    });
    return [...list].sort((a, b) => {
      if (sortMode === 'level') {
        const oa = a.eligibleCourseId ? (courseOrder.get(a.eligibleCourseId) ?? 999) : -1;
        const ob = b.eligibleCourseId ? (courseOrder.get(b.eligibleCourseId) ?? 999) : -1;
        return oa - ob || a.fullName.localeCompare(b.fullName);
      }
      if (sortMode === 'attendance') {
        const ra = a.attendanceRate ?? 2;
        const rb = b.attendanceRate ?? 2;
        return ra - rb || a.fullName.localeCompare(b.fullName);
      }
      if (sortMode === 'status') {
        return (a.enrollmentStatus || 'zzz').localeCompare(b.enrollmentStatus || 'zzz') || a.fullName.localeCompare(b.fullName);
      }
      return a.fullName.localeCompare(b.fullName);
    });
  }, [baseItems, courseFilter, filterParam, search, sortMode, courseOrder]);

  const sections = useMemo(() => {
    if (!groupByLevel) return [];
    const by = new Map<string, TrainingStudentOption[]>();
    for (const s of filtered) {
      const k = s.eligibleCourseId || '__unplaced__';
      by.set(k, [...(by.get(k) || []), s]);
    }
    const ordered: { id: string; title: string; color: string; rows: TrainingStudentOption[] }[] = [];
    if (by.has('__unplaced__')) {
      ordered.push({ id: '__unplaced__', title: tr.unplacedLabel, color: UNPLACED_COLOR, rows: by.get('__unplaced__')! });
    }
    for (const c of activeCourses) {
      const list = by.get(c.id);
      if (list?.length) {
        ordered.push({
          id: c.id,
          title: c.levelCode ? `${c.levelCode} · ${c.title}` : c.title,
          color: levelColor(c.levelCode, c.sortOrder),
          rows: list,
        });
      }
    }
    return ordered;
  }, [filtered, groupByLevel, activeCourses, tr.unplacedLabel]);

  const filteredIdSet = useMemo(() => new Set(filtered.map((s) => s.accountId)), [filtered]);
  const visibleSelectedIds = useMemo(
    () => selectedIds.filter((id) => filteredIdSet.has(id)),
    [selectedIds, filteredIdSet],
  );

  const renderRow = (st: TrainingStudentOption) => {
    const canPick = canManageClass || (!readOnly && !st.eligibleCourseId);
    const attTone = attendanceTone(st.attendanceRate);
    return (
      <li key={st.accountId} className="att-row tr-level-row">
        <div style={{ display: 'flex', alignItems: 'center', gap: 8, minWidth: 0 }}>
          {canManageClass && (
            <input
              type="checkbox"
              checked={selectedIds.includes(st.accountId)}
              aria-label={st.fullName}
              onChange={() => toggleSelect(st.accountId)}
            />
          )}
          <button type="button" className="tr-student-btn" onClick={() => openStudent(st.accountId, st.activeClassId || undefined)}>
            <Avatar name={st.fullName} size={32} />
            <span className="att-who" style={{ gap: 3 }}>
              <span className="tr-student-name">
                <b>{st.fullName}</b>
                {st.eligibleLevelCode ? (
                  <span className="tr-mini-level" style={{ '--lc': levelColor(st.eligibleLevelCode) } as React.CSSProperties}>{st.eligibleLevelCode}</span>
                ) : (
                  <Badge tone="warning">{tr.unplacedLabel}</Badge>
                )}
                {st.openAssessmentStatus && <Badge tone="warning">{tr.hasAppointmentBadge}</Badge>}
                {st.attendanceRate != null && (
                  <Badge tone={attTone === 'bad' ? 'danger' : attTone === 'wait' ? 'warning' : 'success'}>
                    {Math.round(st.attendanceRate * 100)}%
                  </Badge>
                )}
                {st.enrollmentStatus === 'pending' && (
                  <Badge tone={st.paidAt ? 'success' : 'warning'}>{st.paidAt ? tr.paid : tr.unpaid}</Badge>
                )}
              </span>
              <small className="muted">
                {[
                  st.phone,
                  st.activeClassName,
                  st.teacherName,
                  st.totalSteps > 0 ? `${st.completedSteps}/${st.totalSteps}` : '',
                ].filter(Boolean).join(' · ') || tr.unplacedLabel}
              </small>
            </span>
          </button>
        </div>
        <div className="tr-level-actions">
          {st.activeClassId && (
            <button type="button" className="btn btn-ghost btn-sm" onClick={() => openClass(st.activeClassId!)} title={tr.openClassCard}>
              {tr.openClassCard}
            </button>
          )}
          {canPick && (
            <>
              {activeCourses.map((c) => {
                const isCurrent = st.eligibleCourseId === c.id;
                const color = levelColor(c.levelCode, c.sortOrder);
                return (
                  <button
                    key={c.id}
                    type="button"
                    disabled={setLevel.isPending || bulkBusy || isCurrent}
                    aria-pressed={isCurrent}
                    title={c.title}
                    className={`chip tr-level-chip tr-color-chip ${isCurrent ? 'chip-on' : ''}`}
                    style={{ '--lc': color } as React.CSSProperties}
                    onClick={() => {
                      const fullLabel = c.levelCode ? `${c.levelCode} · ${c.title}` : c.title;
                      const msg = st.eligibleCourseId
                        ? tr.moveLevelConfirm(st.fullName, fullLabel)
                        : tr.setLevelConfirm(st.fullName, fullLabel);
                      setConfirmState({ message: msg, run: () => setLevel.mutate({ studentId: st.accountId, courseId: c.id }) });
                    }}>
                    {c.levelCode || c.title}
                  </button>
                );
              })}
              {canManageClass && st.eligibleCourseId && (
                <button
                  type="button"
                  className="btn btn-ghost btn-sm"
                  disabled={setLevel.isPending || bulkBusy}
                  aria-label={tr.clearLevel}
                  title={tr.clearLevel}
                  onClick={() => setConfirmState({
                    message: tr.clearLevelConfirm(st.fullName),
                    danger: true,
                    run: () => setLevel.mutate({ studentId: st.accountId, courseId: null }),
                  })}>
                  <X size={13} />
                </button>
              )}
            </>
          )}
        </div>
      </li>
    );
  };

  const filterChips: { id: StatusFilter; label: string; n: number }[] = [
    { id: '', label: tr.ws.hubFilters.all, n: baseItems.length + crmOnly.length },
    { id: 'unplaced', label: tr.ws.hubFilters.unplaced, n: counts.unplaced },
    { id: 'noClass', label: tr.ws.hubFilters.noClass, n: counts.noClass },
    { id: 'inClass', label: tr.ws.hubFilters.inClass, n: counts.inClass },
    { id: 'lowAtt', label: tr.ws.hubFilters.lowAtt, n: counts.lowAtt },
    { id: 'appointment', label: tr.ws.hubFilters.appointment, n: counts.appt },
    { id: 'abroad', label: tr.ws.hubFilters.abroad, n: counts.abroad },
    ...(crmOnly.length || filterParam === 'crmOnly' ? [{ id: 'crmOnly' as const, label: tr.ws.crmOnly, n: crmOnly.length }] : []),
  ];

  return (
    <div className="stack">
      {studentsQ.data?.truncated && <Callout tone="warning">{tr.ws.listTruncatedNote}</Callout>}
      {/* Dynamic color-coded level lanes (replaces hardcoded Bitrix24 SP 1038 Levels 1–6) */}
      <div className="lane">
        <div className="lane-stages tr-level-lanes">
          <button
            type="button"
            className={`lane-stage ${courseFilter === '__unplaced__' ? 'on' : ''} ${counts.unplaced === 0 ? 'lane-empty' : ''}`}
            style={{ '--sc': UNPLACED_COLOR } as React.CSSProperties}
            aria-pressed={courseFilter === '__unplaced__'}
            onClick={() => setCourseFilter(courseFilter === '__unplaced__' ? '' : '__unplaced__')}>
            <span className="lane-stage-name">{tr.unplacedLabel}</span>
            <span className="lane-stage-foot">
              <b className="tnum">{counts.unplaced}</b>
              {counts.unplacedAppt > 0 && <span className="lane-stale">{counts.unplacedAppt}</span>}
            </span>
          </button>
          {activeCourses.map((c) => {
            const g = counts.byCourse.get(c.id) || { n: 0, waiting: 0 };
            const cap = capacityMap.get(c.id);
            return (
              <div key={c.id} style={{ display: 'flex', flexDirection: 'column', gap: 4, flex: '1 1 100px', maxWidth: 165 }}>
                <button
                  type="button"
                  className={`lane-stage ${courseFilter === c.id ? 'on' : ''} ${g.n === 0 ? 'lane-empty' : ''}`}
                  style={{ '--sc': levelColor(c.levelCode, c.sortOrder), maxWidth: 'none' } as React.CSSProperties}
                  aria-pressed={courseFilter === c.id}
                  onClick={() => setCourseFilter(courseFilter === c.id ? '' : c.id)}>
                  <span className="lane-stage-name">{c.levelCode || c.title}</span>
                  <span className="lane-stage-foot">
                    <b className="tnum">{g.n}</b>
                    {g.waiting > 0 && (
                      <span className={`small ${cap?.shortage ? 'text-warning' : 'muted'}`}>
                        {tr.ws.hubWaitingCount(g.waiting)}
                      </span>
                    )}
                  </span>
                </button>
                {cap?.shortage && canManageClass && (
                  <button
                    type="button"
                    className="link-btn small text-warning"
                    style={{ textAlign: 'left', paddingLeft: 4 }}
                    onClick={() => setNewClassCourseId(c.id)}>
                    {tr.ws.openNewLevelClass(c.levelCode || c.title)}
                  </button>
                )}
              </div>
            );
          })}
        </div>
      </div>

      {/* Built-in filter, search, sort & group-by-level toolbar */}
      <div className="students-tools">
        <div className="card-chips" role="group" aria-label={tr.ws.hubTitle}>
          {filterChips.map((chip) => (
            <button
              key={chip.id || 'all'}
              type="button"
              className={`chip ${filterParam === chip.id ? 'chip-on' : ''}`}
              aria-pressed={filterParam === chip.id}
              onClick={() => setStatusFilter(chip.id)}>
              {chip.label}<span className="chip-n">{chip.n}</span>
            </button>
          ))}
        </div>
        <label className="students-find">
          <Search size={16} aria-hidden />
          <input type="search" value={search} onChange={(e) => setSearch(e.target.value)} placeholder={tr.searchStudentPh} aria-label={tr.searchStudentPh} />
        </label>
        <select className="input" style={{ width: 'auto', minWidth: 140 }} aria-label="Sort" value={sortMode} onChange={(e) => setSortMode(e.target.value as SortMode)}>
          <option value="name">{tr.ws.hubSort.name}</option>
          <option value="level">{tr.ws.hubSort.level}</option>
          <option value="attendance">{tr.ws.hubSort.attendance}</option>
          <option value="status">{tr.ws.hubSort.status}</option>
        </select>
        <button type="button" className={`chip ${groupByLevel ? 'chip-on' : ''}`} aria-pressed={groupByLevel} onClick={() => setGroupByLevel((v) => !v)}>
          <Layers size={15} aria-hidden /> {tr.ws.hubGroupByLevel}
        </button>
      </div>

      {studentsQ.isLoading ? (
        <Skeleton lines={5} height={54} />
      ) : studentsQ.error ? (
        <AppError error={studentsQ.error} onRetry={() => studentsQ.refetch()} />
      ) : filtered.length === 0 && (crmShown.length > 0 || crmQ.isLoading) ? null : filtered.length === 0 ? (
        <EmptyState icon={<Users size={22} />} title={tr.noStudentsForLevels} />
      ) : groupByLevel ? (
        <div className="students-sections">
          {sections.map((sec) => (
            <Fold
              key={sec.id}
              defaultOpen
              title={
                <span style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
                  <span className="tr-dot" style={{ background: sec.color }} aria-hidden />
                  {sec.title}
                </span>
              }
              hint={sec.rows.length}>
              <ul className="att-list">{sec.rows.map(renderRow)}</ul>
            </Fold>
          ))}
        </div>
      ) : (
        <ul className="att-list">{filtered.map(renderRow)}</ul>
      )}

      {crmQ.isLoading && !studentsQ.isLoading && <Skeleton lines={2} height={54} />}
      {crmQ.error && <AppError error={crmQ.error} onRetry={() => crmQ.refetch()} />}
      {crmShown.length > 0 && (
        <Fold key={filterParam} defaultOpen title={tr.ws.crmOnly} hint={crmShown.length}>
          <p className="muted small" style={{ margin: '0 0 8px' }}>
            {tr.ws.crmOnlyHint}{crmQ.data?.truncated && ` ${tr.ws.crmOnlyMore}`}
          </p>
          <ul className="today-list today-list-plain students-list">
            {crmSections.flatMap((sec) => sec.rows.map((r) => (
              <TodayRow
                key={r.key}
                item={{
                  key: r.key, name: crmStudentName(r), row: r, rank: 0, urgency: 0,
                  text: [r.contact?.phone, r.entityTypeId === 2 ? '' : sec.pipeline, sec.name, r.accountId ? tr.ws.crmHasAccount : ''].filter(Boolean).join(' · '),
                }}
                onOpen={() => openRecord(r)}
              />
            )))}
          </ul>
        </Fold>
      )}

      {canManageClass && visibleSelectedIds.length > 0 && (
        <div className="tr-bulk-float">
          <span className="small"><b>{tr.ws.bulkSelected(visibleSelectedIds.length)}</b></span>
          <div className="row-actions" style={{ flexWrap: 'wrap' }}>
            <select
              className="input tr-compact-select"
              value={bulkCourseId}
              aria-label={tr.ws.bulkMoveLevel}
              onChange={(e) => setBulkCourseId(e.target.value)}>
              <option value="">{tr.ws.bulkMoveLevel}</option>
              {activeCourses.map((c) => (
                <option key={c.id} value={c.id}>{c.levelCode ? `${c.levelCode} · ${c.title}` : c.title}</option>
              ))}
            </select>
            <button
              type="button"
              className="btn btn-primary btn-sm"
              disabled={!bulkCourseId || bulkBusy}
              onClick={() => {
                const target = activeCourses.find((c) => c.id === bulkCourseId);
                const lbl = target ? (target.levelCode ? `${target.levelCode} · ${target.title}` : target.title) : '';
                setConfirmState({
                  message: tr.moveLevelConfirm(tr.ws.bulkSelected(visibleSelectedIds.length), lbl),
                  run: () => { void runBulkMove(visibleSelectedIds); },
                });
              }}>
              {tr.ws.confirmBtn}
            </button>
            <button type="button" className="btn btn-ghost btn-sm" onClick={() => setSelectedIds([])}>
              {tr.cancelAssess}
            </button>
          </div>
        </div>
      )}

      {newClassCourseId !== null && (
        <ClassModal
          courseId={newClassCourseId}
          courses={activeCourses}
          cls={null}
          onClose={() => setNewClassCourseId(null)}
        />
      )}
      <TrainingConfirmModal
        open={!!confirmState}
        message={confirmState?.message || ''}
        danger={confirmState?.danger}
        busy={setLevel.isPending || bulkBusy}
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
