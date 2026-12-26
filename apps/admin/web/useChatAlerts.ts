import { useEffect, useRef, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import type { StaffChatAlert } from '@eduline/api';
import { api, ApiError } from './api';
import { useToast } from './components/ui';
import { announce, looking, lookingElsewhere, openChat, useSayLooking, type Incoming } from './messenger';

// Desktop alerts for new student messages, on every page of the dashboard while it is open in some tab.
// The API (GET /admin/v1/chat/alerts) decides what is new for this person: admins hear about every student,
// consultants about their own students; nobody about a chat they have open. Nothing here reaches anyone when the
// dashboard is closed: that would need Web Push.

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
}

/** Mount once (Layout). A message shows by the chat bubble while the person looks at the dashboard, and as a desktop
 *  notification when they don't. */
export function useChatAlerts(labels: { title: (name: string) => string; attachment: string }): ChatAlerts {
  const toast = useToast();
  const qc = useQueryClient();
  useSayLooking();
  const [available, setAvailable] = useState(false);
  const [permission, setPermission] = useState<AlertPermission>(permissionNow);
  const [off, setOff] = useState(() => localStorage.getItem(OFF_KEY) === '1');
  const [asked, setAsked] = useState(() => localStorage.getItem(ASKED_KEY) === '1');

  // The latest values for the polling loop, which runs once per mount.
  const on = permission === 'granted' && !off;
  const latest = useRef({ labels, on });
  latest.current = { labels, on };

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

  useEffect(() => {
    let stopped = false;
    let timer: number | undefined;
    let cursor = '';
    const show = (items: StaffChatAlert[]) => {
      if (!items.length) return;
      void qc.invalidateQueries({ queryKey: ['app', 'convs'] });
      void qc.invalidateQueries({ queryKey: ['app', 'cardmsgs'] });
      if (items.some((a) => a.program === 'kt')) void qc.invalidateQueries({ queryKey: ['kt'] });
      const { labels: l, on: desktop } = latest.current;
      const here = looking();
      for (const a of items) {
        const body = a.body || l.attachment;
        const source = a.program === 'kt' ? 'kt' : 'students';
        const m: Incoming = { id: a.id, source, chatId: a.conversationId, who: a.studentName, where: '', text: body, dealId: a.bitrixDealId };
        if (here) { announce(m, toast); continue; }
        if (!desktop || lookingElsewhere()) continue;
        // The tag stops two open tabs from showing the same message twice.
        const n = new Notification(l.title(a.studentName), { body, tag: `eduline-chat-${a.id}` });
        n.onclick = () => { window.focus(); openChat(m); n.close(); };
      }
      if (!here && !lookingElsewhere()) {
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
  }, [qc, toast]);

  const enable = async () => {
    localStorage.removeItem(OFF_KEY); setOff(false);
    localStorage.setItem(ASKED_KEY, '1'); setAsked(true);
    if (supported() && Notification.permission === 'default') setPermission(await Notification.requestPermission());
    else setPermission(permissionNow());
  };
  const disable = () => { localStorage.setItem(OFF_KEY, '1'); setOff(true); };
  const dismiss = () => { localStorage.setItem(ASKED_KEY, '1'); setAsked(true); };

  return { available, permission, on, ask: available && !asked && permission === 'default' && !off, enable, disable, dismiss };
}
