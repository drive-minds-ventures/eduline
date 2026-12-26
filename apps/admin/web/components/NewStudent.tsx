// "New student" on the Students page: a short form (programme, name, phone). The API saves the student in our database
// first and Bitrix24 gets them after (backend crm/students_new.go), so it works while Bitrix24 is down. When the phone
// or e-mail is already someone's, a second step shows who, instead of making the same person twice.
import { useState, type FormEvent } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { UserPlus } from 'lucide-react';
import type { NewStudentInput, NewStudentMatch, NewStudentOptions, NewStudentResult } from '@eduline/api';
import { api, ApiError } from '../api';
import type { Me } from '../lib';
import { useNewStudentText } from '../newStudentText';
import type { Team } from '../../shared/teams';
import { Badge, Callout, ErrorBox, Modal, Skeleton, useToast } from './ui';
import { useOpenRecord } from './RecordView';

type Problem = { field: 'name' | 'phone' | 'email' | 'consultant'; text: string };

export function useNewStudentOptions(me: Me | undefined, enabled = true) {
  const p = me?.persona;
  return useQuery({
    queryKey: ['new-student', p?.bitrixUserId, p?.viewAs?.label, p?.role, p?.teams.join()], staleTime: 5 * 60_000, enabled: enabled && !!p,
    queryFn: () => api.get<NewStudentOptions>('/api/students/new'),
  });
}

export function NewStudentButton({ me, team }: { me: Me; team: Team }) {
  const x = useNewStudentText();
  const [open, setOpen] = useState(false);
  const q = useNewStudentOptions(me);
  // Teams that work on other people's students (accounting, documents…) have no programme to add to
  if (q.data && !q.data.programmes.length) return null;
  if (!q.data && team.kind !== 'consultant') return null;
  return (
    <>
      <button className="btn btn-primary" onClick={() => setOpen(true)}><UserPlus size={16} aria-hidden /> {x.button}</button>
      {open && (q.data ? <NewStudentForm options={q.data} me={me} team={team} onClose={() => setOpen(false)} /> : (
        <Modal title={x.title} onClose={() => setOpen(false)} size="sm">
          {q.error ? <ErrorBox error={q.error} onRetry={() => q.refetch()} /> : <Skeleton lines={4} />}
        </Modal>
      ))}
    </>
  );
}

export function NewStudentForm({ options, me, team, onClose }: { options: NewStudentOptions; me: Me; team: Team; onClose: () => void }) {
  const x = useNewStudentText();
  const toast = useToast();
  const qc = useQueryClient();
  const openRecord = useOpenRecord();
  const { programmes } = options;
  const own = programmes.find((p) => team.scopes.some((s) => s.entityTypeId === 2 && s.categoryId === p.categoryId));
  const [categoryId, setCategoryId] = useState((own || programmes[0]).categoryId);
  const [lastName, setLastName] = useState('');
  const [firstName, setFirstName] = useState('');
  const [phoneCountry, setCountry] = useState<NewStudentInput['phoneCountry']>(categoryId === 9 ? '82' : '976');
  const [phone, setPhone] = useState('');
  const [email, setEmail] = useState('');
  const [assigned, setAssigned] = useState<number | undefined>(me.persona.bitrixUserId ?? undefined);
  const [problem, setProblem] = useState<Problem | null>(null);
  const [matches, setMatches] = useState<NewStudentMatch[] | null>(null);

  const consultants = programmes.find((p) => p.categoryId === categoryId)?.consultants || [];
  const consultant = consultants.some((c) => c.id === assigned) ? assigned : undefined;
  const programmeName = x.programmes[categoryId];

  const add = useMutation({
    mutationFn: (more: Pick<NewStudentInput, 'contactId' | 'separate'>) => api.post<NewStudentResult>('/api/students', {
      categoryId: categoryId as NewStudentInput['categoryId'], firstName, lastName, phoneCountry, phone, email, assignedById: consultant!, ...more,
    } satisfies NewStudentInput),
    onSuccess: (r) => {
      if (!r.created) { setMatches(r.matches || []); return; }
      toast(x.added(`${lastName} ${firstName}`.trim()));
      qc.invalidateQueries({ queryKey: ['records'] });
      qc.invalidateQueries({ queryKey: ['mywork'] });
      onClose();
      openRecord({ entityTypeId: r.entityTypeId!, id: r.id! });
    },
    onError: (e) => {
      const code = e instanceof ApiError ? e.code : '';
      const at: Record<string, Problem> = {
        bad_name: { field: 'name', text: x.needName }, bad_phone: { field: 'phone', text: x.needPhone },
        bad_email: { field: 'email', text: x.needEmail }, bad_consultant: { field: 'consultant', text: x.errors.bad_consultant },
      };
      if (at[code]) { setMatches(null); setProblem(at[code]); return; }
      if (code === 'match_changed') setMatches(null);
      toast(x.errors[code] || x.failed, 'error');
    },
  });

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (add.isPending) return;
    if (!firstName.trim()) { setProblem({ field: 'name', text: x.needName }); return; }
    if (phone.replace(/\D/g, '').length < 6) { setProblem({ field: 'phone', text: x.needPhone }); return; }
    if (!consultant) { setProblem({ field: 'consultant', text: x.needConsultant }); return; }
    setProblem(null);
    add.mutate({});
  };
  const error = (field: Problem['field']) => problem?.field === field && <span id={`ns-${field}`} className="form-error small" role="alert">{problem.text}</span>;
  const invalid = (field: Problem['field']) => (problem?.field === field ? { 'aria-invalid': true, 'aria-describedby': `ns-${field}` } : {});
  const typed = (set: (v: string) => void) => (e: { target: { value: string } }) => { set(e.target.value); setProblem(null); };

  if (!consultants.length) return <Modal title={x.title} onClose={onClose} size="sm"><Callout tone="warning">{x.noUser}</Callout></Modal>;

  if (matches) {
    return (
      <Modal title={x.found} onClose={onClose} size="sm" footer={<>
        <button className="btn" onClick={() => setMatches(null)}>{x.back}</button>
        <button className="btn" disabled={add.isPending} onClick={() => add.mutate({ separate: true })}>{x.separate}</button>
      </>}>
        <div className="stack">
          <p className="muted">{x.foundText}</p>
          {matches.map((m) => {
            const here = m.programmes.find((p) => p.categoryId === categoryId && p.open);
            const canOpen = here?.dealId ?? m.programmes.find((p) => p.dealId)?.dealId;
            return (
              <div key={m.contactId} className="ns-match">
                <div className="row-actions"><b>{m.name || x.hidden}</b><Badge tone={m.sameName ? 'success' : 'warning'}>{m.sameName ? x.sameName : x.otherName}</Badge></div>
                <ul className="small muted">
                  {m.programmes.map((p, i) => (
                    <li key={i}>{x.programmes[p.categoryId]} · {p.open ? x.active : x.ended}{p.consultant && ` · ${x.with(p.consultant)}`}</li>
                  ))}
                  {!m.programmes.length && <li>{x.noProgramme}</li>}
                </ul>
                {here && <p className="small">{x.already}</p>}
                <div className="row-actions">
                  {!here && <button className="btn btn-primary btn-sm" disabled={add.isPending} onClick={() => add.mutate({ contactId: m.contactId })}>{x.addTo(programmeName)}</button>}
                  {canOpen && <button className={`btn btn-sm ${here ? 'btn-primary' : ''}`} onClick={() => { onClose(); openRecord({ entityTypeId: 2, id: canOpen }); }}>{x.open}</button>}
                </div>
              </div>
            );
          })}
        </div>
      </Modal>
    );
  }

  return (
    <Modal title={x.title} onClose={onClose} size="sm" footer={<>
      <button className="btn" onClick={onClose}>{x.cancel}</button>
      <button className="btn btn-primary" type="submit" form="new-student" disabled={add.isPending}>{add.isPending ? x.adding : x.add}</button>
    </>}>
      <form id="new-student" className="stack" onSubmit={submit} noValidate>
        {programmes.length > 1 && (
          <label className="form-row">
            <span className="form-label">{x.programme}</span>
            <select value={categoryId} onChange={(e) => {
              const c = Number(e.target.value);
              setCategoryId(c);
              if (!phone) setCountry(c === 9 ? '82' : '976');
            }}>
              {programmes.map((p) => <option key={p.categoryId} value={p.categoryId}>{x.programmes[p.categoryId]}</option>)}
            </select>
          </label>
        )}
        <div className="ns-two">
          <label className="form-row">
            <span className="form-label">{x.lastName}</span>
            <input value={lastName} maxLength={80} autoComplete="off" autoFocus onChange={typed(setLastName)} />
          </label>
          <label className="form-row">
            <span className="form-label">{x.firstName}</span>
            <input value={firstName} maxLength={80} autoComplete="off" onChange={typed(setFirstName)} {...invalid('name')} />
            {error('name')}
          </label>
        </div>
        <div className="form-row">
          <label className="form-label" htmlFor="ns-phone-input">{x.phone}</label>
          <div className="ns-phone">
            <select value={phoneCountry} aria-label={x.country} onChange={(e) => { setCountry(e.target.value as NewStudentInput['phoneCountry']); setProblem(null); }}>
              <option value="976">+976</option>
              <option value="82">+82</option>
              <option value="other">{x.other}</option>
            </select>
            <input id="ns-phone-input" type="tel" value={phone} autoComplete="off" onChange={typed(setPhone)} {...invalid('phone')} />
          </div>
          {error('phone')}
        </div>
        <label className="form-row">
          <span className="form-label">{x.email} <span className="muted">({x.optional})</span></span>
          <input type="email" value={email} autoComplete="off" onChange={typed(setEmail)} {...invalid('email')} />
          {error('email')}
        </label>
        {consultants.length > 1 || !consultant ? (
          <label className="form-row">
            <span className="form-label">{x.consultant}</span>
            <select value={consultant ?? ''} onChange={(e) => { setAssigned(Number(e.target.value) || undefined); setProblem(null); }} {...invalid('consultant')}>
              {!consultant && <option value="">{x.pick}</option>}
              {consultants.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
            </select>
            {error('consultant')}
          </label>
        ) : null}
      </form>
    </Modal>
  );
}
