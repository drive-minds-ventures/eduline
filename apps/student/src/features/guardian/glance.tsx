import type { CourseProgress, GuardianChild, TrainingMe, UpcomingSession } from '@eduline/api';
import { ChevronDown, ChevronRight, ChevronUp, ShieldCheck } from 'lucide-react-native';
import { useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';

import { CurriculumTrackerCard } from '@/features/training/components';
import { formatSessionTimeRange } from '@/features/training/logic';
import { groupThemes, palette, radius } from '@/theme';
import { Avatar, Card, Icon, IconTile, ProgressBar, Tag, Text } from '@/ui';

import { relationLabel } from './api';
import { isGroup } from './journey';
import { metaFor } from '@/lib/known';

/* The parent's at-a-glance pieces: what a parent wants first is "is my child fine, and is anything waiting for me". */

const WEEKDAY = ['Ня', 'Да', 'Мя', 'Лх', 'Пү', 'Ба', 'Бя'];
const hm = (d: Date) => `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;

/** "Өнөөдөр 18:30", "Маргааш 18:30", "Пү 18:30" within a week, else "12.28 18:30". */
export function whenShort(iso: string, now = new Date()): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '-';
  const day = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  const days = Math.round((day(d) - day(now)) / 86_400_000);
  if (days === 0) return `Өнөөдөр ${hm(d)}`;
  if (days === 1) return `Маргааш ${hm(d)}`;
  if (days > 1 && days < 7) return `${WEEKDAY[d.getDay()]} ${hm(d)}`;
  return `${d.getMonth() + 1}.${String(d.getDate()).padStart(2, '0')} ${hm(d)}`;
}

/** Present or late out of every marked class; null before the first mark. */
export function attendanceRate(t: TrainingMe): number | null {
  const a = t.attendanceSummary;
  return a.total > 0 ? Math.round(((a.present + a.late) / a.total) * 100) : null;
}

const rateColor = (r: number) => (r >= 90 ? palette.greenText : r >= 75 ? palette.amberText : palette.redDeep);

/** "1В · Оройн анги": the level, unless the class name already starts with it. */
function classLine(level: string, className: string) {
  return className.startsWith(level) ? className : `${level} · ${className}`;
}

export function displayName(c: GuardianChild) {
  return [c.firstName, c.lastName].filter(Boolean).join(' ') || 'Таны хүүхэд';
}

type Stat = { label: string; value: string; color?: string; flex?: number };

/**
 * Home, one card per child: who (avatar, name, programme) and three numbers that answer "how is it going":
 * the next class, attendance and the step, or for a child not in the training centre the step and its name.
 */
export function ChildGlance({
  child,
  training,
  loading,
  step,
  steps = 5,
  stepName,
  onPress,
}: {
  child: GuardianChild;
  training: TrainingMe | null;
  loading: boolean;
  step?: number;
  /** How many steps there are; 5 until the contract. */
  steps?: number;
  stepName?: string;
  onPress: () => void;
}) {
  const group = isGroup(child.group) ? child.group : undefined;
  const name = displayName(child);
  const inTraining = !!training && (child.group === 'academy' || training.enrollments.length > 0);
  const rate = training ? attendanceRate(training) : null;
  const next: UpcomingSession | undefined = training?.upcomingSessions[0];
  const active = training?.enrollments.find((e) => e.enrollmentStatus === 'active');

  const stats: Stat[] = inTraining
    ? [
        { label: 'Дараагийн хичээл', value: next ? whenShort(next.startsAt) : '-', flex: 1.7 },
        { label: 'Ирц', value: rate === null ? '-' : `${rate}%`, color: rate === null ? undefined : rateColor(rate) },
        { label: 'Алхам', value: step ? `${step}/${steps}` : '-' },
      ]
    : [
        { label: 'Алхам', value: step ? `${step}/${steps}` : '-' },
        { label: 'Одоогийн шат', value: stepName ?? '-', flex: 2 },
      ];

  return (
    <Card padding={0} onPress={onPress} accessibilityLabel={`${name}. ${stats.map((s) => `${s.label}: ${s.value}`).join(', ')}. Явцыг харах`}>
      <View style={styles.head}>
        <Avatar group={group} initial={group ? undefined : name.charAt(0)} size={48} ring />
        <View style={{ flex: 1, gap: 2 }}>
          <Text variant="h4" color="primary" numberOfLines={1}>
            {name}
          </Text>
          <Text variant="caption" color="textMuted" numberOfLines={1}>
            {active ? classLine(active.levelCode ?? active.courseTitle, active.className) : group ? groupThemes[group].title : `Та: ${metaFor(relationLabel, child.relation, relationLabel.other)}`}
          </Text>
        </View>
        <Icon icon={ChevronRight} size={20} color="textMuted" />
      </View>
      <View style={styles.stats}>
        {stats.map((s, i) => (
          <View key={s.label} style={[styles.stat, s.flex ? { flex: s.flex } : null, i > 0 && styles.statDivider]}>
            <Text variant="small" color="textMuted" numberOfLines={1}>
              {s.label}
            </Text>
            <Text variant="bodyBold" color={loading && !training ? 'textMuted' : (s.color ?? 'primary')} numberOfLines={(s.flex ?? 1) >= 2 ? 2 : 1}>
              {loading && !training ? '…' : s.value}
            </Text>
          </View>
        ))}
      </View>
    </Card>
  );
}

/** Home, when nothing waits for the parent: said once, calmly, so the absence of a task is information too. */
export function AllClear() {
  return (
    <View style={styles.clear} accessibilityRole="summary">
      <IconTile icon={ShieldCheck} size={36} radius={18} bg={palette.white} fg={palette.greenText} iconSize={18} />
      <View style={{ flex: 1 }}>
        <Text variant="bodyStrong" color={palette.greenText}>
          Танаас хүлээгдэж буй зүйл алга
        </Text>
        <Text variant="small" color="textMuted">
          Гэрээнд гарын үсэг хэрэгтэй үед энд гарна.
        </Text>
      </View>
    </View>
  );
}

/** A planned class in one row: a date tile, what and when, where. */
export function SessionRow({ session, last }: { session: UpcomingSession; last?: boolean }) {
  const d = new Date(session.startsAt);
  const valid = !Number.isNaN(d.getTime());
  return (
    <View style={[styles.session, !last && styles.sessionDivider]}>
      <View style={styles.dateTile}>
        <Text variant="small" color="textMuted">
          {valid ? WEEKDAY[d.getDay()] : ''}
        </Text>
        <Text variant="h4" color="primary">
          {valid ? d.getDate() : '-'}
        </Text>
      </View>
      <View style={{ flex: 1, gap: 2 }}>
        <Text variant="bodyStrong" color="primary" numberOfLines={1}>
          {session.title || session.className}
        </Text>
        <Text variant="caption" color="textMuted" numberOfLines={1}>
          {/* The tile has the date; say "today"/"tomorrow" in words, which a weekday can't. */}
          {/^(Өнөөдөр|Маргааш)/.test(whenShort(session.startsAt)) ? `${whenShort(session.startsAt).split(' ')[0]} · ` : ''}
          {formatSessionTimeRange(session.startsAt, session.endsAt)}
          {session.locationOrLink ? ` · ${session.locationOrLink}` : ''}
        </Text>
      </View>
      {session.levelCode && <Tag label={session.levelCode} tone="info" size="sm" />}
    </View>
  );
}

/** A course's progress in two lines and a bar; its chapters open on demand. */
export function CourseGlance({ progress }: { progress: CourseProgress }) {
  const [open, setOpen] = useState(false);
  const ratio = progress.totalSteps > 0 ? progress.completedSteps / progress.totalSteps : 0;
  if (open) {
    return (
      <View style={{ gap: 6 }}>
        <CurriculumTrackerCard progress={progress} />
        <Pressable onPress={() => setOpen(false)} accessibilityRole="button" style={styles.toggle} hitSlop={6}>
          <Text variant="captionStrong" color="link">
            Хураах
          </Text>
          <Icon icon={ChevronUp} size={16} color="link" />
        </Pressable>
      </View>
    );
  }
  return (
    <Card style={{ gap: 10 }} onPress={() => setOpen(true)} accessibilityLabel={`${progress.courseTitle}, ${progress.completedSteps} / ${progress.totalSteps} бүлэг. Бүлгүүдийг харах`}>
      <View style={styles.courseHead}>
        <View style={{ flex: 1, gap: 2 }}>
          <Text variant="title" color="primary" numberOfLines={1}>
            {progress.courseTitle}
          </Text>
          <Text variant="caption" color="textMuted">
            {progress.completedSteps} / {progress.totalSteps} бүлэг дууссан
          </Text>
        </View>
        {progress.levelCode && <Tag label={progress.levelCode} tone="info" size="sm" />}
        <Icon icon={ChevronDown} size={18} color="textMuted" />
      </View>
      <ProgressBar value={ratio} height={8} />
    </Card>
  );
}

const styles = StyleSheet.create({
  head: { flexDirection: 'row', alignItems: 'center', gap: 12, padding: 16, paddingBottom: 12 },
  stats: { flexDirection: 'row', borderTopWidth: 1, borderTopColor: palette.line },
  stat: { flex: 1, gap: 2, paddingVertical: 12, paddingHorizontal: 12 },
  statDivider: { borderLeftWidth: 1, borderLeftColor: palette.line },
  clear: { flexDirection: 'row', alignItems: 'center', gap: 12, padding: 12, borderRadius: radius.card, backgroundColor: palette.greenSoft },
  session: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingVertical: 12 },
  sessionDivider: { borderBottomWidth: 1, borderBottomColor: palette.line },
  dateTile: { width: 44, height: 48, borderRadius: radius.lg, backgroundColor: palette.blueSoft, alignItems: 'center', justifyContent: 'center' },
  courseHead: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  toggle: { flexDirection: 'row', alignItems: 'center', justifyContent: 'center', gap: 4, paddingVertical: 4 },
});
