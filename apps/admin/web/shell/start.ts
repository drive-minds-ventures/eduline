// "Start page": when the dashboard is opened at its front door, and only then, the person's own page opens first.
// A link to any other page, the Home button and a reload later in the same tab all behave as they always did.
import { useEffect, useRef } from 'react';
import { useNavigate } from 'react-router';
import { BASE } from '../backend';
import { usePrefs } from '../prefs/store';
import { allowedPlace } from './places';

const key = (email: string) => `et_started_${email}`;
export function useStartPage(email: string, items: { to: string }[]) {
  const start = usePrefs('nav')[0].start;
  const nav = useNavigate();
  const wait = useRef<boolean | null>(null);
  if (wait.current === null) {
    let first = false;
    try { first = !sessionStorage.getItem(key(email)); } catch { /* private mode: always home */ }
    wait.current = first && window.location.pathname.replace(/\/$/, '') === BASE && !window.location.search;
  }
  // On a new computer the settings arrive a moment after the page, and so do some sidebar buttons. Until the person
  // touches anything, or three seconds pass, their page may still open; after that nothing moves under their hands.
  useEffect(() => {
    try { sessionStorage.setItem(key(email), '1'); } catch { /* ignore */ }
    const stop = () => { wait.current = false; };
    const id = setTimeout(stop, 3000);
    window.addEventListener('pointerdown', stop, true); window.addEventListener('keydown', stop, true);
    return () => { clearTimeout(id); window.removeEventListener('pointerdown', stop, true); window.removeEventListener('keydown', stop, true); };
  }, [email]);
  const ready = allowedPlace(start, items) && start !== '/';
  useEffect(() => { if (wait.current && ready) { wait.current = false; nav(start!, { replace: true }); } }, [ready, start, nav]);
}
