import { Building2, House, MessageSquare, Route, User, type LucideIcon } from 'lucide-react-native';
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

const tabs: { key: TabKey; label?: string; icon: LucideIcon }[] = [
  { key: 'home', label: 'Нүүр', icon: House },
  { key: 'choose', icon: Building2 },
  { key: 'journey', label: 'Үйл явц', icon: Route },
  { key: 'chat', label: 'Зөвлөх', icon: MessageSquare },
  { key: 'profile', label: 'Профайл', icon: User },
];

/**
 * Bottom navigation (TabBar.dc.html): 5 tabs, raised navy circle for Үйл явц (journey).
 * Presentational — wire it as `tabBar` of the Expo Router Tabs layout.
 */
export function TabBar({ active, onPress, chooseLabel, chatBadge }: TabBarProps) {
  const insets = useSafeAreaInsets();
  return (
    <View
      accessibilityRole="tablist"
      accessibilityLabel="Үндсэн цэс"
      style={[styles.bar, { paddingBottom: Math.max(insets.bottom, 8), minHeight: size.tabBar }]}>
      {tabs.map((t) => {
        const on = t.key === active;
        const label = t.key === 'choose' ? chooseLabel : t.label!;
        const color = on ? colors.primary : colors.textMuted;

        if (t.key === 'journey') {
          return (
            <Pressable
              key={t.key}
              accessibilityRole="tab"
              accessibilityState={{ selected: on }}
              accessibilityLabel={label}
              onPress={() => onPress(t.key)}
              style={[styles.tab, { marginTop: -26 }]}>
              <View style={styles.fab}>
                <Icon icon={t.icon} size={26} color={palette.white} />
              </View>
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
            accessibilityLabel={t.key === 'chat' && chatBadge ? `${label}, ${chatBadge} шинэ` : label}
            onPress={() => onPress(t.key)}
            style={[styles.tab, { paddingTop: 4 }]}>
            <Icon icon={t.icon} size={24} color={color} />
            <Text variant={on ? 'tabActive' : 'tab'} color={color} numberOfLines={1}>
              {label}
            </Text>
            {t.key === 'chat' && !!chatBadge && (
              <View style={styles.badge}>
                <CountBadge count={chatBadge} />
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
  tab: { width: 72, alignItems: 'center', gap: 4 },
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
});
