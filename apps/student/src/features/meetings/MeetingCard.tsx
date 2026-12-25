import { router } from 'expo-router';
import { CalendarClock } from 'lucide-react-native';
import { View } from 'react-native';

import type { User } from '@/data/types';
import { useReloadOnFocus } from '@/lib/useGet';
import { Card, IconTile, Text } from '@/ui';

import { useMyMeetings, when } from './meetings';

/** Home: my next meeting with my consultant, or a way to book one. Opens /meetings. */
export function MeetingCard({ user }: { user: User }) {
  const { data, reload } = useMyMeetings();
  useReloadOnFocus(reload);
  if (!user.account || !data) return null;
  const next = data.meetings[0];
  if (!next && data.canBook === false) return null; // nobody to book with yet: don't invite them to
  return (
    <Card padding={14} onPress={() => router.push('/meetings')} accessibilityLabel="Зөвлөхтэй уулзах">
      <View style={{ flexDirection: 'row', alignItems: 'center', gap: 12 }}>
        <IconTile icon={CalendarClock} size={44} radius={12} iconSize={20} />
        <View style={{ flex: 1, gap: 2 }}>
          <Text variant="bodyLgStrong" color="primary">{next ? 'Зөвлөхтэй уулзалт' : 'Зөвлөхтэйгөө уулзах'}</Text>
          <Text variant="caption" color="textMuted">{next ? when(next.startsAt) : 'Танд тохирох цагийг сонгоод захиална уу'}</Text>
        </View>
      </View>
    </Card>
  );
}
