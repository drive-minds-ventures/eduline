// Training Phase 1 CRM (/flow/deal inside surgalt):
// 5-stage Postgres admissions & re-enrollment funnel (reusing .jtabs, .lanes, .lane-stage, .today-row).
// Managers/admins can toggle to the legacy Bitrix24 C3 FlowScreen in place without double headers.
import { useMemo, useState } from 'react';
import { Link, useSearchParams } from 'react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  AlarmClock, ArrowLeft, CalendarClock, Check, ChevronRight, FileText, Play, Plus, RefreshCw, Search, Sparkles, Table2, UserPlus,
} from 'lucide-react';
import { api, qs } from '../api';
import { useAppT } from '../appText';
import { useTrainingError, useTrainingT } from '../trainingText';
import { useT } from '../i18n';
import { daysSince, shortDate, usePortal, type Me, type Row } from '../lib';
import { Avatar, Badge, Callout, Card, EmptyState, Modal, PageHeader, Segmented, Skeleton, useToast } from '../components/ui';
import { AppError } from '../components/AppPanel';
import { NewStudentButton } from '../components/NewStudent';
import { JourneyTabs } from '../components/Phase';
import { useOpenRecord } from '../components/RecordView';
import { TrainingConfirmModal } from '../components/TrainingConfirm';
import { useOpenTraining } from '../components/TrainingDrawerHost';
import { stageSections } from '../stageSections';
import { FlowScreen } from './Flow';
import { Fold, TodayRow } from './Homes';
import { AssessmentModal } from './Training';
import { ClassModal } from './TrainingClasses';
import { TrainingContractModal } from './TrainingContractModal';
import { levelColor } from './trainingColors';
import {
  computeLevelCapacity,
  crmOnlyStudents,
  crmStudentName,
  fetchAllPages,
  isBlockedPendingActivation,
  isReturningTrainingStudent,
  isStudyingTrainingStudent,
  localeFor,
  sortTrainingDealStudents,
  TRAINING_DEAL_STAGES,
  trainingDealStage,
  trainingPerms,
  type TrainingDealStage,
} from './trainingHelpers';
import { phoneMatches } from '../../shared/text';
import { teamById, type Team } from '../../shared/teams';
import type { AdminTrainingClass, Page, PlacementAssessment, TrainingOverview, TrainingStudentOption } from '../../shared/appapi';

const SURGALT_JOURNEY = teamById('surgalt')!.scopes.map((s) => (s.entityTypeId === 2 ? 'deal' : `${s.entityTypeId}:${s.categoryId}`));

const STAGE_COLOR: Record<TrainingDealStage, string> = {
  account: '#64748b',
  assessment: '#6366f1',
  placed: '#0284c7',
  contract: '#d97706',
  payment: '#ea580c',
};

export function useTrainingPhaseLabels() {
  const tr = useTrainingT();
  const d = tr.ws.deals;
  return {
    deal: { title: d.phaseDealTitle, hint: d.phaseDealHint },
    spa: { title: d.phaseSpaTitle, hint: d.phaseSpaHint },
  };
}

export function TrainingDealsScreen({ me, team }: { me: Me; team: Team }) {
  const tr = useTrainingT();
  const a = useAppT();
  const { lang } = useT();
  const toast = useToast();
  const errText = useTrainingError();
  const qc = useQueryClient();
  const { openStudent, startStudentFocus } = useOpenTraining();
  const openRecord = useOpenRecord();
  const portal = usePortal().data;
  const [params, setParams] = useSearchParams();
  const phaseLabels = useTrainingPhaseLabels();
  const { canManageClass, readOnly } = trainingPerms(me);
  const d = tr.ws.deals;

  const [legacyCrm, setLegacyCrm] = useState(false);
  const [origin, setOrigin] = useState<'all' | 'new' | 'returning'>('all');
  const [search, setSearch] = useState('');
  const [sortMode, setSortMode] = useState<'wait' | 'name' | 'level'>('wait');
  const [lateOnly, setLateOnly] = useState(false);
  const [reportedOnly, setReportedOnly] = useState(false);
  const [crmOnlyFilter, setCrmOnlyFilter] = useState(false);
  const [placedLevelFilter, setPlacedLevelFilter] = useState('');
  const [newClassCourseId, setNewClassCourseId] = useState<string | null>(null);

  const [enrollTarget, setEnrollTarget] = useState<TrainingStudentOption | null>(null);
  const [placeTarget, setPlaceTarget] = useState<TrainingStudentOption | null>(null);
  const [assessModal, setAssessModal] = useState<{ item: PlacementAssessment; mode: 'schedule' | 'complete' } | null>(null);
  const [contractTarget, setContractTarget] = useState<{ studentId: string; studentName: string; classId: string } | null>(null);
  const [confirmState, setConfirmState] = useState<{ message: string; run: () => void } | null>(null);

  const stageParam = params.get('stage') || '';
  const selectedStage = (TRAINING_DEAL_STAGES as string[]).includes(stageParam) ? (stageParam as TrainingDealStage) : '';

  const pickStage = (id: TrainingDealStage | '') => {
    if (id) setCrmOnlyFilter(false);
    const p = new URLSearchParams(params);
    if (id && id !== selectedStage) p.set('stage', id);
    else p.delete('stage');
    setParams(p, { replace: true });
  };

  const studentsQ = useQuery({
    queryKey: ['training', 'students', 'levels', 'all'],
    enabled: !legacyCrm,
    queryFn: () => fetchAllPages<TrainingStudentOption>(
      (cursor) => api.get<Page<TrainingStudentOption>>(`/api/app/training/students?${qs({ limit: 200, cursor })}`),
    ),
  });
  const crmQuery = qs({ team: 'surgalt', accounts: 1 });
  const crmQ = useQuery({
    queryKey: ['records', crmQuery],
    enabled: !legacyCrm,
    queryFn: () => api.get<{ rows: Row[]; truncated: boolean }>(`/api/records?${crmQuery}`),
    refetchInterval: 120_000,
  });
  const classesQ = useQuery({
    queryKey: ['training', 'classes'],
    enabled: !legacyCrm,
    queryFn: () => api.get<Page<AdminTrainingClass>>('/api/app/training/classes'),
  });
  const coursesQ = useQuery({
    queryKey: ['training', 'courses'],
    enabled: !legacyCrm,
    queryFn: () => api.get<TrainingOverview>('/api/app/training/courses'),
  });
  const openAssessQ = useQuery({
    queryKey: ['training', 'assessments', 'open'],
    enabled: !legacyCrm,
    queryFn: () => api.get<Page<PlacementAssessment>>('/api/app/training/assessments?status=open'),
  });

  const invalidateAll = (classId?: string, studentId?: string) => {
    qc.invalidateQueries({ queryKey: ['training', 'students'] });
    qc.invalidateQueries({ queryKey: ['training', 'classes'] });
    qc.invalidateQueries({ queryKey: ['training', 'assessments'] });
    qc.invalidateQueries({ queryKey: ['training', 'courses'] });
    if (classId) {
      qc.invalidateQueries({ queryKey: ['training', 'class', classId] });
      qc.invalidateQueries({ queryKey: ['training', 'roster', classId] });
    }
    if (studentId) {
      qc.invalidateQueries({ queryKey: ['training', 'student', studentId] });
      qc.invalidateQueries({ queryKey: ['training', 'contract', studentId] });
    }
  };

  const markPaidMut = useMutation({
    mutationFn: ({ classId, studentId }: { classId: string; studentId: string }) =>
      api.patch(`/api/app/training/classes/${classId}/enrollments/${studentId}`, { markPaid: true }),
    onSuccess: (_, vars) => {
      invalidateAll(vars.classId, vars.studentId);
      toast(tr.enrollUpdated);
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  const setLevelMut = useMutation({
    mutationFn: ({ studentId, courseId }: { studentId: string; courseId: string }) =>
      api.patch(`/api/app/training/students/${studentId}/eligibility`, { courseId }),
    onSuccess: (_, vars) => {
      invalidateAll(undefined, vars.studentId);
      setPlaceTarget(null);
      toast(tr.levelUpdated);
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  const allStudents = studentsQ.data?.items || [];
  const allClasses = classesQ.data?.items || [];
  const activeCourses = (coursesQ.data?.items || []).filter((c) => c.active);
  const assessById = useMemo(
    () => new Map((openAssessQ.data?.items || []).map((x) => [x.id, x])),
    [openAssessQ.data],
  );

  const classified = useMemo(() => {
    const dealRows: { s: TrainingStudentOption; stage: TrainingDealStage; returning: boolean; waitDays: number | null }[] = [];
    let spaCount = 0;
    for (const s of allStudents) {
      if (isStudyingTrainingStudent(s)) spaCount += 1;
      const stage = trainingDealStage(s);
      if (!stage) continue;
      dealRows.push({
        s,
        stage,
        returning: isReturningTrainingStudent(s),
        waitDays: s.stageSince ? daysSince(s.stageSince) : null,
      });
    }
    return { dealRows, spaCount };
  }, [allStudents]);

  const originFiltered = useMemo(() => {
    if (origin === 'all') return classified.dealRows;
    return classified.dealRows.filter((r) => (origin === 'returning' ? r.returning : !r.returning));
  }, [classified.dealRows, origin]);

  const stageStats = useMemo(() => {
    const m = new Map<TrainingDealStage, { n: number; stale: number; returning: number; reported: number }>();
    for (const st of TRAINING_DEAL_STAGES) m.set(st, { n: 0, stale: 0, returning: 0, reported: 0 });
    for (const r of originFiltered) {
      const g = m.get(r.stage)!;
      g.n += 1;
      if (r.waitDays != null && r.waitDays >= 7) g.stale += 1;
      if (r.returning) g.returning += 1;
      if (r.stage === 'payment' && !r.s.paidAt && r.s.paymentReportedAt) g.reported += 1;
    }
    return m;
  }, [originFiltered]);

  const totalReported = stageStats.get('payment')?.reported || 0;
  const capacityMap = useMemo(
    () => computeLevelCapacity(activeCourses, allClasses, allStudents),
    [activeCourses, allClasses, allStudents],
  );
  const placedShortages = useMemo(
    () => activeCourses.filter((c) => capacityMap.get(c.id)?.shortage),
    [activeCourses, capacityMap],
  );
  const placedLevels = useMemo(() => {
    const ids = new Set<string>();
    for (const r of originFiltered) {
      if (r.stage === 'placed' && r.s.eligibleCourseId) ids.add(r.s.eligibleCourseId);
    }
    return activeCourses.filter((c) => ids.has(c.id));
  }, [originFiltered, activeCourses]);

  const listRows = useMemo(() => {
    const needle = search.trim().toLowerCase();
    const filtered = originFiltered.filter((r) => {
      if (selectedStage && r.stage !== selectedStage) return false;
      if (selectedStage === 'placed' && placedLevelFilter && r.s.eligibleCourseId !== placedLevelFilter) return false;
      if (lateOnly && (r.waitDays == null || r.waitDays < 7)) return false;
      if (reportedOnly && !(!r.s.paidAt && r.s.paymentReportedAt)) return false;
      if (needle) {
        const hay = `${r.s.fullName} ${r.s.phone || ''} ${r.s.activeClassName || ''} ${r.s.eligibleLevelCode || ''}`.toLowerCase();
        if (!hay.includes(needle)) return false;
      }
      return true;
    });
    const sorted = sortTrainingDealStudents(filtered.map((x) => x.s), sortMode);
    const byId = new Map(filtered.map((x) => [x.s.accountId, x]));
    return sorted.map((s) => byId.get(s.accountId)!);
  }, [originFiltered, selectedStage, placedLevelFilter, lateOnly, reportedOnly, search, sortMode]);

  const crmOnly = useMemo(
    () => (studentsQ.data && crmQ.data ? crmOnlyStudents(crmQ.data.rows, studentsQ.data.items, true) : []),
    [studentsQ.data, crmQ.data],
  );
  const crmShown = useMemo(() => {
    if (!crmOnlyFilter && (selectedStage || origin === 'returning' || lateOnly || reportedOnly)) return [];
    const needle = search.trim().toLowerCase();
    return needle ? crmOnly.filter((r) => crmStudentName(r).toLowerCase().includes(needle) || phoneMatches(r.contact?.phone, needle)) : crmOnly;
  }, [crmOnly, crmOnlyFilter, selectedStage, origin, lateOnly, reportedOnly, search]);
  const crmSections = useMemo(() => stageSections(crmShown, portal, SURGALT_JOURNEY), [crmShown, portal]);

  if (legacyCrm) {
    return (
      <div className="stack">
        <div style={{ padding: '12px 18px 0' }}>
          <button type="button" className="btn btn-sm" onClick={() => setLegacyCrm(false)}>
            <ArrowLeft size={14} /> {d.backToDeals}
          </button>
        </div>
        <FlowScreen me={me} team={team} />
      </div>
    );
  }

  const loading = studentsQ.isLoading || classesQ.isLoading || coursesQ.isLoading;
  const err = studentsQ.error || classesQ.error || coursesQ.error;
  const loc = localeFor(lang);

  const openLegacy = () => {
    setParams(new URLSearchParams(), { replace: true });
    setLegacyCrm(true);
  };

  return (
    <div className="page">
      <JourneyTabs
        current="deal"
        counts={{ deal: studentsQ.data ? classified.dealRows.length : undefined, spa: studentsQ.data ? classified.spaCount : undefined }}
        to={(p) => `/flow/${p}`}
        labels={phaseLabels}
      />
      <PageHeader
        eyebrow={d.eyebrow}
        title={d.title}
        subtitle={d.subtitle}
        actions={
          <>
            <Segmented
              size="sm"
              value={origin}
              onChange={(next) => {
                setOrigin(next);
                if (next === 'returning') setCrmOnlyFilter(false);
              }}
              options={[
                { value: 'all', label: d.originAll },
                { value: 'new', label: d.originNew },
                { value: 'returning', label: d.originReturning },
              ]}
            />
            <Link className="btn btn-sm" to="/sheet"><Table2 size={15} /> {tr.ws.hubOpenSheet}</Link>
            <button type="button" className="btn btn-ghost btn-sm" onClick={openLegacy}>{d.legacyToggle}</button>
            {!readOnly && <NewStudentButton me={me} team={team} />}
          </>
        }
      />
      {err && <AppError error={err} onRetry={() => { studentsQ.refetch(); classesQ.refetch(); coursesQ.refetch(); }} />}

      <div className="lanes lanes-deal">
        <section className="lane">
          <div className="lane-stages">
            {TRAINING_DEAL_STAGES.map((st) => {
              const g = stageStats.get(st)!;
              const active = selectedStage === st;
              return (
                <button
                  key={st}
                  type="button"
                  className={`lane-stage ${active ? 'on' : ''} ${g.n === 0 ? 'lane-empty' : ''}`}
                  style={{ '--sc': STAGE_COLOR[st] } as React.CSSProperties}
                  aria-pressed={active}
                  onClick={() => pickStage(st)}
                >
                  <span className="lane-stage-name">{d.stages[st]}</span>
                  <span className="lane-stage-foot">
                    <b className="tnum">{loading ? '…' : g.n}</b>
                    {g.reported > 0 && <span className="lane-stale" style={{ background: 'var(--warning-50)', color: 'var(--warning)' }}>● {g.reported}</span>}
                    {st === 'placed' && g.returning > 0 && <span className="lane-stale" style={{ background: 'var(--phase-spa-50)', color: 'var(--phase-spa-ink)' }}><RefreshCw size={11} /> {g.returning}</span>}
                    {g.stale > 0 && <span className="lane-stale"><AlarmClock size={11} /> {g.stale}</span>}
                  </span>
                </button>
              );
            })}
          </div>
        </section>
      </div>

      {studentsQ.data?.truncated && (
        <Callout tone="warning">{tr.ws.listTruncatedNote}</Callout>
      )}

      {selectedStage === 'placed' && placedShortages.length > 0 && (
        <div className="tr-badge-row" style={{ marginBottom: 10 }}>
          {placedShortages.map((c) => {
            const cap = capacityMap.get(c.id)!;
            const lbl = c.levelCode || c.title;
            return canManageClass ? (
              <button
                key={c.id}
                type="button"
                className="chip"
                style={{ borderColor: 'var(--warning-200)', background: 'var(--warning-50)', color: 'var(--warning)' }}
                onClick={() => setNewClassCourseId(c.id)}
              >
                <Plus size={12} /> {lbl}: {tr.ws.demandShortage(cap.waiting, cap.openSeats)}
              </button>
            ) : (
              <Badge key={c.id} tone="warning">
                {lbl}: {tr.ws.demandShortage(cap.waiting, cap.openSeats)}
              </Badge>
            );
          })}
        </div>
      )}

      <Card
        title={selectedStage ? d.stages[selectedStage] : tr.all}
        count={crmOnlyFilter ? crmShown.length : listRows.length}
        flush
        actions={
          <>
            {selectedStage && <button type="button" className="btn btn-ghost btn-sm" onClick={() => pickStage('')}>{tr.all}</button>}
            {!crmOnlyFilter && listRows.length > 0 && (
              <button
                type="button"
                className="btn btn-sm"
                onClick={() => startStudentFocus(listRows.map((x) => x.s.accountId), { label: selectedStage ? d.stages[selectedStage] : d.title })}
              >
                <Play size={13} /> {d.startFocus}
              </button>
            )}
          </>
        }
      >
        <div className="list-tools" style={{ flexWrap: 'wrap' }}>
          <label className="students-find" style={{ maxWidth: 260 }}>
            <Search size={15} aria-hidden />
            <input type="search" value={search} onChange={(e) => setSearch(e.target.value)} placeholder={d.searchPh} aria-label={d.searchPh} />
          </label>
          <select className="input" style={{ width: 'auto', minWidth: 140, height: 30, minHeight: 30, fontSize: 13 }} aria-label="Sort" value={sortMode} onChange={(e) => setSortMode(e.target.value as 'wait' | 'name' | 'level')}>
            <option value="wait">{d.sortWait}</option>
            <option value="name">{d.sortName}</option>
            <option value="level">{d.sortLevel}</option>
          </select>
          <button type="button" className={`chip ${lateOnly ? 'chip-on' : ''}`} aria-pressed={lateOnly} onClick={() => setLateOnly((v) => !v)}>
            <AlarmClock size={13} /> {d.lateChip}
          </button>
          {(totalReported > 0 || reportedOnly) && (
            <button type="button" className={`chip ${reportedOnly ? 'chip-on' : ''}`} aria-pressed={reportedOnly} onClick={() => setReportedOnly((v) => !v)}>
              {d.reportedChip} ({totalReported})
            </button>
          )}
          {(crmOnly.length > 0 || crmOnlyFilter) && (
            <button
              type="button"
              className={`chip ${crmOnlyFilter ? 'chip-on' : ''}`}
              aria-pressed={crmOnlyFilter}
              onClick={() => {
                const next = !crmOnlyFilter;
                setCrmOnlyFilter(next);
                if (next) {
                  pickStage('');
                  setLateOnly(false);
                  setReportedOnly(false);
                  setOrigin('all');
                }
              }}>
              {tr.ws.crmOnly}<span className="chip-n">{crmOnly.length}</span>
            </button>
          )}
          {selectedStage === 'placed' && placedLevels.length > 1 && (
            <>
              <button type="button" className={`chip ${placedLevelFilter === '' ? 'chip-on' : ''}`} aria-pressed={placedLevelFilter === ''} onClick={() => setPlacedLevelFilter('')}>
                {tr.all}
              </button>
              {placedLevels.map((c) => (
                <button
                  key={c.id}
                  type="button"
                  className={`chip tr-color-chip ${placedLevelFilter === c.id ? 'chip-on' : ''}`}
                  style={{ '--lc': levelColor(c.levelCode, c.sortOrder) } as React.CSSProperties}
                  aria-pressed={placedLevelFilter === c.id}
                  onClick={() => setPlacedLevelFilter((cur) => (cur === c.id ? '' : c.id))}
                >
                  {c.levelCode || c.title}
                </button>
              ))}
            </>
          )}
        </div>

        {crmOnlyFilter ? null : loading ? (
          <Skeleton lines={5} height={56} />
        ) : listRows.length === 0 && (crmShown.length > 0 || crmQ.isLoading) ? null : listRows.length === 0 ? (
          <EmptyState icon={<Sparkles size={22} />} title={d.empty} />
        ) : (
          <ul className="today-list today-list-plain">
            {listRows.map(({ s, stage, returning, waitDays }) => {
              const blocked = isBlockedPendingActivation(s);
              const assess = s.openAssessmentId ? assessById.get(s.openAssessmentId) : undefined;
              const isReported = !s.paidAt && !!s.paymentReportedAt;
              const isEarlyActive = s.enrollmentStatus === 'active' || s.enrollmentStatus === 'paused';
              const levelLabel = s.eligibleLevelCode || s.activeClassLevelCode || '';

              return (
                <li key={s.accountId} className="tr-deal-row">
                  <button
                    type="button"
                    className="today-row"
                    style={{ flex: 1, minWidth: 0 }}
                    onClick={() => openStudent(s.accountId, s.activeClassId || undefined)}
                  >
                    <Avatar name={s.fullName} size={32} />
                    <span className="today-who">
                      <span className="tr-badge-row" style={{ marginTop: 0, alignItems: 'center' }}>
                        <b className="today-name">{s.fullName}</b>
                        {s.phone && <span className="muted small tnum">{s.phone}</span>}
                        {levelLabel && (
                          <span className="tr-mini-level" style={{ '--lc': levelColor(levelLabel) } as React.CSSProperties}>{levelLabel}</span>
                        )}
                        <span className="xtag">{d.stages[stage]}</span>
                        {returning ? (
                          <Badge tone="brand">
                            <RefreshCw size={11} /> {s.eligibilitySource === 'repeat_required' ? d.returningRepeat : d.returningNext}
                            {s.completedCycles > 0 ? ` · ${d.cycleBadge(s.completedCycles + 1)}` : ''}
                          </Badge>
                        ) : (
                          <Badge tone="neutral">{d.originNew}</Badge>
                        )}
                        {isEarlyActive && <Badge tone="success">{d.earlyActiveBadge}</Badge>}
                        {blocked && <Badge tone="danger">{d.blockedBadge}</Badge>}
                        {isReported && (
                          <Badge tone="warning">
                            ● {d.reportedChip}
                            {s.paymentReportedAt ? ` · ${new Date(s.paymentReportedAt).toLocaleString(loc, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })}` : ''}
                          </Badge>
                        )}
                      </span>
                      <span className="today-do">
                        {[
                          s.activeClassName,
                          stage === 'contract' && s.contractStatus === 'pending_guardian' ? tr.contractPendingGuardian : stage === 'contract' ? tr.contractUnsigned : '',
                          stage === 'assessment' && s.openAssessmentStatus ? tr.assessStatus[s.openAssessmentStatus] : '',
                          stage === 'assessment' && assess?.scheduledAt
                            ? new Date(assess.scheduledAt).toLocaleString(loc, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })
                            : '',
                          stage === 'placed' && s.eligibilitySource ? (tr.eligibilitySources[s.eligibilitySource] || '') : '',
                          stage === 'payment' && s.contractStatus === 'signed' ? tr.contractSigned : '',
                          waitDays != null ? d.daysShort(waitDays) : '',
                        ].filter(Boolean).join(' · ')}
                      </span>
                    </span>
                    <ChevronRight size={16} className="muted" aria-hidden />
                  </button>
                  {!readOnly && (
                    <div className="tr-deal-actions">
                      {stage === 'account' && (
                        <button type="button" className="btn btn-sm" onClick={() => setPlaceTarget(s)}>
                          {tr.placeStudent}
                        </button>
                      )}
                      {stage === 'assessment' && assess && (
                        <>
                          <button type="button" className="btn btn-sm" onClick={() => setAssessModal({ item: assess, mode: 'schedule' })}>
                            <CalendarClock size={13} /> {tr.scheduleAssess}
                          </button>
                          <button type="button" className="btn btn-primary btn-sm" onClick={() => setAssessModal({ item: assess, mode: 'complete' })}>
                            <Check size={13} /> {tr.placeStudent}
                          </button>
                        </>
                      )}
                      {stage === 'placed' && s.eligibleCourseId && (
                        <button type="button" className="btn btn-primary btn-sm" onClick={() => setEnrollTarget(s)}>
                          <UserPlus size={13} /> {d.enrollBtn}
                        </button>
                      )}
                      {stage === 'contract' && s.activeClassId && s.contractStatus !== 'unsigned' && (
                        <button
                          type="button"
                          className="btn btn-sm"
                          onClick={() => setContractTarget({ studentId: s.accountId, studentName: s.fullName, classId: s.activeClassId! })}
                        >
                          <FileText size={13} /> {d.viewContract}
                        </button>
                      )}
                      {stage === 'payment' && s.activeClassId && (
                        <>
                          {s.contractStatus !== 'unsigned' && (
                            <button
                              type="button"
                              className="btn btn-ghost btn-sm"
                              onClick={() => setContractTarget({ studentId: s.accountId, studentName: s.fullName, classId: s.activeClassId! })}
                            >
                              <FileText size={13} /> {d.viewContract}
                            </button>
                          )}
                          {blocked ? (
                            <button type="button" className="btn btn-sm" onClick={() => openStudent(s.accountId, s.activeClassId || undefined)}>
                              {d.checkBtn}
                            </button>
                          ) : canManageClass && !s.paidAt ? (
                            <button
                              type="button"
                              className="btn btn-primary btn-sm"
                              disabled={markPaidMut.isPending}
                              onClick={() => setConfirmState({
                                message: d.confirmMarkPaid(s.fullName),
                                run: () => markPaidMut.mutate({ classId: s.activeClassId!, studentId: s.accountId }),
                              })}
                            >
                              <Check size={13} /> {tr.markPaid}
                            </button>
                          ) : null}
                        </>
                      )}
                    </div>
                  )}
                </li>
              );
            })}
          </ul>
        )}
      </Card>

      {crmQ.isLoading && !loading && <Skeleton lines={2} height={54} />}
      {crmQ.error && <AppError error={crmQ.error} onRetry={() => crmQ.refetch()} />}
      {crmShown.length > 0 && (
        <Fold key={String(crmOnlyFilter)} defaultOpen title={tr.ws.crmOnly} hint={crmShown.length}>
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

      {placeTarget && (
        <Modal title={`${tr.placeStudent} · ${placeTarget.fullName}`} size="sm" onClose={() => setPlaceTarget(null)}>
          <div className="tr-level-strip">
            {activeCourses.map((c) => (
              <button
                key={c.id}
                type="button"
                className="chip tr-color-chip"
                style={{ '--lc': levelColor(c.levelCode, c.sortOrder) } as React.CSSProperties}
                disabled={setLevelMut.isPending}
                onClick={() => setLevelMut.mutate({ studentId: placeTarget.accountId, courseId: c.id })}
              >
                {c.levelCode || c.title}
              </button>
            ))}
          </div>
        </Modal>
      )}

      {enrollTarget && enrollTarget.eligibleCourseId && (
        <QuickEnrollModal
          student={enrollTarget}
          classes={allClasses.filter((c) => c.courseId === enrollTarget.eligibleCourseId && (c.status === 'open' || c.status === 'in_progress'))}
          canActivate={canManageClass}
          onClose={() => setEnrollTarget(null)}
          onEnrolled={(classId) => {
            invalidateAll(classId, enrollTarget.accountId);
            setEnrollTarget(null);
            toast(tr.enrolledOk);
          }}
        />
      )}

      {newClassCourseId && (
        <ClassModal
          courseId={newClassCourseId}
          courses={activeCourses}
          cls={null}
          onClose={() => setNewClassCourseId(null)}
        />
      )}

      {assessModal && (
        <AssessmentModal
          item={assessModal.item}
          mode={assessModal.mode}
          courses={activeCourses}
          coursesLoading={coursesQ.isLoading}
          coursesError={coursesQ.error}
          onRetryCourses={() => coursesQ.refetch()}
          onClose={() => setAssessModal(null)}
        />
      )}

      {contractTarget && (
        <TrainingContractModal
          studentId={contractTarget.studentId}
          studentName={contractTarget.studentName}
          classId={contractTarget.classId}
          canVoid={canManageClass}
          onClose={() => setContractTarget(null)}
        />
      )}

      <TrainingConfirmModal
        open={!!confirmState}
        message={confirmState?.message || ''}
        busy={markPaidMut.isPending}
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

export function QuickEnrollModal({
  student,
  classes,
  canActivate = true,
  onClose,
  onEnrolled,
}: {
  student: { accountId: string; fullName: string; eligibleLevelCode?: string | null };
  classes: AdminTrainingClass[];
  canActivate?: boolean;
  onClose: () => void;
  onEnrolled: (classId: string) => void;
}) {
  const tr = useTrainingT();
  const a = useAppT();
  const { lang } = useT();
  const toast = useToast();
  const errText = useTrainingError();
  const d = tr.ws.deals;
  const [asActive, setAsActive] = useState(false);

  const mut = useMutation({
    mutationFn: (classId: string) =>
      api.post(`/api/app/training/classes/${classId}/enrollments`, {
        studentId: student.accountId,
        status: canActivate && asActive ? 'active' : 'pending',
      }),
    onSuccess: (_, classId) => onEnrolled(classId),
    onError: (e) => toast(errText(e), 'error'),
  });

  return (
    <Modal title={d.enrollModalTitle(student.fullName, student.eligibleLevelCode || '')} size="sm" onClose={onClose}>
      <div className="stack">
        <p className="muted small" style={{ margin: 0 }}>{d.enrollPendingHint}</p>
        {canActivate && (
          <label className="small" style={{ display: 'inline-flex', alignItems: 'center', gap: 6, cursor: 'pointer' }}>
            <input type="checkbox" checked={asActive} onChange={(e) => setAsActive(e.target.checked)} />
            {d.enrollAsActive}
          </label>
        )}
        {classes.length === 0 ? (
          <p className="muted small">{d.noOpenClassesForLevel}</p>
        ) : (
          <ul className="att-list">
            {classes.map((cl) => {
              const full = cl.seats != null && cl.seatsTaken >= cl.seats;
              return (
                <li key={cl.id} className="att-row">
                  <div className="att-who">
                    <b>{cl.name}</b>
                    <small className="muted">
                      {[
                        a.classStatus[cl.status] || cl.status,
                        cl.teacherName,
                        cl.startsOn ? shortDate(cl.startsOn, lang) : '',
                        cl.seats != null ? a.seatsOf(cl.seatsTaken, cl.seats) : `${cl.seatsTaken}`,
                      ].filter(Boolean).join(' · ')}
                    </small>
                  </div>
                  <button type="button" className="btn btn-primary btn-sm" disabled={full || mut.isPending} onClick={() => mut.mutate(cl.id)}>
                    {d.enrollBtn}
                  </button>
                </li>
              );
            })}
          </ul>
        )}
      </div>
    </Modal>
  );
}
