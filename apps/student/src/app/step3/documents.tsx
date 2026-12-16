import { router, useLocalSearchParams } from 'expo-router';
import { ArrowLeft, Check, Clock, FileText, Info, Lock, Upload } from 'lucide-react-native';
import { useEffect, useState } from 'react';
import { ActivityIndicator, Pressable, StyleSheet, View } from 'react-native';

import { advisorFor, documentList, splitsVisa, type DocDef } from '@/features/step3/definitions';
import { docStatusLabel } from '@/features/step3/components';
import { DocumentBoxBody } from '@/features/documents/DocumentBoxBody';
import { useDocumentBox, useDocumentBoxOnFocus } from '@/features/documents/box';
import { pickAndAttach, resolveDocState } from '@/features/step3/upload';
import { goBack } from '@/features/navigation';
import { useSchoolChoices, useSchoolChoicesOnFocus } from '@/features/schoolChoices/store';
import { requirementPages } from '@/features/schoolChoices/requirementPages';
import { ChosenSchoolDocuments } from '@/features/universities/documents';
import { useSession } from '@/state/session';
import { seedDocs, useStep3, type DocState } from '@/state/step3';
import { palette, radius } from '@/theme';
import { Button, Card, Icon, IconButton, ProgressBar, Screen, Tag, Text } from '@/ui';

/**
 * M28 — Бичиг баримт: checklist with upload status per document, then send to the advisor.
 * `?part=visa`: higher-ed's step 4 (with the consultant); sending doesn't end the step, the consultant does.
 */
export default function DocumentsScreen() {
  const { part } = useLocalSearchParams<{ part?: string }>();
  const user = useSession((s) => s.user);
  const completeStep3 = useSession((s) => s.completeStep3);
  const start = useStep3((s) => s.start);
  const started = useStep3((s) => s.started);
  const storeDocs = useStep3((s) => s.docs);
  const box = useDocumentBox((s) => s.userId === user?.id ? s.data : null);
  const boxError = useDocumentBox((s) => s.error);
  const sending = useDocumentBox((s) => Object.keys(s.sending).length > 0);
  const { refresh } = useDocumentBoxOnFocus(user);
  const { refresh: reloadSchools } = useSchoolChoicesOnFocus(user, true);
  const loaded = useSchoolChoices((s) => s.userId === user?.id && s.loaded);
  const failed = useSchoolChoices((s) => s.error);
  const choices = useSchoolChoices((s) => s.choices);

  useEffect(() => {
    if (user) start(user);
  }, [user, start]);

  if (!user) return null;

  const visa = part === 'visa' || splitsVisa(user);
  const choicePages = loaded && !failed ? requirementPages(choices) : [];
  if (user.group === 'academy') {
    return (
      <Screen>
        <Text variant="body">Сургалтын төвийн бүртгэлд бичиг баримт оруулах шаардлагагүй.</Text>
        <Button label="Буцах" onPress={() => goBack('/chat')} />
      </Screen>
    );
  }

  const { title, docs: list } = documentList(user);
  const local = started ? storeDocs : seedDocs(user);
  const lines = box?.groups.flatMap((g) => g.items) ?? [];
  const states: Record<string, DocState | undefined> = Object.fromEntries(
    list.map((d) => [
      d.id,
      resolveDocState(
        local[d.id],
        lines.find((l) => l.id === `app:${d.id}`),
      ),
    ]),
  );
  const ready = list.filter((d) => states[d.id] && states[d.id]!.status !== 'missing' && states[d.id]!.status !== 'uploading').length;
  const uploading = sending || list.some((d) => states[d.id]?.status === 'uploading');
  // Real accounts see the document box itself (same list and states as the Home box icon); demo profiles,
  // which have no account, keep the offline list.
  const live = !!user.account && box != null && box.groups.length > 0;
  const advisor = advisorFor(user);

  const send = () => {
    if (!visa) completeStep3();
    router.dismissAll();
    router.replace({ pathname: '/step3/submitted', params: visa ? { part: 'visa' } : {} });
  };

  return (
    <Screen
      gap={16}
      header={
        <View style={styles.header}>
          <IconButton icon={ArrowLeft} accessibilityLabel="Буцах" onPress={() => goBack(visa ? '/step3/form?part=visa' : '/step3/form')} />
          <View style={{ flex: 1 }}>
            <Text variant="kicker" color="primary">
              {visa ? '4-р алхам · Зөвлөгөө' : '3-р алхам · 4/4 хэсэг'}
            </Text>
            <Text variant="h3">Бичиг баримт</Text>
          </View>
        </View>
      }
      footer={<Button label="Зөвлөхөд илгээх" disabled={uploading || (!!user.account && !live)} onPress={send} />}>
      {user.account && !live ? (
        <Card style={{ gap: 10 }}>
          <Text>{boxError ? 'Жагсаалтыг ачаалж чадсангүй.' : box ? 'Одоогоор оруулах бичиг баримт алга.' : 'Ачаалж байна…'}</Text>
          {boxError && <Button label="Дахин оролдох" onPress={refresh} />}
        </Card>
      ) : live ? (
        <DocumentBoxBody />
      ) : (
        <>
          <Card style={{ gap: 10 }}>
            <View style={styles.between}>
              <Text variant="bodyBold" color="primary">
                {list.length}-аас {ready} нь бэлэн
              </Text>
              <Text variant="caption" color="textMuted">
                {title}
              </Text>
            </View>
            <ProgressBar value={ready / list.length} height={8} />
          </Card>

          <Card padding={0} style={{ overflow: 'hidden' }}>
            {list.map((d, i) => (
              <DocumentRow key={d.id} doc={d} state={states[d.id]} divider={i < list.length - 1} />
            ))}
          </Card>
        </>
      )}

      {user.group === 'higher' && (
        <>
          <Text variant="h3">Сургуулийн шаардлага</Text>
          {failed ? (
            <Button label="Сургуулиудыг дахин ачаалах" onPress={reloadSchools} />
          ) : !loaded ? (
            <ActivityIndicator />
          ) : (
            <>
              <Text variant="small" color="textMuted">
                {choicePages.length
                  ? 'Эдгээр нь лавлах жагсаалт. Файлаа дээрх жагсаалтаар оруулна. Нэмэлт материалыг зөвлөхөөсөө тодруулаарай.'
                  : 'Сургуулиа сонгосны дараа энд тухайн сургуулийн шаардлага харагдана.'}
              </Text>
              <Button label={choicePages.length ? 'Миний сургуулиуд' : 'Сургуулиа сонгох'} size="sm" variant="soft"
                onPress={() => router.push(choicePages.length ? '/my-schools' : '/choose')} />
              {choicePages.map((pageId) => <ChosenSchoolDocuments key={pageId} pageId={pageId} />)}
            </>
          )}
        </>
      )}

      <View style={styles.note}>
        <Icon icon={Lock} size={18} color="textMuted" />
        <Text variant="caption" color="textMuted" style={{ flex: 1, lineHeight: 19 }}>
          Файлууд шифрлэгдэж хадгалагдах ба зөвхөн таны зөвлөх {advisor.name} үзнэ.
        </Text>
      </View>
      <View style={styles.note}>
        <Icon icon={Info} size={18} color="textMuted" />
        <Text variant="caption" color="textMuted" style={{ flex: 1, lineHeight: 19 }}>
          Дутуу баримтаа дараа нь нэмж болно. Одоо байгаагаар нь илгээгээд зөвлөхтэйгөө уулзаарай.
        </Text>
      </View>
    </Screen>
  );
}

const visual = {
  verified: { icon: Check, bg: palette.greenSoft, fg: palette.greenText, tone: 'success' as const },
  reviewing: { icon: Clock, bg: palette.amberSoft, fg: palette.amberText, tone: 'warning' as const },
  uploading: { icon: Upload, bg: palette.blueSoft, fg: palette.navy, tone: 'info' as const },
  missing: { icon: FileText, bg: palette.divider, fg: palette.slate, tone: 'neutral' as const },
};

/** One checklist row: Шалгагдсан · Шалгаж байна · upload % · Дутуу + Оруулах. */
function DocumentRow({ doc, state, divider }: { doc: DocDef; state?: DocState; divider: boolean }) {
  const status = state?.status ?? 'missing';
  const v = visual[status];
  const [err, setErr] = useState<string | null>(null);
  const upload = async () => {
    setErr(null);
    setErr((await pickAndAttach(doc.id)) ?? null);
  };
  return (
    <View style={[styles.doc, divider && styles.divider]}>
      <View style={styles.docRow}>
        <View style={[styles.docIcon, { backgroundColor: v.bg }]}>
          <Icon icon={v.icon} size={20} color={v.fg} />
        </View>
        <View style={{ flex: 1, gap: 2 }}>
          <Text variant="bodyBold">{doc.title}</Text>
          {status === 'missing' ? (
            <Text variant="smallStrong" color={palette.redDeep}>
              Дутуу
            </Text>
          ) : (
            <Text variant="small" color="textMuted" numberOfLines={1}>
              {state?.fileName}
              {status === 'uploading' ? ' · илгээж байна' : state?.size ? ` · ${state.size}` : ''}
            </Text>
          )}
        </View>
        {status === 'missing' && (
          <Pressable accessibilityRole="button" accessibilityLabel={`${doc.title} оруулах`} onPress={upload} style={styles.up}>
            <Icon icon={Upload} size={16} color={palette.white} />
            <Text variant="captionStrong" color={palette.white} style={{ fontFamily: 'Inter_700Bold' }}>
              Оруулах
            </Text>
          </Pressable>
        )}
        {status === 'uploading' &&
          (state?.progress != null ? (
            <Text variant="captionStrong" color="primary" style={{ fontFamily: 'Inter_700Bold' }}>
              {state.progress}%
            </Text>
          ) : (
            <ActivityIndicator color={palette.navy} />
          ))}
        {(status === 'verified' || status === 'reviewing') && <Tag label={docStatusLabel[status]} tone={v.tone} />}
      </View>
      {status === 'uploading' && state?.progress != null && <ProgressBar value={state.progress / 100} height={4} color={palette.navy} />}
      {err && (
        <Text variant="small" color={palette.redDeep}>
          {err}
        </Text>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  header: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingHorizontal: 20, paddingTop: 8 },
  between: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'baseline', gap: 8 },
  doc: { padding: 14, gap: 8 },
  docRow: { flexDirection: 'row', alignItems: 'center', gap: 12 },
  divider: { borderBottomWidth: 1, borderBottomColor: palette.divider },
  docIcon: { width: 40, height: 40, borderRadius: radius.md, alignItems: 'center', justifyContent: 'center' },
  up: {
    height: 36,
    paddingHorizontal: 12,
    borderRadius: radius.md,
    backgroundColor: palette.navy,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
  },
  note: { flexDirection: 'row', gap: 10, alignItems: 'flex-start' },
});
