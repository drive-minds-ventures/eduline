import { router } from 'expo-router';
import { ArrowLeft, Check } from 'lucide-react-native';
import { useEffect } from 'react';
import { StyleSheet, View } from 'react-native';

import { formIntro, formKicker, formSections, formTitle, hasDocuments, initialDone, initialValues } from '@/features/step3/definitions';
import { SectionCard } from '@/features/step3/components';
import { goBack } from '@/features/navigation';
import { useSession } from '@/state/session';
import { useStep3 } from '@/state/step3';
import { groupThemes, palette } from '@/theme';
import { Button, Icon, IconButton, Mascot, Screen, Text } from '@/ui';

/** M25 (academy) · M26 (language) · M27 (higher-ed) — Step 3 information form, one open section at a time. */
export default function Step3FormScreen() {
  const user = useSession((s) => s.user);
  const completeStep3 = useSession((s) => s.completeStep3);
  const store = useStep3();
  const { started, start, openSection, complete } = store;

  useEffect(() => {
    if (user) start(user);
  }, [user, start]);

  if (!user) return null;

  // Before the store is seeded (first frame), show the same initial state it will be seeded with.
  const values = started ? store.values : initialValues(user);
  const done = started ? store.done : initialDone(user);
  const open = started ? store.open : ([0, 1, 2, 3].find((i) => !done.includes(i)) ?? null);

  const sections = formSections(user);
  const theme = groupThemes[user.group];
  const allDone = sections.every((_, i) => done.includes(i));
  const openIsDocuments = open != null && sections[open].fields.some((f) => f.kind === 'documents');

  const toDocuments = () => router.push('/step3/documents');
  const finish = () => {
    if (hasDocuments(user)) return toDocuments();
    completeStep3();
    router.replace('/step3/submitted');
  };

  const onContinue = () => {
    if (open == null) return allDone ? finish() : openSection(sections.findIndex((_, i) => !done.includes(i)));
    if (openIsDocuments) {
      complete(open, sections.length);
      return toDocuments();
    }
    const willBeDone = sections.every((_, i) => i === open || done.includes(i));
    complete(open, sections.length);
    if (willBeDone) finish();
  };

  const lastStep = open == null ? allDone : sections.every((_, i) => i === open || done.includes(i));
  const label = openIsDocuments
    ? 'Бичиг баримт руу'
    : lastStep
      ? hasDocuments(user)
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
                {formKicker(user)}
              </Text>
              <Text variant="h4" style={{ fontSize: 19 }}>
                {formTitle(user)}
              </Text>
            </View>
            <View style={styles.saved}>
              <Icon icon={Check} size={14} color="success" strokeWidth={3} />
              <Text variant="smallStrong" color="success">
                Хадгалагдсан
              </Text>
            </View>
          </View>
          <View style={styles.bars} accessibilityLabel={`${done.length}/${sections.length} хэсэг бөглөсөн`}>
            {sections.map((_, i) => (
              <View
                key={i}
                style={[styles.bar, { backgroundColor: i === open ? palette.navy : done.includes(i) ? palette.green : palette.line }]}
              />
            ))}
          </View>
        </View>
      }
      footer={<Button label={label} onPress={onContinue} />}>
      <View style={[styles.intro, { backgroundColor: theme.soft }]}>
        <Mascot group={user.group} height={56} />
        <Text variant="caption" color={theme.softText} style={{ flex: 1, lineHeight: 19 }}>
          {formIntro(user)}
        </Text>
      </View>

      {sections.map((s, i) => (
        <SectionCard
          key={s.title}
          n={i + 1}
          section={s}
          values={values}
          state={i === open ? 'open' : done.includes(i) ? 'done' : 'idle'}
          onOpen={() => openSection(i)}
          onDocuments={() => {
            complete(i, sections.length);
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
