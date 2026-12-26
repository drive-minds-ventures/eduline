// The documents team's home page: every student's translation in one of the five statuses the Seoul sheet's Орчуулга tab uses
// (the same values, so the two always agree), the next status one button away. Below, students gathering papers whom
// nobody handed over yet. Checking papers and applying online is the consultant's.
import { useState } from 'react';
import { Link } from 'react-router';
import { ArrowRight, Package, StickyNote, X } from 'lucide-react';
import { api } from '../api';
import { useT } from '../i18n';
import { daysSince, type Me } from '../lib';
import { TR_STATUSES, useTranslations, type Translation } from '../journey';
import { useJT } from '../journeyText';
import { AskDialog, useChange } from '../components/ServiceParts';
import { useOpenRecord } from '../components/RecordView';
import { HomeHero, WinsStrip, CaughtUp } from '../components/Cheer';
import { Avatar, Badge, Card, ErrorBox, PageHeader, Skeleton, useToast } from '../components/ui';
import { useUX } from '../uxText';
import { TEAMS, type Team } from '../../shared/teams';
import { Fold, MyTasks, RobotTodos } from './Homes';

const PIPES: Record<number, string> = { 5: 'd4mn', 7: 'd2mn', 9: 'd2kr' };

export function DocumentsHome({ me, team }: { me: Me; team: Team }) {
  const j = useJT();
  const { t, lang } = useT();
  const ux = useUX();
  const q = useTranslations();
  const rows = q.data?.rows || [];
  const count = (s: string) => rows.filter((r) => r.status === s).length;
  const [picked, setPicked] = useState<string | null>(null);
  // The first status that has someone; what was sent is done
  const at = picked ?? TR_STATUSES.find((s) => s.id !== 'sent' && count(s.id))?.id ?? 'met';
  const shown = rows.filter((r) => r.status === at);
  const notGiven = q.data?.notGiven || [];
  return (
    <div className="page home-anim">
      <HomeHero me={me} team={team} />
      <WinsStrip me={me} team={team} />
      <PageHeader title={j.trTitle} subtitle={j.trLead} help={ux.tips.documents}
        actions={count('ready') > 0 && <Link className="btn btn-primary" to="/shipping"><Package size={16} /> {j.trShip} ({count('ready')})</Link>} />
      <MyTasks me={me} />
      <RobotTodos me={me} />
      <Card flush>
        <div className="jstatus" role="tablist" aria-label={j.trTitle}>
          {TR_STATUSES.map((s) => (
            <button key={s.id} type="button" role="tab" aria-selected={at === s.id} className={at === s.id ? 'on' : ''} onClick={() => setPicked(s.id)}>
              <b className="tnum">{q.data ? count(s.id) : '…'}</b><span>{s.name[lang]}</span>
            </button>
          ))}
        </div>
        {q.isLoading ? <Skeleton lines={5} /> : q.error ? <ErrorBox error={q.error} onRetry={() => q.refetch()} />
          : shown.length ? <ul className="jlist">{shown.map((r) => <Row key={r.dealId} r={r} />)}</ul>
            : rows.length || notGiven.length ? <p className="muted jempty">{j.trEmpty}</p> : <CaughtUp>{j.trNone}</CaughtUp>}
        {at === 'sent' && shown.length > 0 && <p className="muted small jempty">{j.trSentRecent}</p>}
      </Card>
      {notGiven.length > 0 && (
        <div className="folds"><Fold title={j.trNotGiven(notGiven.length)} hint={j.trNotGivenHint}><ul className="jlist">{notGiven.map((r) => <Row key={r.dealId} r={r} fresh />)}</ul></Fold></div>
      )}
    </div>
  );
}

function Row({ r, fresh }: { r: Translation; fresh?: boolean }) {
  const j = useJT();
  const { t, lang } = useT();
  const open = useOpenRecord();
  const toast = useToast();
  const change = useChange();
  const [ask, setAsk] = useState<'note' | 'drop' | null>(null);
  const [note, setNote] = useState(r.note);
  const i = TR_STATUSES.findIndex((s) => s.id === r.status);
  const next = fresh ? TR_STATUSES[0] : TR_STATUSES[i + 1];
  const set = (body: { status?: string; note?: string }) => change.mutate(async () => {
    const out = await api.patch<{ stagesMoved: boolean }>(`/api/translations/${r.dealId}`, body);
    if (!out.stagesMoved) toast(j.trStage, 'error');
  }, { onSettled: () => setAsk(null) });
  const team = TEAMS.find((x) => x.id === PIPES[r.categoryId]);
  return (
    <li className="jrow">
      <Avatar name={r.student} size={30} />
      <div className="jrow-main">
        {r.opens ? <button type="button" className="fu-name" onClick={() => open({ entityTypeId: r.opens!.entityTypeId, id: r.opens!.id })}>{r.student}</button> : <b>{r.student}</b>}
        <span className="muted small">{[team?.name[lang], r.since && t.days(daysSince(r.since)), r.note].filter(Boolean).join(' · ')}</span>
      </div>
      {r.canEdit && (
        <div className="row-actions">
          {!fresh && <button className="icon-btn" title={j.trNote} aria-label={`${j.trNote}: ${r.student}`} onClick={() => setAsk('note')}><StickyNote size={16} /></button>}
          {!fresh && r.status !== 'sent' && <button className="icon-btn" title={j.trRemove} aria-label={`${j.trRemove}: ${r.student}`} onClick={() => setAsk('drop')}><X size={16} /></button>}
          {!fresh && <select className="jselect" aria-label={`${j.statusLabel}: ${r.student}`} value={r.status} disabled={change.isPending} onChange={(e) => set({ status: e.target.value })}>{TR_STATUSES.map((s) => <option key={s.id} value={s.id}>{s.name[lang]}</option>)}</select>}
          {/* "Sent" is recorded with the parcel, for the students whose papers go in it */}
          {next && next.id !== 'sent' && <button className="btn btn-sm" disabled={change.isPending} onClick={() => set({ status: next.id })}>{next.name[lang]} <ArrowRight size={14} /></button>}
          {next?.id === 'sent' && <Badge tone="success">{next && TR_STATUSES[i].name[lang]}</Badge>}
        </div>
      )}
      {ask === 'note' && <AskDialog title={`${r.student}: ${j.trNote}`} ok={j.save} busy={change.isPending} onClose={() => setAsk(null)} onOk={() => set({ note })}><textarea rows={3} autoFocus aria-label={j.trNote} value={note} onChange={(e) => setNote(e.target.value)} /></AskDialog>}
      {ask === 'drop' && <AskDialog title={j.trRemove} text={j.trRemoveText} ok={j.trRemove} danger busy={change.isPending} onClose={() => setAsk(null)} onOk={() => set({ status: '' })} />}
    </li>
  );
}
