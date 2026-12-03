import { useLocalSearchParams } from 'expo-router';
import { View } from 'react-native';

import { goBack } from '@/features/navigation';
import { useSession } from '@/state/session';
import { Button, Mascot, Screen, ScreenHeader, Tag, Text } from '@/ui';

/** Placeholder for screens not built yet, so every link in the demo goes somewhere. */
export default function ComingSoonScreen() {
  const { title } = useLocalSearchParams<{ title?: string }>();
  const group = useSession((s) => s.user?.group);
  const back = () => goBack('/');

  return (
    <Screen header={<ScreenHeader title={title ?? 'Удахгүй'} onBack={back} />} scroll={false}>
      <View style={{ flex: 1, alignItems: 'center', justifyContent: 'center', gap: 14, paddingBottom: 60 }}>
        <Mascot group={group} height={150} />
        <Tag label="Удахгүй" tone="warning" />
        <Text variant="h2" align="center">
          {title ?? 'Энэ хэсэг'}
        </Text>
        <Text variant="bodyLg" color="textMuted" align="center" style={{ maxWidth: 280 }}>
          Энэ дэлгэцийг дараагийн шатанд хийнэ.
        </Text>
      </View>
      <Button label="Буцах" variant="outline" onPress={back} />
    </Screen>
  );
}
