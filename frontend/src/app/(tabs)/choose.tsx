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
  if (user.group === 'academy') return <AcademyProgramsScreen user={user} />;
  if (user.group === 'language') return <LanguageSchoolsScreen user={user} />;
  return <UniversitiesScreen user={user} />;
}
