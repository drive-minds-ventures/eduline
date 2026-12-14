import { router, useLocalSearchParams } from 'expo-router';
import { ArrowLeft, Check, Clock, MessageSquare, TriangleAlert, type LucideIcon } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';

import { useProgram, useUniFields, useUniversityDetail } from '@/data/hooks';
import { openSoon } from '@/features/home/navigation';
import { goBack } from '@/features/navigation';
import { SaveButton } from '@/features/saved/SaveButton';
import { goToUniversity } from '@/features/universities/components';
import { LanguageGlance, Rounds, ScholarshipList } from '@/features/universities/detailSections';
import {
  admission,
  agencyLabel,
  daysLeftLabel,
  fmtDate,
  krw,
  levelLabel,
  programDegrees,
  programLanguage,
  programName,
  programRequirements,
  programTuition,
  type RequirementCheck,
  type RequirementStatus,
} from '@/features/universities/logic';
import { useSession } from '@/state/session';
import { palette, radius } from '@/theme';
import { Button, Card, FactTile, Icon, IconButton, Screen, Tag, Text } from '@/ui';

/** M20 — Хөтөлбөрийн дэлгэрэнгүй */
export default function ProgramScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const user = useSession((s) => s.user);
  const choose = useSession((s) => s.choose);
  const { data: found, isLoading, error } = useProgram(id);
  const { data: detail } = useUniversityDetail(found?.university.id);
  const { data: fields } = useUniFields();

  if (!user) return null;
  if (!found || !detail) {
    return (
      <Screen header={<Header />}>
        <Text variant="bodyLg" color="textMuted">
          {isLoading || (found && !detail)
            ? 'Ачаалж байна…'
            : error === 'error'
              ? 'Хөтөлбөрийн мэдээллийг ачаалж чадсангүй. Интернэт холболтоо шалгаад дахин оролдоно уу.'
              : 'Энэ хөтөлбөрийн мэдээлэл олдсонгүй.'}
        </Text>
      </Screen>
    );
  }

  const { program: p, university: uni } = found;
  const field = p.field ? fields[p.field] : undefined;
  const { nextDeadline } = admission(uni);
  const chosen = user.choice?.kind === 'program' && user.choice.programId === p.id;
  const onChoose = () => {
    choose({ kind: 'program', universityId: uni.id, programId: p.id });
    router.dismissAll();
    router.navigate('/journey');
  };

  const facts: [string, string | undefined][] = [
    ['Факультет / салбар', p.college],
    ['Сургалтын хэл', p.track],
    ['Зэрэг', programDegrees(p) || undefined],
    ['1-р курс элсүүлэх', p.freshman === 'Y' ? 'Тийм' : p.freshman === 'N' ? 'Үгүй' : undefined],
    ['Шилжилт', p.transfer === 'Y' ? 'Тийм' : p.transfer === 'N' ? 'Үгүй' : undefined],
    ['Шалгаруулалт', p.selection],
    ['Хэлний шаардлага', p.language],
    ['Тэмдэглэл', p.notes],
  ];

  return (
    <Screen
      header={<Header saveId={p.id} />}
      gap={16}
      footer={
        <View style={styles.footer}>
          <Pressable accessibilityRole="button" accessibilityLabel="Зөвлөхөөс асуух" onPress={() => openSoon('Зөвлөхтэй чат')} style={styles.chatBtn}>
            <Icon icon={MessageSquare} size={22} color="primary" />
          </Pressable>
          {chosen ? (
            <Button label="Сонгосон · Үйл явц руу" variant="accent" iconLeft={Check} flex onPress={() => router.navigate('/journey')} />
          ) : (
            <Button label="Энэ хөтөлбөрийг сонгох" flex onPress={onChoose} />
          )}
        </View>
      }>
      <View style={{ gap: 6 }}>
        <Pressable accessibilityRole="link" onPress={() => goToUniversity(uni.id)}>
          <Text variant="captionStrong" color="success">
            {uni.name} · {levelLabel[uni.level]} ›
          </Text>
        </Pressable>
        <Text variant="h1">{programName(p)}</Text>
        {p.nameMn && p.nameMn !== p.name && (
          <Text variant="caption" color="textMuted">
            {p.name}
          </Text>
        )}
        {field && (
          <View style={{ flexDirection: 'row' }}>
            <Tag label={field.title} tone="info" size="sm" />
          </View>
        )}
      </View>

      <View style={styles.facts}>
        <FactTile label="Төлбөр / улирал" value={programTuition(uni, p)} />
        <FactTile label="Эцсийн хугацаа" value={nextDeadline ? `${fmtDate(nextDeadline)}${daysLeftLabel(nextDeadline) ? `\n${daysLeftLabel(nextDeadline)}` : ''}` : 'Нээлттэй шат алга'} />
      </View>
      <View style={styles.facts}>
        <FactTile label="Хэл" value={programLanguage(uni, p)} />
        <FactTile label="Өргөдөл / зуучлал" value={`${uni.appFee ? krw(uni.appFee) : '—'} / ${agencyLabel(uni)}`} />
      </View>

      <Requirements checks={programRequirements(uni, detail, p, user)} />

      <Card padding={16} style={{ gap: 10 }}>
        <Text variant="bodyBold" color="primary">
          Энэ хөтөлбөрийн элсэлтийн мэдээлэл
        </Text>
        {facts
          .filter(([, v]) => v)
          .map(([k, v]) => (
            <View key={k} style={{ gap: 1 }}>
              <Text variant="small" color="textMuted">
                {k}
              </Text>
              <Text variant="body">{v}</Text>
            </View>
          ))}
      </Card>

      {field && (
        <Card padding={16} style={{ gap: 10 }}>
          <Text variant="bodyBold" color="primary">
            Энэ мэргэжил юу судалдаг вэ?
          </Text>
          <Text variant="body">{field.about}</Text>
          {field.suits && (
            <View style={[styles.callout, { backgroundColor: palette.blueSoft }]}>
              <Text variant="captionStrong" color="primary">
                Хэнд тохиромжтой вэ?
              </Text>
              <Text variant="caption">{field.suits}</Text>
            </View>
          )}
          {field.korea && (
            <View style={[styles.callout, { backgroundColor: palette.greenSoft }]}>
              <Text variant="captionStrong" color="primary">
                Солонгост суралцах нь
              </Text>
              <Text variant="caption">{field.korea}</Text>
            </View>
          )}
          <Text variant="bodyBold" color="primary" style={{ marginTop: 4 }}>
            Жишээ хичээлүүд
          </Text>
          <Text variant="small" color="textMuted">
            Энэ салбарын ерөнхий жишээ — тухайн хөтөлбөрийн бодит хичээл биш.
          </Text>
          <View style={styles.wrap}>
            {field.courses.map((c) => (
              <Tag key={c} label={c} tone="neutral" size="sm" />
            ))}
          </View>
          <Text variant="bodyBold" color="primary" style={{ marginTop: 4 }}>
            Ажлын боломж
          </Text>
          <View style={styles.wrap}>
            {field.careers.map((c) => (
              <Tag key={c} label={c} tone="success" size="sm" />
            ))}
          </View>
        </Card>
      )}

      <LanguageGlance university={uni} />
      <Rounds university={uni} />

      <View style={{ gap: 10 }}>
        <Text variant="h4">Тэтгэлэг</Text>
        <ScholarshipList scholarships={detail.scholarships} />
      </View>
    </Screen>
  );
}

function Header({ saveId }: { saveId?: string }) {
  return (
    <View style={styles.header}>
      <IconButton icon={ArrowLeft} accessibilityLabel="Буцах" onPress={() => goBack('/choose')} />
      {saveId && (
        <View style={styles.saveWrap}>
          <SaveButton kind="program" id={saveId} variant="square" />
        </View>
      )}
    </View>
  );
}

const statusVisual: Record<RequirementStatus, { icon: LucideIcon; bg: string; fg: string; text: string }> = {
  ok: { icon: Check, bg: palette.lime, fg: palette.navy, text: palette.slate },
  warn: { icon: TriangleAlert, bg: palette.amberSoft, fg: palette.amberText, text: palette.amberText },
  pending: { icon: Clock, bg: palette.divider, fg: palette.slate, text: palette.slate },
};

/** "Элсэлтийн шаардлага ба таны байдал" — each requirement checked against the student. */
function Requirements({ checks }: { checks: RequirementCheck[] }) {
  return (
    <Card padding={0} style={{ paddingHorizontal: 16, paddingVertical: 4 }}>
      <Text variant="bodyBold" color="primary" style={{ paddingTop: 12, paddingBottom: 4 }}>
        Элсэлтийн шаардлага ба таны байдал
      </Text>
      {checks.map((req, i) => {
        const v = statusVisual[req.status];
        return (
          <View key={req.title} style={[styles.req, i < checks.length - 1 && styles.reqDivider]}>
            <View style={[styles.reqDot, { backgroundColor: v.bg }]}>
              <Icon icon={v.icon} size={14} color={v.fg} strokeWidth={req.status === 'ok' ? 3 : 2.4} />
            </View>
            <View style={{ flex: 1, gap: 2 }}>
              <Text variant="bodyBold">{req.title}</Text>
              <Text variant="caption" color={v.text}>
                {req.detail}
              </Text>
            </View>
          </View>
        );
      })}
    </Card>
  );
}

const styles = StyleSheet.create({
  header: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', paddingHorizontal: 20, paddingTop: 8 },
  saveWrap: { borderWidth: 1, borderColor: palette.line, borderRadius: radius.lg },
  facts: { flexDirection: 'row', gap: 8 },
  callout: { borderRadius: radius.lg, padding: 12, gap: 2 },
  wrap: { flexDirection: 'row', flexWrap: 'wrap', gap: 6 },
  req: { flexDirection: 'row', gap: 12, alignItems: 'flex-start', paddingVertical: 12 },
  reqDivider: { borderBottomWidth: 1, borderBottomColor: palette.divider },
  reqDot: { width: 24, height: 24, borderRadius: 12, alignItems: 'center', justifyContent: 'center', marginTop: 1 },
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
