// The student card as each person likes it: how it opens, my key fields on top, which sections start open and in what
// order. The "Do now" part, the contract and the fee are not in any of these lists: they always come first.
import { useMemo, useState, type ReactNode } from 'react';
import { Check, Pencil, Search, X } from 'lucide-react';
import { Modal } from '../components/ui';
import { FieldLabel } from '../components/Field';
import { EditableField, type Rec } from '../components/RecordView';
import { usePrefs } from '../prefs/store';
import type { CardPrefs } from '../prefs/data';
import { fieldDef, usePortal, type Me } from '../lib';
import { visibleFields } from '../sheet';
import { isHiddenField } from '../../shared/fieldmeta';
import { nice } from '../../shared/text';
import { inOrder, obj, oneOf, strings } from './clean';
import { useRemembered } from './remember';
import { OrderList } from './OrderList';
import { useDT } from './text';

export const SECTIONS = ['map', 'req', 'info', 'docs', 'notes', 'app'] as const;
export type SectionId = (typeof SECTIONS)[number];
export const CARD_OPEN = ['narrow', 'wide', 'page'] as const;
export const MAX_KEY = 8;

export function cleanCard(v: unknown) {
  const c = obj(v) as CardPrefs;
  return {
    open: oneOf(c.open, CARD_OPEN, 'narrow'),
    sections: Array.isArray(c.sections) ? strings(c.sections) : undefined,
    order: strings(c.order), groups: strings(c.groups),
    fieldsFor: (key: string) => strings(obj(c.fields)[key]).slice(0, MAX_KEY),
  };
}
export function useCard() {
  const [data, set] = usePrefs('data');
  const put = (p: Partial<CardPrefs>) => set((d) => ({ card: { ...(obj(d.card) as CardPrefs), ...p } }));
  return {
    ...cleanCard(data.card), put,
    setFields: (key: string, codes: string[]) => set((d) => {
      const card = obj(d.card) as CardPrefs; const { [key]: _was, ...rest } = obj(card.fields);
      return { card: { ...card, fields: codes.length ? { ...rest, [key]: codes.slice(0, MAX_KEY) } : rest } };
    }),
  };
}
export const fieldsKey = (team: string | undefined, et: number) => `${team || 'all'}:${et}`;

/** Which folded sections of the card are open: the ones chosen in the panel, else as they were left on the last card. */
export function useCardFolds() {
  const { sections } = useCard();
  const [kept, setKept] = useRemembered<string[]>('card/open', []);
  const [local, setLocal] = useState<string[] | null>(null);
  const open = sections ? local ?? sections : kept;
  const put = (next: string[]) => (sections ? setLocal(next) : setKept(next));
  return { has: (id: string) => open.includes(id), set: (id: string, on: boolean) => put(on ? [...open.filter((x) => x !== id), id] : open.filter((x) => x !== id)) };
}
export type CardFolds = ReturnType<typeof useCardFolds>;

/** The card's information sections in my order. */
export function Ordered({ saved, items }: { saved: string[]; items: { id: string; node: ReactNode }[] }) {
  return <>{inOrder(items, saved, (x) => x.id).map((x) => x.node)}</>;
}

/** "My key fields": up to eight fields at the top of the card, changed in place like everywhere else. */
export function KeyFields({ r, me, team }: { r: Rec; me: Me; team?: string }) {
  const t = useDT();
  const portal = usePortal().data;
  const card = useCard();
  const [picking, setPicking] = useState(false);
  const key = fieldsKey(team, r.entityTypeId);
  // Only what the server sent for this person: a hidden field isn't in values, or is named in hidden
  const codes = card.fieldsFor(key).filter((c) => c in r.values && !r.hidden.includes(c) && !!fieldDef(portal, r.entityTypeId, c) && !isHiddenField(fieldDef(portal, r.entityTypeId, c)));
  if (!codes.length) return null;
  return (
    <section className="key-fields" aria-label={t.keyFields}>
      <dl>{codes.map((c) => <div key={c}><dt><FieldLabel et={r.entityTypeId} code={c} /></dt><dd><EditableField r={r} code={c} /></dd></div>)}</dl>
      <button type="button" className="icon-btn icon-btn-xs" onClick={() => setPicking(true)} title={t.keyChange} aria-label={t.keyChange}><Pencil size={13} /></button>
      {picking && <KeyFieldsModal me={me} team={team} et={r.entityTypeId} onClose={() => setPicking(false)} />}
    </section>
  );
}

export function KeyFieldsModal({ me, team, et, onClose }: { me: Me; team?: string; et: number; onClose: () => void }) {
  const t = useDT();
  const portal = usePortal().data;
  const card = useCard();
  const [q, setQ] = useState('');
  const key = fieldsKey(team, et);
  const chosen = card.fieldsFor(key);
  const all = useMemo(() => visibleFields(portal, me, et).map(([code, f]) => ({ code, label: nice(f.label) })).sort((a, b) => a.label.localeCompare(b.label, 'mn')), [portal, me, et]);
  const name = (code: string) => all.find((x) => x.code === code)?.label || '';
  // A field this person may no longer see isn't named here either
  const mine = chosen.filter((c) => name(c));
  const needle = q.trim().toLowerCase();
  const flip = (code: string) => card.setFields(key, mine.includes(code) ? mine.filter((x) => x !== code) : [...mine, code]);
  return (
    <Modal title={t.keyFields} onClose={onClose} size="md" footer={<button type="button" className="btn btn-primary" onClick={onClose}><Check size={15} /> {t.done}</button>}>
      <div className="stack key-pick">
        <p className="muted">{t.keyHint(MAX_KEY)}</p>
        {mine.length > 0 && <OrderList label={t.keyFields} items={mine.map((c) => ({ id: c, label: name(c) }))} onChange={(ids) => card.setFields(key, ids)}
          extra={(c) => <button type="button" className="icon-btn icon-btn-xs" onClick={() => flip(c)} aria-label={`${t.takeOff}: ${name(c)}`} title={t.takeOff}><X size={13} /></button>} />}
        <label className="xsearch"><Search size={15} aria-hidden /><input value={q} onChange={(e) => setQ(e.target.value)} placeholder={t.keyFind} aria-label={t.keyFind} /></label>
        <ul className="key-all">
          {all.filter((x) => !mine.includes(x.code) && (!needle || x.label.toLowerCase().includes(needle))).map((x) => (
            <li key={x.code}><label><input type="checkbox" checked={false} disabled={mine.length >= MAX_KEY} onChange={() => flip(x.code)} /> {x.label}</label></li>
          ))}
        </ul>
        {mine.length >= MAX_KEY && <p className="muted small">{t.keyFull(MAX_KEY)}</p>}
      </div>
    </Modal>
  );
}
