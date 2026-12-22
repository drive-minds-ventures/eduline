// The first sign-in, after the short tour: colours, home picture, text size. Three steps, each can be skipped, once per
// person. Everything is applied as it is clicked, and all of it is in "Make it yours" later.
import { useEffect, useState } from 'react';
import { Users } from 'lucide-react';
import { Modal } from '../components/ui';
import { useMe, useNarrow } from '../lib';
import { PLACES, Scene } from '../home/scenes';
import { useHomeText } from '../home/text';
import { Tiles } from './kit';
import { received, useLooks } from './looks';
import { useLookText } from './lookText';
import { ModePick, TextSize, ThemeTiles } from './panels/LookPanel';
import { usePrefs, usePrefsStore } from './store';

const NONE = {};
export function Setup() {
  const s = useLookText();
  const h = useHomeText();
  const store = usePrefsStore();
  const [me, setMe] = usePrefs('me');
  const [home, setHome] = usePrefs('home');
  const who = useMe().data;
  const [i, setI] = useState(0);
  const [toured, setToured] = useState(() => tourDone());
  useEffect(() => {
    if (toured) return;
    const id = setInterval(() => { if (tourDone()) { setToured(true); clearInterval(id); } }, 700);
    return () => clearInterval(id);
  }, [toured]);
  const narrow = useNarrow(980);
  const own = Object.keys(store.mine.look).length + Object.keys(store.mine.home).length > 0;
  const ask = store.loaded && toured && !!who && !me.setup && !own && !narrow && !store.standard && !who.persona.viewAs;
  // Once open it stays open while the first choices are made
  const [opened, setOpened] = useState(false);
  useEffect(() => { if (ask) setOpened(true); }, [ask]);
  const open = opened && !me.setup;
  const teamLook = useLooks(open).data?.find((l) => l.team && who?.persona.teams.includes(l.team));
  if (!open) return null;
  const done = () => setMe({ setup: true });
  const steps = [
    { title: s.setup1, body: <><ThemeTiles /><ModePick />{teamLook && <div><button type="button" className="btn" onClick={() => { store.replace(received(teamLook.look)); done(); }}><Users size={15} /> {s.teamStart}</button></div>}</> },
    { title: s.setup2, body: <Tiles label={s.setup2} min={150} value={(home.place && home.place !== 'photo' ? home.place : 'seoul')} onChange={(v) => setHome({ place: v === 'seoul' ? undefined : v })} options={PLACES.map((p) => ({ value: p, label: h.places[p], art: <Scene place={p} part="afternoon" season="summer" on={NONE} still half /> }))} /> },
    { title: s.setup3, body: <><TextSize /><p className="muted">{s.setupLast}</p></> },
  ];
  const last = i === steps.length - 1;
  return (
    <Modal title={steps[i].title} onClose={done} size="md" footer={<>
      <span className="tour-step muted small">{s.setupOf(i + 1)}</span>
      {i > 0 ? <button type="button" className="btn btn-ghost" onClick={() => setI(i - 1)}>{s.back}</button> : <button type="button" className="btn btn-ghost" onClick={done}>{s.skip}</button>}
      <button type="button" className="btn btn-primary" onClick={() => (last ? done() : setI(i + 1))}>{last ? s.done : s.next}</button>
    </>}>
      <div className="setup cz-setup">{steps[i].body}</div>
    </Modal>
  );
}
const tourDone = () => { try { return localStorage.getItem('et_tour_done') === '1'; } catch { return false; } };
