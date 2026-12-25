// Санхүү: the accounting side of the dashboard. Who sees which tab comes from the API (/finance/me):
//   - a team manager: To do + Budget requests (ask, follow their own)
//   - the branch approver (Нурсауле, Индра): To do + Budget requests (approve or reject)
//   - an accountant: everything for their branch (pay requests, payroll, people's pay rules, reports)
//   - the director: everything, read, and payroll approval
// Simple mode shows the few tabs people use every day; Advanced adds contracts and the hand-kept ledger.
import { useState, type ReactNode } from 'react';
import { NavLink, Navigate, Route, Routes, useLocation, useNavigate } from 'react-router';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { BookOpen, ChartColumn, ChevronRight, FileSignature, ListChecks, Receipt, Settings, Users, CheckCircle2, ClipboardCheck, FileSpreadsheet, HandCoins, Plus, Wallet, XCircle } from 'lucide-react';
import { api, qs } from '../api';
import { Badge, Callout, Card, EmptyState, ErrorBox, Modal, Segmented, Skeleton, useMode, useToast } from '../components/ui';
import { useFin, catLabel } from '../financeText';
import { F, branchToday, PAY_METHODS, fmt, useFinMe, useInbox, branchCurrency, type BudgetAction, type BudgetRequest, type Branch, type Currency, type FinMe } from '../finance';
import { useT } from '../i18n';
import { TEAMS } from '../../shared/teams';
import { PayrollTab } from './FinancePayroll';
import { PeopleTab, ContractsTab, LedgerTab, SettingsTab } from './FinanceSetup';
import { QPayTab } from './QPayTab';
import { ReportsTab } from './FinanceReports';

import './Finance.css';

const icons = { todo: ListChecks, budget: ClipboardCheck, payroll: Wallet, reports: ChartColumn,
  qpay: Receipt, people: Users, contracts: FileSignature, ledger: BookOpen, settings: Settings };

type Tab = 'qpay' | 'todo' | 'budget' | 'payroll' | 'reports' | 'people' | 'contracts' | 'ledger' | 'settings';

export function tabsFor(me: FinMe, advanced: boolean): Tab[] {
  const a = me.access;
  const books = a.admin || a.accountant.length > 0;
  const sees = me.branches.length > 0;
  const out: Tab[] = ['todo', 'budget'];
  if (sees) out.push('payroll', 'reports');
  if (me.invoicesEnabled && (books || a.director)) out.push('qpay');
  if (books || a.director) out.push('people');
  if (advanced && sees) out.push('contracts');
  if (advanced && (books || a.director)) out.push('ledger');
  if (a.admin) out.push('settings');
  return out;
}

export function FinanceScreen() {
  const f = useFin();
  const me = useFinMe();
  const location = useLocation();
  const navigate = useNavigate();
  const advanced = useMode().mode === 'advanced';
  if (me.isLoading) return <div className="page"><Skeleton lines={4} /></div>;
  if (me.error || !me.data) return <div className="page"><ErrorBox error={me.error} /></div>;
  const tabs = tabsFor(me.data, advanced);
  const current = tabs.find(t => location.pathname.endsWith('/' + t)) ?? 'todo';
  const label = (t: Tab) => t === 'qpay' ? f.invoiceTitle : f.tabs[t];
  const Icon = icons[current];
  return (
    <div className="page fin">
      <header className="finance-header">
        <h1>{f.title}</h1>
        <ChevronRight size={16} aria-hidden />
        <span><Icon size={18} aria-hidden />{label(current)}</span>
        <select aria-label={f.title} value={current} onChange={e => navigate('/finance/' + e.target.value)}>
          {tabs.map(t => <option key={t} value={t}>{label(t)}</option>)}
        </select>
      </header>
      <nav className="finance-nav" aria-label={f.title}>
        {tabs.map(t => {
          const ItemIcon = icons[t];
          return <NavLink key={t} to={`/finance/${t}`}><ItemIcon size={16} aria-hidden />{label(t)}</NavLink>;
        })}
      </nav>
      {me.data.access.readOnly && <Callout tone="info">{f.readOnly}</Callout>}
      <Routes>
        <Route index element={<Navigate to="todo" replace />} />
        <Route path="todo" element={<TodoTab me={me.data} />} />
        <Route path="budget" element={<BudgetTab me={me.data} />} />
        {tabs.includes('payroll') && <Route path="payroll" element={<PayrollTab me={me.data} />} />}
        {tabs.includes('reports') && <Route path="reports" element={<ReportsTab me={me.data} />} />}
        {tabs.includes('qpay') && <Route path="qpay" element={<QPayTab access={me.data.access} />} />}
        {tabs.includes('people') && <Route path="people" element={<PeopleTab me={me.data} />} />}
        {tabs.includes('contracts') && <Route path="contracts" element={<ContractsTab me={me.data} />} />}
        {tabs.includes('ledger') && <Route path="ledger" element={<LedgerTab me={me.data} />} />}
        {tabs.includes('settings') && <Route path="settings" element={<SettingsTab />} />}
        <Route path="*" element={<Navigate to="todo" replace />} />
      </Routes>
    </div>
  );
}

/* ───────────── To do ───────────── */

function TodoTab({ me }: { me: FinMe }) {
  const f = useFin();
  const nav = useNavigate();
  const inbox = useInbox();
  const [asking, setAsking] = useState(false);
  const a = me.access;
  const books = a.admin || a.accountant.length > 0;
  const n = inbox.data;
  const items: { key: string; text: string; icon: ReactNode; to: string; tone: 'warning' | 'brand' | 'info' }[] = [];
  if (books && me.invoicesEnabled) {
    if (n?.unpaidInvoices) items.push({ key: 'invoices', text: f.unpaidInvoices + ' · ' + n.unpaidInvoices, to: '/finance/qpay', icon: <Receipt size={20} />, tone: 'warning' });
    if (n?.pendingProofs) items.push({ key: 'proofs', text: f.proofTitle + ' · ' + n.pendingProofs, to: '/finance/qpay', icon: <ClipboardCheck size={20} />, tone: 'warning' });
  }
  if (n?.toApprove) items.push({ key: 'a', text: f.toApprove(n.toApprove), icon: <ClipboardCheck size={20} />, to: '/finance/budget?view=needs', tone: 'warning' });
  if (n?.toPay && books) items.push({ key: 'p', text: f.toPay(n.toPay), icon: <HandCoins size={20} />, to: '/finance/budget?view=needs', tone: 'warning' });
  if (n?.payrollToApprove) items.push({ key: 'r', text: f.payrollToApprove(n.payrollToApprove), icon: <Wallet size={20} />, to: '/finance/payroll', tone: 'warning' });
  if (n?.myOpen) items.push({ key: 'm', text: f.myOpen(n.myOpen), icon: <FileSpreadsheet size={20} />, to: '/finance/budget?view=mine', tone: 'info' });
  return (
    <div className="stack-lg">
      {a.admin && !me.approversSet && (
        <Callout tone="warning" title={f.approversMissing} action={<button className="btn btn-sm" onClick={() => nav('/finance/settings')}>{f.tabs.settings}</button>}>{f.approversMissingHint}</Callout>
      )}
      <div className="finance-home">
        <Card title={f.todoTitle}>
          {inbox.error ? <ErrorBox error={inbox.error} /> : inbox.isLoading ? <Skeleton lines={2} /> : items.length === 0 ? <p className="muted">{f.todoNone}</p> : (
            <div className="fin-todo">
              {items.map((x) => (
                <button key={x.key} className={`fin-todo-item tone-${x.tone}`} onClick={() => nav(x.to)}>
                  <span className="fin-todo-icon">{x.icon}</span><span>{x.text}</span><ChevronRight size={17} aria-hidden />
                </button>
              ))}
            </div>
          )}
        </Card>
        {(me.canRequestBudget || me.branches.length > 0) && <Card title={f.quick}>
          <div className="fin-quick">
            {me.canRequestBudget && <button className="btn btn-primary" onClick={() => setAsking(true)}><Plus size={18} />{f.askBudget}</button>}
            {books && <button className="btn" onClick={() => nav('/finance/payroll')}><Wallet size={18} />{f.runPayroll}</button>}
            {me.branches.length > 0 && <button className="btn" onClick={() => nav('/finance/reports')}><FileSpreadsheet size={18} />{f.getReport}</button>}
          </div>
        </Card>}
      </div>
      {asking && <AskBudget me={me} onClose={() => setAsking(false)} />}
    </div>
  );
}

/* ───────────── Budget requests ───────────── */

type View = 'needs' | 'mine' | 'all';

function BudgetTab({ me }: { me: FinMe }) {
  const f = useFin();
  const params = new URLSearchParams(window.location.search);
  const sees = me.branches.length > 0;
  const [view, setView] = useState<View>((params.get('view') as View) || (sees ? 'needs' : 'mine'));
  const [status, setStatus] = useState('');
  const [open, setOpen] = useState<number | null>(null);
  const [asking, setAsking] = useState(false);
  const advanced = useMode().mode === 'advanced';
  const q = useQuery({
    queryKey: ['fin', 'budget', view, status],
    queryFn: () => api.get<{ requests: BudgetRequest[] }>(`${F}/budget?${qs({ mine: view === 'mine', status })}`).then((r) => r.requests),
  });
  const rows = (q.data || []).filter((b) => view !== 'needs' || b.can.some((c) => c !== 'comment' && c !== 'withdraw'));
  return (
    <div className="stack">
      <div className="row-actions">
        <Segmented value={view} onChange={next => { setView(next); setStatus(''); }} options={[
          ...(sees ? [{ value: 'needs' as View, label: f.filterNeedsMe }] : []),
          { value: 'mine' as View, label: f.filterMine },
          ...(sees ? [{ value: 'all' as View, label: f.filterAll }] : []),
        ]} />
        {advanced && view !== 'needs' && (
          <select value={status} onChange={(e) => setStatus(e.target.value)} aria-label={f.colStatus}>
            <option value="">{f.filterAll}</option>
            {Object.entries(f.status).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
          </select>
        )}
        <span className="grow" />
        {me.canRequestBudget && <button className="btn btn-primary" onClick={() => setAsking(true)}><Plus size={16} />{f.askBudget}</button>}
      </div>
      <Card flush>
        {q.isLoading ? <div className="card-note"><Skeleton lines={3} /></div> : q.error ? <ErrorBox error={q.error} /> : rows.length === 0 ? (
          <EmptyState title={f.noRequests}>{f.noRequestsHint}</EmptyState>
        ) : (
          <table className="table table-click">
            <thead><tr>
              <th>{f.colTitle}</th><th className="num">{f.colAmount}</th><th>{f.colWho}</th>
              {advanced && <th>{f.colCategory}</th>}{advanced && <th>{f.colBranch}</th>}
              <th>{f.colStatus}</th><th>{f.colDate}</th>
            </tr></thead>
            <tbody>
              {rows.map((b) => (
                <tr key={b.id} onClick={() => setOpen(b.id)}>
                  <td><button type="button" className="link-btn" onClick={(e) => { e.stopPropagation(); setOpen(b.id); }}><b>{b.title}</b></button>{!advanced && <div className="muted small">{catLabel(f, b.category)}</div>}</td>
                  <td className="num">{fmt(b.status === 'paid' && b.paidAmount !== null ? b.paidAmount : b.amount, b.currency)}</td>
                  <td>{b.requesterName}</td>
                  {advanced && <td>{catLabel(f, b.category)}</td>}{advanced && <td>{f.branch[b.branch]}</td>}
                  <td><StatusBadge status={b.status} /></td>
                  <td className="muted small">{b.createdAt.slice(0, 10)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
      {open !== null && <BudgetDetail id={open} onClose={() => setOpen(null)} />}
      {asking && <AskBudget me={me} onClose={() => setAsking(false)} />}
    </div>
  );
}

function StatusBadge({ status }: { status: string }) {
  const f = useFin();
  const tone = status === 'paid' ? 'success' : status === 'rejected' || status === 'withdrawn' ? 'neutral' : 'warning';
  return <Badge tone={tone}>{f.status[status] || status}</Badge>;
}

function BudgetDetail({ id, onClose }: { id: number; onClose: () => void }) {
  const f = useFin();
  const qc = useQueryClient();
  const toast = useToast();
  const q = useQuery({ queryKey: ['fin', 'budget', id], queryFn: () => api.get<BudgetRequest>(`${F}/budget/${id}`) });
  const [acting, setActing] = useState<BudgetAction | null>(null);
  const [note, setNote] = useState('');
  const [paidAmount, setPaidAmount] = useState('');
  const [paidOn, setPaidOn] = useState(''); // empty: today in the request's branch
  const [method, setMethod] = useState('bank');
  const [reference, setReference] = useState('');
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const b = q.data;
  const act = async (action: BudgetAction) => {
    setBusy(true); setErr(null);
    try {
      const body: Record<string, unknown> = { note };
      if (action === 'pay') { if (paidAmount) body.paidAmount = Number(paidAmount); body.paidOn = paidOn || (b ? branchToday(b.branch) : undefined); body.method = method; body.reference = reference; }
      await api.post(`${F}/budget/${id}/${action}`, body);
      toast(f.done);
      qc.invalidateQueries({ queryKey: ['fin'] });
      setActing(null); setNote('');
      if (action !== 'comment') onClose();
    } catch (e) { setErr(e); } finally { setBusy(false); }
  };
  const needsForm = (a: BudgetAction) => a === 'reject' || a === 'comment' || a === 'pay' || a === 'approve';
  // Paying less than approved needs a reason; paying more needs a new request (the API refuses it).
  const paidDiff = b && acting === 'pay' && paidAmount !== '' ? Number(paidAmount) - b.amount : 0;
  return (
    <Modal title={b ? b.title : '…'} onClose={onClose} size="lg" footer={b && !acting ? (
      <>
        {b.can.includes('withdraw') && <button className="btn btn-ghost" onClick={() => act('withdraw')} disabled={busy}>{f.withdraw}</button>}
        {b.can.includes('comment') && <button className="btn" onClick={() => setActing('comment')}>{f.comment}</button>}
        <span className="grow" />
        {b.can.includes('reject') && <button className="btn btn-danger-soft" onClick={() => setActing('reject')}><XCircle size={16} />{f.reject}</button>}
        {b.can.includes('approve') && <button className="btn btn-primary btn-lg" onClick={() => setActing('approve')} disabled={busy}><CheckCircle2 size={18} />{f.approve}</button>}
        {b.can.includes('pay') && <button className="btn btn-primary btn-lg" onClick={() => { setPaidAmount(String(b.amount)); setActing('pay'); }}><HandCoins size={18} />{f.pay}</button>}
      </>
    ) : undefined}>
      {!b ? <Skeleton lines={4} /> : (
        <div className="stack">
          <div className="fin-amount">{fmt(b.amount, b.currency)} <StatusBadge status={b.status} /></div>
          <dl className="fin-dl">
            <dt>{f.fCategory}</dt><dd>{catLabel(f, b.category)}</dd>
            <dt>{f.colWho}</dt><dd>{b.requesterName} · {f.branch[b.branch]}{b.team ? ` · ${TEAMS.find((t) => t.id === b.team)?.name.mn || b.team}` : ''}</dd>
            {b.vendor && <><dt>{f.fVendor}</dt><dd>{b.vendor}</dd></>}
            {b.neededBy && <><dt>{f.fNeededBy}</dt><dd>{b.neededBy}</dd></>}
            {b.paidAmount !== null && <><dt>{f.paidAmount}</dt><dd>{fmt(b.paidAmount, b.currency)} · {b.paidOn}</dd></>}
          </dl>
          {b.description && <p className="fin-desc">{b.description}</p>}
          {acting && needsForm(acting) && (
            <div className="fin-act">
              {acting === 'approve' && <p><b>{f.confirmBudget(fmt(b.amount, b.currency), b.title)}</b><br /><span className="muted small">{f.confirmBudgetHint}</span></p>}
              {acting === 'pay' && (
                <div className="form-grid">
                  <label className="form-row"><span className="form-label">{f.paidAmount}</span><input type="number" min={0} max={b.amount} value={paidAmount} onChange={(e) => setPaidAmount(e.target.value)} /></label>
                  <label className="form-row"><span className="form-label">{f.paidOn}</span><input type="date" value={paidOn || branchToday(b.branch)} onChange={(e) => setPaidOn(e.target.value)} /></label>
                  <label className="form-row"><span className="form-label">{f.payMethod}</span>
                    <select value={method} onChange={(e) => setMethod(e.target.value)}>{PAY_METHODS.filter(Boolean).map((m) => <option key={m} value={m}>{f.pm[m]}</option>)}</select></label>
                  <label className="form-row"><span className="form-label">{f.payRef}</span><input value={reference} onChange={(e) => setReference(e.target.value)} /></label>
                </div>
              )}
              <label className="form-row"><span className="form-label">{acting === 'reject' ? f.rejectReason : f.note}</span>
                <textarea rows={3} value={note} onChange={(e) => setNote(e.target.value)} autoFocus={acting !== 'pay' && acting !== 'approve'} /></label>
              {paidDiff !== 0 && <p className={`small ${paidDiff > 0 ? 'fin-neg' : 'muted'}`}>{paidDiff > 0 ? f.paidOver : f.paidUnder}</p>}
              <div className="row-actions">
                <button className="btn" onClick={() => setActing(null)}>{f.cancel}</button>
                <button className={`btn ${acting === 'reject' ? 'btn-danger' : 'btn-primary'}`} disabled={busy || ((acting === 'reject' || acting === 'comment' || paidDiff < 0) && !note.trim()) || paidDiff > 0} onClick={() => act(acting)}>
                  {acting === 'reject' ? f.reject : acting === 'pay' ? f.pay : acting === 'approve' ? f.approve : f.save}
                </button>
              </div>
            </div>
          )}
          {!!err && <ErrorBox error={err} />}
          <div>
            <h3 className="fin-h3">{f.history}</h3>
            <ol className="fin-timeline">
              {(b.events || []).map((e, i) => (
                <li key={i}><b>{e.actorName}</b> {f.ev[e.action] || e.action} <span className="muted small">{new Date(e.at).toLocaleString()}</span>{e.note && <div className="fin-note">{e.note}</div>}</li>
              ))}
            </ol>
          </div>
        </div>
      )}
    </Modal>
  );
}

/** Ask for a budget, one question at a time. */
export function AskBudget({ me, onClose }: { me: FinMe; onClose: () => void }) {
  const f = useFin();
  const { lang } = useT();
  const qc = useQueryClient();
  const toast = useToast();
  const a = me.access;
  const [step, setStep] = useState(0);
  const [branch, setBranch] = useState<Branch>(a.branch);
  const [x, setX] = useState({
    title: '', category: me.budgetCategories[0] || 'other', amount: '', currency: branchCurrency(a.branch) as Currency,
    neededBy: '', vendor: '', description: '', team: a.teams.find((t) => t !== 'mgmt') || a.teams[0] || '',
  });
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const titles = [f.stepWhat, f.stepMoney, f.stepDetails, f.stepCheck];
  const okStep = [x.title.trim().length > 1, Number(x.amount) > 0, true, true][step];
  const send = async () => {
    setBusy(true); setErr(null);
    try {
      await api.post(`${F}/budget`, { ...x, amount: Number(x.amount), branch });
      toast(f.sent);
      qc.invalidateQueries({ queryKey: ['fin'] });
      onClose();
    } catch (e) { setErr(e); } finally { setBusy(false); }
  };
  const myTeams = TEAMS.filter((t) => a.teams.includes(t.id));
  return (
    <Modal title={`${f.askBudget} · ${step + 1}/4`} onClose={onClose} footer={
      <>
        {step > 0 && <button className="btn" onClick={() => setStep(step - 1)}>{f.back}</button>}
        <span className="grow" />
        {step < 3 ? <button className="btn btn-primary" disabled={!okStep} onClick={() => setStep(step + 1)}>{f.next}</button>
          : <button className="btn btn-primary btn-lg" disabled={busy} onClick={send}>{f.send}</button>}
      </>
    }>
      <div className="stack">
        <ol className="fin-steps">{titles.map((t, i) => <li key={t} className={i === step ? 'on' : i < step ? 'done' : ''}>{t}</li>)}</ol>
        {step === 0 && (
          <>
            <label className="form-row"><span className="form-label">{f.fTitle}</span><input autoFocus value={x.title} placeholder={f.fTitleHint} onChange={(e) => setX({ ...x, title: e.target.value })} /></label>
            <div className="form-row"><span className="form-label">{f.fCategory}</span>
              <div className="fin-choices">
                {me.budgetCategories.map((c) => <button key={c} type="button" className={`chip ${x.category === c ? 'chip-on' : ''}`} onClick={() => setX({ ...x, category: c })}>{catLabel(f, c)}</button>)}
              </div>
            </div>
          </>
        )}
        {step === 1 && (
          <div className="form-grid">
            <label className="form-row"><span className="form-label">{f.fAmount}</span><input autoFocus type="number" min={0} value={x.amount} onChange={(e) => setX({ ...x, amount: e.target.value })} /></label>
            <label className="form-row"><span className="form-label">{f.fCurrency}</span>
              <select value={x.currency} onChange={(e) => setX({ ...x, currency: e.target.value as Currency })}>
                <option value="MNT">₮ MNT</option><option value="KRW">₩ KRW</option><option value="USD">$ USD</option>
              </select></label>
            <label className="form-row"><span className="form-label">{f.fNeededBy}</span><input type="date" value={x.neededBy} onChange={(e) => setX({ ...x, neededBy: e.target.value })} /></label>
          </div>
        )}
        {step === 2 && (
          <>
            <label className="form-row"><span className="form-label">{f.fVendor}</span><input value={x.vendor} onChange={(e) => setX({ ...x, vendor: e.target.value })} /></label>
            <label className="form-row"><span className="form-label">{f.fDescription}</span><textarea rows={4} placeholder={f.fDescriptionHint} value={x.description} onChange={(e) => setX({ ...x, description: e.target.value })} /></label>
            {(myTeams.length > 1 || a.admin || a.director) && (
              <div className="form-grid">
                {myTeams.length > 1 && <label className="form-row"><span className="form-label">{f.fTeam}</span>
                  <select value={x.team} onChange={(e) => setX({ ...x, team: e.target.value })}>{myTeams.map((t) => <option key={t.id} value={t.id}>{t.name[lang]}</option>)}</select></label>}
                {(a.admin || a.director) && <label className="form-row"><span className="form-label">{f.fBranch}</span>
                  <select value={branch} onChange={(e) => setBranch(e.target.value as Branch)}><option value="mn">{f.branch.mn}</option><option value="kr">{f.branch.kr}</option></select></label>}
              </div>
            )}
          </>
        )}
        {step === 3 && (
          <div className="stack-sm">
            <div className="fin-amount">{fmt(Number(x.amount), x.currency)}</div>
            <dl className="fin-dl">
              <dt>{f.fTitle}</dt><dd>{x.title}</dd>
              <dt>{f.fCategory}</dt><dd>{catLabel(f, x.category)}</dd>
              {x.neededBy && <><dt>{f.fNeededBy}</dt><dd>{x.neededBy}</dd></>}
              {x.vendor && <><dt>{f.fVendor}</dt><dd>{x.vendor}</dd></>}
            </dl>
            {x.description && <p className="fin-desc">{x.description}</p>}
            <Callout tone="info">{f.goesTo(f.branch[branch])}</Callout>
          </div>
        )}
        {!!err && <ErrorBox error={err} />}
      </div>
    </Modal>
  );
}
