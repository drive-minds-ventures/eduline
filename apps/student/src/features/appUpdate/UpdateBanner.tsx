import { X } from 'lucide-react-native';
import { View } from 'react-native';

import { Button, Card, IconButton, Text } from '@/ui';

import { openStore, useAppUpdate } from './store';

/** Home: "a newer version is in the store". Everything still works; it can be closed until the next launch. */
export function UpdateBanner() {
  const url = useAppUpdate((s) => (s.dismissed ? null : s.availableUrl));
  const dismiss = useAppUpdate((s) => s.dismiss);
  if (!url) return null;
  return (
    <Card variant="soft" style={{ gap: 10 }}>
      <View style={{ flexDirection: 'row', alignItems: 'flex-start', gap: 8 }}>
        <View style={{ flex: 1, gap: 2 }}>
          <Text variant="bodyLgStrong">Шинэ хувилбар гарлаа</Text>
          <Text variant="body" color="textMuted">
            Аппаа шинэчилбэл хамгийн сүүлийн боломжуудыг ашиглана.
          </Text>
        </View>
        <IconButton icon={X} onPress={dismiss} accessibilityLabel="Хаах" />
      </View>
      <Button label="Шинэчлэх" size="sm" inline onPress={() => openStore(url)} />
    </Card>
  );
}
