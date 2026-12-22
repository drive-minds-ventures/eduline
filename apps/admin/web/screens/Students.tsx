// Every student of mine (or of my team, for a manager) in one plain list: who, the one next step, where they are.
// A row of buttons on top filters by part of the journey, and the list comes in sections by stage, each with its count
// (or as one list, if the person turns that off). Nothing on a row moves a student; the card does that.
import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Layers, Search } from 'lucide-react';
import { api } from '../api';
import { useT } from '../i18n';
import { useUX } from '../uxText';
import { usePortal, useUsers, pipelineShort, type Me, type Row } from '../lib';
import { Card, PageHeader, Skeleton, ErrorBox, EmptyState, plainStage } from '../components/ui';
import { useOpenRecord } from '../components/RecordView';
import { studentKey } from '../components/WorkList';
import { NewStudentButton } from '../components/NewStudent';
import { UniversityFilter } from '../components/UniversityFilter';
import { SortControl } from '../components/SortControl';
import { readSort, sortRows, type SortDir, type SortKey } from '../listSort';
import { teamRowsQuery, universityOptions, useUniversityOf } from '../university';
import { describe, kindOf, rankOf, urgency } from '../nextStep';
import { stageSections } from '../stageSections';
import { phoneMatches } from '../../shared/text';
import type { Team } from '../../shared/teams';
import { KeptNote, useCameWithChoices, useKeptParams, useRemembered } from '../data/remember';
import { markOk, useMarks } from '../data/marks';
import { MarkFilter } from '../data/MarkButtons';
import { KeptFold, StudentBoard, StudentLine, StudentsLookButton, StudentTiles, useStudentsLook, type Shown } from '../data/Students';

const groupOf = (r: Row) => (r.entityTypeId === 2 ? 'deal' : `${r.entityTypeId}:${r.categoryId}`);

export function StudentsScreen({ me, team }: { me: Me; team: Team }) {
  const ux = useUX();
  const { lang } = useT();
  const reviewLabel = { mn: 'Гараар шалгах', en: 'Manual review', ko: '수동 검토' }[lang];
  // A link with its own choices starts from those, and leaves what I had alone
  const linked = useCameWithChoices();
  const [reviewOnly, setReviewOnly] = useRemembered(`students/${team.id}/review`, false, { skip: linked });
  const look = useStudentsLook();
  const marks = useMarks();
  const [markFilter, setMarkFilter] = useRemembered<string[]>(`students/${team.id}/marks`, [], { skip: linked });
  const [closed, setClosed] = useRemembered<string[]>(`students/${team.id}/closed`, []);
  const portal = usePortal().data;
  const users = useUsers().data;
  const open = useOpenRecord();
  const [params, setParams] = useKeptParams(`students/${team.id}`, ['uni', 'sort', 'dir', 'view']);
  const assigned = Number(params.get('assigned')) || undefined;
  const uni = params.get('uni') || '';
  const byStage = params.get('view') !== 'list';
  const setByStage = (on: boolean) => { if (on) params.delete('view'); else params.set('view', 'list'); setParams(params, { replace: true }); };
  const [group, setGroup] = useRemembered(`students/${team.id}/group`, '', { skip: linked });
  const [text, setText] = useState('');
  // The school fields of the team's university items (the API keeps only those of the types it reads)
  const query = teamRowsQuery(team.id, assigned) + '&reviews=1';
  const q = useQuery({ queryKey: ['records', query], queryFn: () => api.get<{ rows: Row[] }>(`/api/records?${query}`), refetchInterval: reviewOnly ? 30_000 : 120_000 });
  const all = q.data?.rows || [];
  const { universityOf, ready } = useUniversityOf(portal);
  const unis = useMemo(() => universityOptions(all, universityOf, studentKey), [all, universityOf]);
  // A university keeps only that school's applications, so each student's line is their next step there
  const rows = useMemo(() => (uni ? all.filter((r) => universityOf(r)?.key === uni) : all), [all, uni, universityOf]);
  // Most urgent first unless the person picks another order
  const sortKeys: SortKey[] = ['urgent', 'moved', 'updated', 'created', 'name', ...(unis.length ? ['school' as const] : [])];
  const [sort, dir] = readSort(params, sortKeys, ['urgent', 'desc']);
  const setSort = (k: SortKey, d: SortDir) => {
    if (k === 'urgent' && d === 'desc') { params.delete('sort'); params.delete('dir'); } else { params.set('sort', k); params.set('dir', d); }
    setParams(params, { replace: true });
  };
  const pickUni = (key: string) => { setGroup(''); if (key) params.set('uni', key); else params.delete('uni'); setParams(params, { replace: true }); };

  const journey = useMemo(() => team.scopes.map((s) => (s.entityTypeId === 2 ? 'deal' : `${s.entityTypeId}:${s.categoryId}`)), [team]);
  // The buttons: All, before the contract (deals), then each smart process in journey order
  const groups = useMemo(() => {
    const m = new Map<string, number>();
    for (const r of rows) m.set(groupOf(r), (m.get(groupOf(r)) || 0) + 1);
    const order = journey;
    return [...m.entries()].sort((a, b) => order.indexOf(a[0]) - order.indexOf(b[0]))
      .map(([id, n]) => ({ id, n, label: id === 'deal' ? ux.beforeContract : plainStage(pipelineShort(portal, Number(id.split(':')[0]), Number(id.split(':')[1]))) }));
  }, [rows, journey, portal, ux]);

  const reviewStudents = new Set(rows.filter(r => r.reviewCount).map(r => studentKey(r))).size;
  const list = useMemo(() => {
    const needle = text.trim().toLowerCase();
    const pick = rows.filter((r) => (!reviewOnly || r.reviewCount) && markOk(marks, markFilter, r) && (!group || groupOf(r) === group) && (!needle || (r.contact?.name || r.title || '').toLowerCase().includes(needle) || phoneMatches(r.contact?.phone, needle)));
    // One line per student: their most urgent item
    const by = new Map<string, Row>();
    for (const r of pick) {
      const k = studentKey(r);
      const prev = by.get(k);
      if (!prev || rankOf(kindOf(r)) < rankOf(kindOf(prev)) || (rankOf(kindOf(r)) === rankOf(kindOf(prev)) && urgency(r) > urgency(prev))) by.set(k, r);
    }
    const urgentFirst = [...by.values()].sort((a, b) => rankOf(kindOf(a)) - rankOf(kindOf(b)) || urgency(b) - urgency(a));
    return sortRows(urgentFirst, sort, dir, universityOf);
  }, [rows, reviewOnly, group, text, sort, dir, universityOf, markFilter, marks.stars, marks.tags]);

  const who = assigned ? users?.find((u) => u.id === assigned)?.name : undefined;
  const nameOf = (r: Row) => r.contact?.name || (r.title || `#${r.id}`).split(' — ')[0];
  const shown = useMemo(() => list.slice(0, 300), [list]);
  // Sections count every student (the plain list stops at 300); each can be folded away
  const sections = useMemo(() => (byStage || look.as === 'board' ? stageSections(list, portal, journey) : []), [byStage, look.as, list, portal, journey]);
  const manyPipes = new Set(sections.map((x) => x.pipeline)).size > 1;
  const titleOf = (x: (typeof sections)[number]) => (manyPipes && x.pipeline ? `${plainStage(x.pipeline)} · ${x.name}` : x.name);
  const shownOf = (r: Row): Shown => {
    const step = describe(r, portal, ux);
    const u = universityOf(r);
    const context = u && !uni && !look.extra.includes('school') ? `${u.name} · ${step.text}` : step.text;
    const text = r.reviewCount ? `${context} · ${reviewLabel} · ${r.reviewCount}` : context;
    return { row: r, name: nameOf(r), text, when: step.when, late: step.late };
  };
  const facts = { look, portal, users, schoolOf: (r: Row) => universityOf(r)?.name || '' };
  const listOf = (rs: Row[]) => (look.as === 'cards' ? <StudentTiles list={rs.map(shownOf)} marks={marks} onOpen={open} {...facts} />
    : <ul className="today-list today-list-plain students-list">{rs.map((r) => <StudentLine key={r.key} s={shownOf(r)} marks={marks} onOpen={() => open(r)} {...facts} />)}</ul>);
  const clear = () => { setGroup(''); setReviewOnly(false); setMarkFilter([]); if (uni) pickUni(''); };

  return (
    <div className="page home-focus">
      <PageHeader title={who ? `${ux.students} · ${who}` : ux.students} subtitle={ux.studentsSub} help={ux.tips.students}
        actions={<>
          {assigned && <button className="btn btn-ghost btn-sm" onClick={() => { params.delete('assigned'); setParams(params); }}>{ux.allStudents}</button>}
          <NewStudentButton me={me} team={team} />
        </>} />
      <div className="students-tools">
        <div className="card-chips" role="group" aria-label={ux.students}>
          <button className={`chip ${!reviewOnly && group === '' ? 'chip-on' : ''}`} aria-pressed={!reviewOnly && group === ''} onClick={() => { setGroup(''); setReviewOnly(false); }}>{ux.allStudents}</button>
          {(reviewStudents > 0 || reviewOnly) && <button className={`chip ${reviewOnly ? 'chip-on' : ''}`} aria-pressed={reviewOnly}
            onClick={() => { setGroup(''); setReviewOnly(!reviewOnly); }}>{reviewLabel}<span className="chip-n">{reviewStudents}</span></button>}
          {groups.length > 1 && groups.map((g) => (
            <button key={g.id} className={`chip ${group === g.id ? 'chip-on' : ''}`} aria-pressed={group === g.id} onClick={() => setGroup(group === g.id ? '' : g.id)}>
              {g.label}<span className="chip-n">{g.n}</span>
            </button>
          ))}
        </div>
        <label className="students-find">
          <Search size={16} aria-hidden />
          <input type="search" value={text} onChange={(e) => setText(e.target.value)} placeholder={ux.findName} aria-label={ux.findName} />
        </label>
        <UniversityFilter options={unis} value={uni} onChange={pickUni} />
        <SortControl keys={sortKeys} sort={sort} dir={dir} onChange={setSort} />
        {look.as !== 'board' && <button type="button" className={`chip ${byStage ? 'chip-on' : ''}`} aria-pressed={byStage} onClick={() => setByStage(!byStage)}>
          <Layers size={15} aria-hidden /> {ux.byStageView}
        </button>}
        <StudentsLookButton look={look} />
        <MarkFilter marks={marks} value={markFilter} onChange={setMarkFilter} />
      </div>
      <KeptNote on={linked ? '' : [uni, group, reviewOnly && 'review', ...markFilter].filter(Boolean).join()} onClear={clear} />
      <Card flush>
        {q.isLoading || (uni && !ready) ? <Skeleton lines={6} height={52} /> : q.error ? <ErrorBox error={q.error} onRetry={() => q.refetch()} /> : !list.length ? (
          <EmptyState title={ux.noStudents} />
        ) : (
          look.as === 'board' ? <StudentBoard sections={sections} titleOf={titleOf} shown={shownOf} marks={marks} onOpen={open} {...facts} />
            : byStage ? (
              <div className="students-sections">
                {sections.map((x) => (
                  <KeptFold key={x.id} title={titleOf(x)} hint={ux.studentCount(x.rows.length)} open={!closed.includes(x.id)}
                    onToggle={() => setClosed(closed.includes(x.id) ? closed.filter((y) => y !== x.id) : [...closed, x.id])}>{listOf(x.rows)}</KeptFold>
                ))}
              </div>
            ) : listOf(shown)
        )}
      </Card>
    </div>
  );
}
