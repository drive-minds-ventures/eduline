import type { KeyDate } from '@eduline/api';
import { CalendarDays } from 'lucide-react-native';
import { View } from 'react-native';

import type { User } from '@/data/types';
import { WEEKDAYS } from '@/features/meetings/meetings';
import { useGet, useReloadOnFocus } from '@/lib/useGet';
import { Card, IconTile, Text } from '@/ui';

// shortcut: the five soonest only, no full list screen; add one when students have more dates than that.
const SHOWN = 5;

/** "1-р сарын 15, Баасан · 10:30". The date is Mongolian time as written in Bitrix24, so it isn't converted. */
function when(d: KeyDate) {
  const [y, m, day] = d.date.split('-').map(Number);
  const weekday = WEEKDAYS[new Date(Date.UTC(y, m - 1, day)).getUTCDay()];
  return `${m}-р сарын ${day}, ${weekday}${d.time ? ` · ${d.time}` : ''}`;
}

function soon(d: KeyDate) {
  if (d.days < 0) return `${-d.days} хоног хоцорсон`;
  if (d.days === 0) return 'Өнөөдөр';
  if (d.days === 1) return 'Маргааш';
  return `${d.days} хоногийн дараа`;
}

/** Home: my interviews, deadlines, flight and class start from my Bitrix24 records (GET /v1/key-dates). */
export function KeyDatesCard({ user }: { user: User }) {
  const { data, reload } = useGet<{ dates: KeyDate[] }>('/v1/key-dates');
  useReloadOnFocus(reload);
  return <KeyDatesList dates={user.account ? (data?.dates ?? []) : []} />;
}

/** The card itself; parents see their child's (features/guardian). Hidden when there are no dates. */
export function KeyDatesList({ dates }: { dates: KeyDate[] }) {
  if (!dates.length) return null;
  return (
    <Card padding={14}>
      <View style={{ flexDirection: 'row', alignItems: 'center', gap: 12, marginBottom: 8 }}>
        <IconTile icon={CalendarDays} size={44} radius={12} iconSize={20} />
        <Text variant="bodyLgStrong" color="primary">Чухал огноо</Text>
      </View>
      {dates.slice(0, SHOWN).map((d) => {
        const urgent = d.days < 0 || (d.deadline && d.days <= 1);
        return (
          <View key={`${d.label}${d.date}${d.school}`} style={{ flexDirection: 'row', gap: 12, paddingVertical: 8 }}>
            <View style={{ flex: 1, gap: 2 }}>
              <Text variant="body">{d.label}</Text>
              <Text variant="caption" color="textMuted">{d.school ? `${d.school} · ` : ''}{when(d)}</Text>
            </View>
            <Text variant="caption" color={urgent ? 'danger' : 'textMuted'}>{soon(d)}</Text>
          </View>
        );
      })}
    </Card>
  );
}
