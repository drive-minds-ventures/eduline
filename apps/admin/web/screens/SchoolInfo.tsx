// Сургуулийн мэдээлэл: what staff and the automatic e-mails and to-dos go by for each school (/schools, /schools/{id}).
// The list says per team what is still missing; a school's page shows one small section at a time to edit. A
// consultant's edit waits for a manager (or an admin), and the section says so. Routes: /admin/v1/school-info.
import { useState, type FormEvent } from 'react';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ChevronLeft, ChevronRight, Pencil, Plus, Search } from 'lucide-react';
import type { SchoolInfoRow, SchoolInfoSection } from '@eduline/api';
import { api } from '../api';
import { useT } from '../i18n';
import { shortDate, type Me } from '../lib';
import { useSchoolInfoT } from '../schoolInfoText';
import { S, schoolLines, sectionTitle, TEAMS } from '../schoolInfo';
import { EditSection, Lines, useSchoolInfo } from '../components/SchoolInfoParts';
import { useAppAccess } from '../components/AppPanel';
import { Badge, Card, EmptyState, ErrorBox, Modal, PageHeader, Segmented, Skeleton, useToast } from '../components/ui';

type List = { teams: string[]; schools: SchoolInfoRow[]; canAdd: boolean };

export function SchoolsScreen() {
  const w = useSchoolInfoT();
  const nav = useNavigate();
  const [params, setParams] = useSearchParams();
  const [text, setText] = useState('');
  const [adding, setAdding] = useState(false);
  const q = useQuery({ queryKey: ['school-info', 'list'], queryFn: () => api.get<List>(S) });
  const d = q.data;
  const team = d ? (d.teams.includes(params.get('team') ?? '') ? params.get('team')! : d.teams[0]) : '';
  const onlyMissing = params.has('missing');
  const go = (k: string, v: string | null) => { const p = new URLSearchParams(params); if (v === null) p.delete(k); else p.set(k, v); setParams(p, { replace: true }); };
  const mine = (d?.schools ?? []).filter((s) => s.teams.includes(team));
  const lacks = (s: SchoolInfoRow) => s.missing[team] ?? [];
  const incomplete = mine.filter((s) => lacks(s).length).length;
  const needle = text.trim().toLowerCase();
  const shown = mine.filter((s) => (!needle || s.name.toLowerCase().includes(needle)) && (!onlyMissing || lacks(s).length));
  return (
    <div className="page">
      <PageHeader title={w.nav} subtitle={w.sub} actions={d?.canAdd && <button className="btn" onClick={() => setAdding(true)}><Plus size={16} /> {w.add}</button>} />
      {q.error ? <ErrorBox error={q.error} onRetry={() => q.refetch()} /> : !d ? <Skeleton lines={8} /> : (
        <>
          {d.teams.length > 1 && <div><Segmented value={team} options={d.teams.map((t) => ({ value: t, label: w.teams[t] ?? t }))} onChange={(t) => go('team', t)} /></div>}
          <div className="xbar">
            <label className="app-search"><Search size={16} /><input value={text} onChange={(e) => setText(e.target.value)} placeholder={w.search} aria-label={w.search} /></label>
            <div className="chips-row">
              <button type="button" className={`chip ${onlyMissing ? '' : 'chip-on'}`} aria-pressed={!onlyMissing} onClick={() => go('missing', null)}>{w.all}<span className="chip-n">{mine.length}</span></button>
              <button type="button" className={`chip ${incomplete ? 'chip-warn' : ''} ${onlyMissing ? 'chip-on' : ''}`} aria-pressed={onlyMissing} onClick={() => go('missing', '')}>{w.incomplete}<span className="chip-n">{incomplete}</span></button>
            </div>
          </div>
          {!shown.length ? <Card><EmptyState title={!mine.length ? w.emptyTeam : onlyMissing && !needle ? w.allComplete : w.noMatch} /></Card> : (
            <Card flush><div className="table-wrap"><table className="table table-click">
              <thead><tr><th>{w.school}</th><th>{w.status}</th><th aria-hidden /></tr></thead>
              <tbody>{shown.map((s) => (
                <tr key={s.id} onClick={() => nav(`/schools/${s.id}`)}>
                  <td><Link to={`/schools/${s.id}`} onClick={(e) => e.stopPropagation()}><b>{s.name}</b></Link></td>
                  <td>{lacks(s).length ? <span className="chips-row">{lacks(s).map((k) => <Badge key={k} tone="warning">{w.missing[k] ?? k}</Badge>)}</span> : <span className="muted small">{w.complete}</span>}</td>
                  <td className="uni-go"><ChevronRight size={16} className="muted" aria-hidden /></td>
                </tr>
              ))}</tbody>
            </table></div></Card>
          )}
        </>
      )}
      {adding && d && <AddSchool team={team} onClose={() => setAdding(false)} />}
    </div>
  );
}

function AddSchool({ team, onClose }: { team: string; onClose: () => void }) {
  const w = useSchoolInfoT();
  const toast = useToast();
  const nav = useNavigate();
  const qc = useQueryClient();
  const [name, setName] = useState('');
  const [teams, setTeams] = useState<string[]>([team]);
  const add = useMutation({
    mutationFn: () => api.post<{ id: string }>(S, { name, teams }),
    onSuccess: (r) => { toast(w.added); void qc.invalidateQueries({ queryKey: ['school-info'] }); nav(`/schools/${r.id}`); },
  });
  const ready = !!name.trim() && teams.length > 0 && !add.isPending;
  return (
    <Modal title={w.add} size="sm" onClose={onClose} footer={<><button className="btn" onClick={onClose}>{w.cancel}</button><button className="btn btn-primary" type="submit" form="si-add" disabled={!ready}>{w.add}</button></>}>
      <form id="si-add" className="stack" onSubmit={(e: FormEvent) => { e.preventDefault(); if (ready) add.mutate(); }}>
        <label className="form-row"><span className="form-label">{w.addName}</span><input autoFocus maxLength={200} value={name} onChange={(e) => setName(e.target.value)} /></label>
        <div className="form-row"><span className="form-label">{w.addTeams}</span><span className="checks checks-col">{TEAMS.map((t) => (
          <label key={t} className="check"><input type="checkbox" checked={teams.includes(t)} onChange={() => setTeams(TEAMS.filter((x) => (x === t ? !teams.includes(t) : teams.includes(x))))} /> {w.teams[t]}</label>
        ))}</span></div>
        {!!add.error && <ErrorBox error={add.error} />}
      </form>
    </Modal>
  );
}

const PARTS = ['all', 'd2', 'd4mn'] as const;
/** What people look for first comes first. */
const ORDER = ['address', 'visa', 'steps', 'rounds', 'online', 'payment', 'programs', 'notes'];

export function SchoolScreen({ me }: { me: Me }) {
  const { id = '' } = useParams();
  const w = useSchoolInfoT();
  const q = useSchoolInfo(id);
  const access = useAppAccess().data;
  const [editing, setEditing] = useState<SchoolInfoSection | null>(null);
  const d = q.data;
  const back = <Link className="link-btn" to="/schools"><ChevronLeft size={15} />{w.back}</Link>;
  if (q.error) return <div className="page"><PageHeader title={w.nav} eyebrow={back} /><ErrorBox error={q.error} onRetry={() => q.refetch()} /></div>;
  if (!d) return <div className="page"><PageHeader title={w.nav} eyebrow={back} /><Skeleton lines={8} /></div>;
  const groupOf = (s: SchoolInfoSection) => (s.part === 'd2mn' ? 'd2' : s.part);
  // The person's own team's sections, and the others' behind a fold
  const own = d.sections.filter((s) => s.edit !== '' || s.part === 'all' || !d.sections.some((x) => groupOf(x) === groupOf(s) && x.edit !== ''));
  const main = d.sections.some((s) => s.edit !== '' && s.part !== 'all') ? own.filter((s) => s.part === 'all' || d.sections.some((x) => groupOf(x) === groupOf(s) && x.edit !== '')) : own;
  const rest = d.sections.filter((s) => !main.includes(s));
  const cards = (list: SchoolInfoSection[]) => PARTS.map((p) => {
    const items = list.filter((s) => groupOf(s) === p).sort((a, b) => ORDER.indexOf(a.section) - ORDER.indexOf(b.section));
    return items.length > 0 && (
      <section key={p} className="stack-sm">
        <h2 className="si-part">{w.parts[p]}</h2>
        <div className="si-grid">{items.map((s) => <SectionCard key={s.part + s.section} s={s} seoul={s.section === 'address' && d.sections.some((x) => x.part === 'd2mn' && x.edit) ? d.seoulOffice : undefined} admin={me.persona.role === 'admin'} onEdit={() => setEditing(s)} />)}</div>
      </section>
    );
  });
  return (
    <div className="page">
      <PageHeader title={d.name} subtitle={d.teams.map((t) => w.teams[t] ?? t).join(' · ')} eyebrow={back}
        actions={d.schoolId && access?.schools && <Link className="btn" to={`/app/schools/${d.schoolId}`}>{w.appPage}</Link>} />
      {cards(main)}
      {rest.length > 0 && <details className="si-rest"><summary>{w.otherTeams}</summary><div className="stack">{cards(rest)}</div></details>}
      {editing && <EditSection id={id} school={d.name} s={editing} onClose={() => setEditing(null)} />}
    </div>
  );
}

const NEEDED = ['address', 'visa'];

function SectionCard({ s, seoul, admin, onEdit }: { s: SchoolInfoSection; seoul?: string; admin: boolean; onEdit: () => void }) {
  const w = useSchoolInfoT();
  const { lang } = useT();
  const lines = schoolLines(w, s.part, s.section, s.value);
  const missing = (s.section === 'address' ? !lines.some((l) => l.label === w.f.address) : !lines.length) && (NEEDED.includes(s.section) || (s.section === 'steps' && s.part === 'd4mn'));
  const hint = w.hints[s.section === 'rounds' ? (s.part === 'd2' ? 'd2rounds' : 'd4rounds') : s.section === 'visa' && s.part === 'd4mn' ? 'd4visa' : s.section === 'steps' && s.part === 'd4mn' ? '' : s.section];
  const partly = s.part === 'd4mn' && s.section === 'rounds' && ((s.value as { rounds?: { fromBitrix?: boolean }[] } | null)?.rounds ?? []).some((r) => r.fromBitrix);
  const noPage = s.part === 'd2' && s.section === 'rounds' && !s.value;
  return (
    <Card title={sectionTitle(w, s.part, s.section)} className="si-card" actions={<>
      {missing && <Badge tone="warning">{w.missingTag}</Badge>}
      {s.edit && <button className="btn btn-sm" onClick={onEdit}><Pencil size={14} /> {w.edit}</button>}
    </>}>
      <div className="stack-sm">
        {lines.length ? <Lines lines={lines} /> : <p className="muted">{noPage ? w.noPage : w.none}</p>}
        {seoul !== undefined && <p className="small si-seoul">{seoul ? <>{w.seoul} <b>{seoul}</b></> : w.seoulNone}{admin && <> <Link to="/settings/rules">{w.seoulEdit}</Link></>}</p>}
        {s.requests.map((r) => (
          <p key={r.id} className={`si-request si-${r.status}`}>
            <span>{r.status === 'pending' ? (r.mine ? w.waitingMine : w.waitingOther(r.by)) : r.status === 'approved' ? w.approved : w.declined}{r.note && `: ${r.note}`}</span>
            <Link to="/settings/approvals">{r.mine ? w.mySuggestions : w.see}</Link>
          </p>
        ))}
        <p className="muted small">{[hint, s.at && s.source === 'person' ? w.changed(s.by ?? '–', shortDate(s.at, lang)) : lines.length > 0 && s.source === 'seed' && w.seed, partly && w.fromBitrix].filter(Boolean).join(' · ')}</p>
      </div>
    </Card>
  );
}
