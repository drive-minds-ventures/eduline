import { router } from 'expo-router';
import { useState } from 'react';
import { ActivityIndicator, ScrollView, StyleSheet, View } from 'react-native';

import { palette, screen } from '@/theme';
import { Button, Card, Chip, Screen, ScreenHeader, Tag, Text } from '@/ui';

import { useFeed, type PostKind } from './api';
import { AnnouncementBanner, ArticleRow, Cover, formatDate, kindFilters, postMeta } from './components';

const open = (id: string) => router.push({ pathname: '/news/[id]', params: { id } });

/**
 * M40 — Мэдээ, зарлал: newest announcement on top, kind chips, featured card, then the rest as rows.
 * A pushed screen for students (with back), a tab for parents (`inTabs`, no back).
 */
export function NewsFeedScreen({ onBack, inTabs }: { onBack?: () => void; inTabs?: boolean }) {
  const [kind, setKind] = useState<PostKind | ''>('');
  const { items, loading, error, refreshing, reload } = useFeed(kind);

  // The banner is the newest announcement ("news"), shown under Бүгд only; the rest follow by date.
  const banner = kind === '' ? items.find((p) => p.kind === 'news') : undefined;
  const rest = items.filter((p) => p !== banner);
  // The featured card is for a post with a picture; without one, an empty grey box says nothing, so all are rows.
  const featured = rest[0]?.coverUrl ? rest[0] : undefined;
  const rows = featured ? rest.slice(1) : rest;

  return (
    <Screen header={<ScreenHeader title="Мэдээ, зарлал" onBack={onBack} />} inTabs={inTabs} onRefresh={reload} refreshing={refreshing}>
      {banner && <AnnouncementBanner post={banner} onPress={() => open(banner.id)} />}

      <ScrollView
        horizontal
        showsHorizontalScrollIndicator={false}
        style={{ marginHorizontal: -screen.paddingX }}
        contentContainerStyle={styles.chips}>
        {kindFilters.map((f) => (
          <Chip key={f.label} label={f.label} variant="solid" selected={kind === f.value} onPress={() => setKind(f.value)} />
        ))}
      </ScrollView>

      {loading ? (
        <View style={styles.center}>
          <ActivityIndicator color={palette.navy} />
        </View>
      ) : error && !items.length ? (
        <Card style={{ gap: 12 }}>
          <Text variant="body" color={palette.redDeep}>
            {error}
          </Text>
          <Button label="Дахин ачаалах" variant="outline" size="sm" onPress={reload} />
        </Card>
      ) : !rest.length && !banner ? (
        <Card variant="dashed" style={{ gap: 6 }}>
          <Text variant="bodyStrong" color="primary">
            Одоогоор нийтлэл алга
          </Text>
          <Text variant="caption" color="textMuted">
            Шинэ мэдээ, зарлал гармагц энд харагдана.
          </Text>
        </Card>
      ) : (
        <>
          {featured && (
            <Card padding={0} onPress={() => open(featured.id)} accessibilityLabel={featured.title} style={{ overflow: 'hidden' }}>
              <Cover post={featured} height={150} />
              <View style={styles.featuredText}>
                <Tag label={postMeta(featured.kind).label} tone={postMeta(featured.kind).tone} />
                <Text variant="title" color="primary" style={{ fontSize: 17, lineHeight: 22 }}>
                  {featured.title}
                </Text>
                <Text variant="caption" color="textMuted">
                  Eduline · {formatDate(featured.publishedAt)}
                </Text>
              </View>
            </Card>
          )}
          {rows.length > 0 && (
            <View>
              {rows.map((p, i) => (
                <ArticleRow key={p.id} post={p} onPress={() => open(p.id)} divider={i < rows.length - 1} />
              ))}
            </View>
          )}
        </>
      )}
    </Screen>
  );
}

const styles = StyleSheet.create({
  chips: { paddingHorizontal: screen.paddingX, gap: 8 },
  center: { paddingVertical: 40, alignItems: 'center' },
  featuredText: { padding: 14, gap: 6 },
});
