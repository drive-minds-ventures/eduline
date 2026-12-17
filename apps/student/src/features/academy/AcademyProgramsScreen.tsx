import { useCallback, useState } from 'react';
import { ActivityIndicator, StyleSheet, View } from 'react-native';

import { useTrainingMe } from '@/features/training/api';
import { TrainingCatalogView } from '@/features/training/TrainingCatalogView';
import { TrainingDashboardView } from '@/features/training/TrainingDashboardView';
import { useReloadOnFocus } from '@/lib/useGet';
import { palette } from '@/theme';
import { Screen, SegmentedControl, Text } from '@/ui';

type AcademyTab = 'mine' | 'catalog';

const tabOptions: { value: AcademyTab; label: string }[] = [
  { value: 'mine', label: 'Миний сургалт' },
  { value: 'catalog', label: 'Түвшин & Бүртгэл' },
];

/** M12 — Choose ("Хөтөлбөр") tab for academy students: live training dashboard + gated registration. */
export function AcademyProgramsScreen() {
  const { data, loading, refreshing, error, reload, refresh } = useTrainingMe();
  const [selectedTab, setSelectedTab] = useState<AcademyTab | null>(null);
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

  // Latch the initial tab once /v1/training/me resolves so enrolled students do not flash the catalog
  // and enrolling/cancelling never jumps away while the user is reading the confirmation banner.
  if (selectedTab === null && (data || error)) {
    const hasOpen = Boolean(
      data?.enrollments.some(
        (en) => en.enrollmentStatus === 'active' || en.enrollmentStatus === 'pending' || en.enrollmentStatus === 'paused',
      ),
    );
    setSelectedTab(hasOpen ? 'mine' : 'catalog');
  }

  return (
    <Screen inTabs keyboard gap={14} onRefresh={handleRefresh} refreshing={refreshing}>
      <View style={styles.header}>
        <Text variant="h1">Хөтөлбөр</Text>
        <Text variant="captionStrong" color={palette.eggshellText}>
          Eduline сургалтын төв · Улаанбаатар
        </Text>
      </View>

      {selectedTab === null ? (
        <View style={styles.center}>
          <ActivityIndicator color={palette.navy} />
        </View>
      ) : (
        <>
          <SegmentedControl
            options={tabOptions}
            value={selectedTab}
            onChange={setSelectedTab}
            accessibilityLabel="Сургалтын хэсэг"
          />

          {selectedTab === 'mine' ? (
            <TrainingDashboardView
              data={data}
              loading={loading}
              error={error}
              onReload={reloadAll}
              onOpenRegister={() => setSelectedTab('catalog')}
            />
          ) : (
            <TrainingCatalogView
              sharedMe={{ data, loading, refreshing, error, reload }}
              refreshTick={refreshTick}
            />
          )}
        </>
      )}
    </Screen>
  );
}

const styles = StyleSheet.create({
  header: { gap: 2 },
  center: { paddingVertical: 48, alignItems: 'center' },
});
