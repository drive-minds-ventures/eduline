import { router } from 'expo-router';
import { Bell } from 'lucide-react-native';
import { useCallback, useState } from 'react';
import { ActivityIndicator, Pressable, StyleSheet, View } from 'react-native';

import { UpdateBanner } from '@/features/appUpdate/UpdateBanner';
import { relationLabel } from '@/features/guardian/api';
import { ActionBanner, ChildSummary, NoChildren } from '@/features/guardian/components';
import { AllClear } from '@/features/guardian/glance';
import { useGuardianTodo } from '@/features/guardian/todo';
import { useFeed } from '@/features/news/api';
import { useNotifications } from '@/features/notifications/notifications';
import { ArticleRow } from '@/features/news/components';
import { useSession } from '@/state/session';
import { palette } from '@/theme';
import { Card, IconButton, Logo, Screen, Text } from '@/ui';
import { metaFor } from '@/lib/known';

const WEEKDAYS = ['Ням', 'Даваа', 'Мягмар', 'Лхагва', 'Пүрэв', 'Баасан', 'Бямба'];
/** "12-р сарын 20, Ням гараг" */
function todayLabel(d = new Date()) {
  return `${d.getMonth() + 1}-р сарын ${d.getDate()}, ${WEEKDAYS[d.getDay()]} гараг`;
}

/**
 * Parent home (Module 2, no artboard yet), in the order a parent asks: anything waiting for me (a contract to
 * co-sign, or a calm "nothing"), how each child is doing at a glance (next class, attendance, step; tap → Явц),
 * then the latest posts (parents see what their children see). Read-only.
 */
export default function GuardianHomeScreen() {
  const guardian = useSession((s) => s.guardian);
  const reloadGuardian = useSession((s) => s.reloadGuardian);
  const feed = useFeed('', 3);
  const pending = useGuardianTodo((s) => s.pending);
  const unread = useNotifications((s) => s.unread);

  // Pull to refresh: the children list, each child's status (via `tick`) and the posts.
  const [tick, setTick] = useState(0);
  const [refreshing, setRefreshing] = useState(false);
  const { reload: reloadFeed } = feed;
  const refresh = useCallback(async () => {
    setRefreshing(true);
    setTick((t) => t + 1);
    reloadFeed();
    await reloadGuardian();
    const kids = useSession.getState().guardian?.children;
    if (kids) await useGuardianTodo.getState().load(kids);
    setRefreshing(false);
  }, [reloadFeed, reloadGuardian]);

  if (!guardian) return null;
  const children = guardian.children;
  const relation = children[0] ? metaFor(relationLabel, children[0].relation, relationLabel.other) : undefined;

  return (
    <Screen inTabs onRefresh={refresh} refreshing={refreshing}>
      <View style={styles.header}>
        <Logo />
        <IconButton
          icon={Bell}
          accessibilityLabel={unread ? `Мэдэгдэл, ${unread} уншаагүй` : 'Мэдэгдэл'}
          dot={unread > 0}
          onPress={() => router.push('/notifications')}
        />
      </View>
      <UpdateBanner />

      <View style={{ gap: 2 }}>
        <Text variant="caption" color="textMuted">
          {todayLabel()}
        </Text>
        <Text variant="h2" color="primary">
          Сайн байна уу{relation ? `, ${relation}` : ''}
        </Text>
      </View>

      {pending.length > 0 ? <ActionBanner items={pending} /> : children.length > 0 && <AllClear />}

      <View style={{ gap: 10 }}>
        <Text variant="kicker" color="textMuted">
          {children.length > 1 ? 'Таны хүүхдүүд' : 'Таны хүүхэд'}
        </Text>
        {children.length === 0 ? (
          <NoChildren />
        ) : (
          children.map((c) => (
            <ChildSummary key={c.studentId} child={c} tick={tick} onPress={() => router.navigate({ pathname: '/guardian/progress', params: { child: c.studentId } })} />
          ))
        )}
      </View>

      <View style={{ gap: 10 }}>
        <View style={styles.sectionHead}>
          <Text variant="kicker" color="textMuted">
            Мэдээ, зарлал
          </Text>
          <Pressable accessibilityRole="link" onPress={() => router.navigate('/guardian/content')} hitSlop={8}>
            <Text variant="captionStrong" color="link">
              Бүгдийг харах
            </Text>
          </Pressable>
        </View>
        {feed.loading ? (
          <ActivityIndicator color={palette.navy} />
        ) : feed.items.length === 0 ? (
          <Card variant="dashed">
            <Text variant="caption" color="textMuted">
              {feed.error ?? 'Одоогоор нийтлэл алга.'}
            </Text>
          </Card>
        ) : (
          <Card padding={0} style={{ paddingHorizontal: 16, paddingVertical: 4 }}>
            {feed.items.map((p, i) => (
              <ArticleRow
                key={p.id}
                post={p}
                divider={i < feed.items.length - 1}
                onPress={() => router.push({ pathname: '/news/[id]', params: { id: p.id } })}
              />
            ))}
          </Card>
        )}
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  header: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' },
  sectionHead: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' },
});

// A crash here shows "try again" instead of a blank screen (features/appUpdate/ScreenError).
export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';
