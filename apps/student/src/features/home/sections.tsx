import type { TrainingMe } from '@eduline/api';
import { router } from 'expo-router';
import { Building2, Calendar, ChartColumn, ChevronRight, Clock, Newspaper, Smartphone } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, Image, Pressable, ScrollView, StyleSheet, View } from 'react-native';

import { useLanguageSchools, useUniversities } from '@/data/hooks';
import { useFeed } from '@/features/news/api';
import { formatDate, postMeta } from '@/features/news/components';
import { dayLabel, hasNumber, isOpen, monthLabel, useKtHome, whenLabel, won } from '@/features/partners/kt';
import { koreanCities } from '@/data/mock/languageSchools';
import type { User } from '@/data/types';
import { trackStep, type ApplicationTrack } from '@/features/applications/applications';
import { getHomeCopy, journeyLabels, topikSummary } from '@/features/group';
import { useTrainingCourses } from '@/features/training/api';
import { deriveTrainingJourney } from '@/features/training/journey';
import { UniversityMiniCard } from '@/features/universities/components';
import { admission, fmtDate, homePicks } from '@/features/universities/logic';
import { useReloadOnFocus } from '@/lib/useGet';
import { mascots, palette, radius, screen } from '@/theme';
import { Card, Chip, Icon, IconTile, JourneyStepper, QuickActions, QuickActionTile, SectionHeader, Tag, Text, type TagTone } from '@/ui';

import { openSoon } from './navigation';

/* ───────────── Shared sections ───────────── */

export function JourneyCard({
  user,
  trainingMe,
  loading = false,
  tracks = [],
}: {
  user: User;
  trainingMe?: TrainingMe | null;
  loading?: boolean;
  tracks?: ApplicationTrack[];
}) {
  if (loading && user.group === 'academy' && !trainingMe) {
    return (
      <Card style={{ gap: 14 }}>
        <SectionHeader title="Таны аялал" action="Дэлгэрэнгүй ›" variant="card" onAction={() => router.navigate('/journey')} />
        <ActivityIndicator color={palette.navy} style={{ paddingVertical: 10 }} />
      </Card>
    );
  }
  // After the contract (language / higher): the first track's milestones, as in HomeHero.
  const after = user.group === 'academy' ? undefined : tracks[0];
  const labels = after ? after.milestones.map((m) => m.title) : journeyLabels(user.group);
  const current = after
    ? trackStep(after)
    : user.group === 'academy'
      ? deriveTrainingJourney(trainingMe, user).currentStep
      : user.journeyStep;
  return (
    <Card style={{ gap: 14 }}>
      <SectionHeader title="Таны аялал" action="Дэлгэрэнгүй ›" variant="card" onAction={() => router.navigate('/journey')} />
      <JourneyStepper labels={labels} current={current} />
    </Card>
  );
}

export function HomeQuickActions({ user }: { user: User }) {
  const { quickActions } = getHomeCopy(user);
  return (
    <QuickActions>
      {quickActions.map((a) => (
        <QuickActionTile key={a.label} icon={a.icon} label={a.label} bg={a.bg} fg={a.fg} onPress={() => (a.href ? router.navigate(a.href) : openSoon(a.soonTitle))} />
      ))}
    </QuickActions>
  );
}

/** Newest post from the feed (M40); opens the news list. Hidden until there is one. */
export function NewsRow() {
  const { items } = useFeed('', 1);
  const news = items[0];
  if (!news) return null;
  return (
    <Card padding={14} onPress={() => router.push('/news')} style={styles.newsRow} accessibilityLabel={news.title}>
      <IconTile icon={Newspaper} size={64} radius={12} iconSize={24} />
      <View style={{ flex: 1, gap: 4 }}>
        <Text variant="small" color="textMuted">
          {postMeta(news.kind).label} · {formatDate(news.publishedAt)}
        </Text>
        <Text variant="bodyLgStrong" color="primary" style={{ fontFamily: 'Inter_700Bold' }} numberOfLines={2}>
          {news.title}
        </Text>
      </View>
    </Card>
  );
}

/** Horizontal carousel that bleeds to the screen edges. */
function Carousel({ children }: { children: React.ReactNode }) {
  return (
    <ScrollView
      horizontal
      showsHorizontalScrollIndicator={false}
      style={{ marginHorizontal: -screen.paddingX }}
      contentContainerStyle={{ paddingHorizontal: screen.paddingX, gap: 12 }}>
      {children}
    </ScrollView>
  );
}

/** Tinted promo banner (level test, KT partner, quiz). */
function PromoBanner({
  kicker,
  kickerColor,
  title,
  body,
  bodyColor,
  tint,
  right,
  onPress,
}: {
  kicker: string;
  kickerColor: string;
  title: string;
  body: string;
  bodyColor: string;
  tint: string;
  right: React.ReactNode;
  onPress: () => void;
}) {
  return (
    <Pressable accessibilityRole="button" onPress={onPress} style={({ pressed }) => [styles.promo, { backgroundColor: tint }, pressed && { opacity: 0.85 }]}>
      <View style={{ flex: 1, gap: 4 }}>
        <Text variant="kicker" color={kickerColor}>
          {kicker}
        </Text>
        <Text variant="title" color="primary">
          {title}
        </Text>
        <Text variant="caption" color={bodyColor}>
          {body}
        </Text>
      </View>
      {right}
    </Pressable>
  );
}

/** TOPIK level test (language prep + training centre students). Not built yet. */
function TopikTestBanner() {
  return (
    <PromoBanner
      kicker="Удахгүй · TOPIK"
      kickerColor={palette.purple}
      title="TOPIK түвшин тогтоох тест"
      body="Солонгос хэлний түвшнээ шалгаад тохирох анги, сургуулиа олоорой."
      bodyColor="#3A2E5C"
      tint={palette.purpleSoft}
      onPress={() => openSoon('TOPIK түвшин тогтоох тест')}
      right={<IconTile icon={ChartColumn} size={44} bg={palette.purple} fg={palette.white} iconSize={20} />}
    />
  );
}

/**
 * KT (students heading to or living in Korea) → M42. Follows the student's KT screen: a bill still to pay, the
 * open request, their number, else the plans. Hidden before an Eduline contract, as the design asks.
 */
function KtBanner() {
  const { data, error, reload } = useKtHome();
  useReloadOnFocus(reload);
  if (!data && !error) return null;
  const deal = data?.deal ?? null;
  const bill = data?.bill && data.bill.state === 'due' && !data.bill.nothingToPay ? data.bill : null;
  if (data && !deal && !bill && data.request.reason === 'no_contract') return null;

  let title = 'Солонгос дугаар, утас түрээс';
  let body = 'Ирэхээсээ өмнө бэлдчихээрэй';
  if (bill) {
    title = `KT-ийн ${monthLabel(bill.billMonth)}ын төлбөр`;
    body = bill.overdue ? `${won(bill.amountKrw)} · хугацаа хэтэрсэн` : `${won(bill.amountKrw)}${bill.dueOn ? ` · ${dayLabel(bill.dueOn)}-нд` : ''}`;
  } else if (isOpen(deal)) {
    title = 'KT дугаарын хүсэлт';
    body =
      deal.status === 'requested'
        ? 'Агент уулзалт товлохыг хүлээж байна'
        : deal.status === 'visit_booked'
          ? `Уулзалт: ${whenLabel(deal.visitAt)}`
          : 'SIM гардуулахыг хүлээж байна';
  } else if (hasNumber(deal) && deal.koreanNumber) {
    title = 'Миний KT дугаар';
    body = deal.koreanNumber;
  }

  return (
    <PromoBanner
      kicker="Хамтрагч · KT"
      kickerColor={palette.navy}
      title={title}
      body={body}
      bodyColor="#3A4A6B"
      tint={bill?.overdue ? palette.redSoft : palette.blueSoft}
      onPress={() => router.push('/partners/kt')}
      right={
        <View style={styles.ktRight}>
          <IconTile icon={Smartphone} size={48} bg={palette.white} fg={palette.navy} iconSize={22} radius={14} />
          <Icon icon={ChevronRight} size={20} color="primary" />
        </View>
      }
    />
  );
}

/* ───────────── Academy (M09) ───────────── */

const accessStateMeta: Record<string, { label: string; tone: TagTone; tint: string }> = {
  enrolled: { label: 'Суралцаж буй', tone: 'primary', tint: palette.blueSoft },
  eligible: { label: 'Нээлттэй', tone: 'success', tint: palette.greenSoft },
  completed: { label: 'Дууссан', tone: 'info', tint: palette.greenSoft },
  locked: { label: 'Түгжээтэй', tone: 'neutral', tint: palette.eggshell },
};

export function AcademySections({ user: _user, trainingMe: me }: { user: User; trainingMe?: TrainingMe | null }) {
  const { courses, reload: reloadCourses } = useTrainingCourses();
  useReloadOnFocus(reloadCourses);

  const activeEnrollment = me?.enrollments.find(
    (en) => en.enrollmentStatus === 'active' || en.enrollmentStatus === 'pending' || en.enrollmentStatus === 'paused',
  );
  const graduated = me?.eligibility.source === 'exam_passed' && !me.eligibility.eligibleCourseId;
  const eligibleCode = me?.eligibility.eligibleLevelCode;
  const hasOpenAssessment =
    me?.latestAssessment?.status === 'requested' || me?.latestAssessment?.status === 'scheduled';

  const bannerKicker = activeEnrollment
    ? activeEnrollment.enrollmentStatus === 'active'
      ? 'Миний сургалт'
      : activeEnrollment.enrollmentStatus === 'paused'
        ? 'Түр зогссон'
        : 'Бүртгэл хүлээгдэж буй'
    : graduated
      ? 'Хөтөлбөр дууссан'
      : eligibleCode
        ? 'Бүртгэл нээлттэй'
        : 'Алхам 1';
  const bannerTitle = activeEnrollment
    ? `${activeEnrollment.levelCode ?? activeEnrollment.courseTitle} · ${activeEnrollment.className}`
    : graduated
      ? 'Бүх түвшний хөтөлбөр амжилттай дууссан'
      : eligibleCode
        ? `${eligibleCode} түвшин нээлттэй байна`
        : hasOpenAssessment
          ? 'Түвшин тогтоох хүсэлт илгээгдсэн'
          : 'Түвшин тогтоох шалгалт';
  const bannerBody = activeEnrollment
    ? 'Хичээлийн хуваарь, ирц болон бүлгийн явцаа Хөтөлбөр хэсгээс хараарай.'
    : graduated
      ? 'Баяр хүргэе! Сургалтын ахиц, ирцийн түүхээ Хөтөлбөр хэсгээс харж болно.'
      : eligibleCode
        ? 'Өөрт тохирох хичээлийн хуваарьтай ангиа сонгож бүртгүүлээрэй.'
        : hasOpenAssessment
          ? 'Багш цаг эсвэл онлайн шалгалтын холбоос товлосны дараа энд харагдана.'
          : 'Багштай танхимаар уулзах эсвэл онлайн шалгалт өгч түвшнээ тогтоолгоорой.';

  return (
    <>
      <View style={{ gap: 12 }}>
        <SectionHeader
          title="Солонгос хэлний хөтөлбөр"
          subtitle="Нэгдсэн сурах бичгийн дараалсан түвшнүүд"
          action="Бүгд"
          onAction={() => router.navigate('/choose')}
        />
        <Carousel>
          {courses.map((c) => {
            const meta = accessStateMeta[c.accessState ?? 'locked'] ?? accessStateMeta.locked;
            return (
              <Card
                key={c.id}
                padding={0}
                onPress={() => router.push({ pathname: '/training/register', params: { courseId: c.id } })}
                style={styles.courseCard}
                accessibilityLabel={c.title}>
                <View style={[styles.courseTop, { backgroundColor: meta.tint }]}>
                  <View style={styles.courseTopRow}>
                    {c.levelCode && <Tag label={c.levelCode} tone="primary" size="sm" />}
                    <Tag label={meta.label} tone={meta.tone} size="sm" />
                  </View>
                </View>
                <View style={styles.cardBody}>
                  <Text variant="title" color="primary" numberOfLines={2}>
                    {c.title}
                  </Text>
                  <Text variant="caption" color="textMuted" numberOfLines={2}>
                    {c.description || `${c.stepCount} үндсэн бүлэг`}
                  </Text>
                  <Text variant="smallStrong" style={{ fontFamily: 'Inter_600SemiBold' }}>
                    {c.openClassCount > 0 ? `${c.openClassCount} нээлттэй анги` : `${c.stepCount} бүлэг`}
                  </Text>
                </View>
              </Card>
            );
          })}
        </Carousel>
      </View>

      <PromoBanner
        kicker={bannerKicker}
        kickerColor={palette.eggshellText}
        title={bannerTitle}
        body={bannerBody}
        bodyColor={palette.eggshellTextDeep}
        tint={palette.eggshell}
        onPress={() => (activeEnrollment || graduated ? router.navigate('/choose') : router.push('/training/register'))}
        right={<IconTile icon={Calendar} size={44} bg={palette.navy} fg={palette.white} iconSize={20} />}
      />

      <NewsRow />
    </>
  );
}

/* ───────────── Language school (M10) ───────────── */

export function LanguageSections({ user }: { user: User }) {
  const [city, setCity] = useState<string>(koreanCities[0]);
  const { data: schools } = useLanguageSchools(city);

  return (
    <>
      <View style={{ gap: 12 }}>
        <SectionHeader title="Хотоор харах" action="Бүгд" onAction={() => router.navigate('/choose')} />
        <ScrollView
          horizontal
          showsHorizontalScrollIndicator={false}
          style={{ marginHorizontal: -screen.paddingX }}
          contentContainerStyle={{ paddingHorizontal: screen.paddingX, gap: 8 }}>
          {koreanCities.map((c) => (
            <Chip key={c} label={c} selected={city === c} onPress={() => setCity(c)} />
          ))}
        </ScrollView>
        {schools.map((s) => (
          <Card key={s.id} padding={12} onPress={() => router.push({ pathname: '/language-schools/[id]', params: { id: s.id } })} style={styles.schoolCard} accessibilityLabel={s.name}>
            <View style={[styles.schoolThumb, { backgroundColor: s.tint }]}>
              <Icon icon={Building2} size={28} color="primary" />
            </View>
            <View style={{ flex: 1, gap: 5 }}>
              <Text variant="bodyLgStrong" color="primary" style={{ fontFamily: 'Inter_700Bold', lineHeight: 20 }}>
                {s.name}
              </Text>
              <Text variant="caption" color="textMuted">
                {s.city} · {s.district}
              </Text>
              <View style={styles.tags}>
                {s.tags.map((t) => (
                  <Tag key={t.label} label={t.label} tone={t.tone} />
                ))}
              </View>
            </View>
          </Card>
        ))}
      </View>

      <TopikTestBanner />

      <KtBanner />

      <NewsRow />
    </>
  );
}

/* ───────────── Higher education (M11) ───────────── */

export function HigherSections({ user }: { user: User }) {
  const { data: all } = useUniversities();
  const unis = homePicks(all, user);
  const deadlines = unis.map((u) => admission(u).nextDeadline).filter((d): d is string => !!d).sort();
  return (
    <>
      <View style={styles.notice}>
        <Icon icon={Clock} size={18} color={palette.eggshellText} />
        <Text variant="caption" color="#5C3B00" style={{ flex: 1 }}>
          <Text variant="captionStrong" color="#5C3B00" style={{ fontFamily: 'Inter_700Bold' }}>
            2027 хаврын элсэлт
          </Text>{' '}
          {deadlines.length ? `— ойрын эцсийн хугацаа ${fmtDate(deadlines[0])}.` : '— шинэ шатууд удахгүй нээгдэнэ.'}
        </Text>
      </View>

      <View style={{ gap: 12 }}>
        <SectionHeader title="Танд тохирох их сургуулиуд" subtitle={topikSummary(user)} action="Бүгд" onAction={() => router.navigate('/choose')} />
        <Carousel>
          {unis.map((u) => (
            <UniversityMiniCard key={u.id} university={u} user={user} />
          ))}
        </Carousel>
      </View>

      <PromoBanner
        kicker="5 минут · 15 асуулт"
        kickerColor={palette.greenText}
        title="Ямар мэргэжил танд тохирох вэ?"
        body="Сонирхолдоо тохирох мэргэжил, хөтөлбөрөө олоорой."
        bodyColor="#2B3A1E"
        tint={palette.greenSoft}
        onPress={() => openSoon('Мэргэжлийн тест')}
        right={<Image source={mascots.language} style={{ height: 78, width: 70 }} resizeMode="contain" />}
      />

      <KtBanner />

      <NewsRow />
    </>
  );
}

const styles = StyleSheet.create({
  newsRow: { flexDirection: 'row', alignItems: 'center', gap: 12 },
  promo: { borderRadius: radius.lgCard, padding: 16, flexDirection: 'row', alignItems: 'center', gap: 12 },
  courseCard: { width: 210, overflow: 'hidden' },
  courseTop: { height: 74, padding: 10, justifyContent: 'flex-start' },
  courseTopRow: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 6 },
  cardBody: { padding: 12, gap: 6 },
  schoolCard: { flexDirection: 'row', gap: 12 },
  schoolThumb: { width: 84, height: 84, borderRadius: radius.lg, alignItems: 'center', justifyContent: 'center' },
  tags: { flexDirection: 'row', flexWrap: 'wrap', gap: 6 },
  ktRight: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  notice: { backgroundColor: palette.amberSoft, borderRadius: radius.xl, paddingVertical: 12, paddingHorizontal: 14, flexDirection: 'row', gap: 10, alignItems: 'center' },
});
