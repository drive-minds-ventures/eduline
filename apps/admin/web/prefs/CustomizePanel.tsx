import { HomePanel } from './panels/HomePanel';
import { NavPanel } from './panels/NavPanel';
import { DataPanel } from './panels/DataPanel';
import { AlertsPanel } from './panels/AlertsPanel';
import { FunPanel } from './panels/FunPanel';
import { LookPanel } from './panels/LookPanel';
import { SharePanel } from './panels/SharePanel';
import { Palette, House, PanelLeft, Table2, BellRing, PartyPopper, Send, X, RotateCcw, Shuffle } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { Drawer, useToast } from '../components/ui';
import type { CustomizeTab } from './Customize';
import { useCz } from './text';
import { usePrefsStore } from './store';
import { PRIVATE } from './applyLook';
import { surprise } from './surprise';
import type { Area } from './types';

const TABS: [CustomizeTab, typeof Palette, () => ReactNode][] = [
  ['look', Palette, LookPanel], ['home', House, HomePanel], ['nav', PanelLeft, NavPanel], ['data', Table2, DataPanel],
  ['alerts', BellRing, AlertsPanel], ['fun', PartyPopper, FunPanel], ['share', Send, SharePanel],
];

export default function CustomizePanel({ tab, setTab, onClose }: { tab: CustomizeTab; setTab: (t: CustomizeTab) => void; onClose: () => void }) {
  const c = useCz();
  const store = usePrefsStore();
  const toast = useToast();
  const [sure, setSure] = useState(false);
  const Body = TABS.find(([id]) => id === tab)![2];
  // Private stars, tags and notes sit in data next to the table settings: resetting the tab keeps them
  const reset = () => {
    if (tab === 'share') return;
    if (tab === 'data') store.update('data', (now) => Object.fromEntries(Object.keys(now).filter((k) => !PRIVATE.includes(k)).map((k) => [k, undefined])) as any);
    else store.reset(tab as Area);
    setSure(false); toast(c.resetDone);
  };
  return (
    <Drawer onClose={onClose} label={c.title}>
      <div className="cz">
        <header className="cz-head">
          <h2>{c.title}</h2>
          <button type="button" className="btn btn-sm" onClick={() => { store.setStandard(false); store.update('look', surprise()); }}><Shuffle size={15} /> {c.surprise}</button>
          <button type="button" className="icon-btn" onClick={onClose} aria-label={c.close}><X size={18} /></button>
        </header>
        <div className="cz-tabs" role="tablist" aria-label={c.title}>
          {TABS.map(([id, Icon]) => <button key={id} type="button" role="tab" aria-selected={id === tab} className={id === tab ? 'on' : ''} onClick={() => { setTab(id); setSure(false); }}><Icon size={17} aria-hidden />{c.tabs[id]}</button>)}
        </div>
        {store.standard && <div className="cz-standard">{c.standardOn}<button type="button" className="btn btn-sm" onClick={() => store.setStandard(false)}>{c.backToMine}</button></div>}
        <div className="cz-body" role="tabpanel"><Body /></div>
        <footer className="cz-foot">
          <span className="cz-state" role="status">{c.state[store.state]}</span>
          {tab !== 'share' && (sure
            ? <><span>{c.resetSure}</span><button type="button" className="btn btn-sm" onClick={() => setSure(false)}>{c.keep}</button><button type="button" className="btn btn-sm btn-primary" onClick={reset}>{c.resetYes}</button></>
            : <button type="button" className="btn btn-sm btn-ghost" onClick={() => setSure(true)}><RotateCcw size={14} /> {c.reset}</button>)}
        </footer>
      </div>
    </Drawer>
  );
}
