import { Bell, X } from 'lucide-react-native';
import { useEffect, useState } from 'react';
import { Animated, Pressable, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { create } from 'zustand';

import type { Notification } from '@eduline/api';

import { palette, radius, shadow } from '@/theme';
import { Icon, Text } from '@/ui';

import { openNotification } from './notifications';

/** The notification shown on top of the app right now (null: none). */
export const useNotificationPopup = create<{ item: Notification | null; show: (n: Notification) => void; hide: () => void }>(
  (set) => ({
    item: null,
    show: (item) => set({ item }),
    hide: () => set({ item: null }),
  }),
);

const SHOW_MS = 6000;

/**
 * A notification that arrives while the app is open, as a card sliding in at the top: tap it to open what it points
 * at, close it with ×, or it goes by itself after a few seconds. Mount it once, after the screens.
 */
export function NotificationPopup() {
  const item = useNotificationPopup((s) => s.item);
  const hide = useNotificationPopup((s) => s.hide);
  const insets = useSafeAreaInsets();
  const [y] = useState(() => new Animated.Value(-160));

  useEffect(() => {
    if (!item) return;
    y.setValue(-160);
    Animated.spring(y, { toValue: 0, useNativeDriver: true, bounciness: 4 }).start();
    const t = setTimeout(() => Animated.timing(y, { toValue: -160, duration: 200, useNativeDriver: true }).start(hide), SHOW_MS);
    return () => clearTimeout(t);
  }, [item, y, hide]);

  if (!item) return null;
  return (
    <Animated.View pointerEvents="box-none" style={[styles.wrap, { top: insets.top + 8, transform: [{ translateY: y }] }]}>
      <Pressable
        style={styles.card}
        accessibilityRole="button"
        accessibilityLabel={`${item.title}. ${item.body}`}
        onPress={() => {
          hide();
          openNotification(item);
        }}>
        <View style={styles.icon}>
          <Icon icon={Bell} size={18} color={palette.navy} />
        </View>
        <View style={{ flex: 1, gap: 2 }}>
          <Text variant="bodyBold" color="primary" numberOfLines={1}>
            {item.title}
          </Text>
          {item.body !== '' && (
            <Text variant="caption" color="textMuted" numberOfLines={2}>
              {item.body}
            </Text>
          )}
        </View>
        <Pressable onPress={hide} hitSlop={12} accessibilityRole="button" accessibilityLabel="Хаах">
          <Icon icon={X} size={18} color="textMuted" />
        </Pressable>
      </Pressable>
    </Animated.View>
  );
}

const styles = StyleSheet.create({
  wrap: { position: 'absolute', left: 12, right: 12, zIndex: 100, alignItems: 'center' },
  card: {
    width: '100%',
    maxWidth: 520,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    padding: 12,
    borderRadius: radius.card,
    backgroundColor: palette.white,
    borderWidth: 1,
    borderColor: palette.line,
    ...shadow.fab,
  },
  icon: { width: 36, height: 36, borderRadius: radius.md, backgroundColor: palette.lime, alignItems: 'center', justifyContent: 'center' },
});
