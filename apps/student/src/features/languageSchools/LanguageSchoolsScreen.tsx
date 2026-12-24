import { router } from 'expo-router';
import { MapPin, Search, X } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, Pressable, ScrollView, StyleSheet, View } from 'react-native';

import { useLanguageSchools } from '@/data/hooks';
import { citiesOf } from '@/data/languageSchools';
import type { LanguageSchool, User } from '@/data/types';
import { SaveButton } from '@/features/saved/SaveButton';
import { SavedHeaderButton } from '@/features/saved/SavedHeaderButton';
import { useSession } from '@/state/session';
import { colors, palette, radius, screen } from '@/theme';
import { Button, Card, Chip, FactTile, Icon, Screen, Tag, Text, TextField } from '@/ui';

import { cityBadge, filterSchools, goToSchool, openIntakeLabel, openTerm, quickOptionsFor, type SchoolQuick } from './logic';

/** M14 — Choose tab for the language-school group: university language centres in Korea. */
export function LanguageSchoolsScreen({ user }: { user: User }) {
  const { data: all, isLoading, error, retry } = useLanguageSchools();
  const cities = citiesOf(all);
  const [query, setQuery] = useState('');
  const [picked, setCity] = useState<string | null | undefined>(undefined);
  // Until the student picks one: the first city on the list (Сөүл), once the list is in.
  // A search looks in every city.
  const city = query.trim() ? null : picked === undefined ? (cities[0] ?? null) : picked;
  const [quick, setQuick] = useState<SchoolQuick[]>([]);

  const quickOptions = quickOptionsFor(all);
  // A filter that is no longer offered (the list changed) no longer filters
  const results = filterSchools(all, query, city, quick.filter((k) => quickOptions.some((o) => o.value === k)));
  const toggle = (k: SchoolQuick) => setQuick((q) => (q.includes(k) ? q.filter((x) => x !== k) : [...q, k]));

  return (
    <Screen inTabs gap={14}>
      <View style={styles.header}>
        <View style={{ flex: 1 }}>
          <Text variant="h1">Хэлний сургууль</Text>
          <Text variant="captionStrong" color="success">
            Солонгост · Хэлний бэлтгэл
          </Text>
        </View>
        <SavedHeaderButton kinds={['school']} />
      </View>

      <TextField
        placeholder="Сургууль, хотоор хайх"
        value={query}
        onChangeText={setQuery}
        returnKeyType="search"
        accessibilityLabel="Хайх"
        left={<Icon icon={Search} size={18} color="textMuted" />}
        right={
          query ? (
            <Pressable accessibilityLabel="Цэвэрлэх" onPress={() => setQuery('')} hitSlop={10}>
              <Icon icon={X} size={18} color="textMuted" />
            </Pressable>
          ) : undefined
        }
      />

      <ScrollView
        horizontal
        showsHorizontalScrollIndicator={false}
        style={{ marginHorizontal: -screen.paddingX }}
        contentContainerStyle={{ paddingHorizontal: screen.paddingX, gap: 6 }}>
        {cities.map((c) => {
          const on = city === c;
          return (
            <Pressable
              key={c}
              accessibilityRole="button"
              accessibilityState={{ selected: on }}
              accessibilityLabel={c}
              onPress={() => {
                setQuery('');
                setCity(on ? null : c);
              }}
              style={styles.city}>
              <View style={[styles.cityBadge, on && styles.cityBadgeOn]}>
                <Text variant="h5" color={on ? palette.white : 'primary'} style={{ fontSize: 15 }}>
                  {cityBadge[c] ?? c.slice(0, 2)}
                </Text>
              </View>
              <Text variant="smallStrong" color={on ? 'primary' : 'text'}>
                {c}
              </Text>
            </Pressable>
          );
        })}
      </ScrollView>

      {quickOptions.length > 0 && (
        <ScrollView
          horizontal
          showsHorizontalScrollIndicator={false}
          style={{ marginHorizontal: -screen.paddingX }}
          contentContainerStyle={{ paddingHorizontal: screen.paddingX, gap: 8 }}>
          {quickOptions.map((o) => (
            <Chip key={o.value} label={o.label} selected={quick.includes(o.value)} onPress={() => toggle(o.value)} />
          ))}
        </ScrollView>
      )}

      <Text variant="caption" color="textMuted">
        {city ?? 'Бүх хот'} · {results.length} хэлний төв
      </Text>

      {results.map((s) => (
        <SchoolCard key={s.id} school={s} user={user} />
      ))}

      {results.length === 0 && isLoading && <ActivityIndicator color={colors.primary} style={{ paddingVertical: 32 }} />}

      {results.length === 0 && !isLoading && error && (
        <View style={styles.empty}>
          <Text variant="bodyLg" color="textMuted" align="center">
            Хэлний төвүүдийг ачаалж чадсангүй.
          </Text>
          <Button label="Дахин оролдох" variant="outline" size="sm" inline style={{ alignSelf: 'center' }} onPress={retry} />
        </View>
      )}

      {results.length === 0 && !isLoading && !error && (
        <View style={styles.empty}>
          <Text variant="title" color="primary" align="center">
            Хэлний төв олдсонгүй
          </Text>
          <Button
            label="Бүх хотыг харах"
            variant="outline"
            size="sm"
            inline
            style={{ alignSelf: 'center' }}
            onPress={() => {
              setCity(null);
              setQuick([]);
              setQuery('');
            }}
          />
        </View>
      )}
    </Screen>
  );
}

function SchoolCard({ school: s, user }: { school: LanguageSchool; user: User }) {
  const choose = useSession((st) => st.choose);
  const intake = openIntakeLabel(s);
  const chosen = user.choice?.kind === 'school' && user.choice.schoolId === s.id;
  const pick = () => {
    const open = openTerm(s);
    // No open intake: the student picks the term on the centre's page
    if (!open) return goToSchool(s.id);
    choose({ kind: 'school', schoolId: s.id, intake: open.term });
    router.navigate('/journey');
  };

  return (
    <Card padding={0} style={{ overflow: 'hidden' }}>
      <Pressable accessibilityRole="button" accessibilityLabel={s.name} onPress={() => goToSchool(s.id)}>
        <View style={[styles.cardTop, { backgroundColor: s.tint }]}>
          {intake ? (
            <Tag label={intake} tone="accent" />
          ) : s.installments ? (
            <View style={styles.whiteTag}>
              <Text variant="smallStrong" color="success">
                Хуваан төлөх
              </Text>
            </View>
          ) : (
            <View />
          )}
        </View>
        <View style={styles.cardBody}>
          <View style={{ gap: 2 }}>
            <Text variant="title" color="primary" style={{ fontSize: 17 }}>
              {s.name}
            </Text>
            <View style={styles.place}>
              <Icon icon={MapPin} size={14} color="textMuted" />
              <Text variant="caption" color="textMuted">
                {[s.city, s.district].filter(Boolean).join(' · ')}
              </Text>
            </View>
          </View>
          <View style={styles.tiles}>
            <FactTile size="sm" tint={palette.blueSoft} label="Улирлын төлбөр" value={s.fees.tuition} />
            <FactTile size="sm" tint={palette.greenSoft} label="Дотуур байр" value={s.hasDorm === null ? 'Асууна уу' : s.hasDorm ? 'Бий' : 'Байхгүй'} />
            <FactTile size="sm" tint={palette.eggshell} label="Виз" value="D-4" />
          </View>
        </View>
      </Pressable>
      <View style={styles.save}>
        <SaveButton kind="school" id={s.id} />
      </View>
      <View style={styles.actions}>
        <Button label="Дэлгэрэнгүй" variant="outline" size="md" flex onPress={() => goToSchool(s.id)} />
        {chosen ? (
          <Button label="Сонгосон" variant="accent" size="md" flex onPress={() => router.navigate('/journey')} />
        ) : (
          <Button label="Сонгох ›" size="md" flex onPress={pick} />
        )}
      </View>
    </Card>
  );
}

const styles = StyleSheet.create({
  header: { flexDirection: 'row', alignItems: 'flex-start', gap: 12 },
  city: { width: 62, alignItems: 'center', gap: 6 },
  cityBadge: {
    width: 56,
    height: 56,
    borderRadius: 28,
    borderWidth: 1,
    borderColor: palette.line,
    backgroundColor: palette.white,
    alignItems: 'center',
    justifyContent: 'center',
  },
  cityBadgeOn: { backgroundColor: palette.navy, borderColor: palette.navy },
  // Outside the card's Pressable: on web a button inside a button is invalid HTML. Same corner as cardTop's padding.
  save: { position: 'absolute', top: 12, right: 12 },
  cardTop: { height: 84, padding: 12, flexDirection: 'row', justifyContent: 'space-between', alignItems: 'flex-start' },
  whiteTag: { backgroundColor: palette.white, borderRadius: radius.pill, height: 24, paddingHorizontal: 10, justifyContent: 'center' },
  cardBody: { padding: 14, paddingBottom: 4, gap: 10 },
  place: { flexDirection: 'row', alignItems: 'center', gap: 4, marginTop: 2 },
  tiles: { flexDirection: 'row', gap: 8 },
  actions: { flexDirection: 'row', gap: 10, padding: 14, paddingTop: 6 },
  empty: { paddingVertical: 32, gap: 12 },
});
