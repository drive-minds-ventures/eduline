import { useCallback, useState } from 'react';

import { ChildProgress, NoChildren } from '@/features/guardian/components';
import { useSession } from '@/state/session';
import { Screen, Text } from '@/ui';

/** Явц: each child's live application status (the same card the child sees on Home), read-only. */
export default function GuardianProgressScreen() {
  const guardian = useSession((s) => s.guardian);
  const reloadGuardian = useSession((s) => s.reloadGuardian);
  const [tick, setTick] = useState(0);
  const [refreshing, setRefreshing] = useState(false);
  const refresh = useCallback(async () => {
    setRefreshing(true);
    setTick((t) => t + 1);
    await reloadGuardian();
    setRefreshing(false);
  }, [reloadGuardian]);

  if (!guardian) return null;
  return (
    <Screen inTabs onRefresh={refresh} refreshing={refreshing}>
      <Text variant="h1">Бүртгэлийн явц</Text>
      <Text variant="body" color="textMuted">
        Хүүхдийн тань бүртгэл Eduline дээр хаана явж байгааг харуулна. Шатыг Eduline-ийн зөвлөх шинэчилнэ.
      </Text>
      {guardian.children.length === 0 ? (
        <NoChildren />
      ) : (
        guardian.children.map((c) => <ChildProgress key={c.studentId} child={c} tick={tick} />)
      )}
    </Screen>
  );
}
