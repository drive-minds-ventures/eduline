import { useFocusEffect } from 'expo-router';
import { Bell, BellOff, CheckCheck, Megaphone, MessageCircle, Route, type LucideIcon } from 'lucide-react-native';
import { useCallback, useMemo, useState } from 'react';
import { ActivityIndicator, Linking, Pressable, StyleSheet, View } from 'react-native';

import { goBack } from '@/features/navigation';
import { openNotification, useNotifications, usePushOff, type Notification } from '@/features/notifications/notifications';
import { useSession } from '@/state/session';
import { colors, palette, radius } from '@/theme';
import { Button, Dot, IconTile, Mascot, Screen, ScreenHeader, SegmentedControl, Text } from '@/ui';

type Filter = 'all' | 'unread';

const SOURCE: Record<Notification['source'], { icon: LucideIcon; bg: string; fg: string; label: string }> = {
  admin: { icon: Megaphone, bg: palette.amberSoft, fg: palette.amberText, label: 'Eduline' },
  chat: { icon: MessageCircle, bg: palette.blueSoft, fg: palette.navy, label: 'Зөвлөх' },
  bitrix: { icon: Route, bg: palette.greenSoft, fg: palette.greenText, label: 'Миний аялал' },
  app: { icon: Bell, bg: palette.divider, fg: palette.slate, label: 'Eduline' },
};

const MONTHS = ['1-р сар', '2-р сар', '3-р сар', '4-р сар', '5-р сар', '6-р сар', '7-р сар', '8-р сар', '9-р сар', '10-р сар', '11-р сар', '12-р сар'];

function dayLabel(d: Date, now: Date) {
  const start = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  const days = Math.round((start(now) - start(d)) / 864e5);
  if (days <= 0) return 'Өнөөдөр';
  if (days === 1) return 'Өчигдөр';
  const label = `${MONTHS[d.getMonth()]} ${d.getDate()}`;
  return d.getFullYear() === now.getFullYear() ? label : `${d.getFullYear()} оны ${label}`;
}

const time = (d: Date) => `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;

/**
 * Мэдэгдэл (M39): everything sent to the student, newest first, by day: staff announcements, consultant messages.
 * Tapping one marks it read and opens what it points at. Backend: modules/notifications.
 */
export default function NotificationsScreen() {
  const user = useSession((s) => s.user);
  const guardian = useSession((s) => s.guardian);
  // A parent has an inbox too (a contract to co-sign, new posts).
  const userId = user?.account ? user.id : guardian?.id ?? null;
  const [filter, setFilter] = useState<Filter>('all');
  const { items, unread, loading, error, nextCursor, load, loadMore, markAllRead } = useNotifications();
  const mine = useNotifications((s) => s.userId === userId);
  const pushOff = usePushOff((s) => s.off);

  useFocusEffect(
    useCallback(() => {
      if (userId) load(userId);
    }, [userId, load]),
  );

  const days = useMemo(() => {
    const now = new Date();
    const out: { label: string; items: Notification[] }[] = [];
    for (const n of items) {
      if (filter === 'unread' && n.read) continue;
      const label = dayLabel(new Date(n.createdAt), now);
      const last = out[out.length - 1];
      if (last?.label === label) last.items.push(n);
      else out.push({ label, items: [n] });
    }
    return out;
  }, [items, filter]);

  if (!userId) return null;

  const header = (
    <ScreenHeader
      title="Мэдэгдэл"
      onBack={() => goBack(guardian ? '/guardian' : '/')}
      right={
        unread > 0 ? (
          <Pressable accessibilityRole="button" accessibilityLabel="Бүгдийг уншсан болгох" onPress={markAllRead} hitSlop={10} style={styles.readAll}>
            <CheckCheck size={18} color={colors.primary} />
          </Pressable>
        ) : undefined
      }
    />
  );

  const first = mine && items.length === 0 && loading;
  const failed = error && items.length === 0;

  return (
    <Screen header={header} gap={18} onRefresh={userId ? () => load(userId) : undefined} refreshing={loading && items.length > 0}>
      <SegmentedControl<Filter>
        options={[
          { value: 'all', label: 'Бүгд' },
          { value: 'unread', label: unread ? `Уншаагүй · ${unread}` : 'Уншаагүй' },
        ]}
        value={filter}
        onChange={setFilter}
        accessibilityLabel="Мэдэгдлийг шүүх"
      />

      {pushOff && (
        <View style={[styles.card, styles.pushOff]}>
          <IconTile icon={BellOff} bg={palette.amberSoft} fg={palette.amberText} size={40} />
          <View style={{ flex: 1, gap: 8 }}>
            <Text variant="body" color="textMuted">
              Утасны мэдэгдэл унтраалттай байна. Зөвлөхийн мессежийг цаг алдалгүй авахын тулд тохиргооноос асаана уу.
            </Text>
            <Button label="Тохиргоо нээх" variant="outline" inline onPress={() => Linking.openSettings()} />
          </View>
        </View>
      )}

      {first && <ActivityIndicator color={colors.primary} style={{ paddingTop: 40 }} />}

      {failed && (
        <View style={styles.empty}>
          <Text variant="bodyLg" color="textMuted" align="center">
            Мэдэгдлийг ачаалж чадсангүй.
          </Text>
          <Button label="Дахин оролдох" variant="outline" inline onPress={() => userId && load(userId)} />
        </View>
      )}

      {!first && !failed && days.length === 0 && (
        <View style={styles.empty}>
          <Mascot group={user?.group} height={130} />
          <Text variant="h3" align="center">
            {filter === 'unread' ? 'Бүгдийг уншсан байна' : 'Мэдэгдэл алга'}
          </Text>
          <Text variant="body" color="textMuted" align="center" style={{ maxWidth: 280 }}>
            Зөвлөхийн мессеж, Eduline-ийн мэдээлэл энд ирнэ.
          </Text>
        </View>
      )}

      {days.map((day) => (
        <View key={day.label} style={{ gap: 8 }}>
          <Text variant="label" color="textMuted">
            {day.label}
          </Text>
          <View style={styles.card}>
            {day.items.map((n, i) => (
              <Row key={n.id} n={n} divider={i < day.items.length - 1} />
            ))}
          </View>
        </View>
      ))}

      {!!nextCursor && filter === 'all' && items.length > 0 && (
        <Button label="Цааш үзэх" variant="ghost" inline loading={loading} onPress={loadMore} />
      )}
    </Screen>
  );
}

function Row({ n, divider }: { n: Notification; divider: boolean }) {
  const s = SOURCE[n.source] ?? SOURCE.app;
  const at = new Date(n.createdAt);
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`${n.read ? '' : 'Уншаагүй. '}${n.title}. ${n.body}`}
      onPress={() => openNotification(n)}
      style={({ pressed }) => [styles.row, divider && styles.divider, !n.read && styles.unread, pressed && { opacity: 0.7 }]}>
      <IconTile icon={s.icon} bg={s.bg} fg={s.fg} size={40} />
      <View style={{ flex: 1, gap: 2 }}>
        <View style={styles.meta}>
          <Text variant="small" color="textMuted" style={{ flex: 1 }}>
            {s.label} · {time(at)}
          </Text>
          {!n.read && <Dot color={palette.red} size={8} />}
        </View>
        <Text variant={n.read ? 'bodyStrong' : 'bodyBold'} color="heading" numberOfLines={2}>
          {n.title}
        </Text>
        {!!n.body && (
          <Text variant="body" color="textMuted" numberOfLines={3}>
            {n.body}
          </Text>
        )}
      </View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  readAll: { width: 40, height: 40, borderRadius: radius.lg, alignItems: 'center', justifyContent: 'center', backgroundColor: colors.surface, borderWidth: 1, borderColor: colors.border },
  empty: { alignItems: 'center', gap: 12, paddingTop: 32 },
  card: { backgroundColor: colors.surface, borderRadius: radius.card, borderWidth: 1, borderColor: colors.border, overflow: 'hidden' },
  row: { flexDirection: 'row', gap: 12, padding: 14 },
  divider: { borderBottomWidth: 1, borderBottomColor: colors.divider },
  unread: { backgroundColor: palette.greenWash },
  pushOff: { flexDirection: 'row', gap: 12, padding: 14, alignItems: 'flex-start' },
  meta: { flexDirection: 'row', alignItems: 'center', gap: 8 },
});
