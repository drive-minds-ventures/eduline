// Fun settings that touch the whole page: celebration style, pointer, button feel, and the garden growing.
import { useEffect } from 'react';
import { usePrefsStore } from '../prefs/store';
import { DONE_EVENT, setCheerStyle } from '../celebrate';
import { stopAmbient } from './ambient';

const one = <T extends string>(v: unknown, all: T[]) => all.find((x) => x === v);
export function Effects() {
  const { prefs, update } = usePrefsStore();
  const { cheer, pointer, feel } = prefs.fun;
  useEffect(() => { setCheerStyle(cheer); return () => setCheerStyle(undefined); }, [cheer]);
  useEffect(() => {
    const d = document.documentElement.dataset;
    const p = one(pointer, ['big', 'paw', 'star', 'feather']); const f = one(feel, ['calm', 'bouncy']);
    if (p) d.pointer = p; if (f) d.feel = f;
    return () => { delete d.pointer; delete d.feel; };
  }, [pointer, feel]);
  useEffect(() => {
    const grow = () => update('me', (now) => ({ garden: (typeof now.garden === 'number' && now.garden > 0 ? now.garden : 0) + 1 }));
    window.addEventListener(DONE_EVENT, grow);
    return () => window.removeEventListener(DONE_EVENT, grow);
  }, [update]);
  useEffect(() => stopAmbient, []); // signed out: silence
  return null;
}
