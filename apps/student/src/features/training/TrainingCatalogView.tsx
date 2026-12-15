import type { TrainingClass, TrainingMe } from '@eduline/api';
import { Info, Lock } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, StyleSheet, View } from 'react-native';

import {
  type AssessmentFormat,
  cancelClassEnrollment,
  cancelPlacementAssessment,
  enrollInClass,
  errorText,
  requestPlacementAssessment,
  useTrainingCourse,
  useTrainingCourses,
  useTrainingMe,
  useTrainingScheduleTypes,
} from '@/features/training/api';
import {
  AssessmentStatusCard,
  enrollmentStatusMeta,
  LevelRoadmapStrip,
} from '@/features/training/components';
import { useSession } from '@/state/session';
import { colors, palette } from '@/theme';
import {
  Button,
  Card,
  Chip,
  Icon,
  InfoBanner,
  NumberBadge,
  SectionHeader,
  Tag,
  type TagTone,
  Text,
  TextField,
} from '@/ui';

const classStatusMeta: Record<TrainingClass['status'], { label: string; tone: TagTone }> = {
  open: { label: 'Элсэлт нээлттэй', tone: 'accent' },
  full: { label: 'Суудал дүүрсэн', tone: 'warning' },
  in_progress: { label: 'Явагдаж байгаа', tone: 'neutral' },
  completed: { label: 'Дууссан', tone: 'info' },
  cancelled: { label: 'Цуцлагдсан', tone: 'neutral' },
};

function readScheduleText(schedule: Record<string, unknown>, key: string): string {
  const value = schedule[key];
  return typeof value === 'string' ? value : '';
}

export type SharedTrainingMe = {
  data: TrainingMe | null;
  loading: boolean;
  refreshing?: boolean;
  error: string | null;
  reload: () => void;
};

export function TrainingCatalogView({
  initialCourseId,
  sharedMe,
  refreshTick = 0,
}: {
  initialCourseId?: string;
  sharedMe?: SharedTrainingMe;
  refreshTick?: number;
}) {
  const ownMe = useTrainingMe(!sharedMe);
  const me = sharedMe ? sharedMe.data : ownMe.data;
  const meLoading = sharedMe ? sharedMe.loading : ownMe.loading;
  const meRefreshing = sharedMe ? Boolean(sharedMe.refreshing) : ownMe.refreshing;
  const meError = sharedMe ? sharedMe.error : ownMe.error;
  const reloadMe = sharedMe ? sharedMe.reload : ownMe.reload;

  const { courses, loading: coursesLoading, error: coursesError, reload: reloadCourses } =
    useTrainingCourses(refreshTick);
  const { scheduleTypes } = useTrainingScheduleTypes(refreshTick);

  const [selectedCourseId, setSelectedCourseId] = useState<string | null>(null);
  const [selectedScheduleTypeId, setSelectedScheduleTypeId] = useState<string | null>(null);
  const [assessmentFormat, setAssessmentFormat] = useState<AssessmentFormat>('in_person');
  const [assessmentNote, setAssessmentNote] = useState('');
  const [note, setNote] = useState('');
  const [busyAction, setBusyAction] = useState<string | null>(null);
  const [feedback, setFeedback] = useState<{ kind: 'ok' | 'err'; text: string } | null>(null);

  const eligibleCourseId = me?.eligibility.eligibleCourseId ?? null;
  const matchedInitialCourseId =
    initialCourseId && courses.some((c) => c.id === initialCourseId) ? initialCourseId : null;
  const activeCourseId = selectedCourseId ?? matchedInitialCourseId ?? eligibleCourseId ?? courses[0]?.id ?? null;
  const { detail, loading: detailLoading, error: detailError, reload: reloadDetail } = useTrainingCourse(
    activeCourseId,
    refreshTick,
  );

  const openAssessment =
    me?.latestAssessment &&
    (me.latestAssessment.status === 'requested' || me.latestAssessment.status === 'scheduled')
      ? me.latestAssessment
      : null;

  const hasOpenEnrollment = Boolean(
    me?.enrollments.some((en) => en.enrollmentStatus === 'active' || en.enrollmentStatus === 'pending'),
  );

  const isEligibleCourse = Boolean(eligibleCourseId && activeCourseId === eligibleCourseId);

  const filteredClasses = (detail?.classes ?? []).filter((cl) => {
    if (!selectedScheduleTypeId) return true;
    return cl.scheduleType?.id === selectedScheduleTypeId;
  });

  const isBusy = busyAction !== null || meRefreshing;

  const advanceAcademyJourney = (courseId: string, slotId: string, label: string) => {
    const s = useSession.getState();
    if (s.user?.group === 'academy' && s.user.journeyStep < 3) {
      s.choose({ kind: 'course', courseId, slotId, label });
    }
  };

  const handleRequestAssessment = async () => {
    if (isBusy) return;
    setBusyAction('assessment:create');
    setFeedback(null);
    try {
      await requestPlacementAssessment(assessmentFormat, assessmentNote);
      setAssessmentNote('');
      advanceAcademyJourney(detail?.id ?? activeCourseId ?? 'academy', 'assessment', 'Түвшин тогтоох шалгалт');
      setFeedback({
        kind: 'ok',
        text: 'Түвшин тогтоох шалгалтын хүсэлт илгээгдлээ. Багш цаг эсвэл онлайн холбоосыг товлож мэдэгдэнэ.',
      });
      reloadMe();
    } catch (e) {
      setFeedback({ kind: 'err', text: errorText(e) });
    } finally {
      setBusyAction(null);
    }
  };

  const handleCancelAssessment = async (assessmentId: string) => {
    if (isBusy) return;
    setBusyAction('assessment:cancel');
    setFeedback(null);
    try {
      await cancelPlacementAssessment(assessmentId);
      setFeedback({ kind: 'ok', text: 'Түвшин тогтоох шалгалтын хүсэлт цуцлагдлаа.' });
      reloadMe();
    } catch (e) {
      setFeedback({ kind: 'err', text: errorText(e) });
    } finally {
      setBusyAction(null);
    }
  };

  const handleEnroll = async (classId: string) => {
    if (isBusy) return;
    setBusyAction(`enroll:${classId}`);
    setFeedback(null);
    try {
      await enrollInClass(classId, note);
      setNote('');
      const cl = detail?.classes.find((x) => x.id === classId);
      const level = detail?.levelCode || detail?.title;
      advanceAcademyJourney(detail?.id ?? activeCourseId ?? 'academy', classId, [level, cl?.name].filter(Boolean).join(' · '));
      setFeedback({
        kind: 'ok',
        text: 'Бүртгэлийн хүсэлт илгээгдлээ. Төлбөр ба гэрээ баталгаажсаны дараа таны анги идэвхжинэ.',
      });
      reloadDetail();
      reloadMe();
      reloadCourses();
    } catch (e) {
      setFeedback({ kind: 'err', text: errorText(e) });
    } finally {
      setBusyAction(null);
    }
  };

  const handleCancelEnrollment = async (classId: string) => {
    if (isBusy) return;
    setBusyAction(`cancel:${classId}`);
    setFeedback(null);
    try {
      await cancelClassEnrollment(classId);
      setFeedback({ kind: 'ok', text: 'Бүртгэлийн хүсэлт цуцлагдлаа.' });
      reloadDetail();
      reloadMe();
      reloadCourses();
    } catch (e) {
      setFeedback({ kind: 'err', text: errorText(e) });
    } finally {
      setBusyAction(null);
    }
  };

  return (
    <>
      {feedback && (
        <InfoBanner
          title={feedback.kind === 'ok' ? 'Амжилттай' : 'Анхаар'}
          body={feedback.text}
          tint={feedback.kind === 'ok' ? palette.greenSoft : palette.redSoft}
          fg={feedback.kind === 'ok' ? palette.greenText : palette.redDeep}
        />
      )}

      {meLoading && !me ? (
        <View style={styles.center}>
          <ActivityIndicator color={palette.navy} />
        </View>
      ) : meError && !me ? (
        <Card style={{ gap: 10 }}>
          <Text variant="body" color={palette.redDeep}>
            {meError}
          </Text>
          <Button label="Дахин ачаалах" variant="outline" size="sm" onPress={reloadMe} />
        </Card>
      ) : null}

      {/* Mandatory placement assessment gate when student is unplaced */}
      {me && !eligibleCourseId && me.eligibility.source !== 'exam_passed' && (
        <View style={styles.section}>
          <SectionHeader
            title="1. Түвшин тогтоох шалгалт"
            subtitle="Бүх шинэ суралцагчид эхлээд түвшнээ тогтоолгоно"
          />
          {openAssessment ? (
            <AssessmentStatusCard
              assessment={openAssessment}
              cancelling={busyAction === 'assessment:cancel'}
              disabled={isBusy}
              onCancel={() => void handleCancelAssessment(openAssessment.id)}
            />
          ) : (
            <Card style={{ gap: 12 }}>
              <Text variant="caption" color="textMuted">
                Багштай танхимаар уулзах эсвэл онлайн тест өгч аль түвшнээс эхлэхээ тогтоолгоорой. Түвшин баталгаажмагц
                тохирох ангийн хуваарь нээгдэнэ.
              </Text>
              <View style={styles.chipWrap}>
                <Chip
                  label="Танхим · Багштай уулзах"
                  selected={assessmentFormat === 'in_person'}
                  onPress={() => setAssessmentFormat('in_person')}
                />
                <Chip
                  label="Онлайн шалгалт"
                  selected={assessmentFormat === 'online'}
                  onPress={() => setAssessmentFormat('online')}
                />
              </View>
              <TextField
                label="Тохиромжтой цаг эсвэл тэмдэглэл"
                optional
                placeholder="Жишээ: Ажлын өдрүүдийн 15:00 цагаас хойш боломжтой"
                value={assessmentNote}
                onChangeText={setAssessmentNote}
              />
              <Button
                label="Түвшин тогтоох шалгалт захиалах"
                loading={busyAction === 'assessment:create'}
                disabled={isBusy}
                onPress={() => void handleRequestAssessment()}
              />
            </Card>
          )}
        </View>
      )}

      {/* Contextual guidance for placed / graduated / repeat students */}
      {me && eligibleCourseId && (
        <InfoBanner
          icon={Info}
          title={
            me.eligibility.source === 'repeat_required'
              ? `${me.eligibility.eligibleLevelCode ?? ''} түвшинд дахин суралцах`.trim()
              : me.eligibility.source === 'exam_passed'
                ? `${me.eligibility.eligibleLevelCode ?? ''} түвшин нээгдлээ`.trim()
                : `Зөвшөөрөгдсөн түвшин: ${me.eligibility.eligibleLevelCode ?? me.eligibility.eligibleCourseTitle ?? ''}`
          }
          body={
            me.eligibility.source === 'repeat_required'
              ? 'Өмнөх төгсөлтийн шалгалтад тэнцээгүй тул ижил түвшний шинэ анги сонгон дахин бүртгүүлнэ үү.'
              : 'Та зөвхөн өөрийн зөвшөөрөгдсөн түвшний ангид бүртгүүлэх боломжтой. Хүсэлт илгээсний дараа төлбөр ба гэрээ баталгаажсанаар анги идэвхжинэ.'
          }
          tint={me.eligibility.source === 'repeat_required' ? palette.amberSoft : palette.blueSoft}
          fg={me.eligibility.source === 'repeat_required' ? palette.amberText : palette.navy}
        />
      )}

      {/* Dynamic textbook level roadmap (sorted by sortOrder from API) */}
      <View style={styles.section}>
        <SectionHeader
          title="Сургалтын түвшнүүд"
          subtitle="Нэгдсэн сурах бичгийн дараалсан хөтөлбөр"
        />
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
          <LevelRoadmapStrip
            courses={courses}
            selectedCourseId={activeCourseId}
            onSelect={(id) => {
              setFeedback(null);
              setSelectedCourseId(id);
              setSelectedScheduleTypeId(null);
            }}
          />
        )}
      </View>

      {/* Selected course detail */}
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
          <Card style={{ gap: 8 }}>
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
            <View style={styles.stepPreview}>
              {detail.steps.map((st, idx) => (
                <View key={st.id} style={[styles.stepRow, idx < detail.steps.length - 1 && styles.stepDivider]}>
                  <NumberBadge n={st.stepOrder} state="idle" size={24} />
                  <Text variant="captionStrong" color="text" style={{ flex: 1 }}>
                    {st.title}
                  </Text>
                </View>
              ))}
            </View>
          </Card>

          {!isEligibleCourse ? (
            <Card variant="soft" tint={palette.ground} style={{ gap: 10 }}>
              <View style={styles.metaRow}>
                <Icon icon={Lock} size={16} color="textMuted" />
                <Text variant="bodyStrong" color="primary" style={{ flex: 1 }}>
                  {detail.accessState === 'completed'
                    ? 'Энэ түвшинг амжилттай дүүргэсэн'
                    : detail.accessState === 'enrolled'
                      ? 'Энэ түвшинд бүртгэгдсэн байна'
                      : 'Энэ түвшинд шууд бүртгүүлэх боломжгүй'}
                </Text>
              </View>
              <Text variant="caption" color="textMuted">
                {eligibleCourseId
                  ? `Та одоогоор ${me?.eligibility.eligibleLevelCode ?? 'өөрийн зөвшөөрөгдсөн'} түвшний ангид бүртгүүлэх эрхтэй.`
                  : 'Эхлээд дээрх түвшин тогтоох шалгалтаа өгч түвшнээ баталгаажуулна уу.'}
              </Text>
              {eligibleCourseId && (
                <Button
                  label={`${me?.eligibility.eligibleLevelCode ?? 'Зөвшөөрөгдсөн'} түвшин рүү буцах`}
                  variant="outline"
                  size="sm"
                  onPress={() => {
                    setSelectedCourseId(eligibleCourseId);
                    setSelectedScheduleTypeId(null);
                  }}
                />
              )}
            </Card>
          ) : (
            <>
              {/* Dynamic schedule type filter chips */}
              {scheduleTypes.length > 0 && (
                <View style={styles.section}>
                  <SectionHeader title="Хуваарийн төрөл сонгох" />
                  <View style={styles.chipWrap}>
                    <Chip
                      label="Бүгд"
                      selected={selectedScheduleTypeId === null}
                      onPress={() => setSelectedScheduleTypeId(null)}
                    />
                    {scheduleTypes.map((st) => (
                      <Chip
                        key={st.id}
                        label={st.comingSoon ? `${st.label} · Удахгүй` : st.label}
                        disabled={st.comingSoon}
                        selected={!st.comingSoon && selectedScheduleTypeId === st.id}
                        onPress={() => setSelectedScheduleTypeId(st.id)}
                      />
                    ))}
                  </View>
                </View>
              )}

              <TextField
                label="Нэмэлт тэмдэглэл"
                optional
                placeholder="Жишээ: Төлбөрөө ирэх 7 хоногт баталгаажуулна"
                value={note}
                onChangeText={setNote}
              />

              <View style={styles.section}>
                <SectionHeader title="Боломжит ангиуд" />
                {filteredClasses.length === 0 ? (
                  <Card variant="dashed">
                    <Text variant="caption" color="textMuted">
                      Сонгосон хуваарьт одоогоор нээлттэй анги алга. Өөр хуваарь сонгож шалгана уу.
                    </Text>
                  </Card>
                ) : (
                  filteredClasses.map((cl) => {
                    const seatsLeft = cl.seats != null ? Math.max(0, cl.seats - cl.seatsTaken) : null;
                    const enStatus = cl.enrollmentStatus;
                    const daysText = readScheduleText(cl.schedule, 'days');
                    const timeText = readScheduleText(cl.schedule, 'time');
                    const locText = readScheduleText(cl.schedule, 'location');
                    const canEnroll =
                      !hasOpenEnrollment &&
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
                            <Tag
                              label={enrollmentStatusMeta[enStatus].label}
                              tone={enrollmentStatusMeta[enStatus].tone}
                              size="sm"
                            />
                          ) : (
                            <Tag
                              label={classStatusMeta[cl.status].label}
                              tone={classStatusMeta[cl.status].tone}
                              size="sm"
                            />
                          )}
                        </View>

                        {cl.scheduleType && (
                          <View style={styles.chipWrap}>
                            <Tag label={cl.scheduleType.label} tone="info" size="sm" />
                          </View>
                        )}

                        <View style={{ gap: 2 }}>
                          {(daysText || timeText) && (
                            <Text variant="caption" color="text">
                              Хуваарь: {[daysText, timeText].filter(Boolean).join(' · ')}
                            </Text>
                          )}
                          {locText !== '' && (
                            <Text variant="caption" color="textMuted">
                              Байршил: {locText}
                            </Text>
                          )}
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
                            disabled={isBusy}
                            loading={busyAction === `cancel:${cl.id}`}
                            onPress={() => void handleCancelEnrollment(cl.id)}
                          />
                        ) : enStatus === 'active' ? (
                          <Button label="Бүртгэгдсэн анги" variant="soft" size="sm" disabled />
                        ) : (
                          <Button
                            label={
                              hasOpenEnrollment
                                ? 'Идэвхтэй эсвэл хүлээгдэж буй бүртгэл байна'
                                : cl.status === 'full' || seatsLeft === 0
                                  ? 'Суудал дүүрсэн'
                                  : cl.status !== 'open'
                                    ? 'Элсэлт хаагдсан'
                                    : 'Энэ ангид бүртгүүлэх'
                            }
                            size="sm"
                            disabled={!canEnroll || isBusy}
                            loading={busyAction === `enroll:${cl.id}`}
                            onPress={() => void handleEnroll(cl.id)}
                          />
                        )}
                      </Card>
                    );
                  })
                )}
              </View>
            </>
          )}
        </>
      ) : null}
    </>
  );
}

const styles = StyleSheet.create({
  center: { paddingVertical: 32, alignItems: 'center' },
  section: { gap: 10 },
  chipWrap: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  rowBetween: { flexDirection: 'row', alignItems: 'flex-start', justifyContent: 'space-between', gap: 8 },
  metaRow: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  stepPreview: { marginTop: 4 },
  stepRow: { flexDirection: 'row', alignItems: 'center', gap: 10, paddingVertical: 7 },
  stepDivider: { borderBottomWidth: 1, borderBottomColor: colors.divider },
});
