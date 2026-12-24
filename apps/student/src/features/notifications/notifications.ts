import Constants from 'expo-constants';
import * as Device from 'expo-device';
import * as Notifications from 'expo-notifications';
import { router, type Href } from 'expo-router';
import { Platform } from 'react-native';
import { create } from 'zustand';

import type { Notification, NotificationData, NotificationPage } from '@eduline/api';

import { criticalFailure } from '@/features/diagnostics/criticalFailure';
import { api, ApiError } from '@/lib/api';
import { hasSession } from '@/lib/auth';

export type { Notification };

/* ───────────── Inbox (GET /v1/notifications, backend modules/notifications) ───────────── */

type State = {
  userId: string | null;
  items: Notification[];
  nextCursor: string;
  unread: number;
  loading: boolean;
  error: boolean;
  /** First page again (screen focus, pull to refresh). */
  load: (userId: string) => Promise<void>;
  loadMore: () => Promise<void>;
  /** The bell's dot. Cheap: call on focus and when a push arrives. */
  refreshUnread: (userId: string) => Promise<void>;
  /** Consultant messages the student hasn't read: the chat tab's badge (chat stays out of the inbox). */
  chat: number;
  /** The chat screen is in front: its pushes don't show a banner, and what arrives there is read. */
  chatOpen: boolean;
  refreshChat: (userId: string) => Promise<void>;
  /** The chat screen showed everything: clear the badge here and on the server. */
  chatRead: () => void;
  setChatOpen: (open: boolean) => void;
  /** The same for the KT agent's chat. Its messages are inbox messages, so reading it clears them from the bell. */
  ktChatOpen: boolean;
  ktChatRead: () => void;
  setKtChatOpen: (open: boolean) => void;
  markRead: (id: number) => void;
  markAllRead: () => void;
  reset: () => void;
};

const empty = { userId: null, items: [], nextCursor: '', unread: 0, chat: 0, chatOpen: false, ktChatOpen: false, loading: false, error: false };

/** The app icon's number, like any messaging app: unread notifications plus unread chat messages. */
const setAppBadge = (n: number) => Notifications.setBadgeCountAsync(n).catch(() => undefined);

export const useNotifications = create<State>((set, get) => ({
  ...empty,

  load: async (userId) => {
    const same = get().userId === userId;
    if (same && get().loading) return;
    set(same ? { loading: true } : { ...empty, userId, loading: true });
    try {
      const page = await api<NotificationPage>('/v1/notifications?limit=30');
      if (get().userId !== userId) return;
      set({ items: page.items, nextCursor: page.nextCursor, unread: page.items.filter((n) => !n.read).length, loading: false, error: false });
      get().refreshUnread(userId); // the first page may not hold every unread one
    } catch (e) {
      if (get().userId !== userId) return;
      console.warn('[notifications] load failed', e instanceof Error ? e.message : e);
      set({ loading: false, error: true });
    }
  },

  loadMore: async () => {
    const { userId, nextCursor, loading } = get();
    if (!userId || !nextCursor || loading) return;
    set({ loading: true });
    try {
      const page = await api<NotificationPage>(`/v1/notifications?limit=30&cursor=${encodeURIComponent(nextCursor)}`);
      if (get().userId !== userId) return;
      set((s) => ({ items: [...s.items, ...page.items], nextCursor: page.nextCursor, loading: false }));
    } catch {
      if (get().userId === userId) set({ loading: false });
    }
  },

  refreshUnread: async (userId) => {
    try {
      const { count } = await api<{ count: number }>('/v1/notifications/unread');
      if (get().userId === userId || get().userId === null) set({ userId, unread: count });
      setAppBadge(get().unread + get().chat);
    } catch {
      // keep the last count: a missing dot is better than an error on the home screen
    }
  },

  refreshChat: async (userId) => {
    if (get().chatOpen) return; // the screen reads them as they come
    try {
      const { unread } = await api<{ id: string; unread: number }>(`/v1/chat${chatProgramQuery()}`);
      if (get().userId === userId || get().userId === null) set({ userId, chat: unread });
      setAppBadge(get().unread + get().chat);
    } catch {
      // keep the last count
    }
  },

  chatRead: () => {
    if (get().chat) set({ chat: 0 });
    setAppBadge(get().unread);
    api(`/v1/chat/read${chatProgramQuery()}`, { method: 'POST' }).catch(() => undefined);
  },

  setChatOpen: (open) => set({ chatOpen: open }),

  ktChatRead: () => {
    api('/v1/chat/read?program=kt', { method: 'POST' })
      .then(() => {
        const { userId, refreshUnread } = get();
        if (userId) return refreshUnread(userId);
      })
      .catch(() => undefined);
  },

  setKtChatOpen: (open) => set({ ktChatOpen: open }),

  markRead: (id) => {
    const item = get().items.find((n) => n.id === id);
    if (item?.read) return;
    set((s) => ({
      items: s.items.map((n) => (n.id === id ? { ...n, read: true } : n)),
      unread: Math.max(0, s.unread - 1),
    }));
    api(`/v1/notifications/${id}/read`, { method: 'POST' }).catch(() => undefined);
  },

  markAllRead: () => {
    set((s) => ({ items: s.items.map((n) => ({ ...n, read: true })), unread: 0 }));
    setAppBadge(get().chat);
    api('/v1/notifications/read-all', { method: 'POST' }).catch(() => undefined);
  },

  reset: () => set(empty),
}));

/* ───────────── Where a notification leads ───────────── */

// Screens a notification may open. Anything else (an old app meeting a newer dashboard option) opens the inbox.
const ROUTES = ['/payments', '/journey', '/chat', '/contract', '/documents', '/news', '/partners', '/training', '/profile', '/notifications', '/my-schools', '/meetings', '/guardian'];

export function routeOf(data: NotificationData | Record<string, unknown> | undefined): Href {
  // The KT agent wrote. The route itself is the KT screen, for builds from before the KT chat.
  if (data && 'ktChat' in data && data.ktChat === true) return '/partners/kt/chat';
  const route = typeof data?.route === 'string' ? data.route : '';
  // A screen, one under it, or one with a query (a training contract: /contract?classId=…).
  const known = ROUTES.some((r) => route === r || route.startsWith(`${r}/`) || route.startsWith(`${r}?`));
  return (known ? route : '/notifications') as Href;
}

// Registered by session.ts on init to avoid a circular import (session → notifications → session).
let programSwitcher: ((group: string) => void) | null = null;
export function registerProgramSwitcher(fn: (group: string) => void) {
  programSwitcher = fn;
}

// The program whose chat the badge counts: the one being viewed, for a student in two programs (each has its own
// chat). Registered by session.ts like the switcher.
let chatProgram: () => string | undefined = () => undefined;
export function registerChatProgram(fn: () => string | undefined) {
  chatProgram = fn;
}
function chatProgramQuery() {
  const program = chatProgram();
  return program ? `?program=${encodeURIComponent(program)}` : '';
}

/** Opens what a notification points at, switching program view first when targeted, and marks it read. */
export function openNotification(n: Pick<Notification, 'id' | 'data'>) {
  if (n.id) useNotifications.getState().markRead(n.id);
  if (typeof n.data?.group === 'string' && n.data.group) programSwitcher?.(n.data.group);
  router.push(routeOf(n.data));
}

/* ───────────── Push (Expo push token → PUT /v1/devices) ───────────── */

// While the app is open a push still shows as a banner (and refreshes the bell), except a chat message while the
// chat is on screen: it's already there. Web gets no pushes, so it has no handler.
if (Platform.OS !== 'web') {
  Notifications.setNotificationHandler({
    handleNotification: async (n) => {
      const { chatOpen, ktChatOpen } = useNotifications.getState();
      const data = n.request.content.data;
      const inChat = (data?.route === '/chat' && chatOpen) || (data?.ktChat === true && ktChatOpen);
      return { shouldShowBanner: !inChat, shouldShowList: !inChat, shouldPlaySound: !inChat, shouldSetBadge: !inChat };
    },
  });
}

let pushToken: string | null = null;
let registering: Promise<string | null> | null = null;
let retryTimer: ReturnType<typeof setTimeout> | null = null;
let retries = 0;
/** After this many failures in a row, wait for the app to come back to the front instead of trying every minute. */
const MAX_RETRIES = 5;

/** Push is turned off for this app in the phone's settings: the inbox says so and links to Settings. */
export const usePushOff = create<{ off: boolean }>(() => ({ off: false }));

/** This phone is registered for the signed-in account (it gets pushes). */
export const pushRegistered = () => pushToken !== null;

/**
 * Asks for permission (once: iOS won't ask again after "Don't allow") and registers this phone for the signed-in
 * account. Simulators and Expo Go without a project id can't get a token: then nothing happens and the inbox
 * still works. Safe to call on every sign-in and whenever the app comes back to the front: the API moves a token
 * to whoever signed in last, and calls made while one is running share it. A failed attempt (no network, a
 * hiccup at Expo) tries again a minute later.
 */
export async function registerForPush(): Promise<void> {
  if (!registering) {
    const run = register();
    registering = run;
    const token = await run;
    if (registering !== run) return; // signed out meanwhile: releasePush takes this one's token
    registering = null;
    if (token) pushToken = token;
  }
  await registering;
}

/** The token this phone was registered with; null when it wasn't. Never throws. */
async function register(): Promise<string | null> {
  // No push on web (and simulators can't get a token): the inbox still works.
  if (Platform.OS === 'web' || !Device.isDevice) return null;
  if (retryTimer) clearTimeout(retryTimer);
  retryTimer = null;
  const reportFailure = criticalFailure('push_registration');
  try {
    if (Platform.OS === 'android') {
      await Notifications.setNotificationChannelAsync('default', {
        name: 'Мэдэгдэл',
        // eslint-disable-next-line import/namespace -- re-exported with export *, which the lint rule can't follow
        importance: Notifications.AndroidImportance.HIGH,
      });
    }
    let { status } = await Notifications.getPermissionsAsync();
    if (status === 'undetermined') ({ status } = await Notifications.requestPermissionsAsync());
    usePushOff.setState({ off: status === 'denied' });
    if (status !== 'granted') return null;
    const projectId = Constants.expoConfig?.extra?.eas?.projectId ?? Constants.easConfig?.projectId;
    const { data: token } = await Notifications.getExpoPushTokenAsync(projectId ? { projectId } : undefined);
    await api('/v1/devices', { method: 'PUT', body: { token, platform: Platform.OS === 'android' ? 'android' : 'ios' } });
    retries = 0;
    return token;
  } catch (e) {
    reportFailure(e);
    console.warn('[push] register failed');
    // A refusal from the API (signed out, bad token) won't fix itself in a minute; network and server errors may.
    const refused = e instanceof ApiError && e.status >= 400 && e.status < 500 && e.status !== 408 && e.status !== 429;
    if (refused || ++retries > MAX_RETRIES) return null;
    retryTimer = setTimeout(async () => {
      retryTimer = null;
      if (await hasSession()) registerForPush();
    }, 60_000);
    return null;
  }
}

/** The session ended without a sign-out (expired or revoked): stop retrying and forget this phone's token. */
export function stopPush(): void {
  if (retryTimer) clearTimeout(retryTimer);
  retryTimer = null;
  retries = 0;
  pushToken = null;
  usePushOff.setState({ off: false });
}

/**
 * Signing out: forgets this phone's registration and returns its token, for the API to remove (client.logout). All of
 * the forgetting happens before the first await, so it can't touch whoever signs in next.
 */
export async function releasePush(): Promise<string | null> {
  const token = pushToken;
  const running = registering;
  registering = null;
  stopPush();
  useNotifications.getState().reset();
  Notifications.setBadgeCountAsync(0).catch(() => undefined);
  return token ?? running;
}
