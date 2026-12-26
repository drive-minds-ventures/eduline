import { isLate } from '../stageDays';
import { StudentTaskButton } from './TaskModal';
import { StudentDates } from './TeamDates';
import { GiveStudentButton } from './Handover';
import { ActiveTeam, StudentWorkspace } from './StudentWorkspace';
import { documentChecked, studentWorkspace } from '../studentActions';
import { createContext, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { Link, useSearchParams } from 'react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  ClipboardList, FileCheck2, Phone, Mail, Copy, ExternalLink, Maximize2, X, ArrowRight, Check, CircleDashed, ChevronDown, ChevronRight, ChevronLeft, Lock, FlaskConical, Pencil, MessageSquare, History, Link2, CircleCheck, School, Plus, MessageCircle, CircleX, SearchX, Clock, RefreshCw, Paperclip, Upload, Smartphone, Route, Info, NotebookPen, FileText,
} from 'lucide-react';
import { api, ApiError } from '../api';
import { isStageChanged, moveProblem, moveRecord } from '../moves';
import { goPath } from '../backend';
import { useT } from '../i18n';
import { usePortal, useUsers, stageInfo, fieldDef, daysSince, shortDate, toLocalInput, pipelineShort, useOtherCheck, useMe, type Me } from '../lib';
import { SocialOnCard } from './social/SocialChats';
import { activityText, activityWords } from '../activity';
import type { StudentActivity } from '@eduline/api';
import { useUX } from '../uxText';
import { effectsOf, waitingOn } from '../nextStep';
import { SP, teamById } from '../../shared/teams';
import { FieldInput, FieldValue, FieldLabel, editable, useSuggestions, useWidget } from './Field';
import { SCHOOL_LIMIT } from '../../shared/krflow';
import { choiceSlot, isHiddenField, topicOf, topicById, TOPICS, OTHER_TOPIC, SHORT_LIST_IBLOCKS, OTHER_SCHOOL_NAME, OTHER_NAME_FIELDS, otherNameFor, type FieldAt } from '../../shared/fieldmeta';
import { phaseOf, SPA_FOR_DEAL, spaSteps } from '../../shared/flows';
import { canChangeFee, isManager, isSeoulDeal, ktOutsider } from '../../shared/perms';
import { splitSubs } from '../fields';
import { PhaseTag } from './Phase';
import { Avatar, Badge, Callout, ErrorBox, EmptyState, errorKind, Modal, Progress, Skeleton, StageBadge, useToast, Drawer, Popover, useMode, plainStage } from './ui';
import { KrDealFlow, KrItemCard, UnpaidTag, showsKrCard, useExtras } from './StudentFlow';
import { FEE_STAGES, FeePanel } from './FeeStatus';
import { DiscountBand, DiscountClosed } from './Discount';
import { DISCOUNT, useDiscountDoor } from '../discount';
import { JourneyBlock } from './Journey';
import { RegistrationInfo } from './RegistrationInfo';
import { RefundPanel } from './RefundPanel';
import { fileStaysHere } from '../../shared/sensitive';
import { isEmpty, nextStage, NO_NEXT_STAGES, bitrixUrl, pipelineOf, type Pipeline, type Portal } from '../../shared/portal';
import { nice } from '../../shared/text';
import { entryRule, guardsBroken, needMet } from '../../shared/process';
import { useSkips } from '../university';
import { useFT } from '../flowText';
import { AdvisorForms } from './AdvisorForms';
import { ContractInfo, NeverRegister, RiskCallout, RiskReason, useContractInfo } from './ContractInfo';
import { StudentDocuments, useChecklists, AppPanel, useAppAccess, useAppLink } from './AppPanel';
import { useAppT } from '../appText';
import { UnsentNotice, type UnsentChange } from './Unsent';
import { SignedInApp } from './SignedInApp';
import { useTask, isWaitStage } from '../taskText';
import { turnOf, type StepWords } from '../../shared/turns';
import { useOrgSetting } from '../rules';
import { ResultTalk } from './ResultTalk';
import { ParentConsentOnCard } from './ParentConsent';
import { useQuestion } from '../questionText';

export interface Rec {
  entityTypeId: number; id: number; title: string; stageId: string; categoryId: number; assignedById: number | null;
  createdTime: string; updatedTime: string; movedTime: string; typeTitle: string; values: Record<string, unknown>; hidden: string[];
  contact: { id: number; name: string; phones: string[]; emails: string[]; values: Record<string, unknown> } | null;
  parent: { entityTypeId: number; id: number; title: string; stageId: string; canRead: boolean } | null;
  children: { entityTypeId: number; id: number; title: string; stageId: string; categoryId: number; typeTitle: string; movedTime?: string }[];
  siblings: { entityTypeId: number; id: number; title: string; stageId: string; categoryId: number; canRead: boolean }[];
  chat: { url: string } | null;
  /** By stage: the names of empty required fields this person may not see, so the consultant has to fill them in. */
  hiddenMissing?: Record<string, string[]>;
  required: Record<string, string[]>; card: { title: string; fields: string[] }[];
  canEdit: boolean; isTest: boolean;
  /** When our copy last read the record from Bitrix24; null when the card came from Bitrix24 itself. */
  syncedAt?: string | null;
  /** Bitrix24's number for the record (ours start at 90,000,000); null until Bitrix24 has made it. */
  bitrixId?: number | null;
  unsent?: UnsentChange[];
  /** A refusal the student hasn't been told of in person yet (ResultTalk). */
  resultWaits?: boolean;
  comments: { id: number; at: string; authorId: number | null; text: string }[];
  activity: StudentActivity[];
  log: { id: number; at: string; actor_name: string; view_as: string | null; action: string; changes: { code: string; label: string; before: unknown; after: unknown }[]; via: string; ok: number; error: string | null }[];
}

/** The "Мэдээлэл" block of a card: folded as a whole by default. Clicking the student's name in the head opens it
 *  and scrolls down to it; `tick` counts those clicks so the tabs know when to jump. */
const InfoCtx = createContext<{ open: boolean; setOpen: (v: boolean) => void; tick: number }>({ open: false, setOpen: () => {}, tick: 0 });

export const recordPath = (r: { entityTypeId: number; id: number }) => `/r/${r.entityTypeId}/${r.id}`;

/** Where a field on this record is filled in, for the picker's option rules (see PICK_RULES). */
const fieldAt = (r: Rec, code: string): FieldAt => ({ et: r.entityTypeId, code, category: r.categoryId });

/** Open a record in the side drawer from anywhere: ?r=<entityTypeId>:<id> */
export function useOpenRecord() {
  const [params, setParams] = useSearchParams();
  return (r: { entityTypeId: number; id: number }) => {
    params.set('r', `${r.entityTypeId}:${r.id}`);
    setParams(params);
  };
}

/** "One by one": the home page's queue, opened student by student in the side panel.
 *  The order is a snapshot taken when it starts, so moving a student on doesn't reshuffle it. */
const FOCUS_KEY = 'et_focus_queue';
export function useStartFocus() {
  const [params, setParams] = useSearchParams();
  return (rows: { entityTypeId: number; id: number }[]) => {
    if (!rows.length) return;
    const keys = rows.map((r) => `${r.entityTypeId}:${r.id}`);
    try { sessionStorage.setItem(FOCUS_KEY, JSON.stringify(keys)); } catch { /* private mode: the bar just won't show */ }
    params.set('r', keys[0]); params.set('focus', '1');
    setParams(params);
  };
}

function FocusBar({ current, onGo, onEnd }: { current: string; onGo: (key: string) => void; onEnd: () => void }) {
  const { t } = useT();
  let keys: string[] = [];
  try { keys = JSON.parse(sessionStorage.getItem(FOCUS_KEY) || '[]'); } catch { keys = []; }
  const i = keys.indexOf(current);
  if (i < 0) return null;
  const last = i === keys.length - 1;
  return (
    <div className="focus-bar" role="navigation" aria-label={t.focusLabel}>
      <span className="focus-count"><b>{t.focusLabel}</b> <span className="tnum">{t.focusProgress(i + 1, keys.length)}</span></span>
      <span className="focus-track" aria-hidden="true"><i style={{ width: `${((i + 1) / keys.length) * 100}%` }} /></span>
      <button className="btn btn-sm btn-ghost" disabled={i === 0} onClick={() => onGo(keys[i - 1])}><ChevronLeft size={15} /> {t.prevStudent}</button>
      {last ? <button className="btn btn-sm btn-primary" onClick={onEnd}><Check size={15} /> {t.finish}</button>
        : <button className="btn btn-sm btn-primary" onClick={() => onGo(keys[i + 1])}>{t.nextStudent} <ChevronRight size={15} /></button>}
    </div>
  );
}

export function RecordDrawer({ me }: { me: Me }) {
  const [params, setParams] = useSearchParams();
  const r = params.get('r');
  if (!r) return null;
  const [et, id] = r.split(':').map(Number);
  const close = () => { params.delete('r'); params.delete('focus'); setParams(params); };
  const go = (key: string) => { params.set('r', key); setParams(params); };
  return (
    <Drawer onClose={close} label="record">
      {params.get('focus') && <FocusBar current={r} onGo={go} onEnd={close} />}
      <RecordView key={r} me={me} et={et} id={id} variant="drawer" onClose={close} />
    </Drawer>
  );
}

function useRecord(et: number, id: number) {
  return useQuery({ queryKey: ['record', et, id], queryFn: () => api.get<Rec>(`/api/record/${et}/${id}`),
    // Until Bitrix24 has every change: its answer, and what its robots did next
    refetchInterval: (s) => (s.state.data?.unsent?.some((c) => c.status === 'waiting') ? 3_000 : false) });
}

export function useRefresh(r: { entityTypeId: number; id: number }) {
  const qc = useQueryClient();
  return () => {
    // Every open card: a step made from a student's deal card changes its SPA item, and the other way round
    qc.invalidateQueries({ queryKey: ['record'] });
    qc.invalidateQueries({ queryKey: ['records'] });
    qc.invalidateQueries({ queryKey: ['mywork'] });
    qc.invalidateQueries({ queryKey: ['contract-info'] });
  };
}

export function RecordView({ me, et, id, variant, onClose }: { me: Me; et: number; id: number; variant: 'page' | 'drawer'; onClose?: () => void }) {
  const q = useRecord(et, id);
  const portal = usePortal().data;
  const { t } = useT();
  if (q.isLoading) return <div className={`record record-${variant}`}><Skeleton lines={5} height={64} /></div>;
  const kind = q.error ? errorKind(q.error) : null;
  // A failed refetch keeps the record on screen (and what is being typed), unless it is gone or closed to them now.
  if (q.error && (!q.data || kind === 'notFound' || kind === 'forbidden')) {
    if (kind === 'notFound' || kind === 'forbidden') {
      const text = kind === 'notFound' ? t.errNotFound : t.errForbidden;
      return (
        <div className={`record record-${variant}`}>
          <EmptyState icon={kind === 'notFound' ? <SearchX size={22} /> : <Lock size={22} />} title={text.title}
            action={<Link className="btn" to="/">{t.backHome}</Link>}>{text.body}</EmptyState>
        </div>
      );
    }
    return <div className={`record record-${variant}`}><ErrorBox error={q.error} onRetry={() => q.refetch()} /></div>;
  }
  const r = q.data!;
  return <RecordLoaded key={recordPath(r)} r={r} me={me} variant={variant} onClose={onClose} portal={portal} />;
}

function RecordLoaded({ r, me, variant, onClose, portal }: { r: Rec; me: Me; variant: 'page' | 'drawer'; onClose?: () => void; portal?: Portal }) {
  const { t } = useT();
  const team = useContext(ActiveTeam);
  const access = useAppAccess();
  const configured = access.data?.configured;
  const outsider = ktOutsider(me.persona); // KT's own person: the number, not the student's papers, chat or dates
  const studentRecord = !outsider && !!(phaseOf(r.entityTypeId) || r.entityTypeId === SP.ALUMNI || r.contact);
  const showRequirements = !outsider && (studentRecord || studentWorkspace(team, r.entityTypeId, r.categoryId, r.stageId));
  const enabled = !!configured && showRequirements;
  const [chat, setChat] = useState<'initial' | 'open' | 'closed'>('initial');
  const open = enabled && chat === 'open';
  const [infoOpen, setInfoOpen] = useState(false);
  const [tick, setTick] = useState(0);
  const reveal = () => { setInfoOpen(true); setTick((n) => n + 1); };
  const pipe = portal ? pipelineOf(portal, r.entityTypeId, r.categoryId) : undefined;
  const done = closedHere(r, portal) && !!journeyEt(r);
  const stack = done ? [] : stackOf(r);
  // The academy (Сургалт) works in classes, not per-school items: its card keeps the journey strip on top.
  const academy = journeyEt(r) === SP.SURGALT;
  const itemCards = usesItemCards(r);
  const simpleMode = useMode().mode === 'simple';
  const requirements = showRequirements ? <WorkflowRequirements r={r} access={access} /> : null;
  const feeAt = r.entityTypeId === 2 && r.categoryId !== 9 ? FEE_STAGES[r.categoryId] : undefined;
  const fee = useExtras(2, feeAt && (r.stageId === feeAt.fee || r.stageId === feeAt.won) ? r.id : undefined).data?.fee;
  const feePanel = <><NeverRegister r={r} /><FeePanel r={r} me={me} fee={fee} />{r.canEdit && <DiscountBand r={r} />}</>;
  const main = showsKrCard(r) ? <KrMain r={r} me={me} pipe={pipe} requirements={requirements} /> : academy || !itemCards ? (
    <>
      <JourneyStrip r={r} />
      <StageTrack r={r} pipe={pipe} />
      <SignedInApp r={r} />
      {feePanel}
      {r.entityTypeId === SP.REFUND && <RefundPanel id={r.id} />}
      {done ? <><NowAt r={r} part="note" /><NowAt r={r} part="stack" /></>
        : r.canEdit ? <NextStep r={r} pipe={pipe} /> : <Callout tone="neutral" icon={<Lock size={18} />}>{t.readOnly}</Callout>}
      <Tabs r={r} me={me} />
    </>
  ) : (
    <>
      <section className="actzone" data-tour="nextstep">
        <ZoneHead requirements={requirements} />
        <SignedInApp r={r} />
        {feePanel}
        {done ? <NowAt r={r} part="stack" />
          : stack.length ? <SchoolStack self={r} items={stack} />
            : <>{!simpleMode && <StageTrack r={r} pipe={pipe} />}{r.canEdit ? <NextStep r={r} pipe={pipe} guided={simpleMode} /> : <Callout tone="neutral" icon={<Lock size={18} />}>{t.readOnly}</Callout>}</>}
        <JourneyBlock r={r} />
      </section>
      <RefZone r={r} me={me}
        map={<><JourneyStrip r={r} />{done && <StageTrack r={r} pipe={pipe} />}{done && <NowAt r={r} part="note" />}</>} />
    </>
  );
  return (
    <InfoCtx.Provider value={{ open: infoOpen, setOpen: setInfoOpen, tick }}>
    <div className={`record record-${variant}${open ? " record-chat-open" : ""}`}>
      <RecordHead chatOpen={open} toggleChat={enabled ? () => setChat(open ? "closed" : "open") : undefined} r={r} me={me} variant={variant} onClose={onClose} onName={reveal} />
      {enabled && chat !== 'initial' && <div className="record-chat" hidden={!open}>
        <StudentWorkspace key={team?.id + recordPath(r)} expanded={open} et={r.entityTypeId} id={r.id} />
      </div>}
      <div className="record-content" hidden={open}>
      <UnsentNotice list={r.unsent} />
      <ResultTalk r={r} />
      <SocialOnCard contactId={r.contact?.id} />
      {enabled && <ParentConsentOnCard et={r.entityTypeId} id={r.id} />}
      {showRequirements && !itemCards && !showsKrCard(r) && <WorkflowRequirements r={r} access={access} />}
      {variant === 'page' ? (
        <div className="record-grid">
          <div className="record-main">{main}</div>
          <aside className="record-rail">{!itemCards && <Facts r={r} />}{studentRecord && <StudentDates r={r} />}<Linked r={r} /></aside>
        </div>
      ) : (
        <div className="record-body">
          {main}
          {studentRecord && <StudentDates r={r} />}
          <Linked r={r} />
          {!itemCards && <Facts r={r} />}
        </div>
      )}
      </div>
    </div>
    </InfoCtx.Provider>
  );
}

/** "Одоо хийх" with the student's documents and forms beside it: staff open these at every stage. */
function ZoneHead({ requirements }: { requirements: ReactNode }) {
  const { t } = useT();
  return <div className="zone-head"><h4 className="zone-label">{t.doNowZone}</h4>{requirements}</div>;
}

/** D2 Korea: the stage cards instead of the long form. Everything else (all fields, notes, history) sits below,
 *  with the fields folded into one block until asked for. */
function KrMain({ r, me, pipe, requirements }: { r: Rec; me: Me; pipe?: Pipeline; requirements: ReactNode }) {
  const { t } = useT();
  return (
    <>
      <section className="actzone" data-tour="nextstep">
        <ZoneHead requirements={requirements} />
        {!r.canEdit && <Callout tone="neutral" icon={<Lock size={18} />}>{t.readOnly}</Callout>}
        {r.entityTypeId === 2 ? <KrDealFlow r={r} me={me} /> : <KrItemCard r={r} me={me} />}
        <JourneyBlock r={r} />
      </section>
      <RefZone r={r} me={me} map={<><JourneyStrip r={r} /><StageTrack r={r} pipe={pipe} /></>} />
    </>
  );
}

/** One folded line of the reference zone: a coloured icon tile says what kind of thing it is at a glance. */
function RefFold({ icon, tone, title, summary, open, onToggle, children }: { icon: ReactNode; tone: string; title: string; summary?: ReactNode; open: boolean; onToggle: () => void; children: ReactNode }) {
  return (
    <section className={`ref-fold ref-${tone} ${open ? 'ref-open' : ''}`}>
      <button className="ref-fold-head" onClick={onToggle} aria-expanded={open}>
        <ChevronRight size={16} className="ref-chev" />
        <span className="ref-ico" aria-hidden>{icon}</span>
        <span className="ref-title">{title}</span>
        {summary !== undefined && <span className="ref-sum">{summary}</span>}
      </button>
      {open && <div className="ref-body">{children}</div>}
    </section>
  );
}

/** The journey in one line: the deal, then each step the student has items in. */
function JourneySummary({ r }: { r: Rec }) {
  const portal = usePortal().data;
  const spaEt = journeyEt(r);
  if (!portal || !spaEt) return null;
  const items = phaseOf(r.entityTypeId) === 'deal' ? r.children.filter((c) => c.entityTypeId === spaEt) : [r, ...r.siblings.filter((x) => x.entityTypeId === spaEt)];
  const deal = phaseOf(r.entityTypeId) === 'deal' ? r.stageId : r.parent?.stageId;
  const dealDone = deal && stageInfo(portal, deal).stage?.semantics === 'success';
  const steps = spaSteps(spaEt).filter((cat) => items.some((x) => x.categoryId === cat))
    .map((cat) => { const n = items.filter((x) => x.categoryId === cat).length; return `${pipelineShort(portal, spaEt, cat)}${n > 1 ? ` ×${n}` : ''}`; });
  return <>{[deal ? `${nice(stageInfo(portal, deal).name)}${dealDone ? ' ✓' : ''}` : null, ...steps].filter(Boolean).join(' → ')}</>;
}

/** Everything that isn't today's work, folded: the journey map, all fields, notes and
 *  history, the app account. Clicking the student's name opens the fields and scrolls to them. */
function RefZone({ r, me, map }: { r: Rec; me: Me; map: ReactNode }) {
  const { t } = useT();
  const a = useAppT();
  const [open, setOpen] = useState<Set<string>>(new Set());
  const toggle = (k: string) => () => setOpen((o) => { const n = new Set(o); if (n.has(k)) n.delete(k); else n.add(k); return n; });
  const appOn = !!useAppAccess().data?.configured;
  const link = useAppLink(r.entityTypeId, r.id, appOn).data;
  const unread = link?.conversation?.unread || 0;
  const { tick } = useContext(InfoCtx);
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!tick || !box.current) return;
    const still = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
    box.current.scrollIntoView({ behavior: still ? 'auto' : 'smooth', block: 'start' });
    box.current.focus({ preventScroll: true });
  }, [tick]);
  const notes = r.comments.length + r.log.length + r.activity.length;
  const simple = useMode().mode === 'simple';
  const [shown, setShown] = useState(false);
  useEffect(() => { if (tick) setShown(true); }, [tick]);
  if (simple && !shown) {
    return <button className="link-btn more-link" data-tour="more" onClick={() => setShown(true)}><ChevronRight size={15} /> {t.moreAbout}</button>;
  }
  return (
    <section className="refzone">
      <h4 className="zone-label">{t.refZone}</h4>
      <RefFold icon={<Route size={16} />} tone="teal" title={t.journeyMap} summary={<JourneySummary r={r} />} open={open.has('map')} onToggle={toggle('map')}>{map}</RefFold>
      <div ref={box} tabIndex={-1} className="ref-details"><Details r={r} tile /></div>
      <MadeDocuments r={r} open={open.has('docs')} onToggle={toggle('docs')} />
      <RefFold icon={<NotebookPen size={16} />} tone="violet" title={t.notesHistory} summary={notes ? String(notes) : t.noneYet} open={open.has('notes')} onToggle={toggle('notes')}><Notes r={r} me={me} /></RefFold>
      {appOn && <RefFold icon={<Smartphone size={16} />} tone="green" title={a.cardTab} open={open.has('app')} onToggle={toggle('app')}
        summary={unread ? <span className="count count-alert">{a.unreadMsgs(unread)}</span> : link?.student ? a.inApp : a.notInApp}>
        <AppPanel hideChat et={r.entityTypeId} id={r.id} /></RefFold>}
      <Dates r={r} />
    </section>
  );
}

type MadeDocument = { id: number; entityTypeId: number; itemId: number; templateId: string; title: string; madeAt: string };

/** The documents robots made for this student (contracts and papers to print), folded; hidden when there are none. */
function MadeDocuments({ r, open, onToggle }: { r: Rec; open: boolean; onToggle: () => void }) {
  const { t, lang } = useT();
  const q = useQuery({
    queryKey: ['made-documents', r.entityTypeId, r.id], staleTime: 60_000, retry: false,
    queryFn: () => api.get<{ items: MadeDocument[] }>(`/api/record/${r.entityTypeId}/${r.id}/made-documents`),
  });
  const items = q.data?.items ?? [];
  if (!items.length) return null;
  return (
    <RefFold icon={<FileText size={16} />} tone="amber" title={t.madeDocs} summary={String(items.length)} open={open} onToggle={onToggle}>
      <p className="muted small">{t.madeDocsHint}</p>
      <ul className="made-docs">
        {items.map((d) => (
          <li key={d.id}>
            <a href={goPath(`/api/documents/${d.id}/pdf`)} target="_blank" rel="noreferrer">{d.title}</a>
            <span className="muted small"> · {shortDate(d.madeAt, lang)}</span>
          </li>
        ))}
      </ul>
    </RefFold>
  );
}

/** D2 Mongolia, D2 Korea and D4 student cards: item cards first, everything else folded below (the academy and
 *  non-student records keep the older card). */
export function usesItemCards(r: Rec) {
  const et = journeyEt(r);
  return !!et && et !== SP.SURGALT;
}

/** "In the app" / "not in the app" as a small chip in the card's head. */
function AppChip({ r }: { r: Rec }) {
  const a = useAppT();
  const { t } = useT();
  const on = !!useAppAccess().data?.configured;
  const link = useAppLink(r.entityTypeId, r.id, on);
  if (!on || link.isLoading || link.error) return null;
  return link.data?.student
    ? <span className="head-chip head-chip-ok" title={a.inApp}><Smartphone size={12} /> {t.appYes}</span>
    : <span className="head-chip head-chip-warn" title={`${a.notInApp}. ${a.notInAppHint}`}><Smartphone size={12} /> {t.appNo}</span>;
}

// ---------------- head
function RecordHead({ r, me, variant, onClose, onName, chatOpen, toggleChat }: { chatOpen: boolean; toggleChat?: () => void; r: Rec; me: Me; variant: 'page' | 'drawer'; onClose?: () => void; onName: () => void }) {
  const { t } = useT();
  const toast = useToast();
  const portal = usePortal().data;
  const s = stageInfo(portal, r.stageId);
  const users = useUsers().data;
  const name = r.contact?.name || r.title;
  const copy = (v: string) => { navigator.clipboard?.writeText(v).then(() => toast(`${t.copied}: ${v}`)); };
  // A confirmed contract means the student is past the deal: its card says "after the contract", like its items
  const phase = phaseOf(r.entityTypeId) === 'deal' && journeyEt(r) && s.stage?.semantics === 'success' ? 'spa' : phaseOf(r.entityTypeId);
  const compact = usesItemCards(r);
  const owner = users?.find((u) => u.id === r.assignedById)?.name;
  const contactIcons = compact && (r.contact?.phones.length || r.contact?.emails.length || r.chat || toggleChat) ? (
    <div className="head-contacts">
      {toggleChat ? <button type="button" data-tour="chat" className={`icon-btn head-icon head-chat ${chatOpen ? 'on' : ''}`} aria-expanded={chatOpen} onClick={toggleChat} title={chatOpen ? t.closeChat : t.openChat} aria-label={chatOpen ? t.closeChat : t.openChat}><MessageCircle size={18} /></button>
        : r.chat && <a className="icon-btn head-icon head-chat" href={r.chat.url} target="_blank" rel="noreferrer noopener" title={t.openChatHint} aria-label={t.openChat}><MessageCircle size={18} /></a>}
      {r.contact?.phones.map((ph) => <button key={ph} type="button" className="icon-btn head-icon" onClick={() => copy(ph)} title={`${ph} · ${t.copy}`} aria-label={`${ph} · ${t.copy}`}><Phone size={17} /></button>)}
      {r.contact?.emails.map((e) => <button key={e} type="button" className="icon-btn head-icon" onClick={() => copy(e)} title={`${e} · ${t.copy}`} aria-label={`${e} · ${t.copy}`}><Mail size={17} /></button>)}
    </div>
  ) : null;
  return (
    <header className={`record-head ${compact ? 'record-head-compact' : ''}`} data-tour="record-head">
      <Avatar name={name} size={variant === 'page' ? 52 : 44} />
      <div className="record-title">
        {compact && <h1>{chatOpen ? name : <button className="record-name" onClick={onName} title={t.goToInfo}>{name}</button>}</h1>}
        <div className="eyebrow eyebrow-row">
          {phase && <PhaseTag phase={phase} />}
          {compact ? <span>{nice(r.typeTitle) === 'Deals' && s.pipeline ? nice(s.pipeline.name) : nice(r.typeTitle)}</span>
            : <span>{s.pipeline && nice(s.pipeline.name).startsWith(nice(r.typeTitle)) ? nice(s.pipeline.name) : `${nice(r.typeTitle)} · ${s.pipeline ? nice(s.pipeline.name) : ''}`}</span>}
          {compact && owner && <span className="head-owner">· {owner}</span>}
          {compact && <AppChip r={r} />}
        </div>
        {!compact && <h1>{chatOpen ? name : <button className="record-name" onClick={onName} title={t.goToInfo}>{name}</button>}</h1>}
        <div className="record-badges">
          {!journeyEt(r) && <StageBadge info={s} showStep />}
          {r.isTest && <Badge tone="violet"><FlaskConical size={12} /> {t.testRecord}</Badge>}
          <UnpaidTag dealId={r.entityTypeId === 2 ? r.id : r.parent?.id} stageId={r.entityTypeId === 2 ? r.stageId : r.parent?.stageId} />
          {!r.canEdit && <Badge><Lock size={12} /> {t.readOnlyTag}</Badge>}
        </div>
        {!compact && (r.contact?.phones.length || r.contact?.emails.length || r.chat || toggleChat) ? (
          <div className="contact-actions">
            {toggleChat ? <button type="button" data-tour="chat" className="contact-pill contact-chat" aria-expanded={chatOpen} onClick={toggleChat}>
              <MessageCircle size={14} /> {chatOpen ? t.closeChat : t.openChat}
            </button> : r.chat && <a className="contact-pill contact-chat" href={r.chat.url} target="_blank" rel="noreferrer noopener" title={t.openChatHint}><MessageCircle size={14} /> {t.openChat}</a>}
            {r.contact?.phones.map((p) => (
              <span key={p} className="contact-pill">
                <a href={`tel:${p.replace(/\s/g, '')}`}><Phone size={14} /> {p}</a>
                <button className="icon-btn icon-btn-xs" onClick={() => copy(p)} title={t.copy} aria-label={t.copy}><Copy size={13} /></button>
              </span>
            ))}
            {r.contact?.emails.map((e) => (
              <span key={e} className="contact-pill">
                <a href={`mailto:${e}`}><Mail size={14} /> {e}</a>
                <button className="icon-btn icon-btn-xs" onClick={() => copy(e)} title={t.copy} aria-label={t.copy}><Copy size={13} /></button>
              </span>
            ))}
          </div>
        ) : null}
      </div>
      {contactIcons}
      <div className="record-head-actions">
        {r.canEdit && !ktOutsider(me.persona) && <GiveStudentButton dealId={r.entityTypeId === 2 ? r.id : r.parent?.id} categoryId={r.entityTypeId === 2 ? r.categoryId : undefined} name={name} />}
        {r.syncedAt && me.actual.appRole !== 'viewer' && <SyncButton r={r} />}
        {me.actual.appRole !== 'viewer' && <StudentTaskButton student={{ entityTypeId: r.entityTypeId, id: r.id, name }} />}
        {r.bitrixId !== null && <a className="icon-btn" href={bitrixUrl(me.config.portalUrl, r.entityTypeId, r.bitrixId ?? r.id)} target="_blank" rel="noreferrer noopener" title={t.openInBitrix} aria-label={t.openInBitrix}><ExternalLink size={18} /></a>}
        {variant === 'drawer' && <Link className="icon-btn" to={recordPath(r)} title={t.openFull} aria-label={t.openFull}><Maximize2 size={18} /></Link>}
        {onClose && <button className="icon-btn" onClick={onClose} title={t.close} aria-label={t.close}><X size={20} /></button>}
      </div>
    </header>
  );
}

/** "Synced 3 min ago ⟳": when our copy last read this student from Bitrix24, and a click reads them again now (the
 *  record, the contact and the student's other deals and items). Changes made in Bitrix24 itself otherwise show
 *  within seconds, or within 15 minutes if Bitrix24's notice was lost. */
function SyncButton({ r }: { r: Rec }) {
  const { t } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const pull = useMutation({
    mutationFn: () => api.post<Rec>(`/api/record/${r.entityTypeId}/${r.id}/pull`, {}),
    onSuccess: (rec) => {
      qc.setQueryData(['record', r.entityTypeId, r.id], rec);
      qc.invalidateQueries({ queryKey: ['record'] });
      qc.invalidateQueries({ queryKey: ['records'] });
      qc.invalidateQueries({ queryKey: ['mywork'] });
      toast(t.syncDone);
    },
    onError: () => toast(t.syncFailed, 'error'),
  });
  const minutes = Math.max(0, Math.floor((Date.now() - new Date(r.syncedAt!).getTime()) / 60_000));
  const ago = t.syncedAgo(minutes);
  return (
    <button className="sync-btn" onClick={() => pull.mutate()} disabled={pull.isPending} title={`${ago}. ${t.syncNow}`} aria-label={`${ago}. ${t.syncNow}`}>
      <span>{ago}</span><RefreshCw size={15} className={pull.isPending ? 'spin' : undefined} />
    </button>
  );
}

// ---------------- stage track
function StageTrack({ r, pipe }: { r: Rec; pipe?: Pipeline }) {
  const { t } = useT();
  const simple = useMode().mode === 'simple';
  const skip = useSkips(usePortal().data)(r).stages;
  if (!pipe) return null;
  // A stage only another university's students pass (Soongsil's property contract) isn't on this student's road
  const steps = pipe.stages.filter((s) => s.semantics !== 'failure' && (!skip.has(s.id) || s.id === r.stageId));
  const here = steps.findIndex((s) => s.id === r.stageId);
  const failed = pipe.stages.find((s) => s.id === r.stageId && s.semantics === 'failure');
  const d = daysSince(r.movedTime);
  return (
    <div className="track" data-tour="track">
      <div className="track-bar">
        {steps.map((s, i) => (
          <span key={s.id} className={`track-step ${i < here ? 'done' : i === here ? 'now' : ''}`} title={nice(s.name)} />
        ))}
      </div>
      <div className="track-meta">
        {failed ? <span className="track-failed">{nice(failed.name)}</span>
          : simple ? <span>{plainStage(nice(steps[here]?.name || ''))}</span>
            : <span><b>{here + 1}</b>/{steps.length} · {nice(steps[here]?.name)}</span>}
        <span className={isLate(steps[here]?.id || '', d) ? 'text-warning' : 'muted'}>{t.inStageFor(d)}</span>
      </div>
    </div>
  );
}

/** "Waiting on others" only for people who don't do that step themselves (the accountant, the translator, managers). */
function useWaiting() {
  const me = useMe().data;
  const mine = me?.persona.teams.some((id) => { const w = teamById(id)?.workspace; return w === 'payments' || w === 'documents'; });
  return (r: Rec) => (!mine && me?.persona.role === 'staff' ? waitingOn(r) : null);
}

// ---------------- next step
const PROPERTY_STAGE = 'DT1046_25:UC_BKCXGD', PROPERTY_SCAN = 'UF_CRM_11_1792220333406';

function NextStep({ r, pipe, guided }: { r: Rec; pipe?: Pipeline; guided?: boolean }) {
  const { t } = useT();
  const ux = useUX();
  const simple = useMode().mode === 'simple';
  const waiting = useWaiting()(r);
  const portal = usePortal().data;
  const toast = useToast();
  const refresh = useRefresh(r);
  const current = pipe?.stages.find((s) => s.id === r.stageId);
  const skips = useSkips(portal)(r);
  const next = pipe && current?.semantics === 'process' ? nextStage(pipe, r.stageId, skips.stages) : undefined;
  const [draft, setDraft] = useState<Record<string, unknown>>({});
  const [target, setTarget] = useState<string | null>(null);
  const [menu, setMenu] = useState(false);
  const [showFilled, setShowFilled] = useState(false);
  const [step, setStep] = useState(0);
  const who = useMe().data;
  const manager = !!who && isManager(who.persona);
  const task = useTask();
  const question = useQuestion();
  const typeOf = (code: string) => fieldDef(portal, r.entityTypeId, code)?.type;
  const valueOf = (code: string) => (code in draft ? draft[code] : r.values[code]);
  const req = next ? r.required[next.id] || [] : [];
  // Intake year and season are filled in with the season everyone is applying for, unless someone changes them
  const suggestions = useSuggestions(Object.fromEntries(req.filter((c) => isEmpty(r.values[c], typeOf(c))).map((c) => [c, fieldDef(portal, r.entityTypeId, c)])));
  useEffect(() => { setDraft({}); setTarget(null); setStep(0); setRisk(undefined); }, [r.stageId, r.id]);
  useEffect(() => { if (Object.keys(suggestions).length) setDraft((d) => ({ ...suggestions, ...d })); }, [JSON.stringify(suggestions)]); // eslint-disable-line react-hooks/exhaustive-deps
  const contract = useContractInfo(r.entityTypeId, r.id, next?.id);
  const missingNow = req.filter((c) => isEmpty(r.values[c], typeOf(c)));
  const filledNow = req.filter((c) => !isEmpty(r.values[c], typeOf(c)));
  const stillMissing = req.filter((c) => isEmpty(valueOf(c), typeOf(c)));
  const canFill = (c: string) => editable(fieldDef(portal, r.entityTypeId, c));
  // A file is added on the spot (FileField) and saved at once, so it is never part of the draft
  const isFile = (c: string) => typeOf(c) === 'file';
  // What Bitrix24's trigger waits for before it moves the student on by itself (from the configuration export).
  // Shown as a hint, never required: some students take another path (a school without an interview).
  // When a stage that doesn't apply was passed over, Bitrix24 still walks the student through it (a robot moves them
  // straight on), so the hint is what moves them into that stage, not the other university's question.
  const through = pipe && next ? nextStage(pipe, r.stageId) : undefined;
  const rule = next ? entryRule(portal, r.entityTypeId, through?.id ?? next.id, r.stageId) : null;
  const autoNeeds = (rule?.need || []).filter((n) => !req.includes(n.code) && !skips.fields.has(n.code) && (canFill(n.code) || isFile(n.code)) && !needMet(n, r.values[n.code], typeOf(n.code)));
  // Soongsil's signed property contract: Bitrix24 waits only for the answer that it was made, so its scan is asked here
  const scan = r.stageId === PROPERTY_STAGE && PROPERTY_SCAN in r.values && !skips.fields.has(PROPERTY_SCAN) && !req.includes(PROPERTY_SCAN) ? PROPERTY_SCAN : undefined;
  const broken = guardsBroken(rule, { ...r.values, ...draft });

  // The guided form's last page: files this step can take, none of them required
  const files = [...autoNeeds.map((n) => n.code).filter(isFile), ...(scan ? [scan] : [])];
  const fileRows = (codes: string[]) => (
    <div className="req-list">
      {codes.map((code) => {
        const ok = !isEmpty(r.values[code], 'file');
        return (
          <div key={code} className={`req-row ${ok ? 'req-ok' : ''}`}>
            <span className="req-icon">{ok ? <Check size={14} /> : <CircleDashed size={14} />}</span>
            <span className="req-label"><FieldLabel et={r.entityTypeId} code={code} /></span>
            <span className="req-input"><FileField r={r} code={code} /></span>
          </div>
        );
      })}
    </div>
  );

  // A visa risk the server found in answers not saved yet; the saved ones come with the contract's details
  const [risk, setRisk] = useState<string[]>();
  const move = useMutation({
    mutationFn: (b: { stageId: string; fields: Record<string, unknown>; reason?: string }) => moveRecord(r, r.stageId, b.stageId, b.fields, b.reason),
    onSuccess: (_d, b) => { toast(t.moved(stageInfo(portal, b.stageId).name)); setTarget(null); refresh(); },
    onError: (e) => {
      if (e instanceof ApiError && e.code === 'visa_risk') return setRisk(e.data.about);
      toast(e instanceof ApiError && e.data?.missing ? `${t.fillBeforeMove(e.data.missing.length)}` : moveProblem(e, portal, t), 'error');
      if (isStageChanged(e)) { setTarget(null); refresh(); }
    },
  });
  const save = useMutation({
    mutationFn: () => api.patch(`/api/record/${r.entityTypeId}/${r.id}`, { fields: draft }),
    onSuccess: () => { toast(t.saved); refresh(); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const fillTest = async (stageId: string) => {
    try {
      const res = await api.post<{ values: Record<string, unknown>; skipped: string[] }>(`/api/test/fill/${r.entityTypeId}/${r.id}`, { stageId });
      setDraft((d) => ({ ...d, ...res.values }));
      if (res.skipped.length) toast(`${t.fillInBitrix}: ${res.skipped.map((c) => fieldDef(portal, r.entityTypeId, c)?.label || c).join(', ')}`, 'error');
    } catch (e) { toast((e as Error).message, 'error'); }
  };

  if (!pipe || !current) return null;
  if (current.semantics !== 'process') {
    return <Callout tone={current.semantics === 'success' ? 'success' : 'neutral'} title={nice(current.name)}>{t.closedStage}</Callout>;
  }
  // The fee or the documents are another team's turn: say so plainly instead of offering a move
  const waitingCallout = waiting ? <Callout tone="neutral" icon={<Clock size={18} />}>{waiting === 'fee' ? ux.waitFeeCard : ux.waitDocsCard}</Callout> : null;
  if (waiting && simple) return waitingCallout;
  // Where a person decides what follows there are no questions to ask, only the list of stages: the full view has it
  const decide = NO_NEXT_STAGES.has(r.stageId);
  if (guided && !decide) {
    // One question at a time, like a paper form: choices go on by themselves, typed answers with "Next"
    const questions = next ? [...missingNow.filter((c) => canFill(c) || isFile(c)), ...autoNeeds.filter((n) => !isFile(n.code)).map((n) => n.code)] : [];
    const qi = Math.min(step, questions.length);
    const code = questions[qi];
    const def = code ? fieldDef(portal, r.entityTypeId, code) : undefined;
    const picks = def?.type === 'boolean' || def?.type === 'enumeration';
    const answered = !!code && !isEmpty(valueOf(code), def?.type);
    const onlyRobot = req.length === 0 && autoNeeds.some((n) => !isFile(n.code));
    if (waiting) return <div className="guided"><p className="guided-wait"><Clock size={18} /> {waiting === 'fee' ? ux.waitFeeCard : ux.waitDocsCard}</p></div>;
    if (!next) return <div className="guided"><p className="guided-wait">{t.lastStage}</p></div>;
    return (
      <section className="guided">
        <RegistrationInfo r={r} />
        <h2 className="guided-task">{task(next.id) || nice(next.name)}</h2>
        {code && def ? (
          <div className="guided-q" key={code}>
            {questions.length > 1 && <div className="guided-count">{t.questionOf(qi + 1, questions.length)}</div>}
            <label className="guided-label" htmlFor={`gq-${code}`} title={nice(def.label)}>{question(r.entityTypeId, code, def.label)}</label>
            <div className="guided-input">
              {def.type === 'file' ? <FileField r={r} code={code} /> : canFill(code) ? <FieldInput at={fieldAt(r, code)} id={`gq-${code}`} def={def} value={valueOf(code)} autoFocus
                onChange={(v) => { setDraft({ ...draft, [code]: v }); if (picks && !isEmpty(v, def.type)) setStep(qi + 1); }} />
                : <span className="muted">{t.fillInBitrix}</span>}
            </div>
            <div className="guided-nav">
              {qi > 0 && <button className="link-btn" onClick={() => setStep(qi - 1)}><ChevronLeft size={15} /> {t.back}</button>}
              {!picks && <button className="btn btn-primary btn-lg" disabled={!answered} onClick={() => setStep(qi + 1)}>{t.nextQ} <ArrowRight size={16} /></button>}
            </div>
          </div>
        ) : (
          <div className="guided-q">
            <ContractInfo id={r.id} state={contract} />
            {files.length > 0 && fileRows(files)}
            {questions.length > 0 && <p className="guided-done"><CircleCheck size={18} /> {t.allAnswered}</p>}
            <div className="guided-nav">
              {qi > 0 && <button className="link-btn" onClick={() => setStep(qi - 1)}><ChevronLeft size={15} /> {t.back}</button>}
              {onlyRobot
                ? <button className="btn btn-primary btn-lg nextstep-cta" disabled={save.isPending} onClick={() => save.mutate()}>{t.saveOnly} <Check size={16} /></button>
                : <button className="btn btn-primary btn-lg nextstep-cta" disabled={move.isPending || stillMissing.length > 0 || contract.left !== 0 || contract.blocked} onClick={() => setTarget(next.id)}>{t.doneGo} <ArrowRight size={16} /></button>}
              {manager && !onlyRobot && !contract.never && (stillMissing.length > 0 || contract.left !== 0 || contract.blocked) && <button className="link-btn" onClick={() => setTarget(next.id)}>{t.goOnAnyway}</button>}
            </div>
          </div>
        )}
        {target && <MoveConfirm r={r} stageId={target} draft={draft} setDraft={setDraft} busy={move.isPending}
          onCancel={() => { setTarget(null); setRisk(undefined); }} risk={risk ?? (target === next?.id ? contract.risk : undefined)}
          onConfirm={(fields, reason) => move.mutate({ stageId: target, fields, reason })} fillTest={r.isTest ? fillTest : undefined} />}
      </section>
    );
  }
  const process = pipe.stages.filter((s) => s.semantics === 'process' && s.id !== r.stageId && !skips.stages.has(s.id));
  const failures = pipe.stages.filter((s) => s.semantics !== 'process' && s.id !== r.stageId);

  return (
    <section className="nextstep" data-tour="nextstep">
      {waitingCallout}
      <header className="nextstep-head">
        <div>
          <div className="eyebrow eyebrow-brand">{t.doNowEyebrow}</div>
          {next ? <h2 className="nextstep-target">{task(next.id) || <><ArrowRight size={18} /> {nice(next.name)}</>}</h2> : <h2>{decide ? t.noAutoNext : t.lastStage}</h2>}
          {next && task(next.id) && <div className="nextstep-to muted small"><ArrowRight size={13} /> {nice(next.name)}</div>}
        </div>
        <Popover open={menu} setOpen={setMenu} align="right" width={300}
          trigger={<button className="link-btn nextstep-other" data-tour="other-stage" onClick={() => setMenu(!menu)}>{t.otherStage} <ChevronDown size={14} /></button>}>
          <div className="menu">
            <div className="menu-label">{t.moveStages}</div>
            {process.map((s) => <button key={s.id} className="menu-item" onClick={() => { setMenu(false); setTarget(s.id); }}><span className="stage-dot" style={{ background: s.color || undefined }} />{nice(s.name)}</button>)}
            {failures.length > 0 && <div className="menu-label">{t.closeStages}</div>}
            {failures.map((s) => <button key={s.id} className={`menu-item ${s.semantics === 'failure' ? 'menu-danger' : ''}`} onClick={() => { setMenu(false); setTarget(s.id); }}><span className="stage-dot" style={{ background: s.color || undefined }} />{nice(s.name)}</button>)}
          </div>
        </Popover>
      </header>

      {next && (
        <>
          {missingNow.length > 0 && (
            <div className="req-list">
              {missingNow.map((code, i) => {
                const def = fieldDef(portal, r.entityTypeId, code);
                const ok = !isEmpty(valueOf(code), def?.type);
                return (
                  <label key={code} className={`req-row ${ok ? 'req-ok' : ''}`}>
                    <span className="req-icon req-num">{ok ? <Check size={14} /> : i + 1}</span>
                    <span className="req-label"><FieldLabel et={r.entityTypeId} code={code} label={def?.label} />{code in suggestions && draft[code] === suggestions[code] && <span className="suggest-tag">{t.suggested}</span>}</span>
                    <span className="req-input">
                      {def?.type === 'file' ? <FileField r={r} code={code} />
                        : def && canFill(code) ? <FieldInput at={fieldAt(r, code)} id={`ns-${code}`} def={def} value={valueOf(code)} onChange={(v) => setDraft({ ...draft, [code]: v })} />
                        : <span className="muted small">{t.fillInBitrix}</span>}
                    </span>
                  </label>
                );
              })}
            </div>
          )}
          {autoNeeds.length > 0 && (
            <div className="stack-sm">
              <p className="muted small">{t.autoMoves}</p>
              <div className="req-list">
                {autoNeeds.map(({ code, value }) => {
                  const def = fieldDef(portal, r.entityTypeId, code);
                  const ok = needMet({ code, value }, valueOf(code), def?.type);
                  const want = value !== undefined && def?.type !== 'boolean' ? def?.items?.find((o) => o.id === value)?.value : undefined;
                  return (
                    <label key={code} className={`req-row ${ok ? 'req-ok' : ''}`}>
                      <span className="req-icon">{ok ? <Check size={14} /> : <CircleDashed size={14} />}</span>
                      <span className="req-label"><FieldLabel et={r.entityTypeId} code={code} label={def?.label} />{want && <span className="suggest-tag">{nice(want)}</span>}</span>
                      <span className="req-input">{def?.type === 'file' ? <FileField r={r} code={code} /> : def && <FieldInput at={fieldAt(r, code)} id={`ns-${code}`} def={def} value={valueOf(code)} onChange={(v) => setDraft({ ...draft, [code]: v })} />}</span>
                    </label>
                  );
                })}
              </div>
            </div>
          )}
          {scan && fileRows([scan])}
          <ContractInfo id={r.id} state={contract} />
          <RegistrationInfo r={r} />
          {rule?.byForms && rule.need.length === 0 && <p className="muted small">{t.movesByForms}</p>}
          {broken.length > 0 && (
            <Callout tone="warning">{t.guardBroken(broken.map((g) => {
              const def = fieldDef(portal, r.entityTypeId, g.code);
              return `${def?.label || g.code}: ${nice(def?.items?.find((o) => o.id === g.value)?.value || g.value)}`;
            }).join('; '))}</Callout>
          )}
          {filledNow.length > 0 && (
            <button className="link-btn" onClick={() => setShowFilled(!showFilled)}>
              {showFilled ? <ChevronDown size={14} /> : <ChevronRight size={14} />} {t.filled} ({filledNow.length})
            </button>
          )}
          {showFilled && (
            <dl className="kv kv-compact">
              {filledNow.map((code) => <FragmentKV key={code} label={<FieldLabel et={r.entityTypeId} code={code} />}><EditableField r={r} code={code} /></FragmentKV>)}
            </dl>
          )}
          <div className="nextstep-actions">
            <button className="btn btn-primary btn-lg nextstep-cta" disabled={move.isPending || stillMissing.length > 0 || contract.left !== 0 || contract.blocked} onClick={() => setTarget(next.id)}
              title={stillMissing.length + (contract.left ?? 0) ? t.fillBeforeMove(stillMissing.length + (contract.left ?? 0)) : undefined}>
              {Object.keys(draft).length ? t.saveAndMove : t.moveTo(nice(next.name))} <ArrowRight size={16} />
            </button>
            {Object.keys(draft).length > 0 && <button className="btn" disabled={save.isPending} onClick={() => save.mutate()}>{t.saveOnly}</button>}
            {r.isTest && <button className="btn btn-ghost" onClick={() => fillTest(next.id)}><FlaskConical size={15} /> {t.fillTest}</button>}
            {stillMissing.length + (contract.left ?? 0) > 0 && <span className="muted small nextstep-left">{t.leftToFill(stillMissing.length + (contract.left ?? 0))}</span>}
            {manager && !contract.never && (stillMissing.length + (contract.left ?? 0) > 0 || contract.blocked) && <button className="link-btn" onClick={() => setTarget(next.id)}>{t.goOnAnyway}</button>}
          </div>
        </>
      )}

      {target && <MoveConfirm r={r} stageId={target} draft={draft} setDraft={setDraft} busy={move.isPending}
        onCancel={() => { setTarget(null); setRisk(undefined); }} risk={risk ?? (target === next?.id ? contract.risk : undefined)}
          onConfirm={(fields, reason) => move.mutate({ stageId: target, fields, reason })} fillTest={r.isTest ? fillTest : undefined} />}
    </section>
  );
}

function MoveConfirm({ r, stageId, draft, setDraft, onCancel, onConfirm, busy, fillTest, risk }: {
  r: Rec; stageId: string; draft: Record<string, unknown>; setDraft: (d: Record<string, unknown>) => void;
  onCancel: () => void; onConfirm: (f: Record<string, unknown>, reason?: string) => void; busy: boolean; fillTest?: (s: string) => Promise<void>;
  /** Visa answers that need a manager's reason before the contract. */
  risk?: string[];
}) {
  const { t } = useT();
  const portal = usePortal().data;
  const info = stageInfo(portal, stageId);
  const typeOf = (c: string) => fieldDef(portal, r.entityTypeId, c)?.type;
  const req = r.required[stageId] || [];
  const missing = req.filter((c) => isEmpty(r.values[c], typeOf(c)));
  const still = missing.filter((c) => isEmpty(c in draft ? draft[c] : r.values[c], typeOf(c)));
  const danger = info.stage?.semantics === 'failure';
  const ux = useUX();
  const unseen = r.hiddenMissing?.[stageId] || [];
  const owner = useUsers().data?.find((u) => u.id === r.assignedById)?.name || '';
  const me = useMe().data;
  const manager = !!me && isManager(me.persona);
  const [reason, setReason] = useState('');
  return (
    <Modal title={ux.sheetTitle(info.name)} onClose={onCancel} size="md"
      footer={<>
        {fillTest && still.length > 0 && <button className="btn btn-ghost" onClick={() => fillTest(stageId)}><FlaskConical size={15} /> {t.fillTest}</button>}
        <button className="btn" onClick={onCancel}>{t.cancel}</button>
        <button className={`btn ${danger ? 'btn-danger' : 'btn-primary'}`} disabled={busy || ((still.length > 0 || unseen.length > 0) && !manager) || (!!risk && (!manager || !reason.trim()))} onClick={() => onConfirm(draft, risk ? reason.trim() : undefined)}>{(still.length > 0 || unseen.length > 0) && manager ? t.goOnAnyway : ux.sheetYes}</button>
      </>}>
      <div className="stack">
        <div className="move-pair"><StageBadge info={stageInfo(portal, r.stageId)} /><ArrowRight size={16} /><StageBadge info={info} /></div>
        <div className="sheet-effects">
          <b>{ux.sheetAfter}</b>
          <ul>{effectsOf(stageId, info.stage?.semantics, ux).map((x) => <li key={x}>{x}</li>)}</ul>
          <p className="muted small">{ux.sheetNote}</p>
        </div>
        {unseen.length > 0 && <Callout tone="warning">{t.hiddenMissing(unseen.length, unseen.map(nice).join(', '), owner)}</Callout>}
        {risk && <RiskCallout about={risk} manager={manager} />}
        {risk && manager && <RiskReason value={reason} onChange={setReason} />}
        {missing.length > 0 && (
          <div className="req-list">
            {missing.map((code) => {
              const def = fieldDef(portal, r.entityTypeId, code);
              const v = code in draft ? draft[code] : r.values[code];
              return (
                <label key={code} className={`req-row ${!isEmpty(v, def?.type) ? 'req-ok' : ''}`}>
                  <span className="req-icon">{!isEmpty(v, def?.type) ? <Check size={14} /> : <CircleDashed size={14} />}</span>
                  <span className="req-label"><FieldLabel et={r.entityTypeId} code={code} label={def?.label} /></span>
                  <span className="req-input">{def?.type === 'file' ? <FileField r={r} code={code} /> : def && editable(def) ? <FieldInput at={fieldAt(r, code)} def={def} value={v} onChange={(x) => setDraft({ ...draft, [code]: x })} /> : <span className="muted small">{t.fillInBitrix}</span>}</span>
                </label>
              );
            })}
          </div>
        )}
      </div>
    </Modal>
  );
}

// ---------------- tabs: details and notes
export function Tabs({ r, me }: { r: Rec; me: Me }) {
  const { t } = useT();
  const [tab, setTab] = useState<'details' | 'notes' | 'app'>('details');
  const a = useAppT();
  // The mobile app's side of this student (account, chat), when the app server is connected
  const appOn = !!useAppAccess().data?.configured;
  const link = useAppLink(r.entityTypeId, r.id, appOn).data;
  const inApp = !!link?.student;
  const unread = link?.conversation?.unread || 0;
  const { tick } = useContext(InfoCtx);
  const box = useRef<HTMLDivElement>(null);
  const jump = useRef(false);
  useEffect(() => { if (tick) { setTab('details'); jump.current = true; } }, [tick]);
  useEffect(() => {
    if (!jump.current || tab !== 'details' || !box.current) return;
    jump.current = false;
    const still = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
    box.current.scrollIntoView({ behavior: still ? 'auto' : 'smooth', block: 'start' });
    box.current.focus({ preventScroll: true });
  });
  return (
    <div className="record-tabs" ref={box} tabIndex={-1}>
      <div className="tabs" role="tablist" data-tour="tabs">
        <button role="tab" aria-selected={tab === 'details'} onClick={() => setTab('details')}>{t.details}</button>
        <button role="tab" aria-selected={tab === 'notes'} onClick={() => setTab('notes')}>{t.notesHistory} <span className="count">{r.comments.length + r.log.length + r.activity.length}</span></button>
        {appOn && <button role="tab" aria-selected={tab === 'app'} onClick={() => setTab('app')}>{a.cardTab}{inApp && <span className="app-dot" aria-label={a.inApp} title={a.inApp} />}{unread > 0 && tab !== 'app' && <span className="count count-alert" title={a.unreadMsgs(unread)}>{unread}</span>}</button>}
      </div>
      {tab === 'details' ? <Details r={r} /> : tab === 'notes' ? <Notes r={r} me={me} /> : <AppPanel hideChat et={r.entityTypeId} id={r.id} />}
    </div>
  );
}

const FragmentKV = ({ label, children }: { label: ReactNode; children: ReactNode }) => <><dt>{label}</dt><dd>{children}</dd></>;

function Details({ r, tile }: { r: Rec; tile?: boolean }) {
  const { t, lang } = useT();
  const portal = usePortal().data;
  const [showEmpty, setShowEmpty] = useState(false);
  const defs = portal?.fields[String(r.entityTypeId)] || {};
  const typeOf = (c: string) => fieldDef(portal, r.entityTypeId, c)?.type;
  // Another university's questions (Soongsil's property contract) stay out unless someone already answered them
  const skips = useSkips(portal)(r);
  const usable = (c: string) => c in r.values && !r.hidden.includes(c) && c !== 'TITLE' && !isHiddenField(defs[c])
    && !(skips.fields.has(c) && isEmpty(r.values[c], defs[c]?.type));

  const layout = useMemo(() => {
    // University choices: "Сонгосон сургууль" = 1st choice, then "2 дахь сургууль сонгох"… up to 5, with major and language
    const slots = new Map<number, { school?: string; major?: string; lang?: string }>();
    for (const [code, d] of Object.entries(defs)) {
      if (!usable(code)) continue;
      const sl = choiceSlot(d.label);
      if (sl) slots.set(sl.n, { ...(slots.get(sl.n) || {}), [sl.part]: code });
    }
    const slotCodes = new Set([...slots.values()].flatMap((x) => Object.values(x)));
    const cardFields = r.card.flatMap((s) => s.fields).filter(usable);
    const intake = slots.size ? cardFields.filter((c) => topicOf(defs[c]?.label || '', typeOf(c)).id === 'intake') : [];
    // "Бусад" school names never stand alone: they appear beside their school (choice card, or right after it)
    const used = new Set([...slotCodes, ...intake, ...OTHER_NAME_FIELDS]);
    const checklists: { title: string; fields: string[] }[] = [];
    const topics = new Map<string, string[]>();
    for (const s of r.card) {
      const fields = s.fields.filter((c) => usable(c) && !used.has(c));
      if (!fields.length) continue;
      const bools = fields.filter((c) => typeOf(c) === 'boolean');
      if (bools.length >= Math.max(2, fields.length * 0.6)) { checklists.push({ title: s.title, fields }); continue; }
      for (const c of fields) {
        if (!c.startsWith('UF_') && c !== 'COMMENTS' && c !== 'ASSIGNED_BY_ID') continue;
        const tp = c.startsWith('UF_') ? topicOf(defs[c]?.label || '', typeOf(c)).id : 'other';
        topics.set(tp, [...(topics.get(tp) || []), c]);
        const nm = otherNameFor(c);
        if (nm && usable(nm)) topics.set(tp, [...topics.get(tp)!, nm]);
      }
    }
    const order = [...TOPICS, OTHER_TOPIC];
    return { slots, intake, checklists, topics: order.filter((tp) => topics.has(tp.id)).map((tp) => ({ topic: tp, fields: topics.get(tp.id)! })) };
  }, [r, portal, [...skips.fields].join()]); // eslint-disable-line react-hooks/exhaustive-deps

  // A name field shows only while its school says "Бусад" (or it already holds a name)
  const isOther = useOtherCheck(r.entityTypeId, portal);
  const otherOn = Object.entries(OTHER_SCHOOL_NAME[String(r.entityTypeId)] || {}).filter(([school]) => isOther(school, r.values[school])).map(([, name]) => name);
  const hideNames = [...OTHER_NAME_FIELDS].filter((n) => !otherOn.includes(n) && isEmpty(r.values[n], 'string'));
  const { open, setOpen } = useContext(InfoCtx);
  const sum = useMemo(() => {
    const all = [...new Set([...[...layout.slots.values()].flatMap((x) => Object.values(x) as string[]), ...layout.intake,
      ...layout.topics.flatMap((x) => x.fields), ...layout.checklists.flatMap((x) => x.fields)])];
    return { sections: (layout.slots.size ? 1 : 0) + layout.topics.length + layout.checklists.length, filled: all.filter((c) => !isEmpty(r.values[c], typeOf(c))).length, total: all.length };
  }, [layout, r]); // eslint-disable-line react-hooks/exhaustive-deps
  const fold = (
    <button className={`info-fold ${open ? 'info-fold-open' : ''} ${tile ? 'ref-fold-head info-fold-ref' : ''}`} onClick={() => setOpen(!open)} aria-expanded={open}>
      {tile ? <><ChevronRight size={16} className="ref-chev" /><span className="ref-ico ref-ico-blue" aria-hidden><Info size={16} /></span></> : open ? <ChevronDown size={18} /> : <ChevronRight size={18} />}
      <span className="info-fold-text"><b>{t.allInfo}</b><small>{t.infoSummary(sum.sections, sum.filled, sum.total)}</small></span>
      <span className="info-fold-cta">{open ? t.foldInfo : t.unfoldInfo}</span>
    </button>
  );
  if (!open) return <div className="details">{fold}</div>;
  return (
    <div className="details">
      {fold}
      <div className="details-bar">
        <span className="legend-ess"><span className="ess" /> {t.essentialLegend}</span>
        <label className="switch"><input type="checkbox" checked={showEmpty} onChange={(e) => setShowEmpty(e.target.checked)} /><span />{t.showEmpty}</label>
        {r.hidden.length > 0 && <span className="muted small"><Lock size={12} /> {t.hiddenFields(r.hidden.length)}</span>}
      </div>
      {layout.slots.size > 0 && <Choices r={r} slots={layout.slots} intake={layout.intake} />}
      {layout.topics.map(({ topic, fields }) => (
        <FieldSection key={topic.id} r={r} topicId={topic.id} title={topic.name[lang]} color={topic.color} fields={fields} showEmpty={showEmpty} force={otherOn} hide={hideNames} />
      ))}
      {layout.checklists.map((s) => <ChecklistSection key={s.title} r={r} title={s.title} fields={s.fields} />)}
    </div>
  );
}

/** Save one field straight away, showing the new value at once and putting it back if Bitrix24 refuses. */
export function useSaveField(r: Rec) {
  const portal = usePortal().data;
  const toast = useToast();
  const qc = useQueryClient();
  const { t } = useT();
  return (code: string) => async (v: unknown, reason?: string) => {
    const prev = r.values[code];
    const label = fieldDef(portal, r.entityTypeId, code)?.label || code;
    qc.setQueryData(['record', r.entityTypeId, r.id], (old: Rec | undefined) => old && { ...old, values: { ...old.values, [code]: v } });
    try {
      await api.patch(`/api/record/${r.entityTypeId}/${r.id}`, reason ? { fields: { [code]: v }, reason } : { fields: { [code]: v } });
      toast(`${t.saved}: ${label}`);
      qc.invalidateQueries({ queryKey: ['records'] }); qc.invalidateQueries({ queryKey: ['mywork'] });
    } catch (e) {
      qc.setQueryData(['record', r.entityTypeId, r.id], (old: Rec | undefined) => old && { ...old, values: { ...old.values, [code]: prev } });
      toast((e as Error).message, 'error');
    }
  };
}

/** A field you change where it is: buttons answer with one click; anything else turns into an input when clicked.
 *  Enter or clicking away saves, Esc cancels. */
export function EditableField({ r, code, suggested }: { r: Rec; code: string; suggested?: string }) {
  const portal = usePortal().data;
  const def = fieldDef(portal, r.entityTypeId, code);
  const widget = useWidget(def);
  const save = useSaveField(r);
  const { t } = useT();
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState<unknown>(undefined);
  const me = useMe().data;
  const discountDoor = useDiscountDoor(r.categoryId);
  // The Seoul contract amount: Bitrix24 works it out; only accounting or a manager overrides it, with a reason.
  const [pending, setPending] = useState<{ v: unknown } | null>(null);
  const [reason, setReason] = useState('');
  if (!def) return null;
  if (def.type === 'file') return <FileField r={r} code={code} />;
  const value = r.values[code];
  const feeField = code === 'OPPORTUNITY' && isSeoulDeal(r);
  if (feeField && r.canEdit && (!me || !canChangeFee(me.persona))) {
    return <span title={t.feeLocked}><FieldValue def={def} value={value} /> <Lock size={12} className="muted" aria-label={t.feeLocked} /></span>;
  }
  if (r.entityTypeId === 2 && code === DISCOUNT && r.canEdit && !discountDoor.may) return <DiscountClosed r={r} />;
  if (!r.canEdit || !editable(def)) return <FieldValue def={def} value={value} />;
  if (pending) {
    const close = () => { setPending(null); setReason(''); };
    return (
      <>
        <FieldValue def={def} value={value} />
        <Modal title={t.feeReasonTitle} size="sm" onClose={close}
          footer={<>
            <button type="button" className="btn" onClick={close}>{t.cancel}</button>
            <button type="button" className="btn btn-primary" disabled={!reason.trim()} onClick={() => { save(code)(pending.v, reason.trim()); close(); }}>{t.feeReasonSave}</button>
          </>}>
          <div className="stack">
            <Callout tone="info">{t.feeReasonHint}</Callout>
            <label className="form-row"><span className="form-label">{t.feeReason}</span>
              <textarea autoFocus rows={2} value={reason} onChange={(e) => setReason(e.target.value)} /></label>
          </div>
        </Modal>
      </>
    );
  }
  if (widget === 'buttons' || widget === 'chips') return <FieldInput at={fieldAt(r, code)} def={def} size="sm" value={value} onChange={save(code)} suggested={isEmpty(value, def.type) ? suggested : undefined} />;
  // Lists, dates and people save as soon as something is picked
  const instant = widget === 'select' || ['date', 'employee'].includes(def.type);
  const commit = (v: unknown) => {
    setEditing(false);
    if (JSON.stringify(v ?? null) === JSON.stringify(value ?? null)) return;
    if (feeField) setPending({ v });
    else save(code)(v);
  };
  if (editing) {
    return (
      <span className="inline-edit"
        onKeyDown={(e) => { if (e.key === 'Escape') { e.stopPropagation(); setEditing(false); } if (e.key === 'Enter' && def.type !== 'text' && !instant) commit(draft); }}
        onBlur={(e) => { if (!instant && !e.currentTarget.contains(e.relatedTarget as Node)) commit(draft); }}>
        <FieldInput at={fieldAt(r, code)} def={def} autoFocus value={draft} onChange={(v) => { setDraft(v); if (instant) commit(v); }} />
        {!instant && <button type="button" className="icon-btn icon-btn-xs inline-ok" onClick={() => commit(draft)} aria-label={t.save} title={t.save}><Check size={14} /></button>}
        <button type="button" className="icon-btn icon-btn-xs" onClick={() => setEditing(false)} aria-label={t.cancel} title={t.cancel}><X size={14} /></button>
      </span>
    );
  }
  const empty = isEmpty(value, def.type);
  const start = () => { setDraft(empty && suggested ? suggested : value); setEditing(true); };
  return (
    <span className={`editable ${empty ? 'editable-empty' : ''}`} role="button" tabIndex={0} title={t.clickToEdit}
      onClick={(e) => { if ((e.target as HTMLElement).closest('a')) return; start(); }}
      onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); start(); } }}>
      {empty ? <span className="editable-add"><Plus size={13} /> {t.addValue}</span> : <FieldValue def={def} value={value} />}
      <Pencil size={13} className="editable-pen" />
    </span>
  );
}

/** A file field: its files open through the API (Bitrix24's own links never reach the browser), and staff with edit
 *  rights upload a new one, kept by our app first and sent on to Bitrix24. A single-file field gets the new file
 *  instead of the old one; a multiple one gets it added. */
export function FileField({ r, code }: { r: Rec; code: string }) {
  const portal = usePortal().data;
  const def = fieldDef(portal, r.entityTypeId, code);
  const { t } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const input = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);
  const files = (Array.isArray(r.values[code]) ? r.values[code] : []) as FileRef[];
  const href = (f: FileRef) => goPath(`/api/record/${r.entityTypeId}/${r.id}/file/${code}/${f.id}`);
  const pick = async (file: File | undefined) => {
    if (!file) return;
    setBusy(true);
    try {
      const form = new FormData();
      form.append('file', file);
      await api.post(`/api/record/${r.entityTypeId}/${r.id}/file/${code}`, form);
      toast(t.fileAdded(file.name));
      await qc.invalidateQueries({ queryKey: ['record', r.entityTypeId, r.id] });
    } catch (e) {
      toast((e as Error).message, 'error');
    } finally {
      setBusy(false);
      if (input.current) input.current.value = '';
    }
  };
  return (
    <span className="file-field">
      {files.length === 0 && !r.canEdit && <span className="muted">-</span>}
      {files.map((f) => (
        <a key={f.id} className="file-chip" href={href(f)} target="_blank" rel="noreferrer noopener" onClick={(e) => e.stopPropagation()}>
          <Paperclip size={13} /> {f.name || t.file}
          {f.pending && <span className="muted small" title={t.fileWaiting}> · {t.fileWaiting}</span>}
        </a>
      ))}
      {r.canEdit && fileStaysHere(r.entityTypeId, code) && <span className="muted small">{t.fileStays}</span>}
      {r.canEdit && (
        <>
          <input ref={input} type="file" hidden onChange={(e) => pick(e.target.files?.[0])} />
          <button type="button" className="btn btn-sm" disabled={busy} onClick={() => input.current?.click()}>
            <Upload size={13} /> {busy ? t.fileUploading : files.length === 0 ? t.fileUpload : def?.multiple ? t.fileAdd : t.fileReplace}
          </button>
        </>
      )}
    </span>
  );
}

type FileRef = { id: string; name: string; size?: number; uploadedAt?: string; pending?: boolean };

/** University choices on a record: slot n → its school, major and language fields, plus the intake fields shown with them. */
export function choiceLayout(r: Rec, portal: Portal | undefined) {
  const defs = portal?.fields[String(r.entityTypeId)] || {};
  const usable = (c: string) => c in r.values && !r.hidden.includes(c) && c !== 'TITLE' && !isHiddenField(defs[c]) && defs[c]?.type !== 'file';
  const slots = new Map<number, { school?: string; major?: string; lang?: string }>();
  for (const [code, d] of Object.entries(defs)) {
    if (!usable(code)) continue;
    const sl = choiceSlot(d.label);
    if (sl) slots.set(sl.n, { ...(slots.get(sl.n) || {}), [sl.part]: code });
  }
  const cardFields = r.card.flatMap((s) => s.fields).filter(usable);
  const intake = slots.size ? cardFields.filter((c) => topicOf(defs[c]?.label || '', defs[c]?.type).id === 'intake') : [];
  return { slots, intake, usable };
}

// ---------------- the journey: ① deal → ② the smart process pipelines in order
/** The smart process that carries this record's journey, or undefined when there is no journey strip. */
export function journeyEt(r: Rec): number | undefined {
  const phase = phaseOf(r.entityTypeId);
  return phase === 'deal' ? SPA_FOR_DEAL[r.categoryId] : phase === 'spa' ? r.entityTypeId : undefined;
}

/** The record is done here (a confirmed contract, a finished SPA step): the student's work goes on elsewhere. */
/** The deal field each pipeline's "contract confirmed" robots make the SPA items from (automation-robots.csv, WON). */
const SPA_GATE: Record<number, string> = { 3: 'UF_CRM_1781515601', 5: 'UF_CRM_1787655271', 7: 'UF_CRM_1785406192', 9: 'UF_CRM_1785406192' };

const closedHere = (r: Rec, portal?: Portal) => portal ? stageInfo(portal, r.stageId).stage?.semantics === 'success' : false;

/**
 * Where the student is now, on a record that is done (a confirmed deal, a finished SPA step): the open SPA item(s),
 * each with its stage bar and next step right here, so one card follows the student through the whole journey.
 * Several open items (one per school) are all listed, each under its school's name.
 */
function NowAt({ r, part }: { r: Rec; part: 'stack' | 'note' }) {
  const { t } = useT();
  const portal = usePortal().data;
  const qc = useQueryClient();
  const spaEt = journeyEt(r)!;
  const order = spaSteps(spaEt);
  const pool = phaseOf(r.entityTypeId) === 'deal'
    ? r.children.filter((c) => c.entityTypeId === spaEt).map((c) => ({ ...c, canRead: true }))
    : r.siblings.filter((x) => x.entityTypeId === spaEt);
  const active = pool.filter((x) => stageInfo(portal, x.stageId).stage?.semantics === 'process')
    .sort((a, b) => (order.indexOf(a.categoryId) - order.indexOf(b.categoryId)) || a.id - b.id);
  const gate = r.entityTypeId === 2 ? SPA_GATE[r.categoryId] : undefined;
  const gateEmpty = !!gate && isEmpty(r.values[gate], fieldDef(portal, 2, gate)?.type);
  // Bitrix24's robots make the next item a moment after the move: look again for a minute
  const fresh = Date.now() - Date.parse(r.movedTime) < 60_000;
  useEffect(() => {
    if (active.length || !fresh || gateEmpty) return;
    const timer = setInterval(() => qc.invalidateQueries({ queryKey: ['record', r.entityTypeId, r.id] }), 5000);
    return () => clearInterval(timer);
  }, [active.length, fresh, gateEmpty, qc, r.entityTypeId, r.id]);
  const s = stageInfo(portal, r.stageId);
  if (part === 'stack') return pool.length ? <SchoolStack items={pool} /> : null;
  if (!active.length) {
    const any = pool.length > 0;
    return (
      <Callout tone={any ? 'success' : 'neutral'} title={nice(s.name)}>
        {any ? t.journeyDone : gateEmpty ? t.nextNeeds(fieldDef(portal, 2, gate!)?.label || gate!) : fresh ? t.nextCreating : t.nextNotMade}
      </Callout>
    );
  }
  const steps = [...new Set(active.map((x) => pipelineShort(portal, spaEt, x.categoryId)))].join(', ');
  return (
    <section className="nowat">
      <Callout tone="success" title={`${nice(s.name)} → ${t.nowAt(steps)}`}>{t.nowAtHint}</Callout>
    </section>
  );
}

type StackItem = { entityTypeId: number; id: number; title: string; stageId: string; categoryId: number; canRead: boolean };

/** An SPA item's card stacks the student's other items in the same smart process (one per university): none when
 *  it has no others, so a student with one school keeps the plain card. */
function stackOf(r: Rec): StackItem[] {
  if (phaseOf(r.entityTypeId) !== 'spa') return [];
  const others = r.siblings.filter((x) => x.entityTypeId === r.entityTypeId);
  return [{ entityTypeId: r.entityTypeId, id: r.id, title: r.title, stageId: r.stageId, categoryId: r.categoryId, canRead: true }, ...others];
}

/**
 * Every university the student applies to, on one card, stacked. Folded, a row is only the school and where it is;
 * one row is open at a time with its stage bar and next step, so the consultant has one thing to do in front of them.
 * The record that was opened (or else the first open application) starts open. Finished and stopped ones sit in a
 * fold at the bottom.
 */
function SchoolStack({ self, items }: { self?: Rec; items: StackItem[] }) {
  const { t } = useT();
  const portal = usePortal().data;
  const go = useOpenRecord();
  const order = spaSteps(items[0]?.entityTypeId ?? 0);
  const live = (x: StackItem) => stageInfo(portal, x.stageId).stage?.semantics === 'process';
  const rank = (x: StackItem) => { const i = order.indexOf(x.categoryId); return i < 0 ? 99 : i; };
  const active = items.filter(live).sort((a, b) => (rank(a) - rank(b)) || a.id - b.id);
  const ended = items.filter((x) => !live(x));
  const first = active.find((x) => x.id === self?.id) || active.find((x) => x.canRead);
  const [unfolded, setUnfolded] = useState<number | null>(first?.id ?? null);
  const [showEnded, setShowEnded] = useState(!active.length);
  const manySteps = new Set(items.map((x) => x.categoryId)).size > 1;
  const row = (x: StackItem) => {
    const props = { item: x, open: unfolded === x.id, manySteps, isSelf: x.id === self?.id,
      onToggle: () => setUnfolded(unfolded === x.id ? null : x.id), onOpen: () => go(x) };
    return x.id === self?.id ? <StackRow key={x.id} {...props} rec={self} />
      : x.canRead ? <StackRowLoader key={x.id} {...props} /> : <StackRow key={x.id} {...props} />;
  };
  return (
    <section className="unistack" aria-label={t.uniStack(active.length)}>
      <div className="unistack-head">
        <School size={16} />
        <h3>{t.uniStack(active.length)}</h3>
        {active.length > 1 && <span className="muted small">{t.uniStackHint}</span>}
      </div>
      {active.map(row)}
      {ended.length > 0 && (
        <button className="btn btn-ghost btn-sm unistack-ended" onClick={() => setShowEnded(!showEnded)} aria-expanded={showEnded}>
          {showEnded ? <ChevronDown size={14} /> : <ChevronRight size={14} />}{t.uniStackEnded(ended.length)}
        </button>
      )}
      {showEnded && ended.map(row)}
    </section>
  );
}

type StackRowProps = { item: StackItem; open: boolean; manySteps: boolean; isSelf: boolean; onToggle: () => void; onOpen: () => void };

function StackRowLoader(props: StackRowProps) {
  const q = useRecord(props.item.entityTypeId, props.item.id);
  return <StackRow {...props} rec={q.data} loading={q.isLoading} />;
}

/** One application in the stack: folded = school, step and stage; open = its stage bar and next step. */
function StackRow({ item, rec, loading, open, manySteps, isSelf, onToggle, onOpen }: StackRowProps & { rec?: Rec; loading?: boolean }) {
  const { t } = useT();
  const simple = useMode().mode === 'simple';
  const portal = usePortal().data;
  const pipe = portal && rec ? pipelineOf(portal, rec.entityTypeId, rec.categoryId) : undefined;
  const named = !!rec && (ITEM_SCHOOL_FIELDS[rec.entityTypeId] || []).some((c) => !isEmpty(rec.values[c], fieldDef(portal, rec.entityTypeId, c)?.type));
  const info = stageInfo(portal, rec?.stageId || item.stageId);
  const live = info.stage?.semantics === 'process';
  const d = rec && live ? daysSince(rec.movedTime) : null;
  const canOpen = !!rec;
  // Whose move it is: the consultant's, someone else's (the school, the accountant), or it has sat too long
  const waitFor = useWaiting();
  const turn = turnOf(info.stage?.id, useOrgSetting<StepWords>('messages.steps', {}));
  const waits = !!rec && live && (turn !== null || isWaitStage(info.stage?.name || '') || !!waitFor(rec));
  const late = d !== null && isLate(rec!.stageId, d);
  const mood = !live ? (info.stage?.semantics === 'success' ? 'done' : 'failed') : late ? 'late' : waits ? 'wait' : rec?.canEdit ? 'turn' : 'wait';
  const moodTag = mood === 'turn' ? t.yourTurn : mood === 'late' ? t.lateTag : turn === 'student' ? t.studentTag : t.waitTag;
  const steps = pipe ? pipe.stages.filter((x) => x.semantics === 'process') : [];
  const at = steps.findIndex((x) => x.id === info.stage?.id);
  return (
    <div className={`unistack-item unistack-${mood}${open && canOpen ? ' unistack-open' : ''}${isSelf ? ' unistack-self' : ''}`}>
      <button className="unistack-row" onClick={onToggle} disabled={!canOpen} aria-expanded={canOpen ? open : undefined}>
        {canOpen ? <ChevronRight size={16} className="unistack-chev" /> : item.canRead ? <CircleDashed size={16} /> : <Lock size={16} />}
        <span className="unistack-name">
          <span className="unistack-school">{named ? <SchoolName it={rec!} /> : rec?.title || (loading ? '…' : item.title)}</span>
          {!simple && <span className="muted small">{[manySteps && pipelineShort(portal, item.entityTypeId, item.categoryId), at >= 0 && t.stepXofY(at + 1, steps.length), isSelf && t.thisRecord].filter(Boolean).join(' · ')}</span>}
          {simple && manySteps && <span className="muted small">{pipelineShort(portal, item.entityTypeId, item.categoryId)}</span>}
        </span>
        {simple ? (live && rec && <span className={`unistack-dot dot-${mood}`} title={moodTag}>{moodTag}</span>)
          : <>{at >= 0 && <span className="unistack-mini" aria-hidden><i style={{ width: `${Math.round(((at + 1) / steps.length) * 100)}%` }} /></span>}
        <StageBadge info={info} />
        {live && rec && <span className={`unistack-tag tag-${mood}`}>{moodTag}</span>}
        {d !== null && <span className={`small unistack-days ${late ? 'text-warning' : 'muted'}`}>{t.daysShort(d)}</span>}</>}
      </button>
      {open && rec && (
        <div className="unistack-body">
          {!isSelf && <ResultTalk r={rec} />}
          {!simple && <StageTrack r={rec} pipe={pipe} />}
          {rec.canEdit ? <NextStep r={rec} pipe={pipe} guided={simple} /> : <Callout tone="neutral" icon={<Lock size={18} />}>{t.readOnly}</Callout>}
          {!isSelf && !simple && <div><button className="btn btn-sm btn-ghost" onClick={onOpen}><ExternalLink size={14} />{t.openFull}</button></div>}
        </div>
      )}
    </div>
  );
}

/** The school fields an SPA item names its university in: D2 Mongolia items carry their own slot's field. */
const ITEM_SCHOOL_FIELDS: Record<number, string[]> = {
  1046: ['UF_CRM_11_1785406270', 'UF_CRM_11_1785641792', 'UF_CRM_11_1785641824', 'UF_CRM_11_1785641852', 'UF_CRM_11_1785641877'],
  1050: ['UF_CRM_13_1786430297', 'UF_CRM_13_1786430324', 'UF_CRM_13_1786430340', 'UF_CRM_13_1786430379', 'UF_CRM_13_1786430399'],
  1042: ['UF_CRM_9_1787655637'],
};

/** The item's university, from its school field (or the typed name when the school is "Бусад"). */
function SchoolName({ it }: { it: Rec }) {
  const portal = usePortal().data;
  const code = (ITEM_SCHOOL_FIELDS[it.entityTypeId] || []).find((c) => !isEmpty(it.values[c], fieldDef(portal, it.entityTypeId, c)?.type));
  if (!code) return null;
  const typed = otherNameFor(code) && it.values[otherNameFor(code)!];
  if (typeof typed === 'string' && typed.trim()) return <>{typed.trim()}</>;
  return <FieldValue def={fieldDef(portal, it.entityTypeId, code)} value={it.values[code]} />;
}

function JourneyStrip({ r }: { r: Rec }) {
  const { t } = useT();
  const portal = usePortal().data;
  const open = useOpenRecord();
  const [menu, setMenu] = useState<number | null>(null);
  const phase = phaseOf(r.entityTypeId);
  const spaEt = journeyEt(r);
  if (!portal || !phase || !spaEt) return null;
  const steps = spaSteps(spaEt).length ? spaSteps(spaEt) : portal.pipelines.filter((p) => p.entityTypeId === spaEt).map((p) => p.categoryId);
  const items = phase === 'deal'
    ? r.children.filter((c) => c.entityTypeId === spaEt).map((c) => ({ ...c, canRead: true, self: false }))
    : [{ entityTypeId: r.entityTypeId, id: r.id, title: r.title, stageId: r.stageId, categoryId: r.categoryId, canRead: true, self: true }, ...r.siblings.map((x) => ({ ...x, self: false }))];
  const deal = phase === 'deal' ? { id: r.id, stageId: r.stageId, canRead: true, self: true } : r.parent ? { ...r.parent, self: false } : null;
  const status = (stageId: string, self: boolean) => {
    const sem = stageInfo(portal, stageId).stage?.semantics;
    return sem === 'success' ? 'done' : sem === 'failure' ? 'failed' : self ? 'here' : 'active';
  };
  const icon = (st: string) => st === 'done' ? <CircleCheck size={15} /> : st === 'failed' ? <CircleX size={15} /> : st === 'todo' ? <span className="jdot jdot-todo" /> : <span className="jdot" />;
  const dealSt = deal ? status(deal.stageId, deal.self) : 'todo';
  return (
    <nav className="journey" aria-label={t.journey}>
      <div className={`jphase jphase-deal ${phase === 'deal' ? 'jphase-here' : ''}`}>
        <PhaseTag phase="deal" />
        <button className={`jnode jnode-${dealSt} ${deal?.self ? 'jnode-self' : ''}`} disabled={!deal || deal.self || !deal.canRead} onClick={() => deal && open({ entityTypeId: 2, id: deal.id })}
          title={deal ? stageInfo(portal, deal.stageId).name : undefined}>
          {icon(dealSt)}<span className="jnode-text"><span className="jnode-name">{t.phaseDealLong}</span><span className="jnode-sub">{deal ? stageInfo(portal, deal.stageId).name : '-'}</span></span>
        </button>
      </div>
      <ArrowRight size={16} className="jarrow" />
      <div className={`jphase jphase-spa ${phase === 'spa' ? 'jphase-here' : ''}`}>
        <PhaseTag phase="spa" />
        <div className="jsteps">
          {steps.map((cat) => {
            const list = items.filter((x) => x.categoryId === cat);
            const it = list.find((x) => x.self) || list[0];
            const st = it ? status(it.stageId, it.self) : 'todo';
            const node = (
              <button key={cat} className={`jnode jnode-${st} ${it?.self ? 'jnode-self' : ''}`} disabled={!it || (list.length < 2 && (it.self || !it.canRead))}
                onClick={() => { if (list.length > 1) setMenu(menu === cat ? null : cat); else if (it) open(it); }}
                aria-haspopup={list.length > 1 ? 'menu' : undefined} aria-expanded={list.length > 1 ? menu === cat : undefined}
                title={it ? `${pipelineShort(portal, spaEt, cat)} · ${stageInfo(portal, it.stageId).name}` : t.notStarted}>
                {icon(st)}<span className="jnode-text"><span className="jnode-name">{pipelineShort(portal, spaEt, cat)}</span><span className="jnode-sub">{it ? stageInfo(portal, it.stageId).name : t.notStarted}</span></span>
                {list.length > 1 && <span className="jnode-count" aria-label={t.nItems(list.length)}>×{list.length}</span>}
              </button>
            );
            if (list.length < 2) return node;
            return (
              <Popover key={cat} open={menu === cat} setOpen={(o) => setMenu(o ? cat : null)} width={280} trigger={node}>
                <div className="menu" role="menu">
                  <div className="menu-label">{pipelineShort(portal, spaEt, cat)} · {t.nItems(list.length)}</div>
                  {list.map((x) => (
                    <button key={x.id} role="menuitem" className="menu-item jmenu-item" disabled={x.self || !x.canRead} onClick={() => { setMenu(null); open(x); }}>
                      <StageBadge info={stageInfo(portal, x.stageId)} />{x.self && <span className="muted small">{t.thisRecord}</span>}
                    </button>
                  ))}
                </div>
              </Popover>
            );
          })}
        </div>
      </div>
    </nav>
  );
}

/** University choices as cards: the 1st always, the 2nd to 5th behind "Add another university". */
export function Choices({ r, slots, intake }: { r: Rec; slots: Map<number, { school?: string; major?: string; lang?: string }>; intake: string[] }) {
  const { t, lang } = useT();
  const portal = usePortal().data;
  const toast = useToast();
  const refresh = useRefresh(r);
  const defs = Object.fromEntries(intake.map((c) => [c, fieldDef(portal, r.entityTypeId, c)]));
  const suggestions = useSuggestions(defs);
  const typeOf = (c?: string) => (c ? fieldDef(portal, r.entityTypeId, c)?.type : undefined);
  const filled = (n: number) => Object.values(slots.get(n) || {}).some((c) => !isEmpty(r.values[c!], typeOf(c)));
  // The contract covers so many schools; one written past it before still shows
  const limit = (r.entityTypeId === 2 && SCHOOL_LIMIT[r.categoryId]) || slots.size;
  const all = [...slots.keys()].filter((n) => n <= limit || filled(n)).sort((a, b) => a - b);
  const [extra, setExtra] = useState<number[]>([]);
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState<Record<string, unknown>>({});
  const visible = all.filter((n) => n === all[0] || filled(n) || extra.includes(n));
  const nextHidden = all.find((n) => !visible.includes(n));
  const val = (c: string) => (c in draft ? draft[c] : r.values[c]);
  const save = useMutation({
    mutationFn: () => api.patch(`/api/record/${r.entityTypeId}/${r.id}`, { fields: draft }),
    onSuccess: () => { toast(t.saved); setEditing(false); setDraft({}); setExtra([]); refresh(); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const clear = (n: number) => {
    const sl = slots.get(n)!;
    const nm = sl.school ? otherNameFor(sl.school) : undefined;
    const codes = [...Object.values(sl), ...(nm && nm in r.values ? [nm] : [])];
    setDraft({ ...draft, ...Object.fromEntries(codes.map((c) => [c!, ''])) }); setExtra(extra.filter((x) => x !== n));
  };
  const done = all.filter(filled).length;
  const isOther = useOtherCheck(r.entityTypeId, portal);
  return (
    <section className="fsection topic-section" style={{ '--tc': topicById('choice').color } as React.CSSProperties}>
      <header className="fsection-head">
        <div className="fsection-toggle static"><School size={16} /><span className="fsection-title">{topicById('choice').name[lang]}</span><span className={`fsection-count ${done ? 'complete' : ''}`}>{done}/{all.length}</span></div>
        {r.canEdit && !editing && <button className="btn btn-ghost btn-sm" onClick={() => setEditing(true)}><Pencil size={14} /> {t.edit}</button>}
      </header>
      <div className="fsection-body">
        {intake.length > 0 && (
          <div className="intake-row">
            {intake.map((c) => (
              <div key={c} className="intake-item">
                <span className="form-label"><FieldLabel et={r.entityTypeId} code={c} /></span>
                {editing ? <FieldInput at={fieldAt(r, c)} def={fieldDef(portal, r.entityTypeId, c)!} size="sm" value={val(c) ?? suggestions[c]} onChange={(v) => setDraft({ ...draft, [c]: v })} />
                  : <EditableField r={r} code={c} suggested={suggestions[c]} />}
              </div>
            ))}
          </div>
        )}
        <div className="choices">
          {visible.map((n, i) => {
            const sl = slots.get(n)!;
            const sd = sl.school ? fieldDef(portal, r.entityTypeId, sl.school) : undefined;
            return (
              <div key={n} className={`choice-card ${i === 0 ? 'first' : ''}`}>
                <div className="choice-card-head">
                  <span className="choice-n">{n}</span><span className="choice-title">{t.choiceN(n)}</span>
                  {editing && i > 0 && <button className="icon-btn icon-btn-xs" onClick={() => clear(n)} title={t.removeChoice} aria-label={t.removeChoice}><X size={14} /></button>}
                </div>
                <dl className="kv kv-compact">
                  {sl.school && <><dt><FieldLabel et={r.entityTypeId} code={sl.school} label={t.choiceSchool} /></dt><dd className="choice-school">{editing
                    ? <FieldInput at={fieldAt(r, sl.school!)} def={sd!} value={val(sl.school)} onChange={(v) => setDraft({ ...draft, [sl.school!]: v })} />
                    : <EditableField r={r} code={sl.school} />}</dd></>}
                  {(() => {
                    // "Бусад / Сургуулийн нэр бичих/": the school isn't on the list, so its name is typed beside it
                    const nm = sl.school ? otherNameFor(sl.school) : undefined;
                    const nd = nm ? fieldDef(portal, r.entityTypeId, nm) : undefined;
                    if (!nm || !nd || !(nm in r.values)) return null;
                    const on = isOther(sl.school!, val(sl.school!));
                    if (!on && isEmpty(val(nm), 'string')) return null;
                    return <><dt><FieldLabel et={r.entityTypeId} code={nm} label={t.otherSchoolName} /></dt><dd className="choice-other">{editing
                      ? <FieldInput at={fieldAt(r, nm!)} def={nd} value={val(nm)} onChange={(v) => setDraft({ ...draft, [nm]: v })} />
                      : <><EditableField r={r} code={nm} />{on && isEmpty(r.values[nm], 'string') && <span className="field-warn">{t.otherNameNeeded}</span>}</>}</dd></>;
                  })()}
                  {sl.major && <><dt><FieldLabel et={r.entityTypeId} code={sl.major} label={t.choiceMajor} /></dt><dd>{editing
                    ? <FieldInput at={fieldAt(r, sl.major!)} def={fieldDef(portal, r.entityTypeId, sl.major)!} value={val(sl.major)} onChange={(v) => setDraft({ ...draft, [sl.major!]: v })} />
                    : <EditableField r={r} code={sl.major} />}</dd></>}
                  {sl.lang && <><dt><FieldLabel et={r.entityTypeId} code={sl.lang} label={t.admissionLang} /></dt><dd>{editing
                    ? <FieldInput at={fieldAt(r, sl.lang!)} def={fieldDef(portal, r.entityTypeId, sl.lang)!} size="sm" value={val(sl.lang)} onChange={(v) => setDraft({ ...draft, [sl.lang!]: v })} />
                    : <EditableField r={r} code={sl.lang} />}</dd></>}
                </dl>
              </div>
            );
          })}
          {r.canEdit && nextHidden !== undefined && (
            <button className="choice-add" onClick={() => { setExtra([...extra, nextHidden]); setEditing(true); }}><Plus size={18} /> {t.addChoice}</button>
          )}
        </div>
        {editing && (
          <div className="row-actions">
            <button className="btn btn-primary" disabled={!Object.keys(draft).length || save.isPending} onClick={() => save.mutate()}>{t.save}</button>
            <button className="btn" onClick={() => { setEditing(false); setDraft({}); setExtra([]); }}>{t.cancel}</button>
          </div>
        )}
      </div>
    </section>
  );
}

function SectionShell({ title, done, total, children, actions, defaultOpen = true, color }: { title: string; done: number; total: number; children: ReactNode; actions?: ReactNode; defaultOpen?: boolean; color?: string }) {
  const [open, setOpen] = useState(defaultOpen);
  return (
    <section className={`fsection ${open ? '' : 'fsection-closed'} ${color ? 'topic-section' : ''}`} style={color ? { '--tc': color } as React.CSSProperties : undefined}>
      <header className="fsection-head">
        <button className="fsection-toggle" onClick={() => setOpen(!open)} aria-expanded={open}>
          {open ? <ChevronDown size={16} /> : <ChevronRight size={16} />}
          <span className="fsection-title">{nice(title)}</span>
          <span className={`fsection-count ${done === total ? 'complete' : ''}`}>{done}/{total}</span>
        </button>
        {open && actions}
      </header>
      {open && <div className="fsection-body">{children}</div>}
    </section>
  );
}

function FieldSection({ r, topicId, title, fields, showEmpty, color, force = [], hide = [] }: { r: Rec; topicId: string; title: string; fields: string[]; showEmpty: boolean; color?: string; force?: string[]; hide?: string[] }) {
  const { t, lang } = useT();
  const portal = usePortal().data;
  const toast = useToast();
  const refresh = useRefresh(r);
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState<Record<string, unknown>>({});
  const typeOf = (c: string) => fieldDef(portal, r.entityTypeId, c)?.type;
  const filled = fields.filter((c) => !isEmpty(r.values[c], typeOf(c)));
  const canEditAny = r.canEdit && fields.some((c) => editable(fieldDef(portal, r.entityTypeId, c)));
  const save = useMutation({
    mutationFn: () => api.patch(`/api/record/${r.entityTypeId}/${r.id}`, { fields: draft }),
    onSuccess: () => { toast(t.saved); setEditing(false); setDraft({}); refresh(); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const suggestions = useSuggestions(Object.fromEntries(fields.map((c) => [c, fieldDef(portal, r.entityTypeId, c)])));
  const buttons = (c: string) => { const d = fieldDef(portal, r.entityTypeId, c); return !!d && r.canEdit && (d.type === 'file' || editable(d)) && (d.type === 'file' || d.type === 'boolean' || (d.type === 'enumeration' && (d.items?.length || 0) <= 7) || (d.type === 'iblock_element' && SHORT_LIST_IBLOCKS.includes(d.iblockId || 0))); };
  // One-click fields stay visible even when empty, so they can be answered without opening the form
  const visible = (editing || showEmpty ? fields : fields.filter((c) => filled.includes(c) || buttons(c) || c in suggestions || force.includes(c))).filter((c) => !hide.includes(c));
  const sectionOf = (c: string) => r.card.find((x) => x.fields.includes(c))?.title || '';
  const subs = splitSubs(visible, { topicId, labelOf: (c) => fieldDef(portal, r.entityTypeId, c)?.label || c, sectionOf, lang, general: t.general });
  const startEdit = () => { setDraft(Object.fromEntries(Object.entries(suggestions).filter(([c]) => isEmpty(r.values[c], typeOf(c))))); setEditing(true); };
  const block = (g: { id: string; label: string; n?: number }, body: ReactNode) => (subs.length > 1 ? (
    <div key={g.id} className="fsub">
      <div className="fsub-head">{g.n !== undefined && <span className="fsub-n">{g.n}</span>}{g.label}</div>
      {body}
    </div>
  ) : <div key={g.id}>{body}</div>);
  return (
    <SectionShell title={title} color={color} done={filled.length} total={fields.length} defaultOpen={filled.length > 0 || showEmpty || fields.some(buttons)}
      actions={canEditAny && !editing && <button className="btn btn-ghost btn-sm" onClick={startEdit}><Pencil size={14} /> {t.edit}</button>}>
      {editing ? (
        <>
          {subs.map((g) => block(g, (
            <div className="form-grid">
              {g.items.map((code) => {
                const def = fieldDef(portal, r.entityTypeId, code);
                return (
                  <label key={code} className="form-row">
                    <span className="form-label"><FieldLabel et={r.entityTypeId} code={code} label={def?.label} /></span>
                    {def?.type === 'file' ? <FileField r={r} code={code} /> : def && editable(def) ? <FieldInput at={fieldAt(r, code)} id={`e-${code}`} def={def} value={code in draft ? draft[code] : r.values[code]} onChange={(v) => setDraft({ ...draft, [code]: v })} />
                      : <span className="form-static"><FieldValue def={def} value={r.values[code]} /></span>}
                    {code in suggestions && draft[code] === suggestions[code] && isEmpty(r.values[code], def?.type) && <span className="suggest-tag">{t.suggested}</span>}
                  </label>
                );
              })}
            </div>
          )))}
          <div className="row-actions">
            <button className="btn btn-primary" disabled={!Object.keys(draft).length || save.isPending} onClick={() => save.mutate()}>{t.save}</button>
            <button className="btn" onClick={() => { setEditing(false); setDraft({}); }}>{t.cancel}</button>
          </div>
        </>
      ) : visible.length ? (
        subs.map((g) => block(g, (
          <dl className="kv">
            {g.items.map((code) => <FragmentKV key={code} label={<FieldLabel et={r.entityTypeId} code={code} label={OTHER_NAME_FIELDS.has(code) ? t.otherSchoolName : undefined} />}><EditableField r={r} code={code} suggested={suggestions[code]} />{force.includes(code) && isEmpty(r.values[code], 'string') && <span className="field-warn">{t.otherNameNeeded}</span>}</FragmentKV>)}
          </dl>
        )))
      ) : <p className="muted small">{t.notFilled}</p>}
    </SectionShell>
  );
}

/** Sections that are mostly checkboxes (document lists) are ticked off directly. */
export function ChecklistSection({ r, title, fields, embedded = false }: { embedded?: boolean; r: Rec; title: string; fields: string[] }) {
  const { t } = useT();
  const portal = usePortal().data;
  const toast = useToast();
  const qc = useQueryClient();
  const [pending, setPending] = useState<string | null>(null);
  const checked = (c: string) => documentChecked(r.values[c]);
  const bools = fields.filter((c) => fieldDef(portal, r.entityTypeId, c)?.type === 'boolean');
  const others = fields.filter((c) => !bools.includes(c));
  const toggle = async (code: string) => {
    if (!r.canEdit) return;
    setPending(code);
    try {
      await api.patch(`/api/record/${r.entityTypeId}/${r.id}`, { fields: { [code]: checked(code) ? 'N' : 'Y' } });
      qc.setQueryData(['record', r.entityTypeId, r.id], (old: Rec | undefined) => old && { ...old, values: { ...old.values, [code]: checked(code) ? 'N' : 'Y' } });
      qc.invalidateQueries({ queryKey: ['records'] });
      void qc.invalidateQueries({ queryKey: ['app', 'docs', r.entityTypeId, r.id] });
    } catch (e) { toast((e as Error).message, 'error'); }
    setPending(null);
  };
  const done = bools.filter(checked).length;
  return (
    <SectionShell title={title} done={done} total={bools.length}>
      <ul className="checklist">
        {bools.map((code) => (
          <li key={code}>
            <button className={`check-item ${checked(code) ? 'checked' : ''}`} disabled={!r.canEdit || pending === code} onClick={() => toggle(code)} aria-pressed={checked(code)}>
              <span className="check-box">{checked(code) && <Check size={13} strokeWidth={3} />}</span>
              <FieldLabel et={r.entityTypeId} code={code} />
            </button>
          </li>
        ))}
      </ul>
      {others.length > 0 && (
        <dl className="kv kv-compact">
          {others.map((code) => <FragmentKV key={code} label={<FieldLabel et={r.entityTypeId} code={code} />}><EditableField r={r} code={code} /></FragmentKV>)}
        </dl>
      )}
      {!r.canEdit && <p className="muted small">{t.readOnly}</p>}
    </SectionShell>
  );
}

function Notes({ r, me }: { r: Rec; me: Me }) {
  const { t, lang } = useT();
  const users = useUsers().data;
  const toast = useToast();
  const refresh = useRefresh(r);
  const [text, setText] = useState('');
  const add = useMutation({
    mutationFn: () => api.post(`/api/record/${r.entityTypeId}/${r.id}/note`, { text }),
    onSuccess: () => { toast(t.noteAdded); setText(''); refresh(); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const show = (v: unknown) => (v === null || v === undefined || v === '' ? '-' : Array.isArray(v) ? v.join(', ') : typeof v === 'object' ? JSON.stringify(v) : String(v));
  const feed = [
    ...r.comments.map((c) => ({ key: `c${c.id}`, at: c.at, kind: 'note' as const, who: users?.find((u) => u.id === c.authorId)?.name || '', body: <p className="note-text">{c.text}</p> })),
    ...r.log.filter((l) => l.action !== 'note').map((l) => ({
      key: `l${l.id}`, at: `${l.at.replace(' ', 'T')}Z`, kind: 'change' as const, who: l.actor_name + (l.view_as ? ` (${l.view_as})` : ''),
      body: (
        <ul className="change-list">
          {l.changes.map((c, i) => <li key={i}><span className="muted">{c.label}:</span> <s>{show(c.before)}</s> <ArrowRight size={12} /> <b>{show(c.after)}</b></li>)}
          {!l.ok && <li className="text-danger">{l.error}</li>}
        </ul>
      ),
    })),
    ...r.activity.map((x) => ({ key: x.id, at: x.at, kind: 'student' as const, who: x.studentName || activityWords(lang).student, body: <p className="note-text">{activityText(x, lang)}</p> })),
  ].sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
  return (
    <div className="notes">
      <div className="composer">
        <textarea rows={2} value={text} onChange={(e) => setText(e.target.value)} placeholder={t.notePlaceholder}
          onKeyDown={(e) => { if (e.key === 'Enter' && (e.ctrlKey || e.metaKey) && text.trim()) add.mutate(); }} />
        <div className="composer-actions">
          <span className="muted small">Ctrl + Enter</span>
          <button className="btn btn-primary btn-sm" disabled={!text.trim() || add.isPending} onClick={() => add.mutate()}><MessageSquare size={14} /> {t.addNote}</button>
        </div>
      </div>
      {feed.length === 0 ? <p className="muted">{t.noHistory}</p> : (
        <ol className="feed">
          {feed.map((f) => (
            <li key={f.key} className={`feed-item feed-${f.kind}`}>
              <span className="feed-icon">{f.kind === 'note' ? <MessageSquare size={14} /> : f.kind === 'student' ? <Smartphone size={14} /> : <History size={14} />}</span>
              <div>
                <div className="feed-meta"><b>{f.who || me.config.portalUrl.replace(/^https:\/\//, '')}</b> · {shortDate(f.at, lang)} {toLocalInput(f.at).slice(11)}</div>
                {f.body}
              </div>
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}

// ---------------- side facts and linked records
/** Created and updated, as one quiet line at the end of the reference zone (the owner is in the card's head). */
function Dates({ r }: { r: Rec }) {
  const { t, lang } = useT();
  return <p className="ref-dates muted small">{t.created} {shortDate(r.createdTime, lang)} · {t.updated} {shortDate(r.updatedTime, lang)}</p>;
}

function Facts({ r }: { r: Rec }) {
  const { t, lang } = useT();
  const users = useUsers().data;
  return (
    <section className="facts">
      <dl className="kv kv-compact">
        <dt>{t.responsible}</dt><dd>{users?.find((u) => u.id === r.assignedById)?.name || '-'}</dd>
        <dt>{t.created}</dt><dd>{shortDate(r.createdTime, lang)}</dd>
        <dt>{t.updated}</dt><dd>{shortDate(r.updatedTime, lang)}</dd>
      </dl>
    </section>
  );
}

function Linked({ r }: { r: Rec }) {
  const { t } = useT();
  const portal = usePortal().data;
  const open = useOpenRecord();
  // The journey strip already shows the deal and the student's smart-process items
  const jet = journeyEt(r);
  const parent = jet ? null : r.parent;
  const children = jet ? r.children.filter((c) => c.entityTypeId !== jet) : r.children;
  if (!parent && !children.length) return null;
  return (
    <section className="linked">
      <h3><Link2 size={15} /> {t.linked}</h3>
      {parent && (
        <button className="linked-item" disabled={!parent.canRead} onClick={() => open(parent)}>
          <span className="eyebrow">{t.parentDeal}</span>
          <span className="linked-title">{nice(parent.title)}</span>
          <StageBadge info={stageInfo(portal, parent.stageId)} />
        </button>
      )}
      {children.map((c) => {
        const info = stageInfo(portal, c.stageId);
        return (
          <button key={`${c.entityTypeId}:${c.id}`} className="linked-item" onClick={() => open(c)}>
            <span className="eyebrow">{nice(c.typeTitle)} · {info.pipeline ? nice(info.pipeline.name).replace(/^.*\((.*)\)$/, '$1') : ''}</span>
            <span className="linked-title">{nice(c.title)}</span>
            <span className="linked-foot">
              <StageBadge info={info} />
              {info.total > 0 && info.index >= 0 && <Progress value={info.index + 1} total={info.total} tone={info.stage?.semantics === 'success' ? 'success' : 'brand'} />}
              {info.stage?.semantics === 'success' && <CircleCheck size={14} className="text-success" />}
            </span>
          </button>
        );
      })}
    </section>
  );
}

// The dashboard resolves app progress through the record’s linked student across team menus.
function WorkflowRequirements({ r, access }: { r: Rec; access: ReturnType<typeof useAppAccess> }) {
  const enabled = !!access.data?.configured;
  const { entityTypeId: et, id } = r;
  const { t, lang } = useT();
  const ft = useFT();
  const a = useAppT();
  const account = useAppLink(et, id, enabled);
  const studentId = enabled ? account.data?.student?.id : undefined;
  const canReview = !!studentId && !!account.data?.canWrite;
  const lists = useChecklists(et, id, canReview ? studentId : undefined);
  const [panel, setPanel] = useState<'docs' | 'forms' | null>(null);
  const loading = access.isLoading || (enabled && account.isLoading);
  const notice = loading || access.error || account.error ? null
    : !enabled ? a.notConfiguredTitle : !studentId ? a.notInApp : !canReview ? t.readOnly : null;
  const counts = { docs: lists.data?.materials, forms: lists.data?.forms };
  const titles = { docs: ft.materials, forms: ft.admissions };
  return <div className="uni-tools workflow-requirements">
    {!!lists.data?.reviewCount && <button type="button" className="btn btn-sm" onClick={() => setPanel('docs')}>
      <Badge tone="warning">{{ mn: 'Гараар шалгах', en: 'Manual review', ko: '수동 검토' }[lang]} · {lists.data.reviewCount}</Badge>
    </button>}
    {notice && <span className="muted small">{notice}</span>}
    {access.error && <ErrorBox error={access.error} onRetry={() => void access.refetch()} />}
    {account.error && <ErrorBox error={account.error} onRetry={() => void account.refetch()} />}
    {lists.error && <ErrorBox error={lists.error} onRetry={() => void lists.refetch()} />}
    {(['docs', 'forms'] as const).map(key => {
      const count = counts[key];
      return <button key={key} type="button" className="btn btn-sm" aria-haspopup="dialog" onClick={() => setPanel(key)}>
        {key === 'forms' ? <FileCheck2 size={15}/> : <ClipboardList size={15}/>} {titles[key]}
        <span className={`fsection-count ${count?.total && count.done === count.total ? 'complete' : ''}`}>
          {count ? ft.filledN(count.done, count.total) : loading || lists.isLoading ? '…' : '-'}
        </span>
      </button>;
    })}
    {panel && <Modal title={panel === 'forms' ? ft.admissionsTitle : ft.materialsTitle} onClose={() => setPanel(null)}
      size={panel === 'forms' ? 'xl' : 'lg'}>
      {loading ? <Skeleton lines={2} />
        : access.error ? <ErrorBox error={access.error} onRetry={() => void access.refetch()} />
        : !enabled ? a.notConfiguredTitle
        : account.error ? <ErrorBox error={account.error} onRetry={() => void account.refetch()} />
        : !studentId ? a.notInApp
        : panel === 'docs' ? <StudentDocuments et={et} id={id} />
        : !canReview ? t.readOnly
        : <AdvisorForms expanded admissions checklist={counts.forms} et={et} id={id} studentId={studentId} />}
    </Modal>}
  </div>;
}
