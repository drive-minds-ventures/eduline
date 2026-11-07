import { View } from 'react-native';

import { useSession } from '@/state/session';
import { Mascot, Screen, Tag, Text } from '@/ui';

/** Temporary content for tabs whose screens come in later phases. */
export function TabPlaceholder({ title, subtitle, screens }: { title: string; subtitle: string; screens: string }) {
  const group = useSession((s) => s.user?.group);
  return (
    <Screen inTabs>
      <Text variant="h1">{title}</Text>
      <View style={{ alignItems: 'center', gap: 12, paddingTop: 48 }}>
        <Mascot group={group} height={140} />
        <Tag label="Удахгүй" tone="warning" />
        <Text variant="bodyLg" color="textMuted" align="center" style={{ maxWidth: 280 }}>
          {subtitle}
        </Text>
        <Text variant="small" color="textMuted">
          {screens}
        </Text>
      </View>
    </Screen>
  );
}
