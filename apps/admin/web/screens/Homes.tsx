import { useMemo, useState, type ReactNode } from 'react';
import { Link, useNavigate } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import {
  Users, AlarmClock, Table2, ArrowRight, Sparkles, TrendingUp, Link2, Wallet, Inbox, Clock,
  FileCheck, Smartphone, ListTodo, Play, ChevronDown, ChevronUp, Phone, MessageCircle, PenLine,
} from 'lucide-react';
import { api, qs } from '../api';
import { useT } from '../i18n';
import { useLocalState, usePortal, useUsers, stageInfo, pipelineName, daysSince, money, fieldDef, shortDate, pipelineShort, stageColor, type Me, type Row } from '../lib';
import { Callout, Card, EmptyState, PageHeader, Progress, Skeleton, Stat, ErrorBox, Avatar, Badge, Segmented, StageBadge } from '../components/ui';
import { useOpenRecord, useStartFocus } from '../components/RecordView';
import { WorkRow, WorkList, QuickMove, StepMove, NextAction, QuickFill, countStudents, studentKey } from '../components/WorkList';
import { entryRule } from '../../shared/process';
import { KR } from '../../shared/krflow';
import { pipelineOf, nextStage, type Portal } from '../../shared/portal';
import { nice } from '../../shared/text';
import type { Team } from '../../shared/teams';
import { hasJourney, phaseOf, spaSteps, type Phase } from '../../shared/flows';
import { PhaseTag } from '../components/Phase';
import { KrFollowups } from '../components/KrFollowups';
import { HomeHero, WinsStrip, CaughtUp } from '../components/Cheer';

const inTeam = (team: Team, r: { entityTypeId: number; categoryId: number }) =>
  team.scopes.some((s) => s.entityTypeId === r.entityTypeId && s.categoryId === r.categoryId);


function ConnectCallout({ me }: { me: Me }) {
  const { t } = useT();
  const [hidden, setHidden] = useState(() => { try { return sessionStorage.getItem('et_hide_connect') === '1'; } catch { return false; } });
  if (hidden || me.bitrix.connected || !me.bitrix.oauthReady || me.persona.viewAs) return null;
  return (
    <Callout tone="brand" icon={<Link2 size={18} />} title={t.connectCallout}
      action={<div className="row-actions"><button className="btn btn-ghost btn-sm" onClick={() => { setHidden(true); try { sessionStorage.setItem('et_hide_connect', '1'); } catch { /* ignore */ } }}>{t.later}</button><a className="btn btn-primary btn-sm" href="/auth/bitrix/start">{t.connectBitrix}</a></div>}>
      {t.connectCalloutText}
    </Callout>
  );
}

// =====================================================================================
// Consultant: "what do I do today?"
// =====================================================================================
interface MyWork { needsUser?: boolean; rows: Row[]; tasks: { id: number; title: string; deadline: string | null }[] }

/** What a consultant should do about one item, most urgent first:
 *  reach out (deals only: new, or no movement for 7+ days), fill missing info, move on, or nothing for now.
 *  Time spent in an SPA step doesn't matter (students sign months before applications open); university
 *  deadlines will set SPA urgency once they're in the data. Students parked in "contact later" deal stages are
 *  closed in Bitrix24, so they never show here. */
type Kind = 'reach' | 'fill' | 'move' | 'other';
const KINDS: Kind[] = ['reach', 'fill', 'move', 'other'];
const isDeal = (r: Row) => r.entityTypeId === 2;
const NEW_DAYS = 3;
const STALE_DAYS = 7;
const isNew = (r: Row) => isDeal(r) && daysSince(r.createdTime) <= NEW_DAYS;
const kindOf = (r: Row): Kind =>
  isDeal(r) && (isNew(r) || daysSince(r.movedTime || r.updatedTime) >= STALE_DAYS) ? 'reach'
    : r.next && r.missing?.length ? 'fill' : r.next ? 'move' : 'other';
/** Within a kind: new students first, then deals that have waited longest, then SPA items in their usual order.
 *  (SPA ordering is where application deadlines will plug in.) */
const urgency = (r: Row) => (isNew(r) ? 1e6 : 0) + (isDeal(r) ? 1e4 + daysSince(r.movedTime || r.updatedTime) : 0);

function reasonOf(r: Row, t: ReturnType<typeof useT>['t']) {
  const k = kindOf(r);
  if (k === 'reach') return isNew(r) ? t.reasonNew : t.reasonStale(daysSince(r.movedTime || r.updatedTime));
  if (k === 'fill') return t.reasonFill(r.missing!.length);
  if (k === 'move') return t.reasonMove;
  return '';
}

interface Student { key: string; head: Row; also: Row[]; kind: Kind }

function useQueue(rows: Row[]): Student[] {
  return useMemo(() => {
    const by = new Map<string, Row[]>();
    for (const r of rows) { const k = studentKey(r); by.set(k, [...(by.get(k) || []), r]); }
    const rank = (r: Row) => KINDS.indexOf(kindOf(r));
    const list = [...by.entries()].map(([key, items]) => {
      const sorted = [...items].sort((a, b) => rank(a) - rank(b) || urgency(b) - urgency(a));
      return { key, head: sorted[0], also: sorted.slice(1), kind: kindOf(sorted[0]) };
    });
    return list.sort((a, b) => KINDS.indexOf(a.kind) - KINDS.indexOf(b.kind) || urgency(b.head) - urgency(a.head));
  }, [rows]);
}

const today = () => new Date(new Date().toDateString()).getTime() + 864e5;

export function ConsultantHome({ me, team }: { me: Me; team: Team }) {
  const { t, lang } = useT();
  const startFocus = useStartFocus();
  const [showOther, setShowOther] = useState(false);
  const q = useQuery({ queryKey: ['mywork', me.persona.bitrixUserId, me.persona.viewAs?.label], queryFn: () => api.get<MyWork>('/api/mywork'), refetchInterval: 120_000 });
  const rows = useMemo(() => (q.data?.rows || []).filter((r) => inTeam(team, r)), [q.data, team]);
  const queue = useQueue(rows);
  const todo = queue.filter((s) => s.kind !== 'other');
  const first = todo[0];
  const tasks = q.data?.tasks || [];
  const dueTasks = tasks.filter((x) => x.deadline && Date.parse(x.deadline) < today());
  const laterTasks = tasks.filter((x) => !dueTasks.includes(x));
  const showDays = isDeal;
  const hero = <><HomeHero me={me} team={team} /><WinsStrip me={me} team={team} /></>;

  if (q.isLoading) return <div className="page home-focus home-anim">{hero}<Skeleton lines={1} height={150} /><Skeleton lines={5} /></div>;
  if (q.error) return <div className="page home-focus home-anim">{hero}<PageHeader title={t.today} /><ErrorBox error={q.error} onRetry={() => q.refetch()} /></div>;
  if (q.data?.needsUser) {
    return (
      <div className="page home-focus home-anim">{hero}<PageHeader title={t.today} />
        <EmptyState icon={<Link2 size={22} />} title={me.persona.viewAs ? t.viewAs : t.connectCallout}
          action={!me.persona.viewAs && me.bitrix.oauthReady ? <a className="btn btn-primary" href="/auth/bitrix/start">{t.connectBitrix}</a> : <Link className="btn" to="/admin">{t.viewAs}</Link>}>
          {me.persona.viewAs ? t.viewAsUser : t.connectCalloutText}
        </EmptyState>
      </div>
    );
  }

  const name = (r: Row) => r.contact?.name || r.title;
  const row = (s: Student) => (
    <WorkRow key={s.key} r={s.head} also={s.also} showDays={(x) => showDays(x) && !(x === s.head && s.kind === 'reach')}
      sub={isDeal(s.head) ? null : undefined}
      tag={isNew(s.head) ? <Badge tone="brand">{t.newTag}</Badge> : undefined}
      note={s.kind === 'reach' ? <span className={`reason ${isNew(s.head) ? '' : 'reason-warn'}`}>{reasonOf(s.head, t)}</span> : undefined}
      action={<NextAction r={s.head} />} below={<QuickFill r={s.head} />} />
  );
  const section = (kind: Exclude<Kind, 'other'>, title: string, hint: string) => {
    const list = todo.slice(1).filter((s) => s.kind === kind);
    if (!list.length) return null;
    return (
      <section className="home-sec" aria-labelledby={`sec-${kind}`}>
        <header className="home-sec-head"><h2 id={`sec-${kind}`}>{title} <span className="count">{list.length}</span></h2><p>{hint}</p></header>
        <ul className="wlist">{list.map(row)}</ul>
      </section>
    );
  };
  const others = queue.filter((s) => s.kind === 'other');
  const taskLink = (x: MyWork['tasks'][number]) => `${me.config.portalUrl}/company/personal/user/${me.persona.bitrixUserId}/tasks/task/view/${x.id}/`;
  const taskList = (list: MyWork['tasks']) => (
    <ul className="tasks">
      {list.map((x) => (
        <li key={x.id}>
          <ListTodo size={15} className="muted" />
          <a href={taskLink(x)} target="_blank" rel="noreferrer noopener">{x.title}</a>
          {x.deadline && <span className={Date.parse(x.deadline) < Date.now() ? 'text-danger small' : 'muted small'}>{shortDate(x.deadline, lang)}</span>}
        </li>
      ))}
    </ul>
  );

  return (
    <div className="page home-focus home-anim">
      {hero}
      <PageHeader
        title={first ? t.briefTitle(todo.length) : t.briefClear}
        subtitle={first ? t.briefStart(name(first.head)) : undefined}
        actions={todo.length > 1 && <button className="btn" onClick={() => startFocus(todo.map((s) => s.head))} title={t.oneByOneHint}><Play size={15} /> {t.oneByOne}</button>} />
      <ConnectCallout me={me} />

      {first ? <NextUp s={first} /> : (
        <CaughtUp action={<Link className="btn" to="/sheet"><Table2 size={15} /> {t.openSheet}</Link>}>{t.briefClearText}</CaughtUp>
      )}

      <KrFollowups teamId={team.id} viewKey={`${me.persona.bitrixUserId}:${me.persona.viewAs?.label || ''}`} />

      {dueTasks.length > 0 && (
        <section className="home-sec" aria-labelledby="sec-tasks">
          <header className="home-sec-head"><h2 id="sec-tasks">{t.secTasksDue} <span className="count">{dueTasks.length}</span></h2></header>
          <div className="home-sec-body">{taskList(dueTasks)}</div>
        </section>
      )}
      {section('reach', t.secReach, t.secReachHint)}
      {section('fill', t.secFill, t.secFillHint)}
      {section('move', t.secMove, t.secMoveHint)}

      {others.length > 0 && (
        <section className="home-sec home-sec-quiet">
          <button type="button" className="home-sec-toggle" aria-expanded={showOther} onClick={() => setShowOther(!showOther)}>
            {showOther ? <ChevronUp size={16} /> : <ChevronDown size={16} />} <b>{t.secOther}</b> <span className="count">{others.length}</span> <span className="muted small">{t.secOtherHint}</span>
          </button>
          {showOther && <ul className="wlist">{others.map(row)}</ul>}
        </section>
      )}
      {laterTasks.length > 0 && (
        <section className="home-sec home-sec-quiet" aria-labelledby="sec-later">
          <header className="home-sec-head"><h2 id="sec-later">{t.otherTasks} <span className="count">{laterTasks.length}</span></h2></header>
          <div className="home-sec-body">{taskList(laterTasks)}</div>
        </section>
      )}
    </div>
  );
}

/** The one thing to do now: who, why they're first, and one clear button. */
function NextUp({ s }: { s: Student }) {
  const { t } = useT();
  const portal = usePortal().data;
  const open = useOpenRecord();
  const r = s.head;
  const name = r.contact?.name || r.title;
  const phase = phaseOf(r.entityTypeId);
  return (
    <section className={`nextup nextup-${s.kind}`} aria-labelledby="nextup-title">
      <div className="nextup-label">{t.nextUp}</div>
      <div className="nextup-main">
        <Avatar name={name} size={48} />
        <div className="nextup-who">
          <h2 id="nextup-title"><button type="button" className="nextup-name" onClick={() => open(r)}>{name}</button>{isNew(r) && <Badge tone="brand">{t.newTag}</Badge>}</h2>
          <div className="nextup-meta">
            {phase && <PhaseTag phase={phase} sub={r.entityTypeId !== 2 ? pipelineShort(portal, r.entityTypeId, r.categoryId) : undefined} />}
            <StageBadge info={stageInfo(portal, r.stageId)} showStep />
            {r.contact?.phone && <a className="nextup-phone" href={`tel:${r.contact.phone.replace(/\s/g, '')}`}><Phone size={13} /> {r.contact.phone}</a>}
          </div>
          <p className={`nextup-why ${s.kind === 'reach' && !isNew(r) ? 'reason-warn' : ''}`}>{reasonOf(r, t)}</p>
        </div>
        <div className="nextup-act">
          {s.kind === 'reach'
            ? <><button className="btn btn-primary" onClick={() => open(r)}><MessageCircle size={16} /> {t.contact}</button><NextAction r={r} /></>
            : <NextAction r={r} strong />}
        </div>
      </div>
      <QuickFill r={r} />
      {s.also.length > 0 && <NextUpAlso s={s} />}
    </section>
  );
}

function NextUpAlso({ s }: { s: Student }) {
  const { t } = useT();
  const [open, setOpen] = useState(false);
  return (
    <div className="nextup-also">
      <button type="button" className="wrow-more" aria-expanded={open} onClick={() => setOpen(!open)}>
        {open ? <ChevronUp size={14} /> : <ChevronDown size={14} />} {open ? t.hideSteps : t.moreSteps(s.also.length)}
      </button>
      {open && <ul className="wlist">{s.also.map((x) => <WorkRow key={x.key} r={x} showDays={isDeal} action={<NextAction r={x} />} below={<QuickFill r={x} />} />)}</ul>}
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
      g.n++; if (daysSince(r.movedTime || r.updatedTime) >= 7) g.stale++;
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
export function ManagerHome({ me, team }: { me: Me; team: Team }) {
  const { t, lang } = useT();
  const portal = usePortal().data;
  const users = useUsers().data;
  const nav = useNavigate();
  const q = useQuery({ queryKey: ['records', qs({ team: team.id })], queryFn: () => api.get<{ rows: Row[] }>(`/api/records?${qs({ team: team.id })}`), refetchInterval: 120_000 });
  const log = useQuery({ queryKey: ['log'], queryFn: () => api.get<any[]>('/api/log'), retry: false });
  const rows = q.data?.rows || [];
  const week = Date.now() - 7 * 864e5;
  const stats = useMemo(() => ({
    // Counted in students, not records: one student can have a deal and several smart-process items
    active: countStudents(rows),
    fresh: countStudents(rows.filter((r) => Date.parse(r.createdTime || '') >= week)),
    moved: countStudents(rows.filter((r) => Date.parse(r.movedTime || '') >= week)),
    // Waiting only means something in the deal phase; SPA timing follows university deadlines instead
    stale: countStudents(rows.filter((r) => isDeal(r) && daysSince(r.movedTime || r.updatedTime) >= STALE_DAYS)),
  }), [rows]); // eslint-disable-line react-hooks/exhaustive-deps
  const people = useMemo(() => {
    const m = new Map<number, { id: number; active: Set<string>; stale: Set<string>; moved: Set<string>; oldest: number }>();
    for (const r of rows) {
      const id = r.assignedById || 0;
      const p = m.get(id) || { id, active: new Set(), stale: new Set(), moved: new Set(), oldest: 0 };
      const d = isDeal(r) ? daysSince(r.movedTime || r.updatedTime) : 0;
      const k = studentKey(r);
      p.active.add(k); if (d >= STALE_DAYS) p.stale.add(k); if (Date.parse(r.movedTime || '') >= week) p.moved.add(k); p.oldest = Math.max(p.oldest, d);
      m.set(id, p);
    }
    return [...m.values()].map((p) => ({ id: p.id, active: p.active.size, stale: p.stale.size, moved: p.moved.size, oldest: p.oldest }))
      .sort((a, b) => b.stale - a.stale || b.active - a.active);
  }, [rows]); // eslint-disable-line react-hooks/exhaustive-deps
  const longest = rows.filter(isDeal).sort((a, b) => daysSince(b.movedTime) - daysSince(a.movedTime)).slice(0, 8);
  const name = (id: number) => users?.find((u) => u.id === id)?.name || (id ? `#${id}` : t.unassigned);

  return (
    <div className="page home-anim">
      <HomeHero me={me} team={team} />
      <WinsStrip me={me} team={team} />
      <PageHeader title={t.overview} subtitle={team.name[lang]} />
      <ConnectCallout me={me} />
      {q.error && <ErrorBox error={q.error} onRetry={() => q.refetch()} />}
      <div className="stats">
        <Stat label={t.active} value={q.isLoading ? '…' : stats.active} hint={t.activeHint} icon={<Users size={18} />} />
        <Stat label={t.newThisWeek} value={q.isLoading ? '…' : stats.fresh} hint={t.newHint} tone="brand" icon={<Sparkles size={18} />} />
        <Stat label={t.movedThisWeek} value={q.isLoading ? '…' : stats.moved} hint={t.movedHint} tone="success" icon={<TrendingUp size={18} />} />
        <Stat label={t.attention} value={q.isLoading ? '…' : stats.stale} hint={t.dealStaleHint} tone="warning" icon={<AlarmClock size={18} />} />
      </div>
      <KrFollowups teamId={team.id} viewKey={`m:${me.persona.viewAs?.label || ''}`} />
      <div className="split">
        <div className="stack-lg">
          <Card title={t.consultants} count={people.length} flush>
            {q.isLoading ? <Skeleton lines={4} /> : (
              <table className="table table-click">
                <thead><tr><th>{t.responsible}</th><th className="num">{t.active}</th><th className="num">{t.attention}</th><th className="num">{t.movedThisWeek}</th><th>{t.longestWait}</th></tr></thead>
                <tbody>
                  {people.map((p) => (
                    <tr key={p.id} onClick={() => nav(`/sheet?assigned=${p.id}`)}>
                      <td><span className="person"><Avatar name={name(p.id)} size={28} />{name(p.id)}</span></td>
                      <td className="num">{p.active}</td>
                      <td className="num">{p.stale ? <Badge tone="warning">{p.stale}</Badge> : <span className="muted">0</span>}</td>
                      <td className="num">{p.moved}</td>
                      <td><span className={p.oldest >= 14 ? 'text-danger' : p.oldest >= 7 ? 'text-warning' : 'muted'}>{t.days(p.oldest)}</span></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </Card>
          <Card title={t.longestDeals} flush>
            {q.isLoading ? <Skeleton lines={4} /> : <WorkList rows={longest} byStudent render={(r) => <WorkRow key={r.key} r={r} sub={null} aside={<span className="muted small">{name(r.assignedById || 0)}</span>} />} />}
          </Card>
        </div>
        <div className="rail">
          {hasJourney(team) ? <JourneyCards rows={rows} portal={portal} />
            : <StageBars rows={rows} portal={portal} title={t.stageSpread} onPick={(s) => nav(`/sheet?stage=${encodeURIComponent(s)}`)} />}
          <Card title={t.teamActivity}>
            {!log.data?.length ? <p className="muted small">{t.noActivity}</p> : (
              <ul className="activity">
                {log.data.slice(0, 10).map((l) => (
                  <li key={l.id}>
                    <Avatar name={l.actor_name} size={24} />
                    <div><b>{l.actor_name}</b> <span className="muted">{l.action === 'stage' ? t.movedStage : l.action === 'note' ? t.wroteNote : l.action}</span>
                      <div className="small muted">{l.title} · {shortDate(`${String(l.at).replace(' ', 'T')}Z`, lang)}</div></div>
                  </li>
                ))}
              </ul>
            )}
          </Card>
        </div>
      </div>
    </div>
  );
}

// =====================================================================================
// Queue teams: payments, documents, KT phones, intake. "What's waiting for me, oldest first?"
// =====================================================================================
const AMOUNT_FIELDS = ['UF_CRM_1787839771845'];
const FEE_TYPE_FIELDS = ['UF_CRM_1789377157591', 'UF_CRM_1787840057199'];
/** Хөнгөлөлт % (Урамшуулал): D2 Korea's discount, which replaced its fee-type list */
const DISCOUNT_FIELD = 'UF_CRM_1795152770637';
/** Customer Center: what the caller asked about. The type, then the matching topic list, then the note. */
const INQUIRY_TYPE = 'UF_CRM_1779951654';
const INQUIRY_TOPICS = ['UF_CRM_1779951697', 'UF_CRM_1779951728', 'UF_CRM_1779951760', 'UF_CRM_1779951784', 'UF_CRM_1779951833'];
const INTAKE_ROUTES = [
  { stage: 'C1:UC_FIUPZ1', label: 'D2' }, { stage: 'C1:UC_Z57UA5', label: 'D4' }, { stage: 'C1:UC_VYB9IX', label: 'KR' },
];

/** Checkbox fields in the card sections of a pipeline (the document checklist). */
function checklistFields(portal: Portal | undefined, et: number, categoryId: number) {
  const defs = portal?.fields[String(et)] || {};
  return (portal?.cards[`${et}:${categoryId}`] || []).flatMap((s) => s.fields).filter((c) => defs[c]?.type === 'boolean');
}

export function QueueHome({ me, team }: { me: Me; team: Team }) {
  const { t, lang } = useT();
  const portal = usePortal().data;
  const users = useUsers().data;
  const [stage, setStage] = useState<string>('');
  const [mine, setMine] = useState(false);
  const open = useOpenRecord();
  const ws = team.workspace;
  const columns = useMemo(() => {
    if (ws === 'payments') return [...AMOUNT_FIELDS, ...FEE_TYPE_FIELDS, DISCOUNT_FIELD];
    if (ws === 'documents') return [...new Set(team.scopes.flatMap((s) => checklistFields(portal, s.entityTypeId, s.categoryId)))].slice(0, 30);
    if (ws === 'intake') return [INQUIRY_TYPE, ...INQUIRY_TOPICS, 'COMMENTS'];
    return [];
  }, [ws, team, portal]);
  const query = qs({ team: team.id, columns: columns.join(','), mine });
  const q = useQuery({ queryKey: ['records', query], enabled: ws !== 'documents' || !!portal, queryFn: () => api.get<{ rows: Row[] }>(`/api/records?${query}`), refetchInterval: 60_000 });
  const rows = useMemo(() => [...(q.data?.rows || [])].sort((a, b) => daysSince(b.movedTime) - daysSince(a.movedTime)), [q.data]);

  const stages = useMemo(() => {
    const m = new Map<string, number>();
    for (const r of rows) m.set(r.stageId, (m.get(r.stageId) || 0) + 1);
    return [...m.entries()].map(([id, n]) => ({ id, n, info: stageInfo(portal, id) }))
      .sort((a, b) => (a.info.pipeline?.categoryId ?? 0) - (b.info.pipeline?.categoryId ?? 0) || (a.info.stage?.sort ?? 0) - (b.info.stage?.sort ?? 0));
  }, [rows, portal]);
  const isLong = (r: Row) => daysSince(r.movedTime) >= 3;
  const shown = stage === 'long' ? rows.filter(isLong) : stage ? rows.filter((r) => r.stageId === stage) : rows;
  const long = rows.filter(isLong).length;
  const amountOf = (r: Row) => Number(String([r.opportunity, ...AMOUNT_FIELDS.map((c) => r.values?.[c])].find((v) => v && Number(String(v).split('|')[0]) > 0) ?? '0').split('|')[0]) || 0;
  const total = ws === 'payments' ? rows.reduce((sum, r) => sum + amountOf(r), 0) : 0;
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
    documents: { title: t.documentsTitle, lead: t.documentsLead, list: t.listDocuments },
    phones: { title: t.phonesTitle, lead: t.phonesLead, list: t.listPhones },
    intake: { title: t.intakeTitle, lead: t.intakeLead, list: t.listIntake },
    consultant: { title: '', lead: '', list: '' },
  }[ws];
  const enumLabel = (r: Row, code: string) => {
    const v = r.values?.[code];
    if (v === undefined || v === null || v === '') return '';
    return fieldDef(portal, r.entityTypeId, code)?.items?.find((x) => x.id === String(v))?.value || '';
  };
  // Who a request belongs to matters only when the list mixes people
  const mixedOwners = new Set(rows.map((r) => r.assignedById)).size > 1;

  const amountOf2 = (r: Row) => [r.opportunity, ...AMOUNT_FIELDS.map((c) => r.values?.[c])].find((v) => v && Number(String(v).split('|')[0]) > 0);
  const aside = (r: Row) => {
    if (ws === 'payments') {
      const amount = amountOf2(r);
      const feeCode = FEE_TYPE_FIELDS.find((c) => r.values?.[c]);
      const discount = Number(r.values?.[DISCOUNT_FIELD]) || 0;
      const fee = feeCode ? fieldDef(portal, r.entityTypeId, feeCode)?.items?.find((x) => x.id === String(r.values?.[feeCode]))?.value : discount ? `−${discount}%` : '';
      if (!amount) return <span className="reason reason-warn">{t.noAmount}</span>;
      return <div className="aside-stack"><b className="tnum">{money(amount)}</b>{fee && <span className="muted small">{fee}</span>}</div>;
    }
    if (ws === 'documents') {
      const list = checklistFields(portal, r.entityTypeId, r.categoryId);
      if (list.length < 3) return null;
      const done = list.filter((c) => r.values?.[c] === 'Y' || r.values?.[c] === true).length;
      return <div className="aside-progress"><Progress value={done} total={list.length} tone={done === list.length ? 'success' : 'brand'} /><span className="small tnum">{done}/{list.length}</span></div>;
    }
    if (ws === 'intake' && mixedOwners) return <span className="muted small">{users?.find((u) => u.id === r.assignedById)?.name}</span>;
    return null;
  };
  const sub = (r: Row) => {
    if (ws !== 'intake') return undefined;
    const type = enumLabel(r, INQUIRY_TYPE);
    const topic = INQUIRY_TOPICS.map((c) => enumLabel(r, c)).find(Boolean);
    const note = String(r.values?.COMMENTS || '').replace(/<[^>]+>|\[[^\]]+\]/g, ' ').replace(/\s+/g, ' ').trim();
    if (!type && !topic && !note) return null;
    return <span className="inquiry">{type && <b>{type}</b>}{topic && <span>{type ? ' › ' : ''}{topic}</span>}{note && <span className="inquiry-note">{(type || topic) ? ' · ' : ''}“{note.length > 90 ? `${note.slice(0, 90)}…` : note}”</span>}</span>;
  };

  const action = (r: Row) => {
    const pipe = portal ? pipelineOf(portal, r.entityTypeId, r.categoryId) : undefined;
    if (!pipe || !r.canEdit) return undefined;
    if (ws === 'intake') {
      return (
        <div className="row-actions route-actions">
          <div className="route-group" role="group" aria-label={t.routeLabel}>
            <span className="route-label">{t.routeLabel}</span>
            {INTAKE_ROUTES.map((x) => <QuickMove key={x.stage} r={r} stageId={x.stage} label={x.label} tone="default" />)}
          </div>
          <QuickMove r={r} stageId="C1:WON" label={t.informed} tone="default" />
        </div>
      );
    }
    // Every button below gives Bitrix24 the answer its own trigger waits for (the number and fee, "Материал бүрэн",
    // the fee date), so the robots behind the stage send the right e-mails (shared/process.ts).
    if (ws === 'phones' && pipe.stages.some((s) => s.semantics === 'success') && r.stageId.endsWith(':NEW')) {
      const won = pipe.stages.find((s) => s.semantics === 'success')!;
      const lost = pipe.stages.find((s) => s.semantics === 'failure');
      return <div className="row-actions">{lost && <QuickMove r={r} stageId={lost.id} label={t.markUnpaid} tone="danger" />}<StepMove r={r} stageId={won.id} label={t.markPaid} /></div>;
    }
    const next = nextStage(pipe, r.stageId);
    if (!next) return undefined;
    if (ws === 'documents') {
      // Only where a trigger says what "done" means, and once the document checklist is complete
      if (!entryRule(portal, r.entityTypeId, next.id, r.stageId)) return undefined;
      const list = checklistFields(portal, r.entityTypeId, r.categoryId);
      if (list.length >= 3 && list.some((c) => r.values?.[c] !== 'Y' && r.values?.[c] !== true)) return undefined;
      return <StepMove r={r} stageId={next.id} tone="soft" label={<>{nice(next.name)} <ArrowRight size={14} /></>} />;
    }
    // No amount yet: confirming "paid" would be a guess, so the button opens the record to enter it
    if (ws === 'payments' && !amountOf2(r)) return <button className="btn btn-sm" onClick={() => open(r)}><PenLine size={14} /> {t.enterAmount}</button>;
    // D2 Korea's fee: the fee date goes in through the fee route, which also clears a "continue unpaid" reminder
    const submit = r.entityTypeId === 2 && r.stageId === KR.FEE
      ? (f: Record<string, unknown>) => api.post(`/api/flow/deal/${r.id}/fee-paid`, { date: Object.values(f).find((v) => typeof v === 'string' && /^\d{4}-\d{2}-\d{2}/.test(v)) })
      : undefined;
    return <StepMove r={r} stageId={next.id} submit={submit} label={ws === 'payments' ? <>{t.markPaid} <ArrowRight size={14} /></> : <>{nice(next.name)} <ArrowRight size={14} /></>} />;
  };

  const oldest = rows[0];
  const summary = [
    t.sumWaiting(rows.length),
    long ? t.sumLong(long) : '',
    ws === 'payments' ? t.sumTotal(total.toLocaleString('en-US')) : oldest ? t.sumOldest(oldest.contact?.name || oldest.title, t.days(daysSince(oldest.movedTime))) : '',
  ].filter(Boolean);
  const pipeGroups = [...new Set(stages.map((x) => pipeKey(x)))];
  const title = stage === 'long' ? t.waitingLong : stage ? stageInfo(portal, stage).name : META.list;

  return (
    <div className="page home-anim">
      <HomeHero me={me} team={team} />
      <WinsStrip me={me} team={team} />
      <PageHeader title={META.title} subtitle={META.lead} />
      <ConnectCallout me={me} />
      <Card title={title} count={q.isLoading ? undefined : shown.length} flush className={`queue-${ws}`}
        actions={ws === 'intake' && <Segmented size="sm" value={mine ? 'mine' : 'all'} onChange={(v) => setMine(v === 'mine')} options={[{ value: 'all', label: t.intakeAll }, { value: 'mine', label: t.intakeMine }]} />}>
        {!q.isLoading && rows.length > 0 && <p className="queue-summary">{summary.join(' · ')}</p>}
        {(stages.length > 1 || (long > 0 && long < rows.length)) && (
          <>
            <div className="card-chips queue-chips" role="group" aria-label={t.stagesFilter}>
              <button className={`chip ${stage === '' ? 'chip-on' : ''}`} onClick={() => setStage('')} aria-pressed={stage === ''}>{t.queueAll}<span className="chip-n">{rows.length}</span></button>
              {long > 0 && long < rows.length && <button className={`chip chip-warn ${stage === 'long' ? 'chip-on' : ''}`} onClick={() => setStage(stage === 'long' ? '' : 'long')} aria-pressed={stage === 'long'}><Clock size={13} /> {t.waitingLong}<span className="chip-n">{long}</span></button>}
              {stages.length > 1 && !manyPipes && stages.map((x) => chip(x))}
            </div>
            {stages.length > 1 && manyPipes && (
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
            <label className="queue-pick">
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
        {q.isLoading ? <Skeleton lines={6} /> : q.error ? <ErrorBox error={q.error} onRetry={() => q.refetch()} /> : (
          <WorkList rows={shown} render={(r) => <WorkRow key={r.key} r={r} showPipeline sub={sub(r)} aside={aside(r)} action={action(r)} />}
            empty={<CaughtUp>{t.allClear}</CaughtUp>} />
        )}
      </Card>
    </div>
  );
}

