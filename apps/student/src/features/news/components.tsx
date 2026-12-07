import type { FeedItem } from '@eduline/api';
import { Image } from 'expo-image';
import { BookOpen, Megaphone, Newspaper, Smartphone, type LucideIcon } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';

import { palette } from '@/theme';
import { IconTile, ImagePlaceholder, Text, type TagTone } from '@/ui';

import type { PostKind } from './api';

/** How each post kind looks: chip label, tag tone, placeholder tile. */
export const kindMeta: Record<PostKind, { label: string; tone: TagTone; icon: LucideIcon; bg: string; fg: string; text: string }> = {
  news: { label: 'Мэдээ', tone: 'info', icon: Newspaper, bg: palette.blueSoft, fg: palette.blueMuted, text: palette.navy },
  blog: { label: 'Блог', tone: 'success', icon: BookOpen, bg: palette.greenSoft, fg: palette.greenText, text: palette.greenText },
  kt: { label: 'KT', tone: 'purple', icon: Smartphone, bg: palette.purpleSoft, fg: palette.purple, text: palette.purple },
};

export const kindFilters: { value: PostKind | ''; label: string }[] = [
  { value: '', label: 'Бүгд' },
  { value: 'news', label: kindMeta.news.label },
  { value: 'blog', label: kindMeta.blog.label },
  { value: 'kt', label: kindMeta.kt.label },
];

const pad = (n: number) => String(n).padStart(2, '0');

/** "11.03" in lists, "2026.11.03" on the article. */
export function formatDate(iso: string, withYear = false) {
  const d = new Date(iso);
  const md = `${pad(d.getMonth() + 1)}.${pad(d.getDate())}`;
  return withYear ? `${d.getFullYear()}.${md}` : md;
}

/** Reading time at ~200 words a minute, at least 1. */
export function readMinutes(text: string) {
  return Math.max(1, Math.round(text.trim().split(/\s+/).filter(Boolean).length / 200));
}

/**
 * The post's cover, or the placeholder while there is none. Links are short-lived and change on every
 * fetch, so the cache is keyed on the storage key.
 */
export function Cover({ post, height, width, radius = 0, label }: {
  post: { coverKey: string | null; coverUrl: string | null };
  height: number;
  width?: number;
  radius?: number;
  label?: string;
}) {
  if (!post.coverUrl) {
    return width ? null : <ImagePlaceholder height={height} radius={radius} label={label} />;
  }
  return (
    <Image
      source={{ uri: post.coverUrl, cacheKey: post.coverKey ?? undefined }}
      style={{ height, width: width ?? '100%', borderRadius: radius, backgroundColor: palette.blueSoft }}
      contentFit="cover"
      transition={150}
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
      <IconTile icon={Megaphone} size={48} radius={14} bg={palette.green} fg={palette.navy} iconSize={24} />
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
  const m = kindMeta[post.kind];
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

/* ───────────── Article body: a small markdown subset ───────────── */

type Block =
  | { type: 'h'; level: 1 | 2; text: string }
  | { type: 'p'; text: string }
  | { type: 'ol'; items: string[] }
  | { type: 'ul'; items: string[] };

/** Headings (#, ##, ###), numbered and bulleted lists, paragraphs. Inline marks (**, _, `, links) are dropped. */
export function parseMarkdown(md: string): Block[] {
  const inline = (s: string) =>
    s
      .replace(/!\[[^\]]*\]\([^)]*\)/g, '')
      .replace(/\[([^\]]+)\]\([^)]*\)/g, '$1')
      .replace(/(\*\*|__|\*|_|`)(.+?)\1/g, '$2')
      .trim();
  const blocks: Block[] = [];
  let para: string[] = [];
  const flush = () => {
    if (para.length) blocks.push({ type: 'p', text: inline(para.join(' ')) });
    para = [];
  };
  for (const raw of md.replace(/\r\n/g, '\n').split('\n')) {
    const line = raw.trim();
    let m: RegExpMatchArray | null;
    if (!line) {
      flush();
    } else if ((m = line.match(/^(#{1,6})\s+(.*)$/))) {
      flush();
      blocks.push({ type: 'h', level: m[1].length === 1 ? 1 : 2, text: inline(m[2]) });
    } else if ((m = line.match(/^\d+[.)]\s+(.*)$/)) || (m = line.match(/^[-*+]\s+(.*)$/))) {
      flush();
      const type = /^\d/.test(line) ? 'ol' : 'ul';
      const last = blocks[blocks.length - 1];
      if (last && last.type === type) last.items.push(inline(m[1]));
      else blocks.push({ type, items: [inline(m[1])] });
    } else {
      para.push(line);
    }
  }
  flush();
  return blocks.filter((b) => (b.type === 'p' || b.type === 'h' ? b.text : b.items.length));
}

export function ArticleBody({ markdown }: { markdown: string }) {
  return (
    <View style={{ gap: 14 }}>
      {parseMarkdown(markdown).map((b, i) => {
        switch (b.type) {
          case 'h':
            return (
              <Text key={i} variant={b.level === 1 ? 'h3' : 'h4'}>
                {b.text}
              </Text>
            );
          case 'p':
            return (
              <Text key={i} variant="bodyLg" color={palette.inkSoft}>
                {b.text}
              </Text>
            );
          case 'ol':
          case 'ul':
            return (
              <View key={i} style={{ gap: 10 }}>
                {b.items.map((item, j) => (
                  <View key={j} style={styles.li}>
                    {b.type === 'ol' ? (
                      <View style={styles.num}>
                        <Text variant="smallStrong" color="primary" style={{ fontSize: 13 }}>
                          {j + 1}
                        </Text>
                      </View>
                    ) : (
                      <View style={styles.bullet} />
                    )}
                    <Text variant="bodyLg" color={palette.inkSoft} style={{ flex: 1 }}>
                      {item}
                    </Text>
                  </View>
                ))}
              </View>
            );
        }
      })}
    </View>
  );
}

const styles = StyleSheet.create({
  banner: { backgroundColor: palette.navy, borderRadius: 18, padding: 16, flexDirection: 'row', gap: 12, alignItems: 'center' },
  row: { flexDirection: 'row', gap: 12, alignItems: 'center', paddingVertical: 12 },
  rowDivider: { borderBottomWidth: 1, borderBottomColor: palette.line },
  li: { flexDirection: 'row', gap: 10, alignItems: 'flex-start' },
  num: { width: 24, height: 24, borderRadius: 12, backgroundColor: palette.green, alignItems: 'center', justifyContent: 'center', marginTop: 0 },
  bullet: { width: 8, height: 8, borderRadius: 4, backgroundColor: palette.green, marginTop: 8, marginHorizontal: 8 },
});
