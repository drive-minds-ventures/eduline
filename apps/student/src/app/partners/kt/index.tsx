import { router } from 'expo-router';
import { ArrowLeft, ExternalLink, Info, Lightbulb } from 'lucide-react-native';
import { Image, StyleSheet, View } from 'react-native';

import { ktOffers } from '@/data/partners/kt';
import { goBack } from '@/features/navigation';
import { ktOfferStyle, openKt } from '@/features/partners/kt';
import { colors, mascots, palette, radius } from '@/theme';
import { Button, Card, Icon, IconButton, IconTile, Screen, Tag, Text } from '@/ui';

/** M42 — KT утас, дугаар: partner offers; details on M43, sign-up on KT's own site. */
export default function KtOffersScreen() {
  return (
    <Screen
      gap={16}
      header={
        <View style={styles.header}>
          <IconButton icon={ArrowLeft} accessibilityLabel="Буцах" onPress={() => goBack('/')} />
          <View style={{ flex: 1 }}>
            <Text variant="kicker" color="primary">
              Хамтрагч үйлчилгээ · KT
            </Text>
            <Text variant="h4">Утас, дугаар</Text>
          </View>
        </View>
      }>
      <View style={styles.hero}>
        <View style={{ flex: 1, gap: 6, paddingBottom: 16 }}>
          <Text variant="h5" style={{ fontSize: 18, lineHeight: 23 }}>
            Солонгост ирэхээсээ өмнө дугаараа бэлд
          </Text>
          <Text variant="caption" color="#3A4A6B">
            Банк, сургууль, ARC бүртгэлд Солонгос дугаар хэрэгтэй.
          </Text>
        </View>
        <Image source={mascots.language} style={styles.mascot} resizeMode="contain" accessibilityIgnoresInvertColors />
      </View>

      {ktOffers.map((o) => {
        const look = ktOfferStyle[o.icon];
        const details = () => router.push({ pathname: '/partners/kt/[offerId]', params: { offerId: o.id } });
        return (
          <Card key={o.id} style={{ gap: 12 }}>
            <View style={styles.offerTop}>
              <IconTile icon={look.icon} size={48} radius={14} bg={look.bg} fg={look.fg} iconSize={24} />
              <View style={{ flex: 1, gap: 2 }}>
                <Text variant="title" color="primary">
                  {o.title}
                </Text>
                <Text variant="caption" color="textMuted">
                  {o.subtitle}
                </Text>
              </View>
              {o.popular && <Tag label="Түгээмэл" tone="accent" />}
            </View>
            <View style={styles.pills}>
              {o.pills.map((p) => (
                <View key={p} style={styles.pill}>
                  <Text variant="smallStrong" color="#3A4459" style={{ fontFamily: 'Inter_600SemiBold' }}>
                    {p}
                  </Text>
                </View>
              ))}
            </View>
            <View style={styles.actions}>
              <Button label="Дэлгэрэнгүй" variant="outline" size="sm" flex onPress={details} />
              <Button label="KT сайт" iconRight={ExternalLink} size="sm" flex onPress={() => openKt(o.url)} />
            </View>
          </Card>
        );
      })}

      <View style={styles.tip}>
        <Icon icon={Lightbulb} size={18} color={palette.eggshellText} />
        <Text variant="caption" color={palette.eggshellTextDeep} style={{ flex: 1 }}>
          <Text variant="captionStrong" color={palette.eggshellTextDeep}>
            Зөвлөгөө:
          </Text>{' '}
          Ирсэн даруйдаа паспортоороо урьдчилсан төлбөрт SIM аваарай. ARC гарсны дараа сарын багц руу шилжих боломжтой.
        </Text>
      </View>

      <View style={styles.note}>
        <Icon icon={Info} size={18} color="textMuted" />
        <Text variant="caption" color="textMuted" style={{ flex: 1 }}>
          Бүртгэл, гэрээ, төлбөр KT-ийн өөрийн сайт дээр хийгдэнэ. Eduline зөвхөн мэдээлэл өгнө.
        </Text>
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  header: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingHorizontal: 20, paddingTop: 8, paddingBottom: 4 },
  hero: {
    backgroundColor: palette.blueSoft,
    borderRadius: radius.lgCard,
    paddingTop: 16,
    paddingLeft: 18,
    flexDirection: 'row',
    alignItems: 'flex-end',
    overflow: 'hidden',
  },
  mascot: { height: 112, width: 100, marginBottom: -6 },
  offerTop: { flexDirection: 'row', alignItems: 'center', gap: 12 },
  pills: { flexDirection: 'row', flexWrap: 'wrap', gap: 6 },
  pill: { height: 28, paddingHorizontal: 10, borderRadius: 8, backgroundColor: colors.background, justifyContent: 'center' },
  actions: { flexDirection: 'row', gap: 8 },
  tip: { flexDirection: 'row', gap: 10, alignItems: 'flex-start', backgroundColor: palette.eggshell, borderRadius: radius.card, padding: 14 },
  note: { flexDirection: 'row', gap: 10, alignItems: 'flex-start' },
});
