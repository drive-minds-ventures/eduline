import type { FeedItem } from '@eduline/api';
import { Image } from 'expo-image';
import { useState } from 'react';
import { BookOpen, Megaphone, Newspaper, Smartphone, type LucideIcon } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';

import { palette } from '@/theme';
import { IconTile, ImagePlaceholder, Text, type TagTone } from '@/ui';

import type { PostKind } from './api';
import { metaFor } from '@/lib/known';

/** How each post kind looks: chip label, tag tone, placeholder tile. */
export const kindMeta: Record<PostKind, { label: string; tone: TagTone; icon: LucideIcon; bg: string; fg: string; text: string }> = {
  news: { label: 'Мэдээ', tone: 'info', icon: Newspaper, bg: palette.blueSoft, fg: palette.blueMuted, text: palette.navy },
  blog: { label: 'Блог', tone: 'success', icon: BookOpen, bg: palette.greenSoft, fg: palette.greenText, text: palette.greenText },
  kt: { label: 'KT', tone: 'purple', icon: Smartphone, bg: palette.purpleSoft, fg: palette.purple, text: palette.purple },
};

/** A post's look. A kind this build doesn't know (the server may add one later) looks like news. */
export const postMeta = (kind: string) => metaFor(kindMeta, kind, kindMeta.news);

export const kindFilters: { value: PostKind | ''; label: string }[] = [
  { value: '', label: 'Бүгд' },
  { value: 'news', label: kindMeta.news.label },
  { value: 'blog', label: kindMeta.blog.label },
  { value: 'kt', label: kindMeta.kt.label },
];

const pad = (n: number) => String(n).padStart(2, '0');

/** "Өнөөдөр", "Өчигдөр" or "3 өдрийн өмнө" for the last week; then "11.03" in lists, "2026.11.03" on the article. */
export function formatDate(iso: string, withYear = false) {
  const d = new Date(iso);
  const day = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  const ago = Math.round((day(new Date()) - day(d)) / 86_400_000);
  if (ago === 0) return 'Өнөөдөр';
  if (ago === 1) return 'Өчигдөр';
  if (ago > 1 && ago < 7) return `${ago} өдрийн өмнө`;
  const md = `${pad(d.getMonth() + 1)}.${pad(d.getDate())}`;
  return withYear ? `${d.getFullYear()}.${md}` : md;
}

/** Reading time at ~200 words a minute, at least 1. */
export function readMinutes(text: string) {
  return Math.max(1, Math.round(text.trim().split(/\s+/).filter(Boolean).length / 200));
}

/**
 * The post's cover, or the placeholder while there is none. Links are short-lived and change on every
 * fetch, so the cache is keyed on the storage key. A thumbnail (width given) is cropped to its box; a full-width
 * cover keeps the picture's own shape (a 3:1 banner isn't cut off), between 5:4 and 3.2:1. height is the
 * placeholder's, and the cover's until the picture has loaded.
 */
export function Cover({ post, height, width, radius = 0, label }: {
  post: { coverKey: string | null; coverUrl: string | null };
  height: number;
  width?: number;
  radius?: number;
  label?: string;
}) {
  const [ratio, setRatio] = useState<number | null>(null);
  if (!post.coverUrl) {
    return width ? null : <ImagePlaceholder height={height} radius={radius} label={label} />;
  }
  const box = width ? { height, width } : ratio ? { width: '100%' as const, aspectRatio: ratio } : { height, width: '100%' as const };
  return (
    <Image
      source={{ uri: post.coverUrl, cacheKey: post.coverKey ?? undefined }}
      style={[box, { borderRadius: radius, backgroundColor: palette.blueSoft }]}
      contentFit="cover"
      transition={150}
      onLoad={(e) => {
        if (!width && e.source.width && e.source.height) setRatio(Math.min(3.2, Math.max(1.25, e.source.width / e.source.height)));
      }}
      accessibilityIgnoresInvertColors
    />
  );
}

/** Navy announcement banner on top of M40 (the newest "news" post). */
export function AnnouncementBanner({ post, onPress }: { post: FeedItem; onPress: () => void }) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={post.title}
      onPress={onPress}
      style={({ pressed }) => [styles.banner, pressed && { opacity: 0.85 }]}>
      <IconTile icon={Megaphone} size={48} radius={14} bg={palette.lime} fg={palette.navy} iconSize={24} />
      <View style={{ flex: 1, gap: 3 }}>
        <Text variant="kicker" color={palette.greenOnNavy}>
          ЗАРЛАЛ
        </Text>
        <Text variant="bodyLgStrong" color={palette.white} style={{ fontFamily: 'Inter_700Bold' }} numberOfLines={2}>
          {post.title}
        </Text>
        <Text variant="small" color={palette.onNavyMuted} numberOfLines={1}>
          {post.summary || formatDate(post.publishedAt, true)}
        </Text>
      </View>
    </Pressable>
  );
}

/** One line of the M40 list: placeholder tile, kind, title, date. */
export function ArticleRow({ post, onPress, divider = true }: { post: FeedItem; onPress: () => void; divider?: boolean }) {
  const m = postMeta(post.kind);
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={post.title}
      onPress={onPress}
      style={({ pressed }) => [styles.row, divider && styles.rowDivider, pressed && { opacity: 0.7 }]}>
      {post.coverUrl ? (
        <Cover post={post} height={64} width={76} radius={12} />
      ) : (
        <IconTile icon={m.icon} size={64} radius={12} bg={m.bg} fg={m.fg} iconSize={22} />
      )}
      <View style={{ flex: 1, gap: 4 }}>
        <Text variant="smallStrong" color={m.text}>
          {m.label}
        </Text>
        <Text variant="bodyBold" color="primary" numberOfLines={2}>
          {post.title}
        </Text>
        <Text variant="small" color="textMuted">
          {formatDate(post.publishedAt)}
        </Text>
      </View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  banner: { backgroundColor: palette.navy, borderRadius: 18, padding: 16, flexDirection: 'row', gap: 12, alignItems: 'center' },
  row: { flexDirection: 'row', gap: 12, alignItems: 'center', paddingVertical: 12 },
  rowDivider: { borderBottomWidth: 1, borderBottomColor: palette.line },
});
