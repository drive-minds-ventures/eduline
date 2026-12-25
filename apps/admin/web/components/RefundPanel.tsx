// The refund's own card (Буцаалт, 1080): which case it is, the few questions the contract's clause needs, how the amount
// comes out in plain words, and one button to save it. Another amount needs a reason. Rules: Settings → Rules → Refunds.
import { useEffect, useState, type ReactNode } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Calculator, UserRoundCheck, UserRoundX } from 'lucide-react';
import type { RefundAnswers, RefundRule, RefundView, RefundWorking } from '@eduline/api';
import { api, ApiError } from '../api';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import { inLang, useOrgSettings } from '../rules';
import { money, useMoney } from '../moneyText';
import { Num, refundLine } from '../rules/money';
import { RuleButton } from './RuleButton';
import { Callout, Card, ErrorBox, Modal, Skeleton, useToast } from './ui';

/** What the rule needs to know, in the order it is asked. */
function questions(r: RefundRule): (keyof RefundAnswers)[] {
  return ['paid', ...(r.limit ? ['startedOn', 'askedOn'] as const : []), ...(r.way === 'work' ? ['workCost'] as const : []),
    ...(r.way === 'hours' ? ['hoursDone', 'hoursTotal'] as const : []), ...(r.fixed > 0 && r.fixedIf ? ['fixedYes'] as const : [])];
}

function Steps({ res, currency }: { res: RefundWorking; currency: string }) {
  const w = useMoney();
  return (
    <>
      <table className="table money-steps"><tbody>
        {res.steps.map((s, i) => (
          <tr key={i}><td>{w.step[s.code]}{s.code === 'hours' ? ` (${w.hoursN(s.rate || 0)})` : s.rate && s.code !== 'late' ? ` ${s.rate}%` : ''}{s.code === 'fixed' && s.text ? ` (${s.text})` : ''}</td>
            <td className={`num ${s.amount < 0 ? 'fin-neg' : ''}`}>{s.amount < 0 ? '−' : ''}{money(Math.abs(s.amount), currency)}</td></tr>
        ))}
        <tr className="fin-sum"><td>{w.givesBack}</td><td className="num"><b>{money(res.amount, currency)}</b></td></tr>
      </tbody></table>
      {res.owes > 0 && <Callout tone="warning">{w.owes(money(res.owes, currency))}</Callout>}
    </>
  );
}

export function RefundPanel({ id }: { id: number }) {
  const w = useMoney();
  const { lang } = useT();
  const q = useQuery({ queryKey: ['refund', id], queryFn: () => api.get<RefundView>(`/api/refunds/${id}`) });
  const [again, setAgain] = useState(false);
  if (q.isLoading) return <Card title={w.title}><div className="card-note"><Skeleton lines={2} /></div></Card>;
  if (q.error || !q.data) return <Card title={w.title}><ErrorBox error={q.error} onRetry={() => q.refetch()} /></Card>;
  const v = q.data;
  const s = v.saved;
  const form = v.canEdit && (!s || again);
  return (
    <Card title={w.title} actions={<RuleButton setting="refunds.rules" />}>
      <div className="stack">
        {form ? <RefundForm id={id} v={v} onDone={() => setAgain(false)} onCancel={s ? () => setAgain(false) : undefined} /> : s ? (
          <>
            <div><div className="fin-amount">{money(s.amount, v.currency)}</div>
              <p>{inLang(s.rule.name, lang)}{s.rule.clause && <span className="muted"> · {w.clauseOf(s.rule.clause)}</span>}</p></div>
            {s.amount !== s.suggested && <Callout tone="info" title={s.reason}>{w.changedFrom(money(s.suggested, v.currency))}</Callout>}
            <Steps res={s.working} currency={v.currency} />
            <p className="muted small">{w.by(s.by, shortDate(s.at, lang))}{!v.canEdit && ` · ${w.settled}`}</p>
            {v.canEdit && <div><button className="btn" onClick={() => setAgain(true)}><Calculator size={16} />{w.again}</button></div>}
          </>
        ) : <p className="muted">{w.none}</p>}
        <p className={v.approvers.length ? 'muted small' : 'fin-neg small'}>{v.approvers.length ? w.approver(v.approvers.join(', ')) : w.noApprover}</p>
      </div>
    </Card>
  );
}

function RefundForm({ id, v, onDone, onCancel }: { id: number; v: RefundView; onDone: () => void; onCancel?: () => void }) {
  const w = useMoney();
  const { lang } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const [ruleId, setRuleId] = useState(v.saved && v.rules.some((r) => r.id === v.saved!.rule.id) ? v.saved.rule.id : '');
  const [a, setA] = useState<RefundAnswers>(v.saved?.answers ?? v.answers);
  const [res, setRes] = useState<RefundWorking | null>(null);
  const [other, setOther] = useState(false);
  const [amount, setAmount] = useState(0);
  const [reason, setReason] = useState('');
  const rule = v.rules.find((r) => r.id === ruleId);
  const pick = (r: RefundRule) => {
    setRuleId(r.id); setRes(null);
    // The limit runs from the contract's day, or from the day it was paid.
    setA({ ...a, startedOn: v.saved?.rule.id === r.id ? v.saved.answers.startedOn : r.limit === 'month' ? v.paidOn : r.limit === 'days' ? v.signedOn : '' });
  };
  const key = JSON.stringify([ruleId, a]);
  useEffect(() => {
    if (!ruleId) return;
    let live = true;
    const t = setTimeout(() => { api.post<RefundWorking>(`/api/refunds/${id}/work-out`, { ruleId, answers: a }).then((r) => { if (live) setRes(r); }).catch((e) => { if (live) toast(e.message, 'error'); }); }, 300);
    return () => { live = false; clearTimeout(t); };
  }, [key]); // eslint-disable-line react-hooks/exhaustive-deps
  const save = useMutation({
    mutationFn: () => api.put<RefundView>(`/api/refunds/${id}`, { ruleId, answers: a, ...(other ? { amount, reason } : {}) }),
    onSuccess: (r) => { qc.setQueryData(['refund', id], r); qc.invalidateQueries({ queryKey: ['record'] }); qc.invalidateQueries({ queryKey: ['records'] }); toast(w.saved); onDone(); },
    onError: (e: ApiError) => toast(e.message, 'error'),
  });
  const field = (k: keyof RefundAnswers): ReactNode => {
    const label = k === 'startedOn' && rule?.limit === 'month' ? w.q.paidDay : k === 'fixedYes' ? rule!.fixedIf : w.q[k as keyof typeof w.q];
    if (k === 'fixedYes') {
      return (
        <div key={k} className="form-row"><span className="form-label">{label}</span>
          <div className="segmented">{[true, false].map((x) => <button key={String(x)} type="button" className={a.fixedYes === x ? 'on' : ''} aria-pressed={a.fixedYes === x} onClick={() => setA({ ...a, fixedYes: x })}>{x ? w.yes : w.no}</button>)}</div></div>
      );
    }
    const dated = k === 'startedOn' || k === 'askedOn';
    const cur = k === 'paid' || k === 'workCost' ? ` (${v.currency === 'KRW' ? '₩' : '₮'})` : '';
    return (
      <label key={k} className="form-row"><span className="form-label">{label}{cur}</span>
        {dated ? <input type="date" value={a[k]} onChange={(e) => setA({ ...a, [k]: e.target.value })} />
          // An empty box is "not answered yet", which a typed 0 isn't
          : k === 'paid' ? <Num value={a.paid} onChange={(n) => setA({ ...a, paid: n })} />
            : <input type="number" min={0} step="any" value={(a[k] as number | null) ?? ''} onChange={(e) => setA({ ...a, [k]: e.target.value === '' ? null : Number(e.target.value) })} />}
      </label>
    );
  };
  const ready = !!res && res.missing.length === 0;
  return (
    <>
      <div className="form-row"><span className="form-label">{w.which}</span>
        <div className="money-cases" role="radiogroup" aria-label={w.which}>
          {(rule ? [rule] : v.rules).map((r) => (
            <button key={r.id} type="button" role="radio" aria-checked={r.id === ruleId} className={`money-pick ${r.id === ruleId ? 'on' : ''}`} onClick={() => (r.id === ruleId ? setRuleId('') : pick(r))}>
              <b>{v.program ? '' : `${w.program[r.program]}: `}{inLang(r.name, lang)}</b><span className="muted small">{refundLine(r, w)}{r.clause && ` · ${w.clauseOf(r.clause)}`}</span>
            </button>
          ))}
        </div>
      </div>
      {rule && <div className="form-grid">{questions(rule).map(field)}</div>}
      {rule && (ready ? <Steps res={res!} currency={v.currency} /> : <p className="muted">{w.fill}</p>)}
      {other && ready && (
        <div className="form-grid">
          <label className="form-row"><span className="form-label">{w.otherAmount} ({v.currency === 'KRW' ? '₩' : '₮'})</span><Num value={amount} max={a.paid} onChange={setAmount} /></label>
          <label className="form-row"><span className="form-label">{w.reason}</span><input value={reason} onChange={(e) => setReason(e.target.value)} /><span className="muted small">{w.reasonHint}</span></label>
        </div>
      )}
      {rule && <p className="muted small">{w.sameCase}</p>}
      <div className="row-actions">
        {rule && <button className="btn btn-primary" disabled={!ready || save.isPending || (other && !reason.trim())} onClick={() => save.mutate()}>{w.use}</button>}
        {ready && <button className="btn" onClick={() => { setOther(!other); setAmount(res!.amount); }}>{other ? w.otherBack : w.other}</button>}
        {onCancel && <button className="btn btn-ghost" onClick={onCancel}>{w.cancel}</button>}
      </div>
    </>
  );
}

/** Seoul's approver is away: one press, and Mongolia's approver sees and approves Seoul's money too. */
export function AwaySwitch() {
  const w = useMoney();
  const toast = useToast();
  const qc = useQueryClient();
  const s = useOrgSettings().data?.items.find((x) => x.key === 'refunds.seoul_away');
  const [ask, setAsk] = useState(false);
  const set = useMutation({
    mutationFn: (away: boolean) => api.put('/api/settings/refunds.seoul_away', { value: away }),
    onSuccess: () => { setAsk(false); for (const k of ['org-settings', 'records', 'refund', 'fin', 'me']) qc.invalidateQueries({ queryKey: [k] }); },
    onError: (e: Error) => toast(e.message, 'error'),
  });
  if (!s || (!s.canEdit && !s.value)) return null;
  const away = !!s.value;
  return (
    <>
      <Callout tone={away ? 'warning' : 'neutral'} icon={away ? <UserRoundX size={18} /> : <UserRoundCheck size={18} />} title={away ? w.away : w.awayOff}
        action={s.canEdit ? <button className="btn btn-sm" onClick={() => setAsk(true)}>{away ? w.awayTurnOff : w.awayTurnOn}</button> : undefined}>
        {away ? w.awayOn('') : undefined}
      </Callout>
      {ask && (
        <Modal size="sm" title={away ? w.awayAskOff : w.awayAskOn} onClose={() => setAsk(false)} footer={<><button className="btn" onClick={() => setAsk(false)}>{w.cancel}</button>
          <button className="btn btn-primary" disabled={set.isPending} onClick={() => set.mutate(!away)}>{away ? w.awayTurnOff : w.awayTurnOn}</button></>}>
          <p>{away ? w.awayExplainOff : w.awayExplainOn}</p>
        </Modal>
      )}
    </>
  );
}
