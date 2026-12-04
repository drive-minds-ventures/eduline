import { Info } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, StyleSheet, View } from 'react-native';

import { goBack } from '@/features/navigation';
import {
  cancelClassEnrollment,
  enrollInClass,
  errorText,
  useTrainingCourse,
  useTrainingCourses,
} from '@/features/training/api';
import { enrollmentStatusMeta } from '@/features/training/components';
import { palette } from '@/theme';
import { Button, Card, Chip, InfoBanner, Screen, ScreenHeader, SectionHeader, Tag, Text, TextField } from '@/ui';

export default function TrainingRegisterScreen() {
  const { courses, loading: coursesLoading, error: coursesError, reload: reloadCourses } = useTrainingCourses();
  const [selectedCourseId, setSelectedCourseId] = useState<string | null>(null);
  const activeCourseId = selectedCourseId ?? courses[0]?.id ?? null;
  const { detail, loading: detailLoading, error: detailError, reload: reloadDetail } = useTrainingCourse(activeCourseId);
  const [note, setNote] = useState('');
  const [busyClassId, setBusyClassId] = useState<string | null>(null);
  const [feedback, setFeedback] = useState<{ kind: 'ok' | 'err'; text: string } | null>(null);

  const handleEnroll = async (classId: string) => {
    setBusyClassId(classId);
    setFeedback(null);
    try {
      await enrollInClass(classId, note);
      setNote('');
      setFeedback({ kind: 'ok', text: 'Бүртгэлийн хүсэлт илгээгдлээ. Баталгаажуулалтыг хүлээнэ үү.' });
      reloadDetail();
    } catch (e) {
      setFeedback({ kind: 'err', text: errorText(e) });
    } finally {
      setBusyClassId(null);
    }
  };

  const handleCancel = async (classId: string) => {
    setBusyClassId(classId);
    setFeedback(null);
    try {
      await cancelClassEnrollment(classId);
      setFeedback({ kind: 'ok', text: 'Хүсэлт цуцлагдлаа.' });
      reloadDetail();
    } catch (e) {
      setFeedback({ kind: 'err', text: errorText(e) });
    } finally {
      setBusyClassId(null);
    }
  };

  return (
    <Screen
      keyboard
      header={<ScreenHeader title="Ангид бүртгүүлэх" subtitle="Хөтөлбөр ба анги сонгох" onBack={() => goBack('/training')} />}>
      <InfoBanner
        icon={Info}
        title="Бүртгэлийн үйл явц"
        body="Хүсэлт илгээсний дараа төлөв «Хүлээгдэж байна» болж хадгалагдана. Баталгаажуулалт хийгдсэний дараа хуваарь нээгдэнэ."
      />

      {feedback && (
        <InfoBanner
          title={feedback.kind === 'ok' ? 'Амжилттай' : 'Анхаар'}
          body={feedback.text}
          tint={feedback.kind === 'ok' ? palette.greenSoft : palette.redSoft}
          fg={feedback.kind === 'ok' ? palette.greenText : palette.redDeep}
        />
      )}

      <View style={styles.section}>
        <SectionHeader title="Хөтөлбөр сонгох" />
        {coursesLoading ? (
          <ActivityIndicator color={palette.navy} />
        ) : coursesError ? (
          <Card style={{ gap: 10 }}>
            <Text variant="body" color={palette.redDeep}>
              {coursesError}
            </Text>
            <Button label="Дахин ачаалах" variant="outline" size="sm" onPress={reloadCourses} />
          </Card>
        ) : (
          <View style={styles.chipWrap}>
            {courses.map((c) => (
              <Chip
                key={c.id}
                label={c.levelCode ? `${c.levelCode} · ${c.title}` : c.title}
                selected={c.id === activeCourseId}
                onPress={() => {
                  setFeedback(null);
                  setSelectedCourseId(c.id);
                }}
              />
            ))}
          </View>
        )}
      </View>

      {detailLoading ? (
        <View style={styles.center}>
          <ActivityIndicator color={palette.navy} />
        </View>
      ) : detailError ? (
        <Card style={{ gap: 10 }}>
          <Text variant="body" color={palette.redDeep}>
            {detailError}
          </Text>
          <Button label="Дахин ачаалах" variant="outline" size="sm" onPress={reloadDetail} />
        </Card>
      ) : detail ? (
        <>
          <Card style={{ gap: 6 }}>
            <View style={styles.rowBetween}>
              <Text variant="title" color="primary" style={{ flex: 1 }}>
                {detail.title}
              </Text>
              {detail.levelCode && <Tag label={detail.levelCode} tone="info" size="sm" />}
            </View>
            {detail.description !== '' && (
              <Text variant="caption" color="textMuted">
                {detail.description}
              </Text>
            )}
            <Text variant="smallStrong" color="primary">
              Нийт {detail.steps.length} үндсэн сэдэв
            </Text>
          </Card>

          <TextField
            label="Нэмэлт тэмдэглэл"
            optional
            placeholder="Жишээ: Оройн цагаар суух хүсэлтэй"
            value={note}
            onChangeText={setNote}
          />

          <View style={styles.section}>
            <SectionHeader title="Боломжит ангиуд" />
            {detail.classes.length === 0 ? (
              <Card variant="dashed">
                <Text variant="caption" color="textMuted">
                  Энэ хөтөлбөрт одоогоор нээлттэй анги алга.
                </Text>
              </Card>
            ) : (
              detail.classes.map((cl) => {
                const seatsLeft = cl.seats != null ? Math.max(0, cl.seats - cl.seatsTaken) : null;
                const enStatus = cl.enrollmentStatus;
                const canEnroll =
                  cl.status === 'open' &&
                  (seatsLeft == null || seatsLeft > 0) &&
                  enStatus !== 'pending' &&
                  enStatus !== 'active';

                return (
                  <Card key={cl.id} style={{ gap: 10 }}>
                    <View style={styles.rowBetween}>
                      <Text variant="title" color="primary" style={{ flex: 1 }}>
                        {cl.name}
                      </Text>
                      {enStatus ? (
                        <Tag label={enrollmentStatusMeta[enStatus].label} tone={enrollmentStatusMeta[enStatus].tone} size="sm" />
                      ) : cl.status === 'open' ? (
                        <Tag label="Элсэлт нээлттэй" tone="accent" size="sm" />
                      ) : (
                        <Tag label="Явагдаж байгаа" tone="neutral" size="sm" />
                      )}
                    </View>

                    <View style={{ gap: 2 }}>
                      {cl.teacherName && (
                        <Text variant="caption" color="textMuted">
                          Багш: {cl.teacherName}
                        </Text>
                      )}
                      {cl.startsOn && (
                        <Text variant="caption" color="textMuted">
                          Эхлэх огноо: {cl.startsOn}
                        </Text>
                      )}
                      {seatsLeft != null && (
                        <Text variant="captionStrong" color={seatsLeft <= 3 ? palette.eggshellText : 'success'}>
                          Сул суудал: {seatsLeft} / {cl.seats}
                        </Text>
                      )}
                    </View>

                    {enStatus === 'pending' ? (
                      <Button
                        label="Хүсэлт цуцлах"
                        variant="outline"
                        size="sm"
                        loading={busyClassId === cl.id}
                        onPress={() => void handleCancel(cl.id)}
                      />
                    ) : enStatus === 'active' ? (
                      <Button label="Бүртгэгдсэн анги" variant="soft" size="sm" disabled />
                    ) : (
                      <Button
                        label="Энэ ангид бүртгүүлэх"
                        size="sm"
                        disabled={!canEnroll}
                        loading={busyClassId === cl.id}
                        onPress={() => void handleEnroll(cl.id)}
                      />
                    )}
                  </Card>
                );
              })
            )}
          </View>
        </>
      ) : null}
    </Screen>
  );
}

const styles = StyleSheet.create({
  center: { paddingVertical: 32, alignItems: 'center' },
  section: { gap: 10 },
  chipWrap: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  rowBetween: { flexDirection: 'row', alignItems: 'flex-start', justifyContent: 'space-between', gap: 8 },
});
