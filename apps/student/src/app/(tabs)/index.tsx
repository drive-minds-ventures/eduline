import { useCallback, useReducer } from 'react';

import { UpdateBanner } from '@/features/appUpdate/UpdateBanner';
import { PaymentCard } from '@/features/PaymentCard';
import { CheckingDetailsCard } from '@/features/application/CheckingDetailsCard';
import { useApplicationStatusOnFocus } from '@/features/application/status';
import { EndedCards, NoticeCards, YourTurnCard, useApplications } from '@/features/applications/applications';
import { AcademySections, HigherSections, HomeQuickActions, JourneyCard, LanguageSections } from '@/features/home/sections';
import { HomeHeader, HomeHero } from '@/features/home/HomeHero';
import { KeyDatesCard } from '@/features/keyDates/KeyDatesCard';
import { MeetingCard } from '@/features/meetings/MeetingCard';
import { ProgramSwitcher } from '@/features/ProgramSwitcher';
import { useTrainingMe } from '@/features/training/api';
import { useReloadOnFocus } from '@/lib/useGet';
import { useSession } from '@/state/session';
import { palette } from '@/theme';
import { Button, Card, Screen, Text } from '@/ui';

/** Home — M09 (academy) · M10 (language school) · M11 (higher education), chosen by the user's group. */
export default function HomeScreen() {
  const user = useSession((s) => s.user);
  const isAcademy = user?.group === 'academy';
  const { refresh: appRefresh, refreshing: appRefreshing } = useApplicationStatusOnFocus(user);
  // After the contract (language / higher only): the school applications' milestones.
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

  const GroupSections = { academy: AcademySections, language: LanguageSections, higher: HigherSections }[user.group];
  const refreshing = isAcademy ? training.refreshing : appRefreshing;
  const trainingPending = isAcademy && !training.data;

  return (
    <Screen
      inTabs
      onRefresh={refresh}
      refreshing={refreshing || after.refreshing}>
      <HomeHeader user={user} />
      <ProgramSwitcher />
      <UpdateBanner />
      <HomeHero user={user} trainingMe={training.data} trainingPending={trainingPending} tracks={after.tracks} />
      {user.account && <PaymentCard key={user.id + ':' + refreshTick} owner={user.id}
        training={isAcademy && !!training.data?.enrollments.some(e => e.enrollmentStatus === 'pending' && e.contractStatus === 'signed' && !e.paidAt)} />}
      {!isAcademy && <YourTurnCard tracks={after.tracks} />}
      {!isAcademy && <NoticeCards notices={after.notices} />}
      {!isAcademy && <EndedCards tracks={after.tracks} />}
      {!isAcademy && <CheckingDetailsCard user={user} />}
      <KeyDatesCard user={user} />
      {!isAcademy && <MeetingCard user={user} />}
      {isAcademy && training.error && !training.data ? (
        <Card style={{ gap: 10 }}>
          <Text variant="body" color={palette.redDeep}>
            {training.error}
          </Text>
          <Button label="Дахин ачаалах" variant="outline" size="sm" onPress={training.reload} />
        </Card>
      ) : (
        <JourneyCard user={user} trainingMe={training.data} loading={trainingPending} tracks={after.tracks} />
      )}
      <HomeQuickActions user={user} tracks={after.tracks} />
      <GroupSections user={user} trainingMe={training.data} tracks={after.tracks} />
    </Screen>
  );
}

// A crash here shows "try again" instead of a blank screen (features/appUpdate/ScreenError).
export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';
