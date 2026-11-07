import { AcademySections, HigherSections, HomeQuickActions, JourneyCard, LanguageSections } from '@/features/home/sections';
import { HomeHeader, HomeHero } from '@/features/home/HomeHero';
import { useSession } from '@/state/session';
import { Screen } from '@/ui';

/** Home — M09 (academy) · M10 (language school) · M11 (higher education), chosen by the user's group. */
export default function HomeScreen() {
  const user = useSession((s) => s.user);
  if (!user) return null;

  const GroupSections = { academy: AcademySections, language: LanguageSections, higher: HigherSections }[user.group];

  return (
    <Screen inTabs>
      <HomeHeader user={user} />
      <HomeHero user={user} />
      <JourneyCard user={user} />
      <HomeQuickActions user={user} />
      <GroupSections user={user} />
    </Screen>
  );
}
