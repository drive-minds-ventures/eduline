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
  disabled?: boolean;
  style?: ViewStyle;
};

export function Chip({
  label,
  selected,
  onPress,
  variant = 'choice',
  size: s = 'md',
  icon,
  flex,
  disabled,
  style,
}: ChipProps) {
  const solidOn = variant === 'solid' && selected;
  const choiceOn = variant === 'choice' && selected;
  const fg = disabled ? colors.textMuted : solidOn ? palette.white : colors.primary;

  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ selected: !!selected, disabled: !!disabled }}
      disabled={disabled}
      onPress={onPress}
      style={({ pressed }) => [
        styles.base,
        { height: s === 'lg' ? size.chipLg : size.chip },
        choiceOn && styles.choiceOn,
        solidOn && styles.solidOn,
        disabled && styles.disabled,
        flex && styles.flex,
        pressed && !disabled && { opacity: 0.75 },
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
  disabled: { backgroundColor: palette.ground, borderColor: colors.divider, opacity: 0.7 },
  flex: { flex: 1 },
});
