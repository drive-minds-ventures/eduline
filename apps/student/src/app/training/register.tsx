import { useLocalSearchParams } from 'expo-router';
import { useCallback, useState } from 'react';

import { goBack } from '@/features/navigation';
import { useTrainingMe } from '@/features/training/api';
import { TrainingCatalogView } from '@/features/training/TrainingCatalogView';
import { useReloadOnFocus } from '@/lib/useGet';
import { Screen, ScreenHeader } from '@/ui';

export default function TrainingRegisterScreen() {
  const { courseId } = useLocalSearchParams<{ courseId?: string }>();
  const { data, loading, refreshing, error, reload, refresh } = useTrainingMe();
  const [refreshTick, setRefreshTick] = useState(0);

  const reloadAll = useCallback(() => {
    reload();
    setRefreshTick((t) => t + 1);
  }, [reload]);

  const handleRefresh = useCallback(() => {
    refresh();
    setRefreshTick((t) => t + 1);
  }, [refresh]);

  useReloadOnFocus(reloadAll);

  return (
    <Screen
      keyboard
      onRefresh={handleRefresh}
      refreshing={refreshing}
      header={
        <ScreenHeader
          title="Сургалтын бүртгэл"
          subtitle="Түвшин тогтоох · Хуваарь сонгох"
          onBack={() => goBack('/choose')}
        />
      }>
      <TrainingCatalogView
        initialCourseId={courseId}
        sharedMe={{ data, loading, refreshing, error, reload }}
        refreshTick={refreshTick}
      />
    </Screen>
  );
}

export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';
