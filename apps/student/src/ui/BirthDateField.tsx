import { Check, ChevronDown } from 'lucide-react-native';
import { useState } from 'react';
import { Modal, Pressable, ScrollView, StyleSheet, View } from 'react-native';

import { colors, palette, radius, size } from '@/theme';

import { Icon } from './Icon';
import { Text } from './Text';

type Part = 'year' | 'month' | 'day';
type Option = { value: number; label: string };

const pad = (n: number) => String(n).padStart(2, '0');
const daysIn = (year: number, month: number) => new Date(Date.UTC(year, month, 0)).getUTCDate();

function parse(iso: string) {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(iso);
  return m ? { year: Number(m[1]), month: Number(m[2]), day: Number(m[3]) } : null;
}

/**
 * Birth date as three pickers, in order: year, then month, then day (the day list follows the month). `value` is
 * YYYY-MM-DD, or '' until all three are picked; `onChange` gets '' while one is missing.
 */
export function BirthDateField({
  label = 'Төрсөн огноо',
  value,
  onChange,
  hint,
  error,
}: {
  label?: string;
  value: string;
  onChange: (iso: string) => void;
  hint?: string;
  error?: string;
}) {
  const initial = parse(value);
  const [year, setYear] = useState<number | null>(initial?.year ?? null);
  const [month, setMonth] = useState<number | null>(initial?.month ?? null);
  const [day, setDay] = useState<number | null>(initial?.day ?? null);
  const [open, setOpen] = useState<Part | null>(null);

  // Students are at least ~12; the list starts there so the likely years are near the top.
  const lastYear = new Date().getFullYear() - 10;
  const options: Record<Part, Option[]> = {
    year: Array.from({ length: lastYear - 1940 + 1 }, (_, i) => lastYear - i).map((y) => ({ value: y, label: String(y) })),
    month: Array.from({ length: 12 }, (_, i) => ({ value: i + 1, label: `${i + 1}-р сар` })),
    day: Array.from({ length: year && month ? daysIn(year, month) : 31 }, (_, i) => ({ value: i + 1, label: String(i + 1) })),
  };

  const emit = (y: number | null, m: number | null, d: number | null) => {
    onChange(y && m && d ? `${y}-${pad(m)}-${pad(d)}` : '');
  };

  const pick = (part: Part, v: number) => {
    setOpen(null);
    let [y, m, d] = [year, month, day];
    if (part === 'year') y = v;
    if (part === 'month') m = v;
    if (part === 'day') d = v;
    if (y && m && d && d > daysIn(y, m)) d = null; // 31 → a 30-day month
    setYear(y);
    setMonth(m);
    setDay(d);
    emit(y, m, d);
    // Walk on to the next empty part, so the three picks feel like one.
    if (part === 'year' && !m) setOpen('month');
    else if (part !== 'day' && y && m && !d) setOpen('day');
  };

  const current: Record<Part, number | null> = { year, month, day };
  const boxes: { part: Part; placeholder: string; text: string | null; enabled: boolean; flex: number }[] = [
    { part: 'year', placeholder: 'Он', text: year ? String(year) : null, enabled: true, flex: 1.2 },
    { part: 'month', placeholder: 'Сар', text: month ? `${month}-р сар` : null, enabled: !!year, flex: 1.3 },
    { part: 'day', placeholder: 'Өдөр', text: day ? String(day) : null, enabled: !!year && !!month, flex: 1 },
  ];
  const titles: Record<Part, string> = { year: 'Төрсөн он', month: 'Төрсөн сар', day: 'Төрсөн өдөр' };

  return (
    <View style={styles.wrap}>
      <Text variant="label">{label}</Text>
      <View style={styles.row}>
        {boxes.map((b) => (
          <Pressable
            key={b.part}
            accessibilityRole="button"
            accessibilityLabel={`${titles[b.part]}${b.text ? `: ${b.text}` : ''}`}
            accessibilityState={{ disabled: !b.enabled }}
            disabled={!b.enabled}
            onPress={() => setOpen(b.part)}
            style={[
              styles.box,
              { flex: b.flex, borderColor: error && !b.text ? palette.red : colors.borderStrong, opacity: b.enabled ? 1 : 0.5 },
            ]}>
            <Text variant="bodyLg" color={b.text ? 'text' : 'textPlaceholder'} numberOfLines={1} style={{ flex: 1 }}>
              {b.text ?? b.placeholder}
            </Text>
            <Icon icon={ChevronDown} size={18} color="textMuted" />
          </Pressable>
        ))}
      </View>
      {(error || hint) && (
        <Text variant="small" color={error ? palette.redDeep : 'textMuted'}>
          {error ?? hint}
        </Text>
      )}

      <Modal visible={open !== null} transparent animationType="fade" onRequestClose={() => setOpen(null)}>
        <Pressable style={styles.backdrop} onPress={() => setOpen(null)} accessibilityLabel="Хаах">
          <Pressable style={styles.sheet} onPress={() => {}}>
            {open && (
              <>
                <Text variant="h3" style={styles.sheetTitle}>
                  {titles[open]}
                </Text>
                <ScrollView style={{ maxHeight: 360 }} contentContainerStyle={open === 'year' ? undefined : styles.grid}>
                  {options[open].map((o) => {
                    const selected = current[open] === o.value;
                    return (
                      <Pressable
                        key={o.value}
                        accessibilityRole="button"
                        accessibilityState={{ selected }}
                        onPress={() => pick(open, o.value)}
                        style={[
                          open === 'year' ? styles.rowOption : open === 'month' ? styles.monthOption : styles.dayOption,
                          selected && styles.selected,
                        ]}>
                        <Text variant={selected ? 'bodyLgStrong' : 'bodyLg'} color={selected ? palette.white : 'text'} align="center">
                          {o.label}
                        </Text>
                        {selected && open === 'year' && <Icon icon={Check} size={18} color={palette.white} />}
                      </Pressable>
                    );
                  })}
                </ScrollView>
              </>
            )}
          </Pressable>
        </Pressable>
      </Modal>
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { gap: 8 },
  row: { flexDirection: 'row', gap: 8 },
  box: {
    height: size.input,
    borderWidth: 1,
    borderRadius: radius.lg,
    backgroundColor: palette.white,
    paddingHorizontal: 14,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
  },
  backdrop: { flex: 1, backgroundColor: 'rgba(6, 40, 75, 0.35)', justifyContent: 'flex-end' },
  sheet: {
    backgroundColor: palette.white,
    borderTopLeftRadius: 20,
    borderTopRightRadius: 20,
    paddingHorizontal: 20,
    paddingTop: 18,
    paddingBottom: 32,
    width: '100%',
    maxWidth: 560,
    alignSelf: 'center',
  },
  sheetTitle: { marginBottom: 12 },
  grid: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  rowOption: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: 14,
    paddingVertical: 12,
    borderRadius: radius.lg,
  },
  monthOption: { width: '31.5%', paddingVertical: 12, borderRadius: radius.lg, backgroundColor: palette.blueSoft },
  dayOption: { width: '14.2%', paddingVertical: 10, borderRadius: radius.lg, backgroundColor: palette.blueSoft },
  selected: { backgroundColor: palette.navy },
});
