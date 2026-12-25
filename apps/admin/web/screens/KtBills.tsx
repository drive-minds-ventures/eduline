// KT → Monthly bills: KT's sheet for a month (upload, review, publish, withdraw) and the bills it made, with paid
// marks, receipts (admins and the KT agent only), hand-made bills and fixes. Nothing reaches students until Publish.
import { useExport } from '../exports';
import { useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Bell, ChevronLeft, ChevronRight, Download, FileSpreadsheet, Link2, MessageCircle, Plus, Search, Upload } from 'lucide-react';
import { api, ApiError } from '../api';
import { Badge, Callout, Card, EmptyState, Modal, Skeleton, Stat, useToast } from '../components/ui';
import { useT } from '../i18n';
import { useKtT } from '../ktText';
import {
  K, dayInWords, isMonth, localNumber, seoulMonth, shiftMonth, whenText, won, useKtBills, useKtDeals, useKtImports,
  type KtBill, type KtColumnMap, type KtImport, type KtMe, type KtReview, type KtRow,
} from '../kt';
import { Field, KtError, OneStudent, StatusBadge } from './Kt';
import { openKtChat } from './KtChat';

const MAX_FILE = 20 * 1024 * 1024;

export function BillsTab({ me }: { me: KtMe }) {
  const k = useKtT();
  const [month, setMonth] = useState(seoulMonth());
  const [reviewing, setReviewing] = useState<string | null>(null);
  return (
    <div className="stack">
      <div className="row-actions">
        <button className="icon-btn" aria-label={k.prevMonth} title={k.prevMonth} onClick={() => setMonth(shiftMonth(month, -1))}><ChevronLeft size={18} /></button>
        <input type="month" style={{ width: 'auto' }} aria-label={k.month} value={month} onChange={(e) => isMonth(e.target.value) && setMonth(e.target.value)} />
        <button className="icon-btn" aria-label={k.nextMonth} title={k.nextMonth} onClick={() => setMonth(shiftMonth(month, 1))}><ChevronRight size={18} /></button>
      </div>
      {me.can.deals && <SheetCard me={me} month={month} onReview={setReviewing} />}
      <BillsCard me={me} month={month} />
      {reviewing && <Review me={me} id={reviewing} onClose={() => setReviewing(null)} />}
    </div>
  );
}

/* ───────────── KT's sheet for the month ───────────── */

function SheetCard({ me, month, onReview }: { me: KtMe; month: string; onReview: (id: string) => void }) {
  const k = useKtT();
  const { lang } = useT();
  const qc = useQueryClient();
  const imports = useKtImports(month);
  const file = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const list = imports.data || [];
  const live = list.find((x) => x.status === 'published');
  const work = me.can.work;
  const upload = async (f: File | undefined) => {
    if (!f) return;
    setErr(null);
    if (f.size > MAX_FILE) { setErr(new ApiError(413, 'file_too_large', '')); return; }
    setBusy(true);
    try {
      const body = new FormData();
      body.append('file', f);
      body.append('month', month);
      const review = await api.post<KtReview>(`${K}/imports`, body);
      qc.setQueryData(['kt', 'import', review.import.id], review);
      qc.invalidateQueries({ queryKey: ['kt', 'imports'] });
      onReview(review.import.id);
    } catch (e) { setErr(e); } finally {
      setBusy(false);
      if (file.current) file.current.value = '';
    }
  };
  const getFile = async (x: KtImport) => {
    try {
      const r = await api.get<{ url: string; fileName: string }>(`${K}/imports/${x.id}/file`);
      window.open(r.url, '_blank', 'noopener');
    } catch (e) { setErr(e); }
  };
  return (
    <Card title={k.sheetTitle} actions={work ? (
      <>
        <input ref={file} type="file" hidden accept=".xlsx,.csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet,text/csv" onChange={(e) => upload(e.target.files?.[0])} />
        <button className={`btn ${live ? '' : 'btn-primary'}`} disabled={busy} onClick={() => file.current?.click()}>
          <Upload size={16} />{busy ? k.uploading : live ? k.uploadAgain : k.upload}
        </button>
      </>
    ) : undefined}>
      <div className="stack-sm card-note">
        {work && <p className="muted small">{k.uploadHint}</p>}
        {imports.isLoading ? <Skeleton lines={1} /> : imports.error ? <KtError error={imports.error} /> : list.length === 0 ? <p className="muted">{k.sheetNone}</p> : (
          <ul className="kt-imports">
            {list.map((x) => (
              <li key={x.id}>
                <FileSpreadsheet size={18} aria-hidden className="muted" />
                <span className="kt-import-text">
                  <b>{x.fileName}</b> <Badge tone={x.status === 'published' ? 'success' : x.status === 'draft' ? 'warning' : 'neutral'}>{k.importStatus[x.status]}</Badge>
                  <span className="muted small">{k.rowsOf(x.rowsMatched, x.rowsTotal)} · {x.uploadedBy || '-'} · {whenText(x.uploadedAt, lang)}</span>
                  {x.withdrawReason && <span className="muted small">{x.withdrawReason}</span>}
                </span>
                <span className="row-actions">
                  <button className="btn btn-sm" onClick={() => onReview(x.id)}>{k.review}</button>
                  {x.fileDeleted ? <span className="muted small">{k.fileDeleted}</span>
                    : <button className="icon-btn" aria-label={k.download} title={k.download} onClick={() => getFile(x)}><Download size={16} /></button>}
                </span>
              </li>
            ))}
          </ul>
        )}
        {!!err && <KtError error={err} />}
      </div>
    </Card>
  );
}

/* ───────────── The month's bills ───────────── */

type StateFilter = '' | 'due' | 'overdue' | 'marked_paid' | 'withdrawn';

function BillsCard({ me, month }: { me: KtMe; month: string }) {
  const { lang } = useT();
  const k = useKtT();
  const [state, setState] = useState<StateFilter>('');
  const [text, setText] = useState('');
  const [q, setQ] = useState('');
  useEffect(() => { const h = setTimeout(() => setQ(text.trim()), 300); return () => clearTimeout(h); }, [text]);
  const bills = useKtBills(month, state, q);
  const [editing, setEditing] = useState<KtBill | null>(null);
  const [adding, setAdding] = useState(false);
  const [reminding, setReminding] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const items = bills.data?.items || [];
  const t = bills.data?.totals || {};
  const work = me.can.work;
  const file = useExport(true);
  const openReceipt = async (b: KtBill) => {
    setErr(null);
    try {
      const r = await api.get<{ url: string }>(`${K}/bills/${b.id}/receipt`);
      window.open(r.url, '_blank', 'noopener');
    } catch (e) { setErr(e); }
  };
  const stateOf = (b: KtBill) => (b.overdue ? 'overdue' : b.state);
  const exportXlsx = () => {
    const rows: (string | number)[][] = [[k.colStudent, k.colPhone, k.colAmount, k.colRest, k.colDue, k.colStatus, k.colPaid]];
    for (const b of items) {
      rows.push([b.studentName, localNumber(b.phone), b.nothingToPay ? 0 : b.amountKrw, b.state === 'due' ? Math.max(0, b.amountKrw - (b.paidBeforeKrw ?? 0)) : 0, b.dueOn || '', k.billState[stateOf(b)] || b.state, b.markedPaidAt ? b.markedPaidAt.slice(0, 10) : '']);
    }
    file.save(`kt-bills-${month}`, `${k.title} · ${month}`, '', rows);
  };
  return (
    <Card title={k.billsTitle} count={bills.data ? items.length : undefined} actions={
      <>
        {file.allowed && items.length > 0 && <button className="btn btn-sm" onClick={exportXlsx}><Download size={14} />{k.export}</button>}
        {work && (t.due ?? 0) > 0 && <button className="btn btn-sm" onClick={() => setReminding(true)}><Bell size={14} />{k.remindAll}</button>}
        {work && <button className="btn btn-sm" onClick={() => setAdding(true)}><Plus size={14} />{k.addBill}</button>}
      </>
    }>
      <div className="stack card-note">
        <div className="kt-stats">
          <Stat label={k.totalsDue} value={won(t.due ?? 0)} active={state === 'due'} onClick={() => setState(state === 'due' ? '' : 'due')} />
          <Stat label={k.totalsOverdue} value={won(t.overdue ?? 0)} tone={(t.overdue ?? 0) > 0 ? 'danger' : 'neutral'} active={state === 'overdue'} onClick={() => setState(state === 'overdue' ? '' : 'overdue')} />
          <Stat label={k.totalsPaid} value={won(t.marked_paid ?? 0)} tone="success" active={state === 'marked_paid'} onClick={() => setState(state === 'marked_paid' ? '' : 'marked_paid')} />
          <Stat label={k.totalsCount} value={String(t.count ?? 0)} />
        </div>
        <div className="row-actions">
          <div className="xchips" role="tablist" aria-label={k.colStatus}>
            {(['', 'due', 'overdue', 'marked_paid', 'withdrawn'] as StateFilter[]).map((s) => (
              <button key={s || 'all'} type="button" role="tab" aria-selected={state === s} className={`chip ${state === s ? 'chip-on' : ''}`} onClick={() => setState(s)}>
                {s ? k.billState[s] : k.allStates}
              </button>
            ))}
          </div>
          <span className="grow" />
          <label className="xsearch kt-search"><Search size={15} aria-hidden /><input value={text} onChange={(e) => setText(e.target.value)} placeholder={k.search} aria-label={k.search} /></label>
        </div>
      </div>
      {bills.isLoading ? <div className="card-note"><Skeleton lines={4} /></div> : bills.error ? <KtError error={bills.error} onRetry={() => bills.refetch()} />
        : items.length === 0 ? <EmptyState title={k.noBills}>{k.noBillsHint}</EmptyState> : (
          <table className={`table ${work ? 'table-click' : ''}`}>
            <thead><tr>
              <th>{k.colStudent}</th><th>{k.colPhone}</th><th className="num">{k.colAmount}</th><th>{k.colDue}</th><th>{k.colStatus}</th>
              {me.can.deals && <th>{k.colReceipt}</th>}
            </tr></thead>
            <tbody>
              {items.map((b) => (
                <tr key={b.id} onClick={work ? () => setEditing(b) : undefined}>
                  <td>
                    {work ? <button type="button" className="link-btn" onClick={(e) => { e.stopPropagation(); setEditing(b); }}><b>{b.studentName}</b></button> : <b>{b.studentName}</b>}
                    {b.manual && <span className="muted small"> · {k.manual}</span>}
                    {b.editReason && <div className="muted small">{k.editedBecause(b.editReason)}</div>}
                  </td>
                  <td className="tnum kt-nowrap">{localNumber(b.phone) || '-'}</td>
                  <td className="num">{b.nothingToPay ? <span className="muted">{k.nothingToPay}</span> : won(b.amountKrw)}
                    {b.paidBeforeKrw != null && b.state === 'due' && <div className="muted small">{k.owesRest(won(b.amountKrw - b.paidBeforeKrw))}</div>}
                    {b.paidBeforeKrw != null && b.state === 'marked_paid' && b.paidBeforeKrw > b.amountKrw && <div className="small kt-urgent">{k.paidMore(won(b.paidBeforeKrw - b.amountKrw))}</div>}</td>
                  <td className="kt-nowrap">{b.dueOn || '-'}</td>
                  <td><BillBadge b={b} />{b.markedPaidAt && <div className="muted small">{dayInWords(b.markedPaidAt, lang)}</div>}
                    {b.notReceived && b.state !== 'withdrawn' && <div className="small kt-urgent">{k.notReceivedTag}</div>}
                    {b.state === 'due' && b.remindedAt && <div className="muted small">{k.remindedOn(dayInWords(b.remindedAt, lang))}</div>}</td>
                  {me.can.deals && <td>{b.hasReceipt && <button type="button" className="link-btn" onClick={(e) => { e.stopPropagation(); openReceipt(b); }}>{k.receipt}</button>}</td>}
                </tr>
              ))}
            </tbody>
          </table>
        )}
      {!!err && <div className="card-note"><KtError error={err} /></div>}
      {editing && <EditBill bill={editing} onClose={() => setEditing(null)} />}
      {reminding && <RemindAll month={month} onClose={() => setReminding(false)} />}
      {adding && <AddBill month={month} onClose={() => setAdding(false)} />}
    </Card>
  );
}

function BillBadge({ b }: { b: KtBill }) {
  const k = useKtT();
  if (b.state === 'withdrawn') return <Badge>{k.billState.withdrawn}</Badge>;
  if (b.state === 'marked_paid') return <Badge tone="success">{k.billState.marked_paid}</Badge>;
  if (b.nothingToPay) return <Badge>{k.nothingToPay}</Badge>;
  if (b.overdue) return <Badge tone="danger">{k.billState.overdue}</Badge>;
  return <Badge tone="warning">{k.billState.due}</Badge>;
}

/** Reminds every student with an unpaid bill this month, after saying what will happen: a push can't be taken back. */
function RemindAll({ month, onClose }: { month: string; onClose: () => void }) {
  const k = useKtT();
  const { busy, err, remind } = useRemind(month, onClose);
  return (
    <Modal title={k.remindAll} onClose={onClose} footer={
      <><span className="grow" /><button className="btn" onClick={onClose}>{k.cancel}</button><button className="btn btn-primary" disabled={busy} onClick={() => { void remind(); }}><Bell size={16} />{k.remindSend}</button></>
    }>
      <div className="stack">
        <p>{k.remindAllConfirm(month)}</p>
        <p className="muted small">{k.remindHint}</p>
        {!!err && <KtError error={err} />}
      </div>
    </Modal>
  );
}

/** Sends reminders now: one bill's, or without a bill every unpaid one of the month. */
function useRemind(month: string, onDone: () => void) {
  const k = useKtT();
  const qc = useQueryClient();
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const remind = async (billId?: string) => {
    setBusy(true); setErr(null);
    try {
      const r = await api.post<{ sent: number; skipped: number; notDue: number }>(`${K}/bills/remind`, billId ? { month, billIds: [billId] } : { month });
      if (r.sent === 0) toast(r.skipped ? (billId ? k.remindNone : k.remindNoneAll) : k.remindNotDue, 'error');
      else toast(k.remindDone(r.sent, r.skipped));
      qc.invalidateQueries({ queryKey: ['kt', 'bills'] });
      onDone();
    } catch (e) { setErr(e); } finally { setBusy(false); }
  };
  return { busy, err, remind };
}

function EditBill({ bill, onClose }: { bill: KtBill; onClose: () => void }) {
  const k = useKtT();
  const qc = useQueryClient();
  const toast = useToast();
  const [x, setX] = useState({ amount: String(bill.amountKrw), dueOn: bill.dueOn || '', state: bill.state, reason: '' });
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const reminder = useRemind(bill.billMonth, onClose);
  const nav = useNavigate();
  const writeTo = async () => {
    try { nav(`/kt/chat?c=${(await openKtChat(bill.studentId)).id}`); } catch (e) { setErr(e); }
  };
  const body: Record<string, unknown> = {};
  if (x.amount.trim() !== '' && Number(x.amount) !== bill.amountKrw) body.amountKrw = Math.round(Number(x.amount));
  if (x.dueOn && x.dueOn !== bill.dueOn) body.dueOn = x.dueOn;
  if (x.state !== bill.state) body.state = x.state;
  const changed = Object.keys(body).length > 0;
  const save = async () => {
    setBusy(true); setErr(null);
    try {
      await api.patch(`${K}/bills/${bill.id}`, { ...body, reason: x.reason.trim() });
      toast(k.saved);
      qc.invalidateQueries({ queryKey: ['kt', 'bills'] });
      onClose();
    } catch (e) { setErr(e); } finally { setBusy(false); }
  };
  return (
    <Modal title={`${k.editBill} · ${bill.studentName}`} onClose={onClose} footer={
      <><span className="grow" /><button className="btn" onClick={onClose}>{k.cancel}</button>
        <button className="btn btn-primary" disabled={busy || !changed || !x.reason.trim() || !Number.isFinite(Number(x.amount))} onClick={save}>{k.save}</button></>
    }>
      <div className="stack">
        <div className="row-actions">
          {bill.state === 'due' && !bill.nothingToPay && <button className="btn btn-sm" disabled={reminder.busy} onClick={() => { void reminder.remind(bill.id); }}><Bell size={14} />{k.remindOne}</button>}
          <button className="btn btn-sm" onClick={() => { void writeTo(); }}><MessageCircle size={14} />{k.chatWrite}</button>
        </div>
        {!!reminder.err && <KtError error={reminder.err} />}
        <div className="form-grid">
          <Field label={k.billAmount}><input type="number" step={1} value={x.amount} onChange={(e) => setX({ ...x, amount: e.target.value })} /></Field>
          <Field label={k.billDue}><input type="date" value={x.dueOn} onChange={(e) => setX({ ...x, dueOn: e.target.value })} /></Field>
          <Field label={k.billStateLabel}>
            <select value={x.state} onChange={(e) => setX({ ...x, state: e.target.value as KtBill['state'] })}>
              {(['due', 'marked_paid', 'withdrawn'] as const).map((s) => <option key={s} value={s}>{k.billState[s]}</option>)}
            </select>
          </Field>
        </div>
        {changed && <p className="muted small">{
          x.state === 'withdrawn' && bill.state !== 'withdrawn' ? k.tellWithdrawn
            : x.state === 'due' && bill.state === 'marked_paid' ? k.tellNotReceived
              : x.state === 'withdrawn' ? k.tellNobody
              : 'amountKrw' in body ? k.billAmountChange
                : x.state === 'marked_paid' && bill.state !== 'marked_paid' ? k.tellPaid : k.tellChanged
        }</p>}
        <Field label={k.billReason}><textarea rows={2} placeholder={k.billReasonHint} value={x.reason} onChange={(e) => setX({ ...x, reason: e.target.value })} /></Field>
        {!!err && <KtError error={err} />}
      </div>
    </Modal>
  );
}

function AddBill({ month, onClose }: { month: string; onClose: () => void }) {
  const k = useKtT();
  const qc = useQueryClient();
  const toast = useToast();
  const [student, setStudent] = useState<{ id: string; name: string } | null>(null);
  const [x, setX] = useState({ month, amount: '', dueOn: '', reason: '' });
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const ok = !!student && isMonth(x.month) && x.amount.trim() !== '' && Number.isFinite(Number(x.amount)) && !!x.dueOn && !!x.reason.trim();
  const save = async () => {
    if (!student) return;
    setBusy(true); setErr(null);
    try {
      await api.post(`${K}/bills`, { studentId: student.id, month: x.month, amountKrw: Math.round(Number(x.amount)), dueOn: x.dueOn, reason: x.reason.trim() });
      toast(k.added);
      qc.invalidateQueries({ queryKey: ['kt', 'bills'] });
      onClose();
    } catch (e) { setErr(e); } finally { setBusy(false); }
  };
  return (
    <Modal title={k.addBill} onClose={onClose} footer={
      <><span className="grow" /><button className="btn" onClick={onClose}>{k.cancel}</button><button className="btn btn-primary" disabled={busy || !ok} onClick={save}>{k.save}</button></>
    }>
      <div className="stack">
        <OneStudent value={student} onChange={setStudent} />
        <div className="form-grid">
          <Field label={k.month}><input type="month" value={x.month} onChange={(e) => setX({ ...x, month: e.target.value })} /></Field>
          <Field label={k.billAmount}><input type="number" step={1} value={x.amount} onChange={(e) => setX({ ...x, amount: e.target.value })} /></Field>
          <Field label={k.billDue}><input type="date" value={x.dueOn} onChange={(e) => setX({ ...x, dueOn: e.target.value })} /></Field>
        </div>
        <Field label={k.billReason}><textarea rows={2} placeholder={k.billReasonHint} value={x.reason} onChange={(e) => setX({ ...x, reason: e.target.value })} /></Field>
        <p className="muted small">{k.billTold}</p>
        {!!err && <KtError error={err} />}
      </div>
    </Modal>
  );
}

/* ───────────── Reviewing a sheet ───────────── */

function Review({ me, id, onClose }: { me: KtMe; id: string; onClose: () => void }) {
  const k = useKtT();
  const qc = useQueryClient();
  const toast = useToast();
  const review = useQuery({ queryKey: ['kt', 'import', id], queryFn: () => api.get<KtReview>(`${K}/imports/${id}`) });
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const [linking, setLinking] = useState<KtRow | null>(null);
  const [ignoring, setIgnoring] = useState<KtRow | null>(null);
  const [sameOk, setSameOk] = useState(false);
  const [withdrawing, setWithdrawing] = useState(false);
  const [withdrawWhy, setWithdrawWhy] = useState('');
  const r = review.data;
  const draft = r?.import.status === 'draft';
  const work = me.can.work;
  const call = async (path: string, body: unknown, method: 'post' | 'put' = 'post', done?: string) => {
    setBusy(true); setErr(null);
    try {
      const next = method === 'put' ? await api.put<KtReview>(`${K}/imports/${id}/${path}`, body) : await api.post<KtReview>(`${K}/imports/${id}/${path}`, body);
      qc.setQueryData(['kt', 'import', id], next);
      qc.invalidateQueries({ queryKey: ['kt', 'imports'] });
      qc.invalidateQueries({ queryKey: ['kt', 'bills'] });
      if (done) toast(done);
      return true;
    } catch (e) { setErr(e); return false; } finally { setBusy(false); }
  };
  const groups = useMemo(() => {
    const need = new Set(r?.needsDecision || []);
    const g = { need: [] as KtRow[], warned: [] as KtRow[], matched: [] as KtRow[], ignored: [] as KtRow[], skipped: 0 };
    for (const row of r?.rows || []) {
      if (row.match === 'header' || row.match === 'skipped') { g.skipped += row.match === 'skipped' ? 1 : 0; continue; }
      if (need.has(row.rowNo)) g.need.push(row);
      else if (row.ignored || row.match === 'ignored') g.ignored.push(row);
      else if (row.warnings.length) g.warned.push(row);
      else g.matched.push(row);
    }
    return g;
  }, [r]);
  const billsMade = groups.matched.length + groups.warned.length;
  const month = r?.import.billMonth || '';
  return (
    <Modal size="xl" title={r ? k.reviewTitle(month) : '…'} onClose={onClose} footer={r && work && (draft || r.import.status === 'published') ? (
      <>
        {!withdrawing && <button className="btn btn-ghost" disabled={busy} onClick={() => setWithdrawing(true)}>{k.withdraw}</button>}
        <span className="grow" />
        <button className="btn" onClick={onClose}>{k.close}</button>
        {draft && (
          <button className="btn btn-primary btn-lg" disabled={busy || groups.need.length > 0 || (!!r.sameFileAs && !sameOk)}
            onClick={async () => { if (await call('publish', r.sameFileAs ? { confirmSameFile: true } : {}, 'post', k.published)) onClose(); }}>
            {k.publish}
          </button>
        )}
      </>
    ) : undefined}>
      {review.isLoading ? <Skeleton lines={6} /> : review.error || !r ? <KtError error={review.error} onRetry={() => review.refetch()} /> : (
        <div className="stack kt-review">
          <div className="row-actions">
            <b>{r.import.fileName}</b>
            <Badge tone={r.import.status === 'published' ? 'success' : draft ? 'warning' : 'neutral'}>{k.importStatus[r.import.status]}</Badge>
            <span className="muted small">{k.rowsOf(r.import.rowsMatched, r.import.rowsTotal)}</span>
          </div>
          {withdrawing && (
            <div className="fin-act stack-sm">
              <Field label={k.withdrawReason}><input value={withdrawWhy} onChange={(e) => setWithdrawWhy(e.target.value)} autoFocus /></Field>
              <p className="muted small">{draft ? k.withdrawDraftHint : k.withdrawHint}</p>
              <div className="row-actions">
                <button className="btn" onClick={() => setWithdrawing(false)}>{k.cancel}</button>
                <button className="btn btn-danger" disabled={busy || !withdrawWhy.trim()}
                  onClick={async () => { if (await call('withdraw', { reason: withdrawWhy.trim() }, 'post', k.withdrawn)) setWithdrawing(false); }}>{k.withdraw}</button>
              </div>
            </div>
          )}
          {draft && work && <Columns review={r} busy={busy} onApply={(m) => call('columns', m, 'put')} />}
          {draft && groups.need.length > 0 && <Callout tone="warning" title={k.needsDecision(groups.need.length)}>{k.needsDecisionHint}</Callout>}
          {!!err && <KtError error={err} />}
          {groups.need.length > 0 && <RowGroup title={k.groupUnmatched} rows={groups.need} draft={draft && work} onLink={setLinking} onIgnore={setIgnoring} onClear={(row) => call(`rows/${row.rowNo}/decision`, { action: 'clear' })} busy={busy} />}
          {groups.warned.length > 0 && <RowGroup title={k.groupWarnings} rows={groups.warned} draft={draft && work} onLink={setLinking} onIgnore={setIgnoring} onClear={(row) => call(`rows/${row.rowNo}/decision`, { action: 'clear' })} busy={busy} />}
          {groups.matched.length > 0 && <RowGroup title={k.groupMatched} rows={groups.matched} draft={draft && work} onLink={setLinking} onIgnore={setIgnoring} onClear={(row) => call(`rows/${row.rowNo}/decision`, { action: 'clear' })} busy={busy} collapsed />}
          {groups.ignored.length > 0 && <RowGroup title={k.groupIgnored} rows={groups.ignored} draft={draft && work} onLink={setLinking} onIgnore={setIgnoring} onClear={(row) => call(`rows/${row.rowNo}/decision`, { action: 'clear' })} busy={busy} collapsed />}
          {r.missing.length > 0 && (
            <Card title={k.groupMissing} count={r.missing.length}>
              <p className="muted small card-note">{k.missingHint}</p>
              <ul className="kt-missing card-note">{r.missing.map((m) => <li key={m.id}>{m.lastName} {m.firstName} <span className="tnum muted">{localNumber(m.number)}</span> <StatusBadge status={m.status} /></li>)}</ul>
            </Card>
          )}
          {draft && r.changes.length > 0 && (
            <Card title={k.changesTitle} count={r.changes.length}>
              {r.published && <p className="muted small card-note">{k.changesHint}</p>}
              <table className="table">
                <tbody>
                  {r.changes.map((c, i) => (
                    <tr key={i}>
                      <td>{c.name}</td>
                      <td><Badge tone={c.kind === 'removed' ? 'danger' : c.kind === 'added' ? 'success' : 'warning'}>{k.change[c.kind]}</Badge></td>
                      <td className="num">{c.kind === 'amount' ? `${won(c.oldAmountKrw)} → ${won(c.newAmountKrw)}` : c.kind === 'due' ? `${c.oldDueOn || '-'} → ${c.newDueOn || '-'}` : won(c.newAmountKrw ?? c.oldAmountKrw)}</td>
                      <td>{c.losesPaidMark && c.paidKrw != null && <span className="small kt-urgent">{c.kind === 'removed' ? k.paidRemoved(won(c.paidKrw)) : k.paidShort(won(c.paidKrw), won((c.newAmountKrw ?? 0) - c.paidKrw))}</span>}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </Card>
          )}
          {draft && r.sameFileAs && (
            <Callout tone="warning" title={k.sameFile(r.sameFileAs.billMonth)}>
              <label className="check-row"><input type="checkbox" checked={sameOk} onChange={(e) => setSameOk(e.target.checked)} /> {k.sameFileConfirm(month)}</label>
            </Callout>
          )}
          {draft && work && groups.need.length === 0 && <p className="muted small">{k.publishConfirm(billsMade)}</p>}
        </div>
      )}
      {linking && <LinkRow row={linking} onClose={() => setLinking(null)} onPick={async (dealId) => { if (await call(`rows/${linking.rowNo}/decision`, { action: 'link', dealId })) setLinking(null); }} />}
      {ignoring && <IgnoreRow row={ignoring} busy={busy} onClose={() => setIgnoring(null)} onIgnore={async (note) => { if (await call(`rows/${ignoring.rowNo}/decision`, { action: 'ignore', note })) setIgnoring(null); }} />}
    </Modal>
  );
}

function Columns({ review, busy, onApply }: { review: KtReview; busy: boolean; onApply: (m: KtColumnMap) => void }) {
  const k = useKtT();
  const [m, setM] = useState<KtColumnMap>(review.import.columnMap);
  useEffect(() => setM(review.import.columnMap), [review.import.columnMap]);
  const col = (label: string, key: 'phone' | 'amount' | 'dueDate' | 'name', optional: boolean) => (
    <Field label={label}>
      <select value={m[key]} onChange={(e) => setM({ ...m, [key]: Number(e.target.value) })}>
        {optional || m[key] < 0 ? <option value={-1}>{k.colNone}</option> : null}
        {review.columns.map((c) => <option key={c.index} value={c.index}>{c.letter} · {c.heading || c.samples.find(Boolean) || ''}</option>)}
      </select>
    </Field>
  );
  const changed = JSON.stringify(m) !== JSON.stringify(review.import.columnMap);
  return (
    <Card title={k.columnsTitle}>
      <div className="stack-sm card-note">
        <p className="muted small">{k.columnsHint}</p>
        <div className="form-grid">
          {(review.import.sheets?.length || 0) > 1 && (
            <Field label={k.colSheet}>
              <select value={m.sheet} onChange={(e) => setM({ ...m, sheet: e.target.value })}>
                <option value="">{k.firstSheet}</option>
                {review.import.sheets!.map((s) => <option key={s} value={s}>{s}</option>)}
              </select>
            </Field>
          )}
          <Field label={k.colHeader}><input type="number" min={0} max={50} value={m.headerRow} onChange={(e) => setM({ ...m, headerRow: Math.max(0, Number(e.target.value) || 0) })} /></Field>
          {col(k.colPhoneCol, 'phone', false)}
          {col(k.colAmountCol, 'amount', false)}
          {col(k.colDueCol, 'dueDate', true)}
          {col(k.colNameCol, 'name', true)}
          {m.dueDate < 0 && <Field label={k.colFixedDue}><input type="date" value={m.fixedDueOn || ''} onChange={(e) => setM({ ...m, fixedDueOn: e.target.value || undefined })} /></Field>}
        </div>
        <div className="row-actions"><span className="grow" /><button className="btn" disabled={busy || !changed} onClick={() => onApply(m)}>{k.applyColumns}</button></div>
      </div>
    </Card>
  );
}

function RowGroup({ title, rows, draft, onLink, onIgnore, onClear, busy, collapsed }: {
  title: string; rows: KtRow[]; draft: boolean; busy: boolean; collapsed?: boolean;
  onLink: (r: KtRow) => void; onIgnore: (r: KtRow) => void; onClear: (r: KtRow) => void;
}) {
  const k = useKtT();
  const [open, setOpen] = useState(!collapsed);
  return (
    <Card title={title} count={rows.length} actions={collapsed ? <button className="btn btn-sm btn-ghost" aria-expanded={open} onClick={() => setOpen(!open)}>{open ? k.close : k.review}</button> : undefined}>
      {open && (
        <table className="table kt-rows">
          <thead><tr><th>{k.rowNo}</th><th>{k.colPhone}</th><th>{k.rowName}</th><th className="num">{k.colAmount}</th><th>{k.colDue}</th><th>{k.colStudent}</th>{draft && <th />}</tr></thead>
          <tbody>
            {rows.map((row) => (
              <tr key={row.rowNo}>
                <td className="muted tnum" title={`${k.rawRow}: ${row.raw.join(' | ')}`}>{row.rowNo}</td>
                <td className="tnum kt-nowrap">{row.phone ? localNumber(row.phone) : row.phoneRaw || '-'}</td>
                <td>{row.nameRaw}</td>
                <td className="num">{row.amountKrw === null ? '-' : won(row.amountKrw)}</td>
                <td className="kt-nowrap">{row.dueOn || '-'}</td>
                <td>
                  {row.deal ? <>{row.deal.lastName} {row.deal.firstName}{row.linked && <span className="muted small"> · {k.rowLinked}</span>}</> : '-'}
                  {row.warnings.length > 0 && <div className="kt-warns">{row.warnings.map((w) => <Badge key={w} tone="warning">{k.warn[w] || w}</Badge>)}</div>}
                </td>
                {draft && (
                  <td className="kt-nowrap">
                    {(row.linked || row.ignored) ? <button className="btn btn-sm btn-ghost" disabled={busy} onClick={() => onClear(row)}>{k.clear}</button> : (
                      <>
                        <button className="btn btn-sm" disabled={busy} onClick={() => onLink(row)}><Link2 size={14} />{k.link}</button>
                        <button className="btn btn-sm btn-ghost" disabled={busy} onClick={() => onIgnore(row)}>{k.ignore}</button>
                      </>
                    )}
                  </td>
                )}
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Card>
  );
}

function LinkRow({ row, onClose, onPick }: { row: KtRow; onClose: () => void; onPick: (dealId: string) => void }) {
  const k = useKtT();
  const [text, setText] = useState(row.nameRaw || '');
  const [q, setQ] = useState(text.trim());
  useEffect(() => { const h = setTimeout(() => setQ(text.trim()), 300); return () => clearTimeout(h); }, [text]);
  const deals = useKtDeals('', q, q.length > 0);
  return (
    <Modal title={k.linkTitle} onClose={onClose}>
      <div className="stack">
        <p className="muted small">{k.linkHint}</p>
        <p className="small"><b>{k.rowNo} {row.rowNo}</b> · <span className="tnum">{row.phone ? localNumber(row.phone) : row.phoneRaw}</span> · {row.nameRaw} · {row.amountKrw === null ? '-' : won(row.amountKrw)}</p>
        <label className="xsearch"><Search size={15} aria-hidden /><input value={text} autoFocus onChange={(e) => setText(e.target.value)} placeholder={k.search} aria-label={k.search} /></label>
        {deals.isLoading && q ? <Skeleton lines={2} /> : deals.error ? <KtError error={deals.error} /> : (deals.data || []).length === 0 ? (q ? <p className="muted small">{k.noStudents}</p> : null) : (
          <ul className="xlist xpick-list">
            {(deals.data || []).map((d) => (
              <li key={d.id}>
                <button type="button" className="xpick-row" disabled={d.status === 'cancelled'} onClick={() => onPick(d.id)}>
                  <span className="xrow-text"><span className="xrow-name">{d.studentName}</span><span className="xrow-sub tnum">{localNumber(d.koreanNumber) || '-'}</span></span>
                  <StatusBadge status={d.status} />
                </button>
              </li>
            ))}
          </ul>
        )}
      </div>
    </Modal>
  );
}

function IgnoreRow({ row, busy, onClose, onIgnore }: { row: KtRow; busy: boolean; onClose: () => void; onIgnore: (note: string) => void }) {
  const k = useKtT();
  const [note, setNote] = useState('');
  return (
    <Modal title={`${k.ignore} · ${k.rowNo} ${row.rowNo}`} onClose={onClose} footer={
      <><span className="grow" /><button className="btn" onClick={onClose}>{k.cancel}</button><button className="btn btn-primary" disabled={busy || !note.trim()} onClick={() => onIgnore(note.trim())}>{k.ignore}</button></>
    }>
      <Field label={k.ignoreNote}><input value={note} autoFocus onChange={(e) => setNote(e.target.value)} /></Field>
    </Modal>
  );
}
