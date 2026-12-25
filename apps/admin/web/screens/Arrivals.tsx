// Who lands in Korea and wants to be picked up, grouped by landings close together, so that someone can say a car goes (and who
// drives) or doesn't. Consultants see the decision and tell their students; there is nothing in the student app yet.
import { useState } from 'react';
import { Car, PlaneLanding } from 'lucide-react';
import { api } from '../api';
import { useT } from '../i18n';
import { money, shortDate } from '../lib';
import { useArrivals, type Arrivals, type Service } from '../journey';
import { useJT } from '../journeyText';
import { AskDialog, landing, useChange } from '../components/ServiceParts';
import { SettingLinks } from '../components/SettingLinks';
import { useOpenRecord } from '../components/RecordView';
import { Badge, Card, EmptyState, ErrorBox, PageHeader, Skeleton } from '../components/ui';
import { Fold } from './Homes';

type Group = Arrivals['groups'][number];

export function ArrivalsScreen() {
  const j = useJT();
  const q = useArrivals();
  const d = q.data;
  return (
    <div className="page home-anim">
      <PageHeader title={j.arrTitle} subtitle={d && j.arrLead(d.enough, d.hours)} />
      {q.isLoading ? <Skeleton lines={5} /> : q.error ? <ErrorBox error={q.error} onRetry={() => q.refetch()} /> : d && (
        <>
          <SettingLinks label={j.settings} keys={['times.pickup_students', 'times.pickup_together']} />
          {!d.groups.length && !d.noFlight.length && <EmptyState icon={<PlaneLanding size={22} />} title={j.arrNone}>{j.arrNoneHint}</EmptyState>}
          {d.groups.map((g) => <GroupCard key={g.run?.id || g.students[0].id} g={g} d={d} />)}
          {d.noFlight.length > 0 && <div className="folds"><Fold title={j.noFlight(d.noFlight.length)}><ul className="jlist">{d.noFlight.map((s) => <Passenger key={s.id} s={s} />)}</ul></Fold></div>}
        </>
      )}
    </div>
  );
}

function Passenger({ s }: { s: Service }) {
  const j = useJT();
  const open = useOpenRecord();
  return (
    <li className="jrow">
      <span className="jtime tnum">{s.arrivesAt ? landing(s.arrivesAt).slice(11) : '—'}</span>
      <div className="jrow-main"><button type="button" className="fu-name" onClick={() => open({ entityTypeId: s.entityTypeId, id: s.itemId })}>{s.student || `#${s.itemId}`}</button>
        <span className="muted small">{[s.flightNo, s.area && j.areas[s.area], s.note].filter(Boolean).join(' · ')}</span></div>
      {s.free && <Badge tone="success">{j.free}</Badge>}
    </li>
  );
}

function GroupCard({ g, d }: { g: Group; d: Arrivals }) {
  const j = useJT();
  const { lang } = useT();
  const change = useChange(j.saved);
  const [ask, setAsk] = useState<'go' | 'no' | 'undo' | null>(null);
  const run = g.run;
  const [driver, setDriver] = useState(run?.driver || '');
  const [phone, setPhone] = useState(run?.driverPhone || '');
  const [cost, setCost] = useState(run?.cost != null ? String(run.cost) : '');
  const n = g.students.length;
  const sum = Number(cost.replace(/[\s,]/g, ''));
  const badCost = cost.trim() !== '' && (Number.isNaN(sum) || sum < 0);
  const days = [...new Set(g.students.map((s) => landing(s.arrivesAt!).slice(0, 10)))];
  const decide = (going: boolean) => change.mutate(() => api.post('/api/arrivals/runs', { id: run?.id || '', services: g.students.map((s) => s.id), going,
    ...(going ? { driver, driverPhone: phone, cost: cost.trim() ? sum : null, currency: 'KRW' } : {}) }), { onSettled: () => setAsk(null) });
  const state = run ? <Badge tone={run.going ? 'success' : 'neutral'}>{run.going ? j.decided : j.decidedNo}</Badge>
    : n >= d.enough ? <Badge tone="success">{j.enough}</Badge> : <Badge tone="warning">{j.few(d.enough - n)}</Badge>;
  return (
    <Card title={<>{days.map((x) => shortDate(x, lang)).join(' – ')} · {j.students(n)} {state}</>} flush
      actions={d.canDecide && (run ? <><button className="btn btn-sm" onClick={() => setAsk('go')}>{j.change}</button><button className="btn btn-sm btn-ghost" onClick={() => setAsk('undo')}>{j.undecide}</button></>
        : <><button className="btn btn-sm" onClick={() => setAsk('no')}>{j.noGo}</button><button className="btn btn-sm btn-primary" onClick={() => setAsk('go')}><Car size={15} /> {j.go}</button></>)}>
      {run?.going && (run.driver || run.driverPhone || run.cost != null) && <p className="queue-summary">{[run.driver && `${j.driver}: ${run.driver}`, run.driverPhone, run.cost != null && money(`${run.cost}|${run.currency}`)].filter(Boolean).join(' · ')}</p>}
      <ul className="jlist">{g.students.map((s) => <Passenger key={s.id} s={s} />)}</ul>
      {ask === 'go' && <AskDialog title={j.go} text={j.goText(n)} ok={j.go} busy={change.isPending} blocked={badCost} onClose={() => setAsk(null)} onOk={() => decide(true)}>
        <label className="form-row"><span className="form-label">{j.driver}</span><input autoFocus value={driver} maxLength={100} onChange={(e) => setDriver(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{j.driverPhone}</span><input inputMode="tel" value={phone} maxLength={40} onChange={(e) => setPhone(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{j.cost}</span><input inputMode="decimal" aria-invalid={badCost} value={cost} onChange={(e) => setCost(e.target.value)} /></label></AskDialog>}
      {ask === 'no' && <AskDialog title={j.noGo} text={j.noGoText(n)} ok={j.noGo} busy={change.isPending} onClose={() => setAsk(null)} onOk={() => decide(false)} />}
      {ask === 'undo' && <AskDialog title={j.undecide} text={j.undoText} ok={j.undecide} danger busy={change.isPending} onClose={() => setAsk(null)}
        onOk={() => change.mutate(() => api.del(`/api/arrivals/runs/${run!.id}`), { onSettled: () => setAsk(null) })} />}
    </Card>
  );
}
