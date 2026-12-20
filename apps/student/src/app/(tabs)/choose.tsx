import { AcademyProgramsScreen } from '@/features/academy/AcademyProgramsScreen';
import { LanguageSchoolsScreen } from '@/features/languageSchools/LanguageSchoolsScreen';
import { UniversitiesScreen } from '@/features/universities/UniversitiesScreen';
import { useSession } from '@/state/session';

/**
 * Step 2 "Choose" tab, by group:
 *  academy  → M12 academy programs
 *  language → M14 language schools
 *  higher   → M16 / M17 universities
 */
export default function ChooseScreen() {
  const user = useSession((s) => s.user);
  if (!user) return null;
  if (user.group === 'academy') return <AcademyProgramsScreen />;
  if (user.group === 'language') return <LanguageSchoolsScreen user={user} />;
  return <UniversitiesScreen user={user} />;
}

// A crash here shows "try again" instead of a blank screen (features/appUpdate/ScreenError).
export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';
