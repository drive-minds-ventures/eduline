import { Redirect, router } from 'expo-router';

import { goBack } from '@/features/navigation';
import { useTrainingMe } from '@/features/training/api';
import { TrainingDashboardView } from '@/features/training/TrainingDashboardView';
import { useReloadOnFocus } from '@/lib/useGet';
import { useSession } from '@/state/session';
import { Screen, ScreenHeader } from '@/ui';

/**
 * Academy students access live training directly inside the Хөтөлбөр (/choose) tab;
 * language and higher-ed students enrolled in Korean classes view their standalone dashboard here.
 */
export default function TrainingHomeScreen() {
  const user = useSession((s) => s.user);
  const isAcademy = user?.group === 'academy';
  const { data, loading, refreshing, error, reload, refresh } = useTrainingMe(!isAcademy);
  useReloadOnFocus(reload);

  if (isAcademy) return <Redirect href="/choose" />;

  return (
    <Screen
      header={<ScreenHeader title="Солонгос хэлний сургалт" onBack={() => goBack('/profile')} />}
      onRefresh={refresh}
      refreshing={refreshing}>
      <TrainingDashboardView
        data={data}
        loading={loading}
        error={error}
        onReload={reload}
        onOpenRegister={() => router.push('/training/register')}
      />
    </Screen>
  );
}

// A crash here shows "try again" instead of a blank screen (features/appUpdate/ScreenError).
export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';
