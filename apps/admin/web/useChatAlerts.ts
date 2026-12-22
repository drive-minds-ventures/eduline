import { useCallback, useEffect, useRef, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router';
import { useQueryClient } from '@tanstack/react-query';
import type { StaffChatAlert } from '@eduline/api';
import { api, ApiError } from './api';
import { useToast } from './components/ui';
import { usePrefs } from './prefs/store';
import { firstTab, playTone } from './shell/sound';
import { isQuiet } from './shell/quiet';
import { strings } from './shell/order';

// Desktop alerts for new student messages, on every page of the dashboard while it is open in some tab.
// The API (GET /admin/v1/chat/alerts) decides what is new for this person: admins hear about every student,
// consultants about their own students; nobody about a chat they have open. Nothing here reaches anyone when the
// dashboard is closed: that would need Web Push. The person's own choices (prefs.alerts: sound, quiet hours, muted
// chats, hidden text) change only the pop-ups and the sound, never the red counts.

const POLL_MS = 20_000;
const OFF_KEY = 'et_chat_alerts_off'; // "1" = this person turned them off in this browser
const ASKED_KEY = 'et_chat_alerts_asked'; // the "turn on?" bar was answered or dismissed

export type AlertPermission = NotificationPermission | 'unsupported';

const supported = () => typeof window !== 'undefined' && 'Notification' in window;
const permissionNow = (): AlertPermission => (supported() ? Notification.permission : 'unsupported');

export interface ChatAlerts {
  /** The API answers this person (consultants, editors with chat, admins); viewers don't get alerts. */
  available: boolean;
  permission: AlertPermission;
  /** Desktop notifications will show: allowed by the browser and not turned off here. */
  on: boolean;
  /** Show the one-time "turn on?" bar. */
  ask: boolean;
  enable: () => Promise<void>;
  disable: () => void;
  dismiss: () => void;
  /** Show something else than chat the same way (web/shell/CountAlerts.tsx). */
  notify: (x: { id: string; text: string; go: () => void }) => void;
}

/** Mount once (Layout). `inbox`: this person has the Апп → Чат inbox, so a click opens the chat there; otherwise
 *  it opens the student's card (its Апп tab has the chat). */
export function useChatAlerts(inbox: boolean, labels: { title: (name: string) => string; attachment: string; hidden: string }): ChatAlerts {
  const [mine] = usePrefs('alerts');
  const toast = useToast();
  const qc = useQueryClient();
  const nav = useNavigate();
  const [params, setParams] = useSearchParams();
  const [available, setAvailable] = useState(false);
  const [permission, setPermission] = useState<AlertPermission>(permissionNow);
  const [off, setOff] = useState(() => localStorage.getItem(OFF_KEY) === '1');
  const [asked, setAsked] = useState(() => localStorage.getItem(ASKED_KEY) === '1');

  // Turned on or off in "Make it yours" (prefs/panels/AlertsPanel.tsx)
  useEffect(() => {
    const read = () => { setOff(localStorage.getItem(OFF_KEY) === '1'); setAsked(localStorage.getItem(ASKED_KEY) === '1'); setPermission(permissionNow()); };
    window.addEventListener('et-alerts', read);
    return () => window.removeEventListener('et-alerts', read);
  }, []);

  // The latest values for the polling loop, which runs once per mount.
  const latest = useRef({ inbox, labels, params, setParams, nav, on: false, mine });
  const on = permission === 'granted' && !off;
  latest.current = { inbox, labels, params, setParams, nav, on, mine };

  const open = useCallback((a: StaffChatAlert) => {
    const { inbox: hasInbox, params: p, setParams: setP, nav: go } = latest.current;
    if (hasInbox) go(`/app/chat?c=${encodeURIComponent(a.conversationId)}`);
    else if (a.bitrixDealId) { p.set('r', `2:${a.bitrixDealId}`); setP(p); }
  }, []);

  // "(3) Eduline Team" while there are alerts the person hasn't come back to see.
  const unseen = useRef(0);
  const baseTitle = useRef(document.title);
  useEffect(() => {
    const back = () => {
      if (document.visibilityState === 'visible' && unseen.current) { unseen.current = 0; document.title = baseTitle.current; }
    };
    document.addEventListener('visibilitychange', back);
    window.addEventListener('focus', back);
    return () => { document.removeEventListener('visibilitychange', back); window.removeEventListener('focus', back); };
  }, []);

  const notify = useCallback(({ id, text, go }: { id: string; text: string; go: () => void }) => {
    const { on: desktop, mine: m } = latest.current;
    if (isQuiet(m.quiet)) return;
    if (m.sound && firstTab(id)) playTone(m.tone, m.volume);
    if (document.visibilityState === 'visible' && document.hasFocus()) { toast(text); return; }
    if (!desktop) return;
    const n = new Notification(text, { tag: `eduline-${id}`, silent: !!m.sound });
    n.onclick = () => { window.focus(); go(); n.close(); };
  }, [toast]);

  useEffect(() => {
    let stopped = false;
    let timer: number | undefined;
    let cursor = '';
    const show = (all: StaffChatAlert[]) => {
      if (!all.length) return;
      void qc.invalidateQueries({ queryKey: ['app', 'convs'] });
      void qc.invalidateQueries({ queryKey: ['app', 'cardmsgs'] });
      const { labels: l, on: desktop, mine: m } = latest.current;
      const muted = strings(m.muted);
      const items = all.filter((a) => !muted.includes(a.conversationId));
      if (!items.length) return;
      const quiet = isQuiet(m.quiet);
      if (m.sound && !quiet && firstTab(items[items.length - 1].id)) playTone(m.tone, m.volume);
      const looking = document.visibilityState === 'visible' && document.hasFocus();
      for (const a of items) {
        if (quiet) break;
        const body = m.hideText ? l.hidden : a.body || l.attachment;
        if (looking) { toast(`${l.title(a.studentName)}: ${body}`); continue; }
        if (!desktop) continue;
        // The tag stops two open tabs from showing the same message twice.
        const n = new Notification(l.title(a.studentName), { body, tag: `eduline-chat-${a.id}`, silent: !!m.sound });
        n.onclick = () => { window.focus(); open(a); n.close(); };
      }
      if (!looking) {
        unseen.current += items.length;
        document.title = `(${unseen.current}) ${baseTitle.current}`;
      }
    };
    const poll = async () => {
      try {
        const res = await api.get<{ items: StaffChatAlert[]; cursor: string }>(`/api/app/chat/alerts${cursor ? `?after=${encodeURIComponent(cursor)}` : ''}`);
        if (stopped) return;
        setAvailable(true);
        if (cursor) show(res.items);
        cursor = res.cursor;
      } catch (e) {
        // Not for this person (viewer) or not on this server yet: stop quietly. Anything else: try again later.
        if (e instanceof ApiError && [401, 403, 404, 501].includes(e.status)) { setAvailable(false); return; }
      }
      if (!stopped) timer = window.setTimeout(poll, POLL_MS);
    };
    void poll();
    return () => { stopped = true; window.clearTimeout(timer); };
  }, [qc, toast, open]);

  const enable = async () => {
    localStorage.removeItem(OFF_KEY); setOff(false);
    localStorage.setItem(ASKED_KEY, '1'); setAsked(true);
    if (supported() && Notification.permission === 'default') setPermission(await Notification.requestPermission());
    else setPermission(permissionNow());
  };
  const disable = () => { localStorage.setItem(OFF_KEY, '1'); setOff(true); };
  const dismiss = () => { localStorage.setItem(ASKED_KEY, '1'); setAsked(true); };

  return { available, permission, on, ask: available && !asked && permission === 'default' && !off, enable, disable, dismiss, notify };
}
