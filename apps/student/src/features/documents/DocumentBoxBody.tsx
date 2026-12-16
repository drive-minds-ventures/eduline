import { router } from 'expo-router';
import { Check, Clock, FileText, Info, MessageSquare, Package, Trash2, Upload } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, Pressable, StyleSheet, View } from 'react-native';

import { prettyStage } from '@/features/application/status';
import { useSession } from '@/state/session';
import { palette, radius } from '@/theme';
import { Button, Card, Icon, ProgressBar, Tag, Text } from '@/ui';

import { fmtSize, openFile, pickAndUpload, removeFile, useDocumentBox, type DocumentLine } from './box';

/**
 * The document box's content: progress, the groups of lines (upload · view · remove per file), the note.
 * Every place in the app that asks for documents shows this, so there is one list: the /documents screen
 * and step 3/4's documents screen. Load it with useDocumentBoxOnFocus.
 */
export function DocumentBoxBody() {
  const data = useDocumentBox((s) => s.data);
  const error = useDocumentBox((s) => s.error);
  const loading = useDocumentBox((s) => s.loading);
  const lines = data?.groups.flatMap((g) => g.items) ?? [];
  // Progress counts what is due now: optional lines ("… тохиолдолд") and later groups (after admission) are shown
  // but not counted, as on the server's badge (outstanding).
  const due = data?.groups.filter((g) => !g.later).flatMap((g) => g.items.filter((l) => !l.optional)) ?? [];
  const done = due.filter((l) => l.received || l.files.length > 0).length;
  // The list opens with step 3 ("Мэдээлэл ба бичиг баримт"); before that the box says so instead of asking for
  // visa papers out of nowhere. The server applies the same rule (documents.go).
  const early = (useSession((s) => s.user)?.journeyStep ?? 3) < 3;

  return (
    <>
      {!data && loading && <ActivityIndicator color={palette.navy} style={{ marginTop: 40 }} />}
      {!data && error && <Empty title="Жагсаалт одоохондоо гарсангүй" body="Интернэт холболтоо шалгаад доош татаж шинэчилнэ үү." />}

      {data && lines.length === 0 && early && (
        <Empty
          title="3-р алхамд нээгдэнэ"
          body="Сургуулиа сонгоод мэдээллээ бөглөж эхэлмэгц бүрдүүлэх бичиг баримтын жагсаалт энд гарна."
          next
        />
      )}
      {data && lines.length === 0 && !early && (
        <Empty
          title="Одоогоор бүрдүүлэх материал алга"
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
          {due.length > 0 && (
            <Card style={{ gap: 10 }}>
              <Text variant="bodyBold" color="primary">
                {due.length}-аас {done} нь илгээгдсэн
              </Text>
              <ProgressBar value={done / due.length} height={8} />
            </Card>
          )}

          {data.groups.map((g) => (
            <View key={g.id} style={{ gap: 8, opacity: g.later ? 0.75 : 1 }}>
              <View style={styles.between}>
                <Text variant="h4" style={{ flex: 1 }}>
                  {g.title}
                </Text>
                {g.later ? (
                  <Tag label="Дараа нь" tone="neutral" />
                ) : (
                  <Text variant="caption" color="textMuted">
                    {g.hint || prettyStage(g.stage)}
                  </Text>
                )}
              </View>
              {g.later && g.hint ? (
                <Text variant="caption" color="textMuted" style={{ marginTop: -4 }}>
                  {g.hint}
                </Text>
              ) : null}
              <Card padding={0} style={{ overflow: 'hidden' }}>
                {g.items.map((l, i) => (
                  <Line key={l.id} line={l} soft={l.optional ? 'Шаардлагатай бол' : g.later ? 'Дараа нь' : undefined} divider={i < g.items.length - 1} />
                ))}
              </Card>
            </View>
          ))}

          <View style={styles.note}>
            <Icon icon={Info} size={18} color="textMuted" />
            <Text variant="caption" color="textMuted" style={{ flex: 1, lineHeight: 19 }}>
              PDF эсвэл зураг, 10MB хүртэл. Зөвлөх тань шалгаад хүлээн авбал ногоон болно. Эх хувиар шаардсан баримтаа оффис дээр авчирна
              уу.
            </Text>
          </View>
        </>
      )}
    </>
  );
}

function Empty({ title, body, action, next }: { title: string; body: string; action?: boolean; next?: boolean }) {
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
      {action && (
        <Button label="Зөвлөхтэй холбогдох" iconLeft={MessageSquare} variant="secondary" onPress={() => router.navigate('/chat')} />
      )}
      {next && <Button label="Миний аялал" variant="secondary" onPress={() => router.navigate('/journey')} />}
    </Card>
  );
}

/**
 * One checklist line: Хүлээн авсан (staff ticked) · Шалгаж байна (file sent) · Дутуу + Оруулах. Under the label:
 * the universities that ask for it and its explanation. soft: an optional or later line says so instead of "Дутуу".
 */
function Line({ line, divider, soft }: { line: DocumentLine; divider: boolean; soft?: string }) {
  const [more, setMore] = useState(false);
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
          {line.neededFor.length > 0 && (
            <Text variant="small" color="primary" numberOfLines={2}>
              {line.neededFor.join(' · ')}
            </Text>
          )}
          {line.detail !== '' && (
            <Pressable accessibilityRole="button" accessibilityLabel={more ? 'Хураах' : 'Дэлгэрэнгүй'} onPress={() => setMore(!more)} hitSlop={4}>
              <Text variant="small" color="textMuted" numberOfLines={more ? undefined : 2}>
                {line.detail}
              </Text>
            </Pressable>
          )}
          {status === 'missing' &&
            (soft ? (
              <Text variant="small" color="textMuted">
                {soft}
              </Text>
            ) : (
              <Text variant="smallStrong" color={palette.redDeep}>
                Дутуу
              </Text>
            ))}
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
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    paddingHorizontal: 20,
    paddingTop: 8,
  },
  between: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'baseline',
    gap: 8,
  },
  doc: { padding: 14, gap: 8 },
  docRow: { flexDirection: 'row', alignItems: 'center', gap: 12 },
  divider: { borderBottomWidth: 1, borderBottomColor: palette.divider },
  docIcon: {
    width: 40,
    height: 40,
    borderRadius: radius.md,
    alignItems: 'center',
    justifyContent: 'center',
  },
  up: {
    height: 36,
    paddingHorizontal: 12,
    borderRadius: radius.md,
    backgroundColor: palette.navy,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
  },
  file: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    paddingLeft: 52,
  },
  note: { flexDirection: 'row', gap: 10, alignItems: 'flex-start' },
});
