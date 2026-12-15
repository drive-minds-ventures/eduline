// Every student of mine (or of my team, for a manager) in one plain list: who, the one next step, where they are.
// A row of buttons on top filters by part of the journey. Nothing on a row moves a student; the card does that.
import { useMemo, useState } from 'react';
import { useSearchParams } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import { Search } from 'lucide-react';
import { api } from '../api';
import { useUX } from '../uxText';
import { usePortal, useUsers, pipelineShort, type Me, type Row } from '../lib';
import { Card, PageHeader, Skeleton, ErrorBox, EmptyState, plainStage } from '../components/ui';
import { useOpenRecord } from '../components/RecordView';
import { studentKey } from '../components/WorkList';
import { UniversityFilter } from '../components/UniversityFilter';
import { SortControl } from '../components/SortControl';
import { readSort, sortRows, type SortDir, type SortKey } from '../listSort';
import { teamRowsQuery, universityOptions, useUniversityOf } from '../university';
import { describe, kindOf, rankOf, urgency } from '../nextStep';
import { TodayRow } from './Homes';
import { phoneMatches } from '../../shared/text';
import type { Team } from '../../shared/teams';

const groupOf = (r: Row) => (r.entityTypeId === 2 ? 'deal' : `${r.entityTypeId}:${r.categoryId}`);

export function StudentsScreen({ me, team }: { me: Me; team: Team }) {
  const ux = useUX();
  const portal = usePortal().data;
  const users = useUsers().data;
  const open = useOpenRecord();
  const [params, setParams] = useSearchParams();
  const assigned = Number(params.get('assigned')) || undefined;
  const uni = params.get('uni') || '';
  const [group, setGroup] = useState('');
  const [text, setText] = useState('');
  // The school fields of the team's university items (the API keeps only those of the types it reads)
  const query = teamRowsQuery(team.id, assigned);
  const q = useQuery({ queryKey: ['records', query], queryFn: () => api.get<{ rows: Row[] }>(`/api/records?${query}`), refetchInterval: 120_000 });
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

  // The buttons: All, before the contract (deals), then each smart process in journey order
  const groups = useMemo(() => {
    const m = new Map<string, number>();
    for (const r of rows) m.set(groupOf(r), (m.get(groupOf(r)) || 0) + 1);
    const order = team.scopes.map((s) => (s.entityTypeId === 2 ? 'deal' : `${s.entityTypeId}:${s.categoryId}`));
    return [...m.entries()].sort((a, b) => order.indexOf(a[0]) - order.indexOf(b[0]))
      .map(([id, n]) => ({ id, n, label: id === 'deal' ? ux.beforeContract : plainStage(pipelineShort(portal, Number(id.split(':')[0]), Number(id.split(':')[1]))) }));
  }, [rows, team, portal, ux]);

  const list = useMemo(() => {
    const needle = text.trim().toLowerCase();
    const pick = rows.filter((r) => (!group || groupOf(r) === group) && (!needle || (r.contact?.name || r.title || '').toLowerCase().includes(needle) || phoneMatches(r.contact?.phone, needle)));
    // One line per student: their most urgent item
    const by = new Map<string, Row>();
    for (const r of pick) {
      const k = studentKey(r);
      const prev = by.get(k);
      if (!prev || rankOf(kindOf(r)) < rankOf(kindOf(prev)) || (rankOf(kindOf(r)) === rankOf(kindOf(prev)) && urgency(r) > urgency(prev))) by.set(k, r);
    }
    const urgentFirst = [...by.values()].sort((a, b) => rankOf(kindOf(a)) - rankOf(kindOf(b)) || urgency(b) - urgency(a));
    return sortRows(urgentFirst, sort, dir, universityOf);
  }, [rows, group, text, sort, dir, universityOf]);

  const who = assigned ? users?.find((u) => u.id === assigned)?.name : undefined;
  const nameOf = (r: Row) => r.contact?.name || (r.title || `#${r.id}`).split(' — ')[0];

  return (
    <div className="page home-focus">
      <PageHeader title={who ? `${ux.students} · ${who}` : ux.students} subtitle={ux.studentsSub} help={ux.tips.students}
        actions={assigned ? <button className="btn btn-ghost btn-sm" onClick={() => { params.delete('assigned'); setParams(params); }}>{ux.allStudents}</button> : undefined} />
      <div className="students-tools">
        <div className="card-chips" role="group" aria-label={ux.students}>
          <button className={`chip ${group === '' ? 'chip-on' : ''}`} aria-pressed={group === ''} onClick={() => setGroup('')}>{ux.allStudents}</button>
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
      </div>
      <Card flush>
        {q.isLoading || (uni && !ready) ? <Skeleton lines={6} height={52} /> : q.error ? <ErrorBox error={q.error} onRetry={() => q.refetch()} /> : !list.length ? (
          <EmptyState title={ux.noStudents} />
        ) : (
          <ul className="today-list today-list-plain students-list">
            {list.slice(0, 300).map((r) => {
              const step = describe(r, portal, ux);
              const u = universityOf(r);
              return <TodayRow key={r.key} item={{ key: r.key, name: nameOf(r), text: u && !uni ? `${u.name} · ${step.text}` : step.text, when: step.when, late: step.late, row: r, rank: 0, urgency: 0 }} onOpen={() => open(r)} />;
            })}
          </ul>
        )}
      </Card>
    </div>
  );
}
