import { router } from 'expo-router';
import { CalendarClock, MessageCircle } from 'lucide-react-native';
import { View } from 'react-native';

import type { User } from '@/data/types';
import { useReloadOnFocus } from '@/lib/useGet';
import { Card, IconTile, Text } from '@/ui';

import { useMyMeetings, when } from './meetings';

/** Home: my next meeting with my consultant, or a way to book one (opens /meetings). With nobody to book with yet, the chat. */
export function MeetingCard({ user }: { user: User }) {
  const { data, reload } = useMyMeetings();
  useReloadOnFocus(reload);
  if (!user.account || !data) return null;
  const next = data.meetings[0];
  const chat = !next && data.canBook === false;
  return (
    <Card padding={14} onPress={() => (chat ? router.navigate('/chat') : router.push('/meetings'))} accessibilityLabel={chat ? 'Чатаар бичих' : 'Зөвлөхтэй уулзах'}>
      <View style={{ flexDirection: 'row', alignItems: 'center', gap: 12 }}>
        <IconTile icon={chat ? MessageCircle : CalendarClock} size={44} radius={12} iconSize={20} />
        <View style={{ flex: 1, gap: 2 }}>
          <Text variant="bodyLgStrong" color="primary">{chat ? 'Асуух зүйл байна уу?' : next ? 'Зөвлөхтэй уулзалт' : 'Зөвлөхтэйгөө уулзах'}</Text>
          <Text variant="caption" color="textMuted">{chat ? 'Чатаар бичээрэй, манай баг хариулна' : next ? when(next.startsAt) : 'Танд тохирох цагийг сонгоод захиална уу'}</Text>
        </View>
      </View>
    </Card>
  );
}
