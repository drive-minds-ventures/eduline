// The general director's page: one row per consultant team, four numbers each. Clicking a row opens that team.
import { useQueries } from '@tanstack/react-query';
import { useNavigate } from 'react-router';
import { api, qs } from '../api';
import { useT } from '../i18n';
import { useUX } from '../uxText';
import { usePortal, daysSince, money, type Me, type Row } from '../lib';
import { Card, PageHeader, Skeleton, Badge, ErrorBox } from '../components/ui';
import { countStudents } from '../components/WorkList';
import { TEAMS, type Team } from '../../shared/teams';
import { pipelineOf, type Portal } from '../../shared/portal';
import { STALE_DAYS } from '../nextStep';

const WEEK = 7 * 864e5;

/** The "contract signed" stage of each deal pipeline the team works in (the pipeline's success stage). */
function wonStages(team: Team, portal?: Portal) {
  if (!portal) return [];
  return team.scopes.filter((s) => s.entityTypeId === 2)
    .map((s) => pipelineOf(portal, 2, s.categoryId)?.stages.find((x) => x.semantics === 'success')?.id)
    .filter((x): x is string => !!x);
}

export function OverviewScreen({ me, setTeam }: { me: Me; setTeam: (id: string) => void }) {
  const { lang } = useT();
  const ux = useUX();
  const nav = useNavigate();
  const portal = usePortal().data;
  const teams = TEAMS.filter((t) => t.workspace === 'consultant' && me.teams.some((x) => x.id === t.id));
  const active = useQueries({
    queries: teams.map((t) => ({ queryKey: ['records', qs({ team: t.id })], queryFn: () => api.get<{ rows: Row[] }>(`/api/records?${qs({ team: t.id })}`) })),
  });
  const won = useQueries({
    queries: teams.flatMap((t) => wonStages(t, portal).map((stage) => ({
      queryKey: ['records', qs({ team: t.id, stage })], enabled: !!portal,
      queryFn: async () => ({ team: t.id, rows: (await api.get<{ rows: Row[] }>(`/api/records?${qs({ team: t.id, stage })}`)).rows }),
    }))),
  });
  const since = Date.now() - WEEK;
  const lines = teams.map((t, i) => {
    const rows = active[i].data?.rows || [];
    const signed = won.flatMap((q) => (q.data?.team === t.id ? q.data.rows : [])).filter((r) => Date.parse(r.movedTime || '') >= since);
    return {
      team: t,
      loading: active[i].isLoading,
      error: active[i].error,
      active: countStudents(rows),
      contracts: countStudents(signed),
      fees: signed.reduce((sum, r) => sum + (Number(r.opportunity) || 0), 0),
      late: countStudents(rows.filter((r) => r.entityTypeId === 2 && daysSince(r.movedTime || r.updatedTime) >= STALE_DAYS)),
    };
  });
  const wonLoading = won.some((q) => q.isLoading);
  const err = lines.find((l) => l.error)?.error;
  const open = (id: string) => { setTeam(id); nav('/team'); };

  return (
    <div className="page home-focus">
      <PageHeader title={ux.overviewAll} subtitle={ux.overviewSub} help={ux.tips.overview} />
      {err && <ErrorBox error={err} />}
      <Card flush>
        <table className="table table-click overview-table">
          <thead>
            <tr>
              <th>{ux.colTeam}</th>
              <th className="num">{ux.colActive}</th>
              <th className="num">{ux.colContracts}</th>
              <th className="num" title={ux.feesHint}>{ux.colFees}</th>
              <th className="num" title={ux.lateHint}>{ux.colLate}</th>
            </tr>
          </thead>
          <tbody>
            {lines.map((l) => (
              <tr key={l.team.id} onClick={() => open(l.team.id)} tabIndex={0} onKeyDown={(e) => { if (e.key === 'Enter') open(l.team.id); }}>
                <td><b>{l.team.name[lang]}</b></td>
                <td className="num">{l.loading ? '…' : l.active}</td>
                <td className="num">{wonLoading ? '…' : l.contracts}</td>
                <td className="num tnum">{wonLoading ? '…' : l.fees ? money(l.fees) : '—'}</td>
                <td className="num">{l.loading ? '…' : l.late ? <Badge tone="warning">{l.late}</Badge> : <span className="muted">0</span>}</td>
              </tr>
            ))}
          </tbody>
        </table>
        {!teams.length && <Skeleton lines={3} />}
      </Card>
      <p className="muted small">{ux.feesHint}. {ux.lateHint}.</p>
    </div>
  );
}
