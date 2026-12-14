import { useLocalSearchParams } from 'expo-router';
import { ArrowLeft, ArrowRight, FileText, MessageSquare, Search, Share2 } from 'lucide-react-native';
import { useState } from 'react';
import { Pressable, Share, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { useUniversity, useUniversityDetail } from '@/data/hooks';
import { findUniversity } from '@/data/universityData';
import { openSoon } from '@/features/home/navigation';
import { goBack } from '@/features/navigation';
import { SaveButton } from '@/features/saved/SaveButton';
import { goToUniversity, ProgramRow, StatusTag, UniBanner, UniLogo } from '@/features/universities/components';
import { DormList, LanguageGlance, MapLinks, OverviewGroups, Rounds, ScholarshipList, TuitionList } from '@/features/universities/detailSections';
import { documentCount, SchoolDocumentList, useSchoolDocuments } from '@/features/universities/documents';
import {
  admission,
  agencyLabel,
  daysLeftLabel,
  filterPrograms,
  fmtDate,
  interviewLabel,
  krw,
  levelLabel,
  regionLabel,
  topikShort,
  tuitionRange,
  type TrackFilter,
} from '@/features/universities/logic';
import { useSession } from '@/state/session';
import { palette, radius } from '@/theme';
import { Button, Card, Chip, FactTile, Icon, IconButton, Screen, ScreenHeader, Tag, Text, TextField, UnderlineTabs } from '@/ui';

type Tab = 'overview' | 'programs' | 'documents' | 'tuition' | 'scholarship' | 'dorm';
const PAGE = 30;

const trackLabels: Record<Exclude<TrackFilter, 'all'>, string> = { ko: 'Солонгос', en: 'Англи', zh: 'Хятад' };

/** M19 — Их сургуулийн профайл */
export default function UniversityScreen() {
  const { id, tab: initialTab } = useLocalSearchParams<{ id: string; tab?: Tab }>();
  const user = useSession((s) => s.user);
  const { data: uni, isLoading: uniLoading, error: listError } = useUniversity(id);
  const { data: detail, isLoading: detailLoading, error: detailError } = useUniversityDetail(id);
  const documents = useSchoolDocuments(uni);
  const [tab, setTab] = useState<Tab>(initialTab ?? 'overview');
  const [query, setQuery] = useState('');
  const [track, setTrack] = useState<TrackFilter>('all');
  const [limit, setLimit] = useState(PAGE);
  const insets = useSafeAreaInsets();

  if (!user) return null;
  if (!uni || !detail) {
    const loading = (uniLoading || detailLoading) && !listError && detailError !== 'not_found';
    const failed = listError || detailError === 'error';
    return (
      <Screen header={<ScreenHeader title={loading ? '' : failed ? 'Ачаалж чадсангүй' : 'Олдсонгүй'} onBack={() => goBack('/choose')} />}>
        <Text variant="bodyLg" color="textMuted">
          {loading
            ? 'Ачаалж байна…'
            : failed
              ? 'Сургуулийн мэдээллийг ачаалж чадсангүй. Интернэт холболтоо шалгаад дахин оролдоно уу.'
              : 'Энэ сургуулийн мэдээлэл олдсонгүй.'}
        </Text>
      </Screen>
    );
  }

  const fromMongolia = user.applyFrom === 'mn';
  const { nextDeadline } = admission(uni);
  const related = uni.related.map(findUniversity).filter((r) => r != null);
  const programs = filterPrograms(detail.programs, query, track);
  const tracks = (['ko', 'en', 'zh'] as const).filter((t) => detail.programs.some((p) => p.langs.includes(t)));

  const tabs: { value: Tab; label: string }[] = [
    { value: 'overview', label: 'Тойм' },
    { value: 'programs', label: `Хөтөлбөр · ${detail.programs.length}` },
    // Shown once the university has a list (or when a link opened this tab).
    ...(documents.status === 'ready' || tab === 'documents'
      ? [{ value: 'documents' as const, label: documents.status === 'ready' ? `Бичиг баримт · ${documentCount(documents.data)}` : 'Бичиг баримт' }]
      : []),
    { value: 'tuition', label: 'Төлбөр' },
    { value: 'scholarship', label: `Тэтгэлэг · ${detail.scholarships.length}` },
    { value: 'dorm', label: 'Байр' },
  ];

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
          <Button label={tab === 'programs' ? 'Жагсаалтаас хөтөлбөрөө сонгоно уу' : 'Хөтөлбөр сонгох'} flex disabled={tab === 'programs'} onPress={() => setTab('programs')} />
        </View>
      }>
      <UniBanner university={uni} height={170 + insets.top}>
        <View style={[styles.coverBar, { top: insets.top + 12 }]}>
          <IconButton icon={ArrowLeft} variant="plain" accessibilityLabel="Буцах" onPress={() => goBack('/choose')} />
          <View style={{ flexDirection: 'row', gap: 8 }}>
            <IconButton icon={Share2} variant="plain" accessibilityLabel="Хуваалцах" onPress={() => Share.share({ message: `${uni.name} · Eduline` })} />
            <SaveButton id={uni.id} variant="square" />
          </View>
        </View>
      </UniBanner>

      <View style={[styles.pad, { marginTop: -38 }]}>
        <UniLogo university={uni} size={64} />
        <Text variant="h2" style={{ fontSize: 24, lineHeight: 30, marginTop: 6 }}>
          {uni.name}
        </Text>
        <Text variant="body" color="textMuted">
          {[uni.koreanName, uni.campus].filter(Boolean).join(' · ')}
        </Text>
        <View style={styles.tags}>
          <Tag label={levelLabel[uni.level]} tone="primary" size="sm" />
          <StatusTag university={uni} size="sm" />
          <Tag label={regionLabel[uni.region]} tone="neutral" size="sm" />
          {uni.womenOnly && <Tag label="Зөвхөн эмэгтэй" tone="purple" size="sm" />}
        </View>
        <MapLinks university={uni} />
      </View>

      <View style={[styles.pad, styles.grid]}>
        <View style={styles.gridRow}>
          <FactTile tint={palette.amberSoft} label="Дараагийн эцсийн хугацаа" value={nextDeadline ? `${fmtDate(nextDeadline)}${daysLeftLabel(nextDeadline) ? `\n${daysLeftLabel(nextDeadline)}` : ''}` : 'Нээлттэй шат алга'} />
          <FactTile tint={palette.eggshell} label="Улирлын төлбөр" value={tuitionRange(uni)} />
        </View>
        <View style={styles.gridRow}>
          <FactTile tint={palette.blueSoft} label="Хэлний шаардлага" value={topikShort(uni.lang)} />
          <FactTile tint={palette.greenSoft} label="Хамгийн их тэтгэлэг" value={uni.scholMax ? `${uni.scholMax}%` : '—'} />
        </View>
        <View style={styles.gridRow}>
          <FactTile label="Өргөдлийн хураамж" value={uni.appFee ? krw(uni.appFee) : '—'} />
          <FactTile label="Зуучлалын хөлс (Eduline)" value={agencyLabel(uni)} />
        </View>
        {related.map((r) => (
          <Pressable key={r.id} accessibilityRole="link" onPress={() => goToUniversity(r.id)} style={styles.related}>
            <Text variant="captionStrong" color="primary" style={{ flex: 1 }}>
              {r.level === 'grad' ? 'Магистр, докторын хуудас' : r.level === 'college' ? 'Коллежийн хуудас' : 'Бакалаврын хуудас'}
            </Text>
            <Icon icon={ArrowRight} size={16} color="primary" />
          </Pressable>
        ))}
      </View>

      <UnderlineTabs tabs={tabs} value={tab} onChange={setTab} />

      <View style={[styles.pad, { gap: 14 }]}>
        {tab === 'overview' && (
          <>
            <LanguageGlance university={uni} />
            <Rounds university={uni} />
            <Card padding={14}>
              <Text variant="caption" color="textMuted">
                {interviewLabel[uni.interview]}
              </Text>
            </Card>
            <OverviewGroups detail={detail} />
            {fromMongolia && <VisaLink />}
          </>
        )}

        {tab === 'programs' && (
          <>
            <TextField
              placeholder="Хөтөлбөр хайх"
              value={query}
              onChangeText={(q) => {
                setQuery(q);
                setLimit(PAGE);
              }}
              accessibilityLabel="Хөтөлбөр хайх"
              left={<Icon icon={Search} size={18} color="textMuted" />}
            />
            {tracks.length > 1 && (
              <View style={styles.tags}>
                <Chip label="Бүх хэл" selected={track === 'all'} onPress={() => setTrack('all')} />
                {tracks.map((t) => (
                  <Chip key={t} label={trackLabels[t]} selected={track === t} onPress={() => setTrack(t)} />
                ))}
              </View>
            )}
            <Text variant="caption" color="textMuted">
              {programs.length} хөтөлбөр
            </Text>
            {programs.length ? (
              <Card padding={0} style={{ overflow: 'hidden' }}>
                {programs.slice(0, limit).map((p, i, arr) => (
                  <ProgramRow key={p.id} program={p} divider={i < arr.length - 1} />
                ))}
              </Card>
            ) : (
              <Text variant="body" color="textMuted">
                Тохирох хөтөлбөр алга.
              </Text>
            )}
            {programs.length > limit && <Button label={`Цааш үзэх · ${programs.length - limit}`} variant="outline" onPress={() => setLimit((n) => n + PAGE)} />}
          </>
        )}

        {tab === 'documents' && <SchoolDocumentList state={documents} />}
        {tab === 'tuition' && <TuitionList detail={detail} />}
        {tab === 'scholarship' && <ScholarshipList scholarships={detail.scholarships} />}
        {tab === 'dorm' && <DormList detail={detail} />}
      </View>
    </Screen>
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
  coverBar: { position: 'absolute', left: 16, right: 16, flexDirection: 'row', justifyContent: 'space-between' },
  pad: { paddingHorizontal: 20, gap: 6 },
  tags: { flexDirection: 'row', flexWrap: 'wrap', gap: 6, marginVertical: 4 },
  grid: { gap: 8 },
  gridRow: { flexDirection: 'row', gap: 8 },
  related: { flexDirection: 'row', alignItems: 'center', borderWidth: 1, borderColor: palette.lineStrong, borderRadius: radius.xl, paddingHorizontal: 14, height: 44 },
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
