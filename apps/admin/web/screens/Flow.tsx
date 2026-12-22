// One phase of the journey on one page: every pipeline of the phase as a row of stages with how many students
// are in each, and below it the students of the stage you pick, each with its next step one or two clicks away.
//   /flow/deal — ① Deals: talking with the student until the contract is signed and our fee is paid
//   /flow/spa  — ② SPA: applications, results, tuition, visa, flight… until the first day of school
import { useMemo } from 'react';
import { Link, useParams } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import { Table2, Sparkles, AlarmClock, Lock } from 'lucide-react';
import { api, qs } from '../api';
import { useT } from '../i18n';
import { usePortal, stageColor, daysSince, pipelineShort, type Me, type Row } from '../lib';
import { Card, EmptyState, ErrorBox, PageHeader, Segmented, Skeleton } from '../components/ui';
import { WorkList, WorkRow, NextAction, QuickFill, studentKey } from '../components/WorkList';
import { UniversityFilter } from '../components/UniversityFilter';
import { SortControl } from '../components/SortControl';
import { readSort, sortRows, type SortDir, type SortKey } from '../listSort';
import { universityColumns, universityOptions, useUniversityOf } from '../university';
import { JourneyTabs, PhaseTag } from '../components/Phase';
import { teamFlow, type Phase } from '../../shared/flows';
import { pipelineOf, requiredAt, type Portal } from '../../shared/portal';
import { isManager } from '../../shared/perms';
import { nice } from '../../shared/text';
import type { Team } from '../../shared/teams';
import { KeptNote, useCameWithChoices, useKeptParams, useRemembered } from '../data/remember';

/** The fields any stage of these pipelines needs, so each row knows whether it can move on. */
export function requiredCodes(portal: Portal | undefined, et: number, cats: number[]) {
  const out = new Set<string>();
  if (!portal) return [];
  for (const cat of cats) for (const st of pipelineOf(portal, et, cat)?.stages || []) for (const c of requiredAt(portal, et, cat, st.id)) if (c.startsWith('UF_')) out.add(c);
  return [...out].slice(0, 80);
}

export function FlowScreen({ me, team }: { me: Me; team: Team }) {
  const { t } = useT();
  const portal = usePortal().data;
  const phase = (useParams().phase === 'spa' ? 'spa' : 'deal') as Phase;
  const linked = useCameWithChoices();
  const [params, setParams] = useKeptParams(`flow/${team.id}/${phase}`, ['stage', 'uni', 'sort', 'dir', 'late']);
  const stage = params.get('stage') || '';
  const uni = params.get('uni') || '';
  const flow = teamFlow(team);
  const manager = isManager(me.persona);
  const [who, setWho] = useRemembered<'all' | 'mine'>(`flow/${team.id}/who`, 'all', { valid: (v) => v === 'mine' });
  const et = phase === 'deal' ? 2 : flow.spa?.entityTypeId;
  const cats = phase === 'deal' ? flow.dealCats : flow.spa?.categoryIds || [];
  // The school fields first, so the list's 80-column limit never drops them
  const uniCols = phase === 'spa' ? universityColumns(et) : [];
  const columns = useMemo(() => (et ? [...new Set([...uniCols, ...requiredCodes(portal, et, cats)])].slice(0, 80) : []), [portal, et, cats.join(','), uniCols.join(',')]); // eslint-disable-line react-hooks/exhaustive-deps
  const query = qs({ team: team.id, entityTypeId: et, categoryIds: cats.join(','), columns: columns.join(','), mine: manager && who === 'mine' ? 1 : undefined });
  const q = useQuery({ queryKey: ['records', query], enabled: !!et && !!portal, queryFn: () => api.get<{ rows: Row[] }>(`/api/records?${query}`), refetchInterval: 120_000 });
  const all = q.data?.rows || [];
  const { universityOf, ready } = useUniversityOf(portal);
  const unis = useMemo(() => (uniCols.length ? universityOptions(all, universityOf, studentKey) : []), [all, universityOf, uniCols.length]);
  // Picking a university narrows the stage counts and the list alike
  const rows = useMemo(() => (uni ? all.filter((r) => universityOf(r)?.key === uni) : all), [all, uni, universityOf]);

  const byStage = useMemo(() => {
    const m = new Map<string, { n: number; stale: number }>();
    for (const r of rows) {
      const g = m.get(r.stageId) || { n: 0, stale: 0 };
      g.n++; if (daysSince(r.movedTime || r.updatedTime) >= 7) g.stale++;
      m.set(r.stageId, g);
    }
    return m;
  }, [rows]);
  // Sorting: the longest wait in the stage first unless the person picks another order
  const sortKeys: SortKey[] = ['moved', 'updated', 'created', 'name', ...(uniCols.length ? ['school' as const] : []), ...(phase === 'deal' ? ['amount' as const] : [])];
  const [sort, dir] = readSort(params, sortKeys, ['moved', 'asc']);
  const late = params.get('late') === '1';
  const list = useMemo(() => sortRows(rows.filter((r) => (!stage || r.stageId === stage) && (!late || daysSince(r.movedTime || r.updatedTime) >= 7)), sort, dir, universityOf),
    [rows, stage, late, sort, dir, universityOf]);
  const setSort = (k: SortKey, d: SortDir) => {
    if (k === 'moved' && d === 'asc') { params.delete('sort'); params.delete('dir'); } else { params.set('sort', k); params.set('dir', d); }
    setParams(params, { replace: true });
  };
  const toggleLate = () => { if (late) params.delete('late'); else params.set('late', '1'); setParams(params, { replace: true }); };
  const pick = (id: string) => { if (id && id !== stage) params.set('stage', id); else params.delete('stage'); setParams(params, { replace: true }); };
  const pickUni = (key: string) => { if (key) params.set('uni', key); else params.delete('uni'); setParams(params, { replace: true }); };
  const uniName = unis.find((u) => u.key === uni)?.name;
  // The table opens on the same stage and university
  const tableQs = new URLSearchParams();
  if (stage) tableQs.set('stage', stage);
  if (uni && uniCols.length) tableQs.set('uni', uni);
  const tableLink = tableQs.size ? `/sheet?${tableQs}` : '/sheet';
  const stageName = stage && portal ? nice(portal.pipelines.flatMap((p) => p.stages).find((s) => s.id === stage)?.name || '') : '';

  if (!et) return <div className="page"><EmptyState title={t.nothingHere} /></div>;
  return (
    <div className="page">
      <JourneyTabs current={phase} counts={{ [phase]: q.data ? all.length : undefined }} to={(p) => `/flow/${p}`} />
      <PageHeader eyebrow={t.phaseN(phase === 'deal' ? 1 : 2)} title={phase === 'deal' ? t.phaseDealLong : t.phaseSpaLong}
        subtitle={phase === 'deal' ? t.phaseDealHint : t.phaseSpaHint}
        actions={<>
          {uniCols.length > 0 && <UniversityFilter options={unis} value={uni} onChange={pickUni} />}
          {manager ? <Segmented size="sm" value={who} onChange={setWho} options={[{ value: 'all', label: t.wholeTeam }, { value: 'mine', label: t.onlyMine }]} />
            : <span className="own-note" title={t.ownOnlyNote}><Lock size={13} /> {t.onlyMine}</span>}
          <Link className="btn btn-sm" to={tableLink}><Table2 size={15} /> {t.openAsTable}</Link>
        </>} />
      <KeptNote key={phase} on={linked ? '' : [stage, uni, late && 'late'].filter(Boolean).join()} onClear={() => { for (const k of ['stage', 'uni', 'late']) params.delete(k); setParams(params, { replace: true }); }} />
      {q.error && <ErrorBox error={q.error} onRetry={() => q.refetch()} />}

      <div className={`lanes lanes-${phase}`}>
        {cats.map((cat, i) => {
          const pipe = portal && pipelineOf(portal, et, cat);
          if (!pipe) return null;
          const stages = pipe.stages.filter((s) => s.semantics === 'process');
          const total = stages.reduce((n, s) => n + (byStage.get(s.id)?.n || 0), 0);
          return (
            <section key={cat} className="lane">
              <header className="lane-head">
                {phase === 'spa' && cats.length > 1 && <span className="lane-n">{i + 1}</span>}
                <h2>{phase === 'deal' ? nice(pipe.name) : pipelineShort(portal, et, cat)}</h2>
                <span className="lane-total tnum">{q.isLoading ? '…' : total}</span>
              </header>
              <div className="lane-stages">
                {stages.map((s) => {
                  const g = byStage.get(s.id);
                  return (
                    <button key={s.id} className={`lane-stage ${stage === s.id ? 'on' : ''} ${!g ? 'lane-empty' : ''}`} style={{ '--sc': stageColor(s.color) } as React.CSSProperties}
                      onClick={() => pick(s.id)} aria-pressed={stage === s.id}>
                      <span className="lane-stage-name">{nice(s.name)}</span>
                      <span className="lane-stage-foot">
                        <b className="tnum">{q.isLoading ? '…' : g?.n || 0}</b>
                        {g?.stale ? <span className="lane-stale" title={t.attentionHint}><AlarmClock size={12} /> {g.stale}</span> : null}
                      </span>
                    </button>
                  );
                })}
              </div>
            </section>
          );
        })}
      </div>

      <Card title={[stageName || t.allStages, uniName].filter(Boolean).join(' · ')} count={list.length} flush
        actions={<>
          {uni && <button className="btn btn-ghost btn-sm" onClick={() => pickUni('')}>{t.allUniversities}</button>}
          {stage && <button className="btn btn-ghost btn-sm" onClick={() => pick('')}>{t.allStages}</button>}
        </>}>
        <div className="list-tools">
          <SortControl keys={sortKeys} sort={sort} dir={dir} onChange={setSort} />
          <button type="button" className={`chip ${late ? 'chip-on' : ''}`} aria-pressed={late} onClick={toggleLate} title={t.onlyLateHint}>
            <AlarmClock size={13} /> {t.onlyLate}
          </button>
        </div>
        {q.isLoading || (uni && !ready) ? <Skeleton lines={5} height={56} /> : (
          <WorkList rows={list} render={(r) => {
            // Each university is its own row, so say which one
            const u = phase === 'spa' ? universityOf(r) : null;
            const sub = u ? <><PhaseTag phase="spa" sub={pipelineShort(portal, r.entityTypeId, r.categoryId)} /><span className="wrow-uni">{u.name}</span></> : undefined;
            return <WorkRow key={r.key} r={r} sub={sub} aside={<NextAction r={r} />} below={<QuickFill r={r} />} />;
          }}
            empty={<EmptyState icon={<Sparkles size={22} />} title={t.noOneHere} />} />
        )}
      </Card>
    </div>
  );
}
