import { TabPlaceholder } from '@/features/TabPlaceholder';
import { chooseLabel } from '@/features/group';
import { useSession } from '@/state/session';

/** Step 2 "Choose" — M12 / M14 / M16 / M17 by group (Phase 4). */
export default function ChooseScreen() {
  const group = useSession((s) => s.user?.group ?? 'higher');
  return <TabPlaceholder title={chooseLabel(group)} subtitle="Сургууль, хөтөлбөрөө харьцуулж сонгох хэсэг." screens="Phase 4 · M12–M20" />;
}
