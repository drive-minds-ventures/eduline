import { router, useLocalSearchParams } from 'expo-router';
import { ArrowLeft, Check } from 'lucide-react-native';
import { useEffect, useState } from 'react';
import { StyleSheet, View } from 'react-native';

import {
  formIntro,
  formKicker,
  formSections,
  formTitle,
  hasDocuments,
  initialDone,
  initialValues,
  partSections,
  type FormPart,
} from '@/features/step3/definitions';
import { useDocumentBoxOnFocus } from '@/features/documents/box';
import { SectionCard } from '@/features/step3/components';
import { goBack } from '@/features/navigation';
import { useUniversityDataVersion } from '@/data/universityData';
import { useSession } from '@/state/session';
import { useStep3 } from '@/state/step3';
import { groupThemes, palette } from '@/theme';
import { Button, Icon, IconButton, Mascot, Screen, Text } from '@/ui';

/**
 * M25 (academy) · M26 (language) · M27 (higher-ed) — Step 3 information form, one open section at a time.
 * `?part=visa` is higher-ed's step 4 (sponsor + visa documents, with the consultant); see FormPart.
 */
export default function Step3FormScreen() {
  const { part: partParam } = useLocalSearchParams<{ part?: string }>();
  const part: FormPart = partParam === 'visa' ? 'visa' : 'info';
  const user = useSession((s) => s.user);
  useUniversityDataVersion(); // the intro names the chosen programme
  const completeStep3 = useSession((s) => s.completeStep3);
  const store = useStep3();
  const { started, start, openSection, complete } = store;
  useDocumentBoxOnFocus(user); // the upload tiles show what the document box has
  const [sending, setSending] = useState(false);
  const [sendError, setSendError] = useState<string | null>(null);

  const shown = user ? partSections(user, part) : [];
  const doneNow = started ? store.done : user ? initialDone(user) : [];
  const firstOpen = shown.find((i) => !doneNow.includes(i)) ?? null;

  useEffect(() => {
    if (user) start(user);
  }, [user, start]);

  // The store's open section may belong to the other part: open this part's first unfinished one instead.
  useEffect(() => {
    if (started && (store.open == null || !shown.includes(store.open)) && firstOpen != null) openSection(firstOpen);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [started, part]);

  if (!user) return null;

  // Before the store is seeded (first frame), show the same initial state it will be seeded with.
  const values = started ? store.values : initialValues(user);
  const done = doneNow;
  const open = started && store.open != null && shown.includes(store.open) ? store.open : started ? null : firstOpen;

  const all = formSections(user);
  const theme = groupThemes[user.group];
  const allDone = shown.every((i) => done.includes(i));
  const openIsDocuments = open != null && all[open].fields.some((f) => f.kind === 'documents');
  const withDocuments = hasDocuments(user, part);

  /** Mark section i done and open this part's next unfinished section. */
  const completeInPart = (i: number) => {
    complete(i, all.length);
    openSection(shown.find((k) => k !== i && !done.includes(k)) ?? null);
  };

  const toDocuments = () => router.push({ pathname: '/step3/documents', params: { part } });
  const finish = async () => {
    if (withDocuments) return toDocuments();
    setSending(true);
    setSendError(null);
    const err = await store.save('info');
    setSending(false);
    if (err) return setSendError(err);
    completeStep3();
    router.replace('/step3/submitted');
  };

  const onContinue = () => {
    if (open == null) return allDone ? finish() : firstOpen != null && openSection(firstOpen);
    if (openIsDocuments) {
      completeInPart(open);
      return toDocuments();
    }
    const willBeDone = shown.every((i) => i === open || done.includes(i));
    completeInPart(open);
    if (willBeDone) finish();
  };

  const lastStep = open == null ? allDone : shown.every((i) => i === open || done.includes(i));
  const label = openIsDocuments
    ? 'Бичиг баримт руу'
    : lastStep
      ? withDocuments
        ? 'Хадгалаад бичиг баримт руу'
        : 'Зөвлөхөд илгээх'
      : 'Хадгалаад үргэлжлүүлэх';

  return (
    <Screen
      keyboard
      gap={14}
      header={
        <View style={styles.header}>
          <View style={styles.headerRow}>
            <IconButton icon={ArrowLeft} accessibilityLabel="Буцах" onPress={() => goBack('/journey')} />
            <View style={{ flex: 1 }}>
              <Text variant="kicker" color={user.group === 'higher' ? palette.navy : theme.accentText}>
                {formKicker(user, part)}
              </Text>
              <Text variant="h4" style={{ fontSize: 19 }}>
                {formTitle(user, part)}
              </Text>
            </View>
            <View style={styles.saved}>
              <Icon icon={Check} size={14} color="success" strokeWidth={3} />
              <Text variant="smallStrong" color="success">
                Хадгалагдсан
              </Text>
            </View>
          </View>
          <View style={styles.bars} accessibilityLabel={`${shown.filter((i) => done.includes(i)).length}/${shown.length} хэсэг бөглөсөн`}>
            {shown.map((i) => (
              <View
                key={i}
                style={[styles.bar, { backgroundColor: i === open ? palette.navy : done.includes(i) ? palette.forest : palette.line }]}
              />
            ))}
          </View>
        </View>
      }
      footer={
        <View style={{ gap: 8 }}>
          {sendError && (
            <Text variant="caption" color="danger" style={{ textAlign: 'center' }}>
              {sendError}
            </Text>
          )}
          <Button label={label} loading={sending} onPress={onContinue} />
        </View>
      }>
      <View style={[styles.intro, { backgroundColor: theme.soft }]}>
        <Mascot group={user.group} height={56} />
        <Text variant="caption" color={theme.softText} style={{ flex: 1, lineHeight: 19 }}>
          {formIntro(user, part)}
        </Text>
      </View>

      {shown.map((i, k) => (
        <SectionCard
          key={all[i].title}
          n={k + 1}
          section={all[i]}
          values={values}
          state={i === open ? 'open' : done.includes(i) ? 'done' : 'idle'}
          onOpen={() => openSection(i)}
          onDocuments={() => {
            completeInPart(i);
            toDocuments();
          }}
        />
      ))}
    </Screen>
  );
}

const styles = StyleSheet.create({
  header: {
    backgroundColor: palette.white,
    paddingHorizontal: 20,
    paddingTop: 8,
    paddingBottom: 12,
    gap: 12,
    borderBottomWidth: 1,
    borderBottomColor: palette.line,
  },
  headerRow: { flexDirection: 'row', alignItems: 'center', gap: 12 },
  saved: { flexDirection: 'row', alignItems: 'center', gap: 4 },
  bars: { flexDirection: 'row', gap: 6 },
  bar: { flex: 1, height: 5, borderRadius: 3 },
  intro: { borderRadius: 16, paddingVertical: 12, paddingHorizontal: 14, flexDirection: 'row', gap: 12, alignItems: 'center' },
});
