import { router, useLocalSearchParams } from 'expo-router';
import { ArrowLeft, BedDouble, Check, ImageIcon, MessageSquare } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, Pressable, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { useLanguageSchool } from '@/data/hooks';
import type { LanguageSchool } from '@/data/types';
import { openIntakeLabel, openTerm } from '@/features/languageSchools/logic';
import { goBack } from '@/features/navigation';
import { SaveButton } from '@/features/saved/SaveButton';
import { useSession } from '@/state/session';
import { colors, palette, radius } from '@/theme';
import { Button, Card, CheckItem, Icon, IconButton, IconTile, KeyValueRow, Screen, ScreenHeader, Tag, Text, UnderlineTabs } from '@/ui';

type Tab = 'general' | 'fees' | 'dorm' | 'visa';

const tabs: { value: Tab; label: string }[] = [
  { value: 'general', label: 'Ерөнхий' },
  { value: 'fees', label: 'Төлбөр' },
  { value: 'dorm', label: 'Дотуур байр' },
  { value: 'visa', label: 'Виз' },
];

/** M15 — Хэлний төвийн дэлгэрэнгүй: pick an intake term and choose the school (step 2 for language). */
export default function LanguageSchoolScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const user = useSession((s) => s.user);
  const choose = useSession((s) => s.choose);
  const { data: school, isLoading, error, retry } = useLanguageSchool(id);
  const insets = useSafeAreaInsets();
  const [tab, setTab] = useState<Tab>('general');
  const chosenTerm = user?.choice?.kind === 'school' && user.choice.schoolId === id ? user.choice.intake : undefined;
  // The list may arrive after the first render: until the student taps a term, use the chosen or open one (none open: they pick).
  const [tapped, setTerm] = useState<string | null>(null);
  const term = tapped ?? chosenTerm ?? ((school && openTerm(school)?.term) ?? '');

  if (!user) return null;
  if (!school && isLoading) {
    return (
      <Screen header={<ScreenHeader title="Хэлний төв" onBack={() => goBack('/choose')} />}>
        <ActivityIndicator color={colors.primary} style={{ paddingVertical: 32 }} />
      </Screen>
    );
  }
  if (!school && error) {
    return (
      <Screen header={<ScreenHeader title="Хэлний төв" onBack={() => goBack('/choose')} />}>
        <Text variant="bodyLg" color="textMuted">
          Мэдээллийг ачаалж чадсангүй. Интернэтээ шалгаад дахин оролдоно уу.
        </Text>
        <Button label="Дахин оролдох" variant="outline" onPress={retry} />
      </Screen>
    );
  }
  if (!school) {
    return (
      <Screen header={<ScreenHeader title="Олдсонгүй" onBack={() => goBack('/choose')} />}>
        <Text variant="bodyLg" color="textMuted">
          Энэ сургуулийн мэдээлэл олдсонгүй.
        </Text>
      </Screen>
    );
  }

  const intake = openIntakeLabel(school);
  const chosen = chosenTerm !== undefined && chosenTerm === term;
  const needsTerm = !term && school.terms.length > 0;
  const pick = () => {
    choose({ kind: 'school', schoolId: school.id, intake: term });
    router.dismissAll();
    router.navigate('/journey');
  };

  return (
    <Screen
      padding="none"
      safeTop={false}
      gap={14}
      contentStyle={{ paddingTop: 0 }}
      footer={
        <View style={styles.footer}>
          <Pressable accessibilityRole="button" accessibilityLabel="Зөвлөхөөс асуух" onPress={() => router.navigate('/chat')} style={styles.chatBtn}>
            <Icon icon={MessageSquare} size={22} color="primary" />
          </Pressable>
          {chosen ? (
            <Button label="Сонгосон · Үйл явц руу" variant="accent" iconLeft={Check} flex onPress={() => router.navigate('/journey')} />
          ) : needsTerm ? (
            <Button label="Элсэлтийн улирлаа сонгоно уу" variant="outline" flex onPress={() => setTab('general')} />
          ) : (
            <Button label="Энэ сургуулийг сонгох" flex onPress={pick} />
          )}
        </View>
      }>
      <View style={[styles.cover, { backgroundColor: school.tint, height: 200 + insets.top, paddingTop: insets.top }]}>
        <Icon icon={ImageIcon} size={28} color={palette.blueMuted} />
        <Text variant="smallStrong" color={palette.blueMuted}>
          Сургуулийн зураг
        </Text>
        <View style={[styles.coverBar, { top: insets.top + 12 }]}>
          <IconButton icon={ArrowLeft} variant="plain" accessibilityLabel="Буцах" onPress={() => goBack('/choose')} />
          <SaveButton kind="school" id={school.id} variant="square" />
        </View>
        {school.photos > 0 && (
          <View style={styles.counter}>
            <Text variant="smallStrong" color={palette.white}>
              1 / {school.photos}
            </Text>
          </View>
        )}
      </View>

      <View style={styles.pad}>
        <View style={{ flexDirection: 'row', gap: 6, flexWrap: 'wrap' }}>
          {intake && <Tag label={intake} tone="accent" />}
          <Tag label="D-4 виз" tone="info" />
        </View>
        <Text variant="h2" style={{ lineHeight: 28 }}>
          {school.fullName}
        </Text>
        <Text variant="body" color="textMuted">
          {school.district ? `${school.city} · ${school.district} дүүрэг` : school.city}
        </Text>
      </View>

      <UnderlineTabs tabs={tabs} value={tab} onChange={setTab} />

      <View style={[styles.pad, { gap: 16 }]}>
        {tab === 'general' && (
          <>
            <Terms school={school} value={term} onChange={setTerm} />
            <Fees school={school} />
            <Dorm school={school} />
            <Visa />
          </>
        )}
        {tab === 'fees' && (
          <>
            <Fees school={school} />
            <Text variant="caption" color="textMuted">
              Төлбөрийн дүнг сургууль жил бүр шинэчилдэг. Зөвлөх тань сүүлийн мэдээллийг баталгаажуулна.
            </Text>
          </>
        )}
        {tab === 'dorm' && <Dorm school={school} />}
        {tab === 'visa' && <Visa />}
      </View>
    </Screen>
  );
}

function Terms({ school, value, onChange }: { school: LanguageSchool; value: string; onChange: (t: string) => void }) {
  return (
    <View style={{ gap: 8 }}>
      <Text variant="bodyBold" color="primary">
        Элсэлтийн улирал
      </Text>
      <View style={styles.terms}>
        {school.terms.map((t) => {
          const on = t.term === value;
          return (
            <Pressable
              key={t.term}
              accessibilityRole="radio"
              accessibilityState={{ selected: on }}
              accessibilityLabel={`${t.term}, ${t.month}${t.open ? ', элсэлт нээлттэй' : ''}`}
              onPress={() => onChange(t.term)}
              style={[styles.term, on && styles.termOn]}>
              <Text variant="bodyBold" color="primary">
                {t.term}
              </Text>
              <Text variant="small" color="textMuted">
                {t.month}
              </Text>
              {t.open && <View style={styles.openDot} />}
            </Pressable>
          );
        })}
      </View>
    </View>
  );
}

function Fees({ school }: { school: LanguageSchool }) {
  return (
    <Card padding={0} style={{ paddingHorizontal: 14, paddingVertical: 4 }}>
      <KeyValueRow label="Бүртгэлийн хураамж" value={school.fees.registration} strong />
      <KeyValueRow label="Сургалтын төлбөр / улирал" value={school.fees.tuition} strong />
      {school.fees.dorm && <KeyValueRow label="Дотуур байр / улирал" value={school.fees.dorm} strong />}
      <KeyValueRow label="Төлөх хэлбэр" value={school.paymentNote} strong divider={false} />
    </Card>
  );
}

function Dorm({ school }: { school: LanguageSchool }) {
  return (
    <Card padding={14} style={styles.dorm}>
      <IconTile icon={BedDouble} bg={school.hasDorm ? palette.greenSoft : palette.divider} fg={school.hasDorm ? palette.greenText : palette.slate} size={44} iconSize={22} />
      <View style={{ flex: 1, gap: 2 }}>
        <Text variant="bodyBold" color="primary">
          {school.hasDorm === null ? 'Дотуур байр' : school.hasDorm ? 'Сургуулийн дотуур байр' : 'Дотуур байргүй'}
        </Text>
        <Text variant="caption" color="textMuted">
          {school.hasDorm === null
            ? 'Дотуур байрны мэдээллийг зөвлөхөөс асууна уу'
            : school.hasDorm
              ? (school.dormNote ?? 'Өрөөний нөхцөлийг зөвлөхөөс асууна уу')
              : 'Зөвлөх тань ойролцоох байр олоход тусална'}
        </Text>
      </View>
    </Card>
  );
}

function Visa() {
  return (
    <View style={{ gap: 10 }}>
      <Text variant="bodyBold" color="primary">
        D-4 визэд юу хэрэгтэй вэ?
      </Text>
      <CheckItem>Сургуулийн элсэлтийн бичиг</CheckItem>
      <CheckItem>Санхүүгийн батлан даагчийн баримт</CheckItem>
      <CheckItem>Боловсролын гэрчилгээ, паспорт</CheckItem>
      <Text variant="caption" color="textMuted">
        Дэлгэрэнгүйг зөвлөх тань 4-р алхамд тайлбарлана.
      </Text>
    </View>
  );
}

const styles = StyleSheet.create({
  cover: { alignItems: 'center', justifyContent: 'center', gap: 6 },
  coverBar: { position: 'absolute', left: 16, right: 16, flexDirection: 'row', justifyContent: 'space-between' },
  counter: { position: 'absolute', right: 16, bottom: 12, backgroundColor: 'rgba(23,53,127,0.85)', borderRadius: radius.pill, paddingHorizontal: 10, paddingVertical: 4 },
  pad: { paddingHorizontal: 20, gap: 6 },
  terms: { flexDirection: 'row', gap: 6 },
  term: {
    flex: 1,
    alignItems: 'center',
    gap: 2,
    paddingVertical: 10,
    paddingHorizontal: 6,
    borderRadius: radius.lg,
    borderWidth: 1,
    borderColor: palette.line,
    backgroundColor: palette.white,
  },
  termOn: { borderWidth: 2, borderColor: palette.forest, backgroundColor: palette.greenWash, paddingVertical: 9, paddingHorizontal: 5 },
  openDot: { position: 'absolute', top: 6, right: 6, width: 7, height: 7, borderRadius: 4, backgroundColor: palette.forest },
  dorm: { flexDirection: 'row', gap: 12, alignItems: 'center' },
  footer: { flexDirection: 'row', gap: 12 },
  chatBtn: {
    width: 52,
    height: 52,
    borderRadius: radius.xl,
    borderWidth: 1.5,
    borderColor: palette.lineStrong,
    alignItems: 'center',
    justifyContent: 'center',
  },
});
