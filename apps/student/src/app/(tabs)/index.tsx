import { useCallback } from 'react';

import { ApplicationStatusCard } from '@/features/application/ApplicationStatusCard';
import { useApplicationStatusOnFocus } from '@/features/application/status';
import { AcademySections, HigherSections, HomeQuickActions, JourneyCard, LanguageSections } from '@/features/home/sections';
import { HomeHeader, HomeHero } from '@/features/home/HomeHero';
import { KeyDatesCard } from '@/features/keyDates/KeyDatesCard';
import { MeetingCard } from '@/features/meetings/MeetingCard';
import { useTrainingMe } from '@/features/training/api';
import { useReloadOnFocus } from '@/lib/useGet';
import { useSession } from '@/state/session';
import { palette } from '@/theme';
import { Button, Card, Screen, Text } from '@/ui';

/** Home — M09 (academy) · M10 (language school) · M11 (higher education), chosen by the user's group. */
export default function HomeScreen() {
  const user = useSession((s) => s.user);
  const isAcademy = user?.group === 'academy';
  const { refresh: appRefresh, refreshing: appRefreshing } = useApplicationStatusOnFocus(isAcademy ? null : user);
  const training = useTrainingMe(isAcademy);
  useReloadOnFocus(training.reload);
  const refresh = useCallback(() => {
    appRefresh?.();
    if (isAcademy) training.reload();
  }, [appRefresh, isAcademy, training]);
  if (!user) return null;

  const GroupSections = { academy: AcademySections, language: LanguageSections, higher: HigherSections }[user.group];
  const refreshing = isAcademy ? training.refreshing : appRefreshing;
  const trainingPending = isAcademy && !training.data;

  return (
    <Screen inTabs onRefresh={refresh} refreshing={refreshing}>
      <HomeHeader user={user} />
      <HomeHero user={user} trainingMe={training.data} trainingPending={trainingPending} />
      <KeyDatesCard user={user} />
      <MeetingCard user={user} />
      {/* shortcut: academy journey is driven by modules/training while Bitrix C3 sync is deferred */}
      {!isAcademy && <ApplicationStatusCard user={user} />}
      {isAcademy && training.error && !training.data ? (
        <Card style={{ gap: 10 }}>
          <Text variant="body" color={palette.redDeep}>
            {training.error}
          </Text>
          <Button label="Дахин ачаалах" variant="outline" size="sm" onPress={training.reload} />
        </Card>
      ) : (
        <JourneyCard user={user} trainingMe={training.data} loading={trainingPending} />
      )}
      <HomeQuickActions user={user} />
      <GroupSections user={user} trainingMe={training.data} />
    </Screen>
  );
}
