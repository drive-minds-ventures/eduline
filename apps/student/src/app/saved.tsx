import { router } from 'expo-router';
import { Bell, BookOpen, Building2, GraduationCap, Heart, Search, type LucideIcon } from 'lucide-react-native';
import { useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';

import { useLanguageSchools, useUniversities } from '@/data/hooks';
import { findProgram, useUniversityDataVersion } from '@/data/universityData';
import { goToProgram, goToUniversity, uniTint } from '@/features/universities/components';
import { admission, fmtDate, levelLabel, programName, regionLabel, topikShort } from '@/features/universities/logic';
import { goBack } from '@/features/navigation';
import { goToSchool, openIntakeLabel } from '@/features/languageSchools/logic';
import { useTrainingCourses } from '@/features/training/api';
import { useSaved, useSavedIds, type SavedKind } from '@/state/saved';
import { useSession } from '@/state/session';
import { palette, radius } from '@/theme';
import { Card, Icon, Screen, ScreenHeader, SegmentedControl, Tag, Text, type TagTone } from '@/ui';

type Row = {
  kind: SavedKind;
  id: string;
  title: string;
  meta: string;
  tag?: { label: string; tone: TagTone };
  icon: LucideIcon;
  tint: string;
  fg: string;
  onPress: () => void;
};

/** M48 — Хадгалсан. Higher-ed: schools + programs; academy: courses; language: schools. */
export default function SavedScreen() {
  const user = useSession((s) => s.user);
  const [tab, setTab] = useState<'a' | 'b'>('a');
  const rows = useSavedRows();

  if (!user) return null;

  const isHigher = user.group === 'higher';
  const list = isHigher ? (tab === 'a' ? rows.universities : rows.programs) : user.group === 'academy' ? rows.courses : rows.schools;
  const searchLabel = user.group === 'academy' ? 'Өөр хөтөлбөр хайх' : 'Өөр сургууль хайх';

  return (
    <Screen header={<ScreenHeader variant="compact" title="Хадгалсан" onBack={() => goBack('/choose')} />} gap={16}>
      {isHigher && (
        <SegmentedControl
          options={[
            { value: 'a', label: `Сургууль · ${rows.universities.length}` },
            { value: 'b', label: `Хөтөлбөр · ${rows.programs.length}` },
          ]}
          value={tab}
          onChange={setTab}
          accessibilityLabel="Төрөл"
        />
      )}

      {list.length > 0 ? (
        <Card padding={0} style={{ overflow: 'hidden' }}>
          {list.map((r, i) => (
            <SavedRow key={`${r.kind}:${r.id}`} row={r} divider={i < list.length - 1} />
          ))}
        </Card>
      ) : (
        <View style={styles.empty}>
          <Icon icon={Heart} size={32} color="textMuted" />
          <Text variant="title" color="primary" align="center">
            Одоогоор хадгалсан зүйл алга
          </Text>
          <Text variant="body" color="textMuted" align="center">
            Зүрхэн дээр дарж сонирхсон зүйлээ хадгалаарай.
          </Text>
        </View>
      )}

      {list.length > 0 && (
        <View style={styles.note}>
          <Icon icon={Bell} size={18} color="textMuted" />
          <Text variant="caption" color="textMuted" style={{ flex: 1 }}>
            Хугацаа ойртоход танд мэдэгдэнэ.
          </Text>
        </View>
      )}

      <Pressable accessibilityRole="button" onPress={() => router.navigate('/choose')} style={({ pressed }) => [styles.more, pressed && { opacity: 0.7 }]}>
        <Icon icon={Search} size={18} color="primary" />
        <Text variant="bodyBold" color="primary">
          {searchLabel}
        </Text>
      </Pressable>
    </Screen>
  );
}

function SavedRow({ row: r, divider }: { row: Row; divider: boolean }) {
  const toggle = useSaved((s) => s.toggle);
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={r.title}
      onPress={r.onPress}
      style={({ pressed }) => [styles.row, divider && styles.divider, pressed && { backgroundColor: palette.ground }]}>
      <View style={[styles.thumb, { backgroundColor: r.tint }]}>
        <Icon icon={r.icon} size={28} color={r.fg} />
      </View>
      <View style={{ flex: 1, gap: 5 }}>
        <Text variant="bodyLgStrong" color="primary" style={{ fontFamily: 'Inter_700Bold' }}>
          {r.title}
        </Text>
        <Text variant="caption" color="textMuted">
          {r.meta}
        </Text>
        {r.tag && (
          <View style={{ alignSelf: 'flex-start' }}>
            <Tag label={r.tag.label} tone={r.tag.tone} />
          </View>
        )}
      </View>
      <Pressable accessibilityRole="button" accessibilityLabel="Хасах" hitSlop={8} onPress={() => toggle(r.kind, r.id)} style={styles.remove}>
        <Heart size={18} color={palette.red} fill={palette.red} strokeWidth={2} />
      </Pressable>
    </Pressable>
  );
}

/** Resolve saved ids into display rows (the backend would return these joined). */
function useSavedRows() {
  useUniversityDataVersion(); // findProgram reads programme pages as they load
  const { data: unis } = useUniversities();
  const { data: schools } = useLanguageSchools();
  const uniIds = useSavedIds('university');
  const programIds = useSavedIds('program');
  const courseIds = useSavedIds('course');
  const schoolIds = useSavedIds('school');
  const { courses } = useTrainingCourses(0, courseIds.length > 0);

  const universities: Row[] = uniIds.flatMap((id) => {
    const u = unis.find((x) => x.id === id);
    if (!u) return [];
    const { status, nextDeadline } = admission(u);
    return [
      {
        kind: 'university' as const,
        id,
        title: u.name,
        meta: [regionLabel[u.region], levelLabel[u.level], topikShort(u.lang), u.scholMax ? `Тэтгэлэг ${u.scholMax}%` : ''].filter(Boolean).join(' · '),
        tag: nextDeadline
          ? { label: `Материал ${fmtDate(nextDeadline)} хүртэл`, tone: status === 'open' ? ('danger' as const) : ('warning' as const) }
          : { label: 'Элсэлт хаагдсан', tone: 'neutral' as const },
        icon: GraduationCap,
        tint: uniTint(u.id),
        fg: palette.navy,
        onPress: () => goToUniversity(u.id),
      },
    ];
  });

  const programRows: Row[] = programIds.flatMap((id) => {
    const found = findProgram(id);
    if (!found) return [];
    const { program: p, university: u } = found;
    return [
      {
        kind: 'program' as const,
        id,
        title: programName(p),
        meta: `${u.name} · ${levelLabel[u.level]}`,
        tag: p.track ? { label: p.track, tone: 'info' as const } : undefined,
        icon: BookOpen,
        tint: palette.greenSoft,
        fg: palette.greenText,
        onPress: () => goToProgram(p.id),
      },
    ];
  });

  const courseRows: Row[] = courseIds.flatMap((id) => {
    const c = courses.find((x) => x.id === id);
    if (!c) return [];
    return [
      {
        kind: 'course' as const,
        id,
        title: c.title,
        meta: `${c.stepCount} бүлэг · ${c.openClassCount} нээлттэй анги`,
        tag: c.levelCode ? { label: c.levelCode, tone: 'info' as const } : undefined,
        icon: BookOpen,
        tint: palette.eggshell,
        fg: palette.navy,
        onPress: () => router.push({ pathname: '/training/register', params: { courseId: c.id } }),
      },
    ];
  });

  const schoolRows: Row[] = schoolIds.flatMap((id) => {
    const s = schools.find((x) => x.id === id);
    if (!s) return [];
    const intake = openIntakeLabel(s);
    return [
      {
        kind: 'school' as const,
        id,
        title: s.name,
        meta: s.hasDorm === null ? s.city : `${s.city} · ${s.hasDorm ? 'Дотуур байртай' : 'Дотуур байргүй'}`,
        tag: intake ? { label: intake, tone: 'success' as const } : undefined,
        icon: Building2,
        tint: s.tint,
        fg: palette.navy,
        onPress: () => goToSchool(s.id),
      },
    ];
  });

  return { universities, programs: programRows, courses: courseRows, schools: schoolRows };
}

const styles = StyleSheet.create({
  row: { flexDirection: 'row', gap: 12, padding: 12, alignItems: 'flex-start' },
  divider: { borderBottomWidth: 1, borderBottomColor: palette.divider },
  thumb: { width: 84, height: 84, borderRadius: radius.lg, alignItems: 'center', justifyContent: 'center' },
  remove: { width: 36, height: 36, borderRadius: 18, backgroundColor: palette.redSoft, alignItems: 'center', justifyContent: 'center' },
  note: { flexDirection: 'row', gap: 10, alignItems: 'center' },
  more: {
    height: 52,
    borderRadius: radius.xl,
    borderWidth: 1.5,
    borderStyle: 'dashed',
    borderColor: palette.blueMuted,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 8,
  },
  empty: { alignItems: 'center', gap: 8, paddingVertical: 32 },
});
