// A date the whole team sees on its calendar: added from the calendar (for a school) or from the student's card.
import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { CalendarPlus, Pencil } from 'lucide-react';
import type { TeamDate, TeamDateInput } from '@eduline/api';
import { TEAMS } from '../../shared/teams';
import { api } from '../api';
import { useT } from '../i18n';
import { shortDate, useMe } from '../lib';
import type { Rec } from './RecordView';
import { TEAM_DATES, TEAM_DATE_KINDS, dateTitle, toMinutes, toTime, useStudentDates } from '../teamDates';
import { useTeamDatesText } from '../teamDatesText';
import { Card, ErrorBox, Modal, useToast } from './ui';

export function TeamDateDialog({ date, student, teams = [], team, day, onClose }: {
  date?: TeamDate; student?: { entityTypeId: number; itemId: number; name: string }; teams?: string[]; team?: string; day?: string; onClose: () => void;
}) {
  const w = useTeamDatesText();
  const { lang } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const [f, setF] = useState({ kind: date?.kind ?? 'interview' as TeamDate['kind'], day: date?.day ?? day ?? '', time: toTime(date?.atMin), school: date?.school ?? '', title: date?.title ?? '', note: date?.note ?? '', team: date?.team ?? team ?? teams[0] ?? '' });
  const set = (x: Partial<typeof f>) => setF({ ...f, ...x });
  const [tried, setTried] = useState(false);
  const [asking, setAsking] = useState(false);
  const about = !!(student || date?.itemId);
  const gap = !f.day ? w.needDay : !about && !f.school.trim() && !f.title.trim() ? w.about : '';
  const locked = !!date && !date.canEdit;
  const done = (said: string) => { qc.invalidateQueries({ queryKey: ['team-dates'] }); toast(said); onClose(); };
  const save = useMutation({
    mutationFn: () => {
      const body: TeamDateInput = { kind: f.kind, day: f.day, atMin: toMinutes(f.time), school: f.school, title: f.title, note: f.note };
      return date ? api.patch(`${TEAM_DATES}/${date.id}`, body) : api.post(TEAM_DATES, { ...body, ...(f.team ? { team: f.team } : {}), ...(student ? { entityTypeId: student.entityTypeId, itemId: student.itemId } : {}) });
    },
    onSuccess: () => done(w.saved),
  });
  const remove = useMutation({ mutationFn: () => api.del(`${TEAM_DATES}/${date!.id}`), onSuccess: () => done(w.removed) });
  const busy = save.isPending || remove.isPending;
  if (asking) return (
    <Modal key="ask" size="sm" title={w.removeAsk} onClose={() => setAsking(false)} footer={<><button className="btn" disabled={busy} onClick={() => setAsking(false)}>{w.cancel}</button><button className="btn btn-danger" disabled={busy} onClick={() => remove.mutate()}>{w.removeYes}</button></>}>
      <p>{dateTitle(date!, w)}</p>{!!remove.error && <ErrorBox error={remove.error} />}
    </Modal>
  );
  if (locked) return (
    <Modal size="sm" title={dateTitle(date!, w)} onClose={onClose}>
      <div className="stack"><p>{shortDate(date!.day, lang)}{date!.atMin !== null && ` · ${toTime(date!.atMin)}`}</p>{date!.note && <p>{date!.note}</p>}<p className="muted small">{date!.addedBy && w.by(date!.addedBy)}. {w.readOnly}</p></div>
    </Modal>
  );
  const choices = teams.filter((id) => TEAMS.some((t) => t.id === id));
  return (
    <Modal key="form" size="sm" title={date ? w.edit : w.add} onClose={onClose} footer={<>
      {date && <button className="btn btn-danger" style={{ marginRight: 'auto' }} disabled={busy} onClick={() => setAsking(true)}>{w.remove}</button>}
      <button className="btn" onClick={onClose}>{w.cancel}</button>
      <button className="btn btn-primary" disabled={busy} onClick={() => { setTried(true); if (!gap) save.mutate(); }}>{w.save}</button>
    </>}>
      <div className="stack">
        {(student || date?.student) && <b>{w.who(student?.name || date!.student)}</b>}
        <div className="form-row"><span className="form-label">{w.what}</span>
          <div className="cc-chips">{TEAM_DATE_KINDS.map((k) => <button key={k} type="button" className={`cc-chip ${f.kind === k ? 'on' : ''}`} aria-pressed={f.kind === k} onClick={() => set({ kind: k })}>{w.kinds[k]}</button>)}</div>
        </div>
        <div className="rule-times">
          <label className="form-row"><span className="form-label">{w.day}</span><input type="date" value={f.day} onChange={(e) => set({ day: e.target.value })} /></label>
          <label className="form-row"><span className="form-label">{w.time}</span><input type="time" value={f.time} onChange={(e) => set({ time: e.target.value })} /></label>
        </div>
        <label className="form-row"><span className="form-label">{w.school}</span><input value={f.school} maxLength={200} onChange={(e) => set({ school: e.target.value })} /></label>
        {(f.kind === 'other' || f.title) && <label className="form-row"><span className="form-label">{w.name}</span><input value={f.title} maxLength={200} onChange={(e) => set({ title: e.target.value })} /></label>}
        <label className="form-row"><span className="form-label">{w.note}</span><textarea rows={2} value={f.note} maxLength={2000} onChange={(e) => set({ note: e.target.value })} /></label>
        {!date && choices.length > 1 && <label className="form-row"><span className="form-label">{w.team}</span><select value={f.team} onChange={(e) => set({ team: e.target.value })}>{choices.map((id) => <option key={id} value={id}>{TEAMS.find((t) => t.id === id)!.name[lang]}</option>)}</select></label>}
        {tried && gap && <p className="form-error small" role="alert">{gap}</p>}
        <p className="muted small">{w.teamSees}</p>
        {!!save.error && <ErrorBox error={save.error} />}
      </div>
    </Modal>
  );
}

/** On the student's card: the dates added for this record, and a button for the next one. */
export function StudentDates({ r }: { r: Rec }) {
  const w = useTeamDatesText();
  const { lang } = useT();
  const q = useStudentDates(r.entityTypeId, r.id);
  const viewer = useMe().data?.actual.appRole === 'viewer';
  const [open, setOpen] = useState<TeamDate | 'new' | null>(null);
  if (!q.data || (!q.data.items.length && (viewer || !q.data.teams.length))) return null;
  const { items, teams } = q.data;
  return (
    <Card title={w.title} actions={!viewer && teams.length > 0 && <button className="btn btn-sm" onClick={() => setOpen('new')}><CalendarPlus size={15} aria-hidden /> {w.add}</button>}>
      {!items.length ? <p className="muted small">{w.none}</p> : <ul className="td-list">{items.map((x) => (
        <li key={x.id}><b>{shortDate(x.day, lang)}{x.atMin !== null && ` ${toTime(x.atMin)}`}</b><span>{w.kinds[x.kind]}{[x.school, x.title, x.note].filter(Boolean).map((s) => ` · ${s}`)}</span>
          {x.canEdit && !viewer && <button className="icon-btn icon-btn-sm" aria-label={`${w.edit}: ${w.kinds[x.kind]}`} onClick={() => setOpen(x)}><Pencil size={14} /></button>}</li>
      ))}</ul>}
      {open && <TeamDateDialog date={open === 'new' ? undefined : open} student={open === 'new' ? { entityTypeId: r.entityTypeId, itemId: r.id, name: r.contact?.name || r.title } : undefined} teams={teams} onClose={() => setOpen(null)} />}
    </Card>
  );
}
