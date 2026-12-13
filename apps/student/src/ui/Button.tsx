import type { LucideIcon } from 'lucide-react-native';
import type { ReactNode } from 'react';
import { ActivityIndicator, Pressable, StyleSheet, View, type ViewStyle } from 'react-native';

import { colors, palette, radius, size as sizes } from '@/theme';

import { Icon } from './Icon';
import { Text } from './Text';

export type ButtonVariant =
  /** navy fill, white text — main CTA */
  | 'primary'
  /** white, 1.5px navy border (M01 "Нэвтрэх") */
  | 'secondary'
  /** white, 1.5px light border — secondary actions next to a primary */
  | 'outline'
  /** mascot-green fill, navy text — "Үргэлжлүүлэх" in journey cards */
  | 'accent'
  /** soft blue fill, navy text */
  | 'soft'
  /** no fill, navy text */
  | 'ghost'
  /** red text on white, light border — destructive (cancel appointment, delete account) */
  | 'danger';

export type ButtonSize = 'lg' | 'md' | 'sm' | 'xs';

export type ButtonProps = {
  label: string;
  onPress?: () => void;
  variant?: ButtonVariant;
  /** lg 52 (default CTA) · md 46 (card actions) · sm 40 (inline) · xs 36 (upload) */
  size?: ButtonSize;
  iconLeft?: LucideIcon;
  iconRight?: LucideIcon;
  disabled?: boolean;
  loading?: boolean;
  /** Stretch to fill the row (flex: 1). Default false; full-width happens naturally in column layouts. */
  flex?: boolean;
  /** Shrink to content and align start (for mini buttons inside cards). */
  inline?: boolean;
  style?: ViewStyle;
  accessibilityLabel?: string;
  children?: ReactNode;
};

const variantStyles: Record<ButtonVariant, { bg: string; bgPressed: string; fg: string; border?: string }> = {
  primary: { bg: colors.primary, bgPressed: colors.primaryPressed, fg: colors.onPrimary },
  secondary: { bg: palette.white, bgPressed: palette.blueSoft, fg: colors.primary, border: colors.primary },
  outline: { bg: palette.white, bgPressed: palette.ground, fg: colors.primary, border: colors.borderStrong },
  accent: { bg: palette.lime, bgPressed: palette.limePressed, fg: palette.navy },
  soft: { bg: palette.blueSoft, bgPressed: palette.blueRing, fg: colors.primary },
  ghost: { bg: 'transparent', bgPressed: palette.blueSoft, fg: colors.primary },
  danger: { bg: palette.white, bgPressed: palette.redSoft, fg: palette.redDeep, border: colors.borderStrong },
};

const sizeStyles: Record<ButtonSize, { height: number; radius: number; px: number; text: 'button' | 'buttonMd' | 'buttonSm'; icon: number }> = {
  lg: { height: sizes.buttonLg, radius: radius.xl, px: 20, text: 'button', icon: 18 },
  md: { height: sizes.buttonMd, radius: radius.lg, px: 16, text: 'buttonMd', icon: 18 },
  sm: { height: sizes.buttonSm, radius: radius.lg, px: 16, text: 'buttonSm', icon: 16 },
  xs: { height: sizes.buttonXs, radius: radius.md, px: 12, text: 'buttonSm', icon: 16 },
};

export function Button({
  label,
  onPress,
  variant = 'primary',
  size = 'lg',
  iconLeft,
  iconRight,
  disabled,
  loading,
  flex,
  inline,
  style,
  accessibilityLabel,
}: ButtonProps) {
  const v = variantStyles[variant];
  const s = sizeStyles[size];
  const inactive = disabled || loading;

  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={accessibilityLabel ?? label}
      accessibilityState={{ disabled: !!inactive, busy: !!loading }}
      disabled={inactive}
      onPress={onPress}
      style={({ pressed }) => [
        styles.base,
        {
          height: s.height,
          borderRadius: s.radius,
          paddingHorizontal: s.px,
          backgroundColor: pressed ? v.bgPressed : v.bg,
          borderWidth: v.border ? 1.5 : 0,
          borderColor: v.border,
          opacity: disabled ? 0.45 : 1,
        },
        flex && styles.flex,
        inline && styles.inline,
        style,
      ]}>
      {loading ? (
        <ActivityIndicator color={v.fg} />
      ) : (
        <View style={styles.content}>
          {iconLeft && <Icon icon={iconLeft} size={s.icon} color={v.fg} strokeWidth={2.2} />}
          <Text variant={s.text} color={v.fg} numberOfLines={1}>
            {label}
          </Text>
          {iconRight && <Icon icon={iconRight} size={s.icon} color={v.fg} strokeWidth={2.2} />}
        </View>
      )}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  base: { alignItems: 'center', justifyContent: 'center' },
  content: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  flex: { flex: 1 },
  inline: { alignSelf: 'flex-start' },
});
