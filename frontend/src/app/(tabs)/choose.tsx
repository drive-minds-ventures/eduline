import { TabPlaceholder } from '@/features/TabPlaceholder';
import { chooseLabel } from '@/features/group';
import { UniversitiesScreen } from '@/features/universities/UniversitiesScreen';
import { useSession } from '@/state/session';

/**
 * Step 2 "Choose" tab, by group:
 *  higher   → M16 / M17 universities (done)
 *  academy  → M12 academy programs (Phase 4)
 *  language → M14 language schools (Phase 4)
 */
export default function ChooseScreen() {
  const user = useSession((s) => s.user);
  if (!user) return null;
  if (user.group === 'higher') return <UniversitiesScreen user={user} />;
  return (
    <TabPlaceholder
      title={chooseLabel(user.group)}
      subtitle="Сургууль, хөтөлбөрөө харьцуулж сонгох хэсэг."
      screens={user.group === 'academy' ? 'Phase 4 · M12–M13' : 'Phase 4 · M14–M15'}
    />
  );
}
