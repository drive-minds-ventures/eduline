import { UserSearch } from 'lucide-react-native';
import { View } from 'react-native';

import type { User } from '@/data/types';
import { Card, IconTile, Text } from '@/ui';

import { useApplicationStatus } from './status';

/** Home: the phone number is on another card, so staff check who this is before anyone is assigned. */
export function CheckingDetailsCard({ user }: { user: User }) {
  const status = useApplicationStatus((s) => (s.userId === user.id ? s.data : null));
  if (!status || status.linked || !status.checkingDetails) return null;
  return (
    <Card padding={14}>
      <View style={{ flexDirection: 'row', alignItems: 'center', gap: 12 }}>
        <IconTile icon={UserSearch} size={44} radius={12} iconSize={20} />
        <View style={{ flex: 1, gap: 2 }}>
          <Text variant="bodyLgStrong" color="primary">
            Таны мэдээллийг шалгаж байна
          </Text>
          <Text variant="caption" color="textMuted">
            Бид удахгүй тантай холбогдоно. Энэ хооронд аппаа үргэлжлүүлэн ашиглаж болно.
          </Text>
        </View>
      </View>
    </Card>
  );
}
