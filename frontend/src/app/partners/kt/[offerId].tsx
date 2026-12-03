import { useLocalSearchParams } from 'expo-router';
import { ArrowLeft, ExternalLink } from 'lucide-react-native';
import { StyleSheet, View } from 'react-native';

import { getKtOffer } from '@/data/partners/kt';
import { goBack } from '@/features/navigation';
import { ktOfferStyle, openKt } from '@/features/partners/kt';
import { Button, Card, CheckItem, FactTile, IconButton, IconTile, NumberBadge, Screen, ScreenHeader, Text } from '@/ui';

/** M43 — KT санал, дэлгэрэнгүй: facts, required documents, how to sign up, then KT's own site. */
export default function KtOfferScreen() {
  const { offerId } = useLocalSearchParams<{ offerId: string }>();
  const offer = getKtOffer(offerId);

  if (!offer) {
    return (
      <Screen header={<ScreenHeader title="Олдсонгүй" onBack={() => goBack('/partners/kt')} />}>
        <Text variant="bodyLg" color="textMuted">
          Энэ саналын мэдээлэл олдсонгүй.
        </Text>
      </Screen>
    );
  }

  const look = ktOfferStyle[offer.icon];
  const rows = [offer.facts.slice(0, 2), offer.facts.slice(2, 4)].filter((r) => r.length);

  return (
    <Screen
      gap={18}
      header={
        <View style={styles.header}>
          <IconButton icon={ArrowLeft} accessibilityLabel="Буцах" onPress={() => goBack('/partners/kt')} />
          <View style={{ flex: 1 }}>
            <Text variant="kicker" color="primary">
              KT · {offer.title}
            </Text>
            <Text variant="h4">{offer.subtitle}</Text>
          </View>
        </View>
      }
      footer={
        <View style={{ gap: 6 }}>
          <Button label="KT-ийн сайт руу орох" iconRight={ExternalLink} onPress={() => openKt(offer.url)} />
          <Text variant="small" color="textMuted" align="center">
            Хөтөч дээр KT-ийн вэбсайт нээгдэнэ
          </Text>
        </View>
      }>
      <View style={styles.titleRow}>
        <IconTile icon={look.icon} size={56} radius={16} bg={look.bg} fg={look.fg} iconSize={28} />
        <Text variant="h3" color="primary" style={{ flex: 1 }}>
          {offer.title}
        </Text>
      </View>

      <View style={{ gap: 8 }}>
        {rows.map((row, i) => (
          <View key={i} style={styles.factRow}>
            {row.map((f) => (
              <FactTile key={f.label} label={f.label} value={f.value} />
            ))}
          </View>
        ))}
      </View>

      <Card style={{ gap: 12 }}>
        <Text variant="title" color="primary">
          Шаардлагатай бичиг баримт
        </Text>
        {offer.documents.map((d) => (
          <CheckItem key={d}>{d}</CheckItem>
        ))}
      </Card>

      <Card style={{ gap: 12 }}>
        <Text variant="title" color="primary">
          Хэрхэн бүртгүүлэх вэ?
        </Text>
        {offer.steps.map((s, i) => (
          <View key={s} style={styles.step}>
            <NumberBadge n={i + 1} state="soft" size={28} />
            <Text variant="body" style={{ flex: 1 }}>
              {s}
            </Text>
          </View>
        ))}
      </Card>

      <Text variant="caption" color="textMuted">
        Үнэ, нөхцөл KT-ийн сайт дээрх мэдээллээр баталгаажна.
      </Text>
    </Screen>
  );
}

const styles = StyleSheet.create({
  header: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingHorizontal: 20, paddingTop: 8, paddingBottom: 4 },
  titleRow: { flexDirection: 'row', alignItems: 'center', gap: 14 },
  factRow: { flexDirection: 'row', gap: 8 },
  step: { flexDirection: 'row', alignItems: 'center', gap: 12 },
});
