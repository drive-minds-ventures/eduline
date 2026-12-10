import { Image } from 'expo-image';
import { router } from 'expo-router';
import { MessageSquare, RefreshCw, UserRound } from 'lucide-react-native';
import { StyleSheet, View } from 'react-native';

import type { ApplicationStatus } from '@eduline/api';

import type { User } from '@/data/types';
import { palette } from '@/theme';
import { Avatar, Button, Card, Divider, Icon, IconTile, ProgressSegments, Tag, Text, type TagTone } from '@/ui';

import { fmtUpdated, prettyStage, useApplicationStatus } from './status';

const stateTag: Record<'process' | 'success' | 'failure', { label: string; tone: TagTone }> = {
  process: { label: 'Явагдаж байна', tone: 'primary' },
  success: { label: 'Баталгаажсан', tone: 'success' },
  failure: { label: 'Хаагдсан', tone: 'neutral' },
};

/**
 * Live application status from Bitrix24 (GET /v1/application-status): where the student's deal is in
 * Eduline's pipeline and who their consultant is. Read-only; staff move the stage in Bitrix24.
 * Until a consultant starts on the deal ("2. Зөвлөгөө"), or while the account isn't in Bitrix24 yet, it
 * shows ConsultCard instead: there is no progress worth showing and no consultant yet.
 * Screens call useApplicationStatusOnFocus() to load it.
 */
export function ApplicationStatusCard({ user }: { user: User }) {
  const { data, error, loading, userId } = useApplicationStatus();
  const mine = userId === user.id;

  if (!user.account) return null;
  return <ApplicationStatusView data={mine ? data : null} error={mine && error} loading={!mine || loading} />;
}

/**
 * The card itself, for any reader. `forGuardian` words it for a parent and drops the chat button
 * (guardians have no chat).
 */
export function ApplicationStatusView({
  data,
  error,
  loading,
  forGuardian,
}: {
  data: ApplicationStatus | null;
  error: boolean;
  loading: boolean;
  forGuardian?: boolean;
}) {
  if (!data && loading) {
    return (
      <Card style={{ gap: 6 }}>
        <Text variant="kicker" color="textMuted">
          Бүртгэлийн явц
        </Text>
        <Text variant="body" color="textMuted">
          Eduline-ээс мэдээлэл ачаалж байна…
        </Text>
      </Card>
    );
  }
  if (!data || !data.linked) {
    if (!error) return <ConsultCard forGuardian={forGuardian} />; // not in Bitrix24 yet: same as a registration nobody has picked up
    return (
      <Card style={styles.row}>
        <Icon icon={RefreshCw} size={18} color="textMuted" />
        <Text variant="caption" color="textMuted" style={{ flex: 1 }}>
          Бүртгэлийн явцыг ачаалж чадсангүй. Доош татаж дахин оролдоно уу.
        </Text>
      </Card>
    );
  }

  if (data.deal.waitingForConsultant) return <ConsultCard forGuardian={forGuardian} />;

  const { stage, stages, pipeline, consultant, updatedAt } = data.deal;
  const tag = stateTag[stage.semantics];
  const next = stage.semantics === 'process' && stage.index >= 0 ? stages[stage.index + 1] : undefined;

  return (
    <Card style={{ gap: 12 }} accessibilityLabel={`Бүртгэлийн явц: ${prettyStage(stage.name)}`}>
      <View style={styles.header}>
        <View style={{ flex: 1, gap: 2 }}>
          <Text variant="kicker" color="textMuted">
            Бүртгэлийн явц
          </Text>
          <Text variant="caption" color="textMuted">
            {pipeline.name}
          </Text>
        </View>
        <Tag label={tag.label} tone={tag.tone} />
      </View>

      <View style={{ gap: 8 }}>
        <Text variant="h3" color="primary">
          {prettyStage(stage.name)}
        </Text>
        {stage.index >= 0 && <ProgressSegments total={stage.total} current={stage.index + 1} />}
        {next && (
          <Text variant="caption" color="textMuted">
            Дараагийн шат: <Text variant="captionStrong">{prettyStage(next.name)}</Text>
          </Text>
        )}
      </View>

      <Divider />

      <View style={styles.row}>
        {consultant?.photoUrl ? (
          <Image source={{ uri: consultant.photoUrl }} style={styles.photo} contentFit="cover" accessibilityIgnoresInvertColors />
        ) : consultant ? (
          <Avatar initial={consultant.name.charAt(0)} size={40} />
        ) : (
          <IconTile icon={UserRound} size={40} radius={20} bg={palette.blueSoft} fg={palette.navy} iconSize={20} />
        )}
        <View style={{ flex: 1, gap: 2 }}>
          <Text variant="bodyStrong" color="primary">
            {consultant ? consultant.name : 'Eduline зөвлөх'}
          </Text>
          <Text variant="caption" color="textMuted">
            {consultant
              ? (consultant.position ?? (forGuardian ? 'Хүүхдийн тань зөвлөх' : 'Таны зөвлөх'))
              : forGuardian
                ? 'Удахгүй холбогдоно'
                : 'Тантай удахгүй холбогдоно'}
          </Text>
        </View>
      </View>

      <Text variant="small" color="textMuted">
        Шинэчлэгдсэн: {fmtUpdated(updatedAt)}
      </Text>
    </Card>
  );
}

/** Before a consultant is working with the student: invite them to start the conversation. */
function ConsultCard({ forGuardian }: { forGuardian?: boolean }) {
  return (
    <Card style={{ gap: 12 }} accessibilityLabel="Зөвлөхтэй холбогдох">
      <View style={styles.row}>
        <IconTile icon={MessageSquare} size={40} radius={20} bg={palette.blueSoft} fg={palette.navy} iconSize={20} />
        <View style={{ flex: 1, gap: 2 }}>
          <Text variant="kicker" color="textMuted">
            Бүртгэлийн явц
          </Text>
          <Text variant="bodyStrong" color="primary">
            Бүртгэл хүлээн авлаа
          </Text>
        </View>
      </View>
      {forGuardian ? (
        <Text variant="body" color="textMuted">
          Eduline-ийн зөвлөх хүүхэдтэй тань удахгүй холбогдоно.
        </Text>
      ) : (
        <>
          <Text variant="body" color="textMuted">
            Зөвлөх тантай удахгүй холбогдоно. Асуух зүйл байвал одоо зөвлөхөд бичээрэй.
          </Text>
          <Button label="Зөвлөхтэй холбогдох" onPress={() => router.navigate('/chat')} />
        </>
      )}
    </Card>
  );
}

const styles = StyleSheet.create({
  header: { flexDirection: 'row', alignItems: 'flex-start', gap: 12 },
  row: { flexDirection: 'row', alignItems: 'center', gap: 12 },
  photo: { width: 40, height: 40, borderRadius: 20, backgroundColor: palette.line },
});
