// The editors of the settings of the customer centre, office hours, days per stage and who sees sensitive data
// (Settings → Rules). Each value's shape is checked by the server (crm/customers.go, stage_days.go, access.go,
// platform/workhours).
import { useState, type ReactNode } from 'react';
import { ChevronRight, Plus, RotateCcw, X } from 'lucide-react';
import { TEAMS } from '../../shared/teams';
import { ALL_GROUPS } from '../../shared/perms';
import { nice } from '../../shared/text';
import type { Pipeline } from '../../shared/portal';
import { useT } from '../i18n';
import { usePortal } from '../lib';
import { OFFICE_WORDS, useOfficeRules } from '../officeRulesText';
import { ownStages, stageGroups, type StageDays } from '../stageDays';
import { Segmented, Skeleton, plainStage } from '../components/ui';
import type { RuleEditor } from './editors';

const words = (lang: string) => OFFICE_WORDS[lang as keyof typeof OFFICE_WORDS] || OFFICE_WORDS.en;
const without = <T,>(list: T[], i: number) => list.filter((_, j) => j !== i);
const put = <T,>(list: T[], i: number, x: Partial<T>) => list.map((y, j) => (j === i ? { ...y, ...x } : y));

/* ───────────── office hours ───────────── */

interface Office { days: number[]; open: string; close: string; lunchFrom: string; lunchTo: string; meetingMinutes: number; holidays: { date: string; name: string }[] }
type Offices = { mn: Office; kr: Office };

const officeHours: RuleEditor = {
  wide: true,
  show: (value, lang) => {
    const w = words(lang);
    return <ul className="rule-lines">{(['mn', 'kr'] as const).map((k) => {
      const o = (value as Offices)[k];
      return <li key={k}><b>{w.offices[k]}</b> {o.days.map((d) => w.days[d - 1]).join(', ')} · {o.open}–{o.close} · {o.lunchFrom ? `${w.lunch.toLowerCase()} ${o.lunchFrom}–${o.lunchTo}` : w.noLunch} · {w.meeting.toLowerCase()} {w.min(o.meetingMinutes)}{o.holidays.length > 0 && ` · ${w.holidayN(o.holidays.length)}`}</li>;
    })}</ul>;
  },
  Form: ({ value, onChange }) => {
    const w = useOfficeRules();
    const [at, setAt] = useState<'mn' | 'kr'>('mn');
    const all = value as Offices; const o = all[at];
    const set = (x: Partial<Office>) => onChange({ ...all, [at]: { ...o, ...x } });
    const time = (label: string, key: 'open' | 'close' | 'lunchFrom' | 'lunchTo') => <label className="form-row"><span className="form-label">{label}</span><input type="time" value={o[key]} onChange={(e) => set({ [key]: e.target.value })} /></label>;
    return (
      <div className="stack">
        <Segmented value={at} onChange={setAt} options={[{ value: 'mn', label: w.offices.mn }, { value: 'kr', label: w.offices.kr }]} />
        <div className="form-row"><span className="form-label">{w.workDays}</span>
          <div className="cc-chips">{w.days.map((d, i) => {
            const on = o.days.includes(i + 1);
            return <button key={d} type="button" className={`cc-chip ${on ? 'on' : ''}`} aria-pressed={on} onClick={() => set({ days: on ? o.days.filter((x) => x !== i + 1) : [...o.days, i + 1].sort((a, b) => a - b) })}>{d}</button>;
          })}</div>
        </div>
        <div className="rule-times">{time(w.open, 'open')}{time(w.close, 'close')}
          <label className="form-row"><span className="form-label">{w.meeting}</span>
            <select value={o.meetingMinutes} onChange={(e) => set({ meetingMinutes: Number(e.target.value) })}>{[...new Set([15, 20, 30, 45, 60, 90, o.meetingMinutes])].sort((a, b) => a - b).map((n) => <option key={n} value={n}>{w.min(n)}</option>)}</select>
          </label>
        </div>
        <label className="check"><input type="checkbox" checked={!!o.lunchFrom} onChange={(e) => set(e.target.checked ? { lunchFrom: '13:00', lunchTo: '14:00' } : { lunchFrom: '', lunchTo: '' })} />{w.lunch}</label>
        {o.lunchFrom && <div className="rule-times">{time(w.from, 'lunchFrom')}{time(w.to, 'lunchTo')}</div>}
        <div className="form-row"><span className="form-label">{w.holidays}</span>
          {!o.holidays.length && <span className="muted small">{w.noHolidays}</span>}
          {o.holidays.map((h, i) => (
            <div key={i} className="rule-line">
              <input type="date" aria-label={w.date} value={h.date} onChange={(e) => set({ holidays: put(o.holidays, i, { date: e.target.value }) })} />
              <input className="grow" aria-label={w.name} placeholder={w.holidayPh} value={h.name} onChange={(e) => set({ holidays: put(o.holidays, i, { name: e.target.value }) })} />
              <button type="button" className="icon-btn" aria-label={`${w.remove}: ${h.name || h.date}`} onClick={() => set({ holidays: without(o.holidays, i) })}><X size={16} /></button>
            </div>
          ))}
          <button type="button" className="btn btn-sm rule-add" onClick={() => set({ holidays: [...o.holidays, { date: '', name: '' }] })}><Plus size={14} /> {w.add}</button>
        </div>
      </div>
    );
  },
};

/* ───────────── who sees which sensitive data ───────────── */

type Matrix = Record<string, string[]>;

const sensitiveMatrix: RuleEditor = {
  wide: true,
  show: (value, lang) => {
    const w = words(lang); const m = value as Matrix;
    return <ul className="rule-lines">{TEAMS.map((t) => <li key={t.id}><b>{t.name[lang as 'mn'] || t.name.en}</b> {ALL_GROUPS.filter((g) => m[t.id]?.includes(g)).map((g) => w.groups[g]).join(' · ') || <span className="muted">{w.nothing}</span>}</li>)}</ul>;
  },
  Form: ({ value, onChange }) => {
    const w = useOfficeRules(); const { lang } = useT();
    const m = value as Matrix;
    const flip = (team: string, g: string) => onChange({ ...m, [team]: ALL_GROUPS.filter((x) => (x === g) !== !!m[team]?.includes(x)) });
    return (
      <div className="table-wrap"><table className="table rule-matrix">
        <thead><tr><th>{w.team}</th>{ALL_GROUPS.map((g) => <th key={g}>{w.groups[g]}</th>)}</tr></thead>
        <tbody>{TEAMS.map((t) => (
          <tr key={t.id}><td><b>{t.name[lang]}</b></td>{ALL_GROUPS.map((g) => (
            <td key={g}><input type="checkbox" aria-label={`${t.name[lang]}: ${w.groups[g]}`} checked={!!m[t.id]?.includes(g)} onChange={() => flip(t.id, g)} /></td>
          ))}</tr>
        ))}</tbody>
      </table></div>
    );
  },
};

/* ───────────── the customer centre's channels and reasons ───────────── */

interface Source { source: string; name: string; side: 'mn' | 'kr' }

const customerSources: RuleEditor = {
  wide: true,
  show: (value, lang) => {
    const w = words(lang);
    return <ul className="rule-lines">{(['mn', 'kr'] as const).map((k) => <li key={k}><b>{w.sides[k]}</b> {(value as Source[]).filter((x) => x.side === k).map((x) => x.name).join(', ') || '-'}</li>)}</ul>;
  },
  Form: ({ value, onChange }) => {
    const w = useOfficeRules();
    const list = value as Source[];
    return (
      <div className="stack">
        {list.map((x, i) => (
          <div key={i} className="rule-line">
            <label className="form-row grow"><span className="form-label">{w.channel}</span><input value={x.name} onChange={(e) => onChange(put(list, i, { name: e.target.value }))} /></label>
            <label className="form-row"><span className="form-label">{w.side}</span><select value={x.side} onChange={(e) => onChange(put(list, i, { side: e.target.value as 'mn' | 'kr' }))}><option value="mn">{w.sides.mn}</option><option value="kr">{w.sides.kr}</option></select></label>
            <label className="form-row"><span className="form-label">{w.source}</span><input value={x.source} onChange={(e) => onChange(put(list, i, { source: e.target.value.trim() }))} /></label>
            <button type="button" className="icon-btn" aria-label={`${w.remove}: ${x.name}`} onClick={() => onChange(without(list, i))}><X size={16} /></button>
          </div>
        ))}
        <button type="button" className="btn btn-sm rule-add" onClick={() => onChange([...list, { source: '', name: '', side: 'mn' }])}><Plus size={14} /> {w.add}</button>
      </div>
    );
  },
};

interface Reason { label: string; lost: boolean }

const customerReasons: RuleEditor = {
  wide: true,
  show: (value) => (value as Reason[]).map((x) => x.label).join(' · '),
  Form: ({ value, onChange }) => {
    const w = useOfficeRules();
    const list = value as Reason[];
    return (
      <div className="stack">
        {list.map((x, i) => (
          <div key={i} className="rule-line">
            <label className="form-row grow"><span className="form-label">{w.reason}</span><input value={x.label} maxLength={80} onChange={(e) => onChange(put(list, i, { label: e.target.value }))} /></label>
            <label className="form-row"><span className="form-label">{w.counts}</span><select value={x.lost ? '1' : ''} onChange={(e) => onChange(put(list, i, { lost: !!e.target.value }))}><option value="">{w.told}</option><option value="1">{w.lost}</option></select></label>
            <button type="button" className="icon-btn" aria-label={`${w.remove}: ${x.label}`} onClick={() => onChange(without(list, i))}><X size={16} /></button>
          </div>
        ))}
        <button type="button" className="btn btn-sm rule-add" onClick={() => onChange([...list, { label: '', lost: false }])}><Plus size={14} /> {w.add}</button>
      </div>
    );
  },
};

/* ───────────── days per stage ───────────── */

const stageDaysEditor: RuleEditor = {
  wide: true,
  show: (value, lang) => words(lang).stagesOwn((value as StageDays).days, Object.keys((value as StageDays).stages).length),
  Form: ({ value, onChange }) => {
    const w = useOfficeRules(); const { t, lang } = useT();
    const portal = usePortal().data;
    const v = value as StageDays;
    if (!portal) return <Skeleton lines={4} />;
    const own = (id: string, n: number | undefined) => {
      const stages = { ...v.stages };
      if (n === undefined || n === v.days) delete stages[id]; else stages[id] = n;
      onChange({ ...v, stages });
    };
    const pipe = (p: Pipeline) => (
      <div key={`${p.entityTypeId}:${p.categoryId}`} className="rule-pipe">
        <b className="small muted">{nice(p.name)}</b>
        {p.stages.filter((s) => s.semantics === 'process').map((s) => {
          const mine = v.stages[s.id];
          return (
            <div key={s.id} className={`rule-stage ${mine === undefined ? '' : 'rule-own'}`}>
              <span>{plainStage(nice(s.name))}</span>
              {mine !== undefined && <button type="button" className="icon-btn icon-btn-sm" title={w.back(v.days)} aria-label={`${s.name}: ${w.back(v.days)}`} onClick={() => own(s.id, undefined)}><RotateCcw size={14} /></button>}
              <button type="button" className={`chip ${mine === 0 ? 'chip-on' : ''}`} title={w.neverHint} aria-pressed={mine === 0} onClick={() => own(s.id, mine === 0 ? undefined : 0)}>{w.never}</button>
              <input inputMode="numeric" aria-label={`${s.name}, ${w.day}`} placeholder={mine === 0 ? '–' : String(v.days)} value={mine ? String(mine) : ''}
                onChange={(e) => own(s.id, Math.min(365, Number(e.target.value.replace(/\D/g, ''))) || undefined)} />
            </div>
          );
        })}
      </div>
    );
    const fold = (title: ReactNode, pipes: Pipeline[]) => {
      const n = ownStages(pipes, v);
      return (
        <details className="rule-fold">
          <summary><ChevronRight size={15} className="rule-chev" /><b>{title}</b>{n > 0 && <span className="rule-own-n">{w.own(n)}</span>}</summary>
          {pipes.map(pipe)}
        </details>
      );
    };
    return (
      <div className="stack">
        <label className="form-row"><span className="form-label">{w.usual}</span>
          <span className="rule-line"><input className="rule-days" inputMode="numeric" value={v.days || ''} onChange={(e) => onChange({ ...v, days: Math.min(365, Number(e.target.value.replace(/\D/g, ''))) })} /> {w.day}</span>
          <span className="muted small">{w.usualHint}</span>
        </label>
        {stageGroups(portal.pipelines).map((g) => (
          <section key={g.phase} className="rule-phase">
            <h3>{g.phase === 'other' ? w.other : g.phase === 'deal' ? w.before : w.after} {g.phase !== 'other' && <span className={`phase-tag phase-${g.phase}`}>{g.phase === 'deal' ? t.phaseDeal : t.phaseSpa}</span>}</h3>
            {g.teams.map((x) => <div key={x.team?.id || 'other'}>{fold(x.team ? x.team.name[lang] : w.other, x.pipelines)}</div>)}
          </section>
        ))}
      </div>
    );
  },
};

export const OFFICE_EDITORS: Record<string, RuleEditor> = {
  office_hours: officeHours, sensitive_matrix: sensitiveMatrix, customer_sources: customerSources, customer_reasons: customerReasons, stage_days: stageDaysEditor,
};
