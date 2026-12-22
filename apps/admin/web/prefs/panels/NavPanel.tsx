// "Make it yours", the Sidebar tab: size, place, order, own names and icons, start page; then pins, quick buttons, tabs, keys.
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { Eye, EyeOff, Heading, Pencil, Plus, Trash2, X } from 'lucide-react';
import { useMe, useTeam, type Me } from '../../lib';
import { useMode, Skeleton } from '../../components/ui';
import { useFin } from '../../financeText';
import { useKtT } from '../../ktText';
import { useTrainingT } from '../../trainingText';
import { useAppT } from '../../appText';
import { useFinMe } from '../../finance';
import { useKtMe } from '../../kt';
import { useAppAccess } from '../../components/AppPanel';
import { tabsFor } from '../../screens/Finance';
import { ktTabs } from '../../screens/Kt';
import { trainingTabs } from '../../screens/Training';
import { appTabs } from '../../screens/MobileApp';
import { COLOURS, ICONS, ItemIcon, isColour, oneEmoji } from '../../shell/icons';
import { canHide, isHead, placeFor, useNavItems, usePlaces, type NavItem, type Place } from '../../shell/items';
import { cleanKeys, comboOf, comboParts, goodCombo, withKey } from '../../shell/keys';
import { Combo } from '../../shell/Shortcuts';
import { strings, toSave } from '../../shell/order';
import { SortList } from '../../shell/SortList';
import { useTabs } from '../../shell/tabs';
import { ACTIONS, MAX_QUICK, useActions } from '../../shell/TopTools';
import { useShell } from '../../shell/text';
import { Group, More, Pick, Tiles } from '../kit';
import { usePins } from '../mine';
import type { NavLook, NavPlace, NavSize, TabArea } from '../nav';
import { usePrefs } from '../store';

export function NavPanel() {
  const me = useMe().data;
  return me ? <Panel me={me} /> : <Skeleton lines={3} />;
}

/** A little drawing of the page with the sidebar where it would be. */
const Sketch = ({ at, size = 'normal' }: { at: NavPlace; size?: NavSize }) => {
  const w = size === 'icons' ? 12 : size === 'wide' ? 40 : 28;
  const x = at === 'right' ? 116 - w : 4;
  return (
    <svg viewBox="0 0 120 62" preserveAspectRatio="xMidYMid meet"><rect width="120" height="62" fill="var(--bg)" />
      {at === 'top' ? <><rect x="4" y="4" width="112" height="11" rx="3" fill="var(--brand)" opacity=".85" />{[10, 28, 46].map((k) => <rect key={k} x={k} y="8" width="12" height="3" rx="1.5" fill="var(--on-brand)" />)}<rect x="4" y="20" width="112" height="38" rx="3" fill="var(--surface)" stroke="var(--border-strong)" strokeWidth=".7" /></>
        : <><rect x={x} y="4" width={w} height="54" rx="3" fill="var(--brand)" opacity=".85" />{[11, 21, 31].map((y) => <g key={y}><circle cx={x + 6} cy={y} r="2" fill="var(--on-brand)" />{size !== 'icons' && <rect x={x + 11} y={y - 1.5} width={w - 15} height="3" rx="1.5" fill="var(--on-brand)" />}</g>)}
          <rect x={at === 'right' ? 4 : w + 9} y="4" width={107 - w} height="54" rx="3" fill="var(--surface)" stroke="var(--border-strong)" strokeWidth=".7" /></>}
    </svg>
  );
};

function Panel({ me }: { me: Me }) {
  const s = useShell();
  const p = s.navPanel;
  const [team] = useTeam(me);
  const [prefs, set] = usePrefs('nav');
  const { pins, save, toggle } = usePins();
  const nav = useNavItems(me, team);
  const places = usePlaces(me, team, nav.items, pins);
  const [editing, setEditing] = useState<string | null>(null);
  const hidden = strings(prefs.hidden);
  const by = new Map(nav.list.map((e) => [e.id, e]));
  const nameOf = (id: string) => by.get(id)?.label || s.nav.line;
  const place = prefs.place === 'right' || prefs.place === 'top' ? prefs.place : 'left';
  const size = prefs.size === 'icons' || prefs.size === 'wide' ? prefs.size : 'normal';
  const setLook = (id: string, patch: NavLook) => set((now) => {
    const next = Object.fromEntries(Object.entries({ ...now.looks?.[id], ...patch }).filter(([, v]) => v)) as NavLook;
    const looks = { ...now.looks, [id]: next };
    if (!Object.keys(next).length) delete looks[id];
    return { looks: Object.keys(looks).length ? looks : undefined };
  });
  const addHead = () => {
    const id = `h:u${Date.now().toString(36)}`;
    set((now) => ({ heads: [...(now.heads || []), { id, name: p.newHead }], order: toSave([id, ...nav.list.map((e) => e.id)], now.order) }));
    setEditing(id);
  };
  const dropHead = (id: string) => set((now) => ({ heads: (now.heads || []).filter((h) => h.id !== id), order: strings(now.order).filter((x) => x !== id) }));
  const start = placeFor(prefs.start || '', places, nav.items);

  return (
    <>
      <Group title={p.size}><Tiles<NavSize> label={p.size} value={size} onChange={(v) => set({ size: v === 'normal' ? undefined : v })} options={(['icons', 'normal', 'wide'] as const).map((v) => ({ value: v, label: p.sizes[v], art: <Sketch at="left" size={v} /> }))} /></Group>
      <Group title={p.place}><Tiles<NavPlace> label={p.place} value={place} onChange={(v) => set({ place: v === 'left' ? undefined : v })} options={(['left', 'right', 'top'] as const).map((v) => ({ value: v, label: p.places[v], art: <Sketch at={v} /> }))} /></Group>
      <Group title={p.order} hint={p.orderHint}>
        <SortList ids={nav.list.map((e) => e.id)} name={nameOf} onChange={(ids) => set({ order: toSave(ids, prefs.order) })}
          row={(id) => {
            const e = by.get(id)!;
            const off = hidden.includes(id) && canHide(id);
            const edit = <button type="button" className="icon-btn icon-btn-sm" aria-expanded={editing === id} title={s.nav.edit(nameOf(id))} aria-label={s.nav.edit(nameOf(id))} onClick={() => setEditing(editing === id ? null : id)}><Pencil size={15} /></button>;
            if (isHead(e)) return <><span className={`sort-name ${e.label ? 'sort-head' : 'sort-line'}`}>{e.label || <hr aria-label={s.nav.line} />}</span>{(e.own || e.label) && edit}</>;
            return (
              <>
                <ItemIcon icon={e.look.icon} colour={e.look.colour} usual={e.icon} />
                <span className={`sort-name ${off ? 'muted' : ''}`}>{e.label}{off && <small> · {s.nav.more}</small>}{e.count ? <span className="nav-count">{e.countText || e.count}</span> : null}</span>
                {edit}
                {canHide(id) ? <button type="button" className="icon-btn icon-btn-sm" aria-pressed={!off} title={off ? s.nav.show(e.label) : s.nav.hide(e.label)} aria-label={off ? s.nav.show(e.label) : s.nav.hide(e.label)} onClick={() => set({ hidden: off ? hidden.filter((x) => x !== id) : [...hidden, id] })}>{off ? <EyeOff size={16} /> : <Eye size={16} />}</button>
                  : <span className="icon-btn icon-btn-sm sort-lock" title={p.settingsStay}><Eye size={16} /></span>}
              </>
            );
          }}
          below={(id) => {
            const e = by.get(id);
            if (editing !== id || !e) return null;
            if (isHead(e) && e.own) return (
              <div className="item-edit">
                <label className="form-row"><span className="form-label">{p.headName}</span><input autoFocus value={(prefs.heads || []).find((h) => h.id === id)?.name || ''} maxLength={40} onChange={(ev) => set((now) => ({ heads: (now.heads || []).map((h) => (h.id === id ? { ...h, name: ev.target.value } : h)) }))} /><span className="muted small">{p.headHint}</span></label>
                <button type="button" className="btn btn-sm btn-ghost" onClick={() => { dropHead(id); setEditing(null); }}><Trash2 size={14} /> {s.nav.remove(e.label || s.nav.line)}</button>
              </div>
            );
            return <ItemEditor name={nameOf(id)} look={prefs.looks?.[id] || {}} words={isHead(e)} onChange={(patch) => setLook(id, patch)} />;
          }} />
        <button type="button" className="btn btn-sm cz-add" onClick={addHead}><Heading size={15} /> {p.addHead}</button>
      </Group>
      <Group title={p.start} hint={p.startHint}>
        <PlaceSelect label={p.start} value={start ? prefs.start! : ''} first={p.home} places={places.filter((x) => x.path !== '/')} extra={start} onChange={(v) => set({ start: v || undefined })} />
      </Group>
      <More label={p.quick}>
        <QuickEditor me={me} team={team} places={places} items={nav.items} />
      </More>
      <More label={p.pins}>
        <p className="muted small">{p.pinsHint}</p>
        {pins.length === 0 ? <p>{p.noPins}</p> : (
          <SortList ids={pins.map((x) => x.path)} name={(id) => pins.find((x) => x.path === id)?.label || ''} onChange={(ids) => save(ids.map((id) => pins.find((x) => x.path === id)!))}
            row={(id) => { const x = pins.find((y) => y.path === id)!; return <><input className="sort-input" aria-label={p.pinName} value={x.label} maxLength={60} onChange={(e) => save(pins.map((y) => (y.path === id ? { ...y, label: e.target.value } : y)))} /><button type="button" className="icon-btn icon-btn-sm" title={s.nav.remove(x.label)} aria-label={s.nav.remove(x.label)} onClick={() => toggle(x)}><X size={16} /></button></>; }} />
        )}
      </More>
      <TabOrders me={me} />
      <More label={p.keys}><KeysEditor places={places} items={nav.items} /></More>
    </>
  );
}

/** Pages in a list box: pages first, then saved spreadsheet views. */
function PlaceSelect({ label, value, first, places, extra, onChange, actions }: {
  label: string; value: string; first: string; places: Place[]; extra?: Place | null; onChange: (v: string) => void; actions?: { id: string; label: string }[];
}) {
  const p = useShell().navPanel;
  const pages = places.filter((x) => x.kind === 'page'); const views = places.filter((x) => x.kind === 'view');
  return (
    <select aria-label={label} value={value} onChange={(e) => onChange(e.target.value)}>
      <option value="">{first}</option>
      {!!actions?.length && <optgroup label={p.actions}>{actions.map((a) => <option key={a.id} value={a.id}>{a.label}</option>)}</optgroup>}
      <optgroup label={p.pages}>{pages.map((x) => <option key={x.path} value={x.path}>{x.label}</option>)}{extra && !places.some((x) => x.path === extra.path) && <option value={extra.path}>{extra.label}</option>}</optgroup>
      {views.length > 0 && <optgroup label={p.views}>{views.map((x) => <option key={x.path} value={x.path}>{x.label}</option>)}</optgroup>}
    </select>
  );
}

function ItemEditor({ name, look, words, onChange }: { name: string; look: NavLook; words: boolean; onChange: (patch: NavLook) => void }) {
  const p = useShell().navPanel;
  const [typed, setTyped] = useState(look.name ?? '');
  const own = look.icon && !Object.hasOwn(ICONS, look.icon) ? look.icon : '';
  return (
    <div className="item-edit">
      <label className="form-row"><span className="form-label">{p.name}</span><input value={typed} maxLength={40} placeholder={name} onChange={(e) => { setTyped(e.target.value); onChange({ name: e.target.value.trim() }); }} /></label>
      {!words && <>
        <div className="form-row"><span className="form-label">{p.icon}</span>
          <div className="icon-grid" role="radiogroup" aria-label={p.icon}>
            {Object.entries(ICONS).map(([id, I]) => <button key={id} type="button" role="radio" aria-checked={look.icon === id} aria-label={id} className={look.icon === id ? 'on' : ''} onClick={() => onChange({ icon: look.icon === id ? '' : id })}><I size={17} /></button>)}
            <input className="emoji-own" value={own} placeholder="😀" title={p.emojiHint} aria-label={p.emojiHint} onChange={(e) => onChange({ icon: oneEmoji(e.target.value) })} />
          </div>
        </div>
        <div className="form-row"><span className="form-label">{p.colour}</span>
          <div className="swatches" role="radiogroup" aria-label={p.colour}>
            <button type="button" role="radio" aria-checked={!isColour(look.colour)} className={!isColour(look.colour) ? 'on' : ''} title={p.usualColour} aria-label={p.usualColour} style={{ background: 'var(--text-2)' }} onClick={() => onChange({ colour: '' })} />
            {COLOURS.map((c) => <button key={c} type="button" role="radio" aria-checked={look.colour === c} className={look.colour === c ? 'on' : ''} title={p.colours[c]} aria-label={p.colours[c]} style={{ background: `var(--nc-${c})` }} onClick={() => onChange({ colour: c })} />)}
          </div>
        </div>
      </>}
      {(look.name || look.icon || look.colour) && <button type="button" className="btn btn-sm btn-ghost" onClick={() => { setTyped(''); onChange({ name: '', icon: '', colour: '' }); }}>{p.usual}</button>}
    </div>
  );
}

function QuickEditor({ me, team, places, items }: { me: Me; team: ReturnType<typeof useTeam>[0]; places: Place[]; items: NavItem[] }) {
  const s = useShell(); const p = s.navPanel;
  const [prefs, set] = usePrefs('nav');
  const can = useActions(me, team, items);
  const nameOf = (id: string) => ((ACTIONS as readonly string[]).includes(id) ? (can as string[]).includes(id) ? p.act[id] : undefined : placeFor(id, places, items)?.label);
  const saved = strings(prefs.quick);
  const ids = saved.filter(nameOf).slice(0, MAX_QUICK);
  const put = (next: string[]) => { const all = toSave(next, saved.filter((x) => next.includes(x) || !nameOf(x))); set({ quick: all.length ? all : undefined }); };
  return (
    <>
      <p className="muted small">{p.quickHint}</p>
      {ids.length > 0 && <SortList ids={ids} name={(id) => nameOf(id)!} onChange={put} row={(id) => <><span className="sort-name">{nameOf(id)}</span><button type="button" className="icon-btn icon-btn-sm" title={s.nav.remove(nameOf(id)!)} aria-label={s.nav.remove(nameOf(id)!)} onClick={() => put(ids.filter((x) => x !== id))}><X size={16} /></button></>} />}
      {ids.length < MAX_QUICK && <div className="cz-line"><span className="cz-line-text"><span className="icon-words"><Plus size={14} aria-hidden /> {p.quickAdd}</span></span>
        <PlaceSelect label={p.quickAdd} value="" first={p.quickPick} places={places.filter((x) => !ids.includes(x.path))} actions={can.filter((a) => !ids.includes(a)).map((id) => ({ id, label: p.act[id] }))} onChange={(v) => { if (v) put([...ids, v]); }} /></div>}
    </>
  );
}

function TabOrders({ me }: { me: Me }) {
  const p = useShell().navPanel;
  const advanced = useMode().mode === 'advanced';
  const f = useFin(); const k = useKtT(); const tr = useTrainingT(); const a = useAppT();
  const fin = useFinMe().data; const kt = useKtMe().data; const access = useAppAccess().data;
  const all: { area: TabArea; title: string; ids: string[]; names: Record<string, string> }[] = [
    { area: 'finance', title: f.nav, ids: fin ? tabsFor(fin, advanced) : [], names: f.tabs },
    { area: 'kt', title: k.nav, ids: kt?.can.workspace ? ktTabs(kt) : [], names: k.tabs },
    { area: 'training', title: tr.nav, ids: access?.training ? trainingTabs(me) : [], names: tr.tabs },
    { area: 'app', title: a.menu, ids: access?.menu ? appTabs(access) : [], names: a.tabs },
  ];
  const mine = all.filter((x) => x.ids.length > 1);
  if (!mine.length) return null;
  return <More label={p.tabs}><p className="muted small">{p.tabsHint}</p>{mine.map((x) => <TabOrder key={x.area} {...x} />)}</More>;
}
function TabOrder({ area, title, ids, names }: { area: TabArea; title: string; ids: string[]; names: Record<string, string> }) {
  const p = useShell().navPanel;
  const [prefs, set] = usePrefs('nav');
  const { list } = useTabs(area, ids);
  const now = prefs.tabs?.[area] || {};
  const put = (patch: { order?: string[]; first?: string }) => set((n) => ({ tabs: { ...n.tabs, [area]: { ...n.tabs?.[area], ...patch } } }));
  return (
    <Group title={title}>
      <SortList ids={list} name={(id) => names[id] || id} onChange={(next) => put({ order: toSave(next, now.order) })} row={(id) => <span className="sort-name">{names[id] || id}</span>} />
      <Pick label={p.tabFirst} value={list.includes(now.first || '') ? now.first! : ''} options={[{ value: '', label: p.leftmost }, ...list.map((id) => ({ value: id, label: names[id] || id }))]} onChange={(v) => put({ first: v || undefined })} />
    </Group>
  );
}

const READY: [string, string][] = [['home', 'g KeyH'], ['students', 'g KeyS'], ['calendar', 'g KeyC'], ['sheet', 'g KeyT'], ['files', 'g KeyF'], ['finance', 'g KeyM'], ['kt', 'g KeyK'], ['training', 'g KeyL'], ['app', 'g KeyA']];
function KeysEditor({ places, items }: { places: Place[]; items: NavItem[] }) {
  const s = useShell(); const p = s.navPanel;
  const [prefs, set] = usePrefs('nav');
  const keys = cleanKeys(prefs.keys);
  const [path, setPath] = useState<string | null>(null);
  const [say, setSay] = useState<ReactNode>(null);
  const put = (next: Record<string, string>) => set({ keys: Object.keys(next).length ? next : undefined });
  const latest = useRef({ keys, put }); latest.current = { keys, put };
  useEffect(() => {
    if (!path) return;
    const on = (e: KeyboardEvent) => {
      if (['Shift', 'Alt', 'Control', 'Meta', 'AltGraph', 'Tab'].includes(e.key)) return;
      e.preventDefault(); e.stopImmediatePropagation();
      if (e.key === 'Escape') { setPath(null); setSay(null); return; }
      const combo = comboOf(e, true);
      if (!combo || !goodCombo(combo)) { setSay(<span className="text-danger">{p.keyBad}</span>); return; }
      const other = latest.current.keys[combo];
      const take = () => { latest.current.put(withKey(latest.current.keys, combo, path)); setPath(null); setSay(null); };
      if (!other || other === path) { take(); return; }
      setPath(null);
      setSay(<><span>{comboParts(combo).join(' + ')}: {p.keyTaken(placeFor(other, places, items)?.label || other)}</span><button type="button" className="btn btn-sm btn-primary" onClick={take}>{p.take}</button><button type="button" className="btn btn-sm" onClick={() => setSay(null)}>{p.keep}</button></>);
    };
    window.addEventListener('keydown', on, true);
    return () => window.removeEventListener('keydown', on, true);
  }, [path, places, items, p]);
  const comboFor = (x: string) => Object.entries(keys).find(([, to]) => to === x)?.[0];
  return (
    <>
      <p className="muted small">{p.keysHint} {p.keysHelp}</p>
      {!Object.keys(keys).length && <button type="button" className="btn btn-sm cz-add" onClick={() => put(Object.fromEntries(READY.flatMap(([id, c]) => { const x = items.find((i) => i.id === id); return x ? [[c, x.to]] : []; })))}>{p.readySet}</button>}
      <div className="keys-say" role="status">{path ? p.pressHint : say}</div>
      <ul className="keys-edit">
        {places.map((x) => {
          const c = comboFor(x.path);
          return (
            <li key={x.path}><span className="sort-name">{x.label}</span>{c && path !== x.path && <Combo combo={c} />}
              <button type="button" className={`btn btn-sm ${path === x.path ? 'btn-primary' : ''}`} aria-label={`${p.setKey}: ${x.label}`} onClick={() => { setSay(null); setPath(path === x.path ? null : x.path); }}>{path === x.path ? p.press : p.setKey}</button>
              {c && <button type="button" className="icon-btn icon-btn-sm" title={p.clearKey} aria-label={`${p.clearKey}: ${x.label}`} onClick={() => put(withKey(keys, null, x.path))}><X size={15} /></button>}
            </li>
          );
        })}
      </ul>
    </>
  );
}
