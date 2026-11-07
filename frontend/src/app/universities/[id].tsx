import { useLocalSearchParams } from 'expo-router';
import { ArrowLeft, BedDouble, FileText, ImageIcon, MessageSquare, Share2 } from 'lucide-react-native';
import { useState } from 'react';
import { Pressable, Share, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { useProgram, useUniversity, useUniversityPrograms } from '@/data/hooks';
import { openSoon } from '@/features/home/navigation';
import { goBack } from '@/features/navigation';
import { AccreditedTag, goToProgram, ProgramRow, SaveButton, uniTint } from '@/features/universities/components';
import { degreeLabel, languageRequirementLabel } from '@/features/universities/logic';
import { useSession } from '@/state/session';
import { useUniversityUi } from '@/state/universities';
import { palette, radius } from '@/theme';
import { Button, Card, CheckItem, FactTile, Icon, IconButton, KeyValueRow, Screen, ScreenHeader, Text, UnderlineTabs } from '@/ui';

type Tab = 'programs' | 'scholarship' | 'admission' | 'dorm';

const tabs: { value: Tab; label: string }[] = [
  { value: 'programs', label: 'Хөтөлбөр' },
  { value: 'scholarship', label: 'Тэтгэлэг' },
  { value: 'admission', label: 'Элсэлт' },
  { value: 'dorm', label: 'Байр' },
];

/** M19 — Их сургуулийн профайл */
export default function UniversityScreen() {
  const { id, tab: initialTab } = useLocalSearchParams<{ id: string; tab?: Tab }>();
  const user = useSession((s) => s.user);
  const degreeState = useUniversityUi((s) => s.degree);
  const { data: uni } = useUniversity(id);
  const degree = degreeState ?? user?.degree ?? 'ba';
  const { data: programs } = useUniversityPrograms(id, degree);
  const { data: sample } = useProgram(programs[0]?.id);
  const [tab, setTab] = useState<Tab>(initialTab ?? 'programs');
  const insets = useSafeAreaInsets();

  if (!user) return null;
  if (!uni) {
    return (
      <Screen header={<ScreenHeader title="Олдсонгүй" onBack={() => goBack('/choose')} />}>
        <Text variant="bodyLg" color="textMuted">
          Энэ сургуулийн мэдээлэл олдсонгүй.
        </Text>
      </Screen>
    );
  }

  const fromMongolia = user.applyFrom === 'mn';
  const featured = programs.find((p) => p.quizMatch) ?? programs[0];

  return (
    <Screen
      padding="none"
      safeTop={false}
      gap={14}
      contentStyle={{ paddingTop: 0 }}
      footer={
        <View style={styles.footer}>
          <Pressable accessibilityRole="button" accessibilityLabel="Зөвлөхөөс асуух" onPress={() => openSoon('Зөвлөхтэй чат')} style={styles.chatBtn}>
            <Icon icon={MessageSquare} size={22} color="primary" />
          </Pressable>
          <Button label="Хөтөлбөр сонгох" flex disabled={!featured} onPress={() => featured && goToProgram(featured.id)} />
        </View>
      }>
      <View style={[styles.cover, { backgroundColor: uniTint(uni.id), height: 190 + insets.top, paddingTop: insets.top }]}>
        <Icon icon={ImageIcon} size={28} color={palette.blueMuted} />
        <Text variant="smallStrong" color={palette.blueMuted}>
          Кампусын зураг
        </Text>
        <View style={[styles.coverBar, { top: insets.top + 12 }]}>
          <IconButton icon={ArrowLeft} variant="plain" accessibilityLabel="Буцах" onPress={() => goBack('/choose')} />
          <View style={{ flexDirection: 'row', gap: 8 }}>
            <IconButton icon={Share2} variant="plain" accessibilityLabel="Хуваалцах" onPress={() => Share.share({ message: `${uni.name} · Eduline` })} />
            <SaveButton id={uni.id} variant="square" />
          </View>
        </View>
      </View>

      <View style={styles.pad}>
        <Text variant="h2" style={{ fontSize: 24, lineHeight: 30 }}>
          {uni.name}
        </Text>
        <Text variant="body" color="textMuted">
          {uni.city} · {uni.district} · {uni.ownership}
        </Text>
        <View style={{ marginTop: 4 }}>
          <AccreditedTag university={uni} user={user} />
        </View>
      </View>

      <View style={[styles.pad, styles.grid]}>
        <View style={styles.gridRow}>
          <FactTile tint={palette.blueSoft} label="Хэлний шаардлага" value={languageRequirementLabel(uni)} />
          <FactTile tint={palette.greenSoft} label="Тэтгэлэг" value={uni.hasScholarship ? 'Бий' : 'Байхгүй'} />
        </View>
        <View style={styles.gridRow}>
          <FactTile tint={palette.eggshell} label="Дотуур байр" value={uni.hasDorm ? `Бий${uni.dormNote ? ` · ${uni.dormNote}` : ''}` : 'Байхгүй'} />
          <FactTile label="Элсэлт" value={uni.intakes.join(' · ')} />
        </View>
      </View>

      <UnderlineTabs tabs={tabs} value={tab} onChange={setTab} />

      <View style={[styles.pad, { gap: 14 }]}>
        {tab === 'programs' && (
          <>
            <View style={styles.rowBetween}>
              <Text variant="bodyBold" color="primary">
                {degreeLabel[degree]}ын хөтөлбөрүүд
              </Text>
              <Text variant="caption" color="textMuted">
                {programs.length} хөтөлбөр
              </Text>
            </View>
            {programs.length ? (
              <Card padding={0} style={{ overflow: 'hidden' }}>
                {programs.map((p, i) => (
                  <ProgramRow key={p.id} program={p} divider={i < programs.length - 1} />
                ))}
              </Card>
            ) : (
              <Text variant="body" color="textMuted">
                Энэ зэрэгт хөтөлбөрийн мэдээлэл удахгүй нэмэгдэнэ.
              </Text>
            )}
            <Deadlines deadlines={uni.deadlines} />
            {fromMongolia && <VisaLink />}
          </>
        )}

        {tab === 'scholarship' && (
          <Card style={{ gap: 10 }}>
            <Text variant="bodyBold" color="primary">
              Тэтгэлэг
            </Text>
            {uni.hasScholarship && sample ? (
              <>
                {sample.scholarships.map((s) => (
                  <KeyValueRow key={s.name} label={s.name} value={s.value} />
                ))}
                <Text variant="small" color="textMuted">
                  Нөхцөл жил бүр шинэчлэгдэнэ. Аль тэтгэлэгт тэнцэх магадлалтайг зөвлөхтэйгөө 4-р алхамд ярилцаарай.
                </Text>
              </>
            ) : (
              <Text variant="body" color="textMuted">
                Энэ сургууль одоогоор гадаад оюутны тэтгэлэг зарлаагүй байна.
              </Text>
            )}
          </Card>
        )}

        {tab === 'admission' && (
          <>
            <Card style={{ gap: 10 }}>
              <Text variant="bodyBold" color="primary">
                Элсэлтийн шаардлага
              </Text>
              <CheckItem>Бүрэн дунд боловсрол (12 жил)</CheckItem>
              <CheckItem>Хэлний шаардлага: {languageRequirementLabel(uni)}</CheckItem>
              <CheckItem>Голч дүн, сургалтын төлөвлөгөө</CheckItem>
              {fromMongolia && <CheckItem>D-2 визийн бичиг баримт</CheckItem>}
            </Card>
            <Deadlines deadlines={uni.deadlines} />
          </>
        )}

        {tab === 'dorm' && (
          <Card style={{ flexDirection: 'row', gap: 12, alignItems: 'flex-start' }}>
            <Icon icon={BedDouble} size={22} color="primary" />
            <View style={{ flex: 1, gap: 4 }}>
              <Text variant="bodyBold" color="primary">
                {uni.hasDorm ? 'Сургуулийн дотуур байр' : 'Дотуур байргүй'}
              </Text>
              <Text variant="body" color="textMuted">
                {uni.hasDorm
                  ? `Гадаад оюутанд зориулсан байр${uni.dormNote ? ` · ${uni.dormNote}` : ''}. Байрны төлбөр: ₩ [дүн] / улирал.`
                  : 'Зөвлөх тань сургуулийн ойролцоох байр хайхад тусална.'}
              </Text>
            </View>
          </Card>
        )}
      </View>
    </Screen>
  );
}

function Deadlines({ deadlines }: { deadlines: { label: string; date: string }[] }) {
  return (
    <Card padding={14} style={{ gap: 2 }}>
      <Text variant="bodyBold" color="primary" style={{ marginBottom: 4 }}>
        Элсэлтийн хуваарь · 2027
      </Text>
      {deadlines.map((d, i) => (
        <KeyValueRow key={d.label} label={d.label} value={d.date} strong divider={i < deadlines.length - 1} />
      ))}
    </Card>
  );
}

function VisaLink() {
  return (
    <Pressable accessibilityRole="link" onPress={() => openSoon('D-2 визийн мэдээлэл')} style={styles.visa}>
      <Icon icon={FileText} size={18} color={palette.eggshellText} />
      <Text variant="caption" color={palette.eggshellTextDeep} style={{ flex: 1 }}>
        <Text variant="captionStrong" color="primary" style={{ fontFamily: 'Inter_700Bold' }}>
          D-2 виз:
        </Text>{' '}
        энэ сургуульд элсэхэд шаардлагатай материал ›
      </Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  cover: { alignItems: 'center', justifyContent: 'center', gap: 6 },
  coverBar: { position: 'absolute', left: 16, right: 16, flexDirection: 'row', justifyContent: 'space-between' },
  pad: { paddingHorizontal: 20, gap: 6 },
  grid: { gap: 8 },
  gridRow: { flexDirection: 'row', gap: 8 },
  rowBetween: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' },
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
  visa: { backgroundColor: palette.eggshell, borderRadius: radius.xl, paddingVertical: 12, paddingHorizontal: 14, flexDirection: 'row', gap: 10, alignItems: 'center' },
});
