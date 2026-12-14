import type { LucideIcon } from 'lucide-react-native';
import { Pressable, StyleSheet, type ViewStyle } from 'react-native';

import { colors, palette, radius, size } from '@/theme';

import { Icon } from './Icon';
import { Text } from './Text';

export type ChipProps = {
  label: string;
  selected?: boolean;
  onPress?: () => void;
  /**
   * `choice` (default): selected = green-soft fill + green border (filters, form choices).
   * `solid`: selected = navy fill, white text (category tabs in FAQ / News).
   */
  variant?: 'choice' | 'solid';
  /** md 36 (default) · lg 40 (onboarding, forms) */
  size?: 'md' | 'lg';
  icon?: LucideIcon;
  /** Take equal share of the row. */
  flex?: boolean;
  style?: ViewStyle;
};

export function Chip({ label, selected, onPress, variant = 'choice', size: s = 'md', icon, flex, style }: ChipProps) {
  const solidOn = variant === 'solid' && selected;
  const choiceOn = variant === 'choice' && selected;
  const fg = solidOn ? palette.white : colors.primary;

  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ selected: !!selected }}
      onPress={onPress}
      style={({ pressed }) => [
        styles.base,
        { height: s === 'lg' ? size.chipLg : size.chip },
        choiceOn && styles.choiceOn,
        solidOn && styles.solidOn,
        flex && styles.flex,
        pressed && { opacity: 0.75 },
        style,
      ]}>
      {icon && <Icon icon={icon} size={16} color={fg} />}
      <Text variant="bodyStrong" color={fg} numberOfLines={1}>
        {label}
      </Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  base: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 6,
    paddingHorizontal: 14,
    borderRadius: radius.pill,
    borderWidth: 1,
    borderColor: colors.borderStrong,
    backgroundColor: palette.white,
  },
  choiceOn: { backgroundColor: palette.greenSoft, borderColor: palette.forest },
  solidOn: { backgroundColor: palette.navy, borderColor: palette.navy },
  flex: { flex: 1 },
});
