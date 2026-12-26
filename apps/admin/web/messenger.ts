// The messenger: every chat of the dashboard in one place (the bubble in the corner, its window, the /messages page).
// Here is what those share: what is open, and what to do with a new message. The
// chats themselves are in components/chat/ and screens/TeamChat.tsx.
import { useEffect, useState, useSyncExternalStore } from 'react';

/** students: their app chats with Eduline. kt: their chats with the KT agents. staff: the staff's own. Another place
 *  people write from (Facebook, Instagram) is one more here, in components/chat/sources.ts and in Messenger.tsx. */
export type ChatSource = 'students' | 'pages' | 'kt' | 'staff';
export interface SourceTab { id: ChatSource; unread: number }

/** The tab to show: the one asked for, else the last one used, else the first. */
export const pickSource = (tabs: Pick<SourceTab, 'id'>[], asked: string | null | undefined, last: string | null): ChatSource | undefined =>
  (tabs.find((t) => t.id === asked) ?? tabs.find((t) => t.id === last) ?? tabs[0])?.id;

/** The full-size page, on one tab and (with an id) one chat. */
export const chatLink = (source?: ChatSource, id?: string | null) =>
  `/messages${source ? `?tab=${source}${id ? `&c=${encodeURIComponent(id)}` : ''}` : ''}`;

/* ───────────── What is open ───────────── */

/** A new message, on its way to a person who isn't looking at that chat. */
export interface Incoming {
  id: string; source: ChatSource; chatId: string; who: string; where: string; text: string;
  /** The student's deal: opens the card for someone who has no such tab */
  dealId?: number | null;
}
export type ChatRef = Pick<Incoming, 'source' | 'chatId' | 'dealId'>;
interface State {
  open: boolean; source: ChatSource | null; chat: Partial<Record<ChatSource, string>>; preview: Incoming | null;
  /** Asked for from outside (a preview, a desktop notification, a link): ChatDock opens it where it belongs */
  asked: ChatRef | null;
}

const LAST = 'et_chat_tab';
const read = () => { try { return localStorage.getItem(LAST); } catch { return null; } };
let state: State = { open: false, source: null, chat: {}, preview: null, asked: null };
const watchers = new Set<() => void>();
const set = (p: Partial<State>) => { state = { ...state, ...p }; watchers.forEach((w) => w()); };
const subscribe = (w: () => void) => { watchers.add(w); return () => { watchers.delete(w); }; };

export const useMessenger = () => useSyncExternalStore(subscribe, () => state, () => state);
export const lastSource = () => state.source ?? read();
export const showSource = (source: ChatSource) => { try { localStorage.setItem(LAST, source); } catch { /* private mode: just not remembered */ } set({ source }); };
export const showChat = (source: ChatSource, id: string | null) => { showSource(source); set({ chat: { ...state.chat, [source]: id ?? undefined }, preview: id && id === state.preview?.chatId ? null : state.preview }); };
export const setWindow = (open: boolean) => set(open ? { open, preview: null } : { open });
export const openChat = (chat: ChatRef | null) => set({ asked: chat, preview: null });
export const closePreview = () => set({ preview: null });

/* ───────────── New messages ───────────── */

const onScreen = new Map<string, number>(); // the chats whose messages are on the screen now
/** The chat whose messages are on the screen: its new ones need no preview. */
export function useOnScreen(source: ChatSource, id: string) {
  useEffect(() => {
    const k = `${source}:${id}`;
    onScreen.set(k, (onScreen.get(k) ?? 0) + 1);
    return () => { const n = (onScreen.get(k) ?? 1) - 1; if (n) onScreen.set(k, n); else onScreen.delete(k); };
  }, [source, id]);
}

export interface Scene { page: boolean; window: boolean; dialog: boolean; reading: boolean; listed: boolean }
/** Where a new message shows: nowhere when it is on the screen already; a line at the bottom while a card or a dialog
 *  covers the corner; else the preview by the bubble (inside the window when that is open). */
export const showsAs = (s: Scene): 'none' | 'line' | 'preview' =>
  s.page || s.reading ? 'none' : s.dialog ? 'line' : s.window && s.listed ? 'none' : 'preview';

const said = new Set<string>();
/** A message came while the person looks at the dashboard. */
export function announce(m: Incoming, line: (text: string) => void) {
  if (said.has(m.id)) return;
  said.add(m.id);
  const how = showsAs({
    page: /\/messages$/.test(window.location.pathname), window: state.open, dialog: !!document.querySelector('.overlay'),
    reading: onScreen.has(`${m.source}:${m.chatId}`), listed: state.source === m.source && !state.chat[m.source],
  });
  if (how === 'line') line(`${m.who}: ${m.text}`);
  if (how === 'preview') set({ preview: m });
}

/* ───────────── Looking at the dashboard ───────────── */

export const looking = () => document.visibilityState === 'visible' && document.hasFocus();

/** Whether the person is at this browser tab. An open chat reads new messages only then: the window can stay open all
 *  day, and a message nobody saw must stay unread and still give a desktop notification. */
export function useLooking() {
  const [on, setOn] = useState(looking);
  useEffect(() => {
    const check = () => setOn(looking());
    check();
    window.addEventListener('focus', check);
    window.addEventListener('blur', check);
    document.addEventListener('visibilitychange', check);
    return () => { window.removeEventListener('focus', check); window.removeEventListener('blur', check); document.removeEventListener('visibilitychange', check); };
  }, []);
  return on;
}

const HERE = 'et_looking';
const FRESH = 15_000;
/** Mount once (Layout): tells the person's other tabs of the dashboard that they are at this one, so a message shows
 *  here and not also as a desktop notification from a tab behind it. */
export function useSayLooking() {
  const on = useLooking();
  useEffect(() => {
    if (!on) return;
    const say = () => { try { localStorage.setItem(HERE, String(Date.now())); } catch { /* private mode */ } };
    say();
    const t = setInterval(say, FRESH / 3);
    return () => { clearInterval(t); try { localStorage.removeItem(HERE); } catch { /* private mode */ } };
  }, [on]);
}
export const lookingElsewhere = () => { try { return Date.now() - Number(localStorage.getItem(HERE) || 0) < FRESH; } catch { return false; } };
