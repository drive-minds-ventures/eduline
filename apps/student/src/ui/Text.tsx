import { Text as RNText, type TextProps as RNTextProps, type TextStyle } from 'react-native';

import { colors, typography, type ColorToken, type TypographyVariant } from '@/theme';

export type TextProps = RNTextProps & {
  variant?: TypographyVariant;
  /** A semantic color token or any color string. Headings default to `heading`, others to `text`. */
  color?: ColorToken | (string & {});
  align?: TextStyle['textAlign'];
};

const headingVariants: TypographyVariant[] = ['display', 'h1', 'h2', 'h3', 'h4', 'h5'];

export function Text({ variant = 'body', color, align, style, ...rest }: TextProps) {
  const fallback = headingVariants.includes(variant) ? colors.heading : colors.text;
  const resolved = color ? ((colors as Record<string, string>)[color] ?? color) : fallback;
  return (
    <RNText
      accessibilityRole={headingVariants.includes(variant) ? 'header' : undefined}
      style={[typography[variant], { color: resolved, textAlign: align }, style]}
      {...rest}
    />
  );
}
