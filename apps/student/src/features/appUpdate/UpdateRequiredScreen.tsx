import { Download } from 'lucide-react-native';
import { View } from 'react-native';

import { Button, Logo, Screen, Text } from '@/ui';

import { openStore, useAppUpdate } from './store';

/**
 * Shown instead of the whole app when the API no longer serves this build (426 update_required). The student
 * stays signed in: after updating they are back where they were.
 */
export function UpdateRequiredScreen() {
  const required = useAppUpdate((s) => s.required);
  const checking = useAppUpdate((s) => s.checking);
  const check = useAppUpdate((s) => s.check);
  return (
    <Screen scroll={false} padding="form">
      <View style={{ flex: 1, justifyContent: 'center', alignItems: 'center', gap: 16 }}>
        <Logo size="lg" />
        <Text variant="h1" align="center">
          Аппаа шинэчилнэ үү
        </Text>
        <Text variant="bodyLg" color="textMuted" align="center" style={{ maxWidth: 300 }}>
          Энэ хувилбар цаашид ажиллахгүй. Шинэчилсний дараа таны мэдээлэл хэвээр байна.
        </Text>
      </View>
      <View style={{ gap: 12, paddingBottom: 16 }}>
        {required?.storeUrl ? <Button label="Шинэчлэх" iconLeft={Download} onPress={() => openStore(required.storeUrl)} /> : null}
        <Button label="Дахин шалгах" variant="ghost" loading={checking} onPress={() => void check()} />
      </View>
    </Screen>
  );
}
