// KT → Plans, Offers, Commission and Settings. Plans are what students pick in the app (never deleted: switched off
// or given an "until" day); offers are messages to students with a KT number; the commission report is for admins and
// accounting; settings are read by the KT agent and changed by admins, and the pay-to account changes only through a
// logged request that waits 24 hours (and a second admin's approval when there are two or more).
import { useExport } from '../exports';
import { useEffect, useMemo, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { Check, Download, Pencil, Plus, Send, X } from 'lucide-react';
import { api } from '../api';
import { Badge, Callout, Card, EmptyState, Modal, Segmented, Skeleton, Stat, useToast } from '../components/ui';
import { useT } from '../i18n';
import { useKtT } from '../ktText';
import {
  K, PLAN_KINDS, feeText, localNumber, money, seoulToday, whenText, won,
  useKtCommission, useKtOffers, useKtPayTo, useKtPlans, useKtSettings,
  type KtMe, type KtPayTo, type KtPayToChange, type KtPlan, type KtSettings, type PlanKind,
} from '../kt';
import { Field, KtError, StatusBadge } from './Kt';

const addDays = (day: string, n: number) => {
  const d = new Date(`${day}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
};
/** A plan is on sale when it's switched on and its "until" day (Seoul) hasn't passed. */
const onSale = (p: KtPlan) => p.active && (!p.availableUntil || p.availableUntil >= seoulToday());

/* ───────────── Plans ───────────── */

export function PlansTab({ me }: { me: KtMe }) {
  const k = useKtT();
  const { lang } = useT();
  const plans = useKtPlans();
  const [editing, setEditing] = useState<KtPlan | 'new' | null>(null);
  const list = plans.data || [];
  const work = me.can.work;
  return (
    <Card title={k.tabs.plans} count={plans.data ? list.length : undefined}
      actions={work ? <button className="btn btn-primary btn-sm" onClick={() => setEditing('new')}><Plus size={14} />{k.addPlan}</button> : undefined}>
      <p className="muted small card-note">{k.plansHint}</p>
      {plans.isLoading ? <div className="card-note"><Skeleton lines={3} /></div> : plans.error ? <KtError error={plans.error} onRetry={() => plans.refetch()} />
        : list.length === 0 ? <EmptyState title={k.noPlans}>{k.noPlansHint}</EmptyState> : (
          <table className={`table ${work ? 'table-click' : ''}`}>
            <thead><tr>
              <th>{k.colName}</th><th>{k.colKind}</th><th className="num">{k.colMonthly}</th><th className="num">{k.pFee}</th>
              <th>{k.colUntil}</th><th>{k.colOn}</th><th className="num">{k.colDeals}</th><th>{k.colEdited}</th>
            </tr></thead>
            <tbody>
              {list.map((p) => {
                const expired = p.active && !!p.availableUntil && p.availableUntil < seoulToday();
                return (
                  <tr key={p.id} onClick={work ? () => setEditing(p) : undefined}>
                    <td>
                      {work ? <button type="button" className="link-btn" onClick={(e) => { e.stopPropagation(); setEditing(p); }}><b>{p.nameMn}</b></button> : <b>{p.nameMn}</b>}
                      {p.nameOriginal && <div className="muted small">{p.nameOriginal}</div>}
                    </td>
                    <td>{k.kind[p.kind] || p.kind}</td>
                    <td className="num">{won(p.monthlyKrw)}</td>
                    <td className="num">{feeText(p.connectionFee, p.connectionFeeCurrency, k.free)}</td>
                    <td className="kt-nowrap">{p.availableUntil || '-'}</td>
                    <td>{expired ? <Badge tone="neutral">{k.expired}</Badge> : p.active ? <Badge tone="success">{k.on}</Badge> : <Badge>{k.off}</Badge>}</td>
                    <td className="num">{p.deals ?? 0}</td>
                    <td className="muted small">{p.updatedBy ? `${p.updatedBy} · ` : ''}{whenText(p.updatedAt, lang)}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}
      {editing && <PlanEditor plan={editing === 'new' ? null : editing} onClose={() => setEditing(null)} />}
    </Card>
  );
}

interface PlanForm {
  nameMn: string; nameOriginal: string; kind: PlanKind; monthlyKrw: string; connectionFee: string; connectionFeeCurrency: 'KRW' | 'MNT';
  includesMn: string; contractMonths: string; docsMn: string; stepsMn: string; active: boolean; availableUntil: string; sort: string;
}
const formOf = (p: KtPlan | null): PlanForm => ({
  nameMn: p?.nameMn || '', nameOriginal: p?.nameOriginal || '', kind: p?.kind || 'sim',
  monthlyKrw: p?.monthlyKrw === null || p?.monthlyKrw === undefined ? '' : String(p.monthlyKrw),
  connectionFee: p?.connectionFee === null || p?.connectionFee === undefined ? '' : String(p.connectionFee),
  connectionFeeCurrency: p?.connectionFeeCurrency || 'KRW', includesMn: p?.includesMn || '',
  contractMonths: p?.contractMonths ? String(p.contractMonths) : '', docsMn: p?.docsMn || '', stepsMn: p?.stepsMn || '',
  active: p ? p.active : true, availableUntil: p?.availableUntil || '', sort: String(p?.sort ?? 0),
});
/** The plan input a form gives: numbers as numbers, blanks as null (a PATCH clears them). */
const inputOf = (f: PlanForm) => ({
  nameMn: f.nameMn.trim(), nameOriginal: f.nameOriginal.trim(), kind: f.kind,
  monthlyKrw: f.monthlyKrw.trim() === '' ? null : Math.round(Number(f.monthlyKrw)),
  connectionFee: f.connectionFee.trim() === '' ? null : Number(f.connectionFee),
  connectionFeeCurrency: f.connectionFeeCurrency, includesMn: f.includesMn.trim(),
  contractMonths: f.contractMonths.trim() === '' ? null : Math.round(Number(f.contractMonths)),
  docsMn: f.docsMn.trim(), stepsMn: f.stepsMn.trim(), active: f.active,
  availableUntil: f.availableUntil || null, sort: Math.round(Number(f.sort) || 0),
});

function PlanEditor({ plan, onClose }: { plan: KtPlan | null; onClose: () => void }) {
  const k = useKtT();
  const qc = useQueryClient();
  const toast = useToast();
  const [f, setF] = useState<PlanForm>(() => formOf(plan));
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const set = <F extends keyof PlanForm>(key: F, v: PlanForm[F]) => setF((x) => ({ ...x, [key]: v }));
  const numOk = (s: string, min: number, max: number) => s.trim() === '' || (Number.isFinite(Number(s)) && Number(s) >= min && Number(s) <= max);
  const valid = !!f.nameMn.trim() && numOk(f.monthlyKrw, 0, 10_000_000) && numOk(f.connectionFee, 0, 100_000_000) && numOk(f.contractMonths, 1, 60)
    && numOk(f.sort, -10_000, 10_000);
  // A PATCH sends only what changed, so a plan edited by someone else meanwhile keeps their other changes.
  const body = useMemo(() => {
    const next = inputOf(f);
    if (!plan) return next;
    const old = inputOf(formOf(plan));
    return Object.fromEntries(Object.entries(next).filter(([key, v]) => old[key as keyof typeof old] !== v));
  }, [f, plan]);
  const changed = !plan || Object.keys(body).length > 0;
  const save = async () => {
    setBusy(true); setErr(null);
    try {
      if (plan) await api.patch(`${K}/plans/${plan.id}`, body);
      else await api.post(`${K}/plans`, body);
      toast(plan ? k.saved : k.added);
      qc.invalidateQueries({ queryKey: ['kt', 'plans'] });
      onClose();
    } catch (e) { setErr(e); } finally { setBusy(false); }
  };
  return (
    <Modal size="lg" title={plan ? `${k.editPlan} · ${plan.nameMn}` : k.addPlan} onClose={onClose} footer={
      <><span className="grow" /><button className="btn" onClick={onClose}>{k.cancel}</button>
        <button className="btn btn-primary" disabled={busy || !valid || !changed} onClick={save}>{k.save}</button></>
    }>
      <div className="stack">
        <div className="form-grid">
          <Field label={k.pNameMn}><input value={f.nameMn} maxLength={120} onChange={(e) => set('nameMn', e.target.value)} autoFocus /></Field>
          <Field label={k.pNameOriginal}><input value={f.nameOriginal} maxLength={120} onChange={(e) => set('nameOriginal', e.target.value)} /></Field>
          <Field label={k.pKind}>
            <select value={f.kind} onChange={(e) => set('kind', e.target.value as PlanKind)}>
              {PLAN_KINDS.map((x) => <option key={x} value={x}>{k.kind[x]}</option>)}
            </select>
          </Field>
          <Field label={k.pMonthly}><input type="number" min={0} step={1} value={f.monthlyKrw} onChange={(e) => set('monthlyKrw', e.target.value)} /></Field>
          <Field label={k.pFee}><input type="number" min={0} value={f.connectionFee} onChange={(e) => set('connectionFee', e.target.value)} /></Field>
          <Field label={k.pFeeCurrency}>
            <select value={f.connectionFeeCurrency} onChange={(e) => set('connectionFeeCurrency', e.target.value as 'KRW' | 'MNT')}>
              <option value="KRW">KRW (₩)</option><option value="MNT">MNT (₮)</option>
            </select>
          </Field>
          <Field label={k.pMonths}><input type="number" min={1} max={60} step={1} value={f.contractMonths} onChange={(e) => set('contractMonths', e.target.value)} /></Field>
          <Field label={k.pUntil}><input type="date" value={f.availableUntil} onChange={(e) => set('availableUntil', e.target.value)} /></Field>
          <Field label={k.pSort}><input type="number" step={1} value={f.sort} onChange={(e) => set('sort', e.target.value)} /></Field>
        </div>
        <Field label={k.pIncludes} wide><textarea rows={3} maxLength={2000} value={f.includesMn} onChange={(e) => set('includesMn', e.target.value)} /></Field>
        <Field label={k.pDocs} wide><textarea rows={3} maxLength={2000} value={f.docsMn} onChange={(e) => set('docsMn', e.target.value)} /></Field>
        <Field label={k.pSteps} wide><textarea rows={4} maxLength={4000} value={f.stepsMn} onChange={(e) => set('stepsMn', e.target.value)} /></Field>
        <label className="check-row"><input type="checkbox" checked={f.active} onChange={(e) => set('active', e.target.checked)} /> {k.pActive}</label>
        {!!err && <KtError error={err} />}
      </div>
    </Modal>
  );
}

/* ───────────── Offers ───────────── */

export function OffersTab({ me }: { me: KtMe }) {
  const k = useKtT();
  const { lang } = useT();
  const offers = useKtOffers();
  const list = offers.data || [];
  return (
    <div className="stack">
      {me.can.work && <OfferComposer />}
      <Card title={k.oHistory} count={offers.data ? list.length : undefined}>
        {offers.isLoading ? <div className="card-note"><Skeleton lines={3} /></div> : offers.error ? <KtError error={offers.error} onRetry={() => offers.refetch()} />
          : list.length === 0 ? <EmptyState title={k.noOffers} /> : (
            <table className="table">
              <thead><tr><th>{k.colSent}</th><th>{k.oTitle}</th><th>{k.colTo}</th><th>{k.colPlan}</th><th>{k.oUntil}</th><th className="num">{k.colRead}</th><th>{k.colBy}</th></tr></thead>
              <tbody>
                {list.map((o) => (
                  <tr key={o.id}>
                    <td className="kt-nowrap muted small">{whenText(o.createdAt, lang)}</td>
                    <td><b>{o.title}</b><div className="muted small kt-pre">{o.body}</div></td>
                    <td>{o.plans.length ? o.plans.join(', ') : k.everyone}</td>
                    <td>{o.planName || '-'}</td>
                    <td className="kt-nowrap">{o.showUntil || '-'}</td>
                    <td className="num">{o.read}/{o.recipients}</td>
                    <td className="muted small">{o.sentBy || '-'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
      </Card>
    </div>
  );
}

function OfferComposer() {
  const k = useKtT();
  const qc = useQueryClient();
  const toast = useToast();
  const plans = useKtPlans();
  const [x, setX] = useState({ title: '', body: '', who: 'all' as 'all' | 'plans', planIds: [] as string[], planId: '', showUntil: addDays(seoulToday(), 14) });
  const [reach, setReach] = useState<{ recipients: number; muted: number } | null>(null);
  const [reachErr, setReachErr] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const [sure, setSure] = useState(false);
  const audience = useMemo(() => (x.who === 'all' ? [] : x.planIds), [x.who, x.planIds]);
  const key = audience.join(',');
  // How many students the offer reaches, read again whenever the audience changes.
  const who = x.who;
  useEffect(() => {
    const planIds = key ? key.split(',') : [];
    if (who === 'plans' && planIds.length === 0) return;
    let live = true;
    api.post<{ recipients: number; muted: number }>(`${K}/offers/preview`, { planIds })
      .then((r) => { if (live) { setReach(r); setReachErr(null); } })
      .catch((e) => { if (live) { setReach(null); setReachErr(e); } });
    return () => { live = false; };
  }, [key, who]);
  const shown = x.who === 'plans' && audience.length === 0 ? null : reach;
  const all = plans.data || [];
  const forSale = all.filter(onSale);
  const today = seoulToday();
  const ok = !!x.title.trim() && x.title.trim().length <= 120 && !!x.body.trim() && x.body.trim().length <= 1000
    && !!x.showUntil && x.showUntil >= today && x.showUntil <= addDays(today, 365) && !!shown && shown.recipients > 0;
  const send = async () => {
    setBusy(true); setErr(null);
    try {
      const r = await api.post<{ recipients: number }>(`${K}/offers`, {
        title: x.title.trim(), body: x.body.trim(), planIds: audience, planId: x.planId || null, showUntil: x.showUntil,
      });
      toast(k.oSent(r.recipients));
      setX({ ...x, title: '', body: '', planId: '' });
      setSure(false);
      qc.invalidateQueries({ queryKey: ['kt', 'offers'] });
    } catch (e) { setErr(e); setSure(false); } finally { setBusy(false); }
  };
  const toggle = (id: string) => setX((v) => ({ ...v, planIds: v.planIds.includes(id) ? v.planIds.filter((p) => p !== id) : [...v.planIds, id] }));
  return (
    <Card title={k.newOffer}>
      <div className="stack card-note">
        <p className="muted small">{k.offersHint}</p>
        <Field label={k.oTitle} hint={`${x.title.length}/120`}><input value={x.title} maxLength={120} onChange={(e) => setX({ ...x, title: e.target.value })} /></Field>
        <Field label={k.oBody} hint={`${x.body.length}/1000`}><textarea rows={4} maxLength={1000} value={x.body} onChange={(e) => setX({ ...x, body: e.target.value })} /></Field>
        <Field label={k.oAudience}>
          <Segmented value={x.who} onChange={(who) => setX({ ...x, who })}
            options={[{ value: 'all', label: k.oAudienceAll }, { value: 'plans', label: k.oAudiencePlans }]} />
        </Field>
        {x.who === 'plans' && (
          plans.isLoading ? <Skeleton lines={1} /> : (
            <div className="xchips">
              {/* Every plan, also ones off sale: students who took one still have it. */}
              {all.map((p) => (
                <button key={p.id} type="button" aria-pressed={x.planIds.includes(p.id)} className={`chip ${x.planIds.includes(p.id) ? 'chip-on' : ''}`} onClick={() => toggle(p.id)}>
                  {x.planIds.includes(p.id) && <Check size={13} />}{p.nameMn}
                </button>
              ))}
            </div>
          )
        )}
        <div className="form-grid">
          <Field label={k.oPlan}>
            <select value={x.planId} onChange={(e) => setX({ ...x, planId: e.target.value })}>
              <option value="">{k.oNoPlan}</option>
              {forSale.map((p) => <option key={p.id} value={p.id}>{p.nameMn}</option>)}
            </select>
          </Field>
          <Field label={k.oUntil}><input type="date" min={today} max={addDays(today, 365)} value={x.showUntil} onChange={(e) => setX({ ...x, showUntil: e.target.value })} /></Field>
        </div>
        {reachErr ? <KtError error={reachErr} /> : shown && <p className={shown.recipients ? 'small' : 'small kt-urgent'}>{k.oPreview(shown.recipients, shown.muted)}</p>}
        {!!err && <KtError error={err} />}
        <div className="row-actions">
          <span className="grow" />
          {sure ? (
            <>
              <button className="btn" disabled={busy} onClick={() => setSure(false)}><X size={14} />{k.cancel}</button>
              <button className="btn btn-primary" disabled={busy || !ok} onClick={send}><Send size={14} />{k.oSend(shown?.recipients ?? 0)}</button>
            </>
          ) : (
            <button className="btn btn-primary" disabled={!ok} onClick={() => setSure(true)}><Send size={14} />{k.oSend(shown?.recipients ?? 0)}</button>
          )}
        </div>
        {sure && <p className="muted small">{k.confirm}: {x.title.trim()}</p>}
      </div>
    </Card>
  );
}

/* ───────────── Commission ───────────── */

export function CommissionTab() {
  const k = useKtT();
  const file = useExport(true);
  const [from, setFrom] = useState(`${seoulToday().slice(0, 7)}-01`);
  const [to, setTo] = useState(seoulToday());
  const ok = /^\d{4}-\d{2}-\d{2}$/.test(from) && /^\d{4}-\d{2}-\d{2}$/.test(to) && from <= to;
  const report = useKtCommission(from, to, ok);
  const r = report.data;
  const exportXlsx = () => {
    if (!r) return;
    const rows: (string | number)[][] = [[k.colStudent, k.colNumber, k.colPlan, k.colStatus, k.colSignedOn, k.colCommission, k.commissionCurrency]];
    for (const it of r.items) rows.push([it.student, localNumber(it.koreanNumber), it.plan || '', k.status[it.status] || it.status, it.signedOn, it.amount ?? '', it.currency || '']);
    file.save(`kt-commission-${r.from}-${r.to}`, `${k.title} · ${k.tabs.commission}`, `${r.from} – ${r.to}`, rows);
  };
  return (
    <Card title={k.tabs.commission} count={r ? r.items.length : undefined}
      actions={file.allowed && r && r.items.length > 0 ? <button className="btn btn-sm" onClick={exportXlsx}><Download size={14} />{k.export}</button> : undefined}>
      <div className="stack card-note">
        <p className="muted small">{k.reportHint}</p>
        <div className="row-actions">
          <Field label={k.from}><input type="date" value={from} max={to} onChange={(e) => setFrom(e.target.value)} /></Field>
          <Field label={k.to}><input type="date" value={to} min={from} onChange={(e) => setTo(e.target.value)} /></Field>
        </div>
        {r && r.totals.length > 0 && (
          <div className="kt-stats">
            {r.totals.map((t) => <Stat key={t.currency} label={`${t.currency} · ${k.deals(t.deals)}`} value={money(t.amount, t.currency)} />)}
          </div>
        )}
        {r && r.missing > 0 && <Callout tone="warning">{k.missingCommission(r.missing)}</Callout>}
      </div>
      {!ok ? null : report.isLoading ? <div className="card-note"><Skeleton lines={3} /></div> : report.error ? <KtError error={report.error} onRetry={() => report.refetch()} />
        : !r || r.items.length === 0 ? <EmptyState title={k.noCommission} /> : (
          <table className="table">
            <thead><tr><th>{k.colStudent}</th><th>{k.colNumber}</th><th>{k.colPlan}</th><th>{k.colStatus}</th><th>{k.colSignedOn}</th><th className="num">{k.colCommission}</th></tr></thead>
            <tbody>
              {r.items.map((it) => (
                <tr key={it.dealId}>
                  <td>{it.student}</td>
                  <td className="tnum kt-nowrap">{localNumber(it.koreanNumber) || '-'}</td>
                  <td>{it.plan || '-'}</td>
                  <td><StatusBadge status={it.status} /></td>
                  <td className="kt-nowrap">{it.signedOn}</td>
                  <td className="num">{it.amount === null ? <span className="kt-urgent small">{k.commissionNone}</span> : money(it.amount, it.currency)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
    </Card>
  );
}

/* ───────────── Settings ───────────── */

export function SettingsTab({ me }: { me: KtMe }) {
  const k = useKtT();
  const settings = useKtSettings();
  return (
    <div className="stack">
      <PayToCard />
      {settings.isLoading ? <Skeleton lines={4} /> : settings.error || !settings.data ? <KtError error={settings.error} onRetry={() => settings.refetch()} />
        : <SettingsForm key={JSON.stringify(settings.data)} value={settings.data} canEdit={me.can.settings} />}
      {!me.can.settings && <p className="muted small">{k.settingsHint}</p>}
    </div>
  );
}

type SettingsPart = 'help' | 'reminders' | 'bills' | 'requests' | 'bitrix';

function SettingsForm({ value, canEdit }: { value: KtSettings; canEdit: boolean }) {
  const k = useKtT();
  const qc = useQueryClient();
  const toast = useToast();
  const [s, setS] = useState<KtSettings>(value);
  // Lists are edited as text: stage IDs by commas, cancel reasons one a line.
  const [stages, setStages] = useState(value.requests.stageIds.join(', '));
  const [reasons, setReasons] = useState(value.requests.cancelReasons.join('\n'));
  const [busy, setBusy] = useState<SettingsPart | null>(null);
  const [err, setErr] = useState<{ part: SettingsPart; error: unknown } | null>(null);
  const reasonList = reasons.split('\n').map((x) => x.trim()).filter(Boolean);
  const stageList = stages.split(',').map((x) => x.trim()).filter(Boolean);
  const requests = { ...s.requests, stageIds: stageList, cancelReasons: reasonList };
  const changed = (part: SettingsPart) => JSON.stringify(part === 'requests' ? requests : s[part]) !== JSON.stringify(value[part]);
  const save = async (part: SettingsPart) => {
    setBusy(part); setErr(null);
    try {
      await api.put(`${K}/settings`, { [part]: part === 'requests' ? requests : s[part] });
      toast(k.settingsSaved);
      qc.invalidateQueries({ queryKey: ['kt', 'settings'] });
    } catch (e) { setErr({ part, error: e }); } finally { setBusy(null); }
  };
  const set = <P extends keyof KtSettings>(part: P, patch: Partial<KtSettings[P]>) => setS((x) => ({ ...x, [part]: { ...x[part], ...patch } }));
  const int = (v: string, min: number, max: number) => Math.min(max, Math.max(min, Math.round(Number(v) || 0)));
  const footer = (part: SettingsPart, ok = true) => canEdit && (
    <div className="stack-sm">
      {err?.part === part && <KtError error={err.error} />}
      <div className="row-actions"><span className="grow" />
        <button className="btn btn-primary btn-sm" disabled={busy !== null || !changed(part) || !ok} onClick={() => save(part)}>{k.save}</button>
      </div>
    </div>
  );
  return (
    <>
      <Card title={k.sHelp}>
        <fieldset className="stack card-note kt-fieldset" disabled={!canEdit}>
          <div className="form-grid">
            <Field label={k.sAgentName}><input value={s.help.agentName} maxLength={200} onChange={(e) => set('help', { agentName: e.target.value })} /></Field>
            <Field label={k.sPhone}><input value={s.help.phone} maxLength={200} onChange={(e) => set('help', { phone: e.target.value })} /></Field>
            <Field label={k.sFacebook}><input value={s.help.facebook} maxLength={200} onChange={(e) => set('help', { facebook: e.target.value })} /></Field>
            <Field label={k.sKakao}><input value={s.help.kakao} maxLength={200} onChange={(e) => set('help', { kakao: e.target.value })} /></Field>
          </div>
          <Field label={k.sHelpNote} wide><textarea rows={2} maxLength={1000} value={s.help.note} onChange={(e) => set('help', { note: e.target.value })} /></Field>
          {footer('help')}
        </fieldset>
      </Card>
      <Card title={k.sReminders}>
        <fieldset className="stack card-note kt-fieldset" disabled={!canEdit}>
          <div className="form-grid">
            <Field label={k.sDaysBefore}><input type="number" min={0} max={14} value={s.reminders.daysBefore} onChange={(e) => set('reminders', { daysBefore: int(e.target.value, 0, 14) })} /></Field>
            <Field label={k.sOverdueDays}><input type="number" min={0} max={30} value={s.reminders.overdueDays ?? 3} onChange={(e) => set('reminders', { overdueDays: int(e.target.value, 0, 30) })} /></Field>
            <Field label={k.sHour}><input type="number" min={0} max={21} value={s.reminders.hour} onChange={(e) => set('reminders', { hour: int(e.target.value, 0, 21) })} /></Field>
            <Field label={k.sRenewal}><input type="number" min={0} max={120} value={s.reminders.renewalDays ?? 30} onChange={(e) => set('reminders', { renewalDays: int(e.target.value, 0, 120) })} /></Field>
          </div>
          <label className="check-row"><input type="checkbox" checked={s.reminders.onDueDay} onChange={(e) => set('reminders', { onDueDay: e.target.checked })} /> {k.sOnDueDay}</label>
          {footer('reminders')}
        </fieldset>
      </Card>
      <Card title={k.sBills}>
        <fieldset className="stack card-note kt-fieldset" disabled={!canEdit}>
          <label className="check-row"><input type="checkbox" checked={s.bills.earlierUnpaid === 'show'} onChange={(e) => set('bills', { earlierUnpaid: e.target.checked ? 'show' : 'hide' })} /> {k.sEarlier}</label>
          <p className="muted small">{k.sEarlierHint}</p>
          <Field label={k.sUndoHours}><input type="number" min={0} max={72} value={s.bills.markPaidUndoHours} onChange={(e) => set('bills', { markPaidUndoHours: int(e.target.value, 0, 72) })} /></Field>
          {footer('bills')}
        </fieldset>
      </Card>
      <Card title={k.sRequests}>
        <fieldset className="stack card-note kt-fieldset" disabled={!canEdit}>
          <label className="check-row"><input type="checkbox" checked={s.requests.open} onChange={(e) => set('requests', { open: e.target.checked })} /> {k.sOpen}</label>
          <label className="check-row"><input type="checkbox" checked={s.requests.requireContract} onChange={(e) => set('requests', { requireContract: e.target.checked })} /> {k.sRequireContract}</label>
          <label className="check-row"><input type="checkbox" checked={s.requests.fromKorea} onChange={(e) => set('requests', { fromKorea: e.target.checked })} /> {k.sFromKorea}</label>
          <Field label={k.sStages} wide><input value={stages} onChange={(e) => setStages(e.target.value)} placeholder="C1:PREPARATION, C1:EXECUTING" /></Field>
          <Field label={k.sFlightWarn}><input type="number" min={0} max={30} value={s.requests.flightWarnDays} onChange={(e) => set('requests', { flightWarnDays: int(e.target.value, 0, 30) })} /></Field>
          <Field label={k.sConsent} wide><textarea rows={3} maxLength={2000} value={s.requests.consentText} onChange={(e) => set('requests', { consentText: e.target.value })} /></Field>
          <Field label={k.sCancelReasons} wide><textarea rows={4} value={reasons} onChange={(e) => setReasons(e.target.value)} /></Field>
          {footer('requests', reasonList.length >= 1 && reasonList.length <= 20 && reasonList.every((x) => x.length <= 100) && stageList.length <= 50)}
        </fieldset>
      </Card>
      <Card title={k.sBitrix}>
        <fieldset className="stack card-note kt-fieldset" disabled={!canEdit}>
          <label className="check-row"><input type="checkbox" checked={s.bitrix.write} onChange={(e) => set('bitrix', { write: e.target.checked })} /> {k.sBitrixWrite}</label>
          <p className="muted small">{k.sBitrixHint}</p>
          {footer('bitrix')}
        </fieldset>
      </Card>
    </>
  );
}

function PayToLines({ p }: { p: KtPayTo | null }) {
  const k = useKtT();
  if (!p) return <span className="muted">-</span>;
  return (
    <dl className="fin-dl">
      <dt>{k.bank}</dt><dd>{p.bank || '-'}</dd>
      <dt>{k.accountName}</dt><dd>{p.accountName || '-'}</dd>
      <dt>{k.accountNumber}</dt><dd className="tnum">{p.accountNumber || '-'}</dd>
      <dt>{k.payNote}</dt><dd>{p.note || '-'}</dd>
    </dl>
  );
}

function PayToCard() {
  const k = useKtT();
  const { lang } = useT();
  const qc = useQueryClient();
  const toast = useToast();
  const pay = useKtPayTo();
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const act = async (c: KtPayToChange, what: 'approve' | 'cancel') => {
    setBusy(true); setErr(null);
    try {
      await api.post(`${K}/pay-to/changes/${c.id}/${what}`, {});
      toast(what === 'approve' ? k.approved : k.cancelledChange);
      qc.invalidateQueries({ queryKey: ['kt', 'payto'] });
      qc.invalidateQueries({ queryKey: ['kt', 'me'] });
    } catch (e) { setErr(e); } finally { setBusy(false); }
  };
  const d = pay.data;
  return (
    <Card title={k.payTo} actions={d?.canRequest && !d.pending && !asking ? <button className="btn btn-sm" onClick={() => setAsking(true)}><Pencil size={14} />{k.askChange}</button> : undefined}>
      <div className="stack card-note">
        <p className="muted small">{k.payToHint}</p>
        {pay.isLoading ? <Skeleton lines={2} /> : pay.error || !d ? <KtError error={pay.error} onRetry={() => pay.refetch()} /> : (
          <>
            {d.current ? <PayToLines p={d.current} /> : <Callout tone="warning">{k.payToNone}</Callout>}
            {d.changedAt && <p className="muted small">{k.changedAt(whenText(d.changedAt, lang))}</p>}
            {d.pending && (
              <Callout tone="warning" title={k.pendingTitle}>
                <div className="stack-sm">
                  <div className="kt-payto-diff">
                    <div><div className="eyebrow">{k.changeStatus.live}</div><PayToLines p={d.pending.old} /></div>
                    <div><div className="eyebrow">{k.changeStatus.pending}</div><PayToLines p={d.pending.new} /></div>
                  </div>
                  <p className="small">{k.askedBy(d.pending.requestedBy)} · {whenText(d.pending.requestedAt, lang)} · {k.reason}: {d.pending.reason}</p>
                  <p className="small">
                    {k.goesLive(whenText(d.pending.effectiveAt, lang))}
                    {d.pending.needsApproval && (d.pending.approvedBy ? ` · ${k.approvedBy(d.pending.approvedBy)}` : ` · ${k.needsApproval}`)}
                  </p>
                  <div className="row-actions">
                    {d.canApprove && <button className="btn btn-primary btn-sm" disabled={busy} onClick={() => act(d.pending!, 'approve')}><Check size={14} />{k.approve}</button>}
                    {d.canCancel && <button className="btn btn-danger-soft btn-sm" disabled={busy} onClick={() => act(d.pending!, 'cancel')}><X size={14} />{k.cancelChange}</button>}
                  </div>
                </div>
              </Callout>
            )}
            {!!err && <KtError error={err} />}
            {asking && <AskPayTo current={d.current} onDone={() => setAsking(false)} />}
            {d.history.length > 0 && (
              <details>
                <summary className="small">{k.history} ({d.history.length})</summary>
                <table className="table">
                  <tbody>
                    {d.history.map((c) => (
                      <tr key={c.id}>
                        <td className="kt-nowrap muted small">{whenText(c.requestedAt, lang)}</td>
                        <td><Badge tone={c.status === 'live' ? 'success' : 'neutral'}>{k.changeStatus[c.status]}</Badge></td>
                        <td>{c.new.bank} · <span className="tnum">{c.new.accountNumber}</span></td>
                        <td className="muted small">{k.askedBy(c.requestedBy)}{c.approvedBy ? ` · ${k.approvedBy(c.approvedBy)}` : ''}{c.cancelledBy ? ` · ${c.cancelledBy}` : ''} · {c.reason}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </details>
            )}
          </>
        )}
      </div>
    </Card>
  );
}

function AskPayTo({ current, onDone }: { current: KtPayTo | null; onDone: () => void }) {
  const k = useKtT();
  const qc = useQueryClient();
  const toast = useToast();
  const [x, setX] = useState({ bank: current?.bank || '', accountName: current?.accountName || '', accountNumber: '', note: current?.note || '', reason: '' });
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const ok = !!x.bank.trim() && !!x.accountName.trim() && !!x.accountNumber.trim() && !!x.reason.trim();
  const send = async () => {
    setBusy(true); setErr(null);
    try {
      await api.post(`${K}/pay-to/changes`, {
        bank: x.bank.trim(), accountName: x.accountName.trim(), accountNumber: x.accountNumber.trim(), note: x.note.trim(), reason: x.reason.trim(),
      });
      toast(k.changeAsked);
      qc.invalidateQueries({ queryKey: ['kt', 'payto'] });
      qc.invalidateQueries({ queryKey: ['kt', 'me'] });
      onDone();
    } catch (e) { setErr(e); } finally { setBusy(false); }
  };
  return (
    <div className="fin-act stack-sm">
      <h3 className="fin-h3">{k.askChange}</h3>
      <p className="muted small">{k.askChangeHint}</p>
      <div className="form-grid">
        <Field label={k.bank}><input value={x.bank} onChange={(e) => setX({ ...x, bank: e.target.value })} /></Field>
        <Field label={k.accountName}><input value={x.accountName} onChange={(e) => setX({ ...x, accountName: e.target.value })} /></Field>
        <Field label={k.accountNumber}><input value={x.accountNumber} autoComplete="off" onChange={(e) => setX({ ...x, accountNumber: e.target.value })} /></Field>
        <Field label={k.payNote}><input value={x.note} onChange={(e) => setX({ ...x, note: e.target.value })} /></Field>
      </div>
      <Field label={k.reason} wide><input value={x.reason} onChange={(e) => setX({ ...x, reason: e.target.value })} /></Field>
      {!!err && <KtError error={err} />}
      <div className="row-actions"><span className="grow" />
        <button className="btn" disabled={busy} onClick={onDone}>{k.cancel}</button>
        <button className="btn btn-primary" disabled={busy || !ok} onClick={send}>{k.askChange}</button>
      </div>
    </div>
  );
}
