// Phase 2 Studying Students (/flow/spa for managers/admins/viewers) and Teacher Students (/students).
//   - Managers on /flow/spa: strictly studying students (active/paused in class), clean rows with zero level-chip clutter.
//   - Teachers on /students: two clean sub-tabs — "My students" (active/paused in own classes) and "Placement tests".
//   - Standalone /training/assessments still renders LevelsBoard directly with optional inlineLevelControls.
import { useMemo, useState } from 'react';
import { Link, useSearchParams } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import { FileSpreadsheet, Layers, Search, Users } from 'lucide-react';
import { api, qs } from '../api';
import { useTrainingT } from '../trainingText';
import { usePortal, type Me, type Row } from '../lib';
import { Avatar, Badge, Callout, EmptyState, PageHeader, Segmented, Skeleton } from '../components/ui';
import { AppError } from '../components/AppPanel';
import { useOpenTraining } from '../components/TrainingDrawerHost';
import { NewStudentButton } from '../components/NewStudent';
import { useOpenRecord } from '../components/RecordView';
import { JourneyTabs } from '../components/Phase';
import { Fold, TodayRow } from './Homes';
import { AppointmentsSubTab, useOpenAssessments } from './Training';
import { attendanceTone, isReadyForAbroadLevel, levelColor } from './trainingColors';
import {
  crmOnlyStudents, crmStudentName, fetchAllPages, isStudyingTrainingStudent, trainingDealStage, trainingPerms,
} from './trainingHelpers';
import { stageSections } from '../stageSections';
import { phoneMatches } from '../../shared/text';
import { teamById, type Team } from '../../shared/teams';
import type { Page, TrainingOverview, TrainingStudentOption } from '../../shared/appapi';

type StudyingFilter = '' | 'lowAtt' | 'paused' | 'abroad' | 'crmOnly';
const JOURNEY = teamById('surgalt')!.scopes.map((s) => (s.entityTypeId === 2 ? 'deal' : `${s.entityTypeId}:${s.categoryId}`));
type SortMode = 'name' | 'level' | 'attendance' | 'status';

export function TrainingStudentsHub({ me, team, showPhaseTabs = false }: { me: Me; team?: Team; showPhaseTabs?: boolean }) {
  const tr = useTrainingT();
  const [params, setParams] = useSearchParams();
  const { openStudent } = useOpenTraining();
  const openAssess = useOpenAssessments(!showPhaseTabs);
  const openCount = openAssess.data?.items.length || 0;

  const { canViewAll, readOnly } = trainingPerms(me);
  const d = tr.ws.deals;
  const studentsCountQ = useQuery({
    queryKey: ['training', 'students', 'levels', 'all'],
    enabled: showPhaseTabs && canViewAll,
    queryFn: () => fetchAllPages<TrainingStudentOption>(
      (cursor) => api.get<Page<TrainingStudentOption>>(`/api/app/training/students?${qs({ limit: 200, cursor })}`),
    ),
  });
  const phaseCounts = useMemo(() => {
    if (!showPhaseTabs || !studentsCountQ.data) return undefined;
    let deal = 0;
    let spa = 0;
    for (const s of studentsCountQ.data.items) {
      if (trainingDealStage(s)) deal += 1;
      if (isStudyingTrainingStudent(s)) spa += 1;
    }
    return { deal, spa };
  }, [showPhaseTabs, studentsCountQ.data]);

  const view = !showPhaseTabs && params.get('view') === 'appointments' ? 'appointments' : 'levels';
  const setView = (nextView: 'levels' | 'appointments') => {
    const p = new URLSearchParams(params);
    if (nextView === 'appointments') p.set('view', 'appointments');
    else p.delete('view');
    setParams(p, { replace: true });
  };

  return (
    <div className="page">
      {showPhaseTabs && (
        <JourneyTabs
          current="spa"
          counts={phaseCounts}
          to={(p) => `/flow/${p}`}
          labels={{
            deal: { title: d.phaseDealTitle, hint: d.phaseDealHint },
            spa: { title: d.phaseSpaTitle, hint: d.phaseSpaHint },
          }}
        />
      )}
      <PageHeader
        title={showPhaseTabs ? d.phaseSpaTitle : tr.myStudentsTab}
        subtitle={showPhaseTabs ? d.phaseSpaHint : tr.levelsIntroTeacher}
        actions={showPhaseTabs && canViewAll ? (
          <Link className="btn btn-sm" to="/sheet">
            <FileSpreadsheet size={15} /> {tr.ws.hubOpenSheet}
          </Link>
        ) : (!showPhaseTabs && !readOnly && team ? <NewStudentButton me={me} team={team} /> : undefined)}
      />
      {!showPhaseTabs && (
        <Segmented
          value={view}
          onChange={setView}
          options={[
            { value: 'levels', label: tr.myStudentsTab },
            { value: 'appointments', label: `${tr.placementTab}${openCount > 0 ? ` (${openCount})` : ''}` },
          ]}
        />
      )}
      <div style={{ marginTop: showPhaseTabs ? 0 : 14 }}>
        {view === 'levels' ? (
          <LevelsBoard canViewAll={canViewAll} showCrmOnly={!showPhaseTabs} />
        ) : (
          <AppointmentsSubTab readOnly={readOnly} onOpenStudent={(id) => openStudent(id)} />
        )}
      </div>
    </div>
  );
}

/** Clean studying-students board scoped to active/paused enrollments (matches Phase 2 badge count). */
export function LevelsBoard({ canViewAll, showCrmOnly = false }: { canViewAll: boolean; showCrmOnly?: boolean }) {
  const tr = useTrainingT();
  const { openClass, openStudent } = useOpenTraining();
  const [params, setParams] = useSearchParams();

  const courseFilter = params.get('courseId') || '';
  const filterParam = (params.get('filter') || '') as StudyingFilter;
  const [search, setSearch] = useState('');
  const [sortMode, setSortMode] = useState<SortMode>('name');
  const [groupByLevel, setGroupByLevel] = useState(params.get('group') !== 'flat');

  const setCourseFilter = (id: string) => {
    const p = new URLSearchParams(params);
    if (id) p.set('courseId', id);
    else p.delete('courseId');
    setParams(p, { replace: true });
  };
  const setStatusFilter = (f: StudyingFilter) => {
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
  // Our own copy of the CRM: students missing from the app's training list (teachers/non-managers on /students only; managers see them on /flow/deal).
  const portal = usePortal().data;
  const openRecord = useOpenRecord();
  const crmQuery = qs({ team: 'surgalt', accounts: 1 });
  const crmQ = useQuery({
    queryKey: ['records', crmQuery],
    enabled: showCrmOnly,
    queryFn: () => api.get<{ rows: Row[]; truncated: boolean }>(`/api/records?${crmQuery}`),
    refetchInterval: 120_000,
  });
  const crmOnly = useMemo(
    () => (showCrmOnly && studentsQ.data && crmQ.data ? crmOnlyStudents(crmQ.data.rows, studentsQ.data.items, canViewAll) : []),
    [showCrmOnly, studentsQ.data, crmQ.data, canViewAll],
  );
  const crmShown = useMemo(() => {
    if (!showCrmOnly || courseFilter || (filterParam && filterParam !== 'crmOnly')) return [];
    const needle = search.trim().toLowerCase();
    return needle ? crmOnly.filter((r) => crmStudentName(r).toLowerCase().includes(needle) || phoneMatches(r.contact?.phone, needle)) : crmOnly;
  }, [showCrmOnly, crmOnly, courseFilter, filterParam, search]);
  const crmSections = useMemo(() => stageSections(crmShown, portal, JOURNEY), [crmShown, portal]);

  const activeCourses = (coursesQ.data?.items || []).filter((c) => c.active);
  const courseOrder = useMemo(() => new Map(activeCourses.map((c, i) => [c.id, i])), [activeCourses]);
  const baseItems = useMemo(() => {
    const raw = studentsQ.data?.items || [];
    return raw.filter((s) => isStudyingTrainingStudent(s) && (canViewAll || s.isMyStudent));
  }, [studentsQ.data, canViewAll]);

  const counts = useMemo(() => {
    const byCourse = new Map<string, number>();
    let lowAtt = 0; let paused = 0; let abroad = 0;
    for (const s of baseItems) {
      if (s.eligibleCourseId) byCourse.set(s.eligibleCourseId, (byCourse.get(s.eligibleCourseId) || 0) + 1);
      if (s.attendanceRate != null && s.attendanceRate < 0.8) lowAtt += 1;
      if (s.enrollmentStatus === 'paused') paused += 1;
      if (isReadyForAbroadLevel(s.eligibleLevelCode)) abroad += 1;
    }
    return { byCourse, lowAtt, paused, abroad };
  }, [baseItems]);

  const filtered = useMemo(() => {
    const needle = search.trim().toLowerCase();
    const list = baseItems.filter((s) => {
      if (filterParam === 'crmOnly') return false;
      if (courseFilter && s.eligibleCourseId !== courseFilter) return false;
      if (filterParam === 'lowAtt' && !(s.attendanceRate != null && s.attendanceRate < 0.8)) return false;
      if (filterParam === 'paused' && s.enrollmentStatus !== 'paused') return false;
      if (filterParam === 'abroad' && !isReadyForAbroadLevel(s.eligibleLevelCode)) return false;
      if (needle) {
        const hay = `${s.fullName} ${s.phone || ''} ${s.activeClassName || ''} ${s.teacherName || ''}`.toLowerCase();
        if (!hay.includes(needle)) return false;
      }
      return true;
    });
    return [...list].sort((a, b) => {
      if (sortMode === 'level') {
        const oa = a.eligibleCourseId ? (courseOrder.get(a.eligibleCourseId) ?? 999) : 999;
        const ob = b.eligibleCourseId ? (courseOrder.get(b.eligibleCourseId) ?? 999) : 999;
        return oa - ob || a.fullName.localeCompare(b.fullName);
      }
      if (sortMode === 'attendance') {
        return (a.attendanceRate ?? 2) - (b.attendanceRate ?? 2) || a.fullName.localeCompare(b.fullName);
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
      const k = s.eligibleCourseId || '__other__';
      by.set(k, [...(by.get(k) || []), s]);
    }
    const ordered: { id: string; title: string; color: string; rows: TrainingStudentOption[] }[] = [];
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
    if (by.has('__other__')) {
      ordered.push({ id: '__other__', title: '—', color: '#64748b', rows: by.get('__other__')! });
    }
    return ordered;
  }, [filtered, groupByLevel, activeCourses]);

  const renderRow = (st: TrainingStudentOption) => {
    const attTone = attendanceTone(st.attendanceRate);
    return (
      <li key={st.accountId} className="att-row tr-level-row">
        <button type="button" className="tr-student-btn" onClick={() => openStudent(st.accountId, st.activeClassId || undefined)}>
          <Avatar name={st.fullName} size={32} />
          <span className="att-who" style={{ gap: 3 }}>
            <span className="tr-student-name">
              <b>{st.fullName}</b>
              {st.eligibleLevelCode && (
                <span className="tr-mini-level" style={{ '--lc': levelColor(st.eligibleLevelCode) } as React.CSSProperties}>{st.eligibleLevelCode}</span>
              )}
              {st.enrollmentStatus === 'paused' && <Badge tone="neutral">{tr.pausedFilter}</Badge>}
              {st.attendanceRate != null && (
                <Badge tone={attTone === 'bad' ? 'danger' : attTone === 'wait' ? 'warning' : 'success'}>
                  {Math.round(st.attendanceRate * 100)}%
                </Badge>
              )}
            </span>
            <small className="muted">
              {[
                st.activeClassName,
                canViewAll ? st.teacherName : '',
                st.totalSteps > 0 ? `${st.completedSteps}/${st.totalSteps}` : '',
              ].filter(Boolean).join(' · ') || '—'}
            </small>
          </span>
        </button>
        {st.activeClassId && (
          <div className="tr-level-actions">
            <button type="button" className="btn btn-ghost btn-sm" onClick={() => openClass(st.activeClassId!)} title={tr.openClassCard}>
              {tr.openClassCard}
            </button>
          </div>
        )}
      </li>
    );
  };

  const visibleCourses = activeCourses.filter((c) => canViewAll || (counts.byCourse.get(c.id) || 0) > 0);
  const filterChips: { id: StudyingFilter; label: string; n: number }[] = [
    { id: '', label: tr.ws.hubFilters.all, n: baseItems.length + (showCrmOnly ? crmOnly.length : 0) },
    { id: 'lowAtt', label: tr.ws.hubFilters.lowAtt, n: counts.lowAtt },
    ...(counts.paused > 0 || filterParam === 'paused' ? [{ id: 'paused' as const, label: tr.pausedFilter, n: counts.paused }] : []),
    ...(canViewAll && (counts.abroad > 0 || filterParam === 'abroad') ? [{ id: 'abroad' as const, label: tr.ws.hubFilters.abroad, n: counts.abroad }] : []),
    ...(showCrmOnly && (crmOnly.length > 0 || filterParam === 'crmOnly') ? [{ id: 'crmOnly' as const, label: tr.ws.crmOnly, n: crmOnly.length }] : []),
  ];

  return (
    <div className="stack">
      {studentsQ.data?.truncated && <Callout tone="warning">{tr.ws.listTruncatedNote}</Callout>}
      {visibleCourses.length > 0 && (
        <div className="lane">
          <div className="lane-stages tr-level-lanes">
            {visibleCourses.map((c) => {
              const n = counts.byCourse.get(c.id) || 0;
              return (
                <button
                  key={c.id}
                  type="button"
                  className={`lane-stage ${courseFilter === c.id ? 'on' : ''} ${n === 0 ? 'lane-empty' : ''}`}
                  style={{ '--sc': levelColor(c.levelCode, c.sortOrder) } as React.CSSProperties}
                  aria-pressed={courseFilter === c.id}
                  onClick={() => setCourseFilter(courseFilter === c.id ? '' : c.id)}>
                  <span className="lane-stage-name">{c.levelCode || c.title}</span>
                  <span className="lane-stage-foot">
                    <b className="tnum">{n}</b>
                  </span>
                </button>
              );
            })}
          </div>
        </div>
      )}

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
      ) : filtered.length === 0 && showCrmOnly && (crmShown.length > 0 || crmQ.isLoading) ? null : filtered.length === 0 ? (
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
      {showCrmOnly && crmQ.isLoading && !studentsQ.isLoading && <Skeleton lines={2} height={54} />}
      {showCrmOnly && crmQ.error && <AppError error={crmQ.error} onRetry={() => crmQ.refetch()} />}
      {showCrmOnly && crmShown.length > 0 && (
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
    </div>
  );
}
