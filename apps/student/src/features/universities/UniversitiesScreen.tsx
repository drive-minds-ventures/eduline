import { router } from 'expo-router';
import { ChevronRight, Info, ListChecks, Search, SlidersHorizontal, X } from 'lucide-react-native';
import { useState } from 'react';
import { Pressable, ScrollView, StyleSheet, View } from 'react-native';

import { useUniversities, useUniversitiesUpdated } from '@/data/hooks';
import type { User } from '@/data/types';
import { SavedHeaderButton } from '@/features/saved/SavedHeaderButton';
import { MAX_CHOICES, useSchoolChoices, useSchoolChoicesOnFocus } from '@/features/schoolChoices/store';
import { useUniversityUi } from '@/state/universities';
import { palette, radius, screen } from '@/theme';
import { Button, Chip, Icon, IconTile, Screen, SegmentedControl, Text, TextField } from '@/ui';

import { UniversityCard } from './components';
import { activeFilterCount, filterUniversities, fmtDate, levelForDegree, levelOptions, sortOptions, sortUniversities, userTopikLevel } from './logic';

const PAGE = 15;

/** M16 (applying from Mongolia) / M17 (applying from Korea) — Choose tab for higher-ed students. */
export function UniversitiesScreen({ user }: { user: User }) {
  const { data: all, isLoading, error, retry } = useUniversities();
  const updated = useUniversitiesUpdated();
  const filters = useUniversityUi((s) => s.filters);
  const setFilters = useUniversityUi((s) => s.setFilters);
  const toggleIn = useUniversityUi((s) => s.toggleIn);
  const clearFilters = useUniversityUi((s) => s.clearFilters);
  const levelState = useUniversityUi((s) => s.level);
  const setLevel = useUniversityUi((s) => s.setLevel);
  const [limit, setLimit] = useState(PAGE);

  const fromKorea = user.applyFrom === 'kr';
  const level = levelState ?? levelForDegree(user.degree);
  const results = sortUniversities(filterUniversities(all, filters, level), filters.sort);
  const activeCount = activeFilterCount(filters);
  const myTopik = userTopikLevel(user);
  const sortLabel = sortOptions.find((o) => o.value === filters.sort)?.label;

  // Quick chips mirror the most-used filters in the M18 sheet.
  const quick = [
    { label: 'Одоо нээлттэй', on: filters.statuses.includes('open'), toggle: () => toggleIn('statuses', 'open') },
    ...(myTopik > 0
      ? [{ label: `Миний TOPIK ${myTopik}-д`, on: filters.myTopik === myTopik, toggle: () => setFilters({ myTopik: filters.myTopik === myTopik ? null : myTopik }) }]
      : [{ label: 'TOPIK-гүй элсэх', on: filters.noTopik, toggle: () => setFilters({ noTopik: !filters.noTopik }) }]),
    { label: 'Тэтгэлэг 50%+', on: filters.scholMin >= 50, toggle: () => setFilters({ scholMin: filters.scholMin >= 50 ? 0 : 50 }) },
    { label: 'Сөүл', on: filters.regions.includes('Seoul'), toggle: () => toggleIn('regions', 'Seoul') },
    { label: 'Англи хөтөлбөр', on: filters.english, toggle: () => setFilters({ english: !filters.english }) },
    { label: 'Дотуур байр', on: filters.dorm, toggle: () => setFilters({ dorm: !filters.dorm }) },
    { label: 'Зуучлал үнэгүй', on: filters.agencyFree, toggle: () => setFilters({ agencyFree: !filters.agencyFree }) },
  ];

  return (
    <Screen inTabs gap={14}>
      <View style={styles.header}>
        <View style={{ flex: 1 }}>
          <Text variant="h1">Сургуулиуд</Text>
          <Text variant="captionStrong" color="success">
            {all.length} сургууль · {fromKorea ? 'Солонгосоос' : 'Монголоос'}
          </Text>
        </View>
        <SavedHeaderButton kinds={['university', 'program']} />
      </View>

      <MySchoolsLink user={user} />

      <View style={styles.searchRow}>
        <View style={{ flex: 1 }}>
          <TextField
            placeholder="Сургууль, хот, мэргэжлээр хайх"
            value={filters.query}
            onChangeText={(query) => {
              setFilters({ query });
              setLimit(PAGE);
            }}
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

      <SegmentedControl
        options={levelOptions}
        value={level}
        onChange={(l) => {
          setLevel(l);
          setLimit(PAGE);
        }}
        accessibilityLabel="Зэрэг"
      />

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
          title="Эцсийн хугацаанаас өмнө материалаа бүрдүүлээрэй"
          text="D-2 визийн материал бүрдүүлэхэд 3–4 долоо хоног шаардлагатай."
        />
      )}

      <ScrollView
        horizontal
        showsHorizontalScrollIndicator={false}
        style={{ marginHorizontal: -screen.paddingX }}
        contentContainerStyle={{ paddingHorizontal: screen.paddingX, gap: 8 }}>
        {quick.map((c) => (
          <Chip
            key={c.label}
            label={c.label}
            selected={c.on}
            onPress={() => {
              c.toggle();
              setLimit(PAGE);
            }}
          />
        ))}
      </ScrollView>

      <Text variant="caption" color="textMuted">
        {isLoading && all.length === 0 ? 'Ачаалж байна…' : `${results.length} сургууль · Эрэмбэ: ${sortLabel}`}
      </Text>

      {results.slice(0, limit).map((u) => (
        <UniversityCard key={u.id} university={u} user={user} />
      ))}

      {results.length > limit && (
        <Button label={`Цааш үзэх · ${results.length - limit}`} variant="outline" onPress={() => setLimit((n) => n + PAGE)} />
      )}

      {error && all.length === 0 && (
        <View style={styles.empty}>
          <Text variant="body" color="textMuted" align="center">
            Сургуулиудын мэдээллийг ачаалж чадсангүй. Интернэт холболтоо шалгаад дахин оролдоно уу.
          </Text>
          <Button label="Дахин оролдох" variant="outline" size="sm" inline onPress={retry} style={{ alignSelf: 'center' }} />
        </View>
      )}

      {results.length === 0 && all.length > 0 && (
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

      {updated && (
        <Text variant="small" color="textMuted" align="center">
          Их сургуулиудын 2027 оны элсэлтийн гарын авлагаас · {fmtDate(updated, true)}
        </Text>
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
  mySchools: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    padding: 14,
    borderRadius: radius.lg,
    backgroundColor: palette.blueSoft,
  },
  header: { flexDirection: 'row', alignItems: 'flex-start', gap: 12 },
  searchRow: { flexDirection: 'row', gap: 10, alignItems: 'flex-end' },
  filterBtn: { width: 48, height: 48, borderRadius: radius.lg, backgroundColor: palette.navy, alignItems: 'center', justifyContent: 'center' },
  filterBadge: {
    position: 'absolute',
    top: -4,
    right: -4,
    width: 18,
    height: 18,
    borderRadius: 9,
    backgroundColor: palette.lime,
    alignItems: 'center',
    justifyContent: 'center',
  },
  banner: { borderRadius: radius.card, padding: 14, flexDirection: 'row', gap: 12 },
  empty: { alignItems: 'center', gap: 8, paddingVertical: 32 },
});

/** "Миний сургуулиуд · 2/5": the universities the student chose, and how many more they may. */
function MySchoolsLink({ user }: { user: User }) {
  useSchoolChoicesOnFocus(user);
  const choices = useSchoolChoices((s) => s.choices);
  const submitted = useSchoolChoices((s) => s.submittedAt != null);
  const approved = choices.filter((c) => c.status === 'approved').length;
  return (
    <Pressable
      accessibilityRole="link"
      onPress={() => router.navigate('/my-schools')}
      style={({ pressed }) => [styles.mySchools, pressed && { opacity: 0.8 }]}>
      <Icon icon={ListChecks} size={20} color="primary" />
      <View style={{ flex: 1 }}>
        <Text variant="bodyBold">
          Миний сургуулиуд · {choices.length}/{MAX_CHOICES}
        </Text>
        <Text variant="caption" color="textMuted">
          {choices.length === 0
            ? `${MAX_CHOICES} хүртэл сургууль сонгоно`
            : !submitted && user.journeyStep < 3
              ? 'Сонгож дуусаад зөвлөхдөө илгээнэ үү'
              : approved > 0
                ? `${approved} нь зөвлөхөөр зөвшөөрөгдсөн`
                : 'Зөвлөх тань шалгаж байна'}
        </Text>
      </View>
      <Icon icon={ChevronRight} size={18} color="textMuted" />
    </Pressable>
  );
}
