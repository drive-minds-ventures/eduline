import { router } from 'expo-router';
import { Search, X } from 'lucide-react-native';
import { useState } from 'react';
import { Pressable, ScrollView, StyleSheet, View } from 'react-native';

import { useAcademyCourses } from '@/data/hooks';
import type { AcademyCourse, User } from '@/data/types';
import { SaveButton } from '@/features/saved/SaveButton';
import { SavedHeaderButton } from '@/features/saved/SavedHeaderButton';
import { palette, radius, screen } from '@/theme';
import { Button, Card, FactTile, Icon, KeyValueRow, Mascot, Screen, SegmentedControl, Tag, Text, TextField, Chip } from '@/ui';

import { filterCourses, goToCourse, isRecommended, levelOptions, quickOptions, sortCourses, type CourseQuick, type LevelFilter } from './logic';

/** M12 — Choose tab for the academy group: Eduline's own courses in Ulaanbaatar. */
export function AcademyProgramsScreen({ user }: { user: User }) {
  const { data: all } = useAcademyCourses();
  const [query, setQuery] = useState('');
  const [level, setLevel] = useState<LevelFilter>('all');
  const [quick, setQuick] = useState<CourseQuick[]>([]);

  const results = sortCourses(filterCourses(all, query, level, quick), user);
  const toggle = (k: CourseQuick) => setQuick((q) => (q.includes(k) ? q.filter((x) => x !== k) : [...q, k]));

  return (
    <Screen inTabs gap={14}>
      <View style={styles.header}>
        <View style={{ flex: 1 }}>
          <Text variant="h1">Хөтөлбөр</Text>
          <Text variant="captionStrong" color={palette.eggshellText}>
            Eduline сургалтын төв · Улаанбаатар
          </Text>
        </View>
        <SavedHeaderButton kinds={['course']} />
      </View>

      <TextField
        placeholder="Хөтөлбөр, түвшин, цагаар хайх"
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

      <SegmentedControl options={levelOptions} value={level} onChange={setLevel} accessibilityLabel="Түвшин" />

      <View style={styles.promo}>
        <View style={{ flex: 1, gap: 4, paddingBottom: 14 }}>
          <Text variant="kicker" color={palette.eggshellText}>
            Eduline сургалтын төв
          </Text>
          <Text variant="bodyLgStrong" color="primary" style={{ fontFamily: 'Inter_700Bold' }}>
            Монголд хэлээ сурч, Солонгост бэлд
          </Text>
          <Text variant="caption" color={palette.eggshellTextDeep}>
            Өглөө, өдөр, орой, амралтын өдрийн ангиуд.
          </Text>
        </View>
        <View style={{ alignSelf: 'flex-end', marginBottom: -6 }}>
          <Mascot group="academy" height={100} />
        </View>
      </View>

      <ScrollView
        horizontal
        showsHorizontalScrollIndicator={false}
        style={{ marginHorizontal: -screen.paddingX }}
        contentContainerStyle={{ paddingHorizontal: screen.paddingX, gap: 8 }}>
        {quickOptions.map((o) => (
          <Chip key={o.value} label={o.label} selected={quick.includes(o.value)} onPress={() => toggle(o.value)} />
        ))}
      </ScrollView>

      <Text variant="caption" color="textMuted">
        Зөвхөн Eduline сургалтын төвийн хөтөлбөрүүд · {results.length} анги
      </Text>

      {results.map((c) => (
        <CourseCard key={c.id} course={c} user={user} />
      ))}

      {results.length === 0 && (
        <View style={styles.empty}>
          <Text variant="title" color="primary" align="center">
            Анги олдсонгүй
          </Text>
          <Button
            label="Шүүлтүүр цэвэрлэх"
            variant="outline"
            size="sm"
            inline
            style={{ alignSelf: 'center' }}
            onPress={() => {
              setQuery('');
              setLevel('all');
              setQuick([]);
            }}
          />
        </View>
      )}
    </Screen>
  );
}

function CourseCard({ course: c, user }: { course: AcademyCourse; user: User }) {
  const open = () => router.push(goToCourse(c.id));
  return (
    <Card padding={0} style={{ overflow: 'hidden' }}>
      <Pressable accessibilityRole="button" accessibilityLabel={c.title} onPress={open}>
        <View style={[styles.cardTop, { backgroundColor: c.tint }]}>
          {isRecommended(c, user) ? <Tag label="Танд тохирно" tone="primary" /> : <Tag label={c.tag.label} tone={c.tag.tone} />}
          <SaveButton kind="course" id={c.id} />
        </View>
        <View style={styles.cardBody}>
          <View style={{ gap: 2 }}>
            <Text variant="title" color="primary" style={{ fontSize: 18 }}>
              {c.title}
            </Text>
            <Text variant="caption" color="textMuted">
              {c.location} · {c.subtitle}
            </Text>
          </View>
          <View style={styles.tiles}>
            <FactTile size="sm" tint={palette.blueSoft} label="Хугацаа" value={c.duration} />
            <FactTile size="sm" tint={palette.greenSoft} label="Хуваарь" value={c.times} />
            <FactTile size="sm" tint={palette.eggshell} label="Төлөх хэлбэр" value={c.installments ? 'Хуваан' : 'Нэг удаа'} />
          </View>
          <KeyValueRow label="Сургалтын төлбөр" value={c.price} strong divider={false} />
        </View>
      </Pressable>
      <View style={styles.actions}>
        <Button label="Хуваарь харах" variant="outline" size="md" flex onPress={open} />
        <Button label="Бүртгүүлэх ›" size="md" flex onPress={open} />
      </View>
    </Card>
  );
}

const styles = StyleSheet.create({
  header: { flexDirection: 'row', alignItems: 'flex-start', gap: 12 },
  promo: {
    backgroundColor: palette.eggshell,
    borderRadius: radius.card,
    paddingTop: 14,
    paddingLeft: 16,
    flexDirection: 'row',
    gap: 8,
    overflow: 'hidden',
  },
  cardTop: { height: 78, padding: 12, flexDirection: 'row', justifyContent: 'space-between', alignItems: 'flex-start' },
  cardBody: { padding: 14, paddingBottom: 0, gap: 10 },
  tiles: { flexDirection: 'row', gap: 8 },
  actions: { flexDirection: 'row', gap: 10, padding: 14, paddingTop: 4 },
  empty: { paddingVertical: 32, gap: 12 },
});
