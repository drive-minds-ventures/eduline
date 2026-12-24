// One window for a task: new (what, who, when; the rest folded) or an existing one, with its comments and history.
import { useEffect, useRef, useState } from 'react';
import { Link } from 'react-router';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { ChevronDown, ChevronRight, ExternalLink, ListChecks, Trash2, X } from 'lucide-react';
import { api, ApiError } from '../api';
import { useT } from '../i18n';
import { shortDate, useMe, type Row } from '../lib';
import { TEAMS } from '../../shared/teams';
import { commentTask, createTask, dayIso, deleteTask, saveTask, seenTask, STATUSES, usePeople, useStudentTasks, useTask, type StaffTask, type StaffTaskEvent, type StaffTaskInput, type Status } from '../tasks';
import { useTaskT } from '../tasksText';
import { Callout, ErrorBox, Modal, Segmented, Skeleton, useToast } from './ui';
import { recordPath } from './RecordView';

export interface LinkedStudent { entityTypeId: number; id: number; name: string }

/** Who a task is for, in one list: me, my own team, then the other teams. The value is "person|team"; no person is
 *  anyone in the team. */
function WhoSelect({ value, onChange, disabled, id }: { value: string; onChange: (v: string) => void; disabled?: boolean; id: string }) {
  const { lang } = useT();
  const tt = useTaskT();
  const mine = useMe().data?.persona.teams || [];
  const people = usePeople().data || [];
  const self = people.find((p) => p.me);
  const teams = [...TEAMS].sort((a, b) => Number(mine.includes(b.id)) - Number(mine.includes(a.id)));
  const loose = people.filter((p) => !p.me && !p.teams.length);
  const known = value === '|' || (self && value.startsWith(`${self.id}|`)) || people.some((p) => value.startsWith(`${p.id}|`)) || value.startsWith('|');
  return (
    <select id={id} value={self && value.startsWith(`${self.id}|`) ? `${self.id}|` : value} disabled={disabled} onChange={(e) => onChange(e.target.value)}>
      {!known && <option value={value}>…</option>}
      {self && <option value={`${self.id}|`}>{tt.me}</option>}
      {teams.map((x) => (
        <optgroup key={x.id} label={x.name[lang]}>
          <option value={`|${x.id}`}>{tt.wholeTeam(x.name[lang])}</option>
          {people.filter((p) => !p.me && p.teams.includes(x.id)).map((p) => <option key={p.id} value={`${p.id}|${x.id}`}>{p.name}</option>)}
        </optgroup>
      ))}
      {loose.length > 0 && <optgroup label={tt.noTeam}>{loose.map((p) => <option key={p.id} value={`${p.id}|`}>{p.name}</option>)}</optgroup>}
    </select>
  );
}

function StudentPick({ value, onChange, disabled }: { value: LinkedStudent | null; onChange: (v: LinkedStudent | null) => void; disabled?: boolean }) {
  const { t } = useT();
  const tt = useTaskT();
  const [q, setQ] = useState('');
  const [late, setLate] = useState('');
  useEffect(() => { const h = setTimeout(() => setLate(q.trim()), 250); return () => clearTimeout(h); }, [q]);
  const found = useQuery({ queryKey: ['search', late], enabled: !value && late.length >= 2, queryFn: () => api.get<{ rows: Row[] }>(`/api/search?q=${encodeURIComponent(late)}`) });
  if (value) {
    return (
      <div className="task-student">
        <Link className="link-btn" title={tt.openStudent} to={recordPath(value)}>{value.name || `#${value.id}`} <ExternalLink size={14} /></Link>
        {!disabled && <button type="button" className="icon-btn icon-btn-xs" title={tt.removeStudent} aria-label={tt.removeStudent} onClick={() => onChange(null)}><X size={15} /></button>}
      </div>
    );
  }
  if (disabled) return <span className="muted">-</span>;
  return (
    <div className="stack-sm">
      <input id="task-student" type="search" value={q} placeholder={tt.studentHint} onChange={(e) => setQ(e.target.value)} />
      {late.length >= 2 && (found.isFetching ? <p className="muted small">{t.searching}</p> : !found.data?.rows.length ? <p className="muted small">{tt.studentNone}</p> : (
        <ul className="task-found">
          {found.data.rows.slice(0, 6).map((r) => (
            <li key={r.key}><button type="button" onClick={() => { onChange({ entityTypeId: r.entityTypeId, id: r.id, name: r.contact?.name || r.title }); setQ(''); }}>
              <b>{r.contact?.name || r.title}</b><small>{r.contact?.phone || r.title}</small></button></li>
          ))}
        </ul>
      ))}
    </div>
  );
}

function History({ id, events, text, setText }: { id: string; events: StaffTaskEvent[]; text: string; setText: (v: string) => void }) {
  const { lang } = useT();
  const tt = useTaskT();
  const qc = useQueryClient();
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const send = async () => {
    setBusy(true);
    try { await commentTask(id, text.trim()); setText(''); await qc.invalidateQueries({ queryKey: ['tasks'] }); }
    catch { toast(tt.failed, 'error'); } finally { setBusy(false); }
  };
  return (
    <section className="task-history">
      <h3>{tt.history}</h3>
      <ul>
        {events.map((e) => (
          <li key={e.id} className={e.kind === 'comment' ? 'task-comment' : 'muted small'}>
            <span><b>{e.by}</b> {e.kind !== 'comment' && tt.event(e.kind, e.body)} <time className="muted small">{shortDate(e.at, lang)}</time></span>
            {e.kind === 'comment' && <p>{e.body}</p>}
          </li>
        ))}
      </ul>
      <div className="task-say">
        <textarea rows={2} value={text} maxLength={4000} aria-label={tt.comment} placeholder={tt.comment} onChange={(e) => setText(e.target.value)} />
        <button type="button" className="btn" disabled={busy || !text.trim()} onClick={() => void send()}>{tt.send}</button>
      </div>
    </section>
  );
}

/** id: an existing task. Without it, a new one: for `team` or the person themselves, about `student` when it is given. */
export function TaskModal({ id, student, onClose }: { id?: string; student?: LinkedStudent; onClose: () => void }) {
  const q = useTask(id || null);
  const tt = useTaskT();
  const qc = useQueryClient();
  const unread = q.data?.task.unread;
  const last = q.data?.events.at(-1)?.id;
  // Opening it is reading it; a line that comes while it is open is read too.
  useEffect(() => { if (id && unread) void seenTask(id).then(() => qc.invalidateQueries({ queryKey: ['tasks'] })).catch(() => undefined); }, [id, last]); // eslint-disable-line react-hooks/exhaustive-deps
  if (id && !q.data) {
    const gone = q.error instanceof ApiError && q.error.status === 404;
    return <Modal title={tt.nav} onClose={onClose}>{gone ? <Callout tone="neutral">{tt.gone}</Callout> : q.error ? <ErrorBox error={q.error} onRetry={() => q.refetch()} /> : <Skeleton lines={4} />}</Modal>;
  }
  return <TaskForm key={id || 'new'} task={q.data?.task} events={q.data?.events || []} student={student} onClose={onClose} />;
}

function TaskForm({ task, events, student: about, onClose }: { task?: StaffTask; events: StaffTaskEvent[]; student?: LinkedStudent; onClose: () => void }) {
  const { t } = useT();
  const tt = useTaskT();
  const qc = useQueryClient();
  const toast = useToast();
  const people = usePeople();
  const self = people.data?.find((p) => p.me)?.id;
  const [title, setTitle] = useState(task?.title || '');
  const [who, setWho] = useState(task ? `${task.assigneeId || ''}|${task.team}` : '');
  const [due, setDue] = useState(task?.dueOn || '');
  const [note, setNote] = useState(task?.note || '');
  const [urgent, setUrgent] = useState(!!task?.urgent);
  const [status, setStatus] = useState<Status>(task?.status || 'todo');
  const [student, setStudent] = useState<LinkedStudent | null>(task?.itemId ? { entityTypeId: task.entityTypeId!, id: task.itemId, name: task.student } : about || null);
  const [more, setMore] = useState(!!task && !!(task.note || task.itemId || task.urgent));
  const [comment, setComment] = useState('');
  const [busy, setBusy] = useState(false);
  const [sure, setSure] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const titleRef = useRef<HTMLTextAreaElement>(null);
  const locked = !!task && !task.canEdit;
  const forWhom = who || (self ? `${self}|` : '');

  const run = async (work: () => Promise<unknown>, said: string) => {
    setBusy(true); setError(null);
    try { await work(); void qc.invalidateQueries({ queryKey: ['tasks'] }); toast(said); onClose(); }
    catch (e) { setError(e); setBusy(false); }
  };
  const save = () => {
    if (!title.trim()) { titleRef.current?.focus(); return; }
    const [assigneeId, team] = forWhom.split('|');
    const all: StaffTaskInput = { title: title.trim(), note, urgent, dueOn: due, assigneeId, team, status,
      ...(student ? { entityTypeId: student.entityTypeId, itemId: student.id } : { itemId: 0 }) };
    if (!task) { void run(() => createTask(all), tt.created); return; }
    // Only what was changed here is sent, so a colleague's change made meanwhile stays.
    const was: StaffTaskInput = { title: task.title, note: task.note, urgent: task.urgent, dueOn: task.dueOn || '', status: task.status };
    const out: StaffTaskInput = {};
    for (const k of Object.keys(was) as (keyof StaffTaskInput)[]) if (all[k] !== was[k]) Object.assign(out, { [k]: all[k] });
    if (who !== `${task.assigneeId || ''}|${task.team}`) Object.assign(out, { assigneeId, team });
    if ((student?.id || 0) !== (task.itemId || 0) || (student && student.entityTypeId !== task.entityTypeId)) Object.assign(out, { entityTypeId: all.entityTypeId, itemId: all.itemId });
    const said = comment.trim(); // written but not sent: Save sends it too
    if (!Object.keys(out).length && !said) { onClose(); return; }
    void run(async () => {
      if (said) { await commentTask(task.id, said); setComment(''); }
      if (Object.keys(out).length) await saveTask(task.id, out);
    }, tt.saved);
  };

  return (
    <Modal title={task ? tt.nav : tt.add} onClose={onClose} footer={(
      <>
        {task?.canDelete && <button type="button" className={`btn ${sure ? 'btn-danger' : 'btn-ghost'} task-delete`} disabled={busy} onBlur={() => setSure(false)}
          onClick={() => (sure ? void run(() => deleteTask(task.id), t.done) : setSure(true))}><Trash2 size={15} /> {sure ? tt.removeSure : tt.remove}</button>}
        <button type="button" className="btn" onClick={onClose}>{locked ? t.close : t.cancel}</button>
        {!locked && <button type="button" className="btn btn-primary" disabled={busy || !forWhom} onClick={save}>{task ? tt.save : tt.create}</button>}
      </>
    )}>
      <div className="stack">
        {locked && <Callout tone="neutral">{tt.readOnly}</Callout>}
        {task && !locked && <div><Segmented value={status} onChange={setStatus} options={STATUSES.map((s) => ({ value: s, label: tt.status[s] }))} /></div>}
        <div className="form-row">
          <label className="form-label" htmlFor="task-title">{tt.title}</label>
          <textarea id="task-title" ref={titleRef} rows={title.length > 60 ? 2 : 1} value={title} maxLength={200} disabled={locked} placeholder={tt.titleHint} autoFocus={!task}
            onChange={(e) => setTitle(e.target.value.replace(/\n/g, ' '))} onKeyDown={(e) => { if (e.key === 'Enter' && !e.nativeEvent.isComposing) { e.preventDefault(); if (!busy && forWhom) save(); } }} />
        </div>
        <div className="form-row">
          <label className="form-label" htmlFor="task-who">{tt.who}</label>
          {people.isLoading ? <Skeleton lines={1} height={36} /> : <WhoSelect id="task-who" value={forWhom} onChange={setWho} disabled={locked} />}
        </div>
        <div className="form-row">
          <label className="form-label" htmlFor="task-due">{tt.when}</label>
          <div className="task-when">
            <input id="task-due" type="date" value={due} disabled={locked} onChange={(e) => setDue(e.target.value)} />
            {!locked && ([[tt.today, dayIso()], [tt.tomorrow, dayIso(1)], [tt.noDay, '']] as const).map(([label, day]) => (
              <button key={label} type="button" className={`chip ${due === day ? 'chip-on' : ''}`} aria-pressed={due === day} onClick={() => setDue(day)}>{label}</button>
            ))}
          </div>
        </div>
        {!more ? <button type="button" className="link-btn" aria-expanded={false} onClick={() => setMore(true)}><ChevronRight size={15} /> {tt.more}{student && ` · ${student.name}`}</button> : (
          <>
            {!task && <button type="button" className="link-btn" aria-expanded onClick={() => setMore(false)}><ChevronDown size={15} /> {tt.more}</button>}
            <div className="form-row">
              <label className="form-label" htmlFor="task-note">{tt.note}</label>
              <textarea id="task-note" rows={3} value={note} maxLength={4000} disabled={locked} onChange={(e) => setNote(e.target.value)} />
            </div>
            <div className="form-row">
              <label className="form-label" htmlFor="task-student">{tt.student}</label>
              <StudentPick value={student} onChange={setStudent} disabled={locked} />
            </div>
            <label className="check-row"><input type="checkbox" checked={urgent} disabled={locked} onChange={(e) => setUrgent(e.target.checked)} /> {tt.urgentLabel}</label>
          </>
        )}
        {error ? <ErrorBox error={error} /> : null}
        {task && <History id={task.id} events={events} text={comment} setText={setComment} />}
      </div>
    </Modal>
  );
}

/** The student card's button: gives a task about this student, and says how many are open. */
export function StudentTaskButton({ student }: { student: LinkedStudent }) {
  const tt = useTaskT();
  const list = useStudentTasks(student.entityTypeId, student.id).data || [];
  const [open, setOpen] = useState(false);
  const [task, setTask] = useState<string | null>(null);
  const live = list.filter((x) => x.status !== 'done');
  const label = live.length ? `${tt.addFor} · ${tt.cardOpen(live.length)}` : tt.addFor;
  return (
    <>
      <button type="button" className="icon-btn task-card-btn" title={label} aria-label={label} onClick={() => setOpen(true)}>
        <ListChecks size={18} />{live.length > 0 && <span className="task-card-n" aria-hidden>{live.length}</span>}
      </button>
      {open && (live.length ? (
        <Modal title={tt.cardOpen(live.length)} size="sm" onClose={() => setOpen(false)}
          footer={<button type="button" className="btn btn-primary" onClick={() => { setOpen(false); setTask('new'); }}>{tt.cardButton}</button>}>
          <ul className="task-found">
            {live.map((x) => <li key={x.id}><button type="button" onClick={() => { setOpen(false); setTask(x.id); }}><b>{x.title}</b><small>{x.assigneeName || tt.team} · {tt.status[x.status]}</small></button></li>)}
          </ul>
        </Modal>
      ) : <TaskModal student={student} onClose={() => setOpen(false)} />)}
      {task && <TaskModal id={task === 'new' ? undefined : task} student={student} onClose={() => setTask(null)} />}
    </>
  );
}
