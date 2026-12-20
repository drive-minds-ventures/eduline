import { ArrowLeft } from 'lucide-react-native';
import { StyleSheet, View } from 'react-native';

import { DocumentBoxBody } from '@/features/documents/DocumentBoxBody';
import { useDocumentBoxOnFocus } from '@/features/documents/box';
import { goBack } from '@/features/navigation';
import { useSession } from '@/state/session';
import { IconButton, Screen, Text } from '@/ui';

/**
 * Бичиг баримт — every document the student is asked for, in one place: the app's step 3/4 list until the
 * consultant's checklist exists in Bitrix24, then that checklist (it changes as the student moves on). A line
 * turns green when the consultant accepts the document. Backend: modules/documents.
 */
export default function DocumentBoxScreen() {
  const user = useSession((s) => s.user);
  const { refresh, refreshing } = useDocumentBoxOnFocus(user);
  if (!user) return null;

  return (
    <Screen
      gap={16}
      onRefresh={refresh}
      refreshing={refreshing}
      header={
        <View style={styles.header}>
          <IconButton icon={ArrowLeft} accessibilityLabel="Буцах" onPress={() => goBack('/')} />
          <View style={{ flex: 1 }}>
            <Text variant="kicker" color="primary">
              Бичиг баримт
            </Text>
            <Text variant="h3">Бүрдүүлэх материал</Text>
          </View>
        </View>
      }>
      <DocumentBoxBody />
    </Screen>
  );
}

const styles = StyleSheet.create({
  header: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingHorizontal: 20, paddingTop: 8 },
});

// A crash here shows "try again" instead of a blank screen (features/appUpdate/ScreenError).
export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';
