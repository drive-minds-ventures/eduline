// Runs the person's shortcuts, and shows them all when they press "?".
import { useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router';
import { Keyboard } from 'lucide-react';
import { Modal } from '../components/ui';
import { usePrefs } from '../prefs/store';
import { useCustomize } from '../prefs/Customize';
import { cleanKeys, comboOf, comboParts, isTyping } from './keys';
import { allowedPlace } from './places';
import { placeFor, type NavItem, type Place } from './items';
import { useShell } from './text';

export function Combo({ combo }: { combo: string }) {
  const then = useShell().navPanel.then;
  const [a, b] = comboParts(combo);
  return <span className="combo"><kbd>{a}</kbd>{a === 'G' ? <small>{then}</small> : '+'}<kbd>{b}</kbd></span>;
}

export function Keys({ items, places }: { items: NavItem[]; places: Place[] }) {
  const s = useShell();
  const nav = useNavigate();
  const customize = useCustomize();
  const [open, setOpen] = useState(false);
  const keys = cleanKeys(usePrefs('nav')[0].keys);
  const latest = useRef({ keys, items, nav }); latest.current = { keys, items, nav };
  useEffect(() => {
    let g = 0;
    const on = (e: KeyboardEvent) => {
      if (e.defaultPrevented || e.isComposing || e.repeat || isTyping(e.target)) { g = 0; return; }
      if (e.key === '?' && !e.ctrlKey && !e.metaKey && !e.altKey) { e.preventDefault(); setOpen(true); return; }
      const { keys: k, items: can, nav: go } = latest.current;
      const combo = comboOf(e, Date.now() - g < 1500);
      g = 0;
      if (combo && k[combo]) {
        // A shared or old setting can name a page this person doesn't have: then the key does nothing
        if (allowedPlace(k[combo], can)) { e.preventDefault(); go(k[combo]); }
        return;
      }
      if (e.code === 'KeyG' && !e.altKey && !e.ctrlKey && !e.metaKey && !e.shiftKey && Object.keys(k).some((x) => x.startsWith('g '))) g = Date.now();
    };
    window.addEventListener('keydown', on);
    return () => window.removeEventListener('keydown', on);
  }, []);
  if (!open) return null;
  const mine = Object.entries(keys).map(([c, p]) => ({ c, place: placeFor(p, places, items) })).filter((x) => x.place);
  return (
    <Modal title={<span className="icon-words"><Keyboard size={18} aria-hidden /> {s.keys.title}</span>} onClose={() => setOpen(false)} size="sm"
      footer={<button type="button" className="btn btn-primary" onClick={() => { setOpen(false); customize('nav'); }}>{s.keys.make}</button>}>
      <dl className="keys-list">
        <div><dt>{s.keys.search}</dt><dd><kbd>Ctrl</kbd>+<kbd>K</kbd></dd></div>
        <div><dt>{s.keys.thisList}</dt><dd><kbd>?</kbd></dd></div>
        <div><dt>{s.keys.close}</dt><dd><kbd>Esc</kbd></dd></div>
      </dl>
      <h3 className="keys-mine">{s.keys.mine}</h3>
      {mine.length ? <dl className="keys-list">{mine.map((x) => <div key={x.c}><dt>{x.place!.label}</dt><dd><Combo combo={x.c} /></dd></div>)}</dl> : <p className="muted">{s.keys.none}</p>}
    </Modal>
  );
}
