import type {
  AttendanceRecord,
  AttendanceSummary,
  CourseProgress,
  EnrolledClass,
  TrainingProfile,
  UpcomingSession,
} from '@eduline/api';
import * as WebBrowser from 'expo-web-browser';
import { Calendar, Clock, ExternalLink, MapPin, User as UserIcon } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';

import { colors, palette, radius } from '@/theme';
import { Card, FactTile, Icon, NumberBadge, ProgressBar, Tag, Text, type TagTone } from '@/ui';

import { formatSessionDate, formatSessionTimeRange, localTimezoneLabel } from './api';

export const trainingStatusMeta: Record<TrainingProfile['trainingStatus'], { label: string; tone: TagTone }> = {
  active: { label: 'Идэвхтэй', tone: 'success' },
  paused: { label: 'Түр зогссон', tone: 'warning' },
  completed: { label: 'Төгссөн', tone: 'info' },
  withdrawn: { label: 'Гарсан', tone: 'neutral' },
};

export const enrollmentStatusMeta: Record<EnrolledClass['enrollmentStatus'], { label: string; tone: TagTone }> = {
  active: { label: 'Суралцаж байгаа', tone: 'success' },
  pending: { label: 'Хүлээгдэж байна', tone: 'warning' },
  paused: { label: 'Түр зогссон', tone: 'neutral' },
  completed: { label: 'Төгссөн', tone: 'info' },
  withdrawn: { label: 'Гарсан', tone: 'neutral' },
  rejected: { label: 'Татгалзсан', tone: 'danger' },
  cancelled: { label: 'Цуцалсан', tone: 'neutral' },
};

export const attendanceStatusMeta: Record<AttendanceRecord['status'], { label: string; tone: TagTone }> = {
  present: { label: 'Ирсэн', tone: 'success' },
  late: { label: 'Хоцорсон', tone: 'warning' },
  absent: { label: 'Тасалсан', tone: 'danger' },
  excused: { label: 'Чөлөөтэй', tone: 'info' },
};

export function TrainingStatusCard({
  profile,
  activeProgress,
}: {
  profile: TrainingProfile;
  activeProgress?: CourseProgress;
}) {
  const badge = trainingStatusMeta[profile.trainingStatus];
  return (
    <Card variant="soft" tint={palette.eggshell} style={styles.statusCard}>
      <View style={styles.rowBetween}>
        <Text variant="kicker" color={palette.eggshellText}>
          Солонгос хэлний сургалт
        </Text>
        <Tag label={badge.label} tone={badge.tone} />
      </View>
      <Text variant="h3" color="primary">
        {profile.fullName || 'Суралцагч'}
      </Text>
      {activeProgress ? (
        <View style={styles.metaRow}>
          {activeProgress.levelCode && <Tag label={activeProgress.levelCode} tone="primary" size="sm" />}
          <Text variant="captionStrong" color={palette.eggshellTextDeep} numberOfLines={1} style={{ flex: 1 }}>
            {activeProgress.courseTitle}
          </Text>
        </View>
      ) : (
        <Text variant="caption" color={palette.eggshellTextDeep}>
          Одоогоор идэвхтэй хөтөлбөр оноогдоогүй байна.
        </Text>
      )}
    </Card>
  );
}

export function SessionCard({ session }: { session: UpcomingSession }) {
  const isLink = /^https?:\/\//i.test(session.locationOrLink);
  const openLink = () => {
    if (isLink) void WebBrowser.openBrowserAsync(session.locationOrLink);
  };

  return (
    <Card style={styles.sessionCard}>
      <View style={styles.rowBetween}>
        <View style={styles.metaRow}>
          <Icon icon={Calendar} size={15} color="primary" />
          <Text variant="captionStrong" color="primary">
            {formatSessionDate(session.startsAt)}
          </Text>
        </View>
        {session.levelCode && <Tag label={session.levelCode} tone="info" size="sm" />}
      </View>

      <Text variant="title" color="primary">
        {session.title || session.courseTitle}
      </Text>
      <Text variant="caption" color="textMuted">
        {session.className}
      </Text>

      <View style={styles.details}>
        <View style={styles.metaRow}>
          <Icon icon={Clock} size={15} color="textMuted" />
          <Text variant="caption" color="text">
            {formatSessionTimeRange(session.startsAt, session.endsAt)} ({localTimezoneLabel()})
          </Text>
        </View>
        <View style={styles.metaRow}>
          <Icon icon={UserIcon} size={15} color="textMuted" />
          <Text variant="caption" color="text">
            {session.teacherName}
          </Text>
        </View>
        {session.locationOrLink !== '' && (
          <Pressable
            accessibilityRole={isLink ? 'link' : 'text'}
            disabled={!isLink}
            onPress={openLink}
            style={styles.metaRow}>
            <Icon icon={isLink ? ExternalLink : MapPin} size={15} color={isLink ? 'link' : 'textMuted'} />
            <Text variant="captionStrong" color={isLink ? 'link' : 'textMuted'} numberOfLines={1} style={{ flex: 1 }}>
              {isLink ? 'Онлайн хичээлийн холбоос нээх' : session.locationOrLink}
            </Text>
          </Pressable>
        )}
      </View>
    </Card>
  );
}

export function CurriculumTrackerCard({ progress }: { progress: CourseProgress }) {
  const ratio = progress.totalSteps > 0 ? progress.completedSteps / progress.totalSteps : 0;
  return (
    <Card style={styles.trackerCard}>
      <View style={styles.rowBetween}>
        <View style={{ flex: 1, gap: 2 }}>
          <Text variant="title" color="primary">
            {progress.courseTitle}
          </Text>
          <Text variant="caption" color="textMuted">
            {progress.completedSteps} / {progress.totalSteps} сэдэв дууссан
          </Text>
        </View>
        {progress.levelCode && <Tag label={progress.levelCode} tone="info" size="sm" />}
      </View>

      <ProgressBar value={ratio} height={8} />

      <View style={styles.stepList}>
        {progress.steps.map((step, idx) => {
          const isLastCompleted = step.id === progress.lastCompletedStepId;
          const nextStep = !step.completed && (idx === 0 || progress.steps[idx - 1]?.completed);
          const badgeState = step.completed ? 'done' : nextStep ? 'active' : 'idle';
          return (
            <View key={step.id} style={[styles.stepRow, idx < progress.steps.length - 1 && styles.stepDivider]}>
              <NumberBadge n={step.stepOrder} state={badgeState} size={28} />
              <View style={{ flex: 1, gap: 2 }}>
                <View style={styles.rowBetween}>
                  <Text variant="bodyStrong" color={step.completed || nextStep ? 'primary' : 'textMuted'} style={{ flex: 1 }}>
                    {step.title}
                  </Text>
                  {isLastCompleted && <Tag label="Сүүлд дууссан" tone="success" size="sm" />}
                  {nextStep && <Tag label="Дараагийнх" tone="primary" size="sm" />}
                </View>
                {step.description !== '' && (
                  <Text variant="caption" color="textMuted">
                    {step.description}
                  </Text>
                )}
              </View>
            </View>
          );
        })}
      </View>
    </Card>
  );
}

export function AttendanceSummaryRow({ summary }: { summary: AttendanceSummary }) {
  return (
    <View style={styles.summaryGrid}>
      <FactTile label="Ирсэн" value={String(summary.present)} tint={palette.greenSoft} size="sm" />
      <FactTile label="Хоцорсон" value={String(summary.late)} tint={palette.amberSoft} size="sm" />
      <FactTile label="Тасалсан" value={String(summary.absent)} tint={palette.redSoft} size="sm" />
      <FactTile label="Чөлөөтэй" value={String(summary.excused)} tint={palette.blueSoft} size="sm" />
    </View>
  );
}

export function AttendanceRow({ item }: { item: AttendanceRecord }) {
  const badge = attendanceStatusMeta[item.status];
  return (
    <Card style={styles.attCard}>
      <View style={styles.rowBetween}>
        <Text variant="captionStrong" color="textMuted">
          {formatSessionDate(item.startsAt)} · {formatSessionTimeRange(item.startsAt, item.endsAt)}
        </Text>
        <Tag label={badge.label} tone={badge.tone} size="sm" />
      </View>
      <Text variant="bodyBold" color="primary">
        {item.sessionTitle || item.courseTitle}
      </Text>
      <Text variant="caption" color="textMuted">
        {item.className} · {item.teacherName}
      </Text>
      {item.note !== '' && (
        <View style={styles.noteBox}>
          <Text variant="caption" color="text">
            Багшийн тэмдэглэл: {item.note}
          </Text>
        </View>
      )}
    </Card>
  );
}

const styles = StyleSheet.create({
  statusCard: { gap: 8 },
  sessionCard: { gap: 6 },
  trackerCard: { gap: 12 },
  attCard: { gap: 6 },
  rowBetween: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 8 },
  metaRow: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  details: { gap: 6, marginTop: 4 },
  stepList: { gap: 2 },
  stepRow: { flexDirection: 'row', alignItems: 'flex-start', gap: 12, paddingVertical: 10 },
  stepDivider: { borderBottomWidth: 1, borderBottomColor: colors.divider },
  summaryGrid: { flexDirection: 'row', gap: 8 },
  noteBox: {
    marginTop: 4,
    paddingVertical: 8,
    paddingHorizontal: 10,
    borderRadius: radius.md,
    backgroundColor: palette.ground,
  },
});
