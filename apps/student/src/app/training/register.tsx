import { useLocalSearchParams } from 'expo-router';

import { goBack } from '@/features/navigation';
import { TrainingCatalogView } from '@/features/training/TrainingCatalogView';
import { Screen, ScreenHeader } from '@/ui';

export default function TrainingRegisterScreen() {
  const { courseId } = useLocalSearchParams<{ courseId?: string }>();

  return (
    <Screen
      keyboard
      header={
        <ScreenHeader
          title="Сургалтын бүртгэл"
          subtitle="Түвшин тогтоох · Хуваарь сонгох"
          onBack={() => goBack('/choose')}
        />
      }>
      <TrainingCatalogView initialCourseId={courseId} />
    </Screen>
  );
}
