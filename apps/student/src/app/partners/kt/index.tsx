import type { KtStudentHome } from '@eduline/api';
import { router } from 'expo-router';
import { ArrowLeft, Info, MessageCircle } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, Image, StyleSheet, View } from 'react-native';

import { goBack } from '@/features/navigation';
import { useFeed } from '@/features/news/api';
import { ArticleRow } from '@/features/news/components';
import { hasNumber, isOpen, requestReason, toPay, unpaidBills, useKtHome, won } from '@/features/partners/kt';
import { BillCard, HelpCard, MyNumber, OffersSection, PastBills, PayToChanged, PlanCard, RequestTracker } from '@/features/partners/KtParts';
import { useReloadOnFocus } from '@/lib/useGet';
import { colors, mascots, palette, radius } from '@/theme';
import { Button, Card, Icon, IconButton, Screen, SectionHeader, Text } from '@/ui';

/**
 * M42 — KT утас, дугаар. One screen whose content follows the student: plans before a request, the four-step
 * tracker while it is open, then their number and this month's bill. Plan details are on M43.
 */
export default function KtHomeScreen() {
  const res = useKtHome();
  // A write answers with the whole screen; it stands until the next load brings a newer one.
  const [swap, setSwap] = useState<{ from: KtStudentHome | null; value: KtStudentHome } | null>(null);
  const home = swap && swap.from === res.data ? swap.value : res.data;
  const setHome = (value: KtStudentHome) => setSwap({ from: res.data, value });
  useReloadOnFocus(res.reload);

  const header = (
    <View style={styles.header}>
      <IconButton icon={ArrowLeft} accessibilityLabel="Буцах" onPress={() => goBack('/')} />
      <View style={{ flex: 1 }}>
        <Text variant="kicker" color="primary">
          Хамтрагч үйлчилгээ · KT
        </Text>
        <Text variant="h4">Утас, дугаар</Text>
      </View>
      <IconButton
        icon={MessageCircle}
        dot={!!home?.chatUnread}
        accessibilityLabel={home?.chatUnread ? `KT-ийн агенттай чатлах, ${home.chatUnread} шинэ мессеж` : 'KT-ийн агенттай чатлах'}
        onPress={() => router.push('/partners/kt/chat')}
      />
    </View>
  );

  if (!home) {
    return (
      <Screen header={header}>
        {res.error ? (
          <Card style={{ gap: 12 }}>
            <Text variant="body">{res.error}</Text>
            <Button label="Дахин оролдох" variant="outline" size="sm" onPress={res.reload} />
          </Card>
        ) : (
          <ActivityIndicator color={colors.primary} style={{ marginTop: 32 }} />
        )}
      </Screen>
    );
  }

  const deal = home.deal;
  const open = isOpen(deal);
  const active = hasNumber(deal);
  const showPlans = !open && !active;
  const unpaid = unpaidBills(home);
  const newest = home.bill && !unpaid.includes(home.bill) ? home.bill : null;
  // An earlier month marked paid today keeps its card, so a mistake can be taken back.
  const justPaid = home.earlier.filter((b) => b.canUndoPaid);
  const reason = home.request.canRequest ? '' : requestReason(home.request);
  // Offers go to students with a signed contract or a number, so only they get the switch.
  const gotOffers = !!deal && (deal.status === 'signed' || deal.status === 'sim_handed');

  return (
    <Screen header={header} gap={16} onRefresh={res.reload} refreshing={res.refreshing}>
      {!!home.payToChangedOn && !!home.payTo && <PayToChanged on={home.payToChangedOn} />}

      {open && <RequestTracker deal={deal} onSwap={setHome} />}

      {active && <MyNumber deal={deal} />}

      {unpaid.length > 1 && (
        <Text variant="bodyStrong">
          {unpaid.length} сарын төлбөр, нийт {won(unpaid.reduce((sum, b) => sum + toPay(b), 0))}
        </Text>
      )}

      {unpaid.map((b) => (
        <BillCard key={b.id} bill={b} payTo={home.payTo} onSwap={setHome} />
      ))}

      {justPaid.map((b) => (
        <BillCard key={b.id} bill={b} payTo={home.payTo} onSwap={setHome} />
      ))}

      {newest && <BillCard key={newest.id} bill={newest} payTo={home.payTo} onSwap={setHome} />}

      <OffersSection key={String(home.offersMuted)} offers={home.offers} muted={home.offersMuted} showSwitch={gotOffers} />

      {showPlans && (
        <>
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

          {deal?.status === 'cancelled' && (
            <Text variant="caption" color="textMuted">
              Өмнөх хүсэлт тань цуцлагдсан{deal.cancelReason ? `: ${deal.cancelReason}` : ''}.
            </Text>
          )}

          {!!reason && (
            <View style={styles.note}>
              <Icon icon={Info} size={18} color="textMuted" />
              <Text variant="caption" color="textMuted" style={{ flex: 1 }}>
                {reason}
              </Text>
            </View>
          )}

          <SectionHeader title="KT-ийн багцууд" subtitle={home.plans.length ? undefined : 'Одоогоор худалдаанд гарсан багц алга.'} />
          {home.plans.map((p) => (
            <PlanCard key={p.id} plan={p} onPress={() => router.push({ pathname: '/partners/kt/[planId]', params: { planId: p.id } })} />
          ))}
        </>
      )}

      {active && <AfterYouLand />}

      <PastBills bills={home.earlier.filter((b) => !b.canUndoPaid && !unpaid.some((u) => u.id === b.id))} />

      <HelpCard help={home.help} unread={home.chatUnread} />

      <View style={styles.note}>
        <Icon icon={Info} size={18} color="textMuted" />
        <Text variant="caption" color="textMuted" style={{ flex: 1 }}>
          Гэрээ, төлбөр KT-тэй шууд хийгдэнэ. Eduline таны хүсэлтийг KT-ийн агентад дамжуулж, сарын төлбөрийг сануулна.
        </Text>
      </View>
    </Screen>
  );
}

/** "After you land": the KT posts staff write (activation steps, no signal, help). */
function AfterYouLand() {
  const { items } = useFeed('kt', 3);
  if (!items.length) return null;
  return (
    <View style={{ gap: 4 }}>
      <SectionHeader title="Ирсний дараа" subtitle="SIM идэвхжүүлэх, сүлжээ байхгүй үед" />
      {items.map((p, i) => (
        <ArticleRow key={p.id} post={p} divider={i < items.length - 1} onPress={() => router.push({ pathname: '/news/[id]', params: { id: p.id } })} />
      ))}
    </View>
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
  note: { flexDirection: 'row', gap: 10, alignItems: 'flex-start' },
});

export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';
