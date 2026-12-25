// Papers to Korea: Ulaanbaatar picks the students whose papers are ready and records one parcel; the Seoul office marks it
// received and then, university by university, that the papers were sent on. Each side sees its own work first.
import { useState } from 'react';
import { MapPin, Package, PackageCheck, Send } from 'lucide-react';
import { api } from '../api';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import { bySchool, isoToday, parcelAt, usePapers, type PaperBatch, type PaperItem } from '../journey';
import { useJT } from '../journeyText';
import { AskDialog, useChange } from '../components/ServiceParts';
import { useOpenRecord } from '../components/RecordView';
import { Badge, Card, EmptyState, ErrorBox, PageHeader, Skeleton, useToast } from '../components/ui';
import { Fold } from './Homes';

const keyOf = (x: PaperItem) => `${x.entityTypeId}:${x.itemId}`;

export function ShippingScreen() {
  const j = useJT();
  const q = usePapers();
  const d = q.data;
  const at = (s: ReturnType<typeof parcelAt>) => (d?.batches || []).filter((b) => parcelAt(b) === s);
  const way = at('way'), seoul = at('seoul'), done = at('done');
  const incoming = d && (
    <>
      {seoul.length > 0 && <Card title={j.atSeoul} count={seoul.length}><div className="stack">{seoul.map((b) => <Parcel key={b.id} b={b} canReceive={d.canReceive} />)}</div></Card>}
      <Card title={j.way} count={way.length}>{way.length ? <div className="stack">{way.map((b) => <Parcel key={b.id} b={b} canReceive={d.canReceive} />)}</div> : <p className="muted small">{j.wayNone}</p>}</Card>
    </>
  );
  return (
    <div className="page home-anim">
      <PageHeader title={j.shipTitle} subtitle={j.shipLead} />
      {q.isLoading ? <Skeleton lines={5} /> : q.error ? <ErrorBox error={q.error} onRetry={() => q.refetch()} /> : d && (
        <>
          {d.canSend && <ReadyCard open={d.open} />}
          {incoming}
          {done.length > 0 && <div className="folds"><Fold title={`${j.finished} (${done.length})`} hint={j.trSentRecent}><div className="stack">{done.map((b) => <Parcel key={b.id} b={b} canReceive={d.canReceive} />)}</div></Fold></div>}
        </>
      )}
    </div>
  );
}

function ReadyCard({ open: list }: { open: PaperItem[] }) {
  const j = useJT();
  const toast = useToast();
  const change = useChange();
  const ready = list.filter((x) => x.ready), rest = list.filter((x) => !x.ready);
  const [off, setOff] = useState<Set<string>>(new Set()); // everyone ready goes, unless unticked
  const [extra, setExtra] = useState<Set<string>>(new Set()); // and who isn't marked ready but goes along
  const [form, setForm] = useState(false);
  const [carrier, setCarrier] = useState('EMS');
  const [tracking, setTracking] = useState('');
  const [sentOn, setSentOn] = useState(isoToday());
  const picked = [...ready.filter((x) => !off.has(keyOf(x))), ...rest.filter((x) => extra.has(keyOf(x)))];
  const flip = (set: Set<string>, put: (s: Set<string>) => void, k: string) => { const n = new Set(set); if (!n.delete(k)) n.add(k); put(n); };
  const people = new Set(picked.map((x) => x.contactId ?? keyOf(x))).size;
  const send = () => change.mutate(async () => {
    const out = await api.post<{ notMoved: string[] }>('/api/paper-batches', { items: picked.map((x) => ({ entityTypeId: x.entityTypeId, itemId: x.itemId })), carrier, tracking, sentOn });
    toast(j.shipSent);
    if (out.notMoved.length) toast(j.shipNotMoved(out.notMoved.join(', ')), 'error');
  }, { onSuccess: () => { setForm(false); setTracking(''); setOff(new Set()); setExtra(new Set()); } });
  const row = (x: PaperItem, on: boolean, onFlip: () => void) => (
    <li key={keyOf(x)}><label className="jrow jrow-pick"><input type="checkbox" checked={on} onChange={onFlip} /><span className="jrow-main"><b>{x.student}</b><span className="muted small">{x.school}</span></span></label></li>
  );
  return (
    <Card title={j.shipOpen} count={ready.length} flush actions={list.length > 0 && <button className="btn btn-primary" disabled={!picked.length} onClick={() => setForm(true)}><Send size={15} /> {j.shipPick(picked.length, people)}</button>}>
      {!list.length ? <EmptyState icon={<Package size={22} />} title={j.shipNone} /> : (
        <>
          {ready.length ? <ul className="jlist">{ready.map((x) => row(x, !off.has(keyOf(x)), () => flip(off, setOff, keyOf(x))))}</ul> : <p className="muted jempty">{j.shipNone}</p>}
          {rest.length > 0 && <div className="jfold"><Fold title={j.shipNotReady(rest.length)}><ul className="jlist">{rest.map((x) => row(x, extra.has(keyOf(x)), () => flip(extra, setExtra, keyOf(x))))}</ul></Fold></div>}
        </>
      )}
      {form && (
        <AskDialog title={j.shipSend} text={j.shipSendText(people)} ok={j.shipSend} busy={change.isPending} blocked={!sentOn} onClose={() => setForm(false)} onOk={send}>
          <label className="form-row"><span className="form-label">{j.carrier}</span><input value={carrier} maxLength={60} onChange={(e) => setCarrier(e.target.value)} /></label>
          <label className="form-row"><span className="form-label">{j.tracking}</span><input autoFocus value={tracking} maxLength={80} onChange={(e) => setTracking(e.target.value)} /></label>
          <label className="form-row"><span className="form-label">{j.sentOn}</span><input type="date" value={sentOn} onChange={(e) => setSentOn(e.target.value)} /></label>
        </AskDialog>
      )}
    </Card>
  );
}

function Parcel({ b, canReceive }: { b: PaperBatch; canReceive: boolean }) {
  const j = useJT();
  const { lang } = useT();
  const open = useOpenRecord();
  const change = useChange(j.saved);
  const [ask, setAsk] = useState<{ what: 'received' | 'undo' } | { what: 'forward' | 'back'; school: string } | null>(null);
  const [on, setOn] = useState(isoToday('Asia/Seoul'));
  const [note, setNote] = useState('');
  const people = new Set(b.items.map((x) => x.contactId ?? keyOf(x))).size;
  const post = (path: string, body: unknown) => change.mutate(() => api.post(`/api/paper-batches/${b.id}/${path}`, body), { onSettled: () => { setAsk(null); setNote(''); } });
  const sentAny = b.items.some((x) => x.forwardedOn);
  return (
    <article className="jparcel">
      <header>
        <div><b>{shortDate(b.sentOn, lang)}</b> <span className="muted">{b.carrier} {b.tracking}</span>
          <div className="muted small">{[j.students(people), b.sentBy && `${j.sentBy}: ${b.sentBy}`, b.receivedOn && j.parcelSeoul(shortDate(b.receivedOn, lang))].filter(Boolean).join(' · ')}</div></div>
        {canReceive && (!b.receivedOn ? <button className="btn btn-primary" onClick={() => setAsk({ what: 'received' })}><PackageCheck size={16} /> {j.received}</button>
          : !sentAny && <button className="btn btn-ghost btn-sm" onClick={() => setAsk({ what: 'undo' })}>{j.undo}</button>)}
      </header>
      <ul className="jschools">
        {bySchool(b.items).map(({ school, items }) => {
          const x = items[0];
          const sent = items.every((i) => i.forwardedOn);
          const address = [x.schoolKorean, x.address, x.phone].filter(Boolean).join(' · ');
          return (
            <li key={school}>
              <div className="jrow-main"><b>{school}</b>
                <span className="small">{items.map((i, n) => <span key={keyOf(i)}>{n > 0 && ', '}<button type="button" className="link-btn" onClick={() => open({ entityTypeId: i.entityTypeId, id: i.itemId })}>{i.student}</button></span>)}</span>
                {b.receivedOn && !sent && <span className="muted small"><MapPin size={12} aria-hidden /> {address || j.noAddress}</span>}
                {sent && x.forwardNote && <span className="muted small">{x.forwardNote}</span>}
              </div>
              {sent ? <span className="row-actions"><Badge tone="success">{j.forwardedOn(shortDate(x.forwardedOn!, lang))}</Badge>{canReceive && <button className="link-btn small" onClick={() => setAsk({ what: 'back', school })}>{j.undo}</button>}</span>
                : b.receivedOn && canReceive && <button className="btn btn-sm" onClick={() => setAsk({ what: 'forward', school })}><Send size={14} /> {j.forward}</button>}
            </li>
          );
        })}
      </ul>
      {ask?.what === 'received' && <AskDialog title={j.receivedTitle} text={j.receivedText(people)} ok={j.received} busy={change.isPending} blocked={!on} onClose={() => setAsk(null)} onOk={() => post('received', { date: on })}>
        <label className="form-row"><span className="form-label">{j.receivedOn}</span><input type="date" value={on} onChange={(e) => setOn(e.target.value)} /></label></AskDialog>}
      {ask?.what === 'forward' && <AskDialog title={j.forwardTitle(ask.school)} ok={j.forward} busy={change.isPending} blocked={!on} onClose={() => setAsk(null)} onOk={() => post('forward', { school: ask.school, date: on, note })}>
        <label className="form-row"><span className="form-label">{j.forwardOn}</span><input type="date" value={on} onChange={(e) => setOn(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{j.forwardNote}</span><input value={note} maxLength={200} onChange={(e) => setNote(e.target.value)} /></label></AskDialog>}
      {ask?.what === 'undo' && <AskDialog title={j.undo} text={j.undoText} ok={j.undo} danger busy={change.isPending} onClose={() => setAsk(null)} onOk={() => post('received', { date: '' })} />}
      {ask?.what === 'back' && <AskDialog title={`${ask.school}: ${j.undo}`} text={j.undoText} ok={j.undo} danger busy={change.isPending} onClose={() => setAsk(null)} onOk={() => post('forward', { school: ask.school, date: '' })} />}
    </article>
  );
}
