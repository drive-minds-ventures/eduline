import { router } from 'expo-router';

import { Button, Screen, ScreenHeader, Text } from '@/ui';

/** An address the app has no screen for: an old link, or a notification from a newer version. */
export default function NotFoundScreen() {
  const home = () => router.replace('/');
  return (
    <Screen header={<ScreenHeader title="Хуудас олдсонгүй" onBack={home} />}>
      <Text variant="bodyLg" color="textMuted">
        Энэ хуудас байхгүй эсвэл апп-ын шинэ хувилбарт нээгдэнэ.
      </Text>
      <Button label="Нүүр рүү буцах" onPress={home} />
    </Screen>
  );
}
