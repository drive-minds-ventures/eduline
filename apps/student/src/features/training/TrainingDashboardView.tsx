import type { TrainingMe } from '@eduline/api';
import { router } from 'expo-router';
import { BookOpen, ClipboardCheck, Plus } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, StyleSheet, View } from 'react-native';

import { cancelClassEnrollment, cancelPlacementAssessment, errorText } from '@/features/training/api';
import {
  AttendanceSummaryRow,
  CurriculumTrackerCard,
  enrollmentStatusMeta,
  SessionCard,
  TrainingEligibilityBanner,
  TrainingStatusCard,
} from '@/features/training/components';
import { palette } from '@/theme';
import { Button, Card, InfoBanner, SectionHeader, Tag, Text } from '@/ui';

export function TrainingDashboardView({
  data,
  loading,
  error,
  onReload,
  onOpenRegister,
}: {
  data: TrainingMe | null;
  loading: boolean;
  error: string | null;
  onReload: () => void;
  onOpenRegister: () => void;
}) {
  const [cancellingId, setCancellingId] = useState<string | null>(null);
  const [cancellingAssessment, setCancellingAssessment] = useState(false);
  const [actionError, setActionError] = useState<string | null>(null);

  const handleCancelEnrollment = async (classId: string) => {
    setCancellingId(classId);
    setActionError(null);
    try {
      await cancelClassEnrollment(classId);
      onReload();
    } catch (e) {
      setActionError(errorText(e));
    } finally {
      setCancellingId(null);
    }
  };

  const handleCancelAssessment = async (assessmentId: string) => {
    setCancellingAssessment(true);
    setActionError(null);
    try {
      await cancelPlacementAssessment(assessmentId);
      onReload();
    } catch (e) {
      setActionError(errorText(e));
    } finally {
      setCancellingAssessment(false);
    }
  };

  if (loading && !data) {
    return (
      <View style={styles.center}>
        <ActivityIndicator color={palette.navy} />
      </View>
    );
  }

  if (error && !data) {
    return (
      <Card style={{ gap: 12 }}>
        <Text variant="body" color={palette.redDeep}>
          {error}
        </Text>
        <Button label="Дахин ачаалах" variant="outline" size="sm" onPress={onReload} />
      </Card>
    );
  }

  if (!data) return null;

  const hasOpenEnrollment = data.enrollments.some(
    (en) => en.enrollmentStatus === 'active' || en.enrollmentStatus === 'pending',
  );
  const registerCtaLabel = !data.eligibility.eligibleCourseId
    ? 'Түвшин тогтоох шалгалт ба хөтөлбөр'
    : hasOpenEnrollment
      ? 'Түвшний зураглал харах'
      : 'Анги ба хуваарь сонгох';

  return (
    <>
      <TrainingStatusCard
        profile={data.profile}
        eligibility={data.eligibility}
        activeProgress={data.progress[0]}
      />

      <TrainingEligibilityBanner
        eligibility={data.eligibility}
        latestAssessment={data.latestAssessment}
        hasOpenEnrollment={hasOpenEnrollment}
        cancellingAssessment={cancellingAssessment}
        onCancelAssessment={(id) => void handleCancelAssessment(id)}
        onOpenRegister={onOpenRegister}
      />

      {actionError && <InfoBanner title="Алдаа" body={actionError} tint={palette.redSoft} fg={palette.redDeep} />}

      <View style={styles.section}>
        <SectionHeader
          title="Ойрын хичээлүүд"
          subtitle="Таны төхөөрөмжийн орон нутгийн цагаар"
        />
        {data.upcomingSessions.length > 0 ? (
          data.upcomingSessions.map((session) => <SessionCard key={session.id} session={session} />)
        ) : (
          <Card variant="dashed" style={{ gap: 8 }}>
            <Text variant="bodyStrong" color="primary">
              Товлогдсон хичээл алга
            </Text>
            <Text variant="caption" color="textMuted">
              Ангид идэвхтэй бүртгэгдсэний дараа таны ойрын хичээлийн хуваарь энд харагдана.
            </Text>
          </Card>
        )}
      </View>

      <View style={styles.section}>
        <SectionHeader
          title="Ирцийн хураангуй"
          action="Бүгдийг харах ›"
          onAction={() => router.push('/training/attendance')}
        />
        <AttendanceSummaryRow summary={data.attendanceSummary} />
        <Button
          label="Ирцийн дэлгэрэнгүй түүх"
          variant="outline"
          size="sm"
          onPress={() => router.push('/training/attendance')}
        />
      </View>

      <View style={styles.section}>
        <SectionHeader title="Хөтөлбөрийн ахиц" />
        {data.progress.length > 0 ? (
          data.progress.map((p) => <CurriculumTrackerCard key={p.courseId} progress={p} />)
        ) : (
          <Card variant="dashed">
            <Text variant="caption" color="textMuted">
              Хөтөлбөрийн ахицын мэдээлэл одоогоор бүртгэгдээгүй байна.
            </Text>
          </Card>
        )}
      </View>

      <View style={styles.section}>
        <SectionHeader
          title="Миний ангиуд ба бүртгэл"
          action="Түвшин харах ›"
          onAction={onOpenRegister}
        />
        {data.enrollments.length > 0 ? (
          data.enrollments.map((en) => {
            const badge = enrollmentStatusMeta[en.enrollmentStatus];
            return (
              <Card key={en.classId} style={{ gap: 8 }}>
                <View style={styles.rowBetween}>
                  <View style={{ flex: 1, gap: 2 }}>
                    <Text variant="title" color="primary">
                      {en.courseTitle}
                    </Text>
                    <Text variant="caption" color="textMuted">
                      {en.className}
                    </Text>
                  </View>
                  <Tag label={badge.label} tone={badge.tone} size="sm" />
                </View>
                <View style={styles.tagRow}>
                  {en.levelCode && <Tag label={en.levelCode} tone="info" size="sm" />}
                  {en.scheduleType && <Tag label={en.scheduleType.label} tone="neutral" size="sm" />}
                  {en.examResult === 'passed' && <Tag label="Шалгалт тэнцсэн" tone="success" size="sm" />}
                  {en.examResult === 'failed' && <Tag label="Шалгалт тэнцээгүй" tone="danger" size="sm" />}
                </View>
                {en.teacherName && (
                  <Text variant="caption" color="textMuted">
                    Багш: {en.teacherName}
                  </Text>
                )}
                {en.enrollmentStatus === 'pending' && (
                  <Button
                    label="Бүртгэлийн хүсэлт цуцлах"
                    variant="outline"
                    size="xs"
                    loading={cancellingId === en.classId}
                    onPress={() => void handleCancelEnrollment(en.classId)}
                  />
                )}
              </Card>
            );
          })
        ) : (
          <Card variant="dashed" style={{ gap: 10 }}>
            <Text variant="caption" color="textMuted">
              Та одоогоор ямар нэг ангид бүртгүүлээгүй байна.
            </Text>
          </Card>
        )}
        <Button
          label={registerCtaLabel}
          iconLeft={
            !data.eligibility.eligibleCourseId
              ? ClipboardCheck
              : data.enrollments.length > 0
                ? Plus
                : BookOpen
          }
          onPress={onOpenRegister}
        />
      </View>
    </>
  );
}

const styles = StyleSheet.create({
  center: { paddingVertical: 48, alignItems: 'center' },
  section: { gap: 10 },
  rowBetween: { flexDirection: 'row', alignItems: 'flex-start', justifyContent: 'space-between', gap: 8 },
  tagRow: { flexDirection: 'row', flexWrap: 'wrap', gap: 6 },
});
