import { router } from 'expo-router';
import { ArrowLeft, Check, Clock, FileText, Info, MessageSquare, Package, Trash2, Upload } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, Pressable, StyleSheet, View } from 'react-native';

import { fmtSize, openFile, pickAndUpload, removeFile, useDocumentBox, useDocumentBoxOnFocus, type DocumentLine } from '@/features/documents/box';
import { prettyStage } from '@/features/application/status';
import { goBack } from '@/features/navigation';
import { useSession } from '@/state/session';
import { palette, radius } from '@/theme';
import { Button, Card, Icon, IconButton, ProgressBar, Screen, Tag, Text } from '@/ui';

/**
 * Бичиг баримтын хайрцаг — the documents the student's current stage needs. The list is the checklist the
 * consultant keeps in Bitrix24, so it changes as the student moves on; a line turns green when the
 * consultant accepts the document. Backend: modules/documents.
 */
export default function DocumentBoxScreen() {
  const user = useSession((s) => s.user);
  const { refresh, refreshing } = useDocumentBoxOnFocus(user);
  const data = useDocumentBox((s) => s.data);
  const error = useDocumentBox((s) => s.error);
  const loading = useDocumentBox((s) => s.loading);

  if (!user) return null;

  const lines = data?.groups.flatMap((g) => g.items) ?? [];
  const done = lines.filter((l) => l.received || l.files.length > 0).length;

  return (
    <Screen
      gap={16}
      onRefresh={refresh}
      refreshing={refreshing}
      header={
        <View style={styles.header}>
          <IconButton icon={ArrowLeft} accessibilityLabel="Буцах" onPress={() => goBack('/')} />
          <View style={{ flex: 1 }}>
            <Text variant="kicker" color="primary">
              Бичиг баримт
            </Text>
            <Text variant="h3">Бүрдүүлэх материал</Text>
          </View>
        </View>
      }>
      {!data && loading && <ActivityIndicator color={palette.navy} style={{ marginTop: 40 }} />}
      {!data && error && <Empty title="Ачаалж чадсангүй" body="Доош татаж дахин оролдоно уу." />}

      {data && lines.length === 0 && (
        <Empty
          title="Одоогоор бүрдүүлэх зүйл алга"
          body={
            data.linked
              ? 'Зөвлөх тань бичиг баримтын жагсаалт гаргамагц энд харагдана.'
              : 'Бүртгэл тань зөвлөхөд очмогц шаардлагатай бичиг баримт энд гарна.'
          }
          action
        />
      )}

      {data && lines.length > 0 && (
        <>
          <Card style={{ gap: 10 }}>
            <Text variant="bodyBold" color="primary">
              {lines.length}-аас {done} нь илгээгдсэн
            </Text>
            <ProgressBar value={done / lines.length} height={8} />
          </Card>

          {data.groups.map((g) => (
            <View key={g.id} style={{ gap: 8 }}>
              <View style={styles.between}>
                <Text variant="h4">{g.title}</Text>
                <Text variant="caption" color="textMuted">
                  {prettyStage(g.stage)}
                </Text>
              </View>
              <Card padding={0} style={{ overflow: 'hidden' }}>
                {g.items.map((l, i) => (
                  <Line key={l.id} line={l} divider={i < g.items.length - 1} />
                ))}
              </Card>
            </View>
          ))}

          <View style={styles.note}>
            <Icon icon={Info} size={18} color="textMuted" />
            <Text variant="caption" color="textMuted" style={{ flex: 1, lineHeight: 19 }}>
              PDF эсвэл зураг, 10MB хүртэл. Зөвлөх тань шалгаад хүлээн авбал ногоон болно. Эх хувиар шаардсан баримтаа
              оффис дээр авчирна уу.
            </Text>
          </View>
        </>
      )}
    </Screen>
  );
}

function Empty({ title, body, action }: { title: string; body: string; action?: boolean }) {
  return (
    <Card style={{ gap: 12, alignItems: 'center', paddingVertical: 28 }}>
      <View style={[styles.docIcon, { backgroundColor: palette.blueSoft, width: 56, height: 56 }]}>
        <Icon icon={Package} size={26} color={palette.navy} />
      </View>
      <Text variant="bodyBold" style={{ textAlign: 'center' }}>
        {title}
      </Text>
      <Text variant="caption" color="textMuted" style={{ textAlign: 'center', lineHeight: 19 }}>
        {body}
      </Text>
      {action && <Button label="Зөвлөхтэй холбогдох" iconLeft={MessageSquare} variant="secondary" onPress={() => router.navigate('/chat')} />}
    </Card>
  );
}

/** One checklist line: Хүлээн авсан (staff ticked) · Шалгаж байна (file sent) · Дутуу + Оруулах. */
function Line({ line, divider }: { line: DocumentLine; divider: boolean }) {
  const sending = useDocumentBox((s) => s.sending[line.id]);
  const [err, setErr] = useState<string | null>(null);
  const status = line.received ? 'received' : sending ? 'sending' : line.files.length ? 'reviewing' : 'missing';
  const v = visual[status];

  const upload = async () => {
    setErr(null);
    setErr(await pickAndUpload(line));
  };

  return (
    <View style={[styles.doc, divider && styles.divider]}>
      <View style={styles.docRow}>
        <View style={[styles.docIcon, { backgroundColor: v.bg }]}>
          <Icon icon={v.icon} size={20} color={v.fg} />
        </View>
        <View style={{ flex: 1, gap: 2 }}>
          <Text variant="bodyBold">{line.label}</Text>
          {status === 'missing' && (
            <Text variant="smallStrong" color={palette.redDeep}>
              Дутуу
            </Text>
          )}
          {status === 'sending' && (
            <Text variant="small" color="textMuted" numberOfLines={1}>
              {sending} · илгээж байна
            </Text>
          )}
        </View>
        {status === 'missing' && (
          <Pressable accessibilityRole="button" accessibilityLabel={`${line.label} оруулах`} onPress={upload} style={styles.up}>
            <Icon icon={Upload} size={16} color={palette.white} />
            <Text variant="captionStrong" color={palette.white} style={{ fontFamily: 'Inter_700Bold' }}>
              Оруулах
            </Text>
          </Pressable>
        )}
        {status === 'sending' && <ActivityIndicator color={palette.navy} />}
        {status === 'received' && <Tag label="Хүлээн авсан" tone="success" />}
        {status === 'reviewing' && <Tag label="Шалгаж байна" tone="warning" />}
      </View>

      {line.files.map((f) => (
        <View key={f.id} style={styles.file}>
          <Pressable accessibilityRole="link" onPress={() => openFile(f.id)} style={{ flex: 1 }}>
            <Text variant="small" color="primary" numberOfLines={1}>
              {f.filename}
              {f.sizeBytes ? ` · ${fmtSize(f.sizeBytes)}` : ''}
            </Text>
          </Pressable>
          {!line.received && (
            <Pressable accessibilityRole="button" accessibilityLabel={`${f.filename} устгах`} hitSlop={8} onPress={() => removeFile(f.id)}>
              <Icon icon={Trash2} size={16} color="textMuted" />
            </Pressable>
          )}
        </View>
      ))}
      {status === 'reviewing' && (
        <Pressable accessibilityRole="button" onPress={upload} hitSlop={6}>
          <Text variant="captionStrong" color="primary">
            + Өөр файл нэмэх
          </Text>
        </Pressable>
      )}
      {err && (
        <Text variant="small" color={palette.redDeep}>
          {err}
        </Text>
      )}
    </View>
  );
}

const visual = {
  received: { icon: Check, bg: palette.greenSoft, fg: palette.greenText },
  reviewing: { icon: Clock, bg: palette.amberSoft, fg: palette.amberText },
  sending: { icon: Upload, bg: palette.blueSoft, fg: palette.navy },
  missing: { icon: FileText, bg: palette.divider, fg: palette.slate },
};

const styles = StyleSheet.create({
  header: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingHorizontal: 20, paddingTop: 8 },
  between: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'baseline', gap: 8 },
  doc: { padding: 14, gap: 8 },
  docRow: { flexDirection: 'row', alignItems: 'center', gap: 12 },
  divider: { borderBottomWidth: 1, borderBottomColor: palette.divider },
  docIcon: { width: 40, height: 40, borderRadius: radius.md, alignItems: 'center', justifyContent: 'center' },
  up: { height: 36, paddingHorizontal: 12, borderRadius: radius.md, backgroundColor: palette.navy, flexDirection: 'row', alignItems: 'center', gap: 6 },
  file: { flexDirection: 'row', alignItems: 'center', gap: 10, paddingLeft: 52 },
  note: { flexDirection: 'row', gap: 10, alignItems: 'flex-start' },
});
