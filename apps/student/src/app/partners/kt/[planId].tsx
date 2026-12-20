import { router, useLocalSearchParams } from 'expo-router';
import { ArrowLeft, Info } from 'lucide-react-native';
import { ActivityIndicator, StyleSheet, View } from 'react-native';

import { goBack } from '@/features/navigation';
import { dayLabel, fee, isOpen, ktKind, lines, planName, requestReason, useKtHome, useKtPlan, won } from '@/features/partners/kt';
import { colors } from '@/theme';
import { Button, Card, CheckItem, FactTile, Icon, IconButton, IconTile, NumberBadge, Screen, ScreenHeader, Text } from '@/ui';
import { metaFor } from '@/lib/known';

/** M43 — one KT plan: price, what it includes, documents to bring, how it works, then "Request this plan". */
export default function KtPlanScreen() {
  const { planId } = useLocalSearchParams<{ planId: string }>();
  const plan = useKtPlan(planId);
  const home = useKtHome();

  if (!plan.data) {
    return (
      <Screen header={<ScreenHeader title={plan.error ? 'Олдсонгүй' : ''} onBack={() => goBack('/partners/kt')} />}>
        {plan.error ? (
          <Text variant="bodyLg" color="textMuted">
            {plan.error}
          </Text>
        ) : (
          <ActivityIndicator color={colors.primary} style={{ marginTop: 32 }} />
        )}
      </Screen>
    );
  }

  const p = plan.data;
  const look = metaFor(ktKind, p.kind, ktKind.sim);
  const facts = [
    { label: 'Сарын төлбөр', value: p.monthlyKrw != null ? won(p.monthlyKrw) : '—' },
    { label: 'Холболтын төлбөр', value: fee(p.connectionFee, p.connectionFeeCurrency) },
    { label: 'Гэрээний хугацаа', value: p.contractMonths ? `${p.contractMonths} сар` : '—' },
    { label: 'Төрөл', value: look.label },
  ];
  const docs = lines(p.docsMn);
  const steps = lines(p.stepsMn);
  const info = home.data?.request;
  const openDeal = isOpen(home.data?.deal);
  // A plan the student already asked for still opens (to read its details), but can't be asked for again.
  const onSale = !!home.data?.plans.some((x) => x.id === p.id);
  const canAsk = !!info?.canRequest && onSale;
  const why = info && !info.canRequest ? requestReason(info) : !onSale && home.data ? 'Энэ багц одоо худалдаанд байхгүй.' : '';

  return (
    <Screen
      gap={18}
      header={
        <View style={styles.header}>
          <IconButton icon={ArrowLeft} accessibilityLabel="Буцах" onPress={() => goBack('/partners/kt')} />
          <View style={{ flex: 1 }}>
            <Text variant="kicker" color="primary">
              KT · {look.label}
            </Text>
            <Text variant="h4">{planName(p)}</Text>
          </View>
        </View>
      }
      footer={
        canAsk ? (
          <Button label="Энэ багцыг авах" onPress={() => router.push({ pathname: '/partners/kt/request', params: { planId: p.id } })} />
        ) : openDeal ? (
          <Button label="Хүсэлтээ харах" variant="outline" onPress={() => router.navigate('/partners/kt')} />
        ) : undefined
      }>
      <View style={styles.titleRow}>
        <IconTile icon={look.icon} size={56} radius={16} bg={look.bg} fg={look.fg} iconSize={28} />
        <View style={{ flex: 1, gap: 2 }}>
          <Text variant="h3" color="primary">
            {planName(p)}
          </Text>
          {!!p.nameOriginal && p.nameOriginal !== p.nameMn && (
            <Text variant="caption" color="textMuted">
              {p.nameOriginal}
            </Text>
          )}
        </View>
      </View>

      <View style={{ gap: 8 }}>
        <View style={styles.factRow}>
          <FactTile label={facts[0].label} value={facts[0].value} />
          <FactTile label={facts[1].label} value={facts[1].value} />
        </View>
        <View style={styles.factRow}>
          <FactTile label={facts[2].label} value={facts[2].value} />
          <FactTile label={facts[3].label} value={facts[3].value} />
        </View>
      </View>

      {!!p.availableUntil && (
        <Text variant="caption" color="textMuted">
          {dayLabel(p.availableUntil, true)} хүртэл худалдаанд байна.
        </Text>
      )}

      {!!p.includesMn && (
        <Card style={{ gap: 8 }}>
          <Text variant="title" color="primary">
            Багцад багтсан
          </Text>
          <Text variant="body">{p.includesMn}</Text>
        </Card>
      )}

      {docs.length > 0 && (
        <Card style={{ gap: 12 }}>
          <Text variant="title" color="primary">
            Авчрах бичиг баримт
          </Text>
          {docs.map((d) => (
            <CheckItem key={d}>{d}</CheckItem>
          ))}
        </Card>
      )}

      {steps.length > 0 && (
        <Card style={{ gap: 12 }}>
          <Text variant="title" color="primary">
            Хэрхэн авах вэ?
          </Text>
          {steps.map((s, i) => (
            <View key={`${i}-${s}`} style={styles.step}>
              <NumberBadge n={i + 1} state="soft" size={28} />
              <Text variant="body" style={{ flex: 1 }}>
                {s}
              </Text>
            </View>
          ))}
        </Card>
      )}

      {!!why && (
        <View style={styles.note}>
          <Icon icon={Info} size={18} color="textMuted" />
          <Text variant="caption" color="textMuted" style={{ flex: 1 }}>
            {why}
          </Text>
        </View>
      )}

      <Text variant="caption" color="textMuted">
        Гэрээ, төлбөрийг KT-ийн оффист биечлэн хийнэ. Үнэ таныг хүсэлт илгээх үеийнхээр хадгалагдана.
      </Text>
    </Screen>
  );
}

const styles = StyleSheet.create({
  header: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingHorizontal: 20, paddingTop: 8, paddingBottom: 4 },
  titleRow: { flexDirection: 'row', alignItems: 'center', gap: 14 },
  factRow: { flexDirection: 'row', gap: 8 },
  step: { flexDirection: 'row', alignItems: 'center', gap: 12 },
  note: { flexDirection: 'row', gap: 10, alignItems: 'flex-start' },
});

export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';
