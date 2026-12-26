import { useMemo, useState, type ReactNode } from 'react';
import { AwaySwitch } from '../components/RefundPanel';
import { Link, useNavigate } from 'react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { StaffTodo } from '@eduline/api';
import { daysLeft, forToday, useTaskChange, useTasks, type StaffTask } from '../tasks';
import { useTaskT } from '../tasksText';
import { useAutomationText } from '../automationText';
import {
  Users, AlarmClock, Table2, ArrowRight, Sparkles, TrendingUp, Link2, Wallet, Inbox, Clock,
  FileCheck, Smartphone, ListTodo, Play, Check, ChevronDown, ChevronUp, ChevronRight, Phone, MessageCircle, PenLine, Building2, Landmark, Settings } from 'lucide-react';
import { api, qs } from '../api';
import { useUniMissing } from '../uni';
import { useUni } from '../uniText';
import { bitrixSignInHref } from '../backend';
import { useT } from '../i18n';
import { useLocalState, usePortal, useUsers, stageInfo, pipelineName, daysSince, money, sumByCurrency, fieldDef, shortDate, pipelineShort, stageColor, type Me, type Row } from '../lib';
import { SocialWaiting } from '../components/social/SocialChats';
import { teamRowsQuery } from '../university';
import { Callout, Card, EmptyState, PageHeader, Skeleton, Stat, ErrorBox, Avatar, Badge, Segmented, StageBadge, useMode, plainStage, ListNote, type ListState } from '../components/ui';
import { useUX } from '../uxText';
import { describe, kindOf, rankOf, urgency, type Kind } from '../nextStep';
import { useOpenRecord, useStartFocus } from '../components/RecordView';
import { WorkRow, WorkList, QuickMove, StepMove, NextAction, QuickFill, countStudents, studentKey } from '../components/WorkList';
import { todayForTeam } from '../../shared/milestones';
import { KR } from '../../shared/krflow';
import { pipelineOf, nextStage, NO_NEXT_STAGES, type Portal } from '../../shared/portal';
import { nice } from '../../shared/text';
import { SP, type Team } from '../../shared/teams';
import { hasJourney, phaseOf, spaSteps, type Phase } from '../../shared/flows';
import { PhaseTag } from '../components/Phase';
import { KrFollowups } from '../components/KrFollowups';
import { feeLeft } from '../components/ChangeSchool';
import { useSwapText } from '../swapText';
import { FeeBadge, NotFoundButton, UnpaidList } from '../components/FeeStatus';
import { useFeeText } from '../feeText';
import { HomeHero, WinsStrip, CaughtUp } from '../components/Cheer';
import { UpcomingFold } from './Calendar';
import { laterPipeline, useAlerts, type Alert } from '../journey';
import { useJT, type JourneyText } from '../journeyText';
import { ServiceMoney } from '../components/ServiceMoney';
import { FeedbackFold } from '../components/Feedback';
import { isLate, lateClass } from '../stageDays';
import { ParentWaiting } from '../components/ParentConsent';
import { useKtMe } from '../kt';
import { useKtT } from '../ktText';
import { useNavT } from '../navText';
import type { WorkMode } from '../navGroups';
import { useFinMe, useInbox } from '../finance';
import { useClockMe } from '../clock';
import { useClockT } from '../clockText';
import { useFin } from '../financeText';
import { useChangeRequests } from '../rules';

const inTeam = (team: Team, r: { entityTypeId: number; categoryId: number }) =>
  team.scopes.some((s) => s.entityTypeId === r.entityTypeId && s.categoryId === r.categoryId);


function ConnectCallout({ me }: { me: Me }) {
  const { t } = useT();
  const [hidden, setHidden] = useState(() => { try { return sessionStorage.getItem('et_hide_connect') === '1'; } catch { return false; } });
  if (hidden || me.bitrix.connected || !me.bitrix.oauthReady || me.persona.viewAs) return null;
  return (
    <Callout tone="brand" icon={<Link2 size={18} />} title={t.connectCallout}
      action={<div className="row-actions"><button className="btn btn-ghost btn-sm" onClick={() => { setHidden(true); try { sessionStorage.setItem('et_hide_connect', '1'); } catch { /* ignore */ } }}>{t.later}</button><a className="btn btn-primary btn-sm" href={bitrixSignInHref()}>{t.connectBitrix}</a></div>}>
      {t.connectCalloutText}
    </Callout>
  );
}

// =====================================================================================
// Consultant: "what do I do today?" One ranked list of at most five, the rest folded.
// =====================================================================================
interface MyWork extends ListState { needsUser?: boolean; rows: Row[]; tasks: { id: number; title: string; deadline: string | null }[] }
interface Followups {
  decisions: (Row & { kind: 'rejected' | 'declined' })[];
  later: (Row & { date: string | null; reason: string | null })[];
}

const isDeal = (r: Row) => r.entityTypeId === 2;
const TOP = 5;

type Rec = { entityTypeId: number; id: number };

/** One thing to do: a student (with the row to open) or a Bitrix24 task (with its link). */
export interface Item { key: string; name: string; text: string; when?: string; late?: boolean; row?: Row; href?: string; rank: number; urgency: number;
  icon?: ReactNode;
  /** A robot's to-do: opens its record, and can be ticked off. */
  open?: () => void; rec?: Rec; done?: { label: string; run: () => void } }

/** What «Эхлэх» opens one by one: exactly the records on the visible list, each once (a Bitrix24 task has no card). */
export function focusQueue(shown: Item[]): Rec[] {
  const by = new Map<string, Rec>();
  for (const x of shown) { const r = x.row || x.rec; if (r) by.set(`${r.entityTypeId}:${r.id}`, r); }
  return [...by.values()];
}

interface Student { key: string; head: Row; also: Row[]; kind: Kind }

/** Each student once, by their most urgent item that is theirs to do (waiting items only when nothing else is). */
function useStudents(rows: Row[]): Student[] {
  return useMemo(() => {
    const by = new Map<string, Row[]>();
    for (const r of rows) { const k = studentKey(r); by.set(k, [...(by.get(k) || []), r]); }
    return [...by.entries()].map(([key, items]) => {
      const sorted = [...items].sort((a, b) => rankOf(kindOf(a)) - rankOf(kindOf(b)) || urgency(b) - urgency(a));
      return { key, head: sorted[0], also: sorted.slice(1), kind: kindOf(sorted[0]) };
    });
  }, [rows]);
}

/** A row of the today list: number, who, the one sentence, and when. No buttons: the card is where things are done. */
export function TodayRow({ n, item, onOpen, first }: { n?: number; item: Item; onOpen: () => void; first?: string }) {
  const body = (
    <>
      {n !== undefined ? <span className="today-n" aria-hidden>{n}</span> : item.icon ? <span className="today-n" aria-hidden>{item.icon}</span> : <Avatar name={item.name} size={32} />}
      <span className="today-who">
        {first && <span className="today-first-tag">{first}</span>}
        <b className="today-name">{item.name}</b>
        <span className="today-do">{item.text}</span>
      </span>
      {item.when && <span className={`today-when ${item.late ? 'today-late' : ''}`}>{item.when}</span>}
      <ChevronRight size={18} className="muted" aria-hidden />
    </>
  );
  return (
    <li className={[item.done && 'today-item', first && 'today-first'].filter(Boolean).join(' ') || undefined}>
      {item.href ? <a className="today-row" href={item.href} target="_blank" rel="noreferrer noopener">{body}</a>
        : <button type="button" className="today-row" onClick={item.open || onOpen}>{body}</button>}
      {item.done && <button type="button" className="icon-btn" title={item.done.label} aria-label={item.done.label} onClick={item.done.run}><Check size={18} /></button>}
    </li>
  );
}

/** One part of the home page: work with students, or Eduline's own (the same names and colours as the menu). */
function ModePart({ mode, count, action, children }: { mode: WorkMode; count?: number; action?: ReactNode; children: ReactNode }) {
  const nt = useNavT();
  return (
    <section className={`home-mode home-${mode}`} aria-label={nt[mode]}>
      <h2>{nt[mode]}{!!count && <span className="chip-n">{count}</span>}{action}</h2>
      {children}
    </section>
  );
}

/** What waits for this person's decision in Eduline's own work, one line each: finance, working hours, suggested changes. */
function useDecisions(me?: Me): Item[] {
  const { t } = useT();
  const nt = useNavT();
  const fn = useFin();
  const ct = useClockT();
  const nav = useNavigate();
  const finMe = useFinMe().data; // the same lists the menu's numbers come from
  const inbox = useInbox(!!finMe).data;
  const clock = useClockMe().data;
  const asks = !!me && me.actual.role !== 'admin'; // an admin changes the rules directly
  const changes = (useChangeRequests(asks).data || []).filter((r) => r.canDecide).length;
  const line = (n: number, name: string, text: string, icon: ReactNode, to: string): Item[] => (n > 0 ? [{ key: to, name, text, icon, when: String(n), rank: 0, urgency: 0, open: () => nav(to) }] : []);
  const fin = (inbox?.toApprove || 0) + (inbox?.toPay || 0) + (inbox?.payrollToApprove || 0) + (inbox?.payrollToPay || 0);
  return [
    ...line(fin, fn.nav, nt.finance, <Landmark size={17} />, '/finance'),
    ...line(clock?.toCheck || 0, ct.nav, nt.hours, <Clock size={17} />, '/hours/team'),
    ...line(changes, t.settings, nt.changes, <Settings size={17} />, '/settings'),
  ];
}

/** A folded group under the list: one line until opened. */
export function Fold({ title, hint, children, defaultOpen = false }: { title: ReactNode; hint?: ReactNode; children: ReactNode; defaultOpen?: boolean }) {
  const [open, setOpen] = useState(defaultOpen);
  return (
    <section className={`fold ${open ? 'fold-open' : ''}`}>
      <button type="button" className="fold-head" aria-expanded={open} onClick={() => setOpen(!open)}>
        {open ? <ChevronDown size={16} /> : <ChevronRight size={16} />} <b>{title}</b>{hint && <span className="fold-hint">{hint}</span>}
      </button>
      {open && <div className="fold-body">{children}</div>}
    </section>
  );
}

export function ConsultantHome({ me, team }: { me: Me; team: Team }) {
  const { t } = useT();
  const ux = useUX();
  const nav = useNavigate();
  const portal = usePortal().data;
  const open = useOpenRecord();
  const startFocus = useStartFocus();
  const q = useQuery({ queryKey: ['mywork', me.persona.bitrixUserId, me.persona.viewAs?.label], queryFn: () => api.get<MyWork>('/api/mywork'), refetchInterval: 120_000 });
  const laterIn = laterPipeline(team.id);
  const fu = useQuery({ queryKey: ['kr-followups', laterIn, `${me.persona.bitrixUserId}:${me.persona.viewAs?.label || ''}`], enabled: !!laterIn, queryFn: () => api.get<Followups>(`/api/flow/kr/followups?pipeline=${laterIn}`), refetchInterval: 300_000 });
  const alerts = useAlerts(team.id, true, me.persona.viewAs?.label || '').data;
  const jt = useJT();
  const rows = useMemo(() => (q.data?.rows || []).filter((r) => inTeam(team, r)), [q.data, team]);
  const students = useStudents(rows);
  const at = useAutomationText();
  const qc = useQueryClient();
  const todos = useQuery({ queryKey: ['todos', me.persona.bitrixUserId], queryFn: () => api.get<StaffTodo[]>('/api/todos'), refetchInterval: 300_000 });
  const tick = useMutation({ mutationFn: (id: string) => api.post(`/api/todos/${encodeURIComponent(id)}/done`), onSettled: () => qc.invalidateQueries({ queryKey: ['todos'] }) });
  // The team's own day: in UTC it is still yesterday until 08:00 in Ulaanbaatar and 09:00 in Seoul
  const today = todayForTeam(team.id);
  const daysLate = (iso: string) => Math.max(0, Math.round((Date.parse(today) - Date.parse(iso)) / 864e5));
  const uni = useUni();
  const uniToFill = useUniMissing(me).data;
  const nt = useNavT();
  const taskItems = useTaskItems();
  const decisions = useDecisions(me);
  const allTodos = todos.data || [];
  const dueTodos = allTodos.filter((x) => !x.dueAt || x.dueAt.slice(0, 10) <= today);
  const laterTodos = allTodos.filter((x) => !dueTodos.includes(x));
  const hero = <><HomeHero me={me} team={team} /><WinsStrip me={me} team={team} /></>;

  if (q.isLoading) return <div className="page home-focus home-anim">{hero}<Skeleton lines={5} height={56} /></div>;
  if (q.error) return <div className="page home-focus home-anim">{hero}<PageHeader title={t.today} /><ErrorBox error={q.error} onRetry={() => q.refetch()} /></div>;
  if (q.data?.needsUser) {
    return (
      <div className="page home-focus home-anim">{hero}<PageHeader title={t.today} />
        <EmptyState icon={<Link2 size={22} />} title={me.persona.viewAs ? t.viewAs : t.connectCallout}
          action={!me.persona.viewAs && me.bitrix.oauthReady ? <a className="btn btn-primary" href={bitrixSignInHref()}>{t.connectBitrix}</a> : <Link className="btn" to="/settings">{t.viewAs}</Link>}>
          {me.persona.viewAs ? t.viewAsUser : t.connectCalloutText}
        </EmptyState>
      </div>
    );
  }

  const nameOf = (r: Row) => r.contact?.name || (r.title || `#${r.id}`).split(' — ')[0];
  // Promises first (a contact-again date reached, a task due), then students who need a decision, then the queue
  const fuKeys = new Set<string>();
  const items: Item[] = [];
  const later = fu.data?.later || [];
  for (const r of later.filter((x) => x.date && x.date <= today)) {
    const d = daysLate(r.date!);
    fuKeys.add(studentKey(r));
    items.push({ key: `due:${r.key}`, name: nameOf(r), text: r.reason ? `${ux.doDue} · ${r.reason}` : ux.doDue, when: d ? ux.whenLate(d) : ux.whenToday, late: d > 0, row: r, rank: 0, urgency: d });
  }
  // Attendance near the legal limit, a registration fee about to run out: the same student's ordinary step waits for it
  for (const a of alerts || []) items.push(alertItem(a, jt, open));
  // What robots asked of the person (Settings → Automation): due ones on the list, the rest folded below.
  for (const x of dueTodos) {
    const d = x.dueAt ? daysLate(x.dueAt.slice(0, 10)) : 0;
    items.push({ key: `todo:${x.id}`, name: x.title || `#${x.itemId}`, text: x.text.split('\n')[0], when: d > 0 ? ux.whenLate(d) : ux.whenToday, late: d > 0, rank: 1, urgency: d, rec: { entityTypeId: x.entityTypeId, id: x.itemId },
      open: () => open({ entityTypeId: x.entityTypeId, id: x.itemId }), done: { label: at.todoTick, run: () => tick.mutate(x.id) } });
  }
  // Eduline's own work, apart from the students: tasks that are due, and what waits for this person's decision
  const work: Item[] = [...taskItems];
  const tasks = q.data?.tasks || [];
  const taskLink = (x: MyWork['tasks'][number]) => `${me.config.portalUrl}/company/personal/user/${me.persona.bitrixUserId}/tasks/task/view/${x.id}/`;
  const dueTasks = tasks.filter((x) => x.deadline && x.deadline.slice(0, 10) <= today);
  for (const x of dueTasks) {
    const d = daysLate(x.deadline!.slice(0, 10));
    work.push({ key: `task:${x.id}`, name: x.title, text: ux.doTask, when: d ? ux.whenLate(d) : ux.whenToday, late: d > 0, href: taskLink(x), rank: 1, urgency: d });
  }
  for (const r of fu.data?.decisions || []) {
    fuKeys.add(studentKey(r));
    items.push({ key: `dec:${r.key}`, name: nameOf(r), text: ux.doDecide, when: ux.whenDecide, row: r, rank: 2, urgency: 0 });
  }
  const waiting: Student[] = [];
  const quiet: Student[] = [];
  for (const s of students) {
    if (fuKeys.has(s.key)) continue;
    if (s.kind === 'waiting') { waiting.push(s); continue; }
    if (s.kind === 'quiet') { quiet.push(s); continue; }
    const step = describe(s.head, portal, ux);
    items.push({ key: s.key, name: nameOf(s.head), text: step.text, when: step.when, late: step.late, row: s.head, rank: 3 + rankOf(s.kind), urgency: urgency(s.head) });
  }
  items.sort((a, b) => a.rank - b.rank || b.urgency - a.urgency);
  work.sort((a, b) => b.urgency - a.urgency);
  work.push(...decisions);
  const workTop = work.slice(0, TOP);
  const workRest = work.slice(TOP);
  const top = items.slice(0, TOP);
  const rest = items.slice(TOP);
  const focusRows = focusQueue(top);
  const plain = (s: Student): Item => ({ key: s.key, name: nameOf(s.head), text: describe(s.head, portal, ux).text, row: s.head, rank: 9, urgency: 0 });
  const laterSoon = later.filter((x) => !x.date || x.date > today);
  const otherTasks = tasks.filter((x) => !dueTasks.includes(x));

  return (
    <div className="page home-focus home-anim">
      {hero}
      <PageHeader title={ux.todayTitle(top.length + workTop.length)} help={ux.tips.today} subtitle={items.length ? ux.todaySub : undefined}
        actions={focusRows.length > 0 && <button className="btn btn-primary btn-lg" onClick={() => startFocus(focusRows)} title={ux.startHint}><Play size={16} /> {ux.start}</button>} />
      <ConnectCallout me={me} />
      <SocialWaiting />
      <ListNote lists={[q.data]} />
      {top.length + work.length > 0 || uniToFill?.count ? (
        <>
          <ModePart mode="students" count={items.length}>
            {top.length ? (
              <ol className="today-list">{top.map((x, i) => <TodayRow key={x.key} n={i + 1} item={x} first={i ? undefined : nt.first} onOpen={() => x.row && open(x.row)} />)}</ol>
            ) : <p className="muted">{nt.studentsClear}</p>}
            {rest.length > 0 && (
              <Fold title={ux.restFold(rest.length)}>
                <ul className="today-list today-list-plain">{rest.map((x) => <TodayRow key={x.key} item={x} onOpen={() => x.row && open(x.row)} />)}</ul>
              </Fold>
            )}
            {!!uniToFill?.count && (
              <Link className="uni-home" to={`/universities?intake=${uniToFill.intake}`}><Building2 size={18} aria-hidden /><span>{uni.nav}: {uni.needAnswers(uniToFill.count)}</span><ChevronRight size={18} aria-hidden /></Link>
            )}
          </ModePart>
          {work.length > 0 && (
            <ModePart mode="eduline" count={work.length}>
              <ol className="today-list">{workTop.map((x, i) => <TodayRow key={x.key} n={i + 1} item={x} first={i || top.length ? undefined : nt.first} onOpen={() => {}} />)}</ol>
              {workRest.length > 0 && (
                <Fold title={ux.restFold(workRest.length)}>
                  <ul className="today-list today-list-plain">{workRest.map((x) => <TodayRow key={x.key} item={x} onOpen={() => {}} />)}</ul>
                </Fold>
              )}
            </ModePart>
          )}
        </>
      ) : (
        <CaughtUp>{ux.todayClear}</CaughtUp>
      )}

      {/* The team overview's numbers and stage spread, for my own students */}
      <WeekStats rows={rows} />

      <div className="folds">
        <UpcomingFold team={team} mine Fold={Fold} />
        <FeedbackFold Fold={Fold} />
        <ParentWaiting Fold={Fold} />
        {rows.length > 0 && (
          <Fold title={t.stageSpread} hint={ux.studentCount(countStudents(rows))}>
            <div className="fold-cards">
              {hasJourney(team) ? <JourneyCards rows={rows} portal={portal} />
                : <StageBars rows={rows} portal={portal} title={t.stageSpread} onPick={(s) => nav(`/sheet?stage=${encodeURIComponent(s)}`)} />}
            </div>
          </Fold>
        )}
        {waiting.length > 0 && (
          <Fold title={ux.waitingFold(waiting.length)} hint={ux.waitingFoldHint}>
            <ul className="today-list today-list-plain">{waiting.map((s) => <TodayRow key={s.key} item={plain(s)} onOpen={() => open(s.head)} />)}</ul>
          </Fold>
        )}
        {laterSoon.length > 0 && (
          <Fold title={ux.laterFold(laterSoon.length)}>
            <ul className="today-list today-list-plain">
              {laterSoon.map((r) => <TodayRow key={r.key} item={{ key: r.key, name: nameOf(r), text: r.reason || '', when: r.date || undefined, row: r, rank: 9, urgency: 0 }} onOpen={() => open(r)} />)}
            </ul>
          </Fold>
        )}
        {quiet.length > 0 && (
          <Fold title={ux.quietFold(quiet.length)} hint={ux.quietFoldHint}>
            <ul className="today-list today-list-plain">{quiet.map((s) => <TodayRow key={s.key} item={plain(s)} onOpen={() => open(s.head)} />)}</ul>
          </Fold>
        )}
        {laterTodos.length > 0 && (
          <Fold title={at.todosFold(laterTodos.length)}>
            <ul className="today-list today-list-plain">
              {laterTodos.map((x) => <TodayRow key={x.id} item={{ key: x.id, name: x.title || `#${x.itemId}`, text: x.text.split('\n')[0], when: x.dueAt?.slice(0, 10), rank: 9, urgency: 0,
                open: () => open({ entityTypeId: x.entityTypeId, id: x.itemId }), done: { label: at.todoTick, run: () => tick.mutate(x.id) } }} onOpen={() => {}} />)}
            </ul>
          </Fold>
        )}
        {otherTasks.length > 0 && (
          <Fold title={ux.tasksFold(otherTasks.length)}>
            <ul className="today-list today-list-plain">
              {otherTasks.map((x) => <TodayRow key={x.id} item={{ key: String(x.id), name: x.title, text: '', when: x.deadline?.slice(0, 10), href: taskLink(x), rank: 9, urgency: 0 }} onOpen={() => {}} />)}
            </ul>
          </Fold>
        )}
      </div>
    </div>
  );
}

/** The overview's four numbers, counted in students (one student can have a deal and several smart-process items):
 *  open, new this week, moved this week, and deals with no move for too long (stageDays.ts). The manager sees the team's, a
 *  consultant their own. */
export function weekStats(rows: Row[]) {
  const week = Date.now() - 7 * 864e5;
  return {
    active: countStudents(rows),
    fresh: countStudents(rows.filter((r) => Date.parse(r.createdTime || '') >= week)),
    moved: countStudents(rows.filter((r) => Date.parse(r.movedTime || '') >= week)),
    // Waiting only means something in the deal phase; SPA timing follows university deadlines instead
    stale: countStudents(rows.filter((r) => isDeal(r) && isLate(r.stageId, daysSince(r.movedTime || r.updatedTime)))),
  };
}

function WeekStats({ rows, loading }: { rows: Row[]; loading?: boolean }) {
  const { t } = useT();
  const stats = useMemo(() => weekStats(rows), [rows]);
  const v = (n: number) => (loading ? '…' : n);
  return (
    <div className="stats">
      <Stat label={t.active} value={v(stats.active)} hint={t.activeHint} icon={<Users size={18} />} />
      <Stat label={t.newThisWeek} value={v(stats.fresh)} hint={t.newHint} tone="brand" icon={<Sparkles size={18} />} />
      <Stat label={t.movedThisWeek} value={v(stats.moved)} hint={t.movedHint} tone="success" icon={<TrendingUp size={18} />} />
      <Stat label={t.attention} value={v(stats.stale)} hint={t.dealStaleHint} tone="warning" icon={<AlarmClock size={18} />} />
    </div>
  );
}

/** Students per stage as bars, in pipeline order. Clicking a bar opens the spreadsheet filtered to that stage. */
/** The two phases side by side: students per stage in ① Deals, then in ② SPA. Each opens its phase page. */
function JourneyCards({ rows, portal }: { rows: Row[]; portal?: Portal }) {
  const { t } = useT();
  const nav = useNavigate();
  const deal = rows.filter((r) => r.entityTypeId === 2);
  const spa = rows.filter((r) => phaseOf(r.entityTypeId) === 'spa');
  const more = (p: Phase) => <Link className="btn btn-ghost btn-sm" to={`/flow/${p}`} aria-label={p === 'deal' ? t.phaseDealLong : t.phaseSpaLong}><ArrowRight size={15} /></Link>;
  return (
    <>
      <StageBars rows={deal} portal={portal} title={<PhaseTag phase="deal" long />} count={deal.length} actions={more('deal')} className="card-phase card-phase-deal"
        onPick={(s) => nav(`/flow/deal?stage=${encodeURIComponent(s)}`)} />
      <StageBars rows={spa} portal={portal} title={<PhaseTag phase="spa" long />} count={spa.length} actions={more('spa')} className="card-phase card-phase-spa"
        onPick={(s) => nav(`/flow/spa?stage=${encodeURIComponent(s)}`)} />
    </>
  );
}

/** Journey order of a pipeline: smart-process steps 1., 2., 3. as the team works through them. */
const step = (p?: { entityTypeId: number; categoryId: number }) => {
  if (!p) return 0;
  const i = spaSteps(p.entityTypeId).indexOf(p.categoryId);
  return i >= 0 ? i : 100 + p.categoryId;
};

function StageBars({ rows, portal, onPick, title, count, actions, className }: { rows: Row[]; portal?: Portal; onPick?: (stageId: string) => void; title?: ReactNode; count?: number; actions?: ReactNode; className?: string }) {
  const { t } = useT();
  const groups = useMemo(() => {
    const m = new Map<string, { n: number; stale: number }>();
    for (const r of rows) {
      const g = m.get(r.stageId) || { n: 0, stale: 0 };
      g.n++; if (isLate(r.stageId, daysSince(r.movedTime || r.updatedTime))) g.stale++;
      m.set(r.stageId, g);
    }
    return [...m.entries()].map(([id, g]) => ({ id, ...g, info: stageInfo(portal, id) }))
      .sort((a, b) => (a.info.pipeline?.entityTypeId ?? 0) - (b.info.pipeline?.entityTypeId ?? 0) || step(a.info.pipeline) - step(b.info.pipeline) || (a.info.stage?.sort ?? 0) - (b.info.stage?.sort ?? 0));
  }, [rows, portal]);
  const max = Math.max(1, ...groups.map((g) => g.n));
  let lastPipe = '';
  return (
    <Card title={title || t.byStage} count={count} actions={actions} className={className}>
      {!groups.length ? <p className="muted small">{t.nothingHere}</p> : (
        <ul className="bars">
          {groups.map((g) => {
            const pipe = g.info.pipeline ? (g.info.pipeline.entityTypeId === 2 ? nice(g.info.pipeline.name) : pipelineShort(portal, g.info.pipeline.entityTypeId, g.info.pipeline.categoryId)) : '';
            const head = pipe !== lastPipe ? (lastPipe = pipe) : null;
            return (
              <li key={g.id}>
                {head && groups.some((x) => x.info.pipeline !== g.info.pipeline) && <div className="bars-head">{head}</div>}
                <button className="bar-row" onClick={() => onPick?.(g.id)} disabled={!onPick}>
                  <span className="bar-label">{g.info.name}</span>
                  <span className="bar-track">
                    <span className="bar-fill" style={{ width: `${(g.n / max) * 100}%` }}>
                      {g.stale > 0 && <span className="bar-stale" style={{ width: `${(g.stale / g.n) * 100}%` }} />}
                    </span>
                  </span>
                  <span className="bar-n">{g.n}</span>
                </button>
              </li>
            );
          })}
        </ul>
      )}
      {groups.some((g) => g.stale) && <div className="bars-legend"><i className="fresh" />{t.inMotion}<i />{t.attentionHint}</div>}
    </Card>
  );
}

// =====================================================================================
// Manager: "how is my team doing, and who needs help?"
// =====================================================================================
/** The person's own tasks (Даалгавар) that belong on today's list: due, urgent, or with something new. */
function useTaskItems(): Item[] {
  const ux = useUX();
  const tt = useTaskT();
  const nav = useNavigate();
  const change = useTaskChange();
  const list = useTasks('mine').data?.items || [];
  return forToday(list).map((x: StaffTask) => {
    const left = daysLeft(x);
    const from = x.creatorName && x.createdBy !== x.assigneeId ? `${tt.giver}: ${x.creatorName}` : '';
    return { key: `mytask:${x.id}`, name: x.title, icon: <ListTodo size={17} />, text: [tt.nav, x.student, from].filter(Boolean).join(' · '), rank: 1, urgency: left === null ? 0 : -left, late: left !== null && left < 0,
      when: left === null ? undefined : left < 0 ? ux.whenLate(-left) : left === 0 ? ux.whenToday : x.dueOn!, open: () => nav(`/tasks?t=${x.id}`),
      done: { label: tt.tick, run: () => change.mutate({ id: x.id, status: 'done' }) } };
  });
}

/** Eduline's own work on the home pages that have no "today" list of their own: the tasks that are due and what waits
 *  for this person's decision. Nothing shows while there is none; more than three stay under a line. */
export function MyTasks({ me }: { me?: Me }) {
  const tt = useTaskT();
  const ux = useUX();
  const tasks = useTaskItems();
  const decisions = useDecisions(me);
  const items = [...tasks, ...decisions];
  if (!items.length) return null;
  const rows = (list: Item[]) => <ul className="today-list today-list-plain">{list.map((x) => <TodayRow key={x.key} item={x} onOpen={() => {}} />)}</ul>;
  const cut = items.length > 4 ? 3 : items.length;
  return (
    <ModePart mode="eduline" count={items.length} action={tasks.length > 0 && <Link className="btn btn-ghost btn-sm" to="/tasks">{tt.board} <ArrowRight size={14} /></Link>}>
      <div className="card home-rows">{rows(items.slice(0, cut))}</div>
      {items.length > cut && <Fold title={ux.restFold(items.length - cut)}>{rows(items.slice(cut))}</Fold>}
    </ModePart>
  );
}

// What robots asked of the person, on the home pages that have no "today" list of their own (Settings → Automation).
// Nothing shows while there is none.
export function RobotTodos({ me }: { me: Me }) {
  const at = useAutomationText();
  const qc = useQueryClient();
  const open = useOpenRecord();
  const todos = useQuery({ queryKey: ['todos', me.persona.bitrixUserId], enabled: !!me.persona.bitrixUserId, queryFn: () => api.get<StaffTodo[]>('/api/todos'), refetchInterval: 300_000 });
  const tick = useMutation({ mutationFn: (id: string) => api.post(`/api/todos/${encodeURIComponent(id)}/done`), onSettled: () => qc.invalidateQueries({ queryKey: ['todos'] }) });
  const list = todos.data || [];
  if (!list.length) return null;
  return (
    <Card title={at.todoDo} count={list.length} flush>
      <ul className="today-list today-list-plain">
        {list.map((x) => <TodayRow key={x.id} item={{ key: x.id, name: x.title || `#${x.itemId}`, text: x.text.split('\n')[0], when: x.dueAt?.slice(0, 10), rank: 9, urgency: 0,
          open: () => open({ entityTypeId: x.entityTypeId, id: x.itemId }), done: { label: at.todoTick, run: () => tick.mutate(x.id) } }} onOpen={() => {}} />)}
      </ul>
    </Card>
  );
}

/** A student to look after, as a line of the today list. Attendance under the limit comes before everything. */
function alertItem(a: Alert, jt: JourneyText, open: (r: { entityTypeId: number; id: number }) => void): Item {
  const rec = { entityTypeId: a.entityTypeId, id: a.id };
  const low = a.kind === 'attendance';
  return { key: `alert:${a.kind}:${a.id}`, name: a.student, text: low ? jt.alertAttendance(a.term!, a.attendance!) : jt.alertFee(a.daysLeft), late: low ? a.level !== 'warn' : a.daysLeft <= 14,
    when: low ? `${a.attendance}%` : a.daysLeft < 0 ? jt.over : jt.days(a.daysLeft), rec, open: () => open(rec), rank: low && a.level !== 'warn' ? -1 : 1, urgency: low ? 100 - a.attendance! : 60 - a.daysLeft };
}

/** The same students on the manager's page, for the whole team. */
function TeamAlerts({ me, team }: { me: Me; team: Team }) {
  const jt = useJT();
  const open = useOpenRecord();
  const list = useAlerts(team.id, false, me.persona.viewAs?.label || '').data || [];
  if (!list.length) return null;
  return (
    <Fold title={`${jt.alerts} (${list.length})`} hint={jt.alertsHint} defaultOpen={list.length <= 5}>
      <ul className="today-list today-list-plain">{list.map((a) => alertItem(a, jt, open)).map((x) => <TodayRow key={x.key} item={x} onOpen={() => {}} />)}</ul>
    </Fold>
  );
}

export function ManagerHome({ me, team }: { me: Me; team: Team }) {
  const { t, lang } = useT();
  const ux = useUX();
  const portal = usePortal().data;
  const users = useUsers().data;
  const nav = useNavigate();
  const teamQuery = teamRowsQuery(team.id);
  const q = useQuery({ queryKey: ['records', teamQuery], queryFn: () => api.get<{ rows: Row[] } & ListState>(`/api/records?${teamQuery}`), refetchInterval: 120_000 });
  const log = useQuery({ queryKey: ['log'], queryFn: () => api.get<any[]>('/api/log'), retry: false });
  const rows = q.data?.rows || [];
  const week = Date.now() - 7 * 864e5;
  const people = useMemo(() => {
    const m = new Map<number, { id: number; active: Set<string>; stale: Set<string>; moved: Set<string>; oldest: number; tone: string }>();
    for (const r of rows) {
      const id = r.assignedById || 0;
      const p = m.get(id) || { id, active: new Set(), stale: new Set(), moved: new Set(), oldest: 0, tone: 'muted' };
      const d = isDeal(r) ? daysSince(r.movedTime || r.updatedTime) : 0;
      const k = studentKey(r);
      p.active.add(k); if (isDeal(r) && isLate(r.stageId, d)) p.stale.add(k); if (Date.parse(r.movedTime || '') >= week) p.moved.add(k); if (d > p.oldest) { p.oldest = d; p.tone = lateClass(r.stageId, d) || 'muted'; }
      m.set(id, p);
    }
    return [...m.values()].map((p) => ({ id: p.id, active: p.active.size, stale: p.stale.size, moved: p.moved.size, oldest: p.oldest, tone: p.tone }))
      .sort((a, b) => b.stale - a.stale || b.active - a.active);
  }, [rows]); // eslint-disable-line react-hooks/exhaustive-deps
  const longest = rows.filter(isDeal).sort((a, b) => daysSince(b.movedTime) - daysSince(a.movedTime)).slice(0, 8);
  const name = (id: number) => users?.find((u) => u.id === id)?.name || (id ? `#${id}` : t.unassigned);

  return (
    <div className="page home-focus home-anim">
      <HomeHero me={me} team={team} />
      <WinsStrip me={me} team={team} />
      <PageHeader title={t.overview} subtitle={team.name[lang]} help={ux.tips.manager} />
      <ConnectCallout me={me} />
      <RobotTodos me={me} />
      {q.error && <ErrorBox error={q.error} onRetry={() => q.refetch()} />}
      <ListNote lists={[q.data]} />
      <WeekStats rows={rows} loading={q.isLoading} />
      <UnpaidList me={me} />
      <TeamAlerts me={me} team={team} />
      <KrFollowups teamId={team.id} viewKey={`m:${me.persona.viewAs?.label || ''}`} />
      <MyTasks me={me} />
      <Card title={t.consultants} count={people.length} flush>
        {q.isLoading ? <Skeleton lines={4} /> : (
          <table className="table table-click">
            <thead><tr><th>{t.responsible}</th><th className="num">{t.active}</th><th className="num">{t.attention}</th><th className="num">{t.movedThisWeek}</th><th>{t.longestWait}</th></tr></thead>
            <tbody>
              {people.map((p) => (
                <tr key={p.id} onClick={() => nav(`/students?assigned=${p.id}`)}>
                  <td><span className="person"><Avatar name={name(p.id)} size={28} />{name(p.id)}</span></td>
                  <td className="num">{p.active}</td>
                  <td className="num">{p.stale ? <Badge tone="warning">{p.stale}</Badge> : <span className="muted">0</span>}</td>
                  <td className="num">{p.moved}</td>
                  <td><span className={p.tone}>{t.days(p.oldest)}</span></td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
      <div className="folds">
        {team.workspace === 'consultant' && <UpcomingFold team={team} Fold={Fold} />}
        <FeedbackFold Fold={Fold} />
        {team.workspace === 'consultant' && <ParentWaiting Fold={Fold} />}
        {longest.length > 0 && (
          <Fold title={t.longestDeals}>
            <WorkList rows={longest} byStudent render={(r) => <WorkRow key={r.key} r={r} sub={null} aside={<span className="muted small">{name(r.assignedById || 0)}</span>} />} />
          </Fold>
        )}
        <Fold title={t.stageSpread}>
          <div className="fold-cards">
            {hasJourney(team) ? <JourneyCards rows={rows} portal={portal} />
              : <StageBars rows={rows} portal={portal} title={t.stageSpread} onPick={(s) => nav(`/sheet?stage=${encodeURIComponent(s)}`)} />}
          </div>
        </Fold>
        {!!log.data?.length && (
          <Fold title={t.teamActivity}>
            <ul className="activity">
              {log.data.slice(0, 10).map((l) => (
                <li key={l.id}>
                  <Avatar name={l.actor_name} size={24} />
                  <div><b>{l.actor_name}</b> <span className="muted">{l.action === 'stage' ? t.movedStage : l.action === 'note' ? t.wroteNote : l.action}</span>
                    <div className="small muted">{l.title} · {shortDate(`${String(l.at).replace(' ', 'T')}Z`, lang)}</div></div>
                </li>
              ))}
            </ul>
          </Fold>
        )}
      </div>
    </div>
  );
}

// =====================================================================================
// Queue teams: payments, KT phones. "What's waiting for me, oldest first?"
// =====================================================================================
const AMOUNT_FIELDS = ['UF_CRM_1787839771845'];
const FEE_TYPE_FIELDS = ['UF_CRM_1789377157591', 'UF_CRM_1787840057199'];
/** Хөнгөлөлт % (Урамшуулал): D2 Korea's discount, which replaced its fee-type list */
const DISCOUNT_FIELD = 'UF_CRM_1795152770637';
/** "4. Нягтлан буцаах": the money goes back to the student, so nothing here was "paid" by them. */
export const isRefund = (r: Pick<Row, 'entityTypeId'>) => r.entityTypeId === SP.REFUND;

/** Буцаах дүн and its currency: what the refund panel worked out, for the approver and the accountant's list. */
const REFUND_AMOUNT = ['UF_CRM_23_REFUND_AMOUNT', 'UF_CRM_23_CURRENCY'];
const REFUND_KRW = '2927';

/** The KT team's requests, bills and plans now live in the KT workspace; this points there from the old phones queue. */
function KtHomeHint() {
  const k = useKtT();
  const me = useKtMe().data;
  if (!me?.can.workspace) return null;
  return (
    <Callout tone="info" action={<Link className="btn btn-sm" to="/kt">{k.openKt}</Link>}>
      {k.homeHint}{me.newRequests ? ` ${k.newRequests(me.newRequests)}.` : ''}
    </Callout>
  );
}

export function QueueHome({ me, team }: { me: Me; team: Team }) {
  const { t, lang } = useT();
  const ux = useUX();
  const sw = useSwapText();
  const simple = useMode().mode === 'simple';
  const portal = usePortal().data;
  const users = useUsers().data;
  const [stage, setStage] = useState<string>('');
  const open = useOpenRecord();
  const ws = team.workspace;
  const columns = useMemo(() => {
    if (ws === 'payments') return [...AMOUNT_FIELDS, ...FEE_TYPE_FIELDS, DISCOUNT_FIELD, ...REFUND_AMOUNT];
    if (ws === 'approvals') return REFUND_AMOUNT;
    return [];
  }, [ws]);
  // The list shows the longest wait first, so when it is too long to load whole those are the ones to load
  const query = qs({ team: team.id, columns: columns.join(','), oldest: 1 });
  const q = useQuery({ queryKey: ['records', query], queryFn: () => api.get<{ rows: Row[] } & ListState>(`/api/records?${query}`), refetchInterval: 60_000 });
  // Whoever says they paid comes first: that money can be checked now
  const rows = useMemo(() => [...(q.data?.rows || [])].sort((a, b) => Number(!!b.fee?.saidAt) - Number(!!a.fee?.saidAt) || daysSince(b.movedTime) - daysSince(a.movedTime)), [q.data]);

  const stages = useMemo(() => {
    const m = new Map<string, number>();
    for (const r of rows) m.set(r.stageId, (m.get(r.stageId) || 0) + 1);
    return [...m.entries()].map(([id, n]) => ({ id, n, info: stageInfo(portal, id) }))
      .sort((a, b) => (a.info.pipeline?.categoryId ?? 0) - (b.info.pipeline?.categoryId ?? 0) || (a.info.stage?.sort ?? 0) - (b.info.stage?.sort ?? 0));
  }, [rows, portal]);
  const isLong = (r: Row) => isLate(r.stageId, daysSince(r.movedTime));
  const feeWords = useFeeText();
  const said = ws === 'payments' ? rows.filter((r) => r.fee?.saidAt).length : 0;
  const shown = stage === 'long' ? rows.filter(isLong) : stage === 'said' ? rows.filter((r) => r.fee?.saidAt) : stage ? rows.filter((r) => r.stageId === stage) : rows;
  const long = rows.filter(isLong).length;
  // A deal's amount and its currency: the opportunity carries currencyId, money fields carry "amount|CUR".
  const amountOf = (r: Row): [number, string] => {
    if (isRefund(r)) {
      return [Number(String(r.values?.[REFUND_AMOUNT[0]] ?? '').split('|')[0]) || 0, String(r.values?.[REFUND_AMOUNT[1]]) === REFUND_KRW ? 'KRW' : 'MNT'];
    }
    if (Number(r.opportunity) > 0) return [Number(r.opportunity), r.currencyId || ''];
    const v = AMOUNT_FIELDS.map((c) => r.values?.[c]).find((x) => x && Number(String(x).split('|')[0]) > 0);
    if (!v) return [0, ''];
    const [n, cur] = String(v).split('|');
    return [Number(n) || 0, cur || ''];
  };
  // Totals per currency: amounts in different currencies are never added together.
  const totals = useMemo(() => {
    if (ws !== 'payments') return [];
    return sumByCurrency(rows.map(amountOf));
  }, [ws, rows]); // eslint-disable-line react-hooks/exhaustive-deps
  const manyPipes = new Set(stages.map((x) => `${x.info.pipeline?.entityTypeId}:${x.info.pipeline?.categoryId}`)).size > 1;
  const pipeKey = (x: { info: ReturnType<typeof stageInfo> }) => x.info.pipeline ? `${x.info.pipeline.entityTypeId}:${x.info.pipeline.categoryId}` : '';
  const chip = (x: { id: string; n: number; info: ReturnType<typeof stageInfo> }) => (
    <button key={x.id} className={`chip ${stage === x.id ? 'chip-on' : ''}`} onClick={() => setStage(stage === x.id ? '' : x.id)} aria-pressed={stage === x.id}>
      <span className="stage-dot" style={{ background: stageColor(x.info.stage?.color) }} />
      {x.info.name}<span className="chip-n">{x.n}</span>
    </button>
  );

  const META = {
    payments: { title: t.paymentsTitle, lead: t.paymentsLead, list: t.listPayments },
    documents: { title: '', lead: '', list: '' }, // has its own page (Documents.tsx)
    phones: { title: t.phonesTitle, lead: t.phonesLead, list: t.listPhones },
    intake: { title: '', lead: '', list: '' }, // its own screen (Customers.tsx)
    schools: { title: t.schoolsTitle, lead: t.schoolsLead, list: t.listSchools },
    collateral: { title: t.collateralTitle, lead: t.collateralLead, list: t.listCollateral },
    approvals: { title: t.approvalsTitle, lead: t.approvalsLead, list: t.listApprovals },
    consultant: { title: '', lead: '', list: '' },
  }[ws];

  const amountOf2 = (r: Row) => { const [n, cur] = amountOf(r); return n ? (cur ? `${n}|${cur}` : n) : undefined; };
  // A changed contract (components/ChangeSchool.tsx): what was paid before counts, or partly goes back
  const creditOf = (r: Row) => (r.fee?.credit ? feeLeft(amountOf(r)[0], r.fee.credit) : null);
  const feeOf = (r: Row) => {
    const feeCode = FEE_TYPE_FIELDS.find((c) => r.values?.[c]);
    const discount = Number(r.values?.[DISCOUNT_FIELD]) || 0;
    return feeCode ? fieldDef(portal, r.entityTypeId, feeCode)?.items?.find((x) => x.id === String(r.values?.[feeCode]))?.value : discount ? `−${discount}%` : '';
  };
  const paySummary = (r: Row) => (
    <dl className="sheet-facts">
      <div><dt>{ux.sheetAmount}</dt><dd className="tnum">{money(amountOf2(r))}</dd></div>
      {creditOf(r) && <div><dt>{creditOf(r)!.back ? sw.giveBack : sw.left}</dt><dd className="tnum">{money(`${creditOf(r)!.back || creditOf(r)!.due}|${amountOf(r)[1]}`)}</dd></div>}
      {feeOf(r) && <div><dt>{ux.sheetFee}</dt><dd>{feeOf(r)}</dd></div>}
      <div><dt>{t.stage}</dt><dd>{stageInfo(portal, r.stageId).name}</dd></div>
    </dl>
  );
  const aside = (r: Row) => {
    if (ws === 'payments' || (ws === 'approvals' && isRefund(r))) {
      const amount = amountOf2(r);
      const feeCode = FEE_TYPE_FIELDS.find((c) => r.values?.[c]);
      const discount = Number(r.values?.[DISCOUNT_FIELD]) || 0;
      const fee = feeCode ? fieldDef(portal, r.entityTypeId, feeCode)?.items?.find((x) => x.id === String(r.values?.[feeCode]))?.value : discount ? `−${discount}%` : '';
      if (!amount) return <span className="reason reason-warn">{t.noAmount}</span>;
      const c = creditOf(r);
      if (c) return <div className="aside-stack"><b className="tnum">{money(`${c.back || c.due}|${amountOf(r)[1]}`)}</b><span className="muted small">{c.back ? sw.giveBack : sw.left}</span></div>;
      return <div className="aside-stack"><b className="tnum">{money(amount)}</b>{fee && <span className="muted small">{fee}</span>}</div>;
    }
    return null;
  };
  const action = (r: Row) => {
    const pipe = portal ? pipelineOf(portal, r.entityTypeId, r.categoryId) : undefined;
    if (!pipe || !r.canEdit) return undefined;
    // Every button below gives Bitrix24 the answer its own trigger waits for (the number and fee, "Материал бүрэн",
    // the fee date), so the robots behind the stage send the right e-mails (shared/process.ts).
    if (ws === 'phones' && pipe.stages.some((s) => s.semantics === 'success') && r.stageId.endsWith(':NEW')) {
      const won = pipe.stages.find((s) => s.semantics === 'success')!;
      const lost = pipe.stages.find((s) => s.semantics === 'failure');
      return <div className="row-actions">{lost && <QuickMove r={r} stageId={lost.id} label={t.markUnpaid} tone="danger" />}<StepMove r={r} stageId={won.id} label={t.markPaid} /></div>;
    }
    // Collateral: a student back in Mongolia leaves 4. СОЛОНГОСТ БАЙГАА at "ҮЛ ХӨДЛӨХ ХӨРӨНГӨ СУЛЛАСАН" (process map CP-014-02)
    if (ws === 'collateral') {
      const released = pipe.stages.find((s) => s.semantics === 'success');
      return released ? <StepMove r={r} stageId={released.id} label={t.releaseCollateral} /> : undefined;
    }
    const next = nextStage(pipe, r.stageId);
    // "Анхаарах шаардлагатай": the person decides on the card, no stage is offered in one click
    if (!next && NO_NEXT_STAGES.has(r.stageId)) return <button className="btn btn-sm" onClick={(e) => { e.stopPropagation(); open(r); }}>{ux.openCard}</button>;
    if (!next) return undefined;
    // No amount yet: confirming "paid" would be a guess, so the button opens the record to enter it
    if ((ws === 'payments' || (ws === 'approvals' && isRefund(r))) && !amountOf2(r)) return <button className="btn btn-sm" onClick={(e) => { e.stopPropagation(); open(r); }}><PenLine size={14} /> {t.enterAmount}</button>;
    // D2 Korea's fee: the fee date goes in through the fee route, which also clears a "continue unpaid" reminder
    const submit = r.entityTypeId === 2 && r.stageId === KR.FEE
      ? (f: Record<string, unknown>) => api.post(`/api/flow/deal/${r.id}/fee-paid`, { date: Object.values(f).find((v) => typeof v === 'string' && /^\d{4}-\d{2}-\d{2}/.test(v)) })
      : undefined;
    if (ws === 'payments') {
      // The accountant sees the amount and fee type before confirming: the robots e-mail the student right after
      const check = <StepMove r={r} stageId={next.id} submit={submit} tone={r.fee?.saidAt ? undefined : 'soft'} label={ux.check} confirmLabel={isRefund(r) || creditOf(r)?.back ? ux.sheetRefundedYes : ux.sheetPaidYes} summary={paySummary(r)} />;
      return r.fee?.saidAt ? <div className="row-actions"><NotFoundButton id={r.id} />{check}</div> : check;
    }
    return <StepMove r={r} stageId={next.id} submit={submit} summary={isRefund(r) ? paySummary(r) : undefined} label={<>{simple ? plainStage(nice(next.name)) : nice(next.name)} <ArrowRight size={14} /></>} />;
  };

  const oldest = rows[0];
  const summary = [
    t.sumWaiting(rows.length),
    long ? t.sumLong(long) : '',
    ws === 'payments' ? (totals.length ? t.sumTotal(totals.join(' · ')) : '') : oldest ? t.sumOldest(oldest.contact?.name || oldest.title, t.days(daysSince(oldest.movedTime))) : '',
  ].filter(Boolean);
  const pipeGroups = [...new Set(stages.map((x) => pipeKey(x)))];
  const title = stage === 'long' ? t.waitingLong : stage === 'said' ? feeWords.said : stage ? stageInfo(portal, stage).name : META.list;

  return (
    <div className="page home-anim">
      <HomeHero me={me} team={team} />
      <WinsStrip me={me} team={team} />
      <PageHeader title={META.title} subtitle={META.lead} help={ux.tips[ws as keyof typeof ux.tips]} />
      <ConnectCallout me={me} />
      <MyTasks me={me} />
      <RobotTodos me={me} />
      {ws === 'phones' && <KtHomeHint />}
      {ws === 'payments' && <UnpaidList me={me} />}
      {ws === 'approvals' && <AwaySwitch />}
      {(ws === 'payments' || ws === 'approvals') && <ServiceMoney />}
      <Card title={title} count={q.isLoading ? undefined : shown.length} flush className={`queue-${ws}`}>
        {!q.isLoading && rows.length > 0 && <p className="queue-summary">{summary.join(' · ')}</p>}
        {(stages.length > 1 || said > 0 || (long > 0 && long < rows.length)) && (
          <>
            <div className="card-chips queue-chips" role="group" aria-label={t.stagesFilter}>
              <button className={`chip ${stage === '' ? 'chip-on' : ''}`} onClick={() => setStage('')} aria-pressed={stage === ''}>{t.queueAll}<span className="chip-n">{rows.length}</span></button>
              {said > 0 && <button className={`chip ${stage === 'said' ? 'chip-on' : ''}`} onClick={() => setStage(stage === 'said' ? '' : 'said')} aria-pressed={stage === 'said'}>{feeWords.said}<span className="chip-n">{said}</span></button>}
              {long > 0 && long < rows.length && <button className={`chip chip-warn ${stage === 'long' ? 'chip-on' : ''}`} onClick={() => setStage(stage === 'long' ? '' : 'long')} aria-pressed={stage === 'long'}><Clock size={13} /> {t.waitingLong}<span className="chip-n">{long}</span></button>}
              {!simple && stages.length > 1 && !manyPipes && stages.map((x) => chip(x))}
            </div>
            {!simple && stages.length > 1 && manyPipes && (
              // Many pipelines: one line per pipeline, its name once, then its stages
              <div className="chip-groups queue-chips" role="group" aria-label={t.stagesFilter}>
                {pipeGroups.map((k) => {
                  const list = stages.filter((x) => pipeKey(x) === k);
                  const pl = list[0].info.pipeline;
                  return (
                    <div key={k} className="chip-group">
                      <span className="chip-group-label">{pl ? pipelineName(portal, pl.entityTypeId, pl.categoryId) : ''}</span>
                      <div className="chip-group-chips">{list.map((x) => chip(x))}</div>
                    </div>
                  );
                })}
              </div>
            )}
            {/* Phones: one picker instead of rows of chips */}
            <label className={`queue-pick ${simple && stages.length > 1 ? 'queue-pick-on' : ''}`}>
              <span>{t.stagePick}</span>
              <select value={stage} onChange={(e) => setStage(e.target.value)}>
                <option value="">{t.queueAll} ({rows.length})</option>
                {long > 0 && long < rows.length && <option value="long">{t.waitingLong} ({long})</option>}
                {stages.length > 1 && pipeGroups.map((k) => {
                  const list = stages.filter((x) => pipeKey(x) === k);
                  const pl = list[0].info.pipeline;
                  const opts = list.map((x) => <option key={x.id} value={x.id}>{x.info.name} ({x.n})</option>);
                  return manyPipes ? <optgroup key={k} label={pl ? pipelineName(portal, pl.entityTypeId, pl.categoryId) : ''}>{opts}</optgroup> : opts;
                })}
              </select>
            </label>
          </>
        )}
        <ListNote lists={[q.data]} />
        {q.isLoading ? <Skeleton lines={6} /> : q.error ? <ErrorBox error={q.error} onRetry={() => q.refetch()} /> : (
          <WorkList rows={shown} limit={simple ? 10 : 50} render={(r) => <WorkRow key={r.key} r={r} showPipeline tag={ws === 'payments' && <FeeBadge fee={r.fee} />} aside={aside(r)} action={action(r)} />}
            empty={<CaughtUp>{t.allClear}</CaughtUp>} />
        )}
      </Card>
      {(ws === 'approvals' || ws === 'collateral') && <div className="folds"><FeedbackFold Fold={Fold} record={ws === 'collateral'} /></div>}
    </div>
  );
}

