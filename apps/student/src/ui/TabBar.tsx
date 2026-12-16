import { Building2, House, MessageSquare, Newspaper, Route, User, type LucideIcon } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { colors, palette, shadow, size } from '@/theme';

import { CountBadge } from './Display';
import { Icon } from './Icon';
import { Text } from './Text';

export type TabKey = 'home' | 'choose' | 'journey' | 'chat' | 'profile';

export type TabBarProps = {
  /** Highlighted tab; 'none' for stacked screens that keep the bar (M42, M44). */
  active: TabKey | 'none';
  onPress: (tab: TabKey) => void;
  /** Group-dependent label of the 2nd tab: "Хөтөлбөр" (academy) or "Сургуулиуд". */
  chooseLabel: string;
  /** Unread advisor messages — red badge on Зөвлөх. */
  chatBadge?: number;
};

type Item<K extends string> = { key: K; label: string; icon: LucideIcon; raised?: boolean; badge?: number };

/**
 * Bottom navigation (TabBar.dc.html): 5 tabs, raised navy circle for Үйл явц (journey).
 * Presentational — wire it as `tabBar` of the Expo Router Tabs layout.
 */
export function TabBar({ active, onPress, chooseLabel, chatBadge }: TabBarProps) {
  const items: Item<TabKey>[] = [
    { key: 'home', label: 'Нүүр', icon: House },
    { key: 'choose', label: chooseLabel, icon: Building2 },
    { key: 'journey', label: 'Үйл явц', icon: Route, raised: true },
    { key: 'chat', label: 'Зөвлөх', icon: MessageSquare, badge: chatBadge },
    { key: 'profile', label: 'Профайл', icon: User },
  ];
  return <Bar items={items} active={active} onPress={onPress} />;
}

export type GuardianTabKey = 'home' | 'progress' | 'content' | 'profile';

/**
 * Bottom navigation of the parent view (no artboard): the student bar's look, with the parent's 4 tabs.
 * `progressBadge`: things waiting for the parent (eg. a contract to co-sign), shown on Явц.
 */
export function GuardianTabBar({ active, onPress, progressBadge }: { active: GuardianTabKey | 'none'; onPress: (tab: GuardianTabKey) => void; progressBadge?: number }) {
  const items: Item<GuardianTabKey>[] = [
    { key: 'home', label: 'Нүүр', icon: House },
    { key: 'progress', label: 'Явц', icon: Route, raised: true, badge: progressBadge },
    { key: 'content', label: 'Мэдээ', icon: Newspaper },
    { key: 'profile', label: 'Профайл', icon: User },
  ];
  return <Bar items={items} active={active} onPress={onPress} />;
}

function Bar<K extends string>({ items, active, onPress }: { items: Item<K>[]; active: K | 'none'; onPress: (tab: K) => void }) {
  const insets = useSafeAreaInsets();
  return (
    <View
      accessibilityRole="tablist"
      accessibilityLabel="Үндсэн цэс"
      style={[styles.bar, { paddingBottom: Math.max(insets.bottom, 8), minHeight: size.tabBar }]}>
      {items.map((t) => {
        const on = t.key === active;
        const label = t.label;
        const color = on ? colors.primary : colors.textMuted;

        if (t.raised) {
          return (
            <Pressable
              key={t.key}
              accessibilityRole="tab"
              accessibilityState={{ selected: on }}
              accessibilityLabel={t.badge ? `${label}, ${t.badge} хүлээгдэж буй` : label}
              onPress={() => onPress(t.key)}
              style={[styles.tab, { marginTop: -26 }]}>
              <View style={styles.fab}>
                <Icon icon={t.icon} size={26} color={palette.white} />
              </View>
              {!!t.badge && (
                <View style={styles.fabBadge}>
                  <CountBadge count={t.badge} />
                </View>
              )}
              <Text variant={on ? 'tabActive' : 'tab'} color={color}>
                {label}
              </Text>
            </Pressable>
          );
        }

        return (
          <Pressable
            key={t.key}
            accessibilityRole="tab"
            accessibilityState={{ selected: on }}
            accessibilityLabel={t.badge ? `${label}, ${t.badge} шинэ` : label}
            onPress={() => onPress(t.key)}
            style={[styles.tab, { paddingTop: 4 }]}>
            <Icon icon={t.icon} size={24} color={color} />
            <Text variant={on ? 'tabActive' : 'tab'} color={color} numberOfLines={1}>
              {label}
            </Text>
            {!!t.badge && (
              <View style={styles.badge}>
                <CountBadge count={t.badge} />
              </View>
            )}
          </Pressable>
        );
      })}
    </View>
  );
}

const styles = StyleSheet.create({
  bar: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    justifyContent: 'space-around',
    backgroundColor: palette.white,
    borderTopWidth: 1,
    borderTopColor: colors.border,
    paddingTop: 8,
    paddingHorizontal: 6,
  },
  tab: { width: 72, flexShrink: 1, minWidth: 0, alignItems: 'center', gap: 4 },
  fab: {
    width: size.tabFab,
    height: size.tabFab,
    borderRadius: size.tabFab / 2,
    backgroundColor: palette.navy,
    borderWidth: 4,
    borderColor: palette.white,
    alignItems: 'center',
    justifyContent: 'center',
    ...shadow.fab,
  },
  badge: { position: 'absolute', top: 0, right: 18 },
  fabBadge: { position: 'absolute', top: -2, right: 8 },
});
