import Constants from 'expo-constants';
import * as Device from 'expo-device';
import * as Notifications from 'expo-notifications';
import { router, type Href } from 'expo-router';
import { Platform } from 'react-native';
import { create } from 'zustand';

import type { Notification, NotificationData, NotificationPage } from '@eduline/api';

import { api } from '@/lib/api';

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
  markRead: (id: number) => void;
  markAllRead: () => void;
  reset: () => void;
};

const empty = { userId: null, items: [], nextCursor: '', unread: 0, loading: false, error: false };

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
      Notifications.setBadgeCountAsync(count).catch(() => undefined);
    } catch {
      // keep the last count: a missing dot is better than an error on the home screen
    }
  },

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
    Notifications.setBadgeCountAsync(0).catch(() => undefined);
    api('/v1/notifications/read-all', { method: 'POST' }).catch(() => undefined);
  },

  reset: () => set(empty),
}));

/* ───────────── Where a notification leads ───────────── */

// Screens a notification may open. Anything else (an old app meeting a newer dashboard option) opens the inbox.
const ROUTES = ['/journey', '/chat', '/contract', '/documents', '/news', '/partners', '/training', '/profile', '/notifications'];

export function routeOf(data: NotificationData | Record<string, unknown> | undefined): Href {
  const route = typeof data?.route === 'string' ? data.route : '';
  const known = ROUTES.some((r) => route === r || route.startsWith(`${r}/`));
  return (known ? route : '/notifications') as Href;
}

/** Opens what a notification points at and marks it read. */
export function openNotification(n: Pick<Notification, 'id' | 'data'>) {
  if (n.id) useNotifications.getState().markRead(n.id);
  router.push(routeOf(n.data));
}

/* ───────────── Push (Expo push token → PUT /v1/devices) ───────────── */

// While the app is open a push still shows as a banner (and refreshes the bell).
Notifications.setNotificationHandler({
  handleNotification: async () => ({ shouldShowBanner: true, shouldShowList: true, shouldPlaySound: true, shouldSetBadge: true }),
});

let pushToken: string | null = null;

/**
 * Asks for permission (once: iOS won't ask again after "Don't allow") and registers this phone for the signed-in
 * account. Simulators and Expo Go without a project id can't get a token: then nothing happens and the inbox
 * still works. Safe to call on every sign-in: the API moves a token to whoever signed in last.
 */
export async function registerForPush(): Promise<void> {
  if (!Device.isDevice) return;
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
    if (status !== 'granted') return;
    const projectId = Constants.expoConfig?.extra?.eas?.projectId ?? Constants.easConfig?.projectId;
    const { data: token } = await Notifications.getExpoPushTokenAsync(projectId ? { projectId } : undefined);
    await api('/v1/devices', { method: 'PUT', body: { token, platform: Platform.OS === 'android' ? 'android' : 'ios' } });
    pushToken = token;
  } catch (e) {
    console.warn('[push] register failed', e instanceof Error ? e.message : e);
  }
}

/** Before signing out: this phone stops getting the account's pushes. Needs the session still valid. */
export async function unregisterPush(): Promise<void> {
  const token = pushToken;
  pushToken = null;
  useNotifications.getState().reset();
  Notifications.setBadgeCountAsync(0).catch(() => undefined);
  if (!token) return;
  await api(`/v1/devices/${encodeURIComponent(token)}`, { method: 'DELETE' }).catch(() => undefined);
}
