// A school's information (screens/SchoolInfo.tsx) in pieces: a section to read, the window that edits one section, the
// same window opened from a student's card, and how a suggested change reads in Approvals.
import { useState, type ReactNode } from 'react';
import { Link } from 'react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowDown, ArrowUp, Plus, Trash2 } from 'lucide-react';
import type { SchoolInfo, SchoolInfoSection } from '@eduline/api';
import { api, ApiError } from '../api';
import { useSchoolInfoT } from '../schoolInfoText';
import { DEGREES, lineChanges, MAIN_DATES, MORE_DATES, MOVES, movedBy, S, schoolLines, sectionTitle, VISA, type ByDegree, type D4Round, type InfoValue, type Line, type PageRound } from '../schoolInfo';
import { Callout, ErrorBox, Modal, Skeleton, useToast } from './ui';

export const useSchoolInfo = (id: string) => useQuery({ queryKey: ['school-info', id], queryFn: () => api.get<SchoolInfo>(`${S}/${id}`) });

export function Lines({ lines }: { lines: Line[] }) {
  // One answer needs no label: the title over it says what it is
  if (lines.length === 1 && !lines[0].link && !lines[0].label.includes('·')) return <p className="si-one">{lines[0].text}</p>;
  return (
    <dl className="kv">{lines.map((l, i) => (
      <div key={i} className="kv-row"><dt>{l.label}</dt><dd>{l.link && /^https?:\/\//.test(l.text) ? <a href={l.text} target="_blank" rel="noreferrer">{new URL(l.text).hostname}</a> : l.text}</dd></div>
    ))}</dl>
  );
}

/** Approvals: only the lines a suggestion changes. target: <school>/<part>/<section>. */
export function SchoolInfoChange({ before, after, target }: { before: unknown; after: unknown; target: string }) {
  const w = useSchoolInfoT();
  const [id, part, section] = target.split('/');
  const value = (x: unknown) => schoolLines(w, part, section, (x as { value?: unknown } | null)?.value);
  return (
    <div className="stack-sm">
      <dl className="change-diff">{lineChanges(value(before), value(after)).map((c) => (
        <div key={c.label}><dt className="muted small">{c.label}</dt><dd>
          <div><span className="muted small">{w.now}</span> {c.was ?? <span className="muted">{w.none}</span>}</div>
          <div><span className="muted small">{w.next}</span> <b>{c.now ?? w.removed}</b></div>
        </dd></div>
      ))}</dl>
      <Link className="small" to={`/schools/${id}`}>{w.nav}</Link>
    </div>
  );
}

/* ───────────── The forms ───────────── */

type FormProps = { value: InfoValue; set: (v: InfoValue) => void; part: string };
type Options = Record<string, string>;

const Row = ({ label, wide, children }: { label: ReactNode; wide?: boolean; children: ReactNode }) => <label className={`form-row ${wide ? 'si-wide' : ''}`}><span className="form-label">{label}</span>{children}</label>;

function Choice({ label, value, options, onChange }: { label: ReactNode; value: string; options: Options; onChange: (v: string) => void }) {
  const w = useSchoolInfoT();
  return <Row label={label}><select value={value} onChange={(e) => onChange(e.target.value)}><option value="">{w.unknown}</option>{Object.entries(options).map(([k, n]) => <option key={k} value={k}>{n}</option>)}</select></Row>;
}

/** One answer for the school, or one per level when they differ. options undefined = a link to type. */
function PerDegree({ label, value = {}, set, options, single }: { label: string; value?: ByDegree; set: (v: ByDegree) => void; options?: Options; single?: boolean }) {
  const w = useSchoolInfoT();
  const [split, setSplit] = useState(!single && Object.keys(value).some((k) => k !== '*'));
  const put = (k: string, v: string) => { const next = { ...value, [k]: v }; if (!v) delete next[k]; set(next); };
  const one = (k: string, name: string) => (options
    ? <Choice key={k} label={name} value={value[k] ?? ''} options={options} onChange={(v) => put(k, v)} />
    : <Row key={k} label={name} wide><input type="url" placeholder="https://" value={value[k] ?? ''} onChange={(e) => put(k, e.target.value.trim())} /></Row>);
  const toggle = (on: boolean) => {
    setSplit(on);
    const all = value['*'] ?? '';
    if (on) set(Object.fromEntries(DEGREES.slice(0, 3).filter(() => all).map((d) => [d, all])));
    else { const v = [...new Set(Object.values(value))]; set(v.length === 1 ? { '*': v[0] } : {}); }
  };
  return (
    <fieldset className="si-group">
      {split && <legend className="form-label">{label}</legend>}
      {split ? <div className="form-grid">{DEGREES.map((d) => one(d, w.degree[d]))}</div> : one('*', label)}
      {!single && <label className="check small muted"><input type="checkbox" checked={split} onChange={(e) => toggle(e.target.checked)} /> {w.byDegree}</label>}
    </fieldset>
  );
}

function AddressForm({ value, set }: FormProps) {
  const w = useSchoolInfoT();
  return (
    <div className="stack">
      <Row label={w.f.address}><textarea rows={3} value={value.address ?? ''} onChange={(e) => set({ ...value, address: e.target.value })} /></Row>
      <Row label={w.f.office}><input value={value.office ?? ''} onChange={(e) => set({ ...value, office: e.target.value })} /></Row>
      <Row label={w.f.phone}><input type="tel" value={value.phone ?? ''} onChange={(e) => set({ ...value, phone: e.target.value })} /></Row>
    </div>
  );
}

function ProgramsForm({ value, set }: FormProps) {
  const w = useSchoolInfoT();
  const now = value.degrees ?? [];
  const all = [...DEGREES, 'language'];
  return <div className="checks checks-col">{all.map((d) => (
    <label key={d} className="check"><input type="checkbox" checked={now.includes(d)} onChange={() => set({ degrees: all.filter((x) => (x === d ? !now.includes(d) : now.includes(x))) })} /> {w.degree[d]}</label>
  ))}</div>;
}

function StepsForm({ value, set, part }: FormProps) {
  const w = useSchoolInfoT();
  const yesNo = { yes: w.yes, no: w.no };
  if (part === 'd4mn') return <Choice label={w.f.interview} value={value.interview?.['*'] ?? ''} options={yesNo} onChange={(v) => set({ interview: v ? { '*': v } : {} })} />;
  const order = value.order?.length ? value.order : [...MOVES];
  return (
    <div className="stack">
      <PerDegree label={w.f.interview} value={value.interview} set={(interview) => set({ ...value, interview })} options={yesNo} />
      <PerDegree label={w.f.exam} value={value.exam} set={(exam) => set({ ...value, exam })} options={yesNo} />
      <div className="si-group"><span className="form-label">{w.f.order}</span>
        <ol className="si-order">{order.map((k, i) => (
          <li key={k}><span className="si-n">{i + 1}</span><span className="grow">{w.steps[k]}</span>
            <button type="button" className="icon-btn icon-btn-xs" disabled={i === 0} aria-label={`${w.steps[k]}: ${w.earlier}`} title={w.earlier} onClick={() => set({ ...value, order: movedBy(order, k, -1) })}><ArrowUp size={14} /></button>
            <button type="button" className="icon-btn icon-btn-xs" disabled={i === order.length - 1} aria-label={`${w.steps[k]}: ${w.later}`} title={w.later} onClick={() => set({ ...value, order: movedBy(order, k, 1) })}><ArrowDown size={14} /></button>
          </li>
        ))}</ol>
      </div>
    </div>
  );
}

function OnlineForm({ value, set, part }: FormProps) {
  const w = useSchoolInfoT();
  return (
    <div className="stack">
      <Choice label={w.f.online} value={value.online ?? ''} options={{ yes: w.yes, no: w.no }} onChange={(online) => set({ ...value, online })} />
      {value.online !== 'no' && <PerDegree label={w.f.link} value={value.links} set={(links) => set({ ...value, links })} single={part === 'd4mn'} />}
    </div>
  );
}

function VisaForm({ value, set, part }: FormProps) {
  const w = useSchoolInfoT();
  return <PerDegree label={w.f.visa} value={value.types} set={(types) => set({ types })} options={Object.fromEntries(VISA[part].map((k) => [k, w.visa[k]]))} single={part === 'd4mn'} />;
}

function PaymentForm({ value, set }: FormProps) {
  const w = useSchoolInfoT();
  return (
    <div className="stack">
      <Choice label={w.f.pay} value={value.pay ?? ''} options={w.pay} onChange={(pay) => set({ ...value, pay })} />
      <Choice label={w.f.room} value={value.room ?? ''} options={w.room} onChange={(room) => set({ ...value, room })} />
    </div>
  );
}

const DateRow = ({ label, value, onChange }: { label: string; value: string | null | undefined; onChange: (v: string) => void }) => <Row label={label}><input type="date" value={value ?? ''} onChange={(e) => onChange(e.target.value)} /></Row>;

function RoundsForm({ value, set, part }: FormProps) {
  const w = useSchoolInfoT();
  const drop = (onClick: () => void) => <button type="button" className="btn btn-sm btn-ghost" onClick={onClick}><Trash2 size={14} /> {w.remove}</button>;
  if (part === 'd2') {
    const pages = value.pages ?? [];
    const upd = (i: number, rounds: PageRound[]) => set({ pages: pages.map((p, j) => (j === i ? { ...p, rounds } : p)) });
    return (
      <div className="stack">{pages.map((p, i) => (
        <section key={p.id} className="stack-sm">
          <h3 className="si-part">{w.levels[p.level] ?? p.level}{p.intake && <span className="muted small"> · {p.intake}</span>}</h3>
          {!p.rounds.length && <p className="muted small">{w.noRounds}</p>}
          {p.rounds.map((r, n) => {
            const put = (x: Partial<PageRound>) => upd(i, p.rounds.map((y, k) => (k === n ? { ...y, ...x } : y)));
            return (
              <div key={n} className="si-round">
                <header><b>{w.roundN(r.n)}</b>{drop(() => upd(i, p.rounds.filter((_, k) => k !== n)))}</header>
                <div className="form-grid">
                  <DateRow label={w.start} value={r.start} onChange={(v) => put({ start: v || null })} />
                  <DateRow label={w.end} value={r.end} onChange={(v) => put({ end: v || null })} />
                </div>
                <label className="check small"><input type="checkbox" checked={r.closed} onChange={(e) => put({ closed: e.target.checked })} /> {w.closed}</label>
              </div>
            );
          })}
          <div><button type="button" className="btn btn-sm" onClick={() => upd(i, [...p.rounds, { n: Math.max(0, ...p.rounds.map((r) => r.n)) + 1, start: null, end: null, closed: false, otherIntake: false }])}><Plus size={14} /> {w.addRound}</button></div>
        </section>
      ))}</div>
    );
  }
  const rounds = value.rounds ?? [];
  const upd = (next: D4Round[]) => set({ rounds: next });
  return (
    <div className="stack">
      {!rounds.length && <p className="muted small">{w.noRounds}</p>}
      {rounds.map((r, i) => {
        const put = (x: Partial<D4Round>) => upd(rounds.map((y, j) => (j === i ? { ...y, ...x } : y)));
        const date = (k: string) => <DateRow key={k} label={w.dates[k]} value={r.dates?.[k]} onChange={(v) => put({ dates: { ...r.dates, [k]: v } })} />;
        return (
          <div key={i} className="si-round">
            <header><b>{r.intake || '…'} · {w.roundN(r.n)}</b>{drop(() => upd(rounds.filter((_, j) => j !== i)))}</header>
            <div className="form-grid">
              <Row label={w.intakeMonth}><input type="month" value={r.intake} required onChange={(e) => put({ intake: e.target.value })} /></Row>
              <Row label={w.n}><select value={r.n} onChange={(e) => put({ n: Number(e.target.value) })}>{[1, 2, 3, 4, 5].map((n) => <option key={n} value={n}>{w.roundN(n)}</option>)}</select></Row>
              {MAIN_DATES.map(date)}
            </div>
            <details><summary>{w.moreDates}</summary><div className="form-grid">{MORE_DATES.map(date)}</div></details>
          </div>
        );
      })}
      <div><button type="button" className="btn btn-sm" onClick={() => {
        const last = rounds[rounds.length - 1];
        upd([...rounds, { intake: last?.intake ?? '', n: last ? Math.min(5, last.n + 1) : 1, dates: {} }]);
      }}><Plus size={14} /> {w.addRound}</button></div>
    </div>
  );
}

function NotesForm({ value, set }: FormProps) {
  const w = useSchoolInfoT();
  return <Row label={w.f.text}><textarea rows={5} value={value.text ?? ''} onChange={(e) => set({ text: e.target.value })} /></Row>;
}

const FORMS: Record<string, (p: FormProps) => ReactNode> = {
  address: AddressForm, programs: ProgramsForm, notes: NotesForm, steps: StepsForm, online: OnlineForm, visa: VisaForm, payment: PaymentForm, rounds: RoundsForm,
};

/** The window that edits one section: saves at once, or sends a suggestion, as the server says the person may. */
export function EditSection({ id, school, s, onClose }: { id: string; school: string; s: SchoolInfoSection; onClose: () => void }) {
  const w = useSchoolInfoT();
  const toast = useToast();
  const qc = useQueryClient();
  const [value, setValue] = useState<InfoValue>(() => (s.value as InfoValue | null) ?? {});
  const [touched, setTouched] = useState(false);
  const [note, setNote] = useState('');
  const suggest = s.edit === 'suggest';
  const Form = FORMS[s.section];
  const save = useMutation({
    mutationFn: () => api.put<{ applied: boolean }>(`${S}/${id}/${s.part}/${s.section}`, { value, seen: s.seen, note }),
    onSuccess: (r) => {
      toast(r.applied ? w.saved : w.sent);
      for (const k of ['school-info', 'school', 'change-requests', 'app']) void qc.invalidateQueries({ queryKey: [k] });
      onClose();
    },
  });
  const conflict = save.error instanceof ApiError && save.error.code === 'changed_since';
  const close = () => { if (conflict) void qc.invalidateQueries({ queryKey: ['school-info'] }); onClose(); };
  return (
    <Modal title={`${school} · ${sectionTitle(w, s.part, s.section)}`} onClose={close} size={s.section === 'rounds' ? 'lg' : 'md'} footer={<>
      <button className="btn" onClick={close}>{w.cancel}</button>
      <button className="btn btn-primary" disabled={!touched || save.isPending || conflict} onClick={() => save.mutate()}>{suggest ? w.send : w.save}</button>
    </>}>
      <div className="stack">
        {suggest && <Callout>{s.adminOnly ? w.suggestAdmin : w.suggestManager}</Callout>}
        <Form value={value} part={s.part} set={(v) => { setValue(v); setTouched(true); }} />
        {suggest && <Row label={w.note}><input value={note} maxLength={500} placeholder={w.noteHint} onChange={(e) => setNote(e.target.value)} /></Row>}
        {conflict ? <Callout tone="warning">{w.changedSince}</Callout> : !!save.error && <ErrorBox error={save.error} />}
      </div>
    </Modal>
  );
}

/** The same window from another screen, for one section of one school. */
export function SchoolPartEditor({ id, part, section, onClose }: { id: string; part: string; section: string; onClose: () => void }) {
  const w = useSchoolInfoT();
  const q = useSchoolInfo(id);
  const s = q.data?.sections.find((x) => x.part === part && x.section === section);
  if (s && s.edit) return <EditSection id={id} school={q.data!.name} s={s} onClose={onClose} />;
  return (
    <Modal title={q.data?.name ?? w.nav} onClose={onClose} size="sm">
      {q.error ? <ErrorBox error={q.error} onRetry={() => q.refetch()} /> : !q.data ? <Skeleton lines={3} /> : <Lines lines={schoolLines(w, part, section, s?.value)} />}
    </Modal>
  );
}
