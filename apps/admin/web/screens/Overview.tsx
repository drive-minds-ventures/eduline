// The general director's page: one row per consultant team, four numbers each. Clicking a row opens that team.
import { useQueries } from '@tanstack/react-query';
import { AwaySwitch } from '../components/RefundPanel';
import { WaitingRefunds } from '../components/WaitingRefunds';
import { useNavigate } from 'react-router';
import { api, qs } from '../api';
import { useT } from '../i18n';
import { useUX } from '../uxText';
import { usePortal, daysSince, moneyOf, sumByCurrency, type Me, type Row } from '../lib';
import { Card, PageHeader, Skeleton, Badge, ErrorBox, ListNote, type ListState } from '../components/ui';
import { countStudents, studentKey } from '../components/WorkList';
import { useCal } from '../calendarText';
import { useTeamDates } from './Calendar';
import { MyTasks } from './Homes';
import { STEPS, countBySteps } from '../../shared/journey';
import { TEAMS, type Team } from '../../shared/teams';
import { pipelineOf, type Portal } from '../../shared/portal';
import { isLate } from '../stageDays';
import { HomeTop } from '../components/HomeTop';
import { FeedbackFold } from '../components/Feedback';
import { Fold } from './Homes';

const DAY = 864e5;
const WEEK = 7 * DAY;

/** The "contract signed" stage of each deal pipeline the team works in (the pipeline's success stage). */
function wonStages(team: Team, portal?: Portal) {
  if (!portal) return [];
  return team.scopes.filter((s) => s.entityTypeId === 2)
    .map((s) => pipelineOf(portal, 2, s.categoryId)?.stages.find((x) => x.semantics === 'success')?.id)
    .filter((x): x is string => !!x);
}

/** The week's confirmed fees, one total per currency: won and tugrik are never added together. */
export const feeTotals = (signed: Row[]) => sumByCurrency(signed.map((r) => moneyOf(r, 'opportunity', r.opportunity))).join(' · ');

export function OverviewScreen({ me, team, setTeam }: { me: Me; team?: Team; setTeam: (id: string) => void }) {
  const { lang } = useT();
  const ux = useUX();
  const cal = useCal();
  const nav = useNavigate();
  const portal = usePortal().data;
  const teams = TEAMS.filter((t) => t.workspace === 'consultant' && me.teams.some((x) => x.id === t.id));
  const since = Date.now() - WEEK;
  // Whole days, so the query stays the same while the page is open; the rows are cut to the exact week below.
  const movedSince = new Date(Math.floor(since / DAY) * DAY).toISOString();
  const wonOf = teams.flatMap((t) => wonStages(t, portal).map((stage) => ({ team: t.id, stage })));
  const won = useQueries({
    queries: wonOf.map(({ team, stage }) => ({
      queryKey: ['records', qs({ team, stage, movedSince })], enabled: !!portal,
      queryFn: async () => ({ ...(await api.get<{ rows: Row[] } & ListState>(`/api/records?${qs({ team, stage, movedSince })}`)), team }),
    })),
  });
  // Interviews, payments and document deadlines in the next 3 days, and overdue ones. These lists hold every open
  // record of each team, so the counts come from them too.
  const soon = useTeamDates(teams, { ahead: 3 });
  const lines = teams.map((t) => {
    const rows = soon.rowsOf(t.id);
    const signed = won.flatMap((q) => (q.data?.team === t.id ? q.data.rows : [])).filter((r) => Date.parse(r.movedTime || '') >= since);
    return {
      team: t,
      // Each team's numbers show as soon as its own lists are in: one slow list doesn't hold back the others.
      wonLoading: !portal || won.some((q, n) => wonOf[n].team === t.id && q.isLoading),
      loading: soon.loadingTeam(t.id),
      active: countStudents(rows),
      contracts: countStudents(signed),
      fees: feeTotals(signed),
      late: countStudents(rows.filter((r) => r.entityTypeId === 2 && isLate(r.stageId, daysSince(r.movedTime || r.updatedTime)))),
      soon: countStudents(soon.perTeam(t.id).map((x) => x.row)),
      steps: countBySteps(rows, studentKey),
    };
  });
  const err = soon.error || won.find((q) => q.error)?.error;
  const open = (id: string) => { setTeam(id); nav('/?view=team'); };
  const openStudents = (id: string) => { setTeam(id); nav('/students'); };

  return (
    <div className="page home-focus">
      <HomeTop me={me} team={team} />
      <PageHeader title={ux.homeCompany} subtitle={ux.overviewSub} help={ux.tips.overview} />
      {err && <ErrorBox error={err} />}
      <WaitingRefunds me={me} />
      <MyTasks me={me} />
      <ListNote lists={[...soon.lists, ...won.map((q) => q.data)]} />
      <Card flush>
        <table className="table table-click overview-table">
          <thead>
            <tr>
              <th>{ux.colTeam}</th>
              <th className="num">{ux.colActive}</th>
              <th className="num">{ux.colContracts}</th>
              <th className="num" title={ux.feesHint}>{ux.colFees}</th>
              <th className="num" title={ux.lateHint}>{ux.colLate}</th>
              <th className="num" title={cal.soonHint}>{cal.colSoon}</th>
            </tr>
          </thead>
          <tbody>
            {lines.map((l) => (
              <tr key={l.team.id} onClick={() => open(l.team.id)} tabIndex={0} onKeyDown={(e) => { if (e.key === 'Enter') open(l.team.id); }}>
                <td><b>{l.team.name[lang]}</b></td>
                <td className="num">{l.loading ? '…' : l.active}</td>
                <td className="num">{l.wonLoading ? '…' : l.contracts}</td>
                <td className="num tnum">{l.wonLoading ? '…' : l.fees || '-'}</td>
                <td className="num">{l.loading ? '…' : l.late ? <Badge tone="warning">{l.late}</Badge> : <span className="muted">0</span>}</td>
                <td className="num">{l.loading ? '…' : l.soon ? <Badge tone="danger">{l.soon}</Badge> : <span className="muted">0</span>}</td>
              </tr>
            ))}
          </tbody>
        </table>
        {!teams.length && <Skeleton lines={3} />}
      </Card>
      <p className="muted small">{ux.feesHint}. {ux.lateHint}. {cal.soonHint}.</p>
      <Card title={cal.journeyTitle} flush>
        <p className="muted small journey-sub">{cal.journeySub}</p>
        <table className="table table-click journey-table">
          <thead>
            <tr>
              <th>{ux.colTeam}</th>
              {STEPS.map((s) => <th key={s} className="num" title={cal.stepHints[s]}>{cal.steps[s]}</th>)}
            </tr>
          </thead>
          <tbody>
            {lines.map((l) => (
              <tr key={l.team.id} onClick={() => openStudents(l.team.id)} tabIndex={0} onKeyDown={(e) => { if (e.key === 'Enter') openStudents(l.team.id); }}>
                <td><b>{l.team.name[lang]}</b></td>
                {STEPS.map((s) => <td key={s} className="num">{l.loading ? '…' : l.steps[s] ? l.steps[s] : <span className="journey-zero">·</span>}</td>)}
              </tr>
            ))}
          </tbody>
        </table>
      </Card>
      <div className="folds"><FeedbackFold Fold={Fold} /></div>
      <AwaySwitch />
    </div>
  );
}
