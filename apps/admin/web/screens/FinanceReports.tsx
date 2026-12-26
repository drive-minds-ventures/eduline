// Тайлан: pick a report, a period (and in Advanced, a team and source), look at the totals, download Excel.
import { useExport } from '../exports';
import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Download, FileSpreadsheet } from 'lucide-react';
import { api, qs } from '../api';
import { Callout, Card, ErrorBox, Segmented, Skeleton, useMode } from '../components/ui';
import { useT } from '../i18n';
import { useFin, catLabel } from '../financeText';
import { F, addMonths, branchDay, fmt, monthEnd, monthOf, monthStart, type BudgetRequest, type ContractRow, type FinMe, type MediationLine, type ReportRow, type RunAnswer, type Summary } from '../finance';
import { money as won, useMoney } from '../moneyText';
import { TEAMS } from '../../shared/teams';
import { CashReport } from './FinancePayments';
import { MonthCloses } from './FinanceCloses';

type Kind = 'ie' | 'cash' | 'pl' | 'payroll' | 'budget' | 'bonus';
type Period = 'this' | 'last' | 'quarter' | 'year' | 'custom';

function rangeOf(p: Period, from: string, to: string): [string, string] {
  const m = monthOf();
  const y = m.slice(0, 4);
  switch (p) {
    case 'this': return [monthStart(m), monthEnd(m)];
    case 'last': { const l = addMonths(m, -1); return [monthStart(l), monthEnd(l)]; }
    case 'quarter': { const q0 = Math.floor((Number(m.slice(5)) - 1) / 3) * 3 + 1; const s = `${y}-${String(q0).padStart(2, '0')}`; return [monthStart(s), monthEnd(addMonths(s, 2))]; }
    case 'year': return [`${y}-01-01`, `${y}-12-31`];
    default: return [from, to];
  }
}

export function ReportsTab({ me }: { me: FinMe }) {
  const f = useFin();
  const { lang } = useT();
  const advanced = useMode().mode === 'advanced';
  const [kind, setKind] = useState<Kind>('ie');
  const [period, setPeriod] = useState<Period>('last');
  const [cFrom, setCFrom] = useState(monthStart(addMonths(monthOf(), -1)));
  const [cTo, setCTo] = useState(monthEnd(monthOf()));
  const [branch, setBranch] = useState(me.branches.length === 1 ? me.branches[0] : '');
  const [team, setTeam] = useState('');
  const [source, setSource] = useState('');
  const [from, to] = rangeOf(period, cFrom, cTo);
  const teamName = (id: string) => TEAMS.find((t) => t.id === id)?.name[lang] || id;
  const kinds: { k: Kind; title: string; hint: string }[] = [
    { k: 'ie', title: f.rep.ie, hint: f.rep.ieHint }, { k: 'cash', title: f.rep.cash, hint: f.rep.cashHint }, { k: 'pl', title: f.rep.pl, hint: f.rep.plHint },
    { k: 'payroll', title: f.rep.payroll, hint: f.rep.payrollHint }, { k: 'budget', title: f.rep.budget, hint: f.rep.budgetHint },
    { k: 'bonus', title: f.rep.bonus, hint: f.rep.bonusHint },
  ];
  const subtitle = `${from} – ${to}${branch ? ` · ${f.branch[branch]}` : ''}${team ? ` · ${teamName(team)}` : ''}`;

  return (
    <div className="stack-lg">
      <div>
        <p className="form-label">{f.reportPick}</p>
        <div className="fin-tiles">
          {kinds.map((x) => (
            <button key={x.k} className={`fin-tile ${kind === x.k ? 'on' : ''}`} onClick={() => setKind(x.k)} aria-pressed={kind === x.k}>
              <FileSpreadsheet size={20} /><b>{x.title}</b><small>{x.hint}</small>
            </button>
          ))}
        </div>
      </div>
      <div className="row-actions">
        <Segmented value={period} onChange={setPeriod} options={[
          { value: 'this', label: f.pThisMonth }, { value: 'last', label: f.pLastMonth }, { value: 'quarter', label: f.pQuarter }, { value: 'year', label: f.pYear }, { value: 'custom', label: f.pCustom },
        ]} />
        {period === 'custom' && <><input type="date" value={cFrom} onChange={(e) => setCFrom(e.target.value)} aria-label={f.period} /><input type="date" value={cTo} onChange={(e) => setCTo(e.target.value)} aria-label={f.period} /></>}
        {me.branches.length > 1 && (
          <select value={branch} onChange={(e) => setBranch(e.target.value)} aria-label={f.colBranch}>
            <option value="">{f.allBranches}</option>{me.branches.map((b) => <option key={b} value={b}>{f.branch[b]}</option>)}</select>
        )}
        {advanced && (kind === 'ie' || kind === 'pl' || kind === 'bonus') && (
          <select value={team} onChange={(e) => setTeam(e.target.value)} aria-label={f.fTeam}>
            <option value="">{f.allTeams}</option>{TEAMS.filter((t) => t.workspace === 'consultant').map((t) => <option key={t.id} value={t.id}>{t.name[lang]}</option>)}</select>
        )}
        {advanced && (kind === 'ie' || kind === 'pl') && (
          <select value={source} onChange={(e) => setSource(e.target.value)} aria-label={f.colSource}>
            <option value="">{f.colSource}: {f.filterAll}</option>{Object.entries(f.source).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select>
        )}
      </div>
      {(kind === 'ie' || kind === 'pl') && <IncomeExpense kind={kind} from={from} to={to} branch={branch} team={team} source={source} subtitle={subtitle} />}
      {kind === 'cash' && <CashReport me={me} from={from} to={to} branch={branch} subtitle={subtitle} />}
      {kind === 'payroll' && <PayrollReport me={me} from={from} to={to} branch={branch} subtitle={subtitle} />}
      {kind === 'budget' && <BudgetReport from={from} to={to} branch={branch} subtitle={subtitle} />}
      {kind === 'bonus' && <ContractsReport from={from} to={to} branch={branch} team={team} subtitle={subtitle} />}
      {kind === 'pl' && <Callout tone="info">{f.balanceNote}</Callout>}
      <MonthCloses />
    </div>
  );
}

function DownloadBar({ count, onDownload }: { count: number; onDownload: () => void }) {
  const f = useFin();
  const { allowed } = useExport(true);
  return (
    <div className="row-actions">
      <span className="muted">{count} {f.rows}</span><span className="grow" />
      <button className="btn btn-primary btn-lg" disabled={!allowed || !count} onClick={onDownload}><Download size={18} />{f.download}</button>
    </div>
  );
}

function IncomeExpense({ kind, from, to, branch, team, source, subtitle }: { kind: 'ie' | 'pl'; from: string; to: string; branch: string; team: string; source: string; subtitle: string }) {
  const f = useFin();
  const { save } = useExport(true);
  const q = useQuery({
    queryKey: ['fin', 'ie', from, to, branch, team],
    queryFn: () => api.get<{ rows: ReportRow[]; summary: Summary[]; mediation: MediationLine[]; vatPct: number }>(`${F}/reports/income-expense?${qs({ from, to, branch, team })}`),
  });
  const rows = useMemo(() => (q.data?.rows || []).filter((r) => !source || r.source === source), [q.data, source]);
  // Summary by month × direction × category × currency (the cash summary).
  const pl = useMemo(() => {
    const by = new Map<string, { month: string; direction: string; category: string; currency: string; amount: number }>();
    for (const r of rows) {
      const k = `${r.date.slice(0, 7)}|${r.direction}|${r.category}|${r.currency}`;
      const x = by.get(k) || { month: r.date.slice(0, 7), direction: r.direction, category: r.category, currency: r.currency, amount: 0 };
      x.amount += r.amount;
      by.set(k, x);
    }
    return [...by.values()].sort((a, b) => a.month.localeCompare(b.month) || b.direction.localeCompare(a.direction) || a.category.localeCompare(b.category));
  }, [rows]);
  const totals = useMemo(() => {
    const by: Record<string, { income: number; expense: number }> = {};
    for (const r of rows) { by[r.currency] ||= { income: 0, expense: 0 }; by[r.currency][r.direction] += r.amount; }
    return by;
  }, [rows]);
  if (q.isLoading) return <Skeleton lines={4} />;
  if (q.error) return <ErrorBox error={q.error} />;
  const dir = (d: string) => (d === 'income' ? f.income : f.expense);
  const download = () => {
    if (kind === 'ie') {
      save(`income-expense-${from}-${to}`, f.rep.ie, subtitle, [
        [f.colDate, f.colBranch, f.fTeam, f.colDirection, f.colCategory, f.colDesc, f.colAmount, f.colCurrency, f.colSource, 'Ref'],
        ...rows.map((r) => [r.date, f.branch[r.branch], r.team, dir(r.direction), catLabel(f, r.category), r.description, r.direction === 'expense' ? -r.amount : r.amount, r.currency, f.source[r.source], r.ref]),
      ]);
    } else {
      save(`summary-${from}-${to}`, f.rep.pl, subtitle, [
        [f.month, f.colDirection, f.colCategory, f.colAmount, f.colCurrency],
        ...pl.map((x) => [x.month, dir(x.direction), catLabel(f, x.category), x.direction === 'expense' ? -x.amount : x.amount, x.currency]),
        ...Object.entries(totals).flatMap(([c, t]) => [[f.total, f.income, '', t.income, c], [f.total, f.expense, '', -t.expense, c], [f.total, f.net, '', t.income - t.expense, c]]),
      ]);
    }
  };
  return (
    <div className="stack">
      <div className="stats stats-3">
        {Object.entries(totals).map(([c, t]) => (
          <div key={c} className="stat"><div className="stat-top"><span className="stat-label">{f.net} · {c}</span></div>
            <div className={`stat-value ${t.income - t.expense < 0 ? 'fin-neg' : ''}`}>{fmt(t.income - t.expense, c)}</div>
            <div className="stat-hint">{f.income} {fmt(t.income, c)} · {f.expense} {fmt(t.expense, c)}</div></div>
        ))}
      </div>
      <DownloadBar count={kind === 'ie' ? rows.length : pl.length} onDownload={download} />
      <Card flush>
        <div className="table-wrap fin-scroll">
          {kind === 'ie' ? (
            <table className="table">
              <thead><tr><th>{f.colDate}</th><th>{f.colCategory}</th><th>{f.colDesc}</th><th>{f.colSource}</th><th className="num">{f.colAmount}</th></tr></thead>
              <tbody>{rows.slice(0, 300).map((r, i) => (
                <tr key={i}><td>{r.date}</td><td>{catLabel(f, r.category)}</td><td>{r.description}</td><td className="muted small">{f.source[r.source]}</td>
                  <td className={`num ${r.direction === 'expense' ? 'fin-neg' : ''}`}>{r.direction === 'expense' ? '−' : ''}{fmt(r.amount, r.currency)}</td></tr>
              ))}</tbody>
            </table>
          ) : (
            <table className="table">
              <thead><tr><th>{f.month}</th><th>{f.colDirection}</th><th>{f.colCategory}</th><th className="num">{f.colAmount}</th></tr></thead>
              <tbody>{pl.map((x, i) => (
                <tr key={i}><td>{x.month}</td><td>{dir(x.direction)}</td><td>{catLabel(f, x.category)}</td>
                  <td className={`num ${x.direction === 'expense' ? 'fin-neg' : ''}`}>{x.direction === 'expense' ? '−' : ''}{fmt(x.amount, x.currency)}</td></tr>
              ))}</tbody>
            </table>
          )}
        </div>
      </Card>
      {!source && q.data!.mediation.length > 0 && <Mediation lines={q.data!.mediation} vatPct={q.data!.vatPct} file={`mediation-${from}-${to}`} subtitle={subtitle} />}
    </div>
  );
}

/** Mediation fees on their own: agreed and received side by side, with and without VAT. */
function Mediation({ lines, vatPct, file, subtitle }: { lines: MediationLine[]; vatPct: number; file: string; subtitle: string }) {
  const { save } = useExport(true);
  const f = useFin();
  const w = useMoney();
  const { lang } = useT();
  const team = (id: string) => TEAMS.find((t) => t.id === id)?.name[lang] || id;
  const when = { signed: w.medSigned, received: w.medReceived };
  const sums = (['signed', 'received'] as const).flatMap((k) => [...new Set(lines.map((l) => l.currency))].map((c) => {
    const of = lines.filter((l) => l.when === k && l.currency === c);
    return { k, c, n: of.length, amount: of.reduce((s, l) => s + l.amount, 0), net: of.reduce((s, l) => s + l.netOfVat, 0) };
  }));
  return (
    <Card title={w.medTitle} actions={<button className="btn btn-sm" onClick={() => save(file, w.medTitle, subtitle, [
      [w.when, f.colDate, f.fTeam, f.cStudent, 'Bitrix24', w.withVat, w.netOfVat, f.colCurrency],
      ...lines.map((l) => [when[l.when], l.date, team(l.team), l.name, l.dealId, l.amount, l.netOfVat, l.currency])])}><Download size={14} />{w.medSheet}</button>}>
      <div className="stack">
        <p className="muted small">{w.medHint}</p>
        <table className="table">
          <thead><tr><th>{w.when}</th><th className="num">{f.rows}</th><th className="num">{w.withVat}</th><th className="num">{w.netOfVat} ({vatPct}%)</th></tr></thead>
          <tbody>{sums.map((s) => <tr key={s.k + s.c}><td>{when[s.k]}</td><td className="num">{s.n}</td><td className="num"><b>{won(s.amount, s.c)}</b></td><td className="num">{won(s.net, s.c)}</td></tr>)}</tbody>
        </table>
        <details><summary>{f.rep.ie}</summary>
          <div className="table-wrap fin-scroll"><table className="table">
            <thead><tr><th>{f.colDate}</th><th>{w.when}</th><th>{f.cStudent}</th><th>{f.fTeam}</th><th className="num">{w.withVat}</th><th className="num">{w.netOfVat}</th></tr></thead>
            <tbody>{lines.map((l, i) => <tr key={i}><td>{l.date}</td><td>{when[l.when]}</td><td>{l.name}</td><td>{team(l.team)}</td><td className="num">{won(l.amount, l.currency)}</td><td className="num">{won(l.netOfVat, l.currency)}</td></tr>)}</tbody>
          </table></div>
        </details>
      </div>
    </Card>
  );
}

const monthsBetween = (from: string, to: string) => {
  const out: string[] = [];
  for (let m = from.slice(0, 7); m <= to.slice(0, 7) && out.length < 36; m = addMonths(m, 1)) out.push(m);
  return out;
};

function PayrollReport({ me, from, to, branch, subtitle }: { me: FinMe; from: string; to: string; branch: string; subtitle: string }) {
  const f = useFin();
  const { save } = useExport(true);
  const branches = branch ? [branch] : me.branches;
  const months = monthsBetween(from, to);
  const q = useQuery({
    queryKey: ['fin', 'payroll-report', branches.join(), months.join()],
    queryFn: async () => (await Promise.all(branches.flatMap((b) => months.map((m) => api.get<RunAnswer>(`${F}/payroll/${b}/${m}`))))).map((r) => r.run),
  });
  if (q.isLoading) return <Skeleton lines={4} />;
  if (q.error) return <ErrorBox error={q.error} />;
  const runs = (q.data || []).filter((r) => r.status === 'approved' || r.status === 'paid');
  const deds = [...new Set(runs.flatMap((r) => r.lines.flatMap((l) => l.deductions.map((d) => d.name))))];
  const rows = runs.flatMap((r) => r.lines.map((l) => [r.month, f.branch[r.branch], l.name, l.position, l.timesheet.regularHours, l.timesheet.overtimeHours, l.base, l.overtime, l.bonus,
    l.reversal, l.additions, (l.missedPay || 0) + l.latePenalty + l.absencePenalty + l.otherDeductions, l.carriedIn || 0, l.gross, ...deds.map((n) => l.deductions.find((d) => d.name === n)?.amount ?? 0), l.net, l.carriedOut || 0, l.currency]));
  return (
    <div className="stack">
      <DownloadBar count={rows.length} onDownload={() => save(`payroll-${from}-${to}`, f.rep.payroll, subtitle, [
        [f.month, f.colBranch, f.colName, f.pPosition, f.hRegular, f.hOvertime, f.colBase, f.colOvertime, f.colBonus, f.colReversal, f.hAdd, f.colPenalty, f.colCarriedIn, f.colGross, ...deds, f.colNet, f.colCarriedOut, f.colCurrency],
        ...rows,
      ])} />
      <Card flush>
        <table className="table">
          <thead><tr><th>{f.month}</th><th>{f.colBranch}</th><th>{f.colStatus}</th><th className="num">{f.people}</th><th className="num">{f.colNet}</th></tr></thead>
          <tbody>{(q.data || []).filter((r) => r.status !== 'none').map((r) => (
            <tr key={r.branch + r.month}><td>{r.month}</td><td>{f.branch[r.branch]}</td><td>{f.runStatus[r.status]}</td><td className="num">{r.lines.length}</td>
              <td className="num">{r.totals.map((t) => fmt(t.net, t.currency)).join(' · ')}</td></tr>
          ))}</tbody>
        </table>
      </Card>
    </div>
  );
}

function BudgetReport({ from, to, branch, subtitle }: { from: string; to: string; branch: string; subtitle: string }) {
  const f = useFin();
  const { save } = useExport(true);
  const q = useQuery({
    queryKey: ['fin', 'budget-report', from, to, branch],
    queryFn: () => api.get<{ requests: BudgetRequest[] }>(`${F}/budget?${qs({ from, to, branch })}`).then((r) => r.requests),
  });
  if (q.isLoading) return <Skeleton lines={4} />;
  if (q.error) return <ErrorBox error={q.error} />;
  const rows = q.data || [];
  return (
    <div className="stack">
      <DownloadBar count={rows.length} onDownload={() => save(`budget-requests-${from}-${to}`, f.rep.budget, subtitle, [
        ['#', f.colDate, f.colBranch, f.fTeam, f.colCategory, f.colTitle, f.fVendor, f.colAmount, f.colCurrency, f.colStatus, f.colWho, f.paidAmount, f.paidOn],
        ...rows.map((b) => [b.id, branchDay(b.branch, b.createdAt), f.branch[b.branch], b.team, catLabel(f, b.category), b.title, b.vendor, b.amount, b.currency, f.status[b.status], b.requesterName, b.paidAmount ?? '', b.paidOn ?? '']),
      ])} />
      <Card flush>
        <table className="table">
          <thead><tr><th>{f.colDate}</th><th>{f.colTitle}</th><th>{f.colStatus}</th><th className="num">{f.colAmount}</th></tr></thead>
          <tbody>{rows.slice(0, 200).map((b) => <tr key={b.id}><td>{branchDay(b.branch, b.createdAt)}</td><td>{b.title}</td><td>{f.status[b.status]}</td><td className="num">{fmt(b.amount, b.currency)}</td></tr>)}</tbody>
        </table>
      </Card>
    </div>
  );
}

function ContractsReport({ from, to, branch, team, subtitle }: { from: string; to: string; branch: string; team: string; subtitle: string }) {
  const f = useFin();
  const { save } = useExport(true);
  const q = useQuery({
    queryKey: ['fin', 'contracts-report', from, to, team],
    queryFn: () => api.get<{ contracts: ContractRow[] }>(`${F}/contracts?${qs({ from, to, team })}`).then((r) => r.contracts),
  });
  if (q.isLoading) return <Skeleton lines={4} />;
  if (q.error) return <ErrorBox error={q.error} />;
  const rows = (q.data || []).filter((c) => !branch || c.branch === branch);
  const byPerson = new Map<string, { signed: number; cancelled: number }>();
  for (const c of rows) {
    const k = c.creditedName || f.cNobody;
    const x = byPerson.get(k) || { signed: 0, cancelled: 0 };
    const signed = branchDay(c.branch, c.signedAt), cancelled = c.cancelledAt && branchDay(c.branch, c.cancelledAt);
    if (signed >= from && signed <= to) x.signed++;
    if (cancelled && cancelled >= from && cancelled <= to) x.cancelled++;
    byPerson.set(k, x);
  }
  return (
    <div className="stack">
      <DownloadBar count={rows.length} onDownload={() => save(`contracts-${from}-${to}`, f.rep.bonus, subtitle, [
        [f.cStudent, 'Bitrix24', f.fTeam, f.cCredited, f.cSigned, f.cCancelled, f.cReason, f.cExcluded, f.colAmount, f.colCurrency],
        ...rows.map((c) => [c.title, c.bitrixDealId ?? '', c.team, c.creditedName, branchDay(c.branch, c.signedAt), c.cancelledAt ? branchDay(c.branch, c.cancelledAt) : '', c.cancelReason, c.excluded ? '✓' : '', c.amount, c.currency]),
      ])} />
      <Card flush>
        <table className="table">
          <thead><tr><th>{f.cCredited}</th><th className="num">{f.cSigned}</th><th className="num">{f.cCancelled}</th></tr></thead>
          <tbody>{[...byPerson.entries()].sort((a, b) => b[1].signed - a[1].signed).map(([k, v]) => <tr key={k}><td>{k}</td><td className="num">{v.signed}</td><td className="num">{v.cancelled || ''}</td></tr>)}</tbody>
        </table>
      </Card>
    </div>
  );
}
