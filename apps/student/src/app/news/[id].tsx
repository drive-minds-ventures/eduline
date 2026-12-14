import { router, useLocalSearchParams } from "expo-router";
import { ArrowLeft, GraduationCap, Share2 } from "lucide-react-native";
import { ActivityIndicator, Share, StyleSheet, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";

import { goBack } from "@/features/navigation";
import { usePost } from "@/features/news/api";
import {
  Cover,
  formatDate,
  kindMeta,
  readMinutes,
} from "@/features/news/components";
import { markdownText, MarkdownBody } from "@/features/news/Markdown";
import { useSession } from "@/state/session";
import { palette } from "@/theme";
import {
  Button,
  Card,
  IconButton,
  IconTile,
  Screen,
  ScreenHeader,
  Tag,
  Text,
} from "@/ui";

/** M41 — Нийтлэл: cover, kind, title, byline with reading time, markdown body, link to the schools. */
export default function ArticleScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const { data: post, loading, error, reload } = usePost(id);
  const insets = useSafeAreaInsets();
  // Parents have no schools tab: the link to it is for students.
  const isStudent = useSession((s) => !!s.user);
  const back = () => goBack("/news");

  if (!post) {
    return (
      <Screen header={<ScreenHeader title="Нийтлэл" onBack={back} />}>
        {loading ? (
          <View style={styles.center}>
            <ActivityIndicator color={palette.navy} />
          </View>
        ) : (
          <Card style={{ gap: 12 }}>
            <Text variant="body" color={palette.redDeep}>
              {error ?? "Энэ нийтлэл олдсонгүй."}
            </Text>
            <Button
              label="Дахин ачаалах"
              variant="outline"
              size="sm"
              onPress={reload}
            />
          </Card>
        )}
      </Screen>
    );
  }

  const m = kindMeta[post.kind];
  const share = () =>
    Share.share({
      message: post.summary ? `${post.title}\n\n${post.summary}` : post.title,
    }).catch(() => {});

  return (
    <Screen safeTop={false} padding="none" gap={0} background={palette.white}>
      <View>
        <Cover post={post} height={220} label="Нийтлэлийн зураг" />
        <View style={[styles.heroButtons, { top: insets.top + 12 }]}>
          <IconButton
            icon={ArrowLeft}
            accessibilityLabel="Буцах"
            onPress={back}
          />
          <IconButton
            icon={Share2}
            accessibilityLabel="Хуваалцах"
            onPress={share}
          />
        </View>
      </View>

      <View style={styles.article}>
        <Tag label={m.label} tone={m.tone} />
        <Text variant="h2" style={{ fontSize: 23, lineHeight: 29 }}>
          {post.title}
        </Text>
        <View style={styles.byline}>
          <IconTile
            icon={GraduationCap}
            size={28}
            radius={8}
            bg={palette.navy}
            fg={palette.white}
            iconSize={16}
          />
          <Text variant="caption" color="textMuted">
            Eduline · {formatDate(post.publishedAt, true)} ·{" "}
            {readMinutes(`${post.summary} ${markdownText(post.body)}`)} мин
          </Text>
        </View>

        {post.summary ? (
          <Text variant="bodyLg" color={palette.inkSoft}>
            {post.summary}
          </Text>
        ) : null}
        <MarkdownBody markdown={post.body} files={post.files} />

        {isStudent && (
          <Card
            variant="soft"
            padding={14}
            onPress={() => router.navigate("/choose")}
            accessibilityLabel="Сургуулиуд"
          >
            <View style={styles.cta}>
              <IconTile
                icon={GraduationCap}
                size={48}
                radius={14}
                bg={palette.white}
                fg={palette.navy}
                iconSize={22}
              />
              <View style={{ flex: 1, gap: 2 }}>
                <Text variant="title" color="primary">
                  Сургуулиуд
                </Text>
                <Text variant="caption" color="textMuted">
                  Таны түвшинд тохирохыг харах ›
                </Text>
              </View>
            </View>
          </Card>
        )}
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  center: { paddingVertical: 40, alignItems: "center" },
  heroButtons: {
    position: "absolute",
    left: 16,
    right: 16,
    flexDirection: "row",
    justifyContent: "space-between",
  },
  article: {
    paddingHorizontal: 22,
    paddingTop: 20,
    paddingBottom: 40,
    gap: 14,
  },
  byline: { flexDirection: "row", alignItems: "center", gap: 10 },
  cta: { flexDirection: "row", alignItems: "center", gap: 12 },
});
