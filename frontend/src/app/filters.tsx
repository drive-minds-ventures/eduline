import { X } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';

import { useUniversities } from '@/data/hooks';
import { goBack } from '@/features/navigation';
import { cityOptions, fieldOptions, filterUniversities, languageOptions } from '@/features/universities/logic';
import { useSession } from '@/state/session';
import { useUniversityUi } from '@/state/universities';
import { colors, palette } from '@/theme';
import { Button, Chip, IconButton, Screen, Switch, Text } from '@/ui';

/**
 * M18 — Шүүлтүүр (modal). Filters apply live; the button shows the resulting count.
 * The tuition range slider is left out until the backend provides real amounts.
 */
export default function FiltersScreen() {
  const user = useSession((s) => s.user);
  const { data: all } = useUniversities();
  const filters = useUniversityUi((s) => s.filters);
  const degree = useUniversityUi((s) => s.degree);
  const setFilters = useUniversityUi((s) => s.setFilters);
  const toggleIn = useUniversityUi((s) => s.toggleIn);
  const clearFilters = useUniversityUi((s) => s.clearFilters);
  if (!user) return null;

  const fromMongolia = user.applyFrom === 'mn';
  const count = filterUniversities(all, filters, degree ?? user.degree, user.applyFrom).length;
  const close = () => goBack('/choose');

  return (
    <Screen
      background={palette.white}
      header={
        <View style={styles.header}>
          <IconButton icon={X} variant="ghost" accessibilityLabel="Хаах" onPress={close} />
          <Text variant="h3">Шүүлтүүр</Text>
          <Pressable accessibilityRole="button" onPress={clearFilters} style={styles.clear} hitSlop={6}>
            <Text variant="bodyStrong" color="primary">
              Цэвэрлэх
            </Text>
          </Pressable>
        </View>
      }
      footer={<Button label={`${count} сургууль харах`} onPress={close} disabled={count === 0} />}>
      <Section title="Хот">
        {cityOptions.map((c) => (
          <Chip key={c} label={c} selected={filters.cities.includes(c)} onPress={() => toggleIn('cities', c)} />
        ))}
      </Section>

      <Section title="Мэргэжлийн чиглэл">
        {fieldOptions.map((f) => (
          <Chip key={f.value} label={f.label} selected={filters.fields.includes(f.value)} onPress={() => toggleIn('fields', f.value)} />
        ))}
      </Section>

      <Section title="Хэлний шаардлага">
        {languageOptions.map((l) => (
          <Chip
            key={l.value}
            label={l.label}
            selected={filters.language === l.value}
            onPress={() => setFilters({ language: filters.language === l.value ? null : l.value })}
          />
        ))}
      </Section>

      <View style={styles.toggles}>
        <ToggleRow label="Тэтгэлэгтэй" value={filters.scholarship} onChange={(scholarship) => setFilters({ scholarship })} />
        <ToggleRow label="Дотуур байртай" value={filters.dorm} onChange={(dorm) => setFilters({ dorm })} />
        <ToggleRow label="Англи хэлээр заадаг" value={filters.english} onChange={(english) => setFilters({ english })} />
        {fromMongolia && (
          <ToggleRow
            label="Шилдэг магадлан итгэмжлэгдсэн"
            hint="Монголоос өргөдөл гаргагчдад л харагдана"
            value={filters.accredited}
            onChange={(accredited) => setFilters({ accredited })}
          />
        )}
      </View>
    </Screen>
  );
}

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <View style={{ gap: 10 }}>
      <Text variant="bodyBold">{title}</Text>
      <View style={styles.chips}>{children}</View>
    </View>
  );
}

function ToggleRow({ label, hint, value, onChange }: { label: string; hint?: string; value: boolean; onChange: (v: boolean) => void }) {
  return (
    <View style={styles.toggleRow}>
      <View style={{ flex: 1 }}>
        <Text variant="bodyLgStrong">{label}</Text>
        {hint && (
          <Text variant="small" color="textMuted">
            {hint}
          </Text>
        )}
      </View>
      <Switch value={value} onValueChange={onChange} accessibilityLabel={label} />
    </View>
  );
}

const styles = StyleSheet.create({
  header: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', paddingHorizontal: 12, paddingTop: 8 },
  clear: { height: 44, justifyContent: 'center', paddingHorizontal: 8 },
  chips: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  toggles: { borderTopWidth: 1, borderTopColor: colors.divider, paddingTop: 6 },
  toggleRow: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingVertical: 10 },
});
