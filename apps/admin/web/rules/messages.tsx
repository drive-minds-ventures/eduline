// The editors of Settings → Rules → Messages to students: working hours per office, which alerts are urgent, and what the
// student reads at each step.
import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Bell, BellOff, Pencil, Search } from 'lucide-react';
import type { StudentStepGroup as StepGroup } from '@eduline/api';
import { api } from '../api';
import { messageWords, useMessageText } from '../messageText';
import type { StepWords } from '../../shared/turns';
import { Badge, ErrorBox, Skeleton } from '../components/ui';
import type { RuleEditor } from './editors';

const words = (lang: string) => messageWords[lang as 'mn'] ?? messageWords.mn;

/* ───────────── Working hours ───────────── */

interface Office { days: number[]; from: string; to: string }
type Hours = Record<'mn' | 'kr', Office>;

/** "Да, Мя · 09:00–18:00"; five days in a row read as "Да–Ба". */
export function officeText(o: Office, names: string[]): string {
  const d = [...o.days].sort((a, b) => a - b);
  const row = d.length > 2 && d.every((x, i) => i === 0 || x === d[i - 1] + 1);
  return `${row ? `${names[d[0] - 1]}–${names[d[d.length - 1] - 1]}` : d.map((x) => names[x - 1]).join(', ')} · ${o.from}–${o.to}`;
}

export const alertHours: RuleEditor = {
  wide: true,
  show: (v, lang) => {
    const w = words(lang).hours, h = v as Hours;
    return <>{(['mn', 'kr'] as const).map((o) => <div key={o}>{w[o]}: <b>{officeText(h[o], w.days)}</b></div>)}</>;
  },
  Form: function HoursForm({ value, onChange }) {
    const w = useMessageText().hours;
    const h = value as Hours;
    const set = (o: 'mn' | 'kr', p: Partial<Office>) => onChange({ ...h, [o]: { ...h[o], ...p } });
    return (
      <div className="stack">
        {(['mn', 'kr'] as const).map((o) => (
          <fieldset key={o} className="msg-office">
            <legend>{w[o]}</legend>
            <div className="msg-days">
              {w.days.map((name, i) => {
                const on = h[o].days.includes(i + 1);
                return <button key={name} type="button" className={`chip ${on ? 'chip-on' : ''}`} aria-pressed={on}
                  onClick={() => set(o, { days: on ? h[o].days.filter((x) => x !== i + 1) : [...h[o].days, i + 1].sort((a, b) => a - b) })}>{name}</button>;
              })}
            </div>
            <div className="msg-times">
              <label className="form-row"><span className="form-label">{w.opens}</span><input type="time" value={h[o].from} onChange={(e) => set(o, { from: e.target.value })} /></label>
              <label className="form-row"><span className="form-label">{w.closes}</span><input type="time" value={h[o].to} onChange={(e) => set(o, { to: e.target.value })} /></label>
            </div>
            {!h[o].days.length && <p className="text-danger small" role="alert">{w.noDays}</p>}
            {h[o].from >= h[o].to && <p className="text-danger small" role="alert">{w.badTime}</p>}
          </fieldset>
        ))}
      </div>
    );
  },
};

/* ───────────── Urgent kinds ───────────── */

const KINDS = ['chat', 'consultant', 'meeting', 'contract', 'payment', 'kt', 'journey', 'school', 'training', 'reminder', 'news', 'announcement', 'other'];

export const alertKinds: RuleEditor = {
  wide: true,
  show: (v, lang) => {
    const w = words(lang), l = v as string[];
    return l.length ? <div className="msg-days">{KINDS.filter((k) => l.includes(k)).map((k) => <Badge key={k}>{w.kinds[k]}</Badge>)}</div> : w.kindsNone;
  },
  Form: function KindsForm({ value, onChange }) {
    const w = useMessageText();
    const l = value as string[];
    return (
      <div className="msg-kinds">
        {KINDS.map((k) => (
          <label key={k} className="check-row"><input type="checkbox" checked={l.includes(k)} onChange={(e) => onChange(KINDS.filter((x) => (x === k ? e.target.checked : l.includes(x))))} /> {w.kinds[k]}</label>
        ))}
      </div>
    );
  },
};

/* ───────────── What the student reads at each step ───────────── */

type Step = StepGroup['steps'][number];
type Turn = 'you' | 'us' | 'them';

/** The setting with one step changed: a step that says what it says by default isn't kept. */
export function withStep(all: StepWords, s: Pick<Step, 'stageId' | 'label' | 'waitingOn'>, label: string, waitingOn: string): StepWords {
  const next = { ...all };
  const words = { label: label.trim() === s.label ? '' : label.trim(), waitingOn: waitingOn === s.waitingOn ? '' : waitingOn };
  if (words.label || words.waitingOn) next[s.stageId] = words; else delete next[s.stageId];
  return next;
}

/** The steps to list: found by what the student reads (the default or the company's words), the Bitrix24 name or the part. */
export function findSteps(groups: StepGroup[], q: string, all: StepWords, changedOnly: boolean): StepGroup[] {
  const t = q.trim().toLowerCase();
  return groups.map((g) => ({ ...g, steps: g.steps.filter((s) => (!changedOnly || s.stageId in all)
    && (!t || [s.label, s.staffName, all[s.stageId]?.label || '', g.title, g.milestone].some((x) => x.toLowerCase().includes(t)))) })).filter((g) => g.steps.length);
}

export const studentSteps: RuleEditor = {
  wide: true,
  show: (v, lang) => words(lang).steps.changed(Object.keys(v as StepWords).length),
  Form: function StepsForm({ value, onChange }) {
    const w = useMessageText().steps;
    const all = value as StepWords;
    const q = useQuery({ queryKey: ['student-steps'], queryFn: () => api.get<{ groups: StepGroup[] }>('/api/student-steps'), staleTime: 300_000 });
    const [find, setFind] = useState('');
    const [changedOnly, setChangedOnly] = useState(false);
    const [editing, setEditing] = useState<string | null>(null);
    if (q.isLoading) return <Skeleton lines={8} />;
    if (q.error) return <ErrorBox error={q.error} onRetry={() => q.refetch()} />;
    const shown = findSteps(q.data!.groups, find, all, changedOnly);
    return (
      <div className="stack">
        <p className="muted small">{w.how}</p>
        <div className="msg-find">
          <label className="xsearch"><Search size={15} aria-hidden /><input value={find} onChange={(e) => setFind(e.target.value)} placeholder={w.search} aria-label={w.search} /></label>
          <label className="check-row"><input type="checkbox" checked={changedOnly} onChange={(e) => setChangedOnly(e.target.checked)} /> {w.changedOnly}</label>
        </div>
        {!shown.length && <p className="muted">{w.none}</p>}
        <div className="msg-steps">
          {shown.map((g, i) => (
            <section key={`${g.process}:${g.milestone}`}>
              {(i === 0 || shown[i - 1].title !== g.title) && <h3>{g.title}</h3>}
              <h4>{g.milestone}</h4>
              <ul>
                {g.steps.map((s) => <StepRow key={s.stageId} s={s} now={all[s.stageId]} open={editing === s.stageId}
                  onOpen={(o) => setEditing(o ? s.stageId : null)} onSave={(label, turn) => onChange(withStep(all, s, label, turn))} />)}
              </ul>
            </section>
          ))}
        </div>
      </div>
    );
  },
};

function StepRow({ s, now, open, onOpen, onSave }: { s: Step; now?: StepWords[string]; open: boolean; onOpen: (open: boolean) => void; onSave: (label: string, turn: string) => void }) {
  const w = useMessageText().steps;
  const label = now?.label || s.label;
  const turn = (now?.waitingOn || s.waitingOn) as Turn | '';
  const [text, setText] = useState(label);
  const bad = text.trim().length < 2 || text.trim().length > 80;
  const alerts = s.alert || (!!now?.waitingOn && now.waitingOn !== s.waitingOn && now.waitingOn === 'you');
  return (
    <li className={now ? 'msg-changed' : undefined}>
      <div className="msg-step">
        <div>
          <b>{label}</b>
          {now?.label && <span className="muted small"><s>{s.label}</s></span>}
          <span className="muted small">{w.staffName}: {s.staffName || s.stageId}</span>
        </div>
        <span className="msg-meta">
          {s.ended ? <Badge>{w.ended}</Badge> : turn && <Badge tone={turn === 'you' ? 'warning' : 'neutral'}>{w.turns[turn]}</Badge>}
          <span title={alerts ? w.alert : w.noAlert} aria-label={alerts ? w.alert : w.noAlert} role="img">{alerts ? <Bell size={15} /> : <BellOff size={15} className="muted" />}</span>
          {!open && <button type="button" className="btn btn-sm" aria-label={`${w.edit}: ${label}`} onClick={() => { setText(label); onOpen(true); }}><Pencil size={13} /> {w.edit}</button>}
        </span>
      </div>
      {open && (
        <div className="msg-edit">
          <label className="form-row"><span className="form-label">{w.reads}</span>
            <input autoFocus value={text} maxLength={80} aria-invalid={bad} onChange={(e) => { setText(e.target.value); const v = e.target.value.trim(); if (v.length >= 2) onSave(v, turn); }} />
            {bad && <span className="text-danger small" role="alert">{w.tooShort}</span>}
          </label>
          {!s.ended && (
            <div className="form-row"><span className="form-label">{w.turn}</span>
              <div className="segmented">{(['you', 'us', 'them'] as const).map((x) => <button key={x} type="button" className={turn === x ? 'on' : ''} aria-pressed={turn === x} onClick={() => onSave(label, x)}>{w.turns[x]}</button>)}</div>
            </div>
          )}
          <div className="row-actions">
            <button type="button" className="btn btn-sm btn-primary" disabled={bad} onClick={() => onOpen(false)}>{w.done}</button>
            {now && <button type="button" className="btn btn-sm btn-ghost" onClick={() => { onSave(s.label, s.waitingOn); setText(s.label); }}>{w.back}</button>}
          </div>
        </div>
      )}
    </li>
  );
}
