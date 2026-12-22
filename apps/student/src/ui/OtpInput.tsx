import { useRef, useState, type ComponentRef } from 'react';
import { Pressable, StyleSheet, TextInput, View } from 'react-native';

import Animated, { FadeInUp, ReduceMotion } from 'react-native-reanimated';

import { colors, palette, radius } from '@/theme';

import { Text } from './Text';

const digitEntry = FadeInUp.duration(150).withInitialValues({ transform: [{ translateY: 5 }] }).reduceMotion(ReduceMotion.System);

export type OtpInputProps = {
  value: string;
  onChange: (value: string) => void;
  length?: number;
  autoFocus?: boolean;
  animated?: boolean;
};

/** Six boxes (48×58) backed by one hidden TextInput, so paste and SMS autofill work. */
export function OtpInput({ value, onChange, length = 6, autoFocus = true, animated = false }: OtpInputProps) {
  const ref = useRef<ComponentRef<typeof TextInput>>(null);
  const [focused, setFocused] = useState(false);

  return (
    <Pressable onPress={() => ref.current?.focus()} accessibilityLabel="Баталгаажуулах код" style={styles.row}>
      {Array.from({ length }, (_, i) => {
        const active = focused && (i === value.length || (i === length - 1 && value.length === length));
        return (
          <View key={i} style={[styles.box, animated && !!value[i] && styles.filled, active && styles.active]}>
            {!!value[i] && (
              <Animated.View key={value[i]} entering={animated ? digitEntry : undefined}>
                <Text variant="h2" color="primary" style={styles.digit}>{value[i]}</Text>
              </Animated.View>
            )}
          </View>
        );
      })}
      <TextInput
        ref={ref}
        value={value}
        onChangeText={(t) => onChange(t.replace(/\D/g, '').slice(0, length))}
        keyboardType="number-pad"
        textContentType="oneTimeCode"
        autoComplete="sms-otp"
        maxLength={length}
        autoFocus={autoFocus}
        onFocus={() => setFocused(true)}
        onBlur={() => setFocused(false)}
        style={styles.hidden}
      />
    </Pressable>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: 'row', justifyContent: 'space-between', gap: 8 },
  box: {
    width: 48, flexShrink: 1,
    height: 58,
    borderRadius: radius.lg,
    borderWidth: 1,
    borderColor: colors.borderStrong,
    backgroundColor: palette.white,
    alignItems: 'center',
    justifyContent: 'center',
  },
  filled: { backgroundColor: palette.blueSoft, borderColor: palette.navy },
  active: { borderWidth: 2, borderColor: colors.primary },
  digit: { fontFamily: 'Inter_700Bold', fontSize: 24, letterSpacing: 0 },
  hidden: { position: 'absolute', opacity: 0, width: 1, height: 1 },
});
