// The student's card after the contract, below "what to do now": what the step needs that Bitrix24 has no field for
// (translation, essay, notary, the application fee, the parcel to Seoul…), D4 terms in Korea, and extra services. Only what
// matters at the step shows; the rest is folded. In the look of the Seoul card (StudentFlow.tsx).
// Before the contract it only offers "not now": the date to get back in touch.
import { useEffect, useState, type ReactNode } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { CalendarClock, Check, ChevronDown, ChevronRight, GraduationCap, HandHeart, ListChecks, PhoneForwarded, Plus, RotateCcw, TriangleAlert, Undo2 } from 'lucide-react';
import { api } from '../api';
import { useT } from '../i18n';
import { useFT } from '../flowText';
import { shortDate } from '../lib';
import { itemSlot } from '../university';
import { useOrgSetting } from '../rules';
import { SettingLinks } from './SettingLinks';
import { LATER, TR_STATUSES, errText, linesAt, termOf, termRows, useJourney, useJourneyRefresh, type Journey, type Line, type Term } from '../journey';
import { useJT } from '../journeyText';
import { EMBASSY, ESSAY, EXTRA, EXTRA_OK, NOTARY, TR_NOTE, TR_STATUS, TRANSLATE, ownField } from '../../shared/ownFields';
import { F } from '../../shared/krflow';
import { SP } from '../../shared/teams';
import { Badge, Callout, Skeleton, useToast } from './ui';
import { AskDialog, ServiceForm, ServiceLine, useChange, type Kind } from './ServiceParts';
import { useOpenRecord, useRefresh, type Rec } from './RecordView';
import { LaterModal, useExtras } from './StudentFlow';

const DEAL_CATS = [5, 7, 9];

export function JourneyBlock({ r }: { r: Rec }) {
  if (r.entityTypeId === 2) {
    if (!DEAL_CATS.includes(r.categoryId)) return null;
    // The Seoul card has its own "not now"
    if (!r.stageId.endsWith(':WON')) return r.categoryId === 9 ? null : <LaterPanel r={r} />;
    return <AfterContract r={r} />;
  }
  return [SP.D4, SP.D2_MN, SP.D2_KR].includes(r.entityTypeId as never) ? <AfterContract r={r} /> : null;
}

// ---------------------------------------------------------------- before the contract
function LaterPanel({ r }: { r: Rec }) {
  const ft = useFT();
  const j = useJT();
  const toast = useToast();
  const refresh = useRefresh(r);
  const qc = useQueryClient();
  const at = LATER[r.categoryId];
  const isLater = r.stageId === at.later, closed = r.stageId === at.failed;
  const ex = useExtras(2, isLater ? r.id : undefined).data;
  const [form, setForm] = useState(false);
  const [busy, setBusy] = useState(false);
  const date = String(r.values[F.RECONTACT_DATE] || ex?.later?.date || '').slice(0, 10);
  const reason = String(r.values[F.RECONTACT_REASON] || ex?.later?.reason || '');
  const done = () => { refresh(); void qc.invalidateQueries({ queryKey: ['extras', 2, r.id] }); void qc.invalidateQueries({ queryKey: ['kr-followups'] }); };
  const revive = async (to?: 'consult') => {
    setBusy(true);
    try { await api.post(`/api/flow/deal/${r.id}/revive`, to ? { to } : {}); toast(to ? ft.restartConsult : ft.revived); done(); }
    catch (e) { toast(errText(e), 'error'); }
    setBusy(false);
  };
  if (!r.canEdit && !isLater) return null;
  const modal = form && <LaterModal r={r} stage={at.later} hint={j.laterDayHint} initial={isLater ? { reason, date } : undefined} onClose={() => setForm(false)} onDone={() => { setForm(false); done(); }} />;
  if (!isLater && !closed) {
    if (/:(LOSE|UC_EZBU1X|UC_LE4YAI)$/.test(r.stageId)) return null; // moved to another team, or stopped for good
    return <div className="jlater"><button className="btn btn-ghost" onClick={() => setForm(true)}><PhoneForwarded size={15} /> {j.notNow}</button>{modal}</div>;
  }
  return (
    <div className="sflow-status sflow-status-wait">
      {isLater && <div className="sflow-status-line"><PhoneForwarded size={18} /><div><b>{date ? ft.laterOn(date) : ft.laterNoDate}</b>{reason && <p className="muted small">{ft.laterReason(reason)}</p>}</div></div>}
      {r.canEdit && (
        <div className="sflow-links">
          <button className="btn btn-primary" disabled={busy} onClick={() => revive()} title={ft.reviveHint}><RotateCcw size={15} /> {ft.revive}</button>
          <button className="btn btn-ghost" disabled={busy} onClick={() => setForm(true)}><CalendarClock size={15} /> {isLater ? ft.changeDate : j.notNow}</button>
          <button className="btn btn-ghost" disabled={busy} onClick={() => revive('consult')}><Undo2 size={14} /> {ft.restartConsult}</button>
        </div>
      )}
      {modal}
    </div>
  );
}

// ---------------------------------------------------------------- after the contract
/** A card like the Seoul card's stages: an icon, a title, a short word on the right, and what is inside when open. */
function Part({ icon, title, status, active, open: first = false, children }: { icon: ReactNode; title: string; status?: ReactNode; active?: boolean; open?: boolean; children: ReactNode }) {
  const [open, setOpen] = useState(first);
  useEffect(() => setOpen(first), [first]);
  return (
    <section className={`scard scard-${active ? 'active' : 'idle'} ${open ? 'scard-open' : ''} jpart`}>
      <button className="scard-head" onClick={() => setOpen(!open)} aria-expanded={open}>
        <span className="scard-n" aria-hidden>{icon}</span><span className="scard-title">{title}</span><span className="scard-status">{status}</span>
        <span className="scard-fold">{open ? <ChevronDown size={18} /> : <ChevronRight size={18} />}</span>
      </button>
      {open && <div className="scard-body">{children}</div>}
    </section>
  );
}

function AfterContract({ r }: { r: Rec }) {
  const j = useJT();
  const { lang } = useT();
  const q = useJourney(r.entityTypeId, r.id);
  const d = q.data;
  if (q.isLoading) return <Skeleton lines={2} height={52} />;
  if (!d) return null; // the card itself says why it can't be read
  const lines = linesAt(r);
  const inKorea = r.entityTypeId === SP.D4 && r.categoryId === 43;
  const follows = lines.now.length + lines.rest.length > 0;
  // Those two have their own line above
  const others = d.services.filter((s) => !follows || (s.kind !== 'app_fee' && s.kind !== 'visa_seoul'));
  const live = others.filter((s) => s.status !== 'cancelled');
  return (
    <div className="sflow-cards jcards">
      {d.fee?.warn && <Callout tone={d.fee.daysLeft <= 0 ? 'danger' : 'warning'} icon={<TriangleAlert size={18} />} title={j.feeYear(d.fee.daysLeft)}>{j.feeYearHint(shortDate(d.fee.contractOn, lang), shortDate(d.fee.until, lang))}</Callout>}
      {inKorea && <TermsPart r={r} d={d} />}
      {follows && <StepPart r={r} d={d} now={lines.now} rest={lines.rest} />}
      <ServicesPart r={r} d={d} list={others} live={live.length} hide={follows ? ['visa_seoul'] : []} />
    </div>
  );
}

/** What this step needs, one line each; the other lines behind a fold. */
function StepPart({ r, d, now, rest }: { r: Rec; d: Journey; now: Line[]; rest: Line[] }) {
  const j = useJT();
  const { lang } = useT();
  const [all, setAll] = useState(false);
  const line = (x: Line) => <LineRow key={x} x={x} r={r} d={d} />;
  return (
    <Part icon={<ListChecks size={15} />} title={now.length ? j.title : j.rest(rest.length)} status={now.length ? j.titleHint : undefined} open={now.length > 0} active={now.length > 0 && d.canEdit}>
      <div className="jlines">
        {now.map(line)}
        {now.length > 0 && rest.length > 0 && <button type="button" className="link-btn" aria-expanded={all} onClick={() => setAll(!all)}>{all ? <ChevronDown size={15} /> : <ChevronRight size={15} />} {all ? j.hide : j.rest(rest.length)}</button>}
        {(all || !now.length) && rest.map(line)}
        {d.fee && !d.fee.warn && (all || !now.length) && <p className="muted small">{j.feeYearLine(shortDate(d.fee.until, lang))}</p>}
      </div>
    </Part>
  );
}

function LineRow({ x, r, d }: { x: Line; r: Rec; d: Journey }) {
  const j = useJT();
  const { lang } = useT();
  const change = useChange();
  const fee = useOrgSetting('fees.seoul_visa', 100_000);
  const [form, setForm] = useState(false);
  const own = (code: string) => d.own[code] || '';
  const save = (fields: Record<string, string>) => change.mutate(() => api.patch(`/api/own/${d.dealId}`, { fields }));
  const mayWrite = d.canEditDeal && !!d.dealId;
  const row = (children: ReactNode, wide = false) => <div className={`jline ${wide ? 'jline-wide' : ''}`}><span className="jline-name">{j.line[x]}</span><div className="jline-body">{children}</div></div>;
  const pick = (code: string, value = own(code), options = ownField(code)!.options!, onPick = (v: string) => save({ [code]: v })) => (mayWrite || (x === 'translate' && !!d.dealId) ? (
    <select aria-label={j.line[x]} className={value ? '' : 'jnone'} disabled={change.isPending} value={value} onChange={(e) => onPick(e.target.value)}>
      {(x !== 'translate' || !value) && <option value="">{j.notSet}</option>}{options.map((o) => <option key={o.id} value={o.id}>{o.name[lang]}</option>)}
    </select>
  ) : <span className={value ? '' : 'muted'}>{options.find((o) => o.id === value)?.name[lang] || j.notSet}</span>);

  if (x === 'translate') {
    const set = (body: { status?: string; note?: string }) => change.mutate(() => api.patch(`/api/translations/${d.dealId}`, body));
    if (!own(TRANSLATE)) return row(mayWrite ? <button className="btn btn-sm" disabled={change.isPending} onClick={() => set({ status: 'waiting' })}>{j.giveTranslate}</button> : <span className="muted">{j.notSet}</span>);
    return row(<>{pick(TR_STATUS, own(TR_STATUS) || 'waiting', TR_STATUSES, (v) => set({ status: v }))}{own(TR_NOTE) && <span className="muted small">{own(TR_NOTE)}</span>}</>);
  }
  if (x === 'parcel') {
    const b = d.batch;
    const day = (s: string) => shortDate(s, lang);
    if (!b) return row(<span className="muted">{j.parcelNone}</span>);
    return row(<span>{b.forwardedOn ? j.parcelDone(day(b.forwardedOn)) : b.receivedOn ? j.parcelSeoul(day(b.receivedOn)) : j.parcelWay(day(b.sentOn))}{b.tracking && <span className="muted small"> · {b.carrier} {b.tracking}</span>}</span>);
  }
  if (x === 'app_fee' || x === 'visa_seoul') {
    const s = d.services.find((y) => y.kind === x && y.status !== 'cancelled');
    const at = { entityTypeId: r.entityTypeId, id: r.id };
    const modal = form && <ServiceForm at={at} s={s} kind={x} rights={d} fee={fee} onClose={() => setForm(false)} />;
    if (!s) return row(<>{d.canEdit ? <button className="btn btn-sm" onClick={() => setForm(true)}><Plus size={14} /> {j.add}</button> : <span className="muted">{j.notSet}</span>}{modal}</>);
    return <><ServiceLine s={s} rights={d} title={j.line[x]} onEdit={() => setForm(true)} />{modal}</>;
  }
  if (x === 'scholar') {
    const code = `OWN_SCHOLAR_${itemSlot(r) || 1}`;
    return row(<OwnText value={own(code)} placeholder={j.scholarPh} disabled={!mayWrite} onSave={(v) => save({ [code]: v })} label={j.line[x]} narrow />);
  }
  if (x === 'extra') {
    const has = !!own(EXTRA);
    return row(<>
      <OwnText value={own(EXTRA)} placeholder={j.extraPh} disabled={!mayWrite} onSave={(v) => save({ [EXTRA]: v, ...(v ? {} : { [EXTRA_OK]: '' }) })} label={j.line[x]} />
      {has && <label className="check"><input type="checkbox" disabled={!mayWrite || change.isPending} checked={!!own(EXTRA_OK)} onChange={(e) => save({ [EXTRA_OK]: e.target.checked ? 'Y' : '' })} /> {j.extraIn}</label>}
    </>, true);
  }
  return row(pick({ essay: ESSAY, notary: NOTARY, embassy: EMBASSY }[x]));
}

/** Text saved when the person leaves the field or presses Enter. */
function OwnText({ value, placeholder, disabled, onSave, label, narrow }: { value: string; placeholder: string; disabled?: boolean; onSave: (v: string) => void; label: string; narrow?: boolean }) {
  const [v, setV] = useState(value);
  useEffect(() => setV(value), [value]);
  if (disabled) return <span className={value ? '' : 'muted'}>{value || '—'}</span>;
  return <input className={narrow ? 'jnarrow' : 'jtext'} aria-label={label} placeholder={placeholder} value={v} maxLength={500} onChange={(e) => setV(e.target.value)}
    onBlur={() => { if (v.trim() !== value) onSave(v.trim()); }} onKeyDown={(e) => { if (e.key === 'Enter') e.currentTarget.blur(); }} />;
}

// ---------------------------------------------------------------- D4 in Korea
function TermsPart({ r, d }: { r: Rec; d: Journey }) {
  const j = useJT();
  const { lang } = useT();
  const open = useOpenRecord();
  const change = useChange();
  const now = termOf(r.stageId);
  const rows = termRows(d.terms, now);
  const [term, setTerm] = useState<Term | null>(null);
  const [ask, setAsk] = useState<'degree' | 'told' | null>(null);
  const [note, setNote] = useState('');
  const last = [...d.terms].reverse().find((t) => t.attendance !== null);
  const low = last && last.level && !last.contactedAt ? last : null;
  const legal = d.limits?.legal ?? 70;
  const name = r.contact?.name || r.title;
  return (
    <Part icon={<GraduationCap size={15} />} title={j.terms} active open status={last ? `${j.term(last.term)}: ${last.attendance}%` : undefined}>
      {low && (
        <Callout tone={low.level === 'warn' ? 'warning' : 'danger'} icon={<TriangleAlert size={18} />} title={j.low(low.term, low.attendance!)}
          action={d.canEdit && <button className="btn btn-sm" onClick={() => setAsk('told')}><Check size={14} /> {j.told}</button>}>
          {low.level === 'warn' ? j.lowWarn : low.level === 'urgent' ? j.lowUrgent(legal) : j.lowLegal(legal)}
        </Callout>
      )}
      <div className="table-wrap"><table className="table jterms">
        <thead><tr><th>{j.terms.split(',')[0]}</th><th className="num">{j.attendance}</th><th>{j.result}</th><th>{j.grade}</th><th /></tr></thead>
        <tbody>{rows.map((t) => (
          <tr key={t.term}>
            <td>{j.term(t.term)} {t.term === now && <Badge tone="brand">{j.nowTerm}</Badge>}</td>
            <td className="num">{t.attendance === null ? <span className="muted">—</span> : <span className={t.level === 'warn' ? 'text-warning' : t.level ? 'text-danger' : ''}>{t.attendance}%</span>}</td>
            <td>{t.passed === null ? <span className="muted">{j.noResult}</span> : t.passed ? j.passed : j.failed}</td>
            <td>{t.grade}{t.contactedAt && <div className="muted small">{j.toldOn(shortDate(t.contactedAt, lang))}</div>}</td>
            <td className="num">{d.canEdit && <button className="btn btn-sm" onClick={() => setTerm(t)}>{t.attendance === null && t.passed === null ? j.fill : j.edit}</button>}</td>
          </tr>))}
        </tbody>
      </table></div>
      <div className="jdegree">
        {d.degreeDeal ? <><span><Check size={15} className="text-success" /> {j.toDegreeHas}</span><button className="btn btn-sm" onClick={() => open({ entityTypeId: 2, id: d.degreeDeal })}>{j.openIt}</button></>
          : d.canEdit && <><button className="btn" onClick={() => setAsk('degree')}><GraduationCap size={16} /> {j.toDegree}</button><span className="muted small">{j.toDegreeHint}</span></>}
      </div>
      <SettingLinks label={j.limits} keys={['times.d4_attendance_warn', 'times.d4_attendance_urgent', 'times.d4_attendance_legal']} />
      {term && <TermForm r={r} t={term} onClose={() => setTerm(null)} />}
      {ask === 'degree' && <AskDialog title={j.toDegree} text={j.toDegreeText(name)} ok={j.toDegreeYes} busy={change.isPending} onClose={() => setAsk(null)}
        onOk={() => change.mutate(() => api.post(`/api/flow/d4/${r.id}/to-d2`), { onSettled: () => setAsk(null) })} />}
      {ask === 'told' && low && <AskDialog title={j.toldTitle} text={j.toldHint} ok={j.told} busy={change.isPending} onClose={() => setAsk(null)}
        onOk={() => change.mutate(() => api.post(`/api/terms/${r.id}/${low.term}/contacted`, { note }), { onSettled: () => setAsk(null) })}>
        <label className="form-row"><span className="form-label">{j.note}</span><textarea rows={3} autoFocus value={note} onChange={(e) => setNote(e.target.value)} /></label></AskDialog>}
    </Part>
  );
}

function TermForm({ r, t, onClose }: { r: Rec; t: Term; onClose: () => void }) {
  const j = useJT();
  const change = useChange(j.saved);
  const [attendance, setAttendance] = useState(t.attendance === null ? '' : String(t.attendance));
  const [passed, setPassed] = useState(t.passed);
  const [grade, setGrade] = useState(t.grade);
  const [note, setNote] = useState(t.note);
  const n = Number(attendance.replace('%', '').replace(',', '.'));
  const bad = attendance.trim() !== '' && (Number.isNaN(n) || n < 0 || n > 100);
  return (
    <AskDialog title={j.term(t.term)} ok={j.save} busy={change.isPending} blocked={bad} onClose={onClose}
      onOk={() => change.mutate(() => api.put(`/api/terms/${r.id}/${t.term}`, { attendance: attendance.trim() ? n : null, passed, grade, note }), { onSuccess: onClose })}>
      <label className="form-row"><span className="form-label">{j.attendance} (%)</span><input inputMode="decimal" autoFocus aria-invalid={bad} value={attendance} onChange={(e) => setAttendance(e.target.value)} /></label>
      <div className="form-row"><span className="form-label">{j.result}</span>
        <div className="chips-pick">{([[null, j.noResult], [true, j.passed], [false, j.failed]] as const).map(([v, label]) => <button key={label} type="button" aria-pressed={passed === v} className={`choice-btn ${passed === v ? 'on' : ''}`} onClick={() => setPassed(v)}>{label}</button>)}</div>
        {t.term < 8 && t.term === termOf(r.stageId) && <span className="muted small">{j.passHint}</span>}
      </div>
      <label className="form-row"><span className="form-label">{j.grade}</span><input value={grade} onChange={(e) => setGrade(e.target.value)} /></label>
      <label className="form-row"><span className="form-label">{j.note}</span><textarea rows={2} value={note} onChange={(e) => setNote(e.target.value)} /></label>
    </AskDialog>
  );
}

// ---------------------------------------------------------------- extra services
function ServicesPart({ r, d, list, live, hide }: { r: Rec; d: Journey; list: Journey['services']; live: number; hide: Kind[] }) {
  const j = useJT();
  const fee = useOrgSetting('fees.seoul_visa', 100_000);
  const refresh = useJourneyRefresh();
  const [form, setForm] = useState<{ s?: Journey['services'][number] } | null>(null);
  const kinds: Kind[] = (['pickup', 'flight', 'course', 'refund', 'visa_seoul', 'other'] as Kind[]).filter((k) => !hide.includes(k));
  if (!d.canEdit && !list.length) return null;
  return (
    <Part icon={<HandHeart size={15} />} title={j.services} status={live ? <span className="count">{live}</span> : undefined} open={live > 0}>
      {list.length ? <div className="jlines">{list.map((s) => <ServiceLine key={s.id} s={s} rights={{ ...d, canEdit: d.canEdit }} onEdit={() => setForm({ s })} />)}</div> : <p className="muted small">{j.servicesNone}</p>}
      {d.canEdit && <div><button className="btn btn-sm" onClick={() => setForm({})}><Plus size={14} /> {j.add}</button></div>}
      {form && <ServiceForm at={{ entityTypeId: r.entityTypeId, id: r.id }} s={form.s} kinds={kinds} rights={d} fee={fee} d4={r.entityTypeId === SP.D4 || r.categoryId === 5} onClose={() => { setForm(null); refresh(); }} />}
    </Part>
  );
}
