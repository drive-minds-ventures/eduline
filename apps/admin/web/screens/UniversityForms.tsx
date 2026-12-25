// The windows of the University lists page: a student's answers, adding someone who isn't in Bitrix24, the questions
// one by one, rows pasted from the spreadsheet, and the Excel list for a university.
import { useMemo, useState, type FormEvent, type ReactNode } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Download, IdCard, Plus, Trash2 } from 'lucide-react';
import type { UniImport, UniLists, UniRow, UniStudent } from '@eduline/api';
import { api } from '../api';
import type { Me } from '../lib';
import { editsAll } from '../../shared/perms';
import { useT } from '../i18n';
import { saveUniversityXlsx, same, U } from '../uni';
import { readPaste } from '../uniPaste';
import { nationName, useUni } from '../uniText';
import { Badge, Callout, ErrorBox, Modal, Skeleton, useToast } from '../components/ui';
import { useOpenRecord } from '../components/RecordView';
import { LockMark } from './Universities';

const NATIONS = ['VN', 'MM', 'UZ', 'KZ', 'CN', 'NP', 'ID', 'PH', 'KH'];
type Values = Record<string, string>;

function useUniSave<T, R = unknown>(run: (v: T) => Promise<R>, after?: (r: R) => void) {
  const qc = useQueryClient();
  return useMutation({ mutationFn: run, onSuccess: (r) => { qc.invalidateQueries({ queryKey: ['uni'] }); after?.(r); } });
}

/** One answer: a list of choices or a line of text; an answer from the student's card is shown locked. */
function Field({ field, values, set, locked, mark, autoFocus }: { field: string; values: Values; set: (v: Values) => void; locked?: boolean; /** Where the answer came from */ mark?: string; autoFocus?: boolean }) {
  const x = useUni();
  const options = x.o[field];
  const v = values[field] || '';
  const label = <span className="form-label">{x.f[field]}{(mark || locked) && <LockMark text={mark || x.fromCard} />}</span>;
  if (locked) return <div className="form-row">{label}<div className="uni-locked">{options?.[v] || v || '—'}</div></div>;
  return (
    <label className="form-row">{label}
      {options ? (
        <select autoFocus={autoFocus} value={v} onChange={(e) => set({ ...values, [field]: e.target.value })}>
          <option value="">{x.choose}</option>{Object.entries(options).map(([k, n]) => <option key={k} value={k}>{n}</option>)}</select>
      ) : <input autoFocus={autoFocus} value={v} maxLength={300} onChange={(e) => set({ ...values, [field]: e.target.value })} />}
    </label>
  );
}

function SchoolPicker({ school, setSchool, schools }: { school: string; setSchool: (s: string) => void; schools: string[] }) {
  const x = useUni();
  const [other, setOther] = useState(!!school && !schools.some((s) => same(s, school)));
  const known = schools.find((s) => same(s, school)) || '';
  return (
    <div className="form-row">
      <label className="form-row"><span className="form-label">{x.school}</span>
        <select value={other ? '+' : known} onChange={(e) => { const o = e.target.value === '+'; setOther(o); setSchool(o ? '' : e.target.value); }}>
          <option value="">{x.choose}</option>{schools.map((s) => <option key={s}>{s}</option>)}<option value="+">{x.otherSchool}…</option></select></label>
      {other && <input autoFocus value={school} onChange={(e) => setSchool(e.target.value)} aria-label={x.otherSchool} placeholder={x.otherSchool} />}
    </div>
  );
}

const MAIN = ['examNo', 'result', 'enrol', 'reason', 'visa', 'final'];
const MORE = ['degree', 'round', 'major', 'major2', 'entry', 'visaType', 'topik', 'ielts', 'cert', 'ownTest', 'scholarship', 'enrolMajor', 'nameKo', 'note'];

/* ───────────── One row ───────────── */

export function EditRow({ row, me, staff, schools, all, onClose }: { row: UniRow; me: Me; staff: UniLists['staff']; schools: string[]; all: boolean; onClose: () => void }) {
  const x = useUni();
  const { lang } = useT();
  const toast = useToast();
  const openRecord = useOpenRecord();
  const [values, setValues] = useState<Values>(row.values);
  const [more, setMore] = useState(false);
  const [view, setView] = useState<'answers' | 'student' | 'school' | 'remove'>('answers');
  const [school, setSchool] = useState('');
  const [again, setAgain] = useState<Values>({});
  const corrects = editsAll(me.persona);
  const isLocked = (f: string) => !row.canEdit || (row.locked.includes(f) && !corrects);
  const markOf = (f: string) => (row.corrected.includes(f) ? x.corrected : row.locked.includes(f) ? x.fromCard : undefined);
  const changed = Object.fromEntries(Object.entries(values).filter(([k, v]) => v !== (row.values[k] || '')));
  const save = useUniSave(() => api.patch(`${U}/rows/${row.key}`, { fields: changed }), () => { toast(x.saved); onClose(); });
  const add = useUniSave(() => api.post(`${U}/students/${row.studentId}/applications`, { school, intake: row.intake, fields: again }), () => { toast(x.added(school)); onClose(); });
  const remove = useUniSave(() => api.del(`${U}/applications/${row.key.slice(4)}`), () => { toast(x.removed); onClose(); });
  const back = <button className="btn" onClick={() => setView('answers')}>{x.p.back}</button>;
  const title = `${row.name} · ${row.school || x.noSchool}`;

  if (view === 'student') return <EditStudent id={row.studentId} name={row.name} staff={staff} all={all} me={me} onClose={() => setView('answers')} />;
  if (view === 'school') {
    return (
      <Modal title={x.anotherSchool} onClose={onClose} size="sm" footer={<>{back}<button className="btn btn-primary" disabled={!school.trim() || add.isPending || (same(school, row.school) && !again.round && !again.major?.trim())} onClick={() => add.mutate(undefined)}>{x.save}</button></>}>
        <div className="stack"><p className="muted">{row.name}</p><SchoolPicker school={school} setSchool={setSchool} schools={schools} />
          {same(school, row.school) && <Callout>{x.sameSchool}</Callout>}
          <div className="form-grid">{['round', 'major'].map((f) => <Field key={f} field={f} values={again} set={setAgain} />)}</div>
          {!!add.error && <ErrorBox error={add.error} />}</div>
      </Modal>
    );
  }
  if (view === 'remove') {
    return (
      <Modal title={x.remove} onClose={onClose} size="sm" footer={<>{back}<button className="btn btn-danger" disabled={remove.isPending} onClick={() => remove.mutate(undefined)}>{x.remove}</button></>}>
        <p>{x.removeSure(row.name, row.school)}</p>{!!remove.error && <ErrorBox error={remove.error} />}
      </Modal>
    );
  }
  const main = MAIN.filter((f) => f !== 'reason' || values.enrol === 'no');
  const grid = (list: string[]) => <div className="form-grid">{list.map((f) => <Field key={f} field={f} values={values} set={setValues} locked={isLocked(f)} mark={markOf(f)} />)}</div>;
  return (
    <Modal title={title} onClose={onClose} size="lg" footer={row.canEdit ? <>
      <button className="btn" onClick={onClose}>{x.cancel}</button>
      <button className="btn btn-primary" disabled={save.isPending || !Object.keys(changed).length} onClick={() => save.mutate(undefined)}>{x.save}</button>
    </> : <button className="btn" onClick={onClose}>{x.close}</button>}>
      <div className="stack">
        <div className="row-actions">
          <span className="muted">{[nationName(x, row.nationality, lang), row.birthDate, row.consultant.name].filter(Boolean).join(' · ')}</span>
          {row.studentId > 0 && <Badge>{x.notInBitrix}</Badge>}
          <span className="grow" />
          {row.studentId > 0 ? row.canEdit && <>
            <button className="btn btn-sm" onClick={() => setView('student')}><IdCard size={14} />{x.editStudent}</button>
            <button className="btn btn-sm" onClick={() => setView('school')}><Plus size={14} />{x.anotherSchool}</button>
            <button className="btn btn-sm btn-ghost" onClick={() => setView('remove')}><Trash2 size={14} />{x.remove}</button>
          </> : <button className="btn btn-sm" onClick={() => { onClose(); openRecord({ entityTypeId: row.entityTypeId, id: row.itemId }); }}><IdCard size={14} />{x.openCard}</button>}
        </div>
        {!row.canEdit && <Callout>{x.readOnly}</Callout>}
        {grid(main)}
        <button type="button" className="link-btn" aria-expanded={more} onClick={() => setMore(!more)}>{x.details}</button>
        {more && grid(MORE)}
        {row.canEdit && row.studentId === 0 && row.locked.length > 0 && <p className="muted small">{corrects ? x.correctHint : x.fromCardHint}</p>}
        {!!save.error && <ErrorBox error={save.error} />}
      </div>
    </Modal>
  );
}

/* ───────────── A student who isn't in Bitrix24 ───────────── */

const BLANK = { name: '', nameKo: '', gender: '', birthDate: '', nationality: 'VN', passport: '', phone: '', assignedTo: '' };
type Student = typeof BLANK;

function StudentFields({ s, set, staff, all }: { s: Student; set: (s: Student) => void; staff: UniLists['staff']; all: boolean }) {
  const x = useUni();
  const { lang } = useT();
  const nations = s.nationality && !NATIONS.includes(s.nationality) ? [...NATIONS, s.nationality] : NATIONS;
  const text = (k: keyof Student, more: Record<string, unknown> = {}) => (
    <label className="form-row"><span className="form-label">{x.f[k]}</span><input value={s[k]} onChange={(e) => set({ ...s, [k]: e.target.value })} {...more} /></label>
  );
  return (
    <div className="form-grid">
      {text('name', { required: true, autoFocus: true, maxLength: 120 })}
      <label className="form-row"><span className="form-label">{x.f.nationality}</span>
        <select value={s.nationality} onChange={(e) => set({ ...s, nationality: e.target.value })}>{nations.map((n) => <option key={n} value={n}>{nationName(x, n, lang)}</option>)}</select></label>
      {text('birthDate', { type: 'date', max: new Date().toISOString().slice(0, 10) })}
      {text('passport', { maxLength: 20, autoComplete: 'off' })}
      <label className="form-row"><span className="form-label">{x.f.gender}</span>
        <select value={s.gender} onChange={(e) => set({ ...s, gender: e.target.value })}><option value="">{x.choose}</option>{Object.entries(x.o.gender).map(([k, n]) => <option key={k} value={k}>{n}</option>)}</select></label>
      {text('nameKo', { maxLength: 60 })}
      {text('phone', { type: 'tel', maxLength: 40 })}
      {all && (
        <label className="form-row"><span className="form-label">{x.f.assignedTo}</span>
          <select value={s.assignedTo} onChange={(e) => set({ ...s, assignedTo: e.target.value })}><option value="">{x.nobody}</option>{staff.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}</select></label>
      )}
    </div>
  );
}

export function StudentForm({ lists, school: startSchool, onClose }: { lists: UniLists; school: string; me: Me; onClose: () => void }) {
  const x = useUni();
  const toast = useToast();
  const [s, setS] = useState<Student>(BLANK);
  const [school, setSchool] = useState(startSchool);
  const [intake, setIntake] = useState(lists.intake || nextIntakes()[0]);
  const [fields, setFields] = useState<Values>({});
  const add = useUniSave(() => {
    const { assignedTo, ...student } = s;
    return api.post(`${U}/students`, { student: lists.all ? { ...student, assignedTo } : student, school, intake, fields });
  }, () => { toast(x.added(s.name)); onClose(); });
  const ready = !!s.name.trim() && !!school.trim() && !!intake;
  const submit = (e: FormEvent) => { e.preventDefault(); if (ready && !add.isPending) add.mutate(undefined); };
  return (
    <Modal title={x.add} onClose={onClose} size="lg" footer={<><button className="btn" onClick={onClose}>{x.cancel}</button>
      <button className="btn btn-primary" form="uni-add" type="submit" disabled={!ready || add.isPending}>{x.add}</button></>}>
      <form id="uni-add" className="stack" onSubmit={submit}>
        <p className="muted">{x.addHint}</p>
        <Part title={x.studentPart}><StudentFields s={s} set={setS} staff={lists.staff} all={lists.all} /></Part>
        <Part title={x.applicationPart}>
          <div className="form-grid">
            <SchoolPicker school={school} setSchool={setSchool} schools={lists.schools} />
            <IntakePicker lists={lists} intake={intake} setIntake={setIntake} />
            {['degree', 'round', 'major'].map((f) => <Field key={f} field={f} values={fields} set={setFields} />)}
          </div>
        </Part>
        {!!add.error && <ErrorBox error={add.error} />}
      </form>
    </Modal>
  );
}

const Part = ({ title, children }: { title: string; children: ReactNode }) => <section className="stack-sm"><h3 className="uni-part">{title}</h3>{children}</section>;

function nextIntakes(now = new Date()) {
  const y = now.getFullYear();
  return now.getMonth() < 2 ? [`${y}-spring`, `${y}-fall`, `${y + 1}-spring`] : now.getMonth() < 8 ? [`${y}-fall`, `${y + 1}-spring`, `${y + 1}-fall`] : [`${y + 1}-spring`, `${y + 1}-fall`, `${y + 2}-spring`];
}

function IntakePicker({ lists, intake, setIntake }: { lists: UniLists; intake: string; setIntake: (i: string) => void }) {
  const x = useUni();
  const keys = [...new Set([...nextIntakes(), ...lists.intakes.map((i) => i.key).filter(Boolean)])];
  return (
    <label className="form-row"><span className="form-label">{x.intake}</span>
      <select value={intake} onChange={(e) => setIntake(e.target.value)}>{keys.map((k) => { const [y, t] = k.split('-'); return <option key={k} value={k}>{x.intakeName(y, t === 'fall')}</option>; })}</select></label>
  );
}

function EditStudent({ id, name, staff, all, onClose }: { id: number; name: string; staff: UniLists['staff']; all: boolean; me: Me; onClose: () => void }) {
  const x = useUni();
  const toast = useToast();
  const q = useQuery({ queryKey: ['uni', 'student', id], queryFn: () => api.get<UniStudent>(`${U}/students/${id}`), gcTime: 0 });
  const [edit, setEdit] = useState<Student | null>(null);
  const was = q.data && (Object.fromEntries(Object.keys(BLANK).map((k) => [k, q.data[k as keyof Student]])) as Student);
  const s = edit || was;
  const changed = s && was ? Object.fromEntries(Object.entries(s).filter(([k, v]) => v !== was[k as keyof Student])) : {};
  const save = useUniSave(() => api.patch(`${U}/students/${id}`, changed), () => { toast(x.saved); onClose(); });
  return (
    <Modal title={name} onClose={onClose} size="lg" footer={<><button className="btn" onClick={onClose}>{x.p.back}</button>
      <button className="btn btn-primary" disabled={!s?.name.trim() || !Object.keys(changed).length || save.isPending} onClick={() => save.mutate(undefined)}>{x.save}</button></>}>
      {q.error ? <ErrorBox error={q.error} /> : !s ? <Skeleton lines={4} /> : <div className="stack"><StudentFields s={s} set={setEdit} staff={staff} all={all} />{!!save.error && <ErrorBox error={save.error} />}</div>}
    </Modal>
  );
}

/* ───────────── The questions, one by one ───────────── */

export function AskMissing({ rows, onClose }: { rows: UniRow[]; onClose: () => void }) {
  const x = useUni();
  // Taken when it opens, so an answer doesn't reshuffle the queue; each saved row brings its own next question.
  const [queue] = useState(rows);
  const [i, setI] = useState(0);
  const [row, setRow] = useState(rows[0]);
  const [skipped, setSkipped] = useState<string[]>([]);
  const [left, setLeft] = useState(false);
  const [text, setText] = useState('');
  const next = () => { setText(''); setSkipped([]); setI(i + 1); if (queue[i + 1]) setRow(queue[i + 1]); };
  const save = useUniSave((fields: Values) => api.patch<UniRow>(`${U}/rows/${row.key}`, { fields }), (r) => {
    setText('');
    if (r.missing.some((f) => !skipped.includes(f))) setRow(r); else next();
  });
  const field = i < queue.length ? row.missing.find((f) => !skipped.includes(f)) : undefined;
  if (!field) {
    return <Modal title={left ? x.someLeft : x.allDone} onClose={onClose} size="sm" footer={<button className="btn btn-primary" onClick={onClose}>{x.close}</button>}><p>{left ? x.someLeftText : x.allDoneText}</p></Modal>;
  }
  const skip = () => { setLeft(true); const s = [...skipped, field]; if (row.missing.some((f) => !s.includes(f))) { setSkipped(s); setText(''); } else next(); };
  const options = x.o[field];
  return (
    <Modal title={x.askTitle(i + 1, queue.length)} onClose={onClose} size="sm" footer={<><button className="btn btn-ghost" onClick={onClose}>{x.stop}</button><button className="btn" disabled={save.isPending} onClick={skip}>{x.skip}</button></>}>
      <div className="stack uni-ask">
        <div><h3>{row.name}</h3><p className="muted small">{[row.school, x.o.degree[row.values.degree], row.values.major, row.consultant.name].filter(Boolean).join(' · ')}</p></div>
        <p className="uni-question">{x.ask[field](row.school || x.noSchool)}</p>
        {options ? <div className="uni-choices">{Object.entries(options).map(([k, n]) => <button key={k} type="button" className="btn btn-lg" disabled={save.isPending} onClick={() => save.mutate({ [field]: k })}>{n}</button>)}</div> : (
          <form className="uni-answer" onSubmit={(e) => { e.preventDefault(); if (text.trim() && !save.isPending) save.mutate({ [field]: text }); }}>
            <input key={`${row.key}${field}`} autoFocus value={text} maxLength={300} aria-label={x.f[field]} onChange={(e) => setText(e.target.value)} />
            <button className="btn btn-primary" disabled={!text.trim() || save.isPending}>{x.save}</button>
          </form>
        )}
        {!!save.error && <ErrorBox error={save.error} />}
      </div>
    </Modal>
  );
}

/* ───────────── Excel for a university ───────────── */

export function ExcelList({ school, intake, rows, onClose }: { school: string; intake: string; rows: UniRow[]; onClose: () => void }) {
  const x = useUni();
  const toast = useToast();
  const pick = {
    all: rows, accepted: rows.filter((r) => r.values.result === 'accepted'), enrol: rows.filter((r) => r.values.enrol === 'yes'),
  };
  const [who, setWho] = useState<keyof typeof pick>('all');
  const list = pick[who];
  const make = useUniSave(() => api.post<{ rows: (UniRow & { passport: string })[] }>(`${U}/sheet`, { intake, school, keys: list.map((r) => r.key) }),
    (r) => { saveUniversityXlsx(school, intake, r.rows); toast(x.x.done); onClose(); }); // the server checks and writes this one down
  const without = list.filter((r) => !r.hasPassport).length;
  return (
    <Modal title={x.x.title(school)} onClose={onClose} size="sm" footer={<><button className="btn" onClick={onClose}>{x.cancel}</button>
      <button className="btn btn-primary" disabled={!list.length || make.isPending} onClick={() => make.mutate(undefined)}><Download size={16} />{x.x.download}</button></>}>
      <div className="stack">
        <fieldset className="uni-pick"><legend className="form-label">{x.x.who}</legend>
          {(['all', 'accepted', 'enrol'] as const).map((k) => (
            <label key={k} className="check"><input type="radio" name="uni-who" checked={who === k} disabled={!pick[k].length} onChange={() => setWho(k)} />{x.x[k]} ({pick[k].length})</label>
          ))}
        </fieldset>
        <p className="muted small">{x.x.text}</p>
        {without > 0 && <Callout tone="warning">{x.x.noPassport(without)}</Callout>}
        {!!make.error && <ErrorBox error={make.error} />}
      </div>
    </Modal>
  );
}

/* ───────────── Pasted from the spreadsheet ───────────── */

const DOES = ['new', 'apply', 'fill'];

export function PasteRows({ lists, school: startSchool, onClose }: { lists: UniLists; school: string; onClose: () => void }) {
  const x = useUni();
  const toast = useToast();
  const [school, setSchool] = useState(startSchool);
  const [intake, setIntake] = useState(lists.intake || nextIntakes()[0]);
  const [text, setText] = useState('');
  const [who, setWho] = useState<Values>({});
  const [plan, setPlan] = useState<UniImport | null>(null);
  const pasted = useMemo(() => readPaste(text), [text]);
  const send = (apply: boolean) => api.post<UniImport>(`${U}/import`, { intake, school, rows: pasted.rows, consultants: Object.fromEntries(Object.entries(who).filter(([, v]) => v)), apply });
  const check = useMutation({ mutationFn: () => send(false), onSuccess: setPlan });
  const doing = plan?.lines.filter((l) => DOES.includes(l.action)).length || 0;
  const bring = useUniSave(() => send(true), () => { toast(x.p.done(doing)); onClose(); });
  const names = (list: string[]) => list.map((f) => x.f[f] || f).join(', ');

  if (plan) {
    const consultants = [...new Set(plan.lines.filter((l) => l.action === 'new').map((l) => pasted.rows[l.line - 1].consultant).filter(Boolean))];
    return (
      <Modal title={`${x.p.title} · ${school}`} onClose={onClose} size="lg" footer={<><button className="btn" onClick={() => setPlan(null)}>{x.p.back}</button>
        <button className="btn btn-primary" disabled={!doing || bring.isPending} onClick={() => bring.mutate(undefined)}>{doing ? x.p.apply(doing) : x.p.nothing}</button></>}>
        <div className="stack">
          <div className="row-actions">{['new', 'apply', 'fill', 'same', 'skip'].map((a) => { const n = plan.lines.filter((l) => l.action === a).length; return n > 0 && <Badge key={a} tone={DOES.includes(a) ? 'success' : a === 'skip' ? 'warning' : 'neutral'}>{x.p.actions[a]}: {n}</Badge>; })}</div>
          {plan.passportsNotKept && <Callout tone="warning">{x.p.noKey}</Callout>}
          {consultants.length > 0 && (
            <Part title={x.p.who}><p className="muted small">{x.p.whoText}</p>
              <div className="form-grid">{consultants.map((c) => (
                <label key={c} className="form-row"><span className="form-label">{c}</span>
                  <select value={who[c] || ''} onChange={(e) => setWho({ ...who, [c]: e.target.value })}><option value="">{x.p.leave}</option>{lists.staff.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}</select></label>
              ))}</div></Part>
          )}
          <div className="table-wrap uni-plan"><table className="table"><tbody>
            {plan.lines.map((l) => (
              <tr key={l.line}><td className="num muted">{l.line}</td><td><b>{l.name || '—'}</b></td>
                <td><Badge tone={DOES.includes(l.action) ? 'success' : l.action === 'skip' ? 'warning' : 'neutral'}>{x.p.actions[l.action]}</Badge></td>
                <td className="small muted">{[l.why && x.p.why[l.why], l.filled?.length && names(l.filled), l.differs?.length && x.p.differs(names(l.differs)), l.unread?.length && x.p.unread(names(l.unread))].filter(Boolean).join(' · ')}</td></tr>
            ))}
          </tbody></table></div>
          {!!bring.error && <ErrorBox error={bring.error} />}
        </div>
      </Modal>
    );
  }
  return (
    <Modal title={x.p.title} onClose={onClose} size="lg" footer={<><button className="btn" onClick={onClose}>{x.cancel}</button>
      <button className="btn btn-primary" disabled={!school.trim() || !pasted.rows.length || check.isPending} onClick={() => check.mutate()}>{x.p.check}{pasted.rows.length > 0 && ` (${pasted.rows.length})`}</button></>}>
      <div className="stack">
        <p>{x.p.how}</p>
        <div className="form-grid"><SchoolPicker school={school} setSchool={setSchool} schools={lists.schools} /><IntakePicker lists={lists} intake={intake} setIntake={setIntake} /></div>
        <label className="form-row"><span className="form-label">{x.p.area}</span><textarea rows={8} value={text} onChange={(e) => setText(e.target.value)} spellCheck={false} className="uni-paste" /></label>
        {text.trim() && pasted.noHeading && <Callout tone="warning">{x.p.noHeading}</Callout>}
        {pasted.unknown.length > 0 && <p className="muted small">{x.p.unknown(pasted.unknown.join(', '))}</p>}
        {!!check.error && <ErrorBox error={check.error} />}
      </div>
    </Modal>
  );
}
