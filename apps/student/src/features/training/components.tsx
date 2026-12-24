import type {
  AttendanceRecord,
  AttendanceSummary,
  CourseProgress,
  EnrolledClass,
  PlacementAssessment,
  TrainingCourse,
  TrainingEligibility,
  TrainingProfile,
  UpcomingSession,
} from '@eduline/api';
import * as WebBrowser from 'expo-web-browser';
import {
  Award,
  Calendar,
  Check,
  ClipboardCheck,
  Clock,
  ExternalLink,
  FileSignature,
  Lock,
  MapPin,
  RotateCcw,
  Sparkles,
  User as UserIcon,
} from 'lucide-react-native';
import { Pressable, ScrollView, StyleSheet, View } from 'react-native';

import { colors, palette, radius, screen } from '@/theme';
import { Button, Card, FactTile, Icon, NumberBadge, ProgressBar, Tag, Text, type TagTone } from '@/ui';

import { type AttendanceStatusFilter, formatDateTime, formatSessionDate, formatSessionTimeRange, timeZoneNote } from './api';
import { metaFor, unknownTag } from '@/lib/known';

export const ATTENDANCE_FILTERS: { value: AttendanceStatusFilter; label: string }[] = [
  { value: '', label: 'Бүгд' },
  { value: 'present', label: 'Ирсэн' },
  { value: 'late', label: 'Хоцорсон' },
  { value: 'absent', label: 'Тасалсан' },
  { value: 'excused', label: 'Чөлөөтэй' },
];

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
  failed: { label: 'Дахин суралцах', tone: 'danger' },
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

export const assessmentStatusMeta: Record<PlacementAssessment['status'], { label: string; tone: TagTone }> = {
  requested: { label: 'Хүсэлт илгээсэн', tone: 'warning' },
  scheduled: { label: 'Товлогдсон', tone: 'info' },
  completed: { label: 'Түвшин тогтоогдсон', tone: 'success' },
  cancelled: { label: 'Цуцалсан', tone: 'neutral' },
};

export const assessmentFormatLabel: Record<PlacementAssessment['format'], string> = {
  in_person: 'Танхим · Багштай уулзах',
  online: 'Онлайн түвшин тогтоох шалгалт',
};

const unknownFormatLabel = 'Түвшин тогтоох шалгалт';

export function TrainingStatusCard({
  profile,
  eligibility,
  activeProgress,
}: {
  profile: TrainingProfile;
  eligibility: TrainingEligibility;
  activeProgress?: CourseProgress;
}) {
  const badge = metaFor(trainingStatusMeta, profile.trainingStatus, unknownTag);
  const levelCode = activeProgress?.levelCode ?? eligibility.eligibleLevelCode;
  const courseTitle = activeProgress?.courseTitle ?? eligibility.eligibleCourseTitle;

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
      {courseTitle ? (
        <View style={styles.metaRow}>
          {levelCode && <Tag label={levelCode} tone="primary" size="sm" />}
          <Text variant="captionStrong" color={palette.eggshellTextDeep} numberOfLines={1} style={{ flex: 1 }}>
            {courseTitle}
          </Text>
        </View>
      ) : (
        <Text variant="caption" color={palette.eggshellTextDeep}>
          Эхлээд түвшин тогтоох шалгалтаар өөрийн түвшнээ баталгаажуулна уу.
        </Text>
      )}
    </Card>
  );
}

export function AssessmentStatusCard({
  assessment,
  cancelling,
  disabled,
  onCancel,
}: {
  assessment: PlacementAssessment;
  cancelling?: boolean;
  disabled?: boolean;
  onCancel?: () => void;
}) {
  const badge = metaFor(assessmentStatusMeta, assessment.status, unknownTag);
  const isOpen = assessment.status === 'requested' || assessment.status === 'scheduled';
  const hasTestLink = /^https?:\/\//i.test(assessment.testUrl);

  return (
    <Card style={styles.assessmentCard}>
      <View style={styles.enrollHead}>
        <View style={[styles.metaRow, { flex: 1, minWidth: 0 }]}>
          <Icon icon={ClipboardCheck} size={16} color="primary" />
          <Text variant="title" color="primary" style={{ flex: 1 }}>
            Түвшин тогтоох шалгалт
          </Text>
        </View>
        <Tag label={badge.label} tone={badge.tone} size="sm" />
      </View>

      <Text variant="captionStrong" color="text">
        {metaFor(assessmentFormatLabel, assessment.format, unknownFormatLabel)}
      </Text>

      {assessment.scheduledAt && (
        <View style={styles.metaRow}>
          <Icon icon={Clock} size={15} color="textMuted" />
          <Text variant="caption" color="text">
            Товлогдсон цаг: {formatDateTime(assessment.scheduledAt)}
            {timeZoneNote(assessment.scheduledAt) ? ` (${timeZoneNote(assessment.scheduledAt)})` : ''}
          </Text>
        </View>
      )}

      {assessment.placedCourseTitle && (
        <View style={styles.metaRow}>
          {assessment.placedLevelCode && <Tag label={assessment.placedLevelCode} tone="success" size="sm" />}
          <Text variant="captionStrong" color="primary" style={{ flex: 1 }}>
            Хуваарилагдсан түвшин: {assessment.placedCourseTitle}
          </Text>
        </View>
      )}

      {assessment.note !== '' && (
        <View style={styles.noteBox}>
          <Text variant="caption" color="text">
            {assessment.note}
          </Text>
        </View>
      )}

      {hasTestLink && (
        <Button
          label="Онлайн шалгалт руу орох"
          iconLeft={ExternalLink}
          size="sm"
          onPress={() => void WebBrowser.openBrowserAsync(assessment.testUrl)}
        />
      )}

      {isOpen && onCancel && (
        <Button
          label="Шалгалтын хүсэлт цуцлах"
          variant="outline"
          size="xs"
          loading={cancelling}
          disabled={disabled}
          onPress={onCancel}
        />
      )}
    </Card>
  );
}

export function TrainingEligibilityBanner({
  eligibility,
  latestAssessment,
  hasOpenEnrollment,
  cancellingAssessment,
  onCancelAssessment,
  onOpenRegister,
}: {
  eligibility: TrainingEligibility;
  latestAssessment: PlacementAssessment | null;
  hasOpenEnrollment: boolean;
  cancellingAssessment?: boolean;
  onCancelAssessment?: (id: string) => void;
  onOpenRegister: () => void;
}) {
  const openAssessment =
    latestAssessment && (latestAssessment.status === 'requested' || latestAssessment.status === 'scheduled')
      ? latestAssessment
      : null;

  if (!eligibility.eligibleCourseId) {
    if (eligibility.source === 'exam_passed') {
      return (
        <Card variant="soft" tint={palette.greenSoft} style={styles.ctaCard}>
          <View style={styles.metaRow}>
            <Icon icon={Award} size={18} color={palette.greenText} />
            <Text variant="title" color={palette.greenText}>
              Хөтөлбөр амжилттай дүүргэлээ
            </Text>
          </View>
          <Text variant="caption" color={palette.greenText}>
            Та сургалтын бүх түвшний төгсөлтийн шалгалтыг амжилттай давлаа.
          </Text>
        </Card>
      );
    }

    if (hasOpenEnrollment) return null;

    if (openAssessment) {
      return (
        <AssessmentStatusCard
          assessment={openAssessment}
          cancelling={cancellingAssessment}
          onCancel={onCancelAssessment ? () => onCancelAssessment(openAssessment.id) : undefined}
        />
      );
    }

    return (
      <Card variant="soft" tint={palette.blueSoft} style={styles.ctaCard}>
        <View style={styles.metaRow}>
          <Icon icon={ClipboardCheck} size={18} color="primary" />
          <Text variant="title" color="primary" style={{ flex: 1 }}>
            Түвшин тогтоох шалгалт шаардлагатай
          </Text>
        </View>
        <Text variant="caption" color="text">
          Онлайн түвшин тогтоох шалгалт өгч түвшнээ шууд тогтоолгох эсвэл анх удаа сурч байгаа бол 1A түвшнээс шууд эхлээрэй.
        </Text>
        <Button label="Түвшин тогтоох шалгалт өгөх" size="sm" onPress={onOpenRegister} />
      </Card>
    );
  }

  if (hasOpenEnrollment) return null;

  const levelLabel = eligibility.eligibleLevelCode || eligibility.eligibleCourseTitle || 'Дараагийн түвшин';

  if (eligibility.source === 'exam_passed') {
    return (
      <Card variant="soft" tint={palette.greenSoft} style={styles.ctaCard}>
        <View style={styles.rowBetween}>
          <View style={styles.metaRow}>
            <Icon icon={Sparkles} size={18} color={palette.greenText} />
            <Text variant="title" color={palette.greenText}>
              {levelLabel} түвшин нээгдлээ
            </Text>
          </View>
          {eligibility.eligibleLevelCode && <Tag label={eligibility.eligibleLevelCode} tone="success" size="sm" />}
        </View>
        <Text variant="caption" color={palette.greenText}>
          Өмнөх шалгалтаа амжилттай давсан тул дараагийн түвшин нээгдлээ. Үргэлжлүүлэн суралцах эсэхээ өөрөө шийдэж,
          төлбөр ба гэрээгээ хийгээд хуваариа сонгоорой.
        </Text>
        <Button label={`${levelLabel} анги сонгох`} size="sm" onPress={onOpenRegister} />
      </Card>
    );
  }

  if (eligibility.source === 'repeat_required') {
    return (
      <Card variant="soft" tint={palette.amberSoft} style={styles.ctaCard}>
        <View style={styles.rowBetween}>
          <View style={styles.metaRow}>
            <Icon icon={RotateCcw} size={18} color={palette.amberText} />
            <Text variant="title" color={palette.amberText}>
              {levelLabel} түвшинд дахин суралцах
            </Text>
          </View>
          {eligibility.eligibleLevelCode && <Tag label={eligibility.eligibleLevelCode} tone="warning" size="sm" />}
        </View>
        <Text variant="caption" color={palette.amberText}>
          Төгсөлтийн шалгалтад тэнцээгүй тул {levelLabel} түвшний шинэ ангийн хуваарь сонгон дахин бүртгүүлнэ үү.
        </Text>
        <Button label={`${levelLabel} шинэ анги сонгох`} size="sm" onPress={onOpenRegister} />
      </Card>
    );
  }

  return (
    <Card variant="soft" tint={palette.blueSoft} style={styles.ctaCard}>
      <View style={styles.rowBetween}>
        <Text variant="title" color="primary" style={{ flex: 1 }}>
          Таны түвшин: {levelLabel}
        </Text>
        {eligibility.eligibleLevelCode && <Tag label={eligibility.eligibleLevelCode} tone="primary" size="sm" />}
      </View>
      <Text variant="caption" color="text">
        Түвшин тогтоогдлоо. Өөрт тохирох хичээлийн хуваарьтай ангийг сонгож бүртгэлийн хүсэлтээ илгээнэ үү.
      </Text>
      <Button label="Анги ба хуваарь сонгох" size="sm" onPress={onOpenRegister} />
    </Card>
  );
}

export function LevelRoadmapStrip({
  courses,
  selectedCourseId,
  onSelect,
}: {
  courses: TrainingCourse[];
  selectedCourseId: string | null;
  onSelect: (courseId: string) => void;
}) {
  return (
    <ScrollView
      horizontal
      showsHorizontalScrollIndicator={false}
      style={{ marginHorizontal: -screen.paddingX }}
      contentContainerStyle={styles.roadmapScroll}>
      {courses.map((course) => {
        const selected = course.id === selectedCourseId;
        const state = course.accessState ?? 'locked';
        const code = course.levelCode || course.title;

        const isCompleted = state === 'completed';
        const isEnrolled = state === 'enrolled';
        const isEligible = state === 'eligible';
        const isLocked = state === 'locked';

        const stateIcon = isCompleted ? Check : isLocked ? Lock : undefined;
        const fg = selected
          ? palette.white
          : isCompleted
            ? palette.greenText
            : isEnrolled || isEligible
              ? colors.primary
              : colors.textMuted;

        return (
          <Pressable
            key={course.id}
            accessibilityRole="button"
            accessibilityState={{ selected }}
            onPress={() => onSelect(course.id)}
            style={({ pressed }) => [
              styles.levelPill,
              isCompleted && styles.levelCompleted,
              isEnrolled && styles.levelEnrolled,
              isEligible && styles.levelEligible,
              isLocked && styles.levelLocked,
              selected && styles.levelSelected,
              pressed && { opacity: 0.8 },
            ]}>
            <View style={styles.metaRow}>
              {stateIcon && <Icon icon={stateIcon} size={13} color={fg} />}
              <Text variant="bodyStrong" color={fg} numberOfLines={1}>
                {code}
              </Text>
            </View>
            <Text variant="small" color={selected ? palette.white : colors.textMuted} numberOfLines={1}>
              {isEnrolled ? 'Суралцаж буй' : isEligible ? 'Нээлттэй' : isCompleted ? 'Дууссан' : 'Түгжээтэй'}
            </Text>
          </Pressable>
        );
      })}
    </ScrollView>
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
            {formatSessionTimeRange(session.startsAt, session.endsAt)}
            {timeZoneNote(session.startsAt) ? ` (${timeZoneNote(session.startsAt)})` : ''}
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
            {progress.completedSteps} / {progress.totalSteps} бүлэг дууссан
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
  const badge = metaFor(attendanceStatusMeta, item.status, unknownTag);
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

export function EnrolledClassCard({
  item,
  cancelling,
  onCancel,
  onOpenContract,
}: {
  item: EnrolledClass;
  cancelling?: boolean;
  onCancel?: (classId: string) => void;
  onOpenContract?: (classId: string) => void;
}) {
  const badge = metaFor(enrollmentStatusMeta, item.enrollmentStatus, unknownTag);
  const isPending = item.enrollmentStatus === 'pending';
  const isOngoing = item.enrollmentStatus === 'active' || item.enrollmentStatus === 'paused';
  const canSignContract = (isPending || item.enrollmentStatus === 'active') && item.contractStatus === 'unsigned';
  const canViewContract = item.contractStatus === 'signed' || item.contractStatus === 'pending_guardian';
  const showContractPayTags = isPending || (isOngoing && (item.contractStatus !== 'signed' || !item.paidAt));
  const contractTag =
    item.contractStatus === 'signed'
      ? { label: 'Гэрээ зурсан', tone: 'success' as TagTone }
      : item.contractStatus === 'pending_guardian'
        ? { label: 'Эцэг эх хүлээгдэж байна', tone: 'warning' as TagTone }
        : { label: 'Гэрээ зураагүй', tone: 'warning' as TagTone };
  return (
    <Card style={styles.enrollCard}>
      <View style={styles.enrollHead}>
        <View style={{ flex: 1, gap: 2 }}>
          <Text variant="title" color="primary">
            {item.courseTitle}
          </Text>
          <Text variant="caption" color="textMuted">
            {item.className}
          </Text>
        </View>
        <Tag label={badge.label} tone={badge.tone} size="sm" />
      </View>
      <View style={styles.enrollTags}>
        {item.levelCode && <Tag label={item.levelCode} tone="info" size="sm" />}
        {item.scheduleType && <Tag label={item.scheduleType.label} tone="neutral" size="sm" />}
        {showContractPayTags && (
          <>
            <Tag label={contractTag.label} tone={contractTag.tone} size="sm" />
            <Tag label={item.paidAt ? 'Төлбөр төлсөн' : 'Төлбөр хүлээгдэж байна'} tone={item.paidAt ? 'success' : 'neutral'} size="sm" />
          </>
        )}
        {item.examResult === 'passed' && <Tag label="Шалгалт тэнцсэн" tone="success" size="sm" />}
        {item.examResult === 'failed' && <Tag label="Шалгалт тэнцээгүй" tone="danger" size="sm" />}
      </View>
      {item.teacherName && (
        <Text variant="caption" color="textMuted">
          Багш: {item.teacherName}
        </Text>
      )}
      {onOpenContract && (canSignContract || canViewContract) && (
        <Button
          label={canSignContract ? 'Гэрээ унших ба гарын үсэг зурах' : 'Гэрээ харах'}
          iconLeft={FileSignature}
          variant={canSignContract ? 'primary' : 'outline'}
          size="sm"
          onPress={() => onOpenContract(item.classId)}
        />
      )}
      {onCancel && isPending && !item.paidAt && (
        <Button
          label="Бүртгэлийн хүсэлт цуцлах"
          variant="outline"
          size="xs"
          loading={cancelling}
          onPress={() => onCancel(item.classId)}
        />
      )}
    </Card>
  );
}

const styles = StyleSheet.create({
  statusCard: { gap: 8 },
  assessmentCard: { gap: 10 },
  ctaCard: { gap: 10 },
  sessionCard: { gap: 6 },
  trackerCard: { gap: 12 },
  attCard: { gap: 6 },
  enrollCard: { gap: 8 },
  enrollHead: { flexDirection: 'row', alignItems: 'flex-start', justifyContent: 'space-between', gap: 8 },
  enrollTags: { flexDirection: 'row', flexWrap: 'wrap', gap: 6 },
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
  roadmapScroll: {
    paddingHorizontal: screen.paddingX,
    gap: 8,
    paddingVertical: 2,
  },
  levelPill: {
    minWidth: 74,
    paddingHorizontal: 12,
    paddingVertical: 8,
    borderRadius: radius.lg,
    borderWidth: 1,
    borderColor: colors.borderStrong,
    backgroundColor: palette.white,
    alignItems: 'center',
    gap: 2,
  },
  levelCompleted: {
    backgroundColor: palette.greenSoft,
    borderColor: palette.forest,
  },
  levelEnrolled: {
    backgroundColor: palette.blueSoft,
    borderColor: palette.navy,
  },
  levelEligible: {
    backgroundColor: palette.white,
    borderColor: palette.forest,
  },
  levelLocked: {
    backgroundColor: palette.ground,
    borderColor: colors.divider,
  },
  levelSelected: {
    backgroundColor: palette.navy,
    borderColor: palette.navy,
  },
});
