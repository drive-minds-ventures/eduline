import type { LucideIcon } from 'lucide-react-native';
import { Pressable, StyleSheet, View, type ViewStyle } from 'react-native';

import { colors, palette, radius, size } from '@/theme';

import { Icon } from './Icon';

export type IconButtonVariant =
  /** white, 1px border — default header button (back, help, bell) */
  | 'outlined'
  /** white, no border — on photos / soft heroes */
  | 'plain'
  /** transparent — inside headers like chat */
  | 'ghost'
  /** translucent white on navy */
  | 'onPrimary';

export type IconButtonProps = {
  icon: LucideIcon;
  /** Required — icon-only buttons need a spoken label (the artboards' aria-label). */
  accessibilityLabel: string;
  onPress?: () => void;
  variant?: IconButtonVariant;
  /** Small red dot (unread notifications). */
  dot?: boolean;
  iconSize?: number;
  style?: ViewStyle;
};

const variants: Record<IconButtonVariant, { bg: string; fg: string; border?: string }> = {
  outlined: { bg: palette.white, fg: colors.primary, border: colors.border },
  plain: { bg: palette.white, fg: colors.primary },
  ghost: { bg: 'transparent', fg: colors.primary },
  onPrimary: { bg: 'rgba(255,255,255,0.14)', fg: palette.white },
};

export function IconButton({
  icon,
  accessibilityLabel,
  onPress,
  variant = 'outlined',
  dot,
  iconSize = 20,
  style,
}: IconButtonProps) {
  const v = variants[variant];
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={accessibilityLabel}
      onPress={onPress}
      hitSlop={4}
      style={({ pressed }) => [
        styles.base,
        { backgroundColor: v.bg, borderWidth: v.border ? 1 : 0, borderColor: v.border, opacity: pressed ? 0.7 : 1 },
        style,
      ]}>
      <Icon icon={icon} size={iconSize} color={v.fg} />
      {dot && <View style={styles.dot} />}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  base: {
    width: size.iconButton,
    height: size.iconButton,
    borderRadius: radius.lg,
    alignItems: 'center',
    justifyContent: 'center',
  },
  dot: {
    position: 'absolute',
    top: 9,
    right: 10,
    width: 9,
    height: 9,
    borderRadius: 5,
    backgroundColor: palette.red,
    borderWidth: 2,
    borderColor: palette.white,
  },
});
