import { Check } from 'lucide-react-native';
import { isValidElement, type ReactNode } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';

import { colors, palette, radius, shadow } from '@/theme';

import { Icon } from './Icon';
import { Text } from './Text';

/* ───────────── Switch (M18, M49): 46×28, navy when on ───────────── */

export type SwitchProps = {
  value: boolean;
  onValueChange: (v: boolean) => void;
  accessibilityLabel: string;
  disabled?: boolean;
};

export function Switch({ value, onValueChange, accessibilityLabel, disabled }: SwitchProps) {
  return (
    <Pressable
      accessibilityRole="switch"
      accessibilityLabel={accessibilityLabel}
      accessibilityState={{ checked: value, disabled }}
      aria-checked={value}
      disabled={disabled}
      onPress={() => onValueChange(!value)}
      hitSlop={8}
      style={[styles.track, { backgroundColor: value ? palette.navy : palette.dotIdle, opacity: disabled ? 0.5 : 1 }]}>
      <View style={[styles.knob, value ? { right: 3 } : { left: 3 }]} />
    </Pressable>
  );
}

/* ───────────── Checkbox (M06, M34): 22px navy box + label ───────────── */

export type CheckboxProps = {
  checked: boolean;
  onChange: (v: boolean) => void;
  /** Text or rich content next to the box. */
  label: ReactNode;
  required?: boolean;
};

export function Checkbox({ checked, onChange, label, required }: CheckboxProps) {
  return (
    <Pressable
      accessibilityRole="checkbox"
      accessibilityState={{ checked }}
      onPress={() => onChange(!checked)}
      style={styles.cbRow}>
      <View style={[styles.box, checked && styles.boxOn]}>
        {checked && <Icon icon={Check} size={16} color={palette.white} strokeWidth={3} />}
      </View>
      <View style={styles.cbLabel}>
        {!isValidElement(label) ? (
          <Text variant="body">
            {label}
            {required && <Text color={palette.red}> *</Text>}
          </Text>
        ) : (
          label
        )}
      </View>
    </Pressable>
  );
}

/* ───────────── RadioDot: 26px circle used in selectable cards ───────────── */

export function RadioDot({ selected }: { selected: boolean }) {
  return (
    <View style={[styles.dot, selected ? styles.dotOn : styles.dotOff]}>
      {selected && <Icon icon={Check} size={16} color="primary" strokeWidth={3} />}
    </View>
  );
}

const styles = StyleSheet.create({
  track: { width: 46, height: 28, borderRadius: 14, justifyContent: 'center' },
  knob: {
    position: 'absolute',
    top: 3,
    width: 22,
    height: 22,
    borderRadius: 11,
    backgroundColor: palette.white,
    ...shadow.knob,
  },
  cbRow: { flexDirection: 'row', gap: 12, alignItems: 'flex-start' },
  cbLabel: { flex: 1, paddingTop: 1 },
  box: {
    width: 22,
    height: 22,
    borderRadius: radius.xs + 2,
    borderWidth: 2,
    borderColor: colors.borderStrong,
    backgroundColor: palette.white,
    alignItems: 'center',
    justifyContent: 'center',
  },
  boxOn: { backgroundColor: palette.navy, borderColor: palette.navy },
  dot: { width: 26, height: 26, borderRadius: 13, alignItems: 'center', justifyContent: 'center' },
  dotOn: { backgroundColor: palette.lime },
  dotOff: { borderWidth: 2, borderColor: palette.dotIdle, backgroundColor: palette.white },
});
