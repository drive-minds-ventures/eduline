import { X } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';

import { useUniversities } from '@/data/hooks';
import { goBack } from '@/features/navigation';
import {
  categoryLabel,
  categoryOptions,
  filterUniversities,
  genderOptions,
  interviewOptions,
  krwShort,
  levelForDegree,
  regionLabel,
  regionOptions,
  scholarshipOptions,
  sortOptions,
  statusLabel,
  statusOptions,
  tuitionOptions,
  type UniFilters,
} from '@/features/universities/logic';
import { useSession } from '@/state/session';
import { useUniversityUi } from '@/state/universities';
import { colors, palette } from '@/theme';
import { Button, Chip, IconButton, Screen, Switch, Text } from '@/ui';

/** M18 — Шүүлтүүр (modal). Filters apply live; the button shows the resulting count. */
export default function FiltersScreen() {
  const user = useSession((s) => s.user);
  const { data: all } = useUniversities();
  const filters = useUniversityUi((s) => s.filters);
  const levelState = useUniversityUi((s) => s.level);
  const setFilters = useUniversityUi((s) => s.setFilters);
  const toggleIn = useUniversityUi((s) => s.toggleIn);
  const clearFilters = useUniversityUi((s) => s.clearFilters);
  if (!user) return null;

  const level = levelState ?? levelForDegree(user.degree);
  const count = filterUniversities(all, filters, level).length;
  /** How many results a region would give with the other filters kept. */
  const regionCount = (r: string) => filterUniversities(all, { ...filters, regions: [] }, level).filter((u) => u.region === r).length;
  const close = () => goBack('/choose');
  const pick = <K extends keyof UniFilters>(key: K, value: UniFilters[K], off: UniFilters[K]) =>
    setFilters({ [key]: filters[key] === value ? off : value } as Partial<UniFilters>);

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
      <Section title="Эрэмбэлэх">
        {sortOptions.map((o) => (
          <Chip key={o.value} label={o.label} variant="solid" selected={filters.sort === o.value} onPress={() => setFilters({ sort: o.value })} />
        ))}
      </Section>

      <Section title="Элсэлтийн төлөв">
        {statusOptions.map((s) => (
          <Chip key={s} label={statusLabel[s]} selected={filters.statuses.includes(s)} onPress={() => toggleIn('statuses', s)} />
        ))}
      </Section>

      <Section title="Миний TOPIK" hint="Аль нэг хэлний шаардлагыг хангах сургуулиуд (сургуулийн шалгалтын замыг оролцуулна)">
        {[1, 2, 3, 4, 5, 6].map((n) => (
          <Chip key={n} label={`TOPIK ${n}`} selected={filters.myTopik === n} onPress={() => pick('myTopik', n, null)} />
        ))}
      </Section>

      <Section title="Мэргэжлийн чиглэл">
        {categoryOptions.map((c) => (
          <Chip key={c} label={categoryLabel[c]} selected={filters.categories.includes(c)} onPress={() => toggleIn('categories', c)} />
        ))}
      </Section>

      <Section title="Бүс нутаг">
        {regionOptions.map((r) => (
          <Chip key={r} label={`${regionLabel[r]} · ${regionCount(r)}`} selected={filters.regions.includes(r)} onPress={() => toggleIn('regions', r)} />
        ))}
      </Section>

      <Section title="Улирлын сургалтын төлбөр">
        {tuitionOptions.map((t) => (
          <Chip key={t} label={`≤ ${krwShort(t)}`} selected={filters.tuitionMax === t} onPress={() => pick('tuitionMax', t, null)} />
        ))}
      </Section>

      <Section title="Хамгийн их тэтгэлэг">
        {scholarshipOptions.map((p) => (
          <Chip key={p} label={p === 100 ? '100% (бүтэн)' : `${p}%+`} selected={filters.scholMin === p} onPress={() => pick('scholMin', p, 0)} />
        ))}
      </Section>

      <Section title="Ярилцлага / шалгалт">
        {interviewOptions.map((o) => (
          <Chip key={o.value} label={o.label} selected={filters.interview === o.value} onPress={() => setFilters({ interview: o.value })} />
        ))}
      </Section>

      <Section title="Оюутнууд">
        {genderOptions.map((o) => (
          <Chip key={o.value} label={o.label} selected={filters.gender === o.value} onPress={() => setFilters({ gender: o.value })} />
        ))}
      </Section>

      <View style={styles.toggles}>
        <ToggleRow
          label="TOPIK-гүйгээр элсэх боломжтой"
          hint="Хэлний сургуулийн түвшин, сургуулийн шалгалт эсвэл оноогүй"
          value={filters.noTopik}
          onChange={(noTopik) => setFilters({ noTopik })}
        />
        <ToggleRow label="Англиар заадаг хөтөлбөртэй" value={filters.english} onChange={(english) => setFilters({ english })} />
        <ToggleRow label="Дотуур байрны төлбөр заасан" value={filters.dorm} onChange={(dorm) => setFilters({ dorm })} />
        <ToggleRow label="Зуучлалын хөлс үнэгүй" hint="Eduline-ийн үйлчилгээний хөлс" value={filters.agencyFree} onChange={(agencyFree) => setFilters({ agencyFree })} />
      </View>
    </Screen>
  );
}

function Section({ title, hint, children }: { title: string; hint?: string; children: React.ReactNode }) {
  return (
    <View style={{ gap: 10 }}>
      <View style={{ gap: 2 }}>
        <Text variant="bodyBold">{title}</Text>
        {hint && (
          <Text variant="small" color="textMuted">
            {hint}
          </Text>
        )}
      </View>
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
