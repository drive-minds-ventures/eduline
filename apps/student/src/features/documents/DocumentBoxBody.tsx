import { router } from 'expo-router';
import { Check, ChevronRight, Clock, FileText, Info, MessageSquare, Package, PencilLine, Trash2, Upload } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, Pressable, StyleSheet, View } from 'react-native';

import { advisorState } from '@/features/chat/advisorFields';
import { useSession } from '@/state/session';
import { palette, radius } from '@/theme';
import { Button, Card, Collapsible, Icon, ProgressBar, Tag, Text } from '@/ui';

import { fmtSize, openFile, pickAndUpload, removeFile, useDocumentBox, type DocumentLine } from './box';
import { lineDone, type Reason, type Task, type TaskGroup } from './tasks';

const SHOWN = 3;
const reasons = {
  correction: { label: 'Засах', tone: 'danger' },
  requested: { label: 'Зөвлөх хүссэн', tone: 'warning' },
  step: { label: 'Одоо хэрэгтэй', tone: 'warning' },
} as const;

/**
 * Everything the student fills in or uploads, in one place: what is needed now on top (tasks.ts), then every group
 * as a dropdown. Load the box with useDocumentBoxOnFocus.
 */
export function DocumentBoxBody({ now, groups, loading, error }: { now: Task[]; groups: TaskGroup[]; loading: boolean; error: boolean }) {
  const linked = useDocumentBox((s) => s.data?.linked);
  const [all, setAll] = useState(false);
  // The list of documents opens with step 3 ("Мэдээлэл ба бичиг баримт"). The server applies the same rule (documents.go).
  const early = (useSession((s) => s.user)?.journeyStep ?? 3) < 3;
  const done = groups.reduce((n, g) => n + g.done, 0);
  const total = groups.reduce((n, g) => n + g.total, 0);
  const red = now[0]?.reason === 'correction';

  // Both lists first: which dropdown opens depends on them together.
  if (loading) return <ActivityIndicator color={palette.navy} style={{ marginTop: 40 }} />;
  return (
    <>
      {error && <Empty title="Жагсаалт бүрэн гарсангүй" body="Интернэт холболтоо шалгаад доош татаж шинэчилнэ үү." />}
      {!error && !groups.length && (
        <Empty
          title={early ? '3-р алхамд нээгдэнэ' : 'Одоогоор бүрдүүлэх материал алга'}
          body={
            early
              ? 'Сургуулиа сонгоод мэдээллээ бөглөж эхэлмэгц бүрдүүлэх бичиг баримтын жагсаалт энд гарна.'
              : linked
                ? 'Зөвлөх тань бичиг баримтын жагсаалт гаргамагц энд харагдана.'
                : 'Бүртгэл тань зөвлөхөд очмогц шаардлагатай бичиг баримт энд гарна.'
          }
          action={!early}
          next={early}
        />
      )}

      {total > 0 && (
        <Card style={{ gap: 10 }}>
          <Text variant="bodyBold" color="primary">
            {total}-аас {done} нь илгээгдсэн
          </Text>
          <ProgressBar value={done / total} height={8} />
        </Card>
      )}

      {now.length > 0 && (
        <View style={[styles.now, { borderColor: red ? palette.red : palette.amberText, backgroundColor: red ? palette.redSoft : palette.amberSoft }]}>
          <Text variant="h4" color={red ? palette.redDeep : palette.amberText} style={{ paddingHorizontal: 14 }}>
            Одоо хэрэгтэй · {now.length}
          </Text>
          <Card padding={0} style={{ overflow: 'hidden' }}>
            {(all ? now : now.slice(0, SHOWN)).map((t, i, shown) => (
              <TaskRow key={t.id} task={t} divider={i < shown.length - 1} />
            ))}
          </Card>
          {now.length > SHOWN && (
            <Button size="sm" variant="ghost" label={all ? 'Хураах' : `+${now.length - SHOWN} бусад`} onPress={() => setAll(!all)} />
          )}
        </View>
      )}

      {groups.length > 0 && (
        <Card padding={0}>
          {groups.map((g, i) => (
            <Collapsible key={g.id} title={`${g.title} · ${g.later ? 'Дараа нь' : `${g.done}/${g.total}`}`}
              initiallyOpen={i === 0 && g.now} divider={i < groups.length - 1}>
              <View style={{ marginHorizontal: -14 }}>
                {g.hint !== '' && (
                  <Text variant="caption" color="textMuted" style={{ paddingHorizontal: 14 }}>
                    {g.hint}
                  </Text>
                )}
                {g.tasks.map((t, k) => (
                  <TaskRow key={t.id} task={t} later={g.later} divider={k < g.tasks.length - 1} />
                ))}
              </View>
            </Collapsible>
          ))}
        </Card>
      )}

      {groups.length > 0 && (
        <View style={styles.note}>
          <Icon icon={Info} size={18} color="textMuted" />
          <Text variant="caption" color="textMuted" style={{ flex: 1, lineHeight: 19 }}>
            PDF эсвэл зураг, 10MB хүртэл. Зөвлөх тань шалгаад хүлээн авбал ногоон болно. Эх хувиар шаардсан баримтаа оффис дээр авчирна
            уу.
          </Text>
        </View>
      )}
    </>
  );
}

function TaskRow({ task, divider, later }: { task: Task; divider: boolean; later?: boolean }) {
  if ('line' in task) {
    return <Line line={task.line} reason={task.reason} soft={task.line.optional ? 'Шаардлагатай бол' : later ? 'Дараа нь' : undefined} divider={divider} />;
  }
  const { form, reason } = task;
  const state = advisorState(form.status);
  const tag = reason ? reasons[reason] : state;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={[form.title, tag.label, `${form.filled}/${form.total}`, form.feedback].filter(Boolean).join('. ')}
      onPress={() => router.push({ pathname: '/advisor-form', params: { key: form.key, from: 'forms' } })}
      style={[styles.doc, divider && styles.divider]}>
      <View style={styles.docRow}>
        <View style={[styles.docIcon, { backgroundColor: palette.blueSoft }]}>
          <Icon icon={PencilLine} size={20} color={palette.navy} />
        </View>
        <View style={{ flex: 1, gap: 4, alignItems: 'flex-start' }}>
          <Text variant="bodyBold">{form.title}</Text>
          <Text variant="small" color="textMuted">
            {form.total}-аас {form.filled} хариулсан
          </Text>
          <Tag label={tag.label} tone={tag.tone} size="sm" />
        </View>
        <Icon icon={ChevronRight} color="textMuted" />
      </View>
      {!!form.feedback && (
        <Text variant="small" color={palette.redDeep}>
          {form.feedback}
        </Text>
      )}
    </Pressable>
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
 * the universities that ask for it and its explanation. soft: an optional or later line says so instead of "Дутуу"; reason: why it is asked for now.
 */
function Line({ line, divider, soft, reason }: { line: DocumentLine; divider: boolean; soft?: string; reason?: Reason }) {
  const [more, setMore] = useState(false);
  const sending = useDocumentBox((s) => s.sending[line.id]);
  const [err, setErr] = useState<string | null>(null);
  const status = line.received ? 'received' : sending ? 'sending' : lineDone(line) ? 'reviewing' : 'missing';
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
            (reason ? (
              <View style={{ alignSelf: 'flex-start' }}>
                <Tag label={reasons[reason].label} tone={reasons[reason].tone} size="sm" />
              </View>
            ) : soft ? (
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
  now: { borderWidth: 1.5, borderRadius: radius.xl, padding: 8, paddingTop: 14, gap: 10 },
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
