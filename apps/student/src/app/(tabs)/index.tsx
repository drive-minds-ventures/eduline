import { useApplicationStatusOnFocus } from '@/features/application/status';
import { YourTurnCard, useApplications } from '@/features/applications/applications';
import { AcademySections, HigherSections, HomeQuickActions, JourneyCard, LanguageSections } from '@/features/home/sections';
import { HomeHeader, HomeHero } from '@/features/home/HomeHero';
import { KeyDatesCard } from '@/features/keyDates/KeyDatesCard';
import { MeetingCard } from '@/features/meetings/MeetingCard';
import { useSession } from '@/state/session';
import { Screen } from '@/ui';

/** Home — M09 (academy) · M10 (language school) · M11 (higher education), chosen by the user's group. */
export default function HomeScreen() {
  const user = useSession((s) => s.user);
  const { refresh, refreshing } = useApplicationStatusOnFocus(user);
  const after = useApplications(user);
  if (!user) return null;

  const GroupSections = { academy: AcademySections, language: LanguageSections, higher: HigherSections }[user.group];

  return (
    <Screen
      inTabs
      onRefresh={refresh ? () => (refresh(), after.reload()) : undefined}
      refreshing={refreshing || after.refreshing}>
      <HomeHeader user={user} />
      <HomeHero user={user} tracks={after.tracks} />
      <YourTurnCard tracks={after.tracks} />
      <KeyDatesCard user={user} />
      <MeetingCard user={user} />
      <JourneyCard user={user} />
      <HomeQuickActions user={user} />
      <GroupSections user={user} />
    </Screen>
  );
}
