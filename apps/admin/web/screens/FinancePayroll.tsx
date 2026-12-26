// Цалин: one branch's month in four steps (hours → calculate → approve → paid). The table shows each person's
// pay; clicking a row opens how it was worked out (tiers, the contracts counted, bonus taken back for cancellations).
import { useExport } from '../exports';
import { useMemo, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Calculator, CheckCircle2, ChevronLeft, ChevronRight, Clock, Download, HandCoins, RotateCcw } from 'lucide-react';
import { api, qs } from '../api';
import { Badge, Callout, Card, EmptyState, ErrorBox, Modal, Segmented, Skeleton, useMode, useToast } from '../components/ui';
import { useFin } from '../financeText';
import {
  EMPTY_SHEET, F, branchDay, branchToday, PAY_METHODS, addMonths, fmt, monthOf, pastedNumber, useEmployees,
  type Branch, type FinMe, type PayLine, type Payout, type RunAnswer, type Timesheet,
} from '../finance';
import { hoursDiffer, useClockHours } from '../clock';
import { useClockT } from '../clockText';
import { useMoney } from '../moneyText';
import { useOrgSetting } from '../rules';
import { RuleButton } from '../components/RuleButton';
import type { TaxRates } from '../rules/money';
import { TEAMS } from '../../shared/teams';

export function MonthPicker({ month, setMonth }: { month: string; setMonth: (m: string) => void }) {
  const f = useFin();
  return (
    <div className="fin-month">
      <button className="icon-btn" onClick={() => setMonth(addMonths(month, -1))} aria-label={f.prevMonth}><ChevronLeft size={18} /></button>
      <input type="month" value={month} onChange={(e) => e.target.value && setMonth(e.target.value)} aria-label={f.month} />
      <button className="icon-btn" onClick={() => setMonth(addMonths(month, 1))} aria-label={f.thisMonth}><ChevronRight size={18} /></button>
    </div>
  );
}

export function BranchPicker({ me, branch, setBranch }: { me: FinMe; branch: Branch; setBranch: (b: Branch) => void }) {
  const f = useFin();
  if (me.branches.length < 2) return null;
  return <Segmented value={branch} onChange={setBranch} options={me.branches.map((b) => ({ value: b, label: f.branch[b] }))} />;
}

export function PayrollTab({ me }: { me: FinMe }) {
  const f = useFin();
  const qc = useQueryClient();
  const toast = useToast();
  const advanced = useMode().mode === 'advanced';
  const [branch, setBranch] = useState<Branch>(me.branches.includes(me.access.branch) ? me.access.branch : me.branches[0]);
  // Payroll is usually done early in the month for the month before
  const [month, setMonth] = useState(() => (new Date().getDate() <= 20 ? addMonths(monthOf(), -1) : monthOf()));
  const [hours, setHours] = useState(false);
  const [line, setLine] = useState<PayLine | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const [reopening, setReopening] = useState(false);
  const [paying, setPaying] = useState<Payout | null>(null);
  const w = useMoney();
  const rates = useOrgSetting<TaxRates | null>('bonus.tax_rates', null);
  const [approving, setApproving] = useState(false);
  const key = ['fin', 'run', branch, month];
  const q = useQuery({ queryKey: key, queryFn: () => api.get<RunAnswer>(`${F}/payroll/${branch}/${month}`) });
  const data = q.data;
  const run = data?.run;
  const parts = data?.payouts || [];
  const name = (id: string | null) => (id && data?.names[id]) || '';
  // While the month can still change: whose saved hours aren't what they clocked
  const ct = useClockT();
  const clocked = useClockHours(branch, month, !!data?.can.calculate).data;
  const saved = useTimesheets(branch, month, !!clocked?.length).data;
  const differ = data?.can.calculate && clocked && saved ? hoursDiffer(clocked, saved).length : 0;
  const day = (s: string | null) => (s ? new Date(s).toLocaleDateString() : '');
  const stepIndex = !run || run.status === 'none' ? 0 : run.status === 'draft' ? 2 : run.status === 'approved' ? 3 : 4;

  const step = async (action: 'calculate' | 'approve' | 'paid' | 'reopen', note?: string, extra?: Record<string, string | number>) => {
    setBusy(true); setErr(null);
    try {
      const res = await api.post<RunAnswer>(`${F}/payroll/${branch}/${month}/${action}`, { ...(note ? { note } : {}), ...extra });
      qc.setQueryData(key, res);
      qc.invalidateQueries({ queryKey: ['fin', 'inbox'] });
      toast(f.done);
    } catch (e) {
      setErr(e);
      if (action === 'approve') qc.invalidateQueries({ queryKey: key }); // show the newer numbers the refusal is about
    } finally { setBusy(false); }
  };

  const file = useExport(true);
  const exportXlsx = () => {
    if (!run) return;
    const head = [f.colName, f.colHours, f.hOvertime, f.colBase, f.colOvertime, f.colBonus, f.colReversal, f.hAdd, w.missedCol, f.colPenalty, f.hDeduct, f.colCarriedIn, f.colGross,
      ...dedNames(run.lines), f.colNet, ...(parts.length > 1 ? parts.map((p) => p.on) : []), f.colCarriedOut, f.fCurrency];
    const rows = run.lines.map((l) => [l.name, l.timesheet.regularHours, l.timesheet.overtimeHours, l.base, l.overtime, l.bonus, l.reversal, l.additions,
      l.missedHours || 0, (l.missedPay || 0) + l.latePenalty + l.absencePenalty, l.otherDeductions, l.carriedIn || 0, l.gross, ...dedNames(run.lines).map((n) => l.deductions.find((d) => d.name === n)?.amount ?? 0), l.net, ...(parts.length > 1 ? parts.map((p) => p.people[l.employeeId] ?? 0) : []), l.carriedOut || 0, l.currency]);
    file.save(`payroll-${branch}-${month}`, `${f.tabs.payroll} · ${f.branch[branch]} · ${month}`, `${f.runStatus[run.status]}${run.approvedBy ? ` · ${f.approvedBy(name(run.approvedBy), day(run.approvedAt))}` : ''}`, [head, ...rows]);
  };

  return (
    <div className="stack">
      <div className="row-actions">
        <BranchPicker me={me} branch={branch} setBranch={setBranch} />
        <MonthPicker month={month} setMonth={setMonth} />
        {run && <Badge tone={run.status === 'paid' ? 'success' : run.status === 'approved' ? 'brand' : run.status === 'draft' ? 'warning' : 'neutral'}>{f.runStatus[run.status]}</Badge>}
        <span className="grow" />
        {file.allowed && run && run.lines.length > 0 && <button className="btn" onClick={exportXlsx}><Download size={16} />{f.exportPayroll}</button>}
      </div>

      <ol className="fin-stepper">
        {f.steps.map((s, i) => (
          <li key={s} className={i < stepIndex ? 'done' : i === stepIndex || (i === 0 && stepIndex === 0) ? 'on' : ''}>
            <span className="fin-step-n">{i < stepIndex ? <CheckCircle2 size={16} /> : i + 1}</span>
            <span><b>{s}</b><small>{f.stepHint[i]}</small></span>
          </li>
        ))}
      </ol>

      {q.isLoading ? <Skeleton lines={4} /> : q.error ? <ErrorBox error={q.error} /> : data && run && (
        <>
          <div className="row-actions">
            {data.can.calculate && <button className="btn" onClick={() => setHours(true)}><Clock size={16} />{f.enterHours}</button>}
            {data.can.calculate && <button className="btn btn-primary" disabled={busy} onClick={() => step('calculate')}><Calculator size={16} />{run.status === 'none' ? f.calculate : f.recalculate}</button>}
            {data.can.approve && <button className="btn btn-primary btn-lg" disabled={busy} onClick={() => setApproving(true)}><CheckCircle2 size={18} />{f.approvePayroll}</button>}
            {data.can.reopen && advanced && <button className="btn btn-ghost" onClick={() => setReopening(true)}><RotateCcw size={16} />{f.reopen}</button>}
            <span className="grow" />
            <span className="muted small">
              {run.paidAt ? f.paidBy(name(run.paidBy), day(run.paidAt)) : run.approvedAt ? f.approvedBy(name(run.approvedBy), day(run.approvedAt))
                : run.calculatedAt ? f.calculatedBy(name(run.calculatedBy), day(run.calculatedAt)) : ''}
            </span>
          </div>
          {!!err && <ErrorBox error={err} />}
          {data.lockedThrough && advanced && <p className="muted small">{f.lockedNote(data.lockedThrough)}</p>}
          {differ > 0 && <Callout tone="info" title={ct.payDiffer(differ)} action={<button className="btn btn-sm" onClick={() => setHours(true)}>{ct.payCheck}</button>} />}
          {data.stale && <Callout tone="warning" title={f.staleTitle}><p>{data.can.calculate ? f.staleHint : f.staleAsk}</p></Callout>}
          {run.status === 'draft' && data.changes.length > 0 && (
            <Callout tone="warning" title={f.changesTitle}>
              <p>{f.changesHint}</p>
              <ul className="fin-changes">
                {data.changes.map((c, i) => (
                  <li key={i}><b>{c.employeeName}</b>: {f.changeLine(f.changeKind[c.kind] || c.kind, c.effectiveMonth, name(c.by), day(c.at))}{c.note && <span className="muted"> · {c.note}</span>}</li>
                ))}
              </ul>
            </Callout>
          )}

          {rates && !rates[branch].confirmed && (run.status === 'none' || run.status === 'draft') && <Callout tone="warning" title={w.unconfirmed} action={<RuleButton setting="bonus.tax_rates" />}>{w.unconfirmedHint}</Callout>}
          {(run.lines.length > 0 || data.can.paid) && parts.length > 0 && (
            <Card title={w.payouts} actions={<RuleButton setting="bonus.pay_days" />}>
              <div className="money-parts">
                {parts.map((p) => {
                  const due = !p.paidOn && p.on <= branchToday(branch);
                  return (
                    <div key={p.part} className="fin-part">
                      <div><b>{parts.length > 1 ? w.partOf(p.part, p.on) : w.all(p.on)}</b> {p.paidOn ? <Badge tone="success">{w.isPaid(p.paidOn)}</Badge> : due && run.status === 'approved' && <Badge tone="warning">{w.dueNow}</Badge>}</div>
                      <div className="stat-value">{p.totals.map((t) => fmt(t.amount, t.currency)).join(' · ') || fmt(0)}{parts.length > 1 && <span className="muted small money-pct">{p.pct}%</span>}</div>
                      {data.can.paid && !p.paidOn && <div><button className={`btn ${due ? 'btn-primary' : ''}`} disabled={busy} onClick={() => setPaying(p)}><HandCoins size={16} />{w.payPart}</button></div>}
                    </div>
                  );
                })}
              </div>
            </Card>
          )}

          {run.status === 'none' ? <Card><EmptyState title={f.noRun}>{f.stepHint[0]}</EmptyState></Card> : run.lines.length === 0 ? (
            <Card><EmptyState title={f.noPeople} /></Card>
          ) : (
            <>
              <div className="stats stats-3">
                {run.totals.map((t) => (
                  <div key={t.currency} className="stat"><div className="stat-top"><span className="stat-label">{f.colNet} · {t.people} {f.people}</span></div>
                    <div className="stat-value">{fmt(t.net, t.currency)}</div>
                    <div className="stat-hint">{f.colGross} {fmt(t.gross, t.currency)} · {f.colBonus} {fmt(t.bonus + t.reversal, t.currency)}</div></div>
                ))}
              </div>
              <Card flush>
                <div className="table-wrap">
                  <table className="table table-click">
                    <thead><tr>
                      <th>{f.colName}</th><th className="num">{f.colHours}</th>
                      {advanced && <th className="num">{f.colBase}</th>}{advanced && <th className="num">{f.colOvertime}</th>}
                      <th className="num">{f.colBonus}</th>
                      {advanced && <th className="num">{f.colPenalty}</th>}
                      <th className="num">{f.colGross}</th>{advanced && <th className="num">{f.colDeducted}</th>}
                      <th className="num">{f.colNet}</th><th />
                    </tr></thead>
                    <tbody>
                      {run.lines.map((l) => (
                        <tr key={l.employeeId} onClick={() => setLine(l)}>
                          <td><button type="button" className="link-btn" onClick={(e) => { e.stopPropagation(); setLine(l); }}><b>{l.name}</b></button>{l.position && <div className="muted small">{l.position}</div>}</td>
                          <td className="num">{l.timesheet.regularHours}{l.timesheet.overtimeHours ? ` +${l.timesheet.overtimeHours}` : ''}</td>
                          {advanced && <td className="num">{fmt(l.base)}</td>}{advanced && <td className="num">{fmt(l.overtime)}</td>}
                          <td className="num">{fmt(l.bonus)}{l.reversal < 0 && <div className="fin-neg small">{fmt(l.reversal)}</div>}</td>
                          {advanced && <td className="num">{(l.missedPay || 0) + l.latePenalty + l.absencePenalty ? `−${fmt((l.missedPay || 0) + l.latePenalty + l.absencePenalty)}` : ''}</td>}
                          <td className="num">{fmt(l.gross, l.currency)}</td>
                          {advanced && <td className="num">{fmt(l.deductions.reduce((s, d) => s + d.amount, 0))}</td>}
                          <td className="num"><b>{fmt(l.net, l.currency)}</b>{l.carriedOut > 0 && <div className="fin-neg small">{f.carriedNext(fmt(l.carriedOut, l.currency))}</div>}</td>
                          <td>{l.warnings.map((w) => <Badge key={w} tone="warning">{f.warn[w] || w}</Badge>)}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </Card>
            </>
          )}
        </>
      )}
      {hours && <HoursModal branch={branch} month={month} onClose={() => setHours(false)} />}
      {line && data && <LineModal line={line} contracts={data.contracts} onClose={() => setLine(null)} />}
      {approving && run && (
        <Modal title={f.confirmRunTitle(month)} onClose={() => setApproving(false)} size="sm" footer={<><button className="btn" onClick={() => setApproving(false)}>{f.cancel}</button>
          <button className="btn btn-primary" disabled={busy} onClick={() => { setApproving(false); step('approve', undefined, run.calculatedAt ? { calculatedAt: run.calculatedAt } : undefined); }}><CheckCircle2 size={16} />{f.approvePayroll}</button></>}>
          <div className="stack">
            {run.totals.map((t) => (
              <p key={t.currency}>{t.people} {f.people} · {f.colGross} <b className="tnum">{fmt(t.gross, t.currency)}</b> · {f.colNet} <b className="tnum">{fmt(t.net, t.currency)}</b></p>
            ))}
            <p className="muted small">{f.confirmRunHint}</p>
          </div>
        </Modal>
      )}
      {paying && run && <PaidModal branch={branch} title={parts.length > 1 ? w.partOf(paying.part, paying.on) : f.markPaid} net={paying.unpaid.map((t) => fmt(t.amount, t.currency)).join(' · ') || fmt(0)} onClose={() => setPaying(null)}
        onPaid={(x) => { const part = paying.part; setPaying(null); step('paid', undefined, { ...x, part }); }} />}
      {reopening && <ReopenModal onClose={() => setReopening(false)} onReopen={(note) => { setReopening(false); step('reopen', note); }} />}
    </div>
  );
}

const dedNames = (lines: PayLine[]) => [...new Set(lines.flatMap((l) => l.deductions.map((d) => d.name)))];

/** Mark paid: the day and how, so the payroll's line in the cash report can be ticked off against the bank. */
function PaidModal({ branch, title, net, onClose, onPaid }: { branch: Branch; title: string; net: string; onClose: () => void; onPaid: (x: Record<string, string>) => void }) {
  const f = useFin();
  const w = useMoney();
  const [x, setX] = useState({ paidOn: branchToday(branch), method: 'bank', reference: '' });
  return (
    <Modal title={title} onClose={onClose} size="sm" footer={<><button className="btn" onClick={onClose}>{f.cancel}</button>
      <button className="btn btn-primary" disabled={!x.paidOn} onClick={() => onPaid(x)}>{f.markPaid}</button></>}>
      <div className="stack">
        <p>{f.colNet}: <b className="tnum">{net}</b></p>
        <p className="muted small">{w.payAsk}</p>
        <label className="form-row"><span className="form-label">{f.paidOn}</span><input type="date" value={x.paidOn} onChange={(e) => setX({ ...x, paidOn: e.target.value })} /></label>
        <label className="form-row"><span className="form-label">{f.payMethod}</span>
          <select value={x.method} onChange={(e) => setX({ ...x, method: e.target.value })}>
            {PAY_METHODS.filter(Boolean).map((m) => <option key={m} value={m}>{f.pm[m]}</option>)}</select></label>
        <label className="form-row"><span className="form-label">{f.payRef}</span><input value={x.reference} onChange={(e) => setX({ ...x, reference: e.target.value })} /></label>
      </div>
    </Modal>
  );
}

function ReopenModal({ onClose, onReopen }: { onClose: () => void; onReopen: (note: string) => void }) {
  const f = useFin();
  const [note, setNote] = useState('');
  return (
    <Modal title={f.reopen} onClose={onClose} size="sm" footer={<><button className="btn" onClick={onClose}>{f.cancel}</button><button className="btn btn-danger" disabled={!note.trim()} onClick={() => onReopen(note)}>{f.reopen}</button></>}>
      <label className="form-row"><span className="form-label">{f.reopenWhy}</span><textarea rows={3} value={note} onChange={(e) => setNote(e.target.value)} autoFocus /></label>
    </Modal>
  );
}

const useTimesheets = (branch: Branch, month: string, enabled = true) => useQuery({
  queryKey: ['fin', 'timesheets', branch, month], enabled,
  queryFn: () => api.get<{ rows: (Timesheet & { employeeId: string })[] }>(`${F}/timesheets?${qs({ branch, month })}`).then((r) => r.rows),
});

/** Hours for everyone in the branch: filled from their clock-ins, typed in, or pasted from the attendance export. */
function HoursModal({ branch, month, onClose }: { branch: Branch; month: string; onClose: () => void }) {
  const f = useFin();
  const w = useMoney();
  const qc = useQueryClient();
  const toast = useToast();
  const emps = useEmployees(branch, month);
  const sheets = useTimesheets(branch, month);
  const ct = useClockT();
  const clocked = useClockHours(branch, month).data || [];
  const clockOf = (id: string) => clocked.find((c) => c.employeeId === id);
  const [edit, setEdit] = useState<Record<string, Timesheet>>({});
  const [paste, setPaste] = useState('');
  const [pasteMsg, setPasteMsg] = useState('');
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const people = useMemo(() => (emps.data || []).filter((e) => e.active), [emps.data]);
  const value = (id: string): Timesheet => edit[id] || sheets.data?.find((s) => s.employeeId === id) || EMPTY_SHEET;
  const set = (id: string, k: keyof Timesheet, v: string) => setEdit({ ...edit, [id]: { ...value(id), [k]: k === 'note' ? v : Number(v) || 0 } });
  const applyPaste = () => {
    const norm = (s: string) => s.toLowerCase().replace(/\s+/g, ' ').trim();
    let ok = 0, miss = 0;
    const next = { ...edit };
    for (const raw of paste.split(/\r?\n/)) {
      const cells = raw.split('\t');
      if (cells.length < 2 || !cells[0].trim()) continue;
      // An exact name first; a part of a name only when it fits one person, so "Bat" never fills someone else's row.
      const part = people.filter((p) => norm(p.name).includes(norm(cells[0])));
      const e = people.find((p) => norm(p.name) === norm(cells[0])) || (part.length === 1 ? part[0] : undefined);
      if (!e) { miss++; continue; }
      const n = (i: number) => pastedNumber(cells[i]);
      next[e.id] = { ...value(e.id), regularHours: n(1), overtimeHours: n(2), lateMinutes: n(3), lateCount: n(4) };
      ok++;
    }
    setEdit(next);
    setPasteMsg(f.pasteMatched(ok, miss));
  };
  const fillClocked = () => {
    const ids = hoursDiffer(clocked, people.map((p) => ({ employeeId: p.id, ...value(p.id) }))).filter((c) => people.some((p) => p.id === c.employeeId));
    setEdit({ ...edit, ...Object.fromEntries(ids.map((c) => [c.employeeId, { ...value(c.employeeId), regularHours: c.hours, overtimeHours: 0 }])) });
    setPasteMsg(ct.payFilled(ids.length));
  };
  const save = async () => {
    setBusy(true); setErr(null);
    try {
      const rows = Object.entries(edit).map(([employeeId, t]) => ({ employeeId, ...t }));
      if (rows.length) await api.put(`${F}/timesheets/${month}`, { rows });
      qc.invalidateQueries({ queryKey: ['fin', 'timesheets'] });
      toast(f.done);
      onClose();
    } catch (e) { setErr(e); } finally { setBusy(false); }
  };
  const cols: [keyof Timesheet, string][] = [['regularHours', f.hRegular], ['overtimeHours', f.hOvertime], ['lateMinutes', f.hLateMin],
    ['absentDays', f.hAbsent], ['otherAdditions', f.hAdd], ['otherDeductions', f.hDeduct]];
  return (
    <Modal title={f.hoursTitle(month)} onClose={onClose} size="lg" footer={<><button className="btn" onClick={onClose}>{f.cancel}</button><button className="btn btn-primary" disabled={busy || !Object.keys(edit).length} onClick={save}>{f.save}</button></>}>
      {emps.isLoading || sheets.isLoading ? <Skeleton lines={4} /> : (
        <div className="stack">
          {clocked.length > 0 && (
            <div className="row-actions">
              <button className="btn" onClick={fillClocked}><Clock size={16} />{ct.payFill}</button>
              <span className="muted small">{pasteMsg}{clocked.some((c) => c.own) && ` ${ct.payOwn}`}</span>
            </div>
          )}
          <details className="fin-paste">
            <summary>{f.paste}</summary>
            <p className="muted small">{f.pasteHint}</p>
            <textarea rows={4} value={paste} onChange={(e) => setPaste(e.target.value)} />
            <div className="row-actions"><button className="btn btn-sm" onClick={applyPaste} disabled={!paste.trim()}>{f.pasteApply}</button><span className="muted small">{pasteMsg}</span></div>
          </details>
          <p className="muted small">{w.noFine}</p>
          <div className="table-wrap">
            <table className="table fin-hours">
              <thead><tr><th>{f.colName}</th>{clocked.length > 0 && <th className="num">{ct.payCol}</th>}{cols.map(([, l]) => <th key={l} className="num">{l}</th>)}</tr></thead>
              <tbody>
                {people.map((e) => (
                  <tr key={e.id} className={edit[e.id] ? 'fin-edited' : ''}>
                    <td><b>{e.name}</b></td>
                    {clocked.length > 0 && <td className="num">{clockOf(e.id)?.hours ?? ''}{!!clockOf(e.id)?.waiting && <div className="muted small">{ct.payWaiting(clockOf(e.id)!.waiting)}</div>}</td>}
                    {cols.map(([k, l]) => (
                      <td key={k} className="num"><input type="number" min={0} step="any" value={String(value(e.id)[k] ?? 0)} onChange={(ev) => set(e.id, k, ev.target.value)} aria-label={`${e.name}: ${l}`} /></td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {!!err && <ErrorBox error={err} />}
        </div>
      )}
    </Modal>
  );
}

/** How one person's pay was worked out. */
function LineModal({ line: l, contracts, onClose }: { line: PayLine; contracts: RunAnswer['contracts']; onClose: () => void }) {
  const f = useFin();
  const w = useMoney();
  const cur = l.currency;
  const row = (label: string, v: number, neg = false) => (v ? <tr><td>{label}</td><td className={`num ${neg ? 'fin-neg' : ''}`}>{neg ? '−' : ''}{fmt(Math.abs(v), cur)}</td></tr> : null);
  const teamName = (id: string) => TEAMS.find((t) => t.id === id)?.name.mn || id;
  return (
    <Modal title={`${l.name} · ${f.breakdown}`} onClose={onClose} size="lg">
      <div className="stack">
        {l.warnings.length > 0 && <Callout tone="warning">{l.warnings.map((w) => f.warn[w] || w).join(' · ')}</Callout>}
        <table className="table fin-break">
          <tbody>
            {row(`${f.colBase} (${l.timesheet.regularHours} × ${fmt(l.rule?.hourlyWage || 0)}${l.rule?.monthlyBase ? ` + ${fmt(l.rule.monthlyBase)}` : ''})`, l.base)}
            {row(`${f.colOvertime} (${l.timesheet.overtimeHours} × ${fmt(l.hourlyRate || l.rule?.hourlyWage || 0)} × ${l.overtimeRate || l.rule?.overtimeMultiplier || 1})`, l.overtime)}
            {row(f.colBonus, l.bonus)}
            {row(f.colReversal, l.reversal, true)}
            {row(f.hAdd, l.additions)}
            {row(`${w.missed(l.missedHours || 0)} (${w.perHour(fmt(l.hourlyRate || 0, cur))})`, l.missedPay || 0, true)}
            {row(`${f.hLateMin} (${l.timesheet.lateMinutes}) / ${f.hLateCount} (${l.timesheet.lateCount})`, l.latePenalty, true)}
            {row(`${f.hAbsent} (${l.timesheet.absentDays})`, l.absencePenalty, true)}
            {row(f.hDeduct, l.otherDeductions, true)}
            {row(f.colCarriedIn, l.carriedIn, true)}
            {row(f.colCarriedOut, l.carriedOut)}
            <tr className="fin-sum"><td>{f.colGross}</td><td className="num">{fmt(l.gross, cur)}</td></tr>
            {l.deductions.map((d) => row(d.name, d.amount, true))}
            <tr className="fin-sum"><td>{f.colNet}</td><td className="num">{fmt(l.net, cur)}</td></tr>
          </tbody>
        </table>

        {l.bonusParts.map((p) => {
          let prev: number | null = null;
          return (
            <div key={p.partId} className="fin-part">
              <h3 className="fin-h3">{f.bonusFor(p.label || (p.basis === 'own' ? f.ownStudents : f.teamStudents(p.teams.map(teamName).join(', '))))}</h3>
              <p className="muted small">{p.students} {f.students} · {f.quota} {p.quota}</p>
              <table className="table">
                <tbody>
                  {p.tiers.map((t, i) => {
                    const label = f.tierRow(t.upToPct, prev);
                    prev = t.upToPct;
                    return <tr key={i}><td>{label}</td><td className="num">{t.students} × {fmt(t.amount)}</td><td className="num">{fmt(t.subtotal, cur)}</td></tr>;
                  })}
                </tbody>
              </table>
              {p.contractIds.length > 0 && (
                <details><summary>{f.contractsTitle} ({p.contractIds.length})</summary>
                  <ul className="fin-list">{p.contractIds.map((id) => <li key={id}>{contracts[id]?.title || `#${id}`} <span className="muted small">{contracts[id]?.signedAt && branchDay(cur === 'KRW' ? 'kr' : 'mn', contracts[id].signedAt)}</span></li>)}</ul>
                </details>
              )}
            </div>
          );
        })}

        {l.reversals.length > 0 && (
          <div className="fin-part">
            <h3 className="fin-h3">{f.reversalTitle}</h3>
            {l.reversals.map((r) => (
              <div key={r.month + r.partId} className="stack-sm">
                <p>{f.reversalText(r.month, r.paidFor, r.stillValid)} <b className="fin-neg">{fmt(r.amount, cur)}</b></p>
                <ul className="fin-list">{r.cancelled.map((id) => <li key={id}>{contracts[id]?.title || `#${id}`} <span className="muted small">{contracts[id]?.cancelledAt && branchDay(cur === 'KRW' ? 'kr' : 'mn', contracts[id].cancelledAt!)}</span></li>)}</ul>
              </div>
            ))}
          </div>
        )}
      </div>
    </Modal>
  );
}
