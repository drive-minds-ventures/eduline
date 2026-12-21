import { useLocalSearchParams } from 'expo-router';
import { useCallback, useState } from 'react';

import { ChildPicker, ChildProgress, NoChildren } from '@/features/guardian/components';
import { useSession } from '@/state/session';
import { Screen, Text } from '@/ui';

/**
 * Явц: one child's journey, contract, read-only. With more than one child, a
 * picker on top chooses whose (Home's child cards open it on that child: ?child=<id>).
 */
export default function GuardianProgressScreen() {
  const guardian = useSession((s) => s.guardian);
  const reloadGuardian = useSession((s) => s.reloadGuardian);
  const { child: asked } = useLocalSearchParams<{ child?: string }>();
  const [selected, setSelected] = useState<string | undefined>(asked);
  const [tick, setTick] = useState(0);
  const [refreshing, setRefreshing] = useState(false);
  const refresh = useCallback(async () => {
    setRefreshing(true);
    setTick((t) => t + 1);
    await reloadGuardian();
    setRefreshing(false);
  }, [reloadGuardian]);

  // Opened from a child card on Home: show that child (when the link changes, not on every render).
  const [lastAsked, setLastAsked] = useState(asked);
  if (asked !== lastAsked) {
    setLastAsked(asked);
    if (asked) setSelected(asked);
  }

  if (!guardian) return null;
  const children = guardian.children;
  const current = children.find((c) => c.studentId === selected) ?? children[0];

  return (
    <Screen inTabs onRefresh={refresh} refreshing={refreshing}>
      <Text variant="h1">Явц</Text>
      <Text variant="body" color="textMuted">
        Хүүхдийн тань алхмууд, гэрээ, сургалтын явц.
      </Text>
      {children.length > 1 && current && (
        <ChildPicker items={children} selected={current.studentId} onSelect={setSelected} />
      )}
      {current ? <ChildProgress key={current.studentId} child={current} tick={tick} single={children.length === 1} /> : <NoChildren />}
    </Screen>
  );
}

// A crash here shows "try again" instead of a blank screen (features/appUpdate/ScreenError).
export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';
