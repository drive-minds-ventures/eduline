// The money rules' editors (Settings → Rules): refunds case by case, who approves, the bonus per team, pay days, tax.
import { useState, type ReactNode } from 'react';
import { Plus, Trash2, X } from 'lucide-react';
import type { FinDeduction, RefundRule } from '@eduline/api';
import { useUsers } from '../lib';
import { money, moneyIn, useMoney, type MoneyText } from '../moneyText';
import { Badge, Callout, Segmented } from '../components/ui';
import type { RuleEditor } from './editors';

/** A number typed freely: an empty box is 0, not a stubborn "0" in front of what is typed. */
export function Num({ value, onChange, label, step, max, ...rest }: { value: number; onChange: (n: number) => void; label?: string; step?: string; max?: number; placeholder?: string; disabled?: boolean }) {
  const [text, setText] = useState(value ? String(value) : '');
  const shown = Number(text) === value ? text : value ? String(value) : '';
  return <input type="number" min={0} max={max} step={step ?? 'any'} aria-label={label} placeholder="0" value={shown} onChange={(e) => { setText(e.target.value); onChange(Number(e.target.value) || 0); }} {...rest} />;
}

const Row = ({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) => (
  <label className="form-row"><span className="form-label">{label}</span>{children}{hint && <span className="muted small">{hint}</span>}</label>
);
const Check = ({ on, set, children }: { on: boolean; set: (v: boolean) => void; children: ReactNode }) => (
  <label className="check"><input type="checkbox" checked={on} onChange={(e) => set(e.target.checked)} />{children}</label>
);

/* ───────────── Refunds, case by case ───────────── */

const PROGRAMS = ['d2mn', 'd4mn', 'd2kr', 'surgalt'] as const;
const currencyOf = (program: string) => (program === 'd2kr' ? 'KRW' : 'MNT');

/** A case in one line: "75% is kept · less VAT · if asked within 14 days". */
export function refundLine(r: RefundRule, w: MoneyText): string {
  return [
    r.way === 'work' ? w.lineWork : r.way === 'hours' ? w.lineHours : r.keptPct >= 100 ? w.lineNone : r.keptPct > 0 ? w.lineKept(r.keptPct) : r.vat || r.incomeTax || r.fixed ? '' : w.lineAll,
    r.vat && w.lineVat, r.incomeTax && w.lineTax, r.fixed > 0 && w.lineFixed(money(r.fixed, currencyOf(r.program)), r.fixedIf),
    r.limit === 'days' ? w.lineDays(r.days) : r.limit === 'month' && w.lineMonth,
  ].filter(Boolean).join(' · ');
}

function RefundRulesForm({ value, onChange }: { value: unknown; onChange: (v: unknown) => void }) {
  const w = useMoney();
  const rules = value as RefundRule[];
  const [program, setProgram] = useState<string>('d2mn');
  const [open, setOpen] = useState<string | null>(null);
  const set = (id: string, p: Partial<RefundRule>) => onChange(rules.map((r) => (r.id === id ? { ...r, ...p } : r)));
  const add = () => {
    const id = `c${Date.now().toString(36)}`;
    onChange([...rules, { id, program, name: { mn: '', en: '', ko: '' }, clause: '', way: 'share', keptPct: 0, vat: false, incomeTax: false, fixed: 0, fixedIf: '', limit: '', days: 0 } as RefundRule]);
    setOpen(id);
  };
  return (
    <div className="stack">
      <Segmented value={program} onChange={(p) => { setProgram(p); setOpen(null); }} options={PROGRAMS.map((p) => ({ value: p as string, label: w.program[p] }))} />
      {rules.filter((r) => r.program === program).map((r) => (
        <div key={r.id} className="money-case">
          <button type="button" className="money-case-head" aria-expanded={open === r.id} onClick={() => setOpen(open === r.id ? null : r.id)}>
            <b>{r.name.mn || w.newCase}</b><span className="muted small">{refundLine(r, w)}</span>
          </button>
          {open === r.id && (
            <div className="stack">
              <div className="form-grid">
                <Row label={w.caseName}><input autoFocus value={r.name.mn} onChange={(e) => set(r.id, { name: { ...r.name, mn: e.target.value } })} /></Row>
                <Row label={w.way}><select value={r.way} onChange={(e) => set(r.id, { way: e.target.value as RefundRule['way'] })}>{Object.entries(w.ways).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Row>
                {r.way === 'share' && <Row label={`${w.keptPct} (%)`} hint={w.keptHint}><Num value={r.keptPct} max={100} onChange={(n) => set(r.id, { keptPct: n })} /></Row>}
                <Row label={`${w.fixed} (${currencyOf(r.program) === 'KRW' ? '₩' : '₮'})`}><Num value={r.fixed} onChange={(n) => set(r.id, { fixed: n })} /></Row>
                {r.fixed > 0 && <Row label={w.fixedIf} hint={w.fixedIfHint}><input value={r.fixedIf} onChange={(e) => set(r.id, { fixedIf: e.target.value })} /></Row>}
                <Row label={w.limit}><select value={r.limit} onChange={(e) => set(r.id, { limit: e.target.value as RefundRule['limit'], days: e.target.value === 'days' ? r.days || 14 : 0 })}>{Object.entries(w.limits).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Row>
                {r.limit === 'days' && <Row label={w.days}><Num value={r.days} step="1" onChange={(n) => set(r.id, { days: Math.round(n) })} /></Row>}
                <Row label={w.clause}><input value={r.clause} onChange={(e) => set(r.id, { clause: e.target.value })} /></Row>
                <Row label={w.caseNameEn}><input value={r.name.en} onChange={(e) => set(r.id, { name: { ...r.name, en: e.target.value } })} /></Row>
              </div>
              <div className="checks"><Check on={r.vat} set={(v) => set(r.id, { vat: v })}>{w.vat}</Check><Check on={r.incomeTax} set={(v) => set(r.id, { incomeTax: v })}>{w.incomeTax}</Check></div>
              <div><button type="button" className="btn btn-sm btn-ghost" onClick={() => onChange(rules.filter((x) => x.id !== r.id))}><Trash2 size={14} />{w.removeCase}</button></div>
            </div>
          )}
        </div>
      ))}
      <div><button type="button" className="btn btn-sm" onClick={add}><Plus size={14} />{w.addCase}</button></div>
    </div>
  );
}

function RefundRulesShow({ value }: { value: unknown }) {
  const w = useMoney();
  const rules = value as RefundRule[];
  return <span className="muted">{PROGRAMS.map((p) => `${w.program[p]}: ${w.cases(rules.filter((r) => r.program === p).length)}`).join(' · ')}</span>;
}

/* ───────────── Who approves ───────────── */

type Approvers = { seoul: number[]; mongolia: number[] };

function ApproversForm({ value, onChange }: { value: unknown; onChange: (v: unknown) => void }) {
  const w = useMoney();
  const v = value as Approvers;
  const users = useUsers().data || [];
  const nameOf = (id: number) => users.find((u) => Number(u.id) === id)?.name || `#${id}`;
  return (
    <div className="form-grid">
      {([['mongolia', w.side.mn], ['seoul', w.side.kr]] as const).map(([k, label]) => (
        <div key={k} className="form-row"><span className="form-label">{label}</span>
          <div className="stack-sm">
            {v[k].map((id) => (
              <div key={id} className="money-person"><b>{nameOf(id)}</b>
                {v[k].length > 1 && <button type="button" className="icon-btn" aria-label={`${w.remove}: ${nameOf(id)}`} onClick={() => onChange({ ...v, [k]: v[k].filter((x) => x !== id) })}><X size={15} /></button>}</div>
            ))}
            <select value="" aria-label={`${label}: ${w.addPerson}`} onChange={(e) => onChange({ ...v, [k]: [...v[k], Number(e.target.value)] })}>
              <option value="">{w.addPerson}</option>
              {users.filter((u) => !v[k].includes(Number(u.id))).map((u) => <option key={u.id} value={u.id}>{u.name}</option>)}
            </select>
          </div>
        </div>
      ))}
    </div>
  );
}

function ApproversShow({ value }: { value: unknown }) {
  const w = useMoney();
  const v = value as Approvers;
  const users = useUsers().data || [];
  const names = (ids: number[]) => ids.map((id) => users.find((u) => Number(u.id) === id)?.name || `#${id}`).join(', ');
  return <>{w.approversLine(w.side.mn, names(v.mongolia))}<br />{w.approversLine(w.side.kr, names(v.seoul))}</>;
}

/* ───────────── Bonus per team ───────────── */

type BonusRule = { team: string; earned: string; cancelled: boolean; declined: boolean };

function BonusRulesForm({ value, onChange }: { value: unknown; onChange: (v: unknown) => void }) {
  const w = useMoney();
  const rules = value as BonusRule[];
  const set = (team: string, p: Partial<BonusRule>) => onChange(rules.map((r) => (r.team === team ? { ...r, ...p } : r)));
  return (
    <div className="stack">
      {rules.map((r) => (
        <div key={r.team} className="fin-part">
          <b>{w.program[r.team] || r.team}</b>
          <Row label={w.earned}><select value={r.earned} onChange={(e) => set(r.team, { earned: e.target.value })}>
            {Object.entries(w.earns).filter(([k]) => k !== 'visa' || r.team !== 'surgalt').map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Row>
          <div className="checks checks-col">
            <Check on={r.cancelled} set={(v) => set(r.team, { cancelled: v })}>{w.onCancel}</Check>
            {r.team === 'd2kr' && <Check on={r.declined} set={(v) => set(r.team, { declined: v })}>{w.onDecline}</Check>}
          </div>
        </div>
      ))}
    </div>
  );
}

const bonusLine = (r: BonusRule, w: MoneyText) => `${w.program[r.team] || r.team}: ${w.earns[r.earned]}, ${[r.cancelled && w.backCancel, r.declined && w.backDecline].filter(Boolean).join(', ') || w.backNever}`;

/* ───────────── Pay days ───────────── */

type PayDay = { days: number[]; firstPct: number };
type PayDaysValue = { mn: PayDay; kr: PayDay };

function PayDaysForm({ value, onChange }: { value: unknown; onChange: (v: unknown) => void }) {
  const w = useMoney();
  const v = value as PayDaysValue;
  return (
    <div className="stack">
      {(['mn', 'kr'] as const).map((b) => {
        const p = v[b];
        const set = (x: Partial<PayDay>) => onChange({ ...v, [b]: { ...p, ...x } });
        const two = p.days.length > 1;
        return (
          <div key={b} className="fin-part">
            <b>{w.side[b]}</b>
            <Segmented value={two ? '2' : '1'} onChange={(n) => (n === (two ? '2' : '1') ? undefined : set(n === '2' ? { days: [Math.min(p.days[0], 14), 20], firstPct: 50 } : { days: [p.days[0]], firstPct: 100 }))}
              options={[{ value: '1', label: w.once }, { value: '2', label: w.twice }]} />
            <div className="form-grid">
              <Row label={two ? w.firstDay : w.payDay}><Num step="1" max={28} value={p.days[0]} onChange={(n) => set({ days: [n, ...p.days.slice(1)] })} /></Row>
              {two && <Row label={w.secondDay}><Num step="1" max={28} value={p.days[1]} onChange={(n) => set({ days: [p.days[0], n] })} /></Row>}
              {two && <Row label={`${w.firstPct} (%)`} hint={w.restPct(100 - p.firstPct)}><Num step="1" max={99} value={p.firstPct} onChange={(n) => set({ firstPct: n })} /></Row>}
            </div>
          </div>
        );
      })}
    </div>
  );
}

/* ───────────── Tax and insurance rates ───────────── */

export type TaxRates = Record<'mn' | 'kr', { confirmed: boolean; versions: { from: string; deductions: FinDeduction[] }[] }>;

/** The rates in force for a month: the newest that has started. */
export const ratesFor = (t: TaxRates | null, branch: 'mn' | 'kr', month: string): FinDeduction[] | null => {
  const v = t?.[branch]?.versions.filter((x) => x.from <= month).at(-1) ?? t?.[branch]?.versions[0];
  return v ? v.deductions.map((d) => ({ ...d, free: d.free ?? 0 })) : null;
};

function TaxRatesForm({ value, onChange }: { value: unknown; onChange: (v: unknown) => void }) {
  const w = useMoney();
  const v = value as TaxRates;
  const [b, setB] = useState<'mn' | 'kr'>('mn');
  const t = v[b];
  // Changing a rate takes the accountant's word off it: they confirmed the old one.
  const set = (versions: TaxRates['mn']['versions']) => onChange({ ...v, [b]: { confirmed: false, versions } });
  return (
    <div className="stack">
      <Segmented value={b} onChange={setB} options={[{ value: 'mn', label: w.side.mn }, { value: 'kr', label: w.side.kr }]} />
      {t.versions.map((ver, i) => {
        const upd = (p: Partial<typeof ver>) => set(t.versions.map((x, j) => (j === i ? { ...x, ...p } : x)));
        const ded = (k: number, p: Partial<FinDeduction>) => upd({ deductions: ver.deductions.map((d, j) => (j === k ? { ...d, ...p } : d)) });
        return (
          <div key={i} className="fin-part">
            <div className="row-actions"><Row label={w.fromMonth}><input type="month" value={ver.from} onChange={(e) => e.target.value && upd({ from: e.target.value })} /></Row>
              <span className="grow" />{t.versions.length > 1 && <button type="button" className="icon-btn" aria-label={w.remove} onClick={() => set(t.versions.filter((_, j) => j !== i))}><Trash2 size={15} /></button>}</div>
            {ver.deductions.length > 0 && (
              <div className="table-wrap"><table className="table fin-mini">
                <thead><tr><th>{w.name}</th><th className="num">%</th><th>{w.base}</th><th className="num">{w.free}</th><th className="num">{w.cap}</th><th /></tr></thead>
                <tbody>{ver.deductions.map((d, k) => (
                  <tr key={k}>
                    <td><input value={d.name} aria-label={w.name} onChange={(e) => ded(k, { name: e.target.value })} /></td>
                    <td className="num"><Num label={`${d.name} %`} max={100} value={d.pct} onChange={(n) => ded(k, { pct: n })} /></td>
                    <td><select aria-label={w.base} value={d.base} onChange={(e) => ded(k, { base: e.target.value as FinDeduction['base'] })}><option value="gross">{w.gross}</option><option value="remaining">{w.remaining}</option></select></td>
                    <td className="num"><Num label={`${d.name}: ${w.free}`} value={d.free ?? 0} onChange={(n) => ded(k, { free: Math.round(n) })} /></td>
                    <td className="num"><Num label={`${d.name}: ${w.cap}`} value={d.cap} onChange={(n) => ded(k, { cap: Math.round(n) })} /></td>
                    <td><button type="button" className="icon-btn" aria-label={`${w.remove}: ${d.name}`} onClick={() => upd({ deductions: ver.deductions.filter((_, j) => j !== k) })}><Trash2 size={15} /></button></td>
                  </tr>
                ))}</tbody>
              </table></div>
            )}
            <div><button type="button" className="btn btn-sm btn-ghost" onClick={() => upd({ deductions: [...ver.deductions, { name: '', pct: 0, base: 'gross', cap: 0, free: 0 }] })}><Plus size={14} />{w.addTax}</button></div>
          </div>
        );
      })}
      <div><button type="button" className="btn btn-sm" onClick={() => {
        const last = t.versions[t.versions.length - 1];
        const [y, m] = last.from.split('-').map(Number);
        set([...t.versions, { from: m === 12 ? `${y + 1}-01` : `${y}-${String(m + 1).padStart(2, '0')}`, deductions: last.deductions }]);
      }}><Plus size={14} />{w.addMonth}</button></div>
      <Callout tone={t.confirmed ? 'success' : 'warning'}><Check on={t.confirmed} set={(c) => onChange({ ...v, [b]: { ...t, confirmed: c } })}>{w.confirmTick}</Check></Callout>
    </div>
  );
}

function TaxRatesShow({ value }: { value: unknown }) {
  const w = useMoney();
  const v = value as TaxRates;
  return (
    <div className="stack-sm">{(['mn', 'kr'] as const).map((b) => (
      <div key={b}><b>{w.side[b]}</b> <Badge tone={v[b].confirmed ? 'success' : 'warning'}>{v[b].confirmed ? w.confirmed : w.unconfirmed}</Badge>
        {v[b].versions.map((x) => <div key={x.from} className="muted small">{w.since(x.from)}: {x.deductions.map((d) => `${d.name} ${d.pct}%`).join(', ') || w.noTax}</div>)}</div>
    ))}</div>
  );
}

export const MONEY_EDITORS: Record<string, RuleEditor> = {
  refund_rules: { wide: true, show: (v) => <RefundRulesShow value={v} />, Form: RefundRulesForm },
  approvers: { wide: true, show: (v) => <ApproversShow value={v} />, Form: ApproversForm },
  bonus_rules: { wide: true, show: (v, lang) => <>{(v as BonusRule[]).map((r) => <div key={r.team}>{bonusLine(r, moneyIn(lang))}</div>)}</>, Form: BonusRulesForm },
  pay_days: { wide: true, show: (v, lang) => { const w = moneyIn(lang); const x = v as PayDaysValue; return <>{(['mn', 'kr'] as const).map((b) => <div key={b}>{w.side[b]}: {w.payLine(x[b].days, x[b].firstPct)}</div>)}</>; }, Form: PayDaysForm },
  tax_rates: { wide: true, show: (v) => <TaxRatesShow value={v} />, Form: TaxRatesForm },
};
