// Даалгавар: the staff's task board. Three columns (to do, doing, done), or the same tasks as a table. What robots and
// the app ask of the person sits folded on top of their "to do" column, so there is one place to look.
import { useState, type DragEvent } from 'react';
import { useSearchParams } from 'react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { CalendarClock, Check, Columns3, Filter, Hand, MessageSquare, Play, Plus, Table2, UserRound } from 'lucide-react';
import type { StaffTodo } from '@eduline/api';
import { api } from '../api';
import { useT } from '../i18n';
import { shortDate, useLocalState, type Me } from '../lib';
import { TEAMS, type Team } from '../../shared/teams';
import {
  createTask, daysLeft, filterCount, NO_FILTERS, passes, STATUSES, usePeople, useTaskChange, useTaskNews, useTasks,
  type Due, type Filters, type StaffTask, type Status, type View,
} from '../tasks';
import { useTaskT } from '../tasksText';
import { TaskModal } from '../components/TaskModal';
import { useOpenRecord } from '../components/RecordView';
import { Avatar, Badge, Callout, EmptyState, ErrorBox, PageHeader, Segmented, Skeleton, useMode, useToast } from '../components/ui';

const DUES: Due[] = ['all', 'late', 'today', 'week', 'none'];

export function DueBadge({ task }: { task: StaffTask }) {
  const { lang } = useT();
  const tt = useTaskT();
  if (!task.dueOn) return null;
  const left = daysLeft(task);
  const text = left === null || left > 1 ? shortDate(task.dueOn, lang) : left < 0 ? tt.late(-left) : left === 0 ? tt.today : tt.tomorrow;
  return <Badge tone={left === null || left > 1 ? 'neutral' : left < 0 ? 'danger' : 'warning'} title={task.dueOn}><CalendarClock size={12} /> {text}</Badge>;
}

export function TasksScreen({ me, team }: { me: Me; team?: Team }) {
  const { lang } = useT();
  const tt = useTaskT();
  const advanced = useMode().mode === 'advanced';
  const admin = me.persona.role === 'admin';
  const [params, setParams] = useSearchParams();
  const [layout, setLayout] = useLocalState<'board' | 'table'>('et_tasks_layout', 'board');
  const [view, setView] = useState<View>('mine');
  const [teamId, setTeamId] = useState(team?.id || '');
  const [filters, setFilters] = useState<Filters>(NO_FILTERS);
  const [showFilters, setShowFilters] = useState(false);
  const [oldDone, setOldDone] = useState(false);
  const [adding, setAdding] = useState(false);
  const teams = admin ? TEAMS : TEAMS.filter((x) => me.persona.teams.includes(x.id));
  const views: View[] = teams.length ? ['mine', 'given', 'team'] : ['mine', 'given'];
  const q = useTasks(view, { team: view === 'team' ? teamId || (admin ? '' : teams[0]?.id) : undefined, done: oldDone });
  const waiting = useTaskNews().data?.waiting || 0;
  const people = usePeople().data || [];
  const n = filterCount(filters);
  const list = (q.data?.items || []).filter((x) => passes(x, filters));
  const set = (f: Partial<Filters>) => setFilters({ ...filters, ...f });
  const pickView = (v: View) => { setView(v); if (v === 'mine') set({ who: '' }); };
  const open = params.get('t');
  const go = (id: string | null) => { if (id) params.set('t', id); else params.delete('t'); setParams(params, { replace: !id }); };
  const whoList = view === 'team' && teamId ? people.filter((p) => p.teams.includes(teamId)) : people;

  return (
    <div className="page tasks-page">
      <PageHeader title={tt.nav} help={tt.help} actions={<button className="btn btn-primary btn-lg" onClick={() => setAdding(true)}><Plus size={17} /> {tt.add}</button>} />
      <div className="tasks-bar">
        <Segmented value={view} onChange={pickView} options={views.map((v) => ({ value: v,
          label: <>{tt.views[v]}{v === 'team' && waiting > 0 && <span className="chip-n" title={tt.waiting(waiting)}>{waiting}</span>}</> }))} />
        {view === 'team' && (teams.length > 1 || admin) && (
          <select aria-label={tt.team} value={teamId} onChange={(e) => { setTeamId(e.target.value); set({ who: '' }); }}>
            {admin && <option value="">{tt.allTeams}</option>}
            {teams.map((x) => <option key={x.id} value={x.id}>{x.name[lang]}</option>)}
          </select>
        )}
        <span className="grow" />
        {!advanced && <button className={`btn ${showFilters || n ? 'btn-on' : ''}`} aria-expanded={showFilters} onClick={() => setShowFilters(!showFilters)}><Filter size={15} /> {tt.filter}{n > 0 && ` (${n})`}</button>}
        <Segmented value={layout} onChange={setLayout} options={[{ value: 'board', label: <><Columns3 size={15} /> {tt.board}</> }, { value: 'table', label: <><Table2 size={15} /> {tt.table}</> }]} />
      </div>
      {(advanced || showFilters) && (
        <div className="tasks-filters">
          <input type="search" value={filters.text} placeholder={tt.find} aria-label={tt.find} onChange={(e) => set({ text: e.target.value })} />
          {view !== 'mine' && (
            <select aria-label={tt.who} value={filters.who} onChange={(e) => set({ who: e.target.value })}>
              <option value="">{tt.anyone}</option><option value="nobody">{tt.nobody}</option>
              {whoList.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
            </select>
          )}
          <select aria-label={tt.when} value={filters.due} onChange={(e) => set({ due: e.target.value as Due })}>{DUES.map((d) => <option key={d} value={d}>{tt.due[d]}</option>)}</select>
          <label className="check-row"><input type="checkbox" checked={filters.urgent} onChange={(e) => set({ urgent: e.target.checked })} /> {tt.urgentOnly}</label>
          <label className="check-row"><input type="checkbox" checked={oldDone} onChange={(e) => setOldDone(e.target.checked)} /> {tt.oldDone}</label>
          {n > 0 && <button className="link-btn" onClick={() => setFilters(NO_FILTERS)}>{tt.clear}</button>}
        </div>
      )}
      {q.data?.truncated && <Callout tone="warning">{tt.cut}</Callout>}
      {q.isLoading ? <Skeleton lines={4} height={64} /> : q.error && !q.data ? <ErrorBox error={q.error} onRetry={() => q.refetch()} />
        : n > 0 && !list.length ? <EmptyState title={tt.noMatch} action={<button className="btn" onClick={() => setFilters(NO_FILTERS)}>{tt.clear}</button>} />
          : layout === 'board' ? <Board list={list} me={me} mine={view === 'mine'} filtered={n > 0} onOpen={go} />
            : <TaskTable list={list} mine={view === 'mine'} onOpen={go} />}
      {adding && <TaskModal onClose={() => setAdding(false)} />}
      {open && <TaskModal key={open} id={open} onClose={() => go(null)} />}
    </div>
  );
}

function Board({ list, me, mine, filtered, onOpen }: { list: StaffTask[]; me: Me; mine: boolean; filtered: boolean; onOpen: (id: string) => void }) {
  const tt = useTaskT();
  const change = useTaskChange();
  const [drag, setDrag] = useState<StaffTask | null>(null);
  const [over, setOver] = useState<Status | null>(null);
  // A card shows in its new column at once; the server's answer replaces it.
  const moving = change.isPending ? change.variables : undefined;
  const at = (x: StaffTask) => (moving?.id === x.id && moving.status ? moving.status : x.status);
  const drop = (s: Status) => (e: DragEvent) => {
    e.preventDefault(); setOver(null);
    if (drag && drag.status !== s) change.mutate({ id: drag.id, status: s });
    setDrag(null);
  };
  return (
    <div className="tasks-board">
      {STATUSES.map((s) => {
        const cards = list.filter((x) => at(x) === s);
        return (
          <section key={s} className={`tasks-col tasks-${s} ${over === s && drag ? 'tasks-over' : ''}`} aria-label={tt.status[s]}
            onDragOver={(e) => { if (drag) { e.preventDefault(); setOver(s); } }} onDragLeave={(e) => { if (!e.currentTarget.contains(e.relatedTarget as Node)) setOver(null); }} onDrop={drop(s)}>
            <h2>{tt.status[s]}<span className="count">{cards.length}</span></h2>
            {s === 'todo' && mine && !filtered && <><QuickAdd /><Reminders me={me} /></>}
            {cards.length === 0 && <p className="muted small tasks-none">{tt.empty[s]}</p>}
            {cards.map((x) => (
              <TaskCard key={x.id} task={x} status={s} mine={mine} onOpen={() => onOpen(x.id)} busy={change.isPending}
                move={(status) => change.mutate({ id: x.id, status })}
                drag={{ onDragStart: (e) => { e.dataTransfer.effectAllowed = 'move'; e.dataTransfer.setData('text/plain', x.title); setDrag(x); }, onDragEnd: () => { setDrag(null); setOver(null); } }} />
            ))}
          </section>
        );
      })}
    </div>
  );
}

function TaskCard({ task: x, status, mine, busy, onOpen, move, drag }: {
  task: StaffTask; status: Status; mine: boolean; busy: boolean; onOpen: () => void; move: (s: Status) => void;
  drag: { onDragStart: (e: DragEvent) => void; onDragEnd: () => void };
}) {
  const tt = useTaskT();
  return (
    <article className={`task-card ${x.unread ? 'task-new' : ''}`} draggable={x.canEdit} {...(x.canEdit ? drag : {})}>
      <button type="button" className="task-open" onClick={onOpen}>
        {x.unread && <i className="task-dot" title={tt.unread} aria-label={tt.unread} />}{x.title}
      </button>
      {x.student && <span className="task-about"><UserRound size={13} /> {x.student}</span>}
      <div className="task-meta">
        {x.urgent && x.status !== 'done' && <Badge tone="danger">{tt.urgent}</Badge>}
        <DueBadge task={x} />
        {x.comments > 0 && <span className="muted small"><MessageSquare size={13} /> {x.comments}</span>}
      </div>
      <div className="task-foot">
        {mine ? (x.creatorName && x.createdBy !== x.assigneeId ? <span className="muted small">{tt.giver}: {x.creatorName}</span> : <span />)
          : x.assigneeName ? <span className="task-who"><Avatar name={x.assigneeName} size={22} /> {x.assigneeName}</span> : <span className="muted small">{tt.nobody}</span>}
        <TaskStep task={x} status={status} busy={busy} move={move} />
      </div>
    </article>
  );
}

/** The one next step of a task, as a button. */
function TaskStep({ task, status, busy, move }: { task: StaffTask; status: Status; busy: boolean; move: (s: Status) => void }) {
  const tt = useTaskT();
  const change = useTaskChange();
  const self = usePeople().data?.find((p) => p.me)?.id;
  if (!task.assigneeId && status !== 'done') {
    return self && (task.canTake || task.canEdit) ? <button type="button" className="btn btn-sm" disabled={busy || change.isPending} onClick={() => change.mutate({ id: task.id, assigneeId: self, status: 'doing' })}><Hand size={14} /> {tt.take}</button> : null;
  }
  if (!task.canEdit || status === 'done') return null;
  return status === 'todo' ? <button type="button" className="btn btn-sm" disabled={busy} onClick={() => move('doing')}><Play size={13} /> {tt.start}</button>
    : <button type="button" className="btn btn-sm btn-soft" disabled={busy} onClick={() => move('done')}><Check size={14} /> {tt.finish}</button>;
}

function QuickAdd() {
  const tt = useTaskT();
  const qc = useQueryClient();
  const toast = useToast();
  const self = usePeople().data?.find((p) => p.me)?.id;
  const [title, setTitle] = useState('');
  const add = useMutation({ mutationFn: () => createTask({ title: title.trim(), assigneeId: self }), onSuccess: () => { setTitle(''); void qc.invalidateQueries({ queryKey: ['tasks'] }); }, onError: () => toast(tt.failed, 'error') });
  if (!self) return null;
  return (
    <form className="task-quick" onSubmit={(e) => { e.preventDefault(); if (title.trim() && !add.isPending) add.mutate(); }}>
      <Plus size={16} aria-hidden /><input value={title} maxLength={200} aria-label={tt.quick} title={tt.quickHint} placeholder={tt.quick} onChange={(e) => setTitle(e.target.value)} />
    </form>
  );
}

const FEW = 3;

/** What robots and the app ask of the person (the same list as on the home page), a few until opened. */
function Reminders({ me }: { me: Me }) {
  const { lang } = useT();
  const tt = useTaskT();
  const open = useOpenRecord();
  const qc = useQueryClient();
  const [all, setAll] = useState(false);
  const q = useQuery({ queryKey: ['todos', me.persona.bitrixUserId], enabled: !!me.persona.bitrixUserId, queryFn: () => api.get<StaffTodo[]>('/api/todos'), refetchInterval: 300_000 });
  const tick = useMutation({ mutationFn: (id: string) => api.post(`/api/todos/${encodeURIComponent(id)}/done`), onSettled: () => qc.invalidateQueries({ queryKey: ['todos'] }) });
  const list = q.data || [];
  if (!list.length) return null;
  return (
    <section className="task-reminders" aria-label={tt.reminders}>
      <h3 title={tt.remindersHint}>{tt.reminders}<span className="count">{list.length}</span></h3>
      <ul>
        {(all ? list : list.slice(0, FEW)).map((x) => (
          <li key={x.id}>
            <button type="button" className="task-remind" onClick={() => open({ entityTypeId: x.entityTypeId, id: x.itemId })}><b>{x.title || `#${x.itemId}`}</b><small>{x.text.split('\n')[0]}{x.dueAt && ` · ${shortDate(x.dueAt, lang)}`}</small></button>
            <button type="button" className="icon-btn" title={tt.tick} aria-label={tt.tick} disabled={tick.isPending} onClick={() => tick.mutate(x.id)}><Check size={16} /></button>
          </li>
        ))}
      </ul>
      {list.length > FEW && <button type="button" className="link-btn small" aria-expanded={all} onClick={() => setAll(!all)}>{all ? tt.fold : tt.showAll(list.length)}</button>}
    </section>
  );
}

function TaskTable({ list, mine, onOpen }: { list: StaffTask[]; mine: boolean; onOpen: (id: string) => void }) {
  const { lang } = useT();
  const tt = useTaskT();
  const change = useTaskChange();
  if (!list.length) return <EmptyState title={tt.none}>{tt.noneHint}</EmptyState>;
  return (
    <section className="card card-flush table-wrap">
      <table className="table tasks-table">
        <thead><tr><th>{tt.cols.title}</th><th>{tt.cols.student}</th><th>{mine ? tt.giver : tt.cols.who}</th><th>{tt.cols.due}</th><th>{tt.cols.status}</th></tr></thead>
        <tbody>
          {list.map((x) => (
            <tr key={x.id} className={x.status === 'done' ? 'task-row-done' : ''}>
              <td><button type="button" className="task-open" onClick={() => onOpen(x.id)}>{x.unread && <i className="task-dot" title={tt.unread} aria-label={tt.unread} />}{x.title}</button> {x.urgent && x.status !== 'done' && <Badge tone="danger">{tt.urgent}</Badge>}</td>
              <td>{x.student}</td>
              <td>{mine ? x.creatorName : x.assigneeName || <span className="muted">{TEAMS.find((t) => t.id === x.team)?.name[lang]}</span>}</td>
              <td><DueBadge task={x} /></td>
              <td>{x.canEdit
                ? <select aria-label={`${x.title}: ${tt.status[x.status]}`} value={x.status} disabled={change.isPending} onChange={(e) => change.mutate({ id: x.id, status: e.target.value as Status })}>{STATUSES.map((s) => <option key={s} value={s}>{tt.status[s]}</option>)}</select>
                : tt.status[x.status]}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}
