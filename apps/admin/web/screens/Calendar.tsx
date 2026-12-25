// Хуваарь: every date coming up for my students (or my team's, or every team's for the director), soonest first:
// interviews, payment and document deadlines, flights, dorm move-in, first classes, expiring documents.
// Simple view: one list in plain groups (overdue, today, tomorrow, this week, later) and a row of kind buttons.
// Advanced view adds the range (up to 60 days), a team filter and who owns each student.
import { lazy, Suspense, useMemo, useState, type ReactElement, type ReactNode } from 'react';
import { Link } from 'react-router';
import { keepPreviousData, useQueries, useQuery } from '@tanstack/react-query';
import { CalendarPlus, ChevronRight } from 'lucide-react';
import type { EventInput } from '@fullcalendar/react';
import type { TeamDate } from '@eduline/api';
import { api, qs } from '../api';
import { useT } from '../i18n';
import { useCal } from '../calendarText';
import { useTrainingT } from '../trainingText';
import { usePortal, useUsers, fieldDef, stageInfo, type Me, type Row } from '../lib';
import { Callout, Card, ErrorBox, PageHeader, Segmented, Skeleton, useMode, plainStage, ListNote, type ListState } from '../components/ui';
import { useOpenRecord } from '../components/RecordView';
import { useOpenTraining } from '../components/TrainingDrawerHost';
import { levelColor } from './trainingColors';
import { fetchAllPages, trainingPerms } from './trainingHelpers';
import type { AdminTrainingSession, Page, TrainingOverview } from '../../shared/appapi';
import { BANK_STATEMENT_DAYS, DATE_KINDS, collectDates, dateColumns, dateFields, isUrgent, todayIn, type DateField, type DateItem, type DateKind } from '../../shared/dates';
import { timeZoneFor } from '../../shared/milestones';
import { nice } from '../../shared/text';
import type { Portal } from '../../shared/portal';
import { useOrgSetting } from '../rules';
import { TEAMS, type Team } from '../../shared/teams';
import { CAL_KIND, TEAM_DATE_COLOR, dateStart, dateTitle, useTeamDateList } from '../teamDates';
import { useTeamDatesText } from '../teamDatesText';
import { TeamDateDialog } from '../components/TeamDates';

// FullCalendar loads only when someone opens the grid
const CalendarGrid = lazy(() => import('./CalendarGrid'));

export type CalItem = DateItem<Row> & { team: Team };

/** The field's name as staff know it from the Bitrix24 card, without stars and colons. */
export function fieldLabel(portal: Portal | undefined, f: DateField) {
  const raw = fieldDef(portal, f.et, f.code)?.label || f.code;
  return nice(raw.replace(/[⭐❤️️️]/gu, '').replace(/\s*:\s*$/, '').trim());
}

/** The dates of these teams' students. Shared by the page, the home fold and the director's overview. */
export function useTeamDates(teams: Team[], opts: { ahead?: number; past?: number; mine?: boolean } = {}) {
  const portal = usePortal().data;
  const bankDays = useOrgSetting('times.bank_statement_days', BANK_STATEMENT_DAYS);
  const fields = useMemo(() => dateFields(portal, bankDays), [portal, bankDays]);
  const { columns, contactColumns } = dateColumns(fields);
  const queries = useQueries({
    queries: teams.map((t) => {
      const query = qs({ team: t.id, mine: opts.mine, columns: columns.join(','), contactColumns: contactColumns.join(',') });
      return { queryKey: ['records', query], enabled: !!portal, refetchInterval: 300_000, queryFn: () => api.get<{ rows: Row[] } & ListState>(`/api/records?${query}`) };
    }),
  });
  const items = useMemo(() => teams.flatMap((t, i) => {
    const rows = queries[i].data?.rows;
    if (!rows) return [];
    return collectDates(rows, fields, todayIn(timeZoneFor(t.id)), opts).map((x) => ({ ...x, key: `${t.id}:${x.key}`, team: t }));
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }), [queries.map((q) => q.dataUpdatedAt).join(','), fields, teams, opts.ahead, opts.past]);
  const sorted = useMemo(() => [...items].sort((a, b) => a.days - b.days || (a.time || '').localeCompare(b.time || '')), [items]);
  return {
    items: sorted as CalItem[],
    fields,
    loading: !portal || queries.some((q) => q.isLoading),
    loadingTeam: (id: string) => !portal || queries.some((q, i) => teams[i].id === id && q.isLoading),
    error: queries.find((q) => q.error)?.error,
    refetch: () => queries.forEach((q) => q.refetch()),
    /** Whether the lists came whole (ListNote). */
    lists: queries.map((q) => q.data),
    /** Every open record of the team, with or without a date. */
    rowsOf: (id: string) => queries[teams.findIndex((t) => t.id === id)]?.data?.rows || [],
    perTeam: (id: string) => sorted.filter((x) => x.team.id === id) as CalItem[],
  };
}

const nameOf = (r: Row) => r.contact?.name || (r.title || `#${r.id}`).split(' — ')[0];

/** "Өнөөдөр 14:00", "Маргааш", "3 хоногийн дараа", "2 хоног хэтэрсэн". */
export function useWhen() {
  const c = useCal();
  return (x: DateItem) => {
    const base = x.days < 0 ? c.lateBy(-x.days) : x.days === 0 ? c.today : x.days === 1 ? c.tomorrow : c.inDays(x.days);
    return x.time ? `${base} · ${x.time}` : base;
  };
}

/** One dated row: the day on the left, who and what, and how soon. Opens the student's card. */
export function DateRow({ x, showTeam, showOwner }: { x: CalItem; showTeam?: boolean; showOwner?: boolean }) {
  const c = useCal();
  const { lang } = useT();
  const portal = usePortal().data;
  const users = useUsers().data;
  const open = useOpenRecord();
  const when = useWhen();
  const d = new Date(`${x.date}T00:00:00`);
  const what = x.field.kind === 'expiry'
    ? `${fieldLabel(portal, x.field)} · ${x.late ? c.expired : c.expires}`
    : fieldLabel(portal, x.field);
  const extra = [
    showTeam && x.team.name[lang],
    showOwner && users?.find((u) => u.id === x.row.assignedById)?.name,
    showOwner && plainStage(stageInfo(portal, x.row.stageId).name),
  ].filter(Boolean).join(' · ');
  const urgent = isUrgent(x);
  return (
    <li>
      <button type="button" className="today-row cal-row" onClick={() => open(x.row)}>
        <span className={`cal-day ${urgent ? 'cal-day-urgent' : ''}`} aria-hidden>
          <small>{lang === 'mn' ? `${d.getMonth() + 1}-р сар` : d.toLocaleDateString(lang === 'ko' ? 'ko-KR' : 'en-GB', { month: 'short' })}</small>
          <b>{d.getDate()}</b>
        </span>
        <span className="today-who">
          <b className="today-name">{nameOf(x.row)}</b>
          <span className="today-do"><span className={`cal-kind cal-kind-${x.field.kind}`}>{c.kinds[x.field.kind]}</span> {what}{extra && <span className="muted"> · {extra}</span>}</span>
        </span>
        <span className={`today-when ${urgent ? 'today-late' : ''}`}>{when(x)}</span>
        <ChevronRight size={18} className="muted" aria-hidden />
      </button>
    </li>
  );
}

/** The dates the teams on screen share, as events for the grid, and the dialog to add or change one. */
function useSharedDates(me: Me, teamIds: string[], mineTeam?: string) {
  const w = useTeamDatesText();
  const [range, setRange] = useState<{ from: string; to: string } | null>(null);
  const [open, setOpen] = useState<TeamDate | 'new' | null>(null);
  const q = useTeamDateList(range?.from, range?.to);
  const viewer = me.actual.appRole === 'viewer';
  const list = (q.data?.items || []).filter((x) => teamIds.includes(x.team));
  const events = (kind: DateKind | '' = ''): EventInput[] => list.filter((x) => !kind || CAL_KIND[x.kind] === kind).map((x) => ({
    id: `team:${x.id}`, start: dateStart(x), allDay: x.atMin === null, color: TEAM_DATE_COLOR, title: dateTitle(x, w), editable: false, extendedProps: { teamDate: x },
  }));
  return {
    events, error: q.error, refetch: q.refetch, open: setOpen, count: (kind: DateKind) => list.filter((x) => CAL_KIND[x.kind] === kind).length, total: list.length,
    onRange: (r: { from: string; to: string }) => setRange((p) => (p && p.from === r.from && p.to === r.to ? p : r)),
    button: !viewer && !!q.data?.teams.length && <button className="btn btn-primary btn-sm" onClick={() => setOpen('new')}><CalendarPlus size={16} aria-hidden /> {w.add}</button>,
    dialog: open && <TeamDateDialog date={open === 'new' ? undefined : open} teams={q.data?.teams} team={mineTeam && q.data?.teams.includes(mineTeam) ? mineTeam : undefined} onClose={() => setOpen(null)} />,
  };
}

export function CalendarScreen({ me, team }: { me: Me; team?: Team }) {
  if (team?.id === 'surgalt') return <TrainingCalendarScreen me={me} team={team} />;
  return <CrmCalendarScreen me={me} team={team} />;
}

function addDaysYmd(ymd: string, days: number) {
  const [y, m, d] = ymd.split('-').map(Number);
  return new Date(Date.UTC(y, m - 1, d + days)).toISOString().slice(0, 10);
}

function TrainingCalendarScreen({ me, team }: { me: Me; team: Team }) {
  const c = useCal();
  const tr = useTrainingT();
  const { mode } = useMode();
  const advanced = mode === 'advanced';
  const { openClass } = useOpenTraining();
  const { canManage, canViewAll } = trainingPerms(me);

  const [view, setView] = useState<'list' | 'month' | 'week' | 'days3'>('week');
  const [showSessions, setShowSessions] = useState(true);
  const [showMeetings, setShowMeetings] = useState(true);
  const [showCrm, setShowCrm] = useState(false);
  const [mineOnly, setMineOnly] = useState(!canViewAll);
  const [courseFilter, setCourseFilter] = useState('');

  // Wait for FullCalendar's datesSet before fetching so navigation never unmounts and snaps back to today.
  const [visibleRange, setVisibleRange] = useState<{ from: string; to: string } | null>(null);

  const sessionsQ = useQuery({
    queryKey: ['training', 'sessions', 'cal', visibleRange?.from, visibleRange?.to, mineOnly, courseFilter],
    enabled: !!visibleRange,
    placeholderData: keepPreviousData,
    queryFn: () => fetchAllPages<AdminTrainingSession>(
      (cursor) => api.get<Page<AdminTrainingSession>>(`/api/app/training/sessions?${qs({
        from: visibleRange!.from,
        to: visibleRange!.to,
        ...(mineOnly ? { mine: 1 } : {}),
        ...(courseFilter ? { courseId: courseFilter } : {}),
        limit: 300,
        cursor,
      })}`),
    ),
  });
  const coursesQ = useQuery({
    queryKey: ['training', 'courses'],
    queryFn: () => api.get<TrainingOverview>('/api/app/training/courses'),
  });
  const shared = useSharedDates(me, [team.id], team.id);
  const crmDates = useTeamDates(showCrm ? [team] : [], { ahead: 60 });

  const courses = (coursesQ.data?.items || []).filter((co) => co.active);

  const extraEvents: EventInput[] = useMemo(() => {
    const nowMs = Date.now();
    const out: EventInput[] = [];
    if (showSessions) {
      for (const s of sessionsQ.data?.items || []) {
        if (s.status === 'cancelled') continue;
        const isPreStart = s.classStatus === 'open' || s.classStatus === 'full';
        const unmarkedPast = (s.classStatus === 'in_progress' || s.classStatus === 'completed')
          && s.activeStudentsCount > 0
          && Date.parse(s.endsAt) < nowMs
          && s.attendanceCount === 0;
        const color = unmarkedPast ? '#dc2626' : levelColor(s.levelCode);
        out.push({
          id: `tr-sess:${s.id}`,
          start: s.startsAt,
          end: s.endsAt,
          allDay: false,
          color,
          classNames: isPreStart ? ['tr-cal-prestart'] : [],
          title: `${s.levelCode ? `[${s.levelCode}] ` : ''}${s.className} · ${s.title}${unmarkedPast ? ' !' : ''}`,
          editable: false,
          extendedProps: { trSession: s },
        });
      }
    }
    return out;
  }, [showSessions, sessionsQ.data]);

  const err = sessionsQ.error;

  return (
    <div className="page home-focus">
      <PageHeader title={tr.ws.calTitle} subtitle={tr.ws.calSub}
        actions={<div className="cal-actions">
          {shared.button}
          <Segmented size="sm" value={view} onChange={setView} options={(['list', 'month', 'week', 'days3'] as const).map((v) => ({ value: v, label: c.views[v] }))} />
        </div>} />
      {shared.dialog}
      <div className="students-tools">
        <div className="card-chips" role="group" aria-label={tr.ws.calTitle}>
          <button type="button" className={`chip ${showSessions ? 'chip-on' : ''}`} aria-pressed={showSessions} onClick={() => setShowSessions((v) => !v)}>
            {tr.ws.calSessions}
          </button>
          <button type="button" className={`chip ${showMeetings ? 'chip-on' : ''}`} aria-pressed={showMeetings} onClick={() => setShowMeetings((v) => !v)}>
            {tr.ws.calMeetings}
          </button>
          {canViewAll && (
            <button type="button" className={`chip ${mineOnly ? 'chip-on' : ''}`} aria-pressed={mineOnly} onClick={() => setMineOnly((v) => !v)}>
              {tr.ws.calMineOnly}
            </button>
          )}
          {advanced && canManage && (
            <button type="button" className={`chip ${showCrm ? 'chip-on' : ''}`} aria-pressed={showCrm} onClick={() => setShowCrm((v) => !v)}>
              {tr.ws.calCrmDates}
            </button>
          )}
        </div>
      </div>
      {courses.length > 0 && (
        <div className="tr-chips" style={{ marginBottom: 12 }}>
          <button type="button" className={`chip ${courseFilter === '' ? 'chip-on' : ''}`} aria-pressed={courseFilter === ''} onClick={() => setCourseFilter('')}>
            {tr.allCourses}
          </button>
          {courses.map((co) => {
            const color = levelColor(co.levelCode, co.sortOrder);
            return (
              <button
                key={co.id}
                type="button"
                className={`chip tr-color-chip ${courseFilter === co.id ? 'chip-on' : ''}`}
                style={{ '--lc': color } as React.CSSProperties}
                aria-pressed={courseFilter === co.id}
                onClick={() => setCourseFilter((cur) => (cur === co.id ? '' : co.id))}>
                <span className="tr-dot" style={{ background: color }} aria-hidden />
                {co.levelCode || co.title}
              </button>
            );
          })}
        </div>
      )}
      {sessionsQ.data?.truncated && <Callout tone="warning">{tr.ws.listTruncatedNote}</Callout>}
      {err && <ErrorBox error={err} onRetry={() => { sessionsQ.refetch(); }} />}
      <Suspense fallback={<Card flush><Skeleton lines={6} height={56} /></Card>}>
        <CalendarGrid
          items={showCrm ? crmDates.items : []}
          view={view}
          timeZone={timeZoneFor(team.id)}
          readOnly={me.actual.appRole === 'viewer'}
          showMeetings={showMeetings}
          extraEvents={[...extraEvents, ...shared.events()]}
          onRangeChange={({ from, to }) => {
            shared.onRange({ from, to });
            const nextFrom = addDaysYmd(from, -7);
            const nextTo = addDaysYmd(to, 7);
            setVisibleRange((prev) => (prev && prev.from === nextFrom && prev.to === nextTo ? prev : { from: nextFrom, to: nextTo }));
          }}
          onExtraEventClick={(props) => {
            const s = props.trSession as AdminTrainingSession | undefined;
            if (s) openClass(s.classId, s.id);
            else if (props.teamDate) shared.open(props.teamDate as TeamDate);
          }}
        />
      </Suspense>
    </div>
  );
}

function CrmCalendarScreen({ me, team }: { me: Me; team?: Team }) {
  const c = useCal();
  const { lang } = useT();
  const { mode } = useMode();
  const advanced = mode === 'advanced';
  const director = me.persona.role === 'admin' && !me.persona.teams.length;
  // The director sees every consultant team; everyone else their own team
  const teams = useMemo(() => (director || !team
    ? TEAMS.filter((t) => t.workspace === 'consultant' && me.teams.some((x) => x.id === t.id))
    : [team]), [director, team, me.teams]);
  const [view, setView] = useState<'list' | 'month' | 'week' | 'days3'>('week');
  const [kind, setKind] = useState<DateKind | ''>('');
  const [teamId, setTeamId] = useState('');
  const d = useTeamDates(teams, { ahead: 60 });
  const shared = useSharedDates(me, teamId ? [teamId] : teams.map((x) => x.id), team?.id);
  const hasExpiry = d.fields.some((f) => f.kind === 'expiry');

  const shown = d.items.filter((x) => (!kind || x.field.kind === kind) && (!teamId || x.team.id === teamId));
  const counts = new Map<DateKind, number>();
  for (const x of d.items) if (!teamId || x.team.id === teamId) counts.set(x.field.kind, (counts.get(x.field.kind) || 0) + 1);
  for (const k of DATE_KINDS) if (shared.count(k)) counts.set(k, (counts.get(k) || 0) + shared.count(k));

  return (
    <div className="page home-focus">
      <PageHeader title={c.title} subtitle={c.sub} help={c.tip}
        actions={<div className="cal-actions">
          {shared.button}
          <Segmented size="sm" value={view} onChange={setView} options={(['list', 'month', 'week', 'days3'] as const).map((v) => ({ value: v, label: c.views[v] }))} />
        </div>} />
      {shared.dialog}
      {shared.error && <ErrorBox error={shared.error} onRetry={() => shared.refetch()} />}
      <div className="students-tools">
        <div className="card-chips" role="group" aria-label={c.title}>
          <button className={`chip ${kind === '' ? 'chip-on' : ''}`} aria-pressed={kind === ''} onClick={() => setKind('')}>{c.all}<span className="chip-n">{[...counts.values()].reduce((a, b) => a + b, 0)}</span></button>
          {DATE_KINDS.filter((k) => counts.get(k)).map((k) => (
            <button key={k} className={`chip ${kind === k ? 'chip-on' : ''}`} aria-pressed={kind === k} onClick={() => setKind(kind === k ? '' : k)}>
              {c.kinds[k]}<span className="chip-n">{counts.get(k)}</span>
            </button>
          ))}
        </div>
        {advanced && teams.length > 1 && (
          <label className="cal-team">
            <span>{c.team}</span>
            <select value={teamId} onChange={(e) => setTeamId(e.target.value)}>
              <option value="">{c.all}</option>
              {teams.map((t) => <option key={t.id} value={t.id}>{t.name[lang]}</option>)}
            </select>
          </label>
        )}
      </div>
      {d.error && <ErrorBox error={d.error} onRetry={d.refetch} />}
      <ListNote lists={d.lists} />
      {d.loading && !d.items.length ? <Card flush><Skeleton lines={6} height={56} /></Card> : (
        <Suspense fallback={<Card flush><Skeleton lines={6} height={56} /></Card>}>
          <CalendarGrid items={shown} view={view} timeZone={timeZoneFor(team?.id)} readOnly={me.actual.appRole === 'viewer'}
            extraEvents={shared.events(kind)} onRangeChange={shared.onRange} onExtraEventClick={(p) => p.teamDate && shared.open(p.teamDate as TeamDate)} />
        </Suspense>
      )}
      {advanced && !hasExpiry && <Callout tone="info" title={c.expirySetupTitle}>{c.expirySetup}</Callout>}
    </div>
  );
}

/** The home screen's fold: the next 7 days of my students, with a link to the whole calendar. */
export function UpcomingFold({ team, mine, Fold }: { team: Team; mine?: boolean; Fold: (p: { title: ReactNode; hint?: ReactNode; children: ReactNode }) => ReactElement }) {
  const c = useCal();
  const d = useTeamDates([team], { ahead: 7, mine });
  if (d.loading || !d.items.length) return null;
  return (
    <Fold title={c.fold(d.items.length)} hint={c.foldHint}>
      <ul className="today-list today-list-plain">{d.items.slice(0, 15).map((x) => <DateRow key={x.key} x={x} />)}</ul>
      <Link className="btn btn-ghost btn-sm cal-more" to="/calendar">{c.seeAll} <ChevronRight size={15} /></Link>
    </Fold>
  );
}
