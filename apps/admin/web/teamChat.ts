// The staff's own chat (/admin/v1/team-chat): what the screen, the sidebar's count and the alerts share. It has nothing
// to do with the chats with students (useChatSocket, AppPanel).
import { useEffect, useRef, useState } from 'react';
import { useLocation, useNavigate } from 'react-router';
import { useInfiniteQuery, useQuery, useQueryClient } from '@tanstack/react-query';
import type { TeamChat, TeamChatEvent, TeamChatMessage, TeamChatPerson, TeamChatPreview } from '@eduline/api';
import { TEAMS } from '../shared/teams';
import { api, refreshSession } from './api';
import { useToast } from './components/ui';
import { useT, type Lang } from './i18n';
import { useTeamChatT, type TeamChatText } from './teamChatText';

export const TC = '/admin/v1/team-chat';
export const MAX_FILE = 50 * 1024 * 1024;

export interface ChatList { me: string; canWrite: boolean; items: TeamChat[] }
export interface ChatPage { chat: TeamChat; people: TeamChatPerson[]; items: TeamChatMessage[]; nextCursor: string }
interface LiveEvent { type: 'message' | 'changed' | 'read'; chatId: string; alert?: TeamChatPreview & { kind: TeamChat['kind']; title: string; team: string } }

/** The person is looking at this tab now. Only then is an open chat marked read, and a new message needs no alert. */
export const looking = () => document.visibilityState === 'visible' && document.hasFocus();

export const useTeamChats = (enabled = true) => useQuery({
  // The socket brings changes at once; this is the fallback
  queryKey: ['team-chat', 'chats'], enabled, refetchInterval: 60_000,
  queryFn: () => api.get<ChatList>(`${TC}/chats`),
});

export const useTeamPeople = (enabled = true) => useQuery({
  queryKey: ['team-chat', 'people'], enabled, staleTime: 5 * 60_000,
  queryFn: () => api.get<{ items: TeamChatPerson[] }>(`${TC}/people`).then((r) => r.items),
});

/** One chat, newest page first; each further page is older. */
export const useTeamThread = (id: string | null) => useInfiniteQuery({
  queryKey: ['team-chat', 'thread', id], enabled: !!id, initialPageParam: '', refetchInterval: 30_000,
  queryFn: ({ pageParam }) => api.get<ChatPage>(`${TC}/chats/${id}/messages${pageParam ? `?cursor=${pageParam}` : looking() ? '?seen=1' : ''}`),
  getNextPageParam: (last) => last.nextCursor || undefined,
});

/** How many chats that aren't muted have something new. */
export function useTeamChatUnread(enabled: boolean) {
  return useTeamChats(enabled).data?.items.filter((c) => c.unread > 0 && !c.muted).length ?? 0;
}

/** Mount once (Layout): one socket for all of the person's chats. A new message shows a line at the bottom of the
 *  page, or a desktop notification when they are elsewhere and have those on (the same switch as the student chat's). */
export function useTeamChatLive(enabled: boolean, desktop: boolean) {
  const qc = useQueryClient();
  const toast = useToast();
  const t = useTeamChatT();
  const { lang } = useT();
  const nav = useNavigate();
  const loc = useLocation();
  const latest = useRef({ t, lang, nav, desktop, page: false });
  const page = loc.pathname === '/team-chat';
  latest.current = { t, lang, nav, desktop, page };

  useEffect(() => {
    if (!enabled) return;
    let stopped = false;
    let socket: WebSocket | undefined;
    let timer: number | undefined;
    let delay = 1000;
    const heard = (ev: LiveEvent) => {
      void qc.invalidateQueries({ queryKey: ['team-chat', 'thread', ev.chatId] });
      if (ev.type !== 'read') void qc.invalidateQueries({ queryKey: ['team-chat', 'chats'] });
      const a = ev.alert;
      if (!a) return;
      const now = latest.current;
      const here = looking();
      if (here && now.page) return; // the open chat or the count in the list shows it
      const name = chatName({ kind: a.kind, title: a.title, team: a.team }, now.lang, now.t);
      const text = a.event ? now.t.addedYou(a.senderName) : a.body || now.t.sentFile(a.fileName);
      const title = a.kind === 'direct' || a.event ? name : `${a.senderName} · ${name}`;
      if (here) { toast(`${title}: ${text}`); return; }
      if (!now.desktop || !('Notification' in window)) return;
      // The tag stops two open tabs from showing the same message twice
      const n = new Notification(title, { body: text, tag: `eduline-staff-${a.id}` });
      n.onclick = () => { window.focus(); latest.current.nav(`/team-chat?c=${ev.chatId}`); n.close(); };
    };
    const connect = () => {
      const url = new URL(`${TC}/ws`, window.location.href);
      url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
      let opened = false;
      socket = new WebSocket(url);
      socket.onopen = () => {
        opened = true;
        delay = 1000;
        void qc.invalidateQueries({ queryKey: ['team-chat'] }); // whatever came while it was down
      };
      socket.onmessage = (e) => { if (!stopped) try { heard(JSON.parse(String(e.data)) as LiveEvent); } catch { /* not ours */ } };
      socket.onclose = () => {
        if (stopped) return;
        timer = window.setTimeout(() => {
          // Refused at the door is usually the 15-minute sign-in: renew it first
          if (opened) connect(); else void refreshSession().catch(() => true).then(() => { if (!stopped) connect(); });
        }, delay);
        delay = Math.min(delay * 2, 60_000);
      };
    };
    connect();
    return () => { stopped = true; window.clearTimeout(timer); socket?.close(); };
  }, [enabled, qc, toast]);
}

/** Coming back to the tab reads the open chat (and so marks it read). */
export function useReadOnReturn(id: string | null) {
  const qc = useQueryClient();
  useEffect(() => {
    if (!id) return;
    const back = () => { if (looking()) void qc.invalidateQueries({ queryKey: ['team-chat', 'thread', id] }); };
    window.addEventListener('focus', back);
    return () => window.removeEventListener('focus', back);
  }, [qc, id]);
}

/* ───────────── Words and grouping ───────────── */

export const teamName = (id: string, lang: Lang) => TEAMS.find((x) => x.id === id)?.name[lang] || id;

export const chatName = (c: Pick<TeamChat, 'kind' | 'title' | 'team'>, lang: Lang, t: TeamChatText) =>
  (c.kind === 'team' ? teamName(c.team, lang) : c.title || t.gone);

/** A line the chat wrote itself, in words. `who` is the person who did it. */
export function eventText(e: TeamChatEvent, who: string, t: TeamChatText): string {
  const names = e.names ?? [];
  switch (e.type) {
    case 'created': return t.events.created(who, e.title ?? '');
    case 'renamed': return t.events.renamed(who, e.title ?? '');
    case 'added': return t.events.added(who, names);
    case 'removed': return t.events.removed(who, names);
    case 'left': return t.events.left(who);
    default: return '';
  }
}

/** A chat's last message for the list: "Болд: Сайн уу". */
export function previewText(m: TeamChatPreview | null, kind: TeamChat['kind'], me: string, t: TeamChatText): string {
  if (!m) return '';
  const who = m.senderId === me ? t.you : m.senderName || t.gone;
  if (m.event) return eventText(m.event, who, t);
  const text = m.deleted ? t.deleted : m.body || t.sentFile(m.fileName);
  return kind === 'direct' && m.senderId !== me ? text : `${who}: ${text}`;
}

/** Who has seen the last message, when it is the person's own; null when there is nothing to say. */
export function seenBy(last: TeamChatMessage | undefined, people: TeamChatPerson[], me: string): { all: boolean; names: string[] } | null {
  if (!last || last.senderId !== me || last.event) return null;
  const others = people.filter((p) => p.id !== me);
  const saw = others.filter((p) => p.lastReadId >= last.id);
  return saw.length ? { all: saw.length === others.length, names: saw.map((p) => p.name) } : null;
}

export const dayOf = (iso: string) => new Date(iso).toDateString();
/** Under the same name and picture: the same person within five minutes, on the same day. */
export const sameRun = (a: TeamChatMessage | undefined, b: TeamChatMessage) =>
  !!a && !a.event && !b.event && a.senderId === b.senderId && dayOf(a.createdAt) === dayOf(b.createdAt)
  && Date.parse(b.createdAt) - Date.parse(a.createdAt) < 5 * 60_000;

/** A message being sent, or one that didn't go. */
export interface Outgoing { id: string; body: string; file?: File; replyTo?: number; failed?: boolean }

export function postTeamMessage(chat: string, m: Outgoing) {
  if (!m.file) return api.post<TeamChatMessage>(`${TC}/chats/${chat}/messages`, { body: m.body, replyTo: m.replyTo ?? 0, clientMessageId: m.id });
  const form = new FormData();
  form.append('body', m.body);
  form.append('replyTo', String(m.replyTo ?? 0));
  form.append('clientMessageId', m.id);
  form.append('file', m.file);
  return api.post<TeamChatMessage>(`${TC}/chats/${chat}/files`, form);
}

let n = 0;
export const newId = () => `${Date.now().toString(36)}-${(n++).toString(36)}-${Math.random().toString(36).slice(2)}`;

/** Sends one after another, so messages arrive in the order they were written. The queue lives outside the screen: it
 *  goes on when the person opens another chat or page. */
const queues = new Map<string, Outgoing[]>();
const running = new Set<string>();
const watchers = new Set<() => void>();
const changed = () => watchers.forEach((w) => w());

export function useOutbox(chat: string) {
  const qc = useQueryClient();
  const [, tick] = useState(0);
  useEffect(() => { const w = () => tick((x) => x + 1); watchers.add(w); return () => { watchers.delete(w); }; }, []);
  const set = (f: (q: Outgoing[]) => Outgoing[]) => { queues.set(chat, f(queues.get(chat) ?? [])); changed(); };
  const run = async () => {
    if (running.has(chat)) return;
    running.add(chat);
    try {
      for (;;) {
        const next = queues.get(chat)?.find((m) => !m.failed);
        if (!next) break;
        try {
          await postTeamMessage(chat, next);
          await qc.invalidateQueries({ queryKey: ['team-chat', 'thread', chat] }).catch(() => undefined);
          void qc.invalidateQueries({ queryKey: ['team-chat', 'chats'] });
          set((q) => q.filter((m) => m.id !== next.id));
        } catch {
          set((q) => q.map((m) => (m.id === next.id ? { ...m, failed: true } : m)));
        }
      }
    } finally { running.delete(chat); }
  };
  return {
    items: queues.get(chat) ?? [],
    send: (ms: Outgoing[]) => { set((q) => [...q, ...ms]); void run(); },
    retry: (id: string) => { set((q) => q.map((m) => (m.id === id ? { ...m, failed: false } : m))); void run(); },
    discard: (id: string) => set((q) => q.filter((m) => m.id !== id)),
  };
}
