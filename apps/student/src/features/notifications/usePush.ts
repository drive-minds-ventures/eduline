import * as Notifications from 'expo-notifications';
import { useEffect, useRef } from 'react';
import { AppState } from 'react-native';

import type { User } from '@/data/types';

import { openNotification, registerForPush, useNotifications } from './notifications';

/**
 * Push for the signed-in student (mounted by the tabs layout): registers this phone, keeps the bell's dot and the
 * chat tab's badge fresh
 * (on sign-in, when a push arrives, when the app comes back to the front), and opens what a tapped push points at,
 * including the push that launched the app.
 */
export function usePush(user: User | null) {
  const userId = user?.account ? user.id : null;

  useEffect(() => {
    if (!userId) return;
    const { refreshUnread, refreshChat } = useNotifications.getState();
    const refresh = () => { refreshUnread(userId); refreshChat(userId); };
    registerForPush();
    refresh();
    const received = Notifications.addNotificationReceivedListener(refresh);
    const front = AppState.addEventListener('change', (s) => {
      if (s === 'active') refresh();
    });
    return () => {
      received.remove();
      front.remove();
    };
  }, [userId]);

  // A tap, while running or from a cold start. Each response is handled once.
  const last = Notifications.useLastNotificationResponse();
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
