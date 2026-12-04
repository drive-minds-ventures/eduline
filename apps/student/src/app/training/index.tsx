import { router, useFocusEffect } from 'expo-router';
import { BookOpen, Plus } from 'lucide-react-native';
import { useCallback, useRef, useState } from 'react';
import { ActivityIndicator, StyleSheet, View } from 'react-native';

import { goBack } from '@/features/navigation';
import { cancelClassEnrollment, errorText, useTrainingMe } from '@/features/training/api';
import {
  AttendanceSummaryRow,
  CurriculumTrackerCard,
  enrollmentStatusMeta,
  SessionCard,
  TrainingStatusCard,
} from '@/features/training/components';
import { palette } from '@/theme';
import { Button, Card, InfoBanner, Screen, ScreenHeader, SectionHeader, Tag, Text } from '@/ui';

export default function TrainingHomeScreen() {
  const { data, loading, refreshing, error, reload, refresh } = useTrainingMe();
  const [cancellingId, setCancellingId] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const didMount = useRef(false);

  useFocusEffect(
    useCallback(() => {
      if (!didMount.current) {
        didMount.current = true;
        return;
      }
      reload();
    }, [reload]),
  );

  const handleCancel = async (classId: string) => {
    setCancellingId(classId);
    setActionError(null);
    try {
      await cancelClassEnrollment(classId);
      reload();
    } catch (e) {
      setActionError(errorText(e));
    } finally {
      setCancellingId(null);
    }
  };

  return (
    <Screen
      header={
        <ScreenHeader
          title="Солонгос хэлний сургалт"
          subtitle="Хуваарь · Ахиц · Ирц"
          onBack={() => goBack('/')}
        />
      }
      onRefresh={refresh}
      refreshing={refreshing}>
      {loading && !data ? (
        <View style={styles.center}>
          <ActivityIndicator color={palette.navy} />
        </View>
      ) : error && !data ? (
        <Card style={{ gap: 12 }}>
          <Text variant="body" color={palette.redDeep}>
            {error}
          </Text>
          <Button label="Дахин ачаалах" variant="outline" size="sm" onPress={refresh} />
        </Card>
      ) : data ? (
        <>
          <TrainingStatusCard profile={data.profile} activeProgress={data.progress[0]} />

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
              action="Анги сонгох ›"
              onAction={() => router.push('/training/register')}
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
                        onPress={() => void handleCancel(en.classId)}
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
              label="Шинэ ангид бүртгүүлэх"
              iconLeft={data.enrollments.length > 0 ? Plus : BookOpen}
              onPress={() => router.push('/training/register')}
            />
          </View>
        </>
      ) : null}
    </Screen>
  );
}

const styles = StyleSheet.create({
  center: { paddingVertical: 48, alignItems: 'center' },
  section: { gap: 10 },
  rowBetween: { flexDirection: 'row', alignItems: 'flex-start', justifyContent: 'space-between', gap: 8 },
});
