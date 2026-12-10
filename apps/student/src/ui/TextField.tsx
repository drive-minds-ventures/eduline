import { Eye, EyeOff } from 'lucide-react-native';
import { useState, type ReactNode } from 'react';
import { Pressable, StyleSheet, TextInput, View, type TextInputProps } from 'react-native';

import { colors, fontFamily, palette, radius, size } from '@/theme';

import { Icon } from './Icon';
import { Text } from './Text';

export type TextFieldProps = Omit<TextInputProps, 'style'> & {
  inputStyle?: TextInputProps['style'];
  label?: string;
  /** Appends "(заавал биш)" to the label. */
  optional?: boolean;
  /** Boxed prefix to the left of the input, e.g. "+976". */
  prefix?: string;
  /** Helper text under the field. */
  hint?: string;
  error?: string;
  /** Element rendered at the right edge inside the field. */
  right?: ReactNode;
  /** Element rendered at the left edge inside the field (eg. a search icon). */
  left?: ReactNode;
  /** Shows an eye toggle and hides the value. */
  password?: boolean;
};

export function TextField({
  inputStyle,
  label,
  optional,
  prefix,
  hint,
  error,
  right,
  left,
  password,
  onFocus,
  onBlur,
  ...input
}: TextFieldProps) {
  const [focused, setFocused] = useState(false);
  const [hidden, setHidden] = useState(true);
  const borderColor = error ? palette.red : focused ? colors.primary : colors.borderStrong;

  return (
    <View style={styles.wrap}>
      {label && (
        <Text variant="label">
          {label}
          {optional && (
            <Text variant="caption" color="textMuted">
              {' '}
              (заавал биш)
            </Text>
          )}
        </Text>
      )}
      <View style={styles.row}>
        {prefix && (
          <View style={styles.prefix}>
            <Text variant="bodyLgStrong" color="primary">
              {prefix}
            </Text>
          </View>
        )}
        <View style={[styles.field, { borderColor, borderWidth: focused ? 1.5 : 1 }]}>
          {left}
          <TextInput
            accessibilityLabel={label}
            placeholderTextColor={colors.textPlaceholder}
            secureTextEntry={password && hidden}
            onFocus={(e) => {
              setFocused(true);
              onFocus?.(e);
            }}
            onBlur={(e) => {
              setFocused(false);
              onBlur?.(e);
            }}
            style={[styles.input, inputStyle]}
            {...input}
          />
          {password && (
            <Pressable
              accessibilityRole="button"
              accessibilityLabel={hidden ? 'Нууц үг харуулах' : 'Нууц үг нуух'}
              onPress={() => setHidden((h) => !h)}
              hitSlop={10}>
              <Icon icon={hidden ? Eye : EyeOff} size={20} color="textMuted" />
            </Pressable>
          )}
          {right}
        </View>
      </View>
      {(error || hint) && (
        <Text variant="small" color={error ? palette.redDeep : 'textMuted'}>
          {error ?? hint}
        </Text>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { gap: 8 },
  row: { flexDirection: 'row', gap: 8 },
  prefix: {
    height: size.input,
    paddingHorizontal: 14,
    borderWidth: 1,
    borderColor: colors.borderStrong,
    borderRadius: radius.lg,
    backgroundColor: palette.white,
    justifyContent: 'center',
  },
  field: {
    flex: 1,
    height: size.input,
    borderRadius: radius.lg,
    backgroundColor: palette.white,
    paddingHorizontal: 14,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
  },
  input: {
    flex: 1,
    height: '100%',
    fontFamily: fontFamily.regular,
    fontSize: 15,
    color: colors.text,
  },
});
