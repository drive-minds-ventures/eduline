// The D2 Korea student card. Instead of one long form, the student's work is split by stage:
//
//   ① Deal:  [1 Зөвлөгөө]  [2 Гэрээ]      — the current one is green and open, the others grey and folded
//   ② SPA:   one long card per university, its steps as capsules, the current one green
//
// Bitrix24 stays the source of truth: every button is a stage move or a field change through the API, and robots
// still send the e-mails. What Bitrix24 has no field for (exam step, extra documents, admissions details, an unpaid
// fee reminder) is kept by the dashboard (backend/internal/modules/crm/flow.go).
import { admissionAdditions } from '../admissionAnswers';
import type { AdvisorForm } from '@eduline/api';
import { useAppLink, useStudentDocs, openStudentDoc } from './AppPanel';
import { ContractInfo, useContractInfo } from './ContractInfo';
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { useQueries, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  Check, ChevronDown, ChevronRight, ArrowRight, MessageSquareText, CircleCheck, Clock, Copy, ExternalLink, FileCheck2, ClipboardList,
  GripVertical, ArrowLeft, Eye, EyeOff, ListOrdered, X, Plus, Lock, TriangleAlert, Wallet, Send, Play, ThumbsUp, ThumbsDown, PhoneForwarded,
  FlaskConical, Undo2, RotateCcw, Shuffle, Ban, CalendarClock, PackageCheck, Split, Paperclip, Smartphone, Upload, FolderOpen,
} from 'lucide-react';
import { api, ApiError, qs } from '../api';
import { isStageChanged, moveProblem, moveRecord } from '../moves';
import { Link } from 'react-router';
import type { FsIndexListing } from '@eduline/api';
import { goPath } from '../backend';
import { useFT } from '../flowText';
import { useFin } from '../financeText';
import { PAY_METHODS } from '../finance';
import { todayIn } from '../../shared/dates';
import { useT } from '../i18n';
import { usePortal, fieldDef, stageInfo, useLocalState, daysSince, type Me } from '../lib';
import { useTask, isWaitStage } from '../taskText';
import { turnOf } from '../../shared/turns';
import { Badge, Callout, Modal, Popover, Progress, Segmented, Skeleton, useToast, useMode } from './ui';
import { FieldInput, FieldLabel, FieldValue, useSuggestions } from './Field';
import { EditableField, Choices, choiceLayout, useRefresh, useOpenRecord, type Rec } from './RecordView';
import { SignedInApp, type AppContract } from './SignedInApp';
import {
  KR, KR_SPA, F, CONSULT_SECTION, CONTRACT_FIELDS, dealPhase, enumId, stepsFor, currentStep, schoolKey, cleanPrefs, DEFAULT_PREFS,
  MOVABLE, SKIPPABLE, EXAM, KR_STEPS, MATERIAL_SECTIONS, MATERIALS_DONE, FILES_FIELD, SCHOOL_FIELD, OTHER_NAME, isKrItem, appDocLine,
  ITEM, ONLINE_DONE, MN_DOCS_SENT, beforeSubmit, isOpen27, needsDecision,
  type Step, type StepPrefs, type CustomMaterial,
} from '../../shared/krflow';
import { ADMISSIONS, type AdmissionsField } from '../../shared/admissions';
import { RegistrationInfo, dateTimeInput } from './RegistrationInfo';
import { canConfirmFeeOn as mayConfirmFee, isManager, sensitiveGroupsFor } from '../../shared/perms';
import { isEmpty, pipelineOf } from '../../shared/portal';
import { isHiddenField } from '../../shared/fieldmeta';
import { nice } from '../../shared/text';

// ---------------------------------------------------------------- data
interface Extras {
  appContract?: AppContract;
  exam?: { fromStage?: string };
  materials?: Record<string, boolean>;
  admissions?: Record<string, string> & { _by?: string; _at?: string };
  fee?: { deferred?: boolean; note?: string; due?: string | null; since?: string; amount?: number; paidAt?: string; paidBy?: string };
  later?: { reason?: string; date?: string | null; revivedAt?: string };
  replan?: { kind?: 'swap' | 'cancel' | 'reapply'; reason?: string; at?: string };
}
interface SchoolPrefs { steps: StepPrefs; custom: boolean; materials: CustomMaterial[]; by: string | null; at: string | null }

export const useExtras = (et: number, id: number | undefined) =>
  useQuery({ queryKey: ['extras', et, id], enabled: !!id, queryFn: () => api.get<Extras>(`/api/flow/extras/${et}/${id}`) });
const useSchool = (key: string | null) =>
  useQuery({ queryKey: ['school', key], enabled: !!key, staleTime: 5 * 60_000, queryFn: () => api.get<SchoolPrefs>(`/api/flow/school/${encodeURIComponent(key!)}`) });

function useInvalidate() {
  const qc = useQueryClient();
  return (...keys: unknown[][]) => {
    for (const k of keys) qc.invalidateQueries({ queryKey: k });
    qc.invalidateQueries({ queryKey: ['records'] }); qc.invalidateQueries({ queryKey: ['mywork'] });
  };
}

const errText = (e: unknown) => (e instanceof ApiError ? e.message : (e as Error).message);
// The Seoul flow's dates (contract confirmed, fee paid) are Seoul days, not UTC ones.
const today = () => todayIn('Asia/Seoul');

// ---------------------------------------------------------------- shared pieces
type CardState = 'active' | 'idle' | 'done';

function StageCard({ n, title, state, status, open, onToggle, action, children }: {
  n: number; title: string; state: CardState; status?: ReactNode; open: boolean; onToggle: () => void; action?: ReactNode; children: ReactNode;
}) {
  const ft = useFT();
  return (
    <section className={`scard scard-${state} ${open ? 'scard-open' : ''}`}>
      <button className="scard-head" onClick={onToggle} aria-expanded={open}>
        <span className="scard-n" aria-hidden>{state === 'done' ? <Check size={15} strokeWidth={3} /> : n}</span>
        <span className="scard-title">{title}</span>
        <span className="scard-status">{status ?? (state === 'active' ? ft.stepNow : state === 'done' ? ft.stepDone : null)}</span>
        <span className="scard-fold">{open ? <ChevronDown size={18} /> : <ChevronRight size={18} />}<span className="sr-only">{open ? ft.fold : ft.unfold}</span></span>
      </button>
      {action && <div className="scard-action">{action}</div>}
      {open && <div className="scard-body">{children}</div>}
    </section>
  );
}

/** Field rows that edit in place: click a value to change it. */
function FieldRows({ r, codes }: { r: Rec; codes: string[] }) {
  if (!codes.length) return null;
  return (
    <dl className="kv sflow-kv">
      {codes.map((code) => <div key={code} className="kv-row"><dt><FieldLabel et={r.entityTypeId} code={code} /></dt><dd><EditableField r={r} code={code} /></dd></div>)}
    </dl>
  );
}

function Confirm({ title, children, okLabel, onOk, onCancel, busy, danger }: { title: string; children?: ReactNode; okLabel: string; onOk: () => void; onCancel: () => void; busy?: boolean; danger?: boolean }) {
  const { t } = useT();
  return (
    <Modal title={title} onClose={onCancel} size="sm"
      footer={<><button className="btn" onClick={onCancel}>{t.cancel}</button><button className={`btn ${danger ? 'btn-danger' : 'btn-primary'}`} disabled={busy} onClick={onOk}>{okLabel}</button></>}>
      {children}
    </Modal>
  );
}

// ---------------------------------------------------------------- ① the deal: consultation and contract
export function KrDealFlow({ r, me }: { r: Rec; me: Me }) {
  const ft = useFT();
  const phase = dealPhase(r.stageId);
  const ex = useExtras(2, r.id).data;
  const [showDeal, setShowDeal] = useState(false);
  const cards = (
    <div className="sflow-cards">
      <ConsultCard r={r} phase={phase} ex={ex} />
      <ContractCard r={r} me={me} phase={phase} ex={ex} />
    </div>
  );
  const spa = <KrSpaSection r={r} me={me} ex={ex} />;
  return (
    <div className="sflow">
      {phase === 'done' && spa}
      {phase === 'done' ? (
        <section className="sflow-done">
          <button className="sflow-done-head" onClick={() => setShowDeal(!showDeal)} aria-expanded={showDeal}>
            <CircleCheck size={18} className="text-success" />
            <span><b>{ft.dealDone}</b><span className="muted small"> · {ft.dealDoneHint}</span></span>
            {ex?.fee?.deferred && <Badge tone="danger"><Wallet size={12} /> {ft.unpaid}</Badge>}
            {showDeal ? <ChevronDown size={18} /> : <ChevronRight size={18} />}
          </button>
          {showDeal && cards}
        </section>
      ) : cards}
      {phase !== 'done' && spa}
    </div>
  );
}

function ConsultCard({ r, phase, ex }: { r: Rec; phase: ReturnType<typeof dealPhase>; ex?: Extras }) {
  const ft = useFT();
  const { t } = useT();
  const portal = usePortal().data;
  const toast = useToast();
  const refresh = useRefresh(r);
  const invalidate = useInvalidate();
  const state: CardState = phase === 'consult' ? 'active' : phase === 'start' || phase === 'later' || phase === 'failed' ? 'idle' : 'done';
  const [open, setOpen] = useState(state === 'active');
  useEffect(() => setOpen(state === 'active'), [state]);
  const [busy, setBusy] = useState(false);
  const [later, setLater] = useState(false);
  const defs = portal?.fields['2'] || {};
  const fields = useMemo(() => r.card.filter((s) => CONSULT_SECTION.test(s.title)).flatMap((s) => s.fields)
    .filter((c) => c in r.values && !r.hidden.includes(c) && !isHiddenField(defs[c]) && c !== F.COMMENT && c !== 'ASSIGNED_BY_ID' && defs[c]?.type !== 'file'), [r, defs]);
  const move = async (stageId: string) => {
    setBusy(true);
    try { await moveRecord(r, r.stageId, stageId); toast(stageInfo(portal, stageId).name); refresh(); }
    catch (e) { toast(moveProblem(e, portal, t), 'error'); if (isStageChanged(e)) refresh(); }
    setBusy(false);
  };

  let action: ReactNode = null;
  if (r.canEdit && phase === 'start') {
    action = (
      <div className="scard-cta">
        <button className="btn btn-primary btn-lg btn-glow" disabled={busy} onClick={() => move(KR.CONSULT)}><Play size={16} /> {ft.startConsult}</button>
        <span className="muted small">{ft.startConsultHint}</span>
      </div>
    );
  } else if (r.canEdit && phase === 'consult') {
    action = (
      <div className="scard-decide">
        <div><b>{ft.canServe}</b><p className="muted small">{ft.canServeHint}</p></div>
        <div className="scard-decide-btns">
          <button className="btn btn-success btn-lg" disabled={busy} onClick={() => move(KR.POSSIBLE)}><ThumbsUp size={16} /> {ft.yesPossible}</button>
          <button className="btn btn-lg" disabled={busy} onClick={() => setLater(true)}><ThumbsDown size={16} /> {ft.noLater}</button>
        </div>
      </div>
    );
  } else if (phase === 'later') {
    const date = String(r.values[F.RECONTACT_DATE] || ex?.later?.date || '').slice(0, 10);
    const reason = String(r.values[F.RECONTACT_REASON] || ex?.later?.reason || '');
    const revive = async (to?: 'consult') => {
      setBusy(true);
      try { await api.post(`/api/flow/deal/${r.id}/revive`, to ? { to } : {}); toast(to ? ft.restartConsult : ft.revived); refresh(); invalidate(['extras', 2, r.id], ['kr-followups']); }
      catch (e) { toast(errText(e), 'error'); }
      setBusy(false);
    };
    action = (
      <div className="sflow-status sflow-status-wait">
        <div className="sflow-status-line"><PhoneForwarded size={18} />
          <div><b>{date ? ft.laterOn(date) : ft.laterNoDate}</b>{reason && <p className="muted small">{ft.laterReason(reason)}</p>}</div></div>
        {r.canEdit && (
          <div className="sflow-links">
            <button className="btn btn-primary" disabled={busy} onClick={() => revive()} title={ft.reviveHint}><RotateCcw size={15} /> {ft.revive}</button>
            <button className="btn btn-ghost" disabled={busy} onClick={() => setLater(true)}><CalendarClock size={15} /> {ft.changeDate}</button>
            <button className="btn btn-ghost" disabled={busy} onClick={() => revive('consult')}><Undo2 size={14} /> {ft.restartConsult}</button>
          </div>
        )}
      </div>
    );
  }
  const status = phase === 'later' ? <Badge tone="warning">{ft.laterNow}</Badge>
    : phase === 'failed' ? <Badge tone="danger">{ft.failed}</Badge>
      : state === 'done' ? <Badge tone="success"><Check size={12} /> {ft.possibleDone}</Badge> : undefined;
  return (
    <>
      <StageCard n={1} title={ft.consultCard} state={state} status={status} open={open} onToggle={() => setOpen(!open)} action={action}>
        <div className="sflow-comment">
          <div className="sflow-comment-head"><MessageSquareText size={16} /> <b>{ft.consultComment}</b> <span className="muted small">{ft.consultCommentHint}</span></div>
          <EditableField r={r} code={F.COMMENT} />
        </div>
        <FieldRows r={r} codes={fields} />
        {phase === 'contract' && <p className="muted small"><Clock size={13} /> {ft.followUp}</p>}
      </StageCard>
      {later && <LaterModal r={r} initial={phase === 'later' ? { reason: String(r.values[F.RECONTACT_REASON] || ex?.later?.reason || ''), date: String(r.values[F.RECONTACT_DATE] || ex?.later?.date || '').slice(0, 10) } : undefined}
        onClose={() => setLater(false)} onDone={() => { setLater(false); refresh(); invalidate(['extras', 2, r.id], ['kr-followups']); }} />}
    </>
  );
}

const plusMonths = (n: number) => { const d = new Date(); d.setMonth(d.getMonth() + n); return d.toISOString().slice(0, 10); };

/** The date to get back in touch: three quick picks, or any date. */
function RecontactDate({ value, onChange, hint }: { value: string; onChange: (v: string) => void; hint?: string }) {
  const ft = useFT();
  return (
    <div className="form-row">
      <span className="form-label">{ft.laterDate}</span>
      <div className="chips-pick">
        {[1, 3, 6].map((n) => <button key={n} type="button" className={`choice-btn ${value === plusMonths(n) ? 'on' : ''}`} onClick={() => onChange(plusMonths(n))}>{ft.inMonths(n)}</button>)}
        <input type="date" aria-label={ft.laterDate} value={value} min={today()} onChange={(e) => onChange(e.target.value)} />
      </div>
      <span className="muted small">{hint || ft.laterDateHint}</span>
    </div>
  );
}

export function LaterModal({ r, onClose, onDone, initial, path = 'later', extra = {}, title, stage = KR.LATER, hint }: {
  r: Rec; onClose: () => void; onDone: () => void; initial?: { reason: string; date: string };
  /** The pipeline's contact-later stage, and what happens on the date there. Seoul's when left out. */
  stage?: string; hint?: string;
  /** The same form also cancels a contract "for now": /cancel with outcome "later". */
  path?: string; extra?: Record<string, unknown>; title?: string;
}) {
  const ft = useFT();
  const { t } = useT();
  const portal = usePortal().data;
  const toast = useToast();
  const [reason, setReason] = useState(initial?.reason || '');
  const [date, setDate] = useState(initial?.date || plusMonths(3));
  const [draft, setDraft] = useState<Record<string, unknown>>({});
  const [busy, setBusy] = useState(false);
  const typeOf = (c: string) => fieldDef(portal, 2, c)?.type;
  const req = (r.required[stage] || []).filter((c) => isEmpty(r.values[c], typeOf(c)));
  const suggestions = useSuggestions(Object.fromEntries(req.map((c) => [c, fieldDef(portal, 2, c)])));
  useEffect(() => { if (Object.keys(suggestions).length) setDraft((d) => ({ ...suggestions, ...d })); }, [JSON.stringify(suggestions)]); // eslint-disable-line react-hooks/exhaustive-deps
  const still = req.filter((c) => isEmpty(draft[c], typeOf(c)));
  const submit = async () => {
    setBusy(true);
    // The reasons Bitrix24 already has a list for are also set there, so reports can count them
    const enumHit = fieldDef(portal, 2, F.NO_REASON)?.items?.find((i) => reason.toLowerCase().includes(i.value.toLowerCase().slice(0, 12)));
    try {
      await api.post(`/api/flow/deal/${r.id}/${path}`, { ...extra, reason, date, fields: { ...draft, ...(enumHit && F.NO_REASON in r.values ? { [F.NO_REASON]: enumHit.id } : {}) } });
      onDone();
    } catch (e) { toast(errText(e), 'error'); setBusy(false); }
  };
  return (
    <Modal title={title || ft.laterTitle} onClose={onClose} size="md"
      footer={<><button className="btn" onClick={onClose}>{t.cancel}</button><button className="btn btn-primary" disabled={busy || !reason.trim() || !date || still.length > 0} onClick={submit}>{ft.moveLater}</button></>}>
      <div className="stack">
        <p className="muted">{ft.laterHint}</p>
        <div className="chips-pick">
          {ft.laterQuick.map((q) => <button key={q} type="button" className={`choice-btn ${reason === q ? 'on' : ''}`} onClick={() => setReason(q)}>{q}</button>)}
        </div>
        <label className="form-row"><span className="form-label">{ft.reasonLabel}</span>
          <textarea rows={3} value={reason} onChange={(e) => setReason(e.target.value)} autoFocus /></label>
        <RecontactDate value={date} onChange={setDate} hint={hint} />
        {req.length > 0 && (
          <div className="stack">
            <span className="muted small">{ft.alsoNeeded}</span>
            {req.map((code) => (
              <label key={code} className="form-row"><span className="form-label"><FieldLabel et={2} code={code} /></span>
                <FieldInput def={fieldDef(portal, 2, code)!} at={{ et: 2, code, category: r.categoryId }} value={draft[code]} onChange={(v) => setDraft({ ...draft, [code]: v })} /></label>
            ))}
          </div>
        )}
      </div>
    </Modal>
  );
}

function ContractCard({ r, me, phase, ex }: { r: Rec; me: Me; phase: ReturnType<typeof dealPhase>; ex?: Extras }) {
  const ft = useFT();
  const fin = useFin();
  const { t, lang } = useT();
  const portal = usePortal().data;
  const toast = useToast();
  const refresh = useRefresh(r);
  const invalidate = useInvalidate();
  const state: CardState = ['contract', 'waitStudent', 'waitFee'].includes(phase) ? 'active' : phase === 'done' ? 'done' : 'idle';
  const [open, setOpen] = useState(phase === 'contract');
  useEffect(() => setOpen(phase === 'contract'), [phase]);
  const [ask, setAsk] = useState<null | 'send' | 'defer' | 'paid' | 'paper'>(null);
  const [askedAt, setAskedAt] = useState(r.stageId); // the stage when "send" was asked; the card may reload under the question
  const [pay, setPay] = useState({ amount: '', method: 'bank', reference: '' });
  const [busy, setBusy] = useState(false);
  const layout = useMemo(() => choiceLayout(r, portal), [r, portal]);
  const typeOf = (c: string) => fieldDef(portal, 2, c)?.type;
  const extra = [F.PROGRAM, ...CONTRACT_FIELDS].filter((c, i, a) => a.indexOf(c) === i && c in r.values && !layout.intake.includes(c) && !r.hidden.includes(c));
  const missing = (r.required[KR.CONTRACT] || []).filter((c) => isEmpty(r.values[c], typeOf(c)));
  const info = useContractInfo(2, r.id, phase === 'contract' ? KR.CONTRACT : undefined);
  const left = missing.length + (info.left ?? 0);
  const confirmed = !!r.values[F.CONFIRM_STATUS] && String(r.values[F.CONFIRM_STATUS]) === enumId(portal, 2, F.CONFIRM_STATUS, /^тийм/i);
  const declined = !!r.values[F.CONFIRM_STATUS] && String(r.values[F.CONFIRM_STATUS]) === enumId(portal, 2, F.CONFIRM_STATUS, /цуцал/i);
  const confirmedAt = String(r.values[F.CONFIRMED_AT] || '').slice(0, 10);
  const amount = Number(r.values[F.AMOUNT]) || 0;
  const canConfirmFee = mayConfirmFee(me.persona, r);
  const email = r.contact?.emails[0];
  // Signed in the app counts as confirmed (backend: crm/confirm_signed.go); the stage follows on its own a little later.
  const signedInApp = ex?.appContract?.status === 'signed';
  const waitingLine = !signedInApp && !confirmed;
  const link = String(r.values[F.CONFIRM_LINK] || '');
  const file = String(r.values[F.CONTRACT_FILE] || '');
  const fmtMoney = (n: number) => `₩${n.toLocaleString(lang === 'ko' ? 'ko-KR' : 'en-US')}`;

  const run = async (fn: () => Promise<unknown>, ok?: string) => {
    setBusy(true);
    try { await fn(); if (ok) toast(ok); setAsk(null); refresh(); invalidate(['extras', 2, r.id]); }
    catch (e) { toast(moveProblem(e, portal, t), 'error'); if (isStageChanged(e)) { setAsk(null); refresh(); } }
    setBusy(false);
  };
  const copy = (v: string) => navigator.clipboard?.writeText(v).then(() => toast(t.copied));

  // A contract signed on paper, or a student who can't open the link: a manager records it and the work goes on
  const onPaper = r.canEdit && isManager(me.persona)
    && <button className="link-btn" disabled={busy} title={ft.onPaperHint} onClick={() => { setAskedAt(r.stageId); setAsk('paper'); }}>{ft.onPaper}</button>;
  let action: ReactNode = null;
  if (phase === 'contract' && r.canEdit) {
    action = (
      <div className="scard-cta">
        {declined && <Callout tone="danger" title={ft.declined}>{ft.declinedHint}</Callout>}
        {ex?.replan?.kind && ex.replan.kind !== 'cancel' && (
          <Callout tone="info" icon={<Shuffle size={18} />} title={`${ft.replanned[ex.replan.kind]} · ${ex.replan.at || ''}`}>{ex.replan.reason || ft.appliedAgain}</Callout>
        )}
        <ContractInfo id={r.id} state={info} />
        <button className="btn btn-primary btn-lg btn-glow" disabled={busy || missing.length > 0 || info.left !== 0 || info.blocked} onClick={() => { setAskedAt(r.stageId); setAsk('send'); }}><Send size={16} /> {ft.sendContract}</button>
        <span className={`small ${left ? 'text-warning' : 'muted'}`}>{left ? ft.contractMissing(left) : ft.sendContractHint}</span>
        {missing.length > 0 && <div className="sflow-missing">{missing.map((c) => <span key={c} className="badge badge-warning">{fieldDef(portal, 2, c)?.label || c}</span>)}</div>}
        {onPaper}
      </div>
    );
  } else if (phase === 'waitStudent') {
    action = (
      <div className={`sflow-status ${ex?.appContract ? '' : waitingLine ? 'sflow-status-wait' : 'sflow-status-fee'}`}>
        {waitingLine && !ex?.appContract && <div className="sflow-status-line"><Clock size={18} /><div><b>{ft.waitStudent}</b><p className="muted small">{ft.waitStudentHint}</p></div></div>}
        {confirmed && !ex?.appContract && <div className="sflow-status-line"><CircleCheck size={18} className="text-success" /><b>{confirmedAt ? ft.confirmedOn(confirmedAt) : ft.confirmed}</b></div>}
        <SignedInApp r={r} />
        <div className="sflow-links">
          {signedInApp && !confirmed && r.canEdit && ( // signed before a signature counted, or our note to Bitrix24 is late
            <button className="btn btn-sm" disabled={busy} onClick={() => run(() => api.patch(`/api/record/2/${r.id}`, {
              fields: { [F.CONFIRM_STATUS]: enumId(portal, 2, F.CONFIRM_STATUS, /^тийм/i), [F.CONFIRMED_AT]: today() },
            }), ft.confirmed)}><Check size={14} /> {ft.markConfirmed}</button>
          )}
          {link && <><a className="btn btn-sm" href={link} target="_blank" rel="noreferrer noopener"><ExternalLink size={14} /> {ft.confirmLink}</a>
            <button className="btn btn-sm btn-ghost" onClick={() => copy(link)}><Copy size={14} /> {ft.copyLink}</button></>}
          {file && <a className="btn btn-sm" href={file} target="_blank" rel="noreferrer noopener"><FileCheck2 size={14} /> {ft.contractFile}</a>}
          {(me.config.demo || r.isTest) && r.canEdit && (
            <button className="btn btn-sm btn-ghost" disabled={busy} onClick={() => run(() => moveRecord(r, r.stageId, KR.FEE,
              { [F.CONFIRM_STATUS]: enumId(portal, 2, F.CONFIRM_STATUS, /^тийм/i), [F.CONFIRMED_AT]: today() }))}><FlaskConical size={14} /> {ft.demoConfirm}</button>
          )}
          {onPaper}
        </div>
      </div>
    );
  } else if (phase === 'waitFee') {
    action = (
      <div className="sflow-status sflow-status-fee">
        <div className="sflow-status-line"><CircleCheck size={18} className="text-success" /><b>{confirmedAt ? ft.confirmedOn(confirmedAt) : ft.confirmed}</b></div>
        <div className="sflow-status-line"><Wallet size={18} /><div><b>{ft.waitFee}</b> · <span className="tnum">{amount ? fmtMoney(amount) : ft.freeFee}</span>
          {!canConfirmFee && <p className="muted small">{ft.feeOnlyAccounting}</p>}</div></div>
        <div className="sflow-links">
          {canConfirmFee && <button className="btn btn-primary" disabled={busy} onClick={() => setAsk('paid')}><Check size={15} /> {ft.confirmFee}</button>}
          {r.canEdit && me.persona.role !== 'accountant' && <button className="btn btn-ghost" disabled={busy} onClick={() => setAsk('defer')}>{ft.continueUnpaid} <ArrowRight size={14} /></button>}
        </div>
      </div>
    );
  } else if (phase === 'done') {
    action = ex?.fee?.deferred ? (
      <Callout tone="danger" icon={<Wallet size={18} />} title={ft.unpaid}
        action={canConfirmFee && <button className="btn btn-sm btn-primary" disabled={busy} onClick={() => setAsk('paid')}><Check size={14} /> {ft.markPaid}</button>}>
        {ft.unpaidSince(ex.fee.since || '', ex.fee.due)}{ex.fee.note ? ` · ${ex.fee.note}` : ''}
      </Callout>
    ) : null;
  }
  const status = phase === 'waitStudent' ? (waitingLine ? <Badge tone="warning"><Clock size={12} /> {ft.waitStudent}</Badge> : <Badge tone="success"><Check size={12} /> {ft.confirmed}</Badge>)
    : phase === 'waitFee' ? <Badge tone="warning"><Wallet size={12} /> {ft.waitFee}</Badge>
      : phase === 'done' ? (ex?.fee?.deferred ? <Badge tone="danger">{ft.unpaid}</Badge> : <Badge tone="success"><Check size={12} /> {confirmed && confirmedAt ? ft.confirmedOn(confirmedAt) : ft.confirmed}</Badge>)
        : undefined;
  return (
    <>
      <StageCard n={2} title={ft.contractCard} state={state} status={status} open={open} onToggle={() => setOpen(!open)}
        action={phase === 'waitStudent' || !ex?.appContract ? action : <>{action}<SignedInApp r={r} /></>}>
        {layout.slots.size > 0 && <Choices r={r} slots={layout.slots} intake={layout.intake} />}
        <FieldRows r={r} codes={extra} />
        {phase !== 'contract' && phase !== 'start' && phase !== 'consult' && (
          <FieldRows r={r} codes={[F.CONFIRM_STATUS, F.CONFIRMED_AT, F.FEE_DATE].filter((c) => c in r.values && !isEmpty(r.values[c], typeOf(c)))} />
        )}
      </StageCard>
      {ask === 'send' && (
        <Confirm title={ft.sendContract} okLabel={ft.sendContract} busy={busy || !email} onCancel={() => setAsk(null)}
          onOk={() => run(() => moveRecord(r, askedAt, KR.CONTRACT), ft.waitStudent)}>
          <div className="stack">
            <p>{email ? ft.sendContractTo(email) : ft.noEmail}</p>
            <Callout tone="warning">{t.robotsWarn}</Callout>
          </div>
        </Confirm>
      )}
      {ask === 'paper' && (
        <Confirm title={ft.onPaper} okLabel={ft.onPaperYes} busy={busy} onCancel={() => setAsk(null)}
          onOk={() => run(() => moveRecord(r, askedAt, KR.FEE,
            { [F.CONFIRM_STATUS]: enumId(portal, 2, F.CONFIRM_STATUS, /^тийм/i), [F.CONFIRMED_AT]: today() }), ft.waitFee)}>
          <p>{ft.onPaperHint}</p>
        </Confirm>
      )}
      {ask === 'paid' && (
        <Confirm title={ft.confirmFee} okLabel={ft.confirmFee} busy={busy} onCancel={() => setAsk(null)}
          onOk={() => run(async () => {
            const res = await api.post<{ emailSent: boolean | null }>(`/api/flow/deal/${r.id}/fee-paid`, {
              date: today(), amount: pay.amount === '' ? amount : Number(pay.amount), method: pay.method, reference: pay.reference,
            });
            if (res.emailSent === false) toast(ft.emailNotSent, 'error');
          }, ft.feePaidOn(today()))}>
          <div className="stack">
            <p>{ft.feeAmount}: <b className="tnum">{amount ? fmtMoney(amount) : ft.freeFee}</b></p>
            {amount > 0 && (
              <div className="form-grid">
                <label className="form-row"><span className="form-label">{ft.feeReceived}</span>
                  <input type="number" min={0} value={pay.amount === '' ? String(amount) : pay.amount} onChange={(e) => setPay({ ...pay, amount: e.target.value })} /></label>
                <label className="form-row"><span className="form-label">{fin.payMethod}</span>
                  <select value={pay.method} onChange={(e) => setPay({ ...pay, method: e.target.value })}>
                    {PAY_METHODS.filter(Boolean).map((m) => <option key={m} value={m}>{fin.pm[m]}</option>)}</select></label>
                <label className="form-row"><span className="form-label">{fin.payRef}</span>
                  <input value={pay.reference} onChange={(e) => setPay({ ...pay, reference: e.target.value })} /></label>
              </div>
            )}
            {amount > 0 && <p className="muted small">{fin.payMethodHint}</p>}
          </div>
        </Confirm>
      )}
      {ask === 'defer' && <DeferModal busy={busy} onCancel={() => setAsk(null)} onOk={(note, due) => run(() => api.post(`/api/flow/deal/${r.id}/defer-fee`, { note, due }), ft.unpaid)} />}
    </>
  );
}

function DeferModal({ onOk, onCancel, busy }: { onOk: (note: string, due: string) => void; onCancel: () => void; busy: boolean }) {
  const ft = useFT();
  const { t } = useT();
  const [note, setNote] = useState('');
  const [due, setDue] = useState('');
  return (
    <Modal title={ft.continueUnpaidTitle} onClose={onCancel} size="md"
      footer={<><button className="btn" onClick={onCancel}>{t.cancel}</button><button className="btn btn-primary" disabled={busy || !note.trim()} onClick={() => onOk(note, due)}>{ft.continueBtn}</button></>}>
      <div className="stack">
        <p>{ft.continueUnpaidHint}</p>
        <label className="form-row"><span className="form-label">{ft.agreement}</span><textarea rows={3} value={note} onChange={(e) => setNote(e.target.value)} autoFocus /></label>
        <label className="form-row"><span className="form-label">{ft.payBy}</span><input type="date" value={due} onChange={(e) => setDue(e.target.value)} /></label>
        <Callout tone="warning" icon={<TriangleAlert size={18} />}>{ft.continueUnpaidWarn}</Callout>
      </div>
    </Modal>
  );
}

/** A red "unpaid" tag for the record header, on the deal and on its university items. */
export function UnpaidTag({ dealId, stageId }: { dealId?: number; stageId?: string }) {
  const ft = useFT();
  const ex = useExtras(2, stageId === KR.WON ? dealId : undefined).data;
  if (stageId !== KR.WON || !ex?.fee?.deferred) return null;
  return <Badge tone="danger" title={ex.fee.note}><Wallet size={12} /> {ft.unpaid}</Badge>;
}

// ---------------------------------------------------------------- ② university items
interface Kid { entityTypeId: number; id: number; title: string; stageId: string; categoryId: number }

function KrSpaSection({ r, me, ex }: { r: Rec; me: Me; ex?: Extras }) {
  const ft = useFT();
  const portal = usePortal().data;
  const open = useOpenRecord();
  const kids: Kid[] = r.children.filter((c) => c.entityTypeId === KR_SPA.ET);
  const cats = [KR_SPA.KR, KR_SPA.MN].filter((cat) => kids.some((k) => k.categoryId === cat));
  const [pref, setPref] = useLocalState<number>('et_kr_spa_view', KR_SPA.KR);
  const view = cats.includes(pref as 27 | 33) ? pref : cats[0];
  const items = kids.filter((k) => k.categoryId === view);
  const live = (k: Kid) => stageInfo(portal, k.stageId).stage?.semantics === 'process';
  const [unfolded, setUnfolded] = useState<number | null | undefined>(undefined);
  const openId = unfolded === undefined ? (items.find(live) || items[0])?.id ?? null : unfolded;
  const others = kids.filter((k) => k.categoryId !== KR_SPA.KR && k.categoryId !== KR_SPA.MN);
  const [plan, setPlan] = useState(false);
  const [notNow, setNotNow] = useState(false);
  const [busy, setBusy] = useState(false);
  const toast = useToast();
  const refresh = useRefresh(r);
  const invalidate = useInvalidate();
  const decision = r.stageId === KR.WON ? needsDecision(kids) : null;
  // Plans can change once the contract is confirmed and while some school is still going
  const canReplan = r.canEdit && r.stageId === KR.WON && !decision && kids.some((k) => k.categoryId === KR_SPA.KR && isOpen27(k.stageId));
  if (dealPhase(r.stageId) !== 'done' && !kids.length) return null;
  const applyAgain = async () => {
    setBusy(true);
    try { await api.post(`/api/flow/deal/${r.id}/reapply`, {}); toast(ft.appliedAgain); refresh(); invalidate(['extras', 2, r.id], ['kr-followups']); }
    catch (e) { toast(errText(e), 'error'); }
    setBusy(false);
  };
  return (
    <section className="spa-section">
      <header className="spa-head">
        <h2>{ft.spaSection}</h2>
        {cats.length > 1 && (
          <Segmented size="sm" value={String(view)} onChange={(v) => setPref(Number(v))}
            options={cats.map((c) => ({ value: String(c), label: c === KR_SPA.KR ? ft.krView : ft.mnView, title: c === KR_SPA.KR ? ft.krViewHint : ft.mnViewHint }))} />
        )}
        {canReplan && <button className="btn btn-sm btn-ghost spa-replan" onClick={() => setPlan(true)}><Split size={15} /> {ft.planChanged}</button>}
      </header>
      {decision && (
        <Callout tone="warning" icon={<Split size={18} />} title={ft.decisionTitle[decision]}
          action={r.canEdit && (
            <div className="row-actions">
              <button className="btn btn-sm" disabled={busy} onClick={() => setNotNow(true)}><PhoneForwarded size={14} /> {ft.notThisSeason}</button>
              <button className="btn btn-sm btn-primary" disabled={busy} onClick={applyAgain} title={ft.applyAgainHint}><RotateCcw size={14} /> {ft.applyAgain}</button>
            </div>
          )}>
          {ft.decisionHint}
        </Callout>
      )}
      {ex?.fee?.deferred && r.stageId === KR.WON && <Callout tone="danger" icon={<Wallet size={18} />} title={ft.unpaid}>{ft.unpaidSince(ex.fee.since || '', ex.fee.due)}{ex.fee.note ? ` · ${ex.fee.note}` : ''}</Callout>}
      {!cats.length ? <p className="muted">{ft.spaEmpty}</p> : (
        <div className="uni-list">
          {items.map((k) => <UniCardLoader key={k.id} id={k.id} me={me} siblings={kids}
            open={openId === k.id} onToggle={() => setUnfolded(openId === k.id ? null : k.id)} />)}
        </div>
      )}
      {others.length > 0 && (
        <div className="spa-others">
          <span className="muted small">{ft.otherStages}:</span>
          {others.map((o) => <button key={o.id} className="btn btn-sm btn-ghost" onClick={() => open(o)}>{stageInfo(portal, o.stageId).pipeline ? nice(stageInfo(portal, o.stageId).pipeline!.name).replace(/^.*\((.*)\)$/, '$1') : ''} · {stageInfo(portal, o.stageId).name}</button>)}
        </div>
      )}
      {plan && <PlanModal r={r} kids={kids} onClose={() => setPlan(false)} onDone={() => { setPlan(false); refresh(); invalidate(['extras', 2, r.id], ['kr-followups']); }} />}
      {notNow && <LaterModal r={r} title={ft.notThisSeason} onClose={() => setNotNow(false)} onDone={() => { setNotNow(false); refresh(); invalidate(['extras', 2, r.id], ['kr-followups']); }} />}
    </section>
  );
}

// ---------------------------------------------------------------- when plans change
type PlanKind = 'swap' | 'cancel' | 'decline';

/** "Plans changed": pick what happened, then one short form. Schools whose online application was submitted are
 *  shown locked; the worker checks the same rule. */
function PlanModal({ r, kids, onClose, onDone }: { r: Rec; kids: Kid[]; onClose: () => void; onDone: () => void }) {
  const ft = useFT();
  const { t } = useT();
  const portal = usePortal().data;
  const toast = useToast();
  const kr = kids.filter((k) => k.categoryId === KR_SPA.KR);
  const recs = useQueries({ queries: kr.map((k) => ({ queryKey: ['record', KR_SPA.ET, k.id], queryFn: () => api.get<Rec>(`/api/record/${KR_SPA.ET}/${k.id}`) })) });
  const exams = useQueries({ queries: kr.map((k) => ({ queryKey: ['extras', KR_SPA.ET, k.id], queryFn: () => api.get<Extras>(`/api/flow/extras/${KR_SPA.ET}/${k.id}`) })) });
  const loading = recs.some((q) => q.isLoading);
  const yes = enumId(portal, KR_SPA.ET, ONLINE_DONE, /^тийм/i);
  const rows = kr.map((k, i) => {
    const rec = recs[i].data;
    const ex = exams[i].data;
    const open = isOpen27(k.stageId);
    const free = open && beforeSubmit({ stageId: k.stageId, values: rec?.values }, yes, ex?.exam?.fromStage === k.stageId ? true : undefined);
    return { k, rec, open, free };
  });
  const locked = rows.filter((x) => (x.open || x.k.stageId === ITEM.CHOSEN) && !x.free);
  const offers = kr.filter((k) => k.stageId === ITEM.PASSED);
  const [kind, setKind] = useState<PlanKind | null>(null);
  const [pick, setPick] = useState<number[]>([]);
  const [reason, setReason] = useState('');
  const [outcome, setOutcome] = useState<'stop' | 'later'>('stop');
  const [busy, setBusy] = useState(false);

  const submit = async () => {
    setBusy(true);
    try {
      if (kind === 'swap') {
        const res = await api.post<{ unmatched: string[] }>(`/api/flow/deal/${r.id}/swap`, { items: pick, reason });
        toast(res.unmatched?.length ? ft.swapUnmatched(res.unmatched.join(', ')) : ft.swapped, res.unmatched?.length ? 'error' : undefined);
      } else if (kind === 'cancel') {
        await api.post(`/api/flow/deal/${r.id}/cancel`, { reason, outcome: 'failed' }); toast(ft.cancelled);
      } else if (kind === 'decline') {
        await api.post(`/api/flow/deal/${r.id}/decline-offers`, { reason }); toast(ft.declined2);
      }
      onDone();
    } catch (e) { toast(errText(e), 'error'); setBusy(false); }
  };

  const school = (x: (typeof rows)[number]) => (
    <span className="plan-school">
      {x.rec ? <FieldValue def={fieldDef(portal, KR_SPA.ET, SCHOOL_FIELD)} value={x.rec.values[SCHOOL_FIELD]} /> : `#${x.k.id}`}
      {x.rec && !isEmpty(x.rec.values[OTHER_NAME]) && <> · {String(x.rec.values[OTHER_NAME])}</>}
      <span className="muted small"> · {stageInfo(portal, x.k.stageId).name}</span>
    </span>
  );

  if (kind === 'cancel' && outcome === 'later') {
    return <LaterModal r={r} title={ft.planCancel} path="cancel" extra={{ outcome: 'later' }} initial={{ reason, date: plusMonths(3) }} onClose={onClose} onDone={onDone} />;
  }

  const choices: { k: PlanKind; icon: ReactNode; title: string; hint: string; off?: string }[] = [
    { k: 'swap', icon: <Shuffle size={20} />, title: ft.planSwap, hint: ft.planSwapHint, off: rows.some((x) => x.free) ? undefined : ft.lockedHint },
    { k: 'cancel', icon: <Ban size={20} />, title: ft.planCancel, hint: ft.planCancelHint, off: locked.length ? ft.cancelBlocked(locked.length) : undefined },
    ...(offers.length ? [{ k: 'decline' as PlanKind, icon: <ThumbsDown size={20} />, title: ft.planDecline, hint: ft.planDeclineHint }] : []),
  ];
  const ok = kind === 'swap' ? pick.length > 0 && !!reason.trim() : !!reason.trim();
  return (
    <Modal title={kind ? choices.find((c) => c.k === kind)?.title : ft.planTitle} onClose={onClose} size="md"
      footer={kind ? <>
        <button className="btn" onClick={() => setKind(null)}><ArrowLeft size={15} /> {ft.back}</button>
        <span className="spacer" />
        <button className={`btn ${kind === 'cancel' ? 'btn-danger' : 'btn-primary'}`} disabled={busy || !ok} onClick={submit}>
          {kind === 'swap' ? ft.swapBtn(pick.length) : kind === 'cancel' ? ft.planCancel : ft.planDecline}
        </button>
      </> : <button className="btn" onClick={onClose}>{t.cancel}</button>}>
      {loading ? <Skeleton lines={3} /> : !kind ? (
        <div className="plan-choices">
          {choices.map((c) => (
            <button key={c.k} type="button" className="plan-choice" disabled={!!c.off} onClick={() => setKind(c.k)}>
              <span className="plan-choice-icon" aria-hidden>{c.icon}</span>
              <span><b>{c.title}</b><span className="muted small">{c.off || c.hint}</span></span>
              {!c.off && <ChevronRight size={18} className="muted" aria-hidden />}
            </button>
          ))}
        </div>
      ) : (
        <div className="stack">
          {kind === 'swap' && (
            <>
              <span className="form-label">{ft.swapPick}</span>
              <ul className="checklist">
                {rows.filter((x) => x.open).map((x) => (
                  <li key={x.k.id}>
                    <button className={`check-item ${pick.includes(x.k.id) ? 'checked' : ''}`} disabled={!x.free} aria-pressed={pick.includes(x.k.id)}
                      title={x.free ? undefined : ft.lockedHint}
                      onClick={() => setPick(pick.includes(x.k.id) ? pick.filter((y) => y !== x.k.id) : [...pick, x.k.id])}>
                      <span className="check-box">{x.free ? pick.includes(x.k.id) && <Check size={13} strokeWidth={3} /> : <Lock size={12} />}</span>
                      {school(x)}{!x.free && <span className="badge badge-neutral">{ft.locked}</span>}
                    </button>
                  </li>
                ))}
              </ul>
              <p className="muted small">{ft.swapAfter}</p>
            </>
          )}
          {kind === 'cancel' && (
            <>
              <div className="form-row"><span className="form-label">{ft.cancelOutcome}</span>
                <Segmented value={outcome} onChange={(v) => setOutcome(v as 'stop' | 'later')} options={[{ value: 'stop', label: ft.cancelStop }, { value: 'later', label: ft.cancelLater }]} /></div>
              <Callout tone="warning" icon={<TriangleAlert size={18} />}>{ft.cancelWarn}</Callout>
            </>
          )}
          {kind === 'decline' && <p>{ft.declineWarn(offers.length)}</p>}
          <label className="form-row"><span className="form-label">{ft.whyLabel}</span>
            <textarea rows={3} value={reason} onChange={(e) => setReason(e.target.value)} autoFocus /></label>
        </div>
      )}
    </Modal>
  );
}

function UniCardLoader({ id, me, siblings, open, onToggle }: { id: number; me: Me; siblings: Kid[]; open?: boolean; onToggle?: () => void }) {
  const [q] = useQueries({ queries: [{ queryKey: ['record', KR_SPA.ET, id], queryFn: () => api.get<Rec>(`/api/record/${KR_SPA.ET}/${id}`) }] });
  if (q.isLoading) return <Skeleton lines={1} height={open === false ? 56 : 150} />;
  if (!q.data) return null;
  return <UniCard rec={q.data} me={me} siblings={siblings} open={open} onToggle={onToggle} />;
}

/** A university item opened on its own: the student's other schools on the same side (Seoul or Mongolia) stacked
 *  with it, folded to their name and step; this one starts open. */
export function KrItemCard({ r, me }: { r: Rec; me: Me }) {
  const ft = useFT();
  const siblings: Kid[] = [{ entityTypeId: r.entityTypeId, id: r.id, title: r.title, stageId: r.stageId, categoryId: r.categoryId },
    ...r.siblings.filter((s) => s.canRead)];
  const same = siblings.filter((s) => s.categoryId === r.categoryId);
  const [openId, setOpenId] = useState<number | null>(r.id);
  const toggle = (id: number) => () => setOpenId(openId === id ? null : id);
  if (same.length < 2) return <UniCard rec={r} me={me} siblings={siblings} standalone />;
  return (
    <section className="spa-section">
      <header className="spa-head"><h2>{ft.spaSection}</h2></header>
      <div className="uni-list">
        {same.map((k) => k.id === r.id
          ? <UniCard key={k.id} rec={r} me={me} siblings={siblings} standalone open={openId === k.id} onToggle={toggle(k.id)} />
          : <UniCardLoader key={k.id} id={k.id} me={me} siblings={siblings} open={openId === k.id} onToggle={toggle(k.id)} />)}
      </div>
    </section>
  );
}

interface FlowStep extends Step { label: string }

const otherNameShort = (rec: Rec) => { const o = String(rec.values[OTHER_NAME] || ''); return o ? ` · ${o}` : ''; };

/** `onToggle` makes the card foldable: folded, it is only the school and the step it is at. */
function UniCard({ rec, me, siblings, standalone, open: unfolded = true, onToggle }: { rec: Rec; me: Me; siblings: Kid[]; standalone?: boolean; open?: boolean; onToggle?: () => void }) {
  const ft = useFT();
  const { t, lang } = useT();
  const portal = usePortal().data;
  const toast = useToast();
  const open = useOpenRecord();
  const invalidate = useInvalidate();
  const isKr = rec.categoryId === KR_SPA.KR;
  const ex = useExtras(KR_SPA.ET, rec.id).data;
  const key = isKr ? schoolKey(rec.values) : null;
  const school = useSchool(key).data;
  const prefs = school?.steps || DEFAULT_PREFS;
  const pipe = portal ? pipelineOf(portal, KR_SPA.ET, rec.categoryId) : undefined;
  const steps: FlowStep[] = isKr
    ? stepsFor(prefs).map((s) => ({ ...s, label: ft.steps[s.key] || s.key }))
    : (pipe?.stages || []).filter((s) => s.semantics !== 'failure').map((s) => ({ key: s.id, stage: s.id, label: nice(s.name) }));
  const cur = currentStep(steps, rec.stageId, ex?.exam);
  const here = steps.findIndex((s) => s.key === cur);
  const failed = pipe?.stages.find((s) => s.id === rec.stageId && s.semantics === 'failure');
  const next = here >= 0 && here < steps.length - 1 ? steps[here + 1] : undefined;
  const [target, setTargetStep] = useState<FlowStep | null>(null);
  const [askedAt, setAskedAt] = useState(rec.stageId); // the stage when the step was picked; the card may reload under the question
  const setTarget = (s: FlowStep | null) => { setAskedAt(rec.stageId); setTargetStep(s); };
  const [busy, setBusy] = useState(false);
  const [reorder, setReorder] = useState(false);
  const [modal, setModal] = useState<null | 'materials' | 'admissions'>(null);
  const task = useTask();
  // Simple view on a stacked card: the school, whose turn it is, the task and one button; nothing else
  const plain = useMode().mode === 'simple' && !!onToggle;
  const live = !failed && stageInfo(portal, rec.stageId).stage?.semantics === 'process';
  const days = live ? daysSince(rec.movedTime) : null;
  const turn = turnOf(rec.stageId);
  const mood = !live ? (failed ? 'failed' : 'done') : days !== null && days >= 7 ? 'late' : turn !== null || isWaitStage(stageInfo(portal, rec.stageId).stage?.name || '') ? 'wait' : rec.canEdit ? 'turn' : 'wait';
  const moodTag = mood === 'turn' ? t.yourTurn : mood === 'late' ? t.lateTag : turn === 'student' ? t.studentTag : t.waitTag;

  const go = async (s: FlowStep) => {
    setBusy(true);
    try {
      // "Chosen" also turns the student's other offers into "Not chosen"
      if (isKr && s.stage === ITEM.CHOSEN) await api.post(`/api/flow/item/${rec.id}/choose`, {});
      else if (s.stage && s.stage !== rec.stageId) await moveRecord(rec, askedAt, s.stage);
      // An exam step noted before Bitrix24 had the stage is over once the item moves
      if (ex?.exam) await api.put(`/api/flow/extras/${KR_SPA.ET}/${rec.id}/exam`, { value: null });
      toast(s.label); setTarget(null);
      invalidate(['record', KR_SPA.ET, rec.id], ['extras', KR_SPA.ET, rec.id], ['record', 2], ['record', KR_SPA.ET]);
    } catch (e) {
      toast(moveProblem(e, portal, t), 'error');
      if (isStageChanged(e)) { setTarget(null); invalidate(['record']); }
    }
    setBusy(false);
  };

  const schoolDef = fieldDef(portal, KR_SPA.ET, SCHOOL_FIELD);
  const otherName = String(rec.values[OTHER_NAME] || '');
  const majorCode = 'UF_CRM_13_1789723148';
  const programCode = 'UF_CRM_13_1788612651';

  return (
    <article className={`uni ${failed ? 'uni-closed' : ''} ${onToggle ? `uni-foldable unistack-${mood}` : ''} ${unfolded ? '' : 'uni-folded'}`}>
      {onToggle && (
        <button className="unistack-row uni-fold" onClick={onToggle} aria-expanded={unfolded}>
          <ChevronRight size={16} className="unistack-chev" />
          <span className="unistack-name">
            <span className="unistack-school">{isEmpty(rec.values[SCHOOL_FIELD], 'iblock_element') ? ft.schoolUnknown : <FieldValue def={fieldDef(portal, KR_SPA.ET, SCHOOL_FIELD)} value={rec.values[SCHOOL_FIELD]} />}{otherNameShort(rec)}</span>
            {!plain && <span className="muted small">{[here >= 0 && t.stepXofY(here + 1, steps.length), standalone && siblings.length > 1 && t.thisRecord].filter(Boolean).join(' · ')}</span>}
          </span>
          {plain ? (live && <span className={`unistack-dot dot-${mood}`}>{moodTag}</span>) : <>
          {here >= 0 && <span className="unistack-mini" aria-hidden><i style={{ width: `${Math.round(((here + 1) / steps.length) * 100)}%` }} /></span>}
          {failed ? <Badge tone="danger">{nice(failed.name)}</Badge> : here >= 0 ? <Badge tone={next ? 'brand' : 'success'}>{steps[here].label}</Badge> : null}
          {live && <span className={`unistack-tag tag-${mood}`}>{moodTag}</span>}
          {days !== null && <span className={`small unistack-days ${mood === 'late' ? 'text-warning' : 'muted'}`}>{t.daysShort(days)}</span>}</>}
        </button>
      )}
      {unfolded && <>
      {!plain && <header className="uni-head">
        <div className="uni-name">
          {!onToggle && <h3>{isEmpty(rec.values[SCHOOL_FIELD], 'iblock_element') ? <span className="muted">{ft.schoolUnknown}</span> : <FieldValue def={schoolDef} value={rec.values[SCHOOL_FIELD]} />}{otherName && <span> · {otherName}</span>}</h3>}
          <div className="uni-sub muted small">
            {!isEmpty(rec.values[majorCode]) && <span>{String(rec.values[majorCode])}</span>}
            {!isEmpty(rec.values[programCode], 'iblock_element') && <span><FieldValue def={fieldDef(portal, KR_SPA.ET, programCode)} value={rec.values[programCode]} /></span>}
            {failed && <Badge tone="danger">{ft.closedAs(nice(failed.name))}</Badge>}
            {isKr && !isEmpty(rec.values[MN_DOCS_SENT]) && <Badge tone="success"><PackageCheck size={12} /> {ft.mnSent(String(rec.values[MN_DOCS_SENT]).slice(0, 10))}</Badge>}
          </div>
        </div>
        <div className="uni-tools">
          <details>
            <summary>{lang === 'en' ? 'Staff tools' : lang === 'ko' ? '직원 도구' : 'Ажилтны хэрэгсэл'}</summary>
            <button className="btn btn-sm" onClick={() => setModal('materials')}><ClipboardList size={15} /> {ft.materials}</button>
            <button className="btn btn-sm" onClick={() => setModal('admissions')}><FileCheck2 size={15} /> {ft.admissions}</button>
          </details>
          {!standalone && <button className="icon-btn" onClick={() => open(rec)} title={t.open} aria-label={t.open}><ExternalLink size={16} /></button>}
        </div>
      </header>}

      {!reorder && rec.canEdit && next && !failed && (
        <div className="uni-task">
          {!plain && <div className="eyebrow eyebrow-brand">{t.doNowEyebrow}</div>}
          <h3>{(next.stage && task(next.stage)) || next.label}</h3>
        </div>
      )}
      {plain ? null : reorder && key ? <Reorder schoolKey={key} prefs={prefs} onDone={() => setReorder(false)} /> : (
        <ol className={`caps ${onToggle ? 'caps-quiet' : ''}`} aria-label={ft.spaSection}>
          {steps.map((s, i) => {
            const st = failed ? 'todo' : i < here ? 'done' : i === here ? 'now' : 'todo';
            return (
              <li key={s.key} className={`cap cap-${st} ${!s.stage ? 'cap-virtual' : ''}`}>
                <button disabled={!rec.canEdit || st === 'now' || busy} onClick={() => setTarget(s)} title={s.key === EXAM ? ft.examNote : s.label}>
                  {st === 'done' && <Check size={13} strokeWidth={3} />}{s.label}
                </button>
              </li>
            );
          })}
        </ol>
      )}

      {isKr && !reorder && <RegistrationInfo r={rec} />}
      {!reorder && (
        <footer className="uni-foot">
          {rec.canEdit && next && !failed && (
            <button className={`btn btn-primary ${onToggle ? 'btn-lg nextstep-cta' : ''}`} disabled={busy} onClick={() => setTarget(next)}>{ft.nextStepBtn(next.label)} <ArrowRight size={15} /></button>
          )}
          {!next && !failed && here >= 0 && <Badge tone="success"><CircleCheck size={12} /> {ft.finished}</Badge>}
          {isKr && rec.canEdit && key && !plain && (
            <button className="btn btn-sm btn-ghost uni-reorder" onClick={() => setReorder(true)} title={ft.reorderHint}>
              <ListOrdered size={15} /> {ft.reorder}{school?.custom && <span className="muted small"> · {ft.savedForSchool}</span>}
            </button>
          )}
        </footer>
      )}

      {target && (
        <Confirm title={ft.moveHere(target.label)} okLabel={t.confirmShort} busy={busy} onCancel={() => setTarget(null)} onOk={() => go(target)}>
          <p className="muted">{target.key === EXAM ? ft.examNote : ft.moveHereHint}</p>
        </Confirm>
      )}
      {modal === 'materials' && <MaterialsModal rec={rec} schoolKey={key} custom={school?.materials || []} ex={ex} onClose={() => setModal(null)} />}
      {modal === 'admissions' && <AdmissionsModal rec={rec} me={me} siblings={siblings} ex={ex} onClose={() => setModal(null)} />}
      </>}
    </article>
  );
}

// ---------------------------------------------------------------- step order per university
function Reorder({ schoolKey: key, prefs, onDone }: { schoolKey: string; prefs: StepPrefs; onDone: () => void }) {
  const ft = useFT();
  const { t } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const [order, setOrder] = useState(prefs.order);
  const [skip, setSkip] = useState(prefs.skip);
  const [busy, setBusy] = useState(false);
  const drag = useRef<string | null>(null);
  const moveTo = (k: string, to: number) => {
    const rest = order.filter((x) => x !== k);
    rest.splice(Math.max(0, Math.min(rest.length, to)), 0, k);
    setOrder(rest);
  };
  const save = async () => {
    setBusy(true);
    try {
      await api.put(`/api/flow/school/${encodeURIComponent(key)}`, { steps: cleanPrefs({ order, skip }) });
      qc.invalidateQueries({ queryKey: ['school', key] }); toast(ft.orderSaved); onDone();
    } catch (e) { toast(errText(e), 'error'); }
    setBusy(false);
  };
  const fixed = KR_STEPS.filter((s) => !MOVABLE.includes(s.key));
  return (
    <div className="reorder">
      <p className="muted small">{ft.reorderHint}</p>
      <ol className="caps caps-edit">
        {fixed.slice(0, 2).map((s) => <li key={s.key} className="cap cap-fixed"><span>{ft.steps[s.key]}</span></li>)}
        {order.map((k, i) => {
          const off = skip.includes(k);
          return (
            <li key={k} className={`cap cap-move ${off ? 'cap-off' : ''}`} draggable
              onDragStart={(e) => { drag.current = k; e.dataTransfer.effectAllowed = 'move'; }}
              onDragOver={(e) => { e.preventDefault(); }}
              onDrop={(e) => { e.preventDefault(); if (drag.current && drag.current !== k) moveTo(drag.current, i); drag.current = null; }}>
              <GripVertical size={14} className="cap-grip" aria-hidden />
              <span className="cap-label">{ft.steps[k]}</span>
              <span className="cap-tools">
                <button className="icon-btn icon-btn-xs" disabled={i === 0} onClick={() => moveTo(k, i - 1)} title={ft.earlier} aria-label={`${ft.steps[k]}: ${ft.earlier}`}><ArrowLeft size={13} /></button>
                <button className="icon-btn icon-btn-xs" disabled={i === order.length - 1} onClick={() => moveTo(k, i + 1)} title={ft.later} aria-label={`${ft.steps[k]}: ${ft.later}`}><ArrowRight size={13} /></button>
                {SKIPPABLE.includes(k) && (
                  <button className="icon-btn icon-btn-xs" onClick={() => setSkip(off ? skip.filter((x) => x !== k) : [...skip, k])} aria-pressed={off}
                    title={ft.skipStep} aria-label={`${ft.steps[k]}: ${ft.skipStep}`}>{off ? <EyeOff size={13} /> : <Eye size={13} />}</button>
                )}
              </span>
            </li>
          );
        })}
        {fixed.slice(2).map((s) => <li key={s.key} className="cap cap-fixed"><span>{ft.steps[s.key]}</span></li>)}
      </ol>
      <div className="row-actions">
        <button className="btn btn-primary btn-sm" disabled={busy} onClick={save}><Check size={14} /> {ft.saveOrder}</button>
        <button className="btn btn-sm" onClick={onDone}>{t.cancel}</button>
      </div>
    </div>
  );
}

// ---------------------------------------------------------------- materials
const checkedVal = (v: unknown) => v === 'Y' || v === true || v === '1' || v === 1;

function materialGroups(rec: Rec, portal: ReturnType<typeof usePortal>['data']) {
  const defs = portal?.fields[String(KR_SPA.ET)] || {};
  const bools = (codes: string[]) => codes.filter((c) => defs[c]?.type === 'boolean' && c in rec.values && !isHiddenField(defs[c]));
  if (rec.categoryId === KR_SPA.KR) {
    const sec = (re: RegExp) => bools(rec.card.filter((s) => re.test(s.title)).flatMap((s) => s.fields));
    return { standard: sec(MATERIAL_SECTIONS.standard), extra: sec(MATERIAL_SECTIONS.extra) };
  }
  // 1. МОНГОЛ: its own card's checkboxes, plus the document checkboxes the Seoul side doesn't use
  const kr = new Set((portal?.cards[`${KR_SPA.ET}:${KR_SPA.KR}`] || []).filter((s) => MATERIAL_SECTIONS.standard.test(s.title) || MATERIAL_SECTIONS.extra.test(s.title)).flatMap((s) => s.fields));
  const own = bools(rec.card.flatMap((s) => s.fields));
  const rest = bools(Object.keys(defs)).filter((c) => !kr.has(c) && !own.includes(c));
  return { standard: [...own, ...rest], extra: [] as string[] };
}

function useMaterialCount(rec: Rec, custom: CustomMaterial[], ex?: Extras) {
  const portal = usePortal().data;
  const g = materialGroups(rec, portal);
  const codes = [...g.standard, ...g.extra];
  const isKr = rec.categoryId === KR_SPA.KR;
  const done = codes.filter((c) => checkedVal(rec.values[c])).length + (isKr ? custom.filter((m) => ex?.materials?.[m.id]).length : 0);
  return { done, total: codes.length + (isKr ? custom.length : 0) };
}

function MaterialsModal({ rec, schoolKey: key, custom, ex, onClose }: { rec: Rec; schoolKey: string | null; custom: CustomMaterial[]; ex?: Extras; onClose: () => void }) {
  const ft = useFT();
  const { t } = useT();
  const portal = usePortal().data;
  const toast = useToast();
  const qc = useQueryClient();
  const invalidate = useInvalidate();
  const g = materialGroups(rec, portal);
  const isKr = rec.categoryId === KR_SPA.KR;
  const count = useMaterialCount(rec, custom, ex);
  const [pending, setPending] = useState<string | null>(null);
  const [adding, setAdding] = useState('');
  const toggle = async (code: string) => {
    const v = checkedVal(rec.values[code]) ? 'N' : 'Y';
    setPending(code);
    qc.setQueryData(['record', KR_SPA.ET, rec.id], (old: Rec | undefined) => old && { ...old, values: { ...old.values, [code]: v } });
    try { await api.patch(`/api/record/${KR_SPA.ET}/${rec.id}`, { fields: { [code]: v } }); invalidate(['records']); }
    catch (e) { qc.setQueryData(['record', KR_SPA.ET, rec.id], (old: Rec | undefined) => old && { ...old, values: { ...old.values, [code]: v === 'Y' ? 'N' : 'Y' } }); toast(errText(e), 'error'); }
    setPending(null);
  };
  const toggleCustom = async (id: string) => {
    const next = { ...(ex?.materials || {}), [id]: !ex?.materials?.[id] };
    qc.setQueryData(['extras', KR_SPA.ET, rec.id], (old: Extras | undefined) => ({ ...(old || {}), materials: next }));
    try { await api.put(`/api/flow/extras/${KR_SPA.ET}/${rec.id}/materials`, { value: next }); }
    catch (e) { toast(errText(e), 'error'); invalidate(['extras', KR_SPA.ET, rec.id]); }
  };
  const saveCustom = async (list: CustomMaterial[]) => {
    if (!key) return;
    try { await api.put(`/api/flow/school/${encodeURIComponent(key)}`, { materials: list }); qc.invalidateQueries({ queryKey: ['school', key] }); }
    catch (e) { toast(errText(e), 'error'); }
  };
  const add = () => {
    const label = adding.trim();
    if (!label) return;
    saveCustom([...custom, { id: `m${Date.now().toString(36)}`, label }]);
    setAdding('');
  };
  const doneId = enumId(portal, KR_SPA.ET, MATERIALS_DONE, /^бүрэн$/i);
  const markedDone = doneId && String(rec.values[MATERIALS_DONE]) === doneId;

  // What the student sent from the app sits on its line (one way: the student keeps seeing their own file). A file the
  // consultant adds on a line goes into the record's file field, named for that line, and never reaches the app.
  const appStudent = useAppLink(KR_SPA.ET, rec.id, rec.canEdit).data?.student;
  const linked = !!appStudent;
  const docs = useStudentDocs(KR_SPA.ET, rec.id, linked).data?.items ?? [];
  const appFiles = (code: string) => docs.filter((d) => appDocLine(d.requirement, KR_SPA.ET, rec.id) === code);
  const lineCodes = new Set([...g.standard, ...g.extra]);
  const otherApp = docs.filter((d) => !lineCodes.has(appDocLine(d.requirement, KR_SPA.ET, rec.id)) && /^(app|school)[:-]/.test(d.requirement));
  // The consultant's own files are in Files (the staff file system), tagged with the student and the line.
  const contactId = rec.contact?.id;
  const linePrefix = `${KR_SPA.ET}:${rec.id}:`;
  const staffFiles = useQuery({
    queryKey: ['files', 'index', 'lines', rec.id, contactId], enabled: !!contactId, retry: false,
    queryFn: () => api.get<FsIndexListing>(`/api/files/index?${qs({ source: 'staff_file', contactId, requirement: linePrefix, limit: 200 })}`),
  }).data?.items ?? [];
  const ourFiles = (code: string) => staffFiles.filter((f) => f.requirement === linePrefix + code);
  const studentId = appStudent?.id;
  const bitrixFiles = Array.isArray(rec.values[FILES_FIELD]) ? (rec.values[FILES_FIELD] as unknown[]).length : rec.values[FILES_FIELD] ? 1 : 0;
  const files = docs.length + bitrixFiles;
  const toCheck = [...lineCodes].filter((c) => !checkedVal(rec.values[c]) && appFiles(c).length > 0).length;
  const open = (docId: string) => openStudentDoc(KR_SPA.ET, rec.id, docId, (m) => toast(m, 'error'));
  const accept = async (code: string) => {
    // The upload is marked checked (as in the App panel), then the line ticked: the tick staff give a paper that came in.
    for (const d of appFiles(code)) {
      if (d.verified === false) await api.post(`/api/record/${KR_SPA.ET}/${rec.id}/documents/${d.id}/verify`, {}).catch(() => undefined);
    }
    if (!checkedVal(rec.values[code])) await toggle(code);
    invalidate(['app', 'docs', KR_SPA.ET, rec.id]);
  };
  const fileInput = useRef<HTMLInputElement>(null);
  const [uploadFor, setUploadFor] = useState<string | null>(null);
  const upload = async (file: File | undefined) => {
    const code = uploadFor;
    if (!file || !code || !contactId) return;
    setPending(code);
    try {
      const form = new FormData();
      form.append('bitrixContactId', String(contactId));
      form.append('requirement', linePrefix + code);
      form.append('file', file);
      await api.post(`/api/files/upload`, form);
      toast(t.fileAdded(file.name));
      invalidate(['files', 'index']);
    } catch (e) { toast(errText(e), 'error'); }
    setPending(null); setUploadFor(null);
    if (fileInput.current) fileInput.current.value = '';
  };

  const list = (codes: string[]) => (
    <ul className="checklist">
      {codes.map((code) => {
        const on = checkedVal(rec.values[code]);
        const sent = appFiles(code);
        const added = ourFiles(code);
        return (
          <li key={code} className="mat-line">
            <div className="mat-line-row">
              <button className={`check-item ${on ? 'checked' : ''}`} disabled={!rec.canEdit || pending === code} onClick={() => toggle(code)} aria-pressed={on}>
                <span className="check-box">{on && <Check size={13} strokeWidth={3} />}</span>
                <FieldLabel et={KR_SPA.ET} code={code} />
              </button>
              {!on && sent.length > 0 && <Badge tone="warning">{ft.toCheck}</Badge>}
              {rec.canEdit && contactId && (
                <button className="icon-btn icon-btn-xs" disabled={pending === code} title={`${ft.addOurFile}. ${ft.ourFileHint}`} aria-label={ft.addOurFile}
                  onClick={() => { setUploadFor(code); fileInput.current?.click(); }}><Upload size={13} /></button>
              )}
            </div>
            {(sent.length > 0 || added.length > 0) && (
              <div className="mat-files">
                {sent.map((d) => (
                  <button key={d.id} type="button" className="file-chip" onClick={() => void open(d.id)} title={ft.fromApp}>
                    <Smartphone size={13} /> {d.filename}
                  </button>
                ))}
                {added.map((f) => (
                  <a key={f.id} className="file-chip" href={goPath(f.contentUrl)} target="_blank" rel="noreferrer noopener" title={`${ft.ourFileHint} ${f.ownerName}`}>
                    <Paperclip size={13} /> {f.name} <span className="muted small">· {ft.ourFile}</span>
                  </a>
                ))}
                {!on && sent.length > 0 && rec.canEdit && (
                  <button className="btn btn-sm btn-success" disabled={pending === code} title={ft.acceptHint} onClick={() => void accept(code)}>
                    <Check size={14} /> {ft.accept}</button>
                )}
              </div>
            )}
          </li>
        );
      })}
    </ul>
  );
  return (
    <Modal title={ft.materialsTitle} onClose={onClose} size="lg"
      footer={<>
        {isKr && rec.canEdit && doneId && count.total > 0 && count.done === count.total && !markedDone && (
          <button className="btn btn-success" onClick={async () => { await api.patch(`/api/record/${KR_SPA.ET}/${rec.id}`, { fields: { [MATERIALS_DONE]: doneId } }).catch((e) => toast(errText(e), 'error')); invalidate(['record', KR_SPA.ET, rec.id]); }}>
            <CircleCheck size={15} /> {ft.markComplete}</button>
        )}
        <button className="btn" onClick={onClose}>{t.close}</button>
      </>}>
      <div className="stack">
        <div className="mat-summary">
          <Progress value={count.done} total={count.total} tone={count.done === count.total ? 'success' : 'brand'} />
          <span className="tnum">{ft.filledN(count.done, count.total)}</span>
          {markedDone && <Badge tone="success"><Check size={12} /> {ft.markedComplete}</Badge>}
          <span className="muted small">{files ? ft.filesSent(files) : ft.noFiles}</span>
          {toCheck > 0 && <Badge tone="warning"><Smartphone size={12} /> {ft.appToCheck(toCheck)}</Badge>}
          {studentId && <Link className="small" to={`/files?${qs({ scope: 'indexed', student: studentId })}`}><FolderOpen size={13} /> {ft.allFiles}</Link>}
          <input ref={fileInput} type="file" hidden onChange={(e) => void upload(e.target.files?.[0])} />
        </div>
        <div className="mat-group"><h3>{isKr ? ft.standardMaterials : ft.mnMaterials}</h3>{list(g.standard)}</div>
        {g.extra.length > 0 && <div className="mat-group"><h3>{ft.extraMaterials}</h3>{list(g.extra)}</div>}
        {otherApp.length > 0 && (
          <div className="mat-group">
            <h3>{ft.otherAppFiles}</h3>
            <div className="mat-files">
              {otherApp.map((d) => (
                <button key={d.id} type="button" className="file-chip" onClick={() => void open(d.id)}>
                  <Smartphone size={13} /> {d.label} <span className="muted small">· {d.filename}</span>
                </button>
              ))}
            </div>
          </div>
        )}
        {isKr && key && (
          <div className="mat-group">
            <h3>{ft.schoolMaterials}</h3>
            <p className="muted small">{ft.schoolMaterialsHint}</p>
            <ul className="checklist">
              {custom.map((m) => (
                <li key={m.id} className="check-row">
                  <button className={`check-item ${ex?.materials?.[m.id] ? 'checked' : ''}`} disabled={!rec.canEdit} onClick={() => toggleCustom(m.id)} aria-pressed={!!ex?.materials?.[m.id]}>
                    <span className="check-box">{ex?.materials?.[m.id] && <Check size={13} strokeWidth={3} />}</span><span>{m.label}</span>
                  </button>
                  {rec.canEdit && <button className="icon-btn icon-btn-xs" onClick={() => saveCustom(custom.filter((x) => x.id !== m.id))} title={ft.remove} aria-label={`${ft.remove}: ${m.label}`}><X size={13} /></button>}
                </li>
              ))}
            </ul>
            {rec.canEdit && (
              <div className="mat-add">
                <label className="sr-only" htmlFor={`mat-add-${rec.id}`}>{ft.addMaterial}</label>
                <input id={`mat-add-${rec.id}`} value={adding} placeholder={ft.addMaterialPh} onChange={(e) => setAdding(e.target.value)} onKeyDown={(e) => { if (e.key === 'Enter') add(); }} />
                <button className="btn" disabled={!adding.trim()} onClick={add}><Plus size={15} /> {ft.addMaterial}</button>
              </div>
            )}
          </div>
        )}
      </div>
    </Modal>
  );
}

// ---------------------------------------------------------------- admissions details
function AdmissionsModal({ rec, me, siblings, ex, onClose }: { rec: Rec; me: Me; siblings: Kid[]; ex?: Extras; onClose: () => void }) {
  const ft = useFT();
  const { t, lang } = useT();
  const toast = useToast();
  const invalidate = useInvalidate();
  const allowed = sensitiveGroupsFor(me.persona);
  const sections = ADMISSIONS.map((s) => ({ ...s, fields: s.fields.filter((f) => !f.sensitive || allowed.includes(f.sensitive)), hidden: s.fields.filter((f) => f.sensitive && !allowed.includes(f.sensitive)).length }))
    .filter((s) => s.fields.length);
  const saved = ex?.admissions || {};
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [step, setStep] = useState(0);
  const [busy, setBusy] = useState(false);
  const [copyOpen, setCopyOpen] = useState(false);
  const [copyTo, setCopyTo] = useState<number[]>([]);
  const val = (k: string) => (k in draft ? draft[k] : saved[k] || '');
  const dirty = Object.keys(draft).some((k) => draft[k] !== (saved[k] || ''));
  const sec = sections[Math.min(step, sections.length - 1)];
  const targets = siblings.filter((s) => s.id !== rec.id && (s.categoryId === KR_SPA.KR || s.categoryId === KR_SPA.MN));
  const portal = usePortal().data;

  const save = async () => {
    if (!dirty) return true;
    setBusy(true);
    try {
      await api.put(`/api/flow/extras/${KR_SPA.ET}/${rec.id}/admissions`, { value: draft });
      invalidate(['extras', KR_SPA.ET, rec.id]); setDraft({}); toast(ft.savedDraft);
      setBusy(false); return true;
    } catch (e) { toast(errText(e), 'error'); setBusy(false); return false; }
  };
  const copy = async () => {
    setBusy(true);
    try {
      const res = await api.post<{ copied: number[] }>(`/api/flow/admissions/${rec.id}/copy`, { to: copyTo });
      for (const id of res.copied) invalidate(['extras', KR_SPA.ET, id]);
      toast(ft.copiedTo(res.copied.length)); setCopyOpen(false); setCopyTo([]);
    } catch (e) { toast(errText(e), 'error'); }
    setBusy(false);
  };
  const close = () => { if (!dirty || window.confirm(ft.unsaved)) onClose(); };
  const linked = useAppLink(KR_SPA.ET, rec.id, rec.canEdit).data?.student;
  const requests = useQuery({
    queryKey: ['advisor-forms', KR_SPA.ET, rec.id, linked?.id], gcTime: 0, retry: false,
    enabled: rec.canEdit && !!linked,
    queryFn: () => api.get<AdvisorForm[]>(`/api/record/${KR_SPA.ET}/${rec.id}/advisor-forms`),
  });
  const additions = admissionAdditions(sec, requests.data ?? [], val);
  const additionCount = Object.keys(additions).length;
  const input = (f: AdmissionsField) => {
    const id = `adm-${rec.id}-${f.key}`;
    const common = { id, disabled: !rec.canEdit, value: val(f.key), onChange: (e: { target: { value: string } }) => setDraft({ ...draft, [f.key]: e.target.value }) };
    if (f.type === 'textarea') return <textarea rows={2} {...common} />;
    if (f.type === 'select' || f.type === 'yesno') {
      return (
        <select {...common}>
          <option value="">-</option>
          {(f.options || []).map((o) => <option key={o.mn} value={o.mn}>{o[lang]}</option>)}
        </select>
      );
    }
    if (f.type === 'datetime') return <input type="datetime-local" {...common} value={dateTimeInput(common.value)} />;
    return <input type={f.type === 'date' ? 'date' : f.type === 'email' ? 'email' : f.type === 'phone' ? 'tel' : 'text'} {...common} />;
  };
  const filled = (s: (typeof sections)[number]) => s.fields.filter((f) => (val(f.key) || '').trim()).length;

  return (
    <Modal title={ft.admissionsTitle} onClose={close} size="xl"
      footer={<>
        {targets.length > 0 && rec.canEdit && (
          <Popover open={copyOpen} setOpen={setCopyOpen} width={320}
            trigger={<button className="btn btn-ghost adm-copy" disabled={dirty || busy} title={dirty ? ft.unsaved : ft.copyToHint} onClick={() => setCopyOpen(!copyOpen)}><Copy size={15} /> {ft.copyTo}</button>}>
            <div className="menu">
              <div className="menu-label">{ft.copyToHint}</div>
              {targets.map((s) => (
                <label key={s.id} className="menu-item menu-check">
                  <input type="checkbox" checked={copyTo.includes(s.id)} onChange={(e) => setCopyTo(e.target.checked ? [...copyTo, s.id] : copyTo.filter((x) => x !== s.id))} />
                  <SiblingName id={s.id} categoryId={s.categoryId} />
                </label>
              ))}
              <div className="menu-foot"><button className="btn btn-primary btn-sm" disabled={!copyTo.length || busy} onClick={copy}>{ft.copyNow(copyTo.length)}</button></div>
            </div>
          </Popover>
        )}
        <span className="spacer" />
        <button className="btn" disabled={step === 0} onClick={() => setStep(step - 1)}><ArrowLeft size={15} /> {ft.prevSection}</button>
        {rec.canEdit && <button className="btn" disabled={!dirty || busy} onClick={save}>{busy ? ft.saving : ft.saveSection}</button>}
        {step < sections.length - 1
          ? <button className="btn btn-primary" disabled={busy} onClick={async () => { if (await save()) setStep(step + 1); }}>{ft.nextSection} <ArrowRight size={15} /></button>
          : <button className="btn btn-primary" disabled={busy} onClick={async () => { if (await save()) onClose(); }}><Check size={15} /> {t.done}</button>}
      </>}>
      <div className="adm">
        <nav className="adm-nav" aria-label={ft.admissionsTitle}>
          {sections.map((s, i) => (
            <button key={s.id} className={`adm-step ${i === step ? 'on' : ''}`} aria-current={i === step ? 'step' : undefined} onClick={() => setStep(i)}>
              <span className={`adm-n ${filled(s) === s.fields.length ? 'adm-n-done' : ''}`}>{filled(s) === s.fields.length ? <Check size={12} strokeWidth={3} /> : i + 1}</span>
              <span className="adm-step-text">{s.title[lang]}<span className="muted small tnum">{filled(s)}/{s.fields.length}</span></span>
            </button>
          ))}
        </nav>
        <div className="adm-form">
          <div className="adm-form-head">
            <h3>{sec.title[lang]}</h3>
            {sec.hint && <p className="muted small">{sec.hint[lang]}</p>}
            {linked && sec.id !== 'portal' && <p className="muted small"><Smartphone size={12} aria-hidden /> {ft.syncedAnket}</p>}
            {step === 0 && (
              <p className="muted small adm-school"><FieldValue def={fieldDef(portal, KR_SPA.ET, SCHOOL_FIELD)} value={rec.values[SCHOOL_FIELD]} />
                {!isEmpty(rec.values.UF_CRM_13_1789723148) && <> · {String(rec.values.UF_CRM_13_1789723148)}</>}</p>
            )}
          </div>
          {rec.canEdit && linked && additionCount > 0 && !requests.isError && (
            <button className="btn btn-sm" disabled={busy || requests.isFetching}
              onClick={() => setDraft({ ...draft, ...additions })}>
              {({mn: 'Баталсан анкетаас нөхөх', en: 'Fill blanks from approved form', ko: '승인된 신청서로 빈칸 채우기'})[lang]} ({additionCount})
            </button>
          )}
          <div className="adm-grid">
            {sec.fields.map((f) => (
              <label key={f.key} className={`form-row ${f.half ? '' : 'adm-wide'}`} htmlFor={`adm-${rec.id}-${f.key}`}>
                <span className="form-label">{f.label[lang]}{f.perItem && <span className="muted small"> · {ft.forItem}</span>}{f.sensitive && <Lock size={11} className="adm-lock" aria-hidden />}</span>
                {input(f)}
              </label>
            ))}
          </div>
          {sec.hidden > 0 && <p className="muted small"><Lock size={12} /> {ft.hiddenForYou(sec.hidden)}</p>}
        </div>
      </div>
    </Modal>
  );
}

function SiblingName({ id, categoryId }: { id: number; categoryId: number }) {
  const ft = useFT();
  const portal = usePortal().data;
  const [q] = useQueries({ queries: [{ queryKey: ['record', KR_SPA.ET, id], queryFn: () => api.get<Rec>(`/api/record/${KR_SPA.ET}/${id}`), staleTime: 60_000 }] });
  return (
    <span className="sib-name">
      {q.data ? <FieldValue def={fieldDef(portal, KR_SPA.ET, SCHOOL_FIELD)} value={q.data.values[SCHOOL_FIELD]} /> : `#${id}`}
      <span className="muted small"> · {categoryId === KR_SPA.KR ? ft.krView : ft.mnView}</span>
    </span>
  );
}

export const showsKrCard = (r: Rec) => (r.entityTypeId === 2 && r.categoryId === KR.CAT) || isKrItem(r);
export function useSimpleMode() { return useMode().mode === 'simple'; }
