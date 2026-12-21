import * as Notifications from 'expo-notifications';
import { useEffect, useRef } from 'react';
import { AppState, Platform } from 'react-native';

import type { NotificationPage } from '@eduline/api';

import { api } from '@/lib/api';

import { useNotificationPopup } from './NotificationPopup';
import { openNotification, pushRegistered, registerForPush, useNotifications } from './notifications';

// Push only exists on phones. On web, expo-notifications throws on the last tap (getLastNotificationResponse) and
// does nothing with listeners, so the web app keeps only the bell and the chat badge fresh.
const pushSupported = Platform.OS !== 'web';
const noResponse = (): Notifications.NotificationResponse | null | undefined => null;
const useLastResponse = pushSupported ? Notifications.useLastNotificationResponse : noResponse;

/**
 * Push for whoever is signed in (mounted by the student's tabs layout, and by the guardian's with chat off: a parent
 * has no chat): registers this phone, keeps the bell's dot and the chat tab's badge fresh
 * (on sign-in, when a push arrives, when the app comes back to the front, which also retries a registration that
 * didn't go through), and opens what a tapped push points at,
 * including the push that launched the app.
 */
export function usePush(userId: string | null, { chat = true, popup = false }: { chat?: boolean; popup?: boolean } = {}) {
  useInAppPopup(popup ? userId : null);

  useEffect(() => {
    if (!userId) return;
    const { refreshUnread, refreshChat } = useNotifications.getState();
    const refresh = () => {
      refreshUnread(userId);
      if (chat) refreshChat(userId);
    };
    registerForPush();
    refresh();
    const received = pushSupported ? Notifications.addNotificationReceivedListener(refresh) : null;
    const front = AppState.addEventListener('change', (s) => {
      if (s !== 'active') return;
      refresh();
      // Not registered yet (no network at launch, or push just turned on in Settings): try again.
      if (!pushRegistered()) registerForPush();
    });
    return () => {
      received?.remove();
      front.remove();
    };
  }, [userId, chat]);

  // A tap, while running or from a cold start. Each response is handled once.
  const last = useLastResponse();
  const handled = useRef<string | null>(null);
  useEffect(() => {
    if (!userId || !last || last.actionIdentifier !== Notifications.DEFAULT_ACTION_IDENTIFIER) return;
    const id = last.notification.request.identifier;
    if (handled.current === id) return;
    handled.current = id;
    const data = last.notification.request.content.data ?? {};
    openNotification({ id: Number(data.notificationId) || 0, data });
    Notifications.clearLastNotificationResponseAsync().catch(() => undefined);
  }, [userId, last]);
}

const POLL_MS = 20_000;

/**
 * While the app is open, a new notification slides in at the top (NotificationPopup). A phone that gets pushes
 * already shows the push as a banner (setNotificationHandler), so this is for the rest: the web app, Expo Go, a
 * phone with push turned off. It looks at the newest notification every 20 seconds while the app is in front.
 */
function useInAppPopup(userId: string | null) {
  const newest = useRef<{ userId: string; id: number } | null>(null);
  useEffect(() => {
    if (!userId) return;
    let alive = true;
    const check = async () => {
      if (AppState.currentState !== 'active' || (pushSupported && pushRegistered())) return;
      try {
        const { items } = await api<NotificationPage>('/v1/notifications?limit=1');
        const n = items[0];
        if (!alive) return;
        if (!n) {
          // An empty inbox is a starting point too: the very first notification then shows.
          if (newest.current?.userId !== userId) newest.current = { userId, id: 0 };
          return;
        }
        const before = newest.current?.userId === userId ? newest.current.id : null;
        newest.current = { userId, id: Math.max(n.id, before ?? 0) };
        // The first look only notes where we are: what came before opening the app is in the inbox already.
        if (before !== null && n.id > before && !n.read) {
          useNotificationPopup.getState().show(n);
          useNotifications.getState().refreshUnread(userId);
        }
      } catch {
        // offline: try again on the next tick
      }
    };
    void check();
    const timer = setInterval(check, POLL_MS);
    const front = AppState.addEventListener('change', (s) => s === 'active' && void check());
    return () => {
      alive = false;
      clearInterval(timer);
      front.remove();
    };
  }, [userId]);
}
