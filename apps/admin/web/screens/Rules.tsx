// Settings → Rules: amounts, days and rights the company changes itself. One group is open at a time, a row reads as a
// sentence, and a change is asked about once with the old and the new value.
import { useEffect, useState, type ReactNode } from 'react';
import { useSearchParams } from 'react-router';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ChevronRight, Pencil } from 'lucide-react';
import type { OrgSetting } from '@eduline/api';
import { api } from '../api';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import { inLang, useOrgSettings } from '../rules';
import { useRulesText } from '../rulesText';
import { RULE_EDITORS } from '../rules/editors';
import { useShown } from '../searchShow';
import { ErrorBox, Modal, Skeleton, useToast } from '../components/ui';

const MONEY: Record<string, string> = { KRW: '₩', MNT: '₮' };

export function useShow() {
  const w = useRulesText();
  const { lang } = useT();
  return (s: OrgSetting, value: unknown): ReactNode => {
    if (RULE_EDITORS[s.kind]) return RULE_EDITORS[s.kind].show(value, lang);
    if (s.kind === 'switch') return value ? w.on : w.off;
    if (s.kind === 'choice') { const o = s.options.find((x) => x.id === value); return o ? inLang(o.label, lang) : String(value); }
    if (s.kind === 'number') {
      const n = Number(value).toLocaleString('en-US');
      return MONEY[s.unit] ? (s.unit === 'KRW' ? `₩${n}` : `${n}₮`) : s.unit === '%' ? `${n}%` : `${n} ${w.units[s.unit] ?? s.unit}`.trim();
    }
    return String(value);
  };
}

export function RulesScreen() {
  const w = useRulesText();
  const { lang } = useT();
  const q = useOrgSettings();
  const show = useShow();
  const wanted = useSearchParams()[0].get('group'); // from the screen a setting belongs to, or the search (?show= is the setting)
  const [open, setOpen] = useState<string | null>(wanted);
  useEffect(() => { if (wanted) setOpen(wanted); }, [wanted]);
  useShown((key) => document.getElementById(`rule-${key}`), q.data && (!wanted || open === wanted));
  const [editing, setEditing] = useState<OrgSetting | null>(null);
  if (q.isLoading) return <Skeleton lines={6} />;
  if (q.error) return <ErrorBox error={q.error} onRetry={() => q.refetch()} />;
  const groups = q.data!.groups.map((g) => ({ ...g, items: q.data!.items.filter((s) => s.group === g.id) })).filter((g) => g.items.length);
  const current = open ?? groups[0]?.id;
  const row = (s: OrgSetting) => (
    <li key={s.key} id={`rule-${s.key}`} className={RULE_EDITORS[s.kind]?.wide ? 'rule-row rule-wide' : 'rule-row'}>
      <div className="rule-text">
        <b>{inLang(s.label, lang)}</b>
        {inLang(s.hint, lang) && <span className="muted small">{inLang(s.hint, lang)}</span>}
        {s.updatedBy && s.updatedAt && <span className="muted small">{w.changedBy(s.updatedBy, shortDate(s.updatedAt, lang))}</span>}
      </div>
      <div className="rule-value">{show(s, s.value)}</div>
      {s.canEdit && <button className="btn btn-sm" onClick={() => setEditing(s)} aria-label={`${w.edit}: ${inLang(s.label, lang)}`}><Pencil size={14} /> {w.edit}</button>}
    </li>
  );
  return (
    <div className="stack">
      <p className="page-sub">{w.intro}</p>
      {groups.map((g) => {
        const isOpen = current === g.id;
        // What this person can change comes first; the rest only informs
        const mine = g.items.filter((s) => s.canEdit), others = g.items.filter((s) => !s.canEdit);
        return (
          <section key={g.id} className="rule-group">
            <button className="rule-head" aria-expanded={isOpen} onClick={() => setOpen(isOpen ? '' : g.id)}>
              <ChevronRight size={16} className="rule-chev" /><h2>{inLang(g.label, lang)}</h2><span className="muted small">{g.items.length}</span>
            </button>
            {isOpen && (
              <div className="rule-body">
                {mine.length > 0 && <ul className="rule-list">{mine.map(row)}</ul>}
                {others.length > 0 && (mine.length ? (
                  <details className="rule-others"><summary>{w.others(others.length)}</summary><ul className="rule-list">{others.map(row)}</ul></details>
                ) : <ul className="rule-list">{others.map(row)}</ul>)}
              </div>
            )}
          </section>
        );
      })}
      {editing && <RuleDialog setting={editing} onClose={() => setEditing(null)} />}
    </div>
  );
}

/** One setting's dialog: also opened from the screens a setting belongs to, so people needn't look for it here. */
export function RuleDialog({ setting: s, onClose }: { setting: OrgSetting; onClose: () => void }) {
  const w = useRulesText();
  const { lang } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const show = useShow();
  const [v, setV] = useState<unknown>(s.kind === 'number' ? String(s.value) : s.value);
  const value = s.kind === 'number' ? Number(String(v).replace(/[\s,]/g, '')) : v;
  const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);
  const bad = s.kind === 'number' ? String(v).trim() === '' || Number.isNaN(value) || (value as number) < s.min || (s.max > 0 && (value as number) > s.max) : s.kind === 'text' ? !String(v).trim() : false;
  const done = { onSuccess: () => { qc.invalidateQueries({ queryKey: ['org-settings'] }); toast(w.saved); onClose(); }, onError: (e: Error) => toast(e.message, 'error') };
  const save = useMutation({ mutationFn: () => api.put(`/api/settings/${s.key}`, { value }), ...done });
  const reset = useMutation({ mutationFn: () => api.del(`/api/settings/${s.key}`), ...done });
  const E = RULE_EDITORS[s.kind];
  const busy = save.isPending || reset.isPending;
  const known = E || ['number', 'switch', 'text', 'choice'].includes(s.kind);
  return (
    <Modal title={inLang(s.label, lang)} size={E?.wide ? 'lg' : 'sm'} onClose={onClose} footer={(
      <>
        {!same(s.value, s.default) && <button className="btn btn-ghost" disabled={busy} title={E ? undefined : w.resetHint(String(show(s, s.default)))} onClick={() => reset.mutate()}>{w.reset}</button>}
        <button className="btn" onClick={onClose}>{w.cancel}</button>
        <button className="btn btn-primary" disabled={busy || bad || !known || same(value, s.value)} onClick={() => save.mutate()}>{w.save}</button>
      </>
    )}>
      <div className="stack">
        {inLang(s.hint, lang) && <p className="muted">{inLang(s.hint, lang)}</p>}
        {E ? <E.Form setting={s} value={v} onChange={setV} /> : !known ? <p>{w.noEditor}</p>
          : s.kind === 'number' ? (
            <label className="form-row"><span className="form-label">{w.to}{s.unit && ` (${w.units[s.unit] ?? s.unit})`}</span>
              <input inputMode="decimal" autoFocus value={String(v)} aria-invalid={bad} onChange={(e) => setV(e.target.value)} />
            </label>
          ) : s.kind === 'switch' ? (
            <div className="segmented">
              {[true, false].map((x) => <button key={String(x)} type="button" className={v === x ? 'on' : ''} aria-pressed={v === x} onClick={() => setV(x)}>{x ? w.on : w.off}</button>)}
            </div>
          ) : s.kind === 'choice' ? (
            <label className="form-row"><span className="form-label">{w.to}</span>
              <select value={String(v)} onChange={(e) => setV(e.target.value)}>{s.options.map((o) => <option key={o.id} value={o.id}>{inLang(o.label, lang)}</option>)}</select>
            </label>
          ) : <label className="form-row"><span className="form-label">{w.to}</span><textarea rows={4} value={String(v)} onChange={(e) => setV(e.target.value)} /></label>}
        {!same(value, s.value) && !bad && !E && <p>{w.from}: <s>{show(s, s.value)}</s> → <b>{show(s, value)}</b></p>}
        <p className="muted small">{w.fromNow}</p>
      </div>
    </Modal>
  );
}
