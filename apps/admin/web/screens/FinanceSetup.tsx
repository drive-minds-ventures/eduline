// The accountant's setup: people and their pay and bonus rules (each change is a new version from a month on),
// the contracts bonuses count (from Bitrix24), the hand-kept income and expenses, and (admins) who approves what.
import { useEffect, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Ban, Plus, RefreshCw, Trash2, UserPlus, Users, X } from 'lucide-react';
import { api, qs } from '../api';
import { Badge, Callout, Card, EmptyState, ErrorBox, Modal, Segmented, Skeleton, useMode, useToast } from '../components/ui';
import { useT } from '../i18n';
import { useFin, catLabel } from '../financeText';
import {
  F, branchToday, PLAN_PRESETS, addMonths, blankRule, branchCurrency, fmt, monthEnd, monthOf, monthStart, tierExample, useEmployees, usePeople,
  type BonusPart, type BonusPlan, type Branch, type ContractRow, type Currency, type Employee, type FinMe, type FinSettings,
  type LedgerRow, type PayRule, type PlanVersion, type RuleVersion,
} from '../finance';
import { TEAMS } from '../../shared/teams';
import { useOrgSetting, useOrgSettings } from '../rules';
import { useMoney } from '../moneyText';
import { ratesFor, type TaxRates } from '../rules/money';
import { RuleButton } from '../components/RuleButton';
import { AwaySwitch } from '../components/RefundPanel';
import { BranchPicker, MonthPicker } from './FinancePayroll';

const CONSULTANT_TEAMS = TEAMS.filter((t) => t.workspace === 'consultant' && t.id !== 'cc');

function useSave() {
  const qc = useQueryClient();
  const toast = useToast();
  const f = useFin();
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const run = async (fn: () => Promise<unknown>, msg = f.done) => {
    setBusy(true); setErr(null);
    try { await fn(); qc.invalidateQueries({ queryKey: ['fin'] }); toast(msg); return true; } catch (e) { setErr(e); return false; } finally { setBusy(false); }
  };
  return { busy, err, run };
}

/* ───────────── People ───────────── */

/** "2,000,000 ₮ сард" for a monthly salary, "11,000 ₩ цагт" for an hourly wage, both when they have both. */
function usePayText() {
  const w = useMoney();
  return (r: PayRule) => [
    r.monthlyBase > 0 && w.perMonth(fmt(r.monthlyBase, r.currency)),
    (r.hourlyWage > 0 || !r.monthlyBase) && w.perHour(fmt(r.hourlyWage, r.currency)),
  ].filter(Boolean).join(' + ');
}

export function PeopleTab({ me }: { me: FinMe }) {
  const f = useFin();
  const books = me.access.admin || me.access.accountant.length > 0;
  const [branch, setBranch] = useState<Branch>(me.branches.includes(me.access.branch) ? me.access.branch : me.branches[0]);
  const emps = useEmployees(branch);
  const [open, setOpen] = useState<Employee | null>(null);
  const [adding, setAdding] = useState(false);
  const s = useSave();
  const [showOld, setShowOld] = useState(false);
  const payText = usePayText();
  const list = (emps.data || []).filter((e) => showOld || e.active);
  return (
    <div className="stack">
      <div className="row-actions">
        <BranchPicker me={me} branch={branch} setBranch={setBranch} />
        <label className="check small"><input type="checkbox" checked={showOld} onChange={(e) => setShowOld(e.target.checked)} />{f.pActive} ✕</label>
        <span className="grow" />
        {books && <button className="btn" disabled={s.busy} onClick={() => s.run(async () => { const r = await api.post<{ added: number }>(`${F}/employees/import-staff`, {}); return r; })}><Users size={16} />{f.importStaff}</button>}
        {books && <button className="btn btn-primary" onClick={() => setAdding(true)}><UserPlus size={16} />{f.addPerson}</button>}
      </div>
      {!!s.err && <ErrorBox error={s.err} />}
      <Card flush>
        {emps.isLoading ? <div className="card-note"><Skeleton lines={4} /></div> : list.length === 0 ? <EmptyState title={f.noPeople} /> : (
          <table className="table table-click">
            <thead><tr><th>{f.pName}</th><th>{f.pPosition}</th><th className="num">{f.ruleTab}</th><th>{f.plan}</th></tr></thead>
            <tbody>
              {list.map((e) => (
                <tr key={e.id} onClick={() => setOpen(e)} className={e.active ? '' : 'muted'}>
                  <td><button type="button" className="link-btn" onClick={(ev) => { ev.stopPropagation(); setOpen(e); }}><b>{e.name}</b></button>{!e.active && <Badge>{f.pActive} ✕</Badge>}</td>
                  <td>{e.position}</td>
                  <td className="num">{e.rule ? payText(e.rule.rule) : <span className="muted">{f.notSet}</span>}</td>
                  <td>{e.plan ? <PlanSummary plan={e.plan.plan} /> : <span className="muted">{f.notSet}</span>}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
      {open && <PersonModal me={me} emp={open} onClose={() => setOpen(null)} />}
      {adding && <AddPerson branch={branch} onClose={() => setAdding(false)} />}
    </div>
  );
}

function PlanSummary({ plan }: { plan: BonusPlan }) {
  return (
    <span className="small">
      {plan.parts.map((p) => `${p.quota ? `${p.quota}: ` : ''}${p.tiers.map((t) => fmt(t.amount)).join(' → ')}`).join(' · ')} {plan.currency && <span className="muted">{plan.currency}</span>}
    </span>
  );
}

function AddPerson({ branch, onClose }: { branch: Branch; onClose: () => void }) {
  const f = useFin();
  const s = useSave();
  const [x, setX] = useState({ name: '', position: '', branch, bitrixUserId: '' });
  return (
    <Modal title={f.addPerson} onClose={onClose} size="sm" footer={<><button className="btn" onClick={onClose}>{f.cancel}</button>
      <button className="btn btn-primary" disabled={s.busy || !x.name.trim()} onClick={async () => {
        if (await s.run(() => api.post(`${F}/employees`, { name: x.name, position: x.position, branch: x.branch, bitrixUserId: x.bitrixUserId ? Number(x.bitrixUserId) : null }))) onClose();
      }}>{f.save}</button></>}>
      <div className="stack">
        <label className="form-row"><span className="form-label">{f.pName}</span><input autoFocus value={x.name} onChange={(e) => setX({ ...x, name: e.target.value })} /></label>
        <label className="form-row"><span className="form-label">{f.pPosition}</span><input value={x.position} onChange={(e) => setX({ ...x, position: e.target.value })} /></label>
        <label className="form-row"><span className="form-label">{f.pBranch}</span>
          <select value={x.branch} onChange={(e) => setX({ ...x, branch: e.target.value as Branch })}><option value="mn">{f.branch.mn}</option><option value="kr">{f.branch.kr}</option></select></label>
        <label className="form-row"><span className="form-label">{f.pBitrix}</span><input inputMode="numeric" value={x.bitrixUserId} onChange={(e) => setX({ ...x, bitrixUserId: e.target.value.replace(/\D/g, '') })} />
          <span className="muted small">{f.pBitrixHint}</span></label>
        {!!s.err && <ErrorBox error={s.err} />}
      </div>
    </Modal>
  );
}

type PTab = 'rule' | 'plan' | 'quota' | 'info' | 'history';

function PersonModal({ me, emp, onClose }: { me: FinMe; emp: Employee; onClose: () => void }) {
  const f = useFin();
  const advanced = useMode().mode === 'advanced';
  const books = me.access.admin || me.access.accountant.includes(emp.branch);
  const payText = usePayText();
  const [tab, setTab] = useState<PTab>('rule');
  const q = useQuery({
    queryKey: ['fin', 'rules', emp.id],
    queryFn: () => api.get<{ payRules: RuleVersion[]; bonusPlans: PlanVersion[]; quotas: { month: string; partId: string; quota: number }[]; names: Record<string, string> }>(`${F}/employees/${emp.id}/rules`),
  });
  const tabs: PTab[] = ['rule', 'plan', 'quota', 'info', ...(advanced ? ['history' as PTab] : [])];
  const label: Record<PTab, string> = { rule: f.ruleTab, plan: f.planTab, quota: f.quotaTab, info: f.infoTab, history: f.historyTab };
  return (
    <Modal title={emp.name} onClose={onClose} size="lg">
      <div className="stack">
        <div className="tabs" role="tablist">{tabs.map((t) => <button key={t} role="tab" aria-selected={tab === t} onClick={() => setTab(t)}>{label[t]}</button>)}</div>
        {q.isLoading ? <Skeleton lines={4} /> : q.error ? <ErrorBox error={q.error} /> : (
          <>
            {tab === 'rule' && <RuleForm emp={emp} current={q.data!.payRules[0]} readOnly={!books} />}
            {tab === 'plan' && <PlanForm emp={emp} current={q.data!.bonusPlans[0]} readOnly={!books} />}
            {tab === 'quota' && <QuotaForm emp={emp} plan={q.data!.bonusPlans[0]?.plan} quotas={q.data!.quotas} readOnly={!books} />}
            {tab === 'info' && <InfoForm emp={emp} readOnly={!books} onSaved={onClose} />}
            {tab === 'history' && (
              <table className="table">
                <thead><tr><th>{f.from}</th><th /><th>{f.by}</th><th>{f.note}</th></tr></thead>
                <tbody>
                  {[...q.data!.payRules.map((v) => ({ ...v, kind: f.ruleTab, text: payText(v.rule) })),
                    ...q.data!.bonusPlans.map((v) => ({ ...v, kind: f.planTab, text: v.plan.parts.map((p) => p.tiers.map((t) => fmt(t.amount)).join('→')).join(' · ') }))]
                    .sort((a, b) => b.createdAt.localeCompare(a.createdAt))
                    .map((v) => <tr key={v.kind + v.id}><td>{v.effectiveMonth}</td><td><b>{v.kind}</b> {v.text}</td><td>{q.data!.names[v.createdBy] || ''} <span className="muted small">{v.createdAt.slice(0, 10)}</span></td><td>{v.note}</td></tr>)}
                </tbody>
              </table>
            )}
          </>
        )}
      </div>
    </Modal>
  );
}

function EffectiveMonth({ value, onChange }: { value: string; onChange: (m: string) => void }) {
  const f = useFin();
  return (
    <label className="form-row narrow"><span className="form-label">{f.effective}</span>
      <input type="month" value={value} onChange={(e) => e.target.value && onChange(e.target.value)} />
      <span className="muted small">{f.effectiveHint}</span></label>
  );
}

const num = (v: string) => (v === '' ? 0 : Number(v));

function RuleForm(p: { emp: Employee; current?: RuleVersion; readOnly: boolean }) {
  // A new rule starts with the rates from the settings, so wait for them.
  return useOrgSettings().isLoading ? <Skeleton lines={4} /> : <RuleFields {...p} />;
}

function RuleFields({ emp, current, readOnly }: { emp: Employee; current?: RuleVersion; readOnly: boolean }) {
  const f = useFin();
  const w = useMoney();
  const rates = useOrgSetting<TaxRates | null>('bonus.tax_rates', null);
  const companyRate = useOrgSetting('bonus.overtime_rate', 1.5);
  const advanced = useMode().mode === 'advanced';
  const s = useSave();
  const [rule, setRule] = useState<PayRule>(current?.rule || blankRule(branchCurrency(emp.branch), ratesFor(rates, emp.branch, monthOf()) || []));
  const [month, setMonth] = useState(monthOf());
  const [note, setNote] = useState('');
  // A tax-free part or a cap changes someone's pay, so it shows in the simple view too once it is set.
  const showFree = advanced || rule.deductions.some((d) => d.free);
  const showCap = advanced || rule.deductions.some((d) => d.cap);
  const field = (k: keyof PayRule, label: string, hint?: string, step = '1') => (
    <label className="form-row"><span className="form-label">{label}</span>
      <input type="number" min={0} step={step} disabled={readOnly} value={String(rule[k] ?? 0)} onChange={(e) => setRule({ ...rule, [k]: num(e.target.value) })} />
      {hint && <span className="muted small">{hint}</span>}</label>
  );
  return (
    <div className="stack">
      {current && <p className="muted small">{f.from} {current.effectiveMonth}</p>}
      <div className="form-grid">
        {field('hourlyWage', `${f.rHourly} (${rule.currency})`)}
        {field('monthlyBase', `${f.rMonthly} (${rule.currency})`)}
        <label className="form-row"><span className="form-label">{f.rOtMult}</span>
          <input type="number" min={0} max={5} step="0.1" disabled={readOnly} placeholder={String(companyRate)} value={rule.overtimeMultiplier || ''} onChange={(e) => setRule({ ...rule, overtimeMultiplier: num(e.target.value) })} />
          <span className="muted small">{w.companyRate(companyRate)}</span></label>
        {advanced && <label className="form-row"><span className="form-label">{f.fCurrency}</span>
          <select disabled={readOnly} value={rule.currency} onChange={(e) => setRule({ ...rule, currency: e.target.value as Currency })}><option>MNT</option><option>KRW</option><option>USD</option></select></label>}
      </div>
      <p className="muted small">{w.noFine}</p>
      <div className="form-row"><span className="form-label">{f.rDeductions}{rates && !rates[emp.branch].confirmed && <> <Badge tone="warning" title={w.unconfirmedHint}>{w.unconfirmed}</Badge></>}</span>
        <table className="table fin-mini" hidden={!rule.deductions.length}>
          <thead><tr><th>{f.dName}</th><th className="num">{f.dPct}</th><th>{f.dBase}</th>{showFree && <th className="num">{f.dFree}</th>}{showCap && <th className="num">{f.dCap}</th>}<th /></tr></thead>
          <tbody>
            {rule.deductions.map((d, i) => {
              const upd = (p: Partial<typeof d>) => setRule({ ...rule, deductions: rule.deductions.map((x, j) => (j === i ? { ...x, ...p } : x)) });
              return (
                <tr key={i}>
                  <td><input disabled={readOnly} value={d.name} onChange={(e) => upd({ name: e.target.value })} /></td>
                  <td className="num"><input type="number" min={0} max={100} step="0.1" disabled={readOnly} value={d.pct} onChange={(e) => upd({ pct: num(e.target.value) })} /></td>
                  <td><select disabled={readOnly} value={d.base} onChange={(e) => upd({ base: e.target.value as 'gross' | 'remaining' })}><option value="gross">{f.dGross}</option><option value="remaining">{f.dRemaining}</option></select></td>
                  {showFree && <td className="num"><input type="number" min={0} disabled={readOnly} value={d.free ?? 0} onChange={(e) => upd({ free: num(e.target.value) })} aria-label={`${d.name}: ${f.dFree}`} /></td>}
                  {showCap && <td className="num"><input type="number" min={0} disabled={readOnly} value={d.cap} onChange={(e) => upd({ cap: num(e.target.value) })} /></td>}
                  <td>{!readOnly && <button className="icon-btn" onClick={() => setRule({ ...rule, deductions: rule.deductions.filter((_, j) => j !== i) })} aria-label={f.removePart}><Trash2 size={15} /></button>}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
        {!readOnly && <div className="row-actions">{!!ratesFor(rates, emp.branch, month)?.length && <button className="btn btn-sm" onClick={() => setRule({ ...rule, deductions: ratesFor(rates, emp.branch, month)! })}>{f.useMnRates(month)}</button>}<button className="btn btn-sm btn-ghost" onClick={() => setRule({ ...rule, deductions: [...rule.deductions, { name: '', pct: 0, base: 'gross', cap: 0, free: 0 }] })}><Plus size={14} />{f.addDeduction}</button><RuleButton setting="bonus.tax_rates" /></div>}
      </div>
      {!readOnly && (
        <>
          <div className="form-grid">
            <EffectiveMonth value={month} onChange={setMonth} />
            <label className="form-row"><span className="form-label">{f.note}</span><input value={note} onChange={(e) => setNote(e.target.value)} /></label>
          </div>
          {!!s.err && <ErrorBox error={s.err} />}
          <div className="row-actions"><button className="btn btn-primary" disabled={s.busy} onClick={() => s.run(() => api.post(`${F}/employees/${emp.id}/pay-rules`, { effectiveMonth: month, rule, note }), f.ruleSaved)}>{f.saveRule}</button></div>
        </>
      )}
    </div>
  );
}

function PlanForm({ emp, current, readOnly }: { emp: Employee; current?: PlanVersion; readOnly: boolean }) {
  const f = useFin();
  const { lang } = useT();
  const advanced = useMode().mode === 'advanced';
  const s = useSave();
  const cur = branchCurrency(emp.branch);
  const [plan, setPlan] = useState<BonusPlan | null>(current?.plan || null);
  const [month, setMonth] = useState(monthOf());
  const [note, setNote] = useState('');
  const [example, setExample] = useState(12);
  if (!plan) {
    return (
      <div className="stack">
        <p className="form-label">{f.presetTitle}</p>
        <div className="fin-quick">
          <button className="btn btn-lg" disabled={readOnly} onClick={() => setPlan(PLAN_PRESETS.consultant(cur, []))}>{f.presetConsultant}</button>
          <button className="btn btn-lg" disabled={readOnly} onClick={() => setPlan(PLAN_PRESETS.simple(cur, []))}>{f.presetSimple}</button>
          <button className="btn btn-lg" disabled={readOnly} onClick={() => setPlan(PLAN_PRESETS.marketing(cur, emp.teams.filter((t) => CONSULTANT_TEAMS.some((c) => c.id === t))))}>{f.presetMarketing}</button>
        </div>
      </div>
    );
  }
  const setPart = (i: number, p: Partial<BonusPart>) => setPlan({ ...plan, parts: plan.parts.map((x, j) => (j === i ? { ...x, ...p } : x)) });
  return (
    <div className="stack">
      {current && <p className="muted small">{f.from} {current.effectiveMonth}</p>}
      {plan.parts.map((p, i) => {
        const ex = tierExample(p, example);
        let prev: number | null = null;
        return (
          <div key={i} className="fin-part">
            <div className="form-grid">
              <label className="form-row"><span className="form-label">{f.partBasis}</span>
                <select disabled={readOnly} value={p.basis} onChange={(e) => setPart(i, { basis: e.target.value as 'own' | 'teams', teams: e.target.value === 'teams' && !p.teams.length ? [CONSULTANT_TEAMS[0].id] : p.teams })}>
                  <option value="own">{f.basisOwn}</option><option value="teams">{f.basisTeams}</option></select></label>
              <label className="form-row"><span className="form-label">{f.partQuota}</span>
                <input type="number" min={0} disabled={readOnly} value={p.quota} onChange={(e) => setPart(i, { quota: num(e.target.value) })} /></label>
              {advanced && <label className="form-row"><span className="form-label">{f.partLabel}</span><input disabled={readOnly} value={p.label} onChange={(e) => setPart(i, { label: e.target.value })} /></label>}
              {advanced && <label className="form-row"><span className="form-label">{f.partMode}</span>
                <select disabled={readOnly} value={p.mode} onChange={(e) => setPart(i, { mode: e.target.value as 'marginal' | 'flat' })}><option value="marginal">{f.modeMarginal}</option><option value="flat">{f.modeFlat}</option></select></label>}
            </div>
            {(p.basis === 'teams' || advanced) && (
              <div className="form-row"><span className="form-label">{f.partTeams}</span>
                <div className="checks">
                  {CONSULTANT_TEAMS.map((t) => <label key={t.id} className="check"><input type="checkbox" disabled={readOnly} checked={p.teams.includes(t.id)}
                    onChange={(e) => setPart(i, { teams: e.target.checked ? [...p.teams, t.id] : p.teams.filter((x) => x !== t.id) })} />{t.name[lang]}</label>)}
                </div>
              </div>
            )}
            <table className="table fin-mini">
              <thead><tr><th>{f.tierUpTo}</th><th className="num">{f.tierAmount} ({plan.currency})</th><th className="num">{f.example(example)}</th><th /></tr></thead>
              <tbody>
                {p.tiers.map((t, k) => {
                  const last = k === p.tiers.length - 1;
                  const from = prev;
                  prev = t.upToPct;
                  const setTier = (patch: Partial<typeof t>) => setPart(i, { tiers: p.tiers.map((x, j) => (j === k ? { ...x, ...patch } : x)) });
                  return (
                    <tr key={k}>
                      <td>{last ? <span>{f.tierAbove} <span className="muted small">({f.tierRow(null, from)})</span></span>
                        : <span className="fin-inline"><input type="number" min={1} disabled={readOnly} value={t.upToPct ?? ''} onChange={(e) => setTier({ upToPct: num(e.target.value) })} />%</span>}</td>
                      <td className="num"><input type="number" min={0} disabled={readOnly} value={t.amount} onChange={(e) => setTier({ amount: num(e.target.value) })} /></td>
                      <td className="num muted">{ex.per[k]} × {fmt(t.amount)}</td>
                      <td>{!readOnly && p.tiers.length > 1 && <button className="icon-btn" aria-label={f.removePart} onClick={() => {
                        const tiers = p.tiers.filter((_, j) => j !== k);
                        tiers[tiers.length - 1] = { ...tiers[tiers.length - 1], upToPct: null };
                        setPart(i, { tiers });
                      }}><Trash2 size={15} /></button>}</td>
                    </tr>
                  );
                })}
                <tr className="fin-sum"><td colSpan={2} className="num"><span className="fin-inline">{f.example(0).replace(/\d+.*$/, '')}<input type="number" min={0} value={example} onChange={(e) => setExample(num(e.target.value))} /></span></td><td className="num">{fmt(ex.total, plan.currency)}</td><td /></tr>
              </tbody>
            </table>
            {!readOnly && (
              <div className="row-actions">
                <button className="btn btn-sm btn-ghost" onClick={() => {
                  const tiers = p.tiers.slice();
                  const lastCap = tiers.length > 1 ? tiers[tiers.length - 2].upToPct ?? 0 : 0;
                  tiers.splice(tiers.length - 1, 0, { upToPct: lastCap + 20, amount: tiers[tiers.length - 1].amount });
                  setPart(i, { tiers });
                }}><Plus size={14} />{f.addTier}</button>
                {plan.parts.length > 1 && <button className="btn btn-sm btn-ghost" onClick={() => setPlan({ ...plan, parts: plan.parts.filter((_, j) => j !== i) })}><Trash2 size={14} />{f.removePart}</button>}
              </div>
            )}
          </div>
        );
      })}
      {!readOnly && (
        <>
          <div><button className="btn btn-sm" onClick={() => setPlan({ ...plan, parts: [...plan.parts, { ...PLAN_PRESETS.simple(plan.currency, [])!.parts[0], id: `p${Date.now() % 100000}` }] })}><Plus size={14} />{f.addPart}</button></div>
          <div className="form-grid">
            <EffectiveMonth value={month} onChange={setMonth} />
            <label className="form-row"><span className="form-label">{f.note}</span><input value={note} onChange={(e) => setNote(e.target.value)} /></label>
          </div>
          {!!s.err && <ErrorBox error={s.err} />}
          <div className="row-actions"><button className="btn btn-primary" disabled={s.busy} onClick={() => s.run(() => api.post(`${F}/employees/${emp.id}/bonus-plans`, { effectiveMonth: month, plan, note }), f.ruleSaved)}>{f.saveRule}</button></div>
        </>
      )}
    </div>
  );
}

function QuotaForm({ emp, plan, quotas, readOnly }: { emp: Employee; plan?: BonusPlan; quotas: { month: string; partId: string; quota: number }[]; readOnly: boolean }) {
  const f = useFin();
  const s = useSave();
  const [month, setMonth] = useState(monthOf());
  const [vals, setVals] = useState<Record<string, string>>({});
  if (!plan) return <p className="muted">{f.notSet}</p>;
  const current = (partId: string) => vals[`${month}:${partId}`] ?? String(quotas.find((q) => q.month === month && q.partId === partId)?.quota ?? '');
  return (
    <div className="stack">
      <MonthPicker month={month} setMonth={setMonth} />
      <p className="muted small">{f.quotaHint}</p>
      <div className="form-grid">
        {plan.parts.map((p) => (
          <label key={p.id} className="form-row"><span className="form-label">{p.label || (p.basis === 'own' ? f.ownStudents : f.teamStudents(p.teams.join(', ')))} <span className="muted">({f.quota} {p.quota})</span></span>
            <input type="number" min={0} disabled={readOnly} value={current(p.id)} placeholder={String(p.quota)} onChange={(e) => setVals({ ...vals, [`${month}:${p.id}`]: e.target.value })} /></label>
        ))}
      </div>
      {!!s.err && <ErrorBox error={s.err} />}
      {!readOnly && <div className="row-actions"><button className="btn btn-primary" disabled={s.busy} onClick={() => {
        const body: Record<string, number> = {};
        for (const p of plan.parts) { const v = current(p.id); if (v !== '') body[p.id] = Number(v); }
        s.run(() => api.put(`${F}/employees/${emp.id}/quotas/${month}`, body));
      }}>{f.save}</button></div>}
    </div>
  );
}

function InfoForm({ emp, readOnly, onSaved }: { emp: Employee; readOnly: boolean; onSaved: () => void }) {
  const f = useFin();
  const { lang } = useT();
  const s = useSave();
  const people = usePeople(!readOnly);
  const [x, setX] = useState({ name: emp.name, position: emp.position, branch: emp.branch, teams: emp.teams, bitrixUserId: emp.bitrixUserId ? String(emp.bitrixUserId) : '', accountId: emp.accountId || '', active: emp.active });
  return (
    <div className="stack">
      <div className="form-grid">
        <label className="form-row"><span className="form-label">{f.pName}</span><input disabled={readOnly} value={x.name} onChange={(e) => setX({ ...x, name: e.target.value })} /></label>
        <label className="form-row"><span className="form-label">{f.pPosition}</span><input disabled={readOnly} value={x.position} onChange={(e) => setX({ ...x, position: e.target.value })} /></label>
        <label className="form-row"><span className="form-label">{f.pBranch}</span>
          <select disabled={readOnly} value={x.branch} onChange={(e) => setX({ ...x, branch: e.target.value as Branch })}><option value="mn">{f.branch.mn}</option><option value="kr">{f.branch.kr}</option></select></label>
        <label className="form-row"><span className="form-label">{f.pBitrix}</span><input disabled={readOnly} inputMode="numeric" value={x.bitrixUserId} onChange={(e) => setX({ ...x, bitrixUserId: e.target.value.replace(/\D/g, '') })} />
          <span className="muted small">{f.pBitrixHint}</span></label>
        <label className="form-row"><span className="form-label">{f.tabs.people} → login</span>
          <select disabled={readOnly} value={x.accountId} onChange={(e) => setX({ ...x, accountId: e.target.value })}>
            <option value="">-</option>{(people.data || []).map((p) => <option key={p.id} value={p.id}>{p.name} · {p.email}</option>)}</select></label>
        <label className="check"><input type="checkbox" disabled={readOnly} checked={x.active} onChange={(e) => setX({ ...x, active: e.target.checked })} />{f.pActive}</label>
      </div>
      <div className="form-row"><span className="form-label">{f.pTeams}</span>
        <div className="checks">{TEAMS.map((t) => <label key={t.id} className="check"><input type="checkbox" disabled={readOnly} checked={x.teams.includes(t.id)}
          onChange={(e) => setX({ ...x, teams: e.target.checked ? [...x.teams, t.id] : x.teams.filter((y) => y !== t.id) })} />{t.name[lang]}</label>)}</div>
      </div>
      {!!s.err && <ErrorBox error={s.err} />}
      {!readOnly && <div className="row-actions"><button className="btn btn-primary" disabled={s.busy} onClick={async () => {
        if (await s.run(() => api.patch(`${F}/employees/${emp.id}`, { ...x, bitrixUserId: x.bitrixUserId ? Number(x.bitrixUserId) : 0 }))) onSaved();
      }}>{f.save}</button></div>}
    </div>
  );
}

/* ───────────── Contracts ───────────── */

/** A contract's day in its branch's own time; the UTC date can be the day before. */
const branchDay = (c: ContractRow, at: string) => branchToday(c.branch as Branch, new Date(at));

export function ContractsTab({ me }: { me: FinMe }) {
  const f = useFin();
  const w = useMoney();
  const { lang } = useT();
  const toast = useToast();
  const books = me.access.admin || me.access.accountant.length > 0;
  const [month, setMonth] = useState(monthOf());
  const [team, setTeam] = useState('');
  const [search, setSearch] = useState('');
  const [editing, setEditing] = useState<ContractRow | null>(null);
  const [adding, setAdding] = useState(false);
  const s = useSave();
  const [text, setText] = useState('');
  useEffect(() => { const t = setTimeout(() => setText(search.trim()), 300); return () => clearTimeout(t); }, [search]);
  const q = useQuery({
    queryKey: ['fin', 'contracts', month, team, text],
    // A search looks at every month.
    queryFn: () => api.get<{ contracts: ContractRow[]; lastSync: string | null; feed: boolean }>(`${F}/contracts?${qs(text ? { team, q: text } : { from: monthStart(month), to: monthEnd(month), team })}`),
  });
  const teamName = (id: string) => TEAMS.find((t) => t.id === id)?.name[lang] || id;
  return (
    <div className="stack">
      <div className="row-actions"><p className="muted">{f.contractsSub}</p><span className="grow" /><RuleButton setting="bonus.rules" /></div>
      <div className="row-actions">
        {!text && <MonthPicker month={month} setMonth={setMonth} />}
        <select value={team} onChange={(e) => setTeam(e.target.value)} aria-label={f.fTeam}>
          <option value="">{f.allTeams}</option>{CONSULTANT_TEAMS.map((t) => <option key={t.id} value={t.id}>{t.name[lang]}</option>)}</select>
        <input type="search" value={search} onChange={(e) => setSearch(e.target.value)} placeholder={f.cSearch} aria-label={f.cSearch} />
        {text && <span className="muted small">{f.cSearchAll}</span>}
        <span className="grow" />
        {q.data?.lastSync && <span className="muted small">{f.lastSync}: {new Date(q.data.lastSync).toLocaleString()}</span>}
        {books && q.data?.feed && <button className="btn" disabled={s.busy} onClick={() => s.run(async () => {
          const r = await api.post<{ added: number; cancelled: number; pending: number; paid: number; earned: number; lost: number }>(`${F}/contracts/sync`, {});
          toast(f.synced(r.added, r.cancelled, r.pending, r.paid, r.earned, r.lost));
        })}><RefreshCw size={16} />{f.sync}</button>}
        {books && <button className="btn" onClick={() => setAdding(true)}><Plus size={16} />{f.cAdd}</button>}
      </div>
      {!!s.err && <ErrorBox error={s.err} />}
      <Card flush>
        {q.isLoading ? <div className="card-note"><Skeleton lines={4} /></div> : q.error ? <ErrorBox error={q.error} /> : !q.data!.contracts.length ? <EmptyState /> : (
          <table className="table table-click">
            <thead><tr><th>{f.cStudent}</th><th>{f.fTeam}</th><th>{f.cCredited}</th><th>{f.cSigned}</th><th>{f.cCancelled}</th><th className="num">{f.colAmount}</th></tr></thead>
            <tbody>
              {q.data!.contracts.map((c) => (
                <tr key={c.id} onClick={() => books && setEditing(c)} className={c.cancelledAt || c.excluded || c.feePending ? 'muted' : ''}>
                  <td>{books ? <button type="button" className="link-btn" onClick={(e) => { e.stopPropagation(); setEditing(c); }}><b>{c.title}</b></button> : <b>{c.title}</b>}{c.code && <span className="small"> {c.code}</span>}{c.bitrixDealId && <span className="muted small"> #{c.bitrixDealId}</span>}{c.excluded && <Badge tone="neutral">{f.cExcluded}</Badge>}{c.feePending && <Badge tone="warning" title={f.cFeePendingHint}>{f.cFeePending}</Badge>}{(!c.cancelledAt || c.bonusLostAt) ? <BonusBadge c={c} /> : !c.bonusOnCancel && !c.excluded && <Badge tone="neutral">{w.keptOnCancel}</Badge>}</td>
                  <td>{teamName(c.team)}</td>
                  <td>{c.creditedName || <span className="muted">{f.cNobody}</span>}</td>
                  <td>{branchDay(c, c.signedAt)}</td>
                  <td>{c.cancelledAt ? <span title={c.cancelReason}>{branchDay(c, c.cancelledAt)}</span> : ''}</td>
                  <td className="num">{c.amount ? fmt(c.amount, c.currency) : ''}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
      {editing && <ContractModal c={editing} onClose={() => setEditing(null)} />}
      {adding && <AddContract me={me} onClose={() => setAdding(false)} />}
    </div>
  );
}

/** When the bonus isn't simply the signing month's: waiting for the visa, earned with it, or taken back. */
function BonusBadge({ c }: { c: ContractRow }) {
  const f = useFin();
  const w = useMoney();
  if (c.bonusLostAt) return <Badge tone={c.bonusKept ? 'neutral' : 'danger'} title={f.cBonusLostHint(c.bonusLostReason)}>{c.bonusKept ? f.cBonusKept : f.cBonusLost(branchDay(c, c.bonusLostAt))}</Badge>;
  if (c.bonusBasis === 'paid') return <Badge tone={c.bonusAt ? 'success' : 'neutral'}>{c.bonusAt ? w.bonusPaid(branchDay(c, c.bonusAt)) : w.bonusWaitsPaid}</Badge>;
  if (c.bonusBasis !== 'visa') return null;
  return <Badge tone={c.bonusAt ? 'success' : 'neutral'} title={f.cBonusVisaHint}>{c.bonusAt ? f.cBonusVisa(branchDay(c, c.bonusAt)) : f.cBonusWaits}</Badge>;
}

function ContractModal({ c, onClose }: { c: ContractRow; onClose: () => void }) {
  const f = useFin();
  const s = useSave();
  const emps = useEmployees();
  const was = { employeeId: c.employeeId || '', excluded: c.excluded, bonusKept: c.bonusKept, note: c.note, cancelledOn: c.cancelledAt ? branchDay(c, c.cancelledAt) : '', cancelReason: c.cancelReason };
  const [x, setX] = useState(was);
  // Only what changed: the credit and the bonus are settled once the signing month's payroll is approved.
  const changed = Object.fromEntries(Object.entries(x).filter(([k, v]) => v !== was[k as keyof typeof was]));
  return (
    <Modal title={c.title} onClose={onClose} footer={<><button className="btn" onClick={onClose}>{f.cancel}</button>
      <button className="btn btn-primary" disabled={s.busy} onClick={async () => { if (await s.run(() => api.patch(`${F}/contracts/${c.id}`, 'cancelledOn' in changed ? { ...changed, cancelReason: x.cancelReason } : changed))) onClose(); }}>{f.save}</button></>}>
      <div className="stack">
        <label className="form-row"><span className="form-label">{f.cCredited}</span>
          <select value={x.employeeId} onChange={(e) => setX({ ...x, employeeId: e.target.value })}>
            <option value="">{c.employeeId ? f.cNobody : `${c.creditedName || f.cNobody} (Bitrix24)`}</option>
            {(emps.data || []).filter((e) => e.active).map((e) => <option key={e.id} value={e.id}>{e.name}</option>)}</select></label>
        <label className="check"><input type="checkbox" checked={x.excluded} onChange={(e) => setX({ ...x, excluded: e.target.checked })} />{f.cExcluded}</label>
        {c.bonusLostAt && <div className="stack-sm"><p className="small">{f.cBonusLostHint(c.bonusLostReason)}</p>
          <label className="check"><input type="checkbox" checked={x.bonusKept} onChange={(e) => setX({ ...x, bonusKept: e.target.checked })} />{f.cBonusKeep}</label></div>}
        <div className="form-grid">
          <label className="form-row"><span className="form-label">{f.cCancelOn}</span><input type="date" value={x.cancelledOn} onChange={(e) => setX({ ...x, cancelledOn: e.target.value })} /></label>
          <label className="form-row"><span className="form-label">{f.cReason}</span><input value={x.cancelReason} onChange={(e) => setX({ ...x, cancelReason: e.target.value })} /></label>
        </div>
        {x.cancelledOn && <button className="btn btn-sm btn-ghost" onClick={() => setX({ ...x, cancelledOn: '', cancelReason: '' })}><Ban size={14} />{f.cUncancel}</button>}
        <label className="form-row"><span className="form-label">{f.note}</span><input value={x.note} onChange={(e) => setX({ ...x, note: e.target.value })} /></label>
        {!!s.err && <ErrorBox error={s.err} />}
      </div>
    </Modal>
  );
}

function AddContract({ me, onClose }: { me: FinMe; onClose: () => void }) {
  const f = useFin();
  const { lang } = useT();
  const s = useSave();
  const emps = useEmployees();
  const [x, setX] = useState({ team: CONSULTANT_TEAMS[0].id, title: '', employeeId: '', signedOn: branchToday(me.access.branch), amount: '', currency: branchCurrency(me.access.branch) as string });
  return (
    <Modal title={f.cAdd} onClose={onClose} footer={<><button className="btn" onClick={onClose}>{f.cancel}</button>
      <button className="btn btn-primary" disabled={s.busy || !x.title.trim() || !x.employeeId} onClick={async () => {
        if (await s.run(() => api.post(`${F}/contracts`, { ...x, amount: x.amount ? Number(x.amount) : 0 }))) onClose();
      }}>{f.save}</button></>}>
      <div className="form-grid">
        <label className="form-row"><span className="form-label">{f.cStudent}</span><input autoFocus value={x.title} onChange={(e) => setX({ ...x, title: e.target.value })} /></label>
        <label className="form-row"><span className="form-label">{f.fTeam}</span>
          <select value={x.team} onChange={(e) => setX({ ...x, team: e.target.value })}>{CONSULTANT_TEAMS.map((t) => <option key={t.id} value={t.id}>{t.name[lang]}</option>)}</select></label>
        <label className="form-row"><span className="form-label">{f.cCredited}</span>
          <select value={x.employeeId} onChange={(e) => setX({ ...x, employeeId: e.target.value })}><option value="">{f.choose}</option>
            {(emps.data || []).filter((e) => e.active).map((e) => <option key={e.id} value={e.id}>{e.name}</option>)}</select></label>
        <label className="form-row"><span className="form-label">{f.cSignedOn}</span><input type="date" value={x.signedOn} onChange={(e) => setX({ ...x, signedOn: e.target.value })} /></label>
        <label className="form-row"><span className="form-label">{f.colAmount}</span><input type="number" min={0} value={x.amount} onChange={(e) => setX({ ...x, amount: e.target.value })} /></label>
        <label className="form-row"><span className="form-label">{f.fCurrency}</span>
          <select value={x.currency} onChange={(e) => setX({ ...x, currency: e.target.value })}><option>MNT</option><option>KRW</option><option>USD</option></select></label>
      </div>
      {!!s.err && <ErrorBox error={s.err} />}
    </Modal>
  );
}

/* ───────────── Hand-kept income and expenses ───────────── */

export function LedgerTab({ me }: { me: FinMe }) {
  const f = useFin();
  const books = me.access.admin || me.access.accountant.length > 0;
  const [month, setMonth] = useState(monthOf());
  const [adding, setAdding] = useState(false);
  const s = useSave();
  const q = useQuery({
    queryKey: ['fin', 'ledger', month],
    queryFn: () => api.get<{ rows: LedgerRow[] }>(`${F}/ledger?${qs({ from: monthStart(month), to: monthEnd(month) })}`).then((r) => r.rows),
  });
  return (
    <div className="stack">
      <p className="muted">{f.ledgerSub}</p>
      <div className="row-actions">
        <MonthPicker month={month} setMonth={setMonth} />
        <span className="grow" />
        {books && <button className="btn btn-primary" onClick={() => setAdding(true)}><Plus size={16} />{f.lAdd}</button>}
      </div>
      {!!s.err && <ErrorBox error={s.err} />}
      <Card flush>
        {q.isLoading ? <div className="card-note"><Skeleton lines={3} /></div> : !q.data?.length ? <EmptyState /> : (
          <table className="table">
            <thead><tr><th>{f.lDate}</th><th>{f.colDirection}</th><th>{f.colCategory}</th><th>{f.lDesc}</th><th>{f.colBranch}</th><th className="num">{f.colAmount}</th><th /></tr></thead>
            <tbody>
              {q.data.map((l) => (
                <tr key={l.id} className={l.voidedAt ? 'muted fin-void' : ''}>
                  <td>{l.onDate}</td><td>{l.direction === 'income' ? f.lIncome : f.lExpense}</td><td>{catLabel(f, l.category)}</td><td>{l.description}</td>
                  <td>{f.branch[l.branch]}</td><td className={`num ${l.direction === 'expense' ? 'fin-neg' : ''}`}>{fmt(l.amount, l.currency)}</td>
                  <td>{l.voidedAt ? <Badge>{f.lVoided}</Badge> : books && <button className="btn btn-sm btn-ghost" disabled={s.busy} onClick={() => s.run(() => api.post(`${F}/ledger/${l.id}/void`, {}))}>{f.lVoid}</button>}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
      {adding && <AddLedger me={me} onClose={() => setAdding(false)} />}
    </div>
  );
}

function AddLedger({ me, onClose }: { me: FinMe; onClose: () => void }) {
  const f = useFin();
  const s = useSave();
  const branches = me.access.admin ? (['mn', 'kr'] as Branch[]) : me.access.accountant;
  const [x, setX] = useState({ direction: 'expense' as 'income' | 'expense', branch: branches[0], onDate: new Date().toISOString().slice(0, 10), category: me.expenseCategories[0], amount: '', currency: branchCurrency(branches[0]) as string, description: '' });
  const cats = x.direction === 'income' ? me.incomeCategories : me.expenseCategories;
  return (
    <Modal title={f.lAdd} onClose={onClose} footer={<><button className="btn" onClick={onClose}>{f.cancel}</button>
      <button className="btn btn-primary" disabled={s.busy || !(Number(x.amount) > 0)} onClick={async () => { if (await s.run(() => api.post(`${F}/ledger`, { ...x, amount: Number(x.amount) }))) onClose(); }}>{f.save}</button></>}>
      <div className="stack">
        <Segmented value={x.direction} onChange={(d) => setX({ ...x, direction: d, category: (d === 'income' ? me.incomeCategories : me.expenseCategories)[0] })}
          options={[{ value: 'expense', label: f.lExpense }, { value: 'income', label: f.lIncome }]} />
        <div className="form-grid">
          <label className="form-row"><span className="form-label">{f.colCategory}</span>
            <select value={x.category} onChange={(e) => setX({ ...x, category: e.target.value })}>{cats.map((c) => <option key={c} value={c}>{catLabel(f, c)}</option>)}</select></label>
          <label className="form-row"><span className="form-label">{f.colAmount}</span><input type="number" min={0} value={x.amount} onChange={(e) => setX({ ...x, amount: e.target.value })} /></label>
          <label className="form-row"><span className="form-label">{f.fCurrency}</span>
            <select value={x.currency} onChange={(e) => setX({ ...x, currency: e.target.value })}><option>MNT</option><option>KRW</option><option>USD</option></select></label>
          <label className="form-row"><span className="form-label">{f.lDate}</span><input type="date" value={x.onDate} onChange={(e) => setX({ ...x, onDate: e.target.value })} /></label>
          {branches.length > 1 && <label className="form-row"><span className="form-label">{f.colBranch}</span>
            <select value={x.branch} onChange={(e) => setX({ ...x, branch: e.target.value as Branch })}>{branches.map((b) => <option key={b} value={b}>{f.branch[b]}</option>)}</select></label>}
        </div>
        <label className="form-row"><span className="form-label">{f.lDesc}</span><input value={x.description} onChange={(e) => setX({ ...x, description: e.target.value })} /></label>
        {!!s.err && <ErrorBox error={s.err} />}
      </div>
    </Modal>
  );
}

/* ───────────── Settings (admins) ───────────── */

export function SettingsTab({ me }: { me: FinMe }) {
  const f = useFin();
  const w = useMoney();
  const s = useSave();
  const people = usePeople();
  const q = useQuery({ queryKey: ['fin', 'settings'], queryFn: () => api.get<{ settings: FinSettings }>(`${F}/settings`).then((r) => r.settings) });
  const [x, setX] = useState<FinSettings | null>(null);
  const v = x || q.data;
  if (q.isLoading || !v) return <Skeleton lines={4} />;
  const pick = (kind: 'budget' | 'payroll', b: Branch) => {
    const ids = v.approvers[kind][b] || [];
    const set = (list: string[]) => setX({ ...v, approvers: { ...v.approvers, [kind]: { ...v.approvers[kind], [b]: list } } });
    const label = `${kind === 'budget' ? f.sBudget : f.sPayroll} · ${f.branch[b]}`;
    const name = (id: string) => people.data?.find((p) => p.id === id)?.name || '…';
    return (
      <div className="form-row" key={kind + b}><span className="form-label">{label}</span>
        {ids.map((id) => <div key={id} className="money-person"><b>{name(id)}</b><button type="button" className="icon-btn" aria-label={`${w.remove}: ${name(id)}`} onClick={() => set(ids.filter((x) => x !== id))}><X size={15} /></button></div>)}
        <select value="" aria-label={`${label}: ${w.addPerson}`} onChange={(e) => set([...ids, e.target.value])}>
          <option value="">{w.addPerson}</option>
          {(people.data || []).filter((p) => !ids.includes(p.id)).map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
        </select>
        {!ids.length && <span className="muted small">{kind === 'budget' ? w.budgetEmpty : f.sPayrollHint}</span>}
      </div>
    );
  };
  const cats = (k: 'budgetCategories' | 'incomeCategories' | 'expenseCategories', label: string) => (
    <label className="form-row"><span className="form-label">{label}</span>
      <input value={v[k].join(', ')} onChange={(e) => setX({ ...v, [k]: e.target.value.split(',').map((c) => c.trim()).filter(Boolean) })} />
      <span className="muted small">{v[k].map((c) => catLabel(f, c)).join(' · ')}</span></label>
  );
  return (
    <div className="stack">
      <Card title={w.budgetByTitle} actions={<RuleButton setting="refunds.approvers" />}>
        <div className="stack">
          {(['mn', 'kr'] as Branch[]).map((b) => {
            const a = me.budgetApprovers[b];
            return <div key={b}><b>{w.budgetBy(f.branch[b], a?.names.join(', ') || '-')}</b> <Badge tone={a?.from === 'settings' || a?.from === 'rules' ? 'neutral' : 'warning'}>{w.budgetFrom[a?.from ?? '']}</Badge></div>;
          })}
          <AwaySwitch />
        </div>
      </Card>
      <Card title={f.sApprovers}>
        <div className="form-grid">{(['mn', 'kr'] as Branch[]).map((b) => <div key={b} className="stack">{pick('budget', b)}{pick('payroll', b)}</div>)}</div>
      </Card>
      <Card title={f.sCategories}>
        <div className="stack">{cats('budgetCategories', f.sBudgetCats)}{cats('incomeCategories', f.sIncomeCats)}{cats('expenseCategories', f.sExpenseCats)}<p className="muted small">{f.sCatsHint}</p></div>
      </Card>
      {!!s.err && <ErrorBox error={s.err} />}
      <div className="row-actions"><button className="btn btn-primary" disabled={s.busy || !x} onClick={async () => { if (await s.run(() => api.put(`${F}/settings`, v))) setX(null); }}>{f.save}</button></div>
    </div>
  );
}

// Keep the month helpers referenced for tree-shaking clarity.
export const _months = { addMonths };
