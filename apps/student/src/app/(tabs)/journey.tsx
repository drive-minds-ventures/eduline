import { CircleHelp } from 'lucide-react-native';
import { useCallback, useReducer } from 'react';
import { ActivityIndicator, Image, StyleSheet, View } from 'react-native';

import { PaymentCard } from '@/features/PaymentCard';
import { useApplicationStatusOnFocus } from '@/features/application/status';
import { AfterContractJourney, milestoneProgress, useApplications } from '@/features/applications/applications';
import { getHomeCopy } from '@/features/group';
import { openSupport } from '@/features/legal';
import { journeyEncouragement, timelineSteps } from '@/features/journey';
import { useTrainingMe } from '@/features/training/api';
import { deriveTrainingJourney } from '@/features/training/journey';
import { useUniversityDataVersion } from '@/data/universityData';
import { useReloadOnFocus } from '@/lib/useGet';
import { useSchoolChoicesOnFocus } from '@/features/schoolChoices/store';
import { useSession } from '@/state/session';
import { useStep3Progress } from '@/state/step3';
import { mascots, palette, radius } from '@/theme';
import { Button, Card, IconButton, JourneyTimeline, ProgressRing, Screen, Text } from '@/ui';

/**
 * M24 — Үйл явц. Five steps per group; the current one is highlighted with a "continue" action. After the contract
 * (once Bitrix24 has the student's smart-process items) the milestones after it take their place.
 */
export default function JourneyScreen() {
  const user = useSession((s) => s.user);
  useUniversityDataVersion(); // step 2's summary names the chosen programme
  const formDone = useStep3Progress(user);
  const isAcademy = user?.group === 'academy';
  const { refresh: appRefresh, refreshing: appRefreshing } = useApplicationStatusOnFocus(user);
  // On step 2, the consultant's approvals open step 3.
  useSchoolChoicesOnFocus(user?.group === 'higher' && user.journeyStep < 3 ? user : null);
  // After the contract (language / higher only): the school applications' milestones replace the five steps.
  const after = useApplications(isAcademy ? null : user);
  const { reload: reloadAfter } = after;
  const training = useTrainingMe(isAcademy);
  const { reload: reloadTraining } = training;
  useReloadOnFocus(reloadTraining);
  const [refreshTick, refreshPayments] = useReducer((n: number) => n + 1, 0);
  const refresh = useCallback(() => {
    refreshPayments();
    appRefresh?.();
    if (isAcademy) reloadTraining();
    else reloadAfter();
  }, [appRefresh, isAcademy, reloadTraining, reloadAfter]);
  if (!user) return null;

  const waitingTraining = isAcademy && !training.data;
  const academyJourney = isAcademy && training.data ? deriveTrainingJourney(training.data, user) : null;
  const phase2 = !isAcademy && after.tracks.length > 0;
  const ring = phase2
    ? milestoneProgress(after.tracks)
    : { done: academyJourney ? academyJourney.doneCount : Math.min(user.journeyStep - 1, 5), total: 5 };
  const cheer = phase2
    ? { title: 'Гэрээ байгуулсан!', body: 'Одоо сургууль, виз, Солонгос руу явах хүртэл хамтдаа.' }
    : academyJourney
      ? academyJourney.encouragement
      : journeyEncouragement(user);
  const steps = academyJourney ? academyJourney.steps : timelineSteps(user, formDone);
  const refreshing = (isAcademy ? training.refreshing : appRefreshing) || after.refreshing;

  return (
    <Screen inTabs gap={16} onRefresh={refresh} refreshing={refreshing}>
      <View style={styles.header}>
        <View style={{ flex: 1 }}>
          <Text variant="h1">Үйл явц</Text>
          <Text variant="captionStrong" color="success">
            {getHomeCopy(user).heroTag}
          </Text>
        </View>
        <IconButton icon={CircleHelp} accessibilityLabel="Тусламж" onPress={openSupport} />
      </View>

      {user.account && <PaymentCard key={user.id + ':' + refreshTick} owner={user.id}
        training={isAcademy && !!training.data?.enrollments.some(e => e.enrollmentStatus === 'pending' && e.contractStatus === 'signed' && !e.paidAt)} />}
      {waitingTraining ? (
        training.error ? (
          <Card style={{ gap: 10 }}>
            <Text variant="body" color={palette.redDeep}>
              {training.error}
            </Text>
            <Button label="Дахин ачаалах" variant="outline" size="sm" onPress={training.reload} />
          </Card>
        ) : (
          <View style={styles.center}>
            <ActivityIndicator color={palette.navy} />
          </View>
        )
      ) : (
        <>
          <View style={styles.hero}>
            <ProgressRing value={ring.done} total={ring.total} caption={phase2 ? 'шат' : undefined} />
            <View style={{ flex: 1, gap: 4, maxWidth: 150, zIndex: 1 }}>
              <Text variant="h3" color={palette.white}>
                {cheer.title}
              </Text>
              <Text variant="caption" color="onPrimaryMuted">
                {cheer.body}
              </Text>
            </View>
            <Image source={mascots[user.group]} style={styles.mascot} resizeMode="contain" />
          </View>

          {phase2 ? <AfterContractJourney tracks={after.tracks} /> : <JourneyTimeline steps={steps} />}
        </>
      )}
    </Screen>
  );
}

const styles = StyleSheet.create({
  header: { flexDirection: 'row', alignItems: 'flex-start', gap: 12 },
  center: { paddingVertical: 48, alignItems: 'center' },
  hero: {
    backgroundColor: palette.navy,
    borderRadius: radius.hero - 2,
    padding: 18,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 16,
    overflow: 'hidden',
  },
  mascot: { position: 'absolute', right: -10, bottom: -8, height: 110, width: 100 },
});

// A crash here shows "try again" instead of a blank screen (features/appUpdate/ScreenError).
export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';
