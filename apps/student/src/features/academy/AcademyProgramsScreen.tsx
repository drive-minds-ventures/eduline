import { useFocusEffect } from 'expo-router';
import { useCallback, useRef, useState } from 'react';
import { StyleSheet, View } from 'react-native';

import { useTrainingMe } from '@/features/training/api';
import { TrainingCatalogView } from '@/features/training/TrainingCatalogView';
import { TrainingDashboardView } from '@/features/training/TrainingDashboardView';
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
  const didMount = useRef(false);

  const reloadAll = useCallback(() => {
    reload();
    setRefreshTick((t) => t + 1);
  }, [reload]);

  const handleRefresh = useCallback(() => {
    refresh();
    setRefreshTick((t) => t + 1);
  }, [refresh]);

  useFocusEffect(
    useCallback(() => {
      if (!didMount.current) {
        didMount.current = true;
        return;
      }
      reloadAll();
    }, [reloadAll]),
  );

  const hasOpenEnrollment = Boolean(
    data?.enrollments.some((en) => en.enrollmentStatus === 'active' || en.enrollmentStatus === 'pending'),
  );
  const activeTab: AcademyTab = selectedTab ?? (hasOpenEnrollment ? 'mine' : 'catalog');

  return (
    <Screen inTabs keyboard gap={14} onRefresh={handleRefresh} refreshing={refreshing}>
      <View style={styles.header}>
        <Text variant="h1">Хөтөлбөр</Text>
        <Text variant="captionStrong" color={palette.eggshellText}>
          Eduline сургалтын төв · Улаанбаатар
        </Text>
      </View>

      <SegmentedControl
        options={tabOptions}
        value={activeTab}
        onChange={setSelectedTab}
        accessibilityLabel="Сургалтын хэсэг"
      />

      {activeTab === 'mine' ? (
        <TrainingDashboardView
          data={data}
          loading={loading}
          error={error}
          onReload={reloadAll}
          onOpenRegister={() => setSelectedTab('catalog')}
        />
      ) : (
        <TrainingCatalogView
          sharedMe={{ data, loading, error, reload }}
          refreshTick={refreshTick}
        />
      )}
    </Screen>
  );
}

const styles = StyleSheet.create({
  header: { gap: 2 },
});
