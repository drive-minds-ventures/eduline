import { router } from 'expo-router';
import { Heart, Info, Search, SlidersHorizontal, X } from 'lucide-react-native';
import { Pressable, ScrollView, StyleSheet, View } from 'react-native';

import { useUniversities } from '@/data/hooks';
import type { User } from '@/data/types';
import { openSoon } from '@/features/home/navigation';
import { useUniversityUi } from '@/state/universities';
import { palette, radius, screen } from '@/theme';
import { Button, Chip, Icon, IconTile, Screen, SegmentedControl, Text, TextField } from '@/ui';

import { UniversityCard } from './components';
import { activeFilterCount, degreeOptions, filterUniversities, sortForUser, userTopikLevel } from './logic';

/** M16 (applying from Mongolia) / M17 (applying from Korea) — Choose tab for higher-ed students. */
export function UniversitiesScreen({ user }: { user: User }) {
  const { data: all } = useUniversities();
  const filters = useUniversityUi((s) => s.filters);
  const setFilters = useUniversityUi((s) => s.setFilters);
  const toggleIn = useUniversityUi((s) => s.toggleIn);
  const clearFilters = useUniversityUi((s) => s.clearFilters);
  const degreeState = useUniversityUi((s) => s.degree);
  const setDegree = useUniversityUi((s) => s.setDegree);
  const savedCount = useUniversityUi((s) => s.saved.length);

  const fromKorea = user.applyFrom === 'kr';
  const degree = degreeState ?? user.degree;
  const results = sortForUser(filterUniversities(all, filters, degree, user.applyFrom), user);
  const activeCount = activeFilterCount(filters, user.applyFrom);
  const level = userTopikLevel(user);

  // Quick chips mirror the most-used filters (M16 vs M17 differ: accredited ↔ English-taught).
  const quick = [
    ...(fromKorea ? [] : [{ label: 'Шилдэг итгэмжлэгдсэн', on: filters.accredited, toggle: () => setFilters({ accredited: !filters.accredited }) }]),
    { label: 'Тэтгэлэгтэй', on: filters.scholarship, toggle: () => setFilters({ scholarship: !filters.scholarship }) },
    { label: 'Сөүл', on: filters.cities.includes('Сөүл'), toggle: () => toggleIn('cities', 'Сөүл') },
    { label: 'Дотуур байр', on: filters.dorm, toggle: () => setFilters({ dorm: !filters.dorm }) },
    ...(fromKorea ? [{ label: 'Англи хэлээр', on: filters.english, toggle: () => setFilters({ english: !filters.english }) }] : []),
  ];

  return (
    <Screen inTabs gap={14}>
      <View style={styles.header}>
        <View style={{ flex: 1 }}>
          <Text variant="h1">Сургуулиуд</Text>
          <Text variant="captionStrong" color="success">
            Үндсэн хөтөлбөр · {fromKorea ? 'Солонгосоос' : 'Монголоос'}
          </Text>
        </View>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={`Хадгалсан ${savedCount}`}
          onPress={() => openSoon('Хадгалсан')}
          style={({ pressed }) => [styles.savedBtn, pressed && { opacity: 0.7 }]}>
          <Icon icon={Heart} size={18} color="primary" />
          <Text variant="bodyBold" color="primary">
            {savedCount}
          </Text>
        </Pressable>
      </View>

      <View style={styles.searchRow}>
        <View style={{ flex: 1 }}>
          <TextField
            placeholder="Сургууль, хот, мэргэжлээр хайх"
            value={filters.query}
            onChangeText={(query) => setFilters({ query })}
            returnKeyType="search"
            accessibilityLabel="Хайх"
            left={<Icon icon={Search} size={18} color="textMuted" />}
            right={
              filters.query ? (
                <Pressable accessibilityLabel="Цэвэрлэх" onPress={() => setFilters({ query: '' })} hitSlop={10}>
                  <Icon icon={X} size={18} color="textMuted" />
                </Pressable>
              ) : undefined
            }
          />
        </View>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={activeCount ? `Шүүлтүүр, ${activeCount} идэвхтэй` : 'Шүүлтүүр'}
          onPress={() => router.push('/filters')}
          style={({ pressed }) => [styles.filterBtn, pressed && { backgroundColor: palette.navyPressed }]}>
          <Icon icon={SlidersHorizontal} size={20} color={palette.white} />
          {activeCount > 0 && (
            <View style={styles.filterBadge}>
              <Text variant="smallStrong" color="primary" style={{ fontSize: 11, lineHeight: 13, fontFamily: 'Inter_700Bold' }}>
                {activeCount}
              </Text>
            </View>
          )}
        </Pressable>
      </View>

      <SegmentedControl options={degreeOptions} value={degree} onChange={setDegree} accessibilityLabel="Зэрэг" />

      {fromKorea ? (
        <Banner
          tint={palette.greenSoft}
          fg={palette.greenText}
          body="#2B3A1E"
          kicker="Солонгосоос өргөдөл гаргах"
          title="Хэлний сургуулиасаа шууд өргөдлөө гаргана"
          text="Та Солонгост байгаа тул визийн мэдээлэл харагдахгүй."
        />
      ) : (
        <Banner
          tint={palette.eggshell}
          fg={palette.eggshellText}
          body={palette.eggshellTextDeep}
          kicker="Визийн мэдээлэл · D-2"
          title="Шилдэг магадлан итгэмжлэгдсэн сургуулийг сонгоорой"
          text="Ийм сургуульд визийн материал бүрдүүлэхэд давуу талтай."
        />
      )}

      <ScrollView
        horizontal
        showsHorizontalScrollIndicator={false}
        style={{ marginHorizontal: -screen.paddingX }}
        contentContainerStyle={{ paddingHorizontal: screen.paddingX, gap: 8 }}>
        {quick.map((c) => (
          <Chip key={c.label} label={c.label} selected={c.on} onPress={c.toggle} />
        ))}
      </ScrollView>

      <Text variant="caption" color="textMuted">
        {level > 0 ? `Таны TOPIK ${user.topik.replace('TOPIK ', '')} түвшинд тохирох эхэнд · ` : ''}
        {results.length} сургууль
      </Text>

      {results.map((u) => (
        <UniversityCard key={u.id} university={u} user={user} />
      ))}

      {results.length === 0 && (
        <View style={styles.empty}>
          <Text variant="title" color="primary" align="center">
            Сургууль олдсонгүй
          </Text>
          <Text variant="body" color="textMuted" align="center">
            Шүүлтүүрээ багасгаад дахин оролдоорой.
          </Text>
          <Button
            label="Шүүлтүүр цэвэрлэх"
            variant="outline"
            size="sm"
            inline
            onPress={() => {
              clearFilters();
              setFilters({ query: '' });
            }}
            style={{ alignSelf: 'center' }}
          />
        </View>
      )}
    </Screen>
  );
}

function Banner({ tint, fg, body, kicker, title, text }: { tint: string; fg: string; body: string; kicker: string; title: string; text: string }) {
  return (
    <View style={[styles.banner, { backgroundColor: tint }]}>
      <IconTile icon={Info} size={40} bg={palette.white} fg={fg} iconSize={20} />
      <View style={{ flex: 1, gap: 3 }}>
        <Text variant="kicker" color={fg}>
          {kicker}
        </Text>
        <Text variant="bodyBold" color="primary">
          {title}
        </Text>
        <Text variant="caption" color={body}>
          {text}
        </Text>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  header: { flexDirection: 'row', alignItems: 'flex-start', gap: 12 },
  savedBtn: {
    height: 44,
    paddingHorizontal: 14,
    borderRadius: radius.lg,
    borderWidth: 1,
    borderColor: palette.line,
    backgroundColor: palette.white,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
  },
  searchRow: { flexDirection: 'row', gap: 10, alignItems: 'flex-end' },
  filterBtn: { width: 48, height: 48, borderRadius: radius.lg, backgroundColor: palette.navy, alignItems: 'center', justifyContent: 'center' },
  filterBadge: {
    position: 'absolute',
    top: -4,
    right: -4,
    width: 18,
    height: 18,
    borderRadius: 9,
    backgroundColor: palette.green,
    alignItems: 'center',
    justifyContent: 'center',
  },
  banner: { borderRadius: radius.card, padding: 14, flexDirection: 'row', gap: 12 },
  empty: { alignItems: 'center', gap: 8, paddingVertical: 32 },
});
