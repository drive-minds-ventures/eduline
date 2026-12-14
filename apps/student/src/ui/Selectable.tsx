import { Image, Pressable, StyleSheet, View } from 'react-native';

import { colors, groupThemes, palette, radius, type Group } from '@/theme';

import { RadioDot } from './Toggles';
import { Text } from './Text';

/* ───────────── GroupRadioCard (M07, M46) ───────────── */

export function GroupRadioCard({ group, selected, onPress, badge }: { group: Group; selected: boolean; onPress: () => void; /** eg. "Одоогийн" */ badge?: string }) {
  const g = groupThemes[group];
  return (
    <Pressable
      accessibilityRole="radio"
      accessibilityState={{ checked: selected }}
      onPress={onPress}
      style={[styles.grp, selected ? styles.selected : styles.idle]}>
      <View style={[styles.mascotBox, { backgroundColor: g.soft }]}>
        <Image source={g.mascot} style={{ height: 62, width: 62 }} resizeMode="contain" />
      </View>
      <View style={{ flex: 1, gap: 3 }}>
        <Text variant="kicker" color={g.accentText}>
          {g.kicker}
        </Text>
        <Text variant="h5">{g.title}</Text>
        <Text variant="caption" color="textMuted">
          {g.description}
        </Text>
        {badge && (
          <Text variant="smallStrong" color="success">
            {badge}
          </Text>
        )}
      </View>
      <RadioDot selected={selected} />
    </Pressable>
  );
}

/* ───────────── OptionCard: title + sub, navy border when selected (M07 apply-from, M31 format, M35 plans) ───────────── */

export function OptionCard({ title, subtitle, selected, onPress, flex = true }: { title: string; subtitle?: string; selected: boolean; onPress: () => void; flex?: boolean }) {
  return (
    <Pressable
      accessibilityRole="radio"
      accessibilityState={{ checked: selected }}
      onPress={onPress}
      style={[styles.opt, flex && { flex: 1 }, { borderColor: selected ? palette.navy : colors.borderStrong, borderWidth: selected ? 2 : 1.5 }]}>
      <Text variant="bodyStrong" color="primary">
        {title}
      </Text>
      {subtitle && (
        <Text variant="small" color="textMuted" style={{ fontFamily: 'Inter_500Medium' }}>
          {subtitle}
        </Text>
      )}
    </Pressable>
  );
}

/* ───────────── OptionRow: lettered answer (quiz M22) ───────────── */

export function OptionRow({ letter, label, selected, onPress }: { letter: string; label: string; selected: boolean; onPress: () => void }) {
  return (
    <Pressable
      accessibilityRole="radio"
      accessibilityState={{ checked: selected }}
      onPress={onPress}
      style={[styles.row, selected ? { borderWidth: 2, borderColor: palette.forest, backgroundColor: palette.greenWash } : { borderWidth: 1, borderColor: colors.border, backgroundColor: palette.white }]}>
      <View style={[styles.letter, { backgroundColor: selected ? palette.lime : palette.blueSoft }]}>
        <Text variant="bodyBold" color="primary">
          {letter}
        </Text>
      </View>
      <Text variant="bodyLgStrong" style={{ flex: 1 }}>
        {label}
      </Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  grp: { flexDirection: 'row', alignItems: 'center', gap: 12, padding: 12, borderRadius: radius.lgCard, backgroundColor: palette.white },
  selected: { borderWidth: 2, borderColor: palette.forest },
  idle: { borderWidth: 1, borderColor: colors.border },
  mascotBox: { width: 68, height: 68, borderRadius: radius.xl, alignItems: 'center', justifyContent: 'flex-end', overflow: 'hidden' },
  opt: { gap: 2, paddingVertical: 10, paddingHorizontal: 12, borderRadius: radius.lg, backgroundColor: palette.white },
  row: { flexDirection: 'row', alignItems: 'center', gap: 14, paddingVertical: 14, paddingHorizontal: 16, borderRadius: radius.card },
  letter: { width: 36, height: 36, borderRadius: 10, alignItems: 'center', justifyContent: 'center' },
});
