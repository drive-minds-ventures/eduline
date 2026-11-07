import { Pressable, StyleSheet, View } from 'react-native';

import { colors, palette, radius, shadow } from '@/theme';

import { Text } from './Text';

export type SegmentOption<T extends string> = { value: T; label: string };

export type SegmentedControlProps<T extends string> = {
  options: SegmentOption<T>[];
  value: T;
  onChange: (value: T) => void;
  /** 38 (lists, default) or 40 (forms). */
  height?: 38 | 40;
  accessibilityLabel?: string;
};

/** Grey track (#E9EDF4) with a white raised segment — M02, M12, M16, M39, M48. */
export function SegmentedControl<T extends string>({
  options,
  value,
  onChange,
  height = 38,
  accessibilityLabel,
}: SegmentedControlProps<T>) {
  return (
    <View style={styles.track} accessibilityRole="tablist" accessibilityLabel={accessibilityLabel}>
      {options.map((o) => {
        const on = o.value === value;
        return (
          <Pressable
            key={o.value}
            accessibilityRole="tab"
            accessibilityState={{ selected: on }}
            onPress={() => onChange(o.value)}
            style={[styles.seg, { height }, on && styles.on]}>
            <Text variant="bodyStrong" color={on ? 'primary' : 'textMuted'} numberOfLines={1}>
              {o.label}
            </Text>
          </Pressable>
        );
      })}
    </View>
  );
}

const styles = StyleSheet.create({
  track: { flexDirection: 'row', gap: 4, backgroundColor: palette.track, borderRadius: radius.lg, padding: 4 },
  seg: { flex: 1, borderRadius: radius.md, alignItems: 'center', justifyContent: 'center', paddingHorizontal: 6 },
  on: { backgroundColor: colors.surface, ...shadow.segment },
});
