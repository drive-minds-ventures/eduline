import { router } from 'expo-router';
import { useCallback, useState } from 'react';
import { ActivityIndicator, Pressable, StyleSheet, View } from 'react-native';

import { UpdateBanner } from '@/features/appUpdate/UpdateBanner';
import { relationLabel } from '@/features/guardian/api';
import { ActionBanner, ChildSummary, NoChildren } from '@/features/guardian/components';
import { useGuardianTodo } from '@/features/guardian/todo';
import { useFeed } from '@/features/news/api';
import { ArticleRow } from '@/features/news/components';
import { useSession } from '@/state/session';
import { palette } from '@/theme';
import { Card, Logo, Screen, Tag, Text } from '@/ui';
import { metaFor } from '@/lib/known';

/**
 * Parent home (Module 2, no artboard yet): a greeting, each linked child with where their application is
 * (tap → Явц tab), then the latest posts (parents see what their children see). Read-only.
 */
export default function GuardianHomeScreen() {
  const guardian = useSession((s) => s.guardian);
  const reloadGuardian = useSession((s) => s.reloadGuardian);
  const feed = useFeed('', 3);
  const pending = useGuardianTodo((s) => s.pending);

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
      <Logo />
      <UpdateBanner />

      <View style={styles.hero}>
        <Tag label={relation ? `${relation} · Эцэг эхийн хэсэг` : 'Эцэг эхийн хэсэг'} tone="onPrimary" />
        <Text variant="h1" color={palette.white}>
          Сайн байна уу
        </Text>
        <Text variant="body" color="onPrimaryMuted">
          Хүүхдийнхээ явц, Eduline-ийн мэдээ, зарлалыг эндээс харна.
        </Text>
      </View>

      <ActionBanner items={pending} />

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
  hero: { backgroundColor: palette.navy, borderRadius: 24, padding: 20, gap: 8 },
  sectionHead: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' },
});

// A crash here shows "try again" instead of a blank screen (features/appUpdate/ScreenError).
export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';
