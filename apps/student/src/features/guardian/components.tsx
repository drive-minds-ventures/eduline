import type { GuardianChild } from '@eduline/api';
import { ChevronRight } from 'lucide-react-native';
import { useEffect, useRef } from 'react';
import { StyleSheet, View } from 'react-native';

import type { Group } from '@/data/types';
import { ApplicationStatusView } from '@/features/application/ApplicationStatusCard';
import { prettyStage } from '@/features/application/status';
import { groupThemes } from '@/theme';
import { Avatar, Card, Icon, Text } from '@/ui';

import { relationLabel, useChildStatus } from './api';

const isGroup = (g: string): g is Group => g in groupThemes;

export function childName(c: GuardianChild) {
  return [c.firstName, c.lastName].filter(Boolean).join(' ') || 'Таны хүүхэд';
}

/** Reloads when `tick` changes (pull to refresh), but not on the first render: the data loads by itself. */
function useReloadOn(tick: number, reload: () => void) {
  const first = useRef(true);
  useEffect(() => {
    if (first.current) {
      first.current = false;
      return;
    }
    reload();
  }, [tick, reload]);
}

/** Who the child is: avatar, name, programme. `summary` is a line under it (eg. the current stage). */
export function ChildCard({ child, summary, onPress }: { child: GuardianChild; summary?: string; onPress?: () => void }) {
  const group = isGroup(child.group) ? child.group : undefined;
  const name = childName(child);
  return (
    <Card style={styles.child} onPress={onPress} accessibilityLabel={onPress ? `${name}, явцыг харах` : name}>
      <Avatar group={group} initial={group ? undefined : name.charAt(0)} size={52} ring />
      <View style={{ flex: 1, gap: 3 }}>
        <Text variant="h4" color="primary" numberOfLines={1}>
          {name}
        </Text>
        <Text variant="caption" color="textMuted" numberOfLines={1}>
          {group ? groupThemes[group].title : `Та: ${relationLabel[child.relation]}`}
        </Text>
        {summary && (
          <Text variant="captionStrong" color="success" numberOfLines={1}>
            {summary}
          </Text>
        )}
      </View>
      {onPress && <Icon icon={ChevronRight} size={20} color="textMuted" />}
    </Card>
  );
}

/** Home: the child with one line on where their application is. */
export function ChildSummary({ child, tick, onPress }: { child: GuardianChild; tick: number; onPress: () => void }) {
  const { data, loading, error, reload } = useChildStatus(child.studentId);
  useReloadOn(tick, reload);
  const summary = loading
    ? 'Ачаалж байна…'
    : error
      ? undefined
      : data?.linked && !data.deal.waitingForConsultant
        ? prettyStage(data.deal.stage.name)
        : 'Бүртгэл хүлээн авлаа';
  return <ChildCard child={child} summary={summary} onPress={onPress} />;
}

/** Явц tab: the child, then their full application status. */
export function ChildProgress({ child, tick }: { child: GuardianChild; tick: number }) {
  const { data, loading, error, reload } = useChildStatus(child.studentId);
  useReloadOn(tick, reload);
  return (
    <View style={{ gap: 10 }}>
      <ChildCard child={child} />
      <ApplicationStatusView data={data} error={!!error} loading={loading} forGuardian />
    </View>
  );
}

/** "No children linked yet" (the invite isn't accepted, or the student removed the link). */
export function NoChildren() {
  return (
    <Card variant="dashed" style={{ gap: 6 }}>
      <Text variant="bodyStrong" color="primary">
        Холбогдсон хүүхэд алга
      </Text>
      <Text variant="caption" color="textMuted">
        Хүүхэд тань аппаас урилга илгээж, та кодыг нь оруулсны дараа энд харагдана.
      </Text>
    </Card>
  );
}

const styles = StyleSheet.create({
  child: { flexDirection: 'row', alignItems: 'center', gap: 14 },
});
