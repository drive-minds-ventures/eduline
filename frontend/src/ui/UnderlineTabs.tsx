import { Pressable, ScrollView, StyleSheet, View } from 'react-native';

import { colors, palette } from '@/theme';

import { Text } from './Text';

export type UnderlineTabsProps<T extends string> = {
  tabs: { value: T; label: string }[];
  value: T;
  onChange: (value: T) => void;
  /** Side padding so the row lines up with screen content (default 20). */
  paddingX?: number;
};

/** Text tabs with a 3px navy underline on the active one (M15, M19). Scrolls if it overflows. */
export function UnderlineTabs<T extends string>({ tabs, value, onChange, paddingX = 20 }: UnderlineTabsProps<T>) {
  return (
    <View style={styles.wrap}>
      <ScrollView
        horizontal
        showsHorizontalScrollIndicator={false}
        contentContainerStyle={{ paddingHorizontal: paddingX, gap: 18 }}
        accessibilityRole="tablist">
        {tabs.map((t) => {
          const on = t.value === value;
          return (
            <Pressable
              key={t.value}
              accessibilityRole="tab"
              accessibilityState={{ selected: on }}
              onPress={() => onChange(t.value)}
              style={[styles.tab, on && styles.on]}>
              <Text variant="bodyStrong" color={on ? 'primary' : 'textMuted'}>
                {t.label}
              </Text>
            </Pressable>
          );
        })}
      </ScrollView>
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { borderBottomWidth: 1, borderBottomColor: colors.border },
  tab: { height: 40, paddingHorizontal: 4, justifyContent: 'center', borderBottomWidth: 3, borderBottomColor: 'transparent', marginBottom: -1 },
  on: { borderBottomColor: palette.navy },
});
