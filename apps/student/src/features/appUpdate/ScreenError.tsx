import type { ErrorBoundaryProps } from 'expo-router';
import { View } from 'react-native';

import { Button, Screen, Text } from '@/ui';

import { openStore, useAppUpdate } from './store';

/**
 * What a screen shows when it crashes, instead of going blank: try again, and update the app if a newer build
 * exists (an older build can meet data it wasn't written for; see "Old app versions" in the root AGENTS.md).
 *
 * A route opts in with `export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';`. Each
 * tab does, so a crash in one tab leaves the tab bar and the other tabs working; the root layout catches the rest.
 */
export function ScreenError({ retry }: ErrorBoundaryProps) {
  const storeUrl = useAppUpdate((s) => s.availableUrl ?? s.required?.storeUrl ?? null);
  return (
    <Screen scroll={false} padding="form">
      <View style={{ flex: 1, justifyContent: 'center', alignItems: 'center', gap: 12 }}>
        <Text variant="h1" align="center">
          Алдаа гарлаа
        </Text>
        <Text variant="bodyLg" color="textMuted" align="center" style={{ maxWidth: 300 }}>
          {storeUrl
            ? 'Энэ хэсгийг нээж чадсангүй. Аппаа шинэчлээд дахин оролдоно уу.'
            : 'Энэ хэсгийг нээж чадсангүй. Дахин оролдоно уу.'}
        </Text>
      </View>
      <View style={{ gap: 12, paddingBottom: 16 }}>
        {storeUrl ? <Button label="Шинэчлэх" onPress={() => openStore(storeUrl)} /> : null}
        <Button label="Дахин оролдох" variant={storeUrl ? 'ghost' : 'primary'} onPress={() => void retry()} />
      </View>
    </Screen>
  );
}
