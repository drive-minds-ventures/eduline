import type { KtBill, KtHelp, KtPayTo, KtPlan, KtStudentDeal, KtStudentHome, KtStudentOffer } from '@eduline/api';
import { router } from 'expo-router';
import { AlertTriangle, Check, ChevronRight, Copy, MapPin, MessageCircle, Phone, Receipt, Undo2 } from 'lucide-react-native';
import { useState } from 'react';
import { StyleSheet, View } from 'react-native';

import { colors, palette, radius } from '@/theme';
import { Button, Card, Icon, IconTile, KeyValueRow, NumberBadge, Switch, Tag, Text } from '@/ui';

import {
  billLook,
  callAgent,
  cancelRequest,
  copyText,
  dayLabel,
  errorText,
  facebookLink,
  fee,
  koreanNumber,
  ktKind,
  markPaid,
  monthLabel,
  openLink,
  planName,
  planSummary,
  sendReceipt,
  setOffersMuted,
  toPay,
  trackerSteps,
  undoPaid,
  visitLabel,
  whenLabel,
  won,
} from './kt';
import { metaFor } from '@/lib/known';

type Swap = (home: KtStudentHome) => void;

/* ───────────── Plans ───────────── */

export function PlanCard({ plan, onPress }: { plan: KtPlan; onPress: () => void }) {
  const look = metaFor(ktKind, plan.kind, ktKind.sim);
  return (
    <Card onPress={onPress} style={{ gap: 10 }} accessibilityLabel={planName(plan)}>
      <View style={styles.row}>
        <IconTile icon={look.icon} size={48} radius={14} bg={look.bg} fg={look.fg} iconSize={24} />
        <View style={{ flex: 1, gap: 2 }}>
          <Text variant="title" color="primary">
            {planName(plan)}
          </Text>
          <Text variant="caption" color="textMuted">
            {planSummary(plan)}
          </Text>
        </View>
        <Icon icon={ChevronRight} size={20} color="primary" />
      </View>
      {!!plan.includesMn && (
        <Text variant="caption" color="text" numberOfLines={2}>
          {plan.includesMn}
        </Text>
      )}
      {!!plan.availableUntil && <Tag label={`${dayLabel(plan.availableUntil)} хүртэл`} tone="warning" size="sm" />}
    </Card>
  );
}

/* ───────────── An open request ───────────── */

export function RequestTracker({ deal, onSwap }: { deal: KtStudentDeal; onSwap: Swap }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [asking, setAsking] = useState(false);
  const steps = trackerSteps(deal);
  const name = deal.plan ? planName(deal.plan) : deal.planName;

  const cancel = async () => {
    setBusy(true);
    setError('');
    try {
      onSwap(await cancelRequest());
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Card style={{ gap: 14 }}>
      <View style={{ gap: 2 }}>
        <Text variant="kicker" color="primary">
          KT дугаарын хүсэлт
        </Text>
        <Text variant="h5">{name ?? 'Багц'}</Text>
        {deal.plan && (
          <Text variant="caption" color="textMuted">
            {planSummary(deal.plan)} · Холболт {fee(deal.plan.connectionFee, deal.plan.connectionFeeCurrency)}
          </Text>
        )}
      </View>

      {deal.flightSoon && (
        <View style={[styles.notice, { backgroundColor: palette.redSoft }]}>
          <Icon icon={AlertTriangle} size={18} color={palette.redDeep} />
          <Text variant="caption" color={palette.redDeep} style={{ flex: 1 }}>
            Нислэг тань ойртсон ч уулзалт товлогдоогүй байна. KT-ийн агенттай холбогдоно уу.
          </Text>
        </View>
      )}

      <View style={{ gap: 10 }}>
        {steps.map((s, i) => (
          <View key={s.label} style={styles.row}>
            <NumberBadge n={s.done ? '✓' : i + 1} state={s.done ? 'done' : i === steps.findIndex((x) => !x.done) ? 'active' : 'idle'} size={28} />
            <View style={{ flex: 1 }}>
              <Text variant="bodyStrong" color={s.done ? 'text' : 'textMuted'}>
                {s.label}
              </Text>
              {!!s.date && (
                <Text variant="small" color="textMuted">
                  {s.date}
                </Text>
              )}
            </View>
          </View>
        ))}
      </View>

      {deal.status === 'visit_booked' && deal.visitAt && (
        <View style={[styles.notice, { backgroundColor: palette.blueSoft }]}>
          <Icon icon={MapPin} size={18} color={palette.navy} />
          <Text variant="caption" color={palette.navy} style={{ flex: 1 }}>
            <Text variant="captionStrong" color={palette.navy}>
              {visitLabel(deal.visitAt)}
            </Text>
            {deal.visitPlace ? ` · ${deal.visitPlace}` : ''}
            {'\n'}Паспорт, визээ авчраарай.
          </Text>
        </View>
      )}

      {!!deal.requestNote && (
        <Text variant="caption" color="textMuted">
          Таны тэмдэглэл: {deal.requestNote}
        </Text>
      )}

      {deal.canCancel ? (
        asking ? (
          <View style={{ gap: 8 }}>
            <Text variant="bodyStrong">Хүсэлтээ цуцлах уу?</Text>
            <Button label="Тийм, цуцлах" variant="danger" size="sm" loading={busy} onPress={cancel} />
            <Button label="Үгүй" variant="outline" size="sm" disabled={busy} onPress={() => setAsking(false)} />
          </View>
        ) : (
          <Button label="Хүсэлтээ цуцлах" variant="ghost" size="sm" onPress={() => setAsking(true)} />
        )
      ) : (
        deal.status !== 'signed' && (
          <Text variant="small" color="textMuted">
            Уулзалт товлогдсоны дараа цуцлах бол KT-ийн агенттай холбогдоно уу.
          </Text>
        )
      )}
      {!!error && (
        <Text variant="small" color="danger">
          {error}
        </Text>
      )}
    </Card>
  );
}

/* ───────────── My number ───────────── */

export function MyNumber({ deal }: { deal: KtStudentDeal }) {
  const name = deal.plan ? planName(deal.plan) : deal.planName;
  return (
    <View style={styles.numberCard}>
      <Text variant="kicker" color={palette.greenOnNavy}>
        Миний KT дугаар
      </Text>
      <Text variant="h2" color={palette.white} selectable>
        {koreanNumber(deal.koreanNumber)}
      </Text>
      <Text variant="caption" color={palette.onNavyMuted}>
        {[name, deal.contractEndsOn ? `Гэрээ ${dayLabel(deal.contractEndsOn, true)} хүртэл` : null].filter(Boolean).join(' · ')}
      </Text>
    </View>
  );
}

/* ───────────── Bills ───────────── */

function PayToBox({ payTo }: { payTo: KtPayTo }) {
  const [note, setNote] = useState('');
  const copy = async () => {
    const r = await copyText(payTo.accountNumber);
    setNote(r === 'copied' ? 'Дансны дугаарыг хууллаа.' : r === 'failed' ? 'Хуулж чадсангүй. Дугаарыг гараар бичнэ үү.' : '');
  };
  return (
    <View style={styles.payTo}>
      <Text variant="captionStrong" color="textMuted">
        Төлөх данс
      </Text>
      <KeyValueRow label="Банк" value={payTo.bank} />
      <View style={[styles.row, { justifyContent: 'space-between' }]}>
        <View style={{ flex: 1 }}>
          <Text variant="small" color="textMuted">
            Дансны дугаар
          </Text>
          <Text variant="bodyLgStrong" color="primary" selectable>
            {payTo.accountNumber}
          </Text>
        </View>
        <Button label="Хуулах" iconLeft={Copy} variant="outline" size="xs" inline onPress={copy} />
      </View>
      <KeyValueRow label="Хүлээн авагч" value={payTo.accountName} divider={!!payTo.note} />
      {!!payTo.note && (
        <Text variant="caption" color="text">
          Гүйлгээний утга: {payTo.note}
        </Text>
      )}
      {!!note && (
        <Text variant="small" color="textMuted">
          {note}
        </Text>
      )}
    </View>
  );
}

/**
 * A bill, the newest or an earlier one still due: what is left to pay, due date, where to pay, then "I paid" with
 * an optional receipt. The server stops reminders once it is marked; the KT agent checks that the money came.
 */
export function BillCard({ bill, payTo, onSwap }: { bill: KtBill; payTo: KtPayTo | null; onSwap: Swap }) {
  const [busy, setBusy] = useState<'' | 'paid' | 'receipt' | 'undo'>('');
  const [error, setError] = useState('');
  const look = billLook(bill);
  const due = bill.state === 'due' && !bill.nothingToPay;
  const paidBefore = bill.paidBeforeKrw ?? 0;

  const run = async (kind: 'paid' | 'receipt' | 'undo') => {
    setBusy(kind);
    setError('');
    try {
      if (kind === 'receipt') {
        const r = await sendReceipt(bill.id);
        if (typeof r === 'string') setError(r);
        else if (r) onSwap(r);
      } else {
        onSwap(await (kind === 'paid' ? markPaid(bill.id) : undoPaid(bill.id)));
      }
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy('');
    }
  };

  return (
    <Card variant={due && bill.overdue ? 'highlight' : 'default'} style={{ gap: 12 }}>
      <View style={[styles.row, { justifyContent: 'space-between' }]}>
        <Text variant="kicker" color="primary">
          KT · {monthLabel(bill.billMonth)}
        </Text>
        <Tag label={look.label} tone={look.tone} size="sm" />
      </View>

      {bill.nothingToPay ? (
        <Text variant="body">Энэ сард төлөх зүйл алга.</Text>
      ) : (
        <View style={{ gap: 2 }}>
          <Text variant="h3" color="primary">
            {won(due ? toPay(bill) : bill.amountKrw)}
          </Text>
          {due && paidBefore > 0 && (
            <Text variant="caption" color="text">
              Нийт дүн {won(bill.amountKrw)} болсон. Та {won(paidBefore)} төлсөн тул зөвхөн зөрүүг төлнө.
            </Text>
          )}
          {!due && paidBefore > bill.amountKrw && (
            <Text variant="caption" color="text">
              Та {won(paidBefore)} төлсөн, {won(paidBefore - bill.amountKrw)} илүү байна. KT-ийн агенттай холбогдоорой.
            </Text>
          )}
          {due && bill.notReceived && (
            <View style={[styles.notice, { backgroundColor: palette.redSoft }]}>
              <Icon icon={AlertTriangle} size={18} color={palette.redDeep} />
              <Text variant="caption" color={palette.redDeep} style={{ flex: 1 }}>
                Таны төлсөн гэж мэдэгдсэн мөнгө KT-д ороогүй байна. Дахин шилжүүлэхээсээ өмнө банкны хуулгаа шалгаад, мөнгө гарсан бол KT-ийн агенттай холбогдоорой.
              </Text>
            </View>
          )}
          {due && bill.dueOn && (
            <Text variant="caption" color={bill.overdue ? 'danger' : 'textMuted'}>
              {dayLabel(bill.dueOn)}-нд {bill.overdue ? 'төлөх ёстой байсан' : 'төлнө'}
            </Text>
          )}
        </View>
      )}

      {bill.state === 'marked_paid' && bill.markedPaidAt && (
        <View style={styles.row}>
          <Icon icon={Check} size={16} color={palette.greenText} />
          <Text variant="caption" color={palette.greenText} style={{ flex: 1 }}>
            {whenLabel(bill.markedPaidAt)}-д төлсөн гэж мэдэгдсэн{bill.hasReceipt && !bill.notReceived ? ', баримт илгээсэн' : ''}. KT-ийн агент шалгана.
          </Text>
        </View>
      )}

      {due && payTo && <PayToBox payTo={payTo} />}

      {due && (
        <View style={{ gap: 8 }}>
          <Button label="Би төлсөн" iconLeft={Check} loading={busy === 'paid'} disabled={!!busy} onPress={() => run('paid')} />
          <Button
            label="Шилжүүлгийн баримт илгээх"
            iconLeft={Receipt}
            variant="outline"
            loading={busy === 'receipt'}
            disabled={!!busy}
            onPress={() => run('receipt')}
          />
          <Text variant="small" color="textMuted">
            Эхлээд дансанд шилжүүлээд, дараа нь дарна уу. Баримт илгээвэл мөн төлсөн гэж бүртгэнэ. Зураг эсвэл PDF, 20MB хүртэл.
          </Text>
        </View>
      )}

      {bill.state === 'marked_paid' && bill.canUndoPaid && (!bill.hasReceipt || bill.notReceived) && (
        <Button label="Баримт нэмэх" iconLeft={Receipt} variant="outline" size="sm" loading={busy === 'receipt'} disabled={!!busy} onPress={() => run('receipt')} />
      )}

      {bill.state === 'marked_paid' && bill.canUndoPaid && (
        <Button label="Төлөөгүй, буцаах" iconLeft={Undo2} variant="ghost" size="sm" inline loading={busy === 'undo'} disabled={!!busy} onPress={() => run('undo')} />
      )}

      {!!error && (
        <Text variant="small" color="danger">
          {error}
        </Text>
      )}
    </Card>
  );
}

export function PastBills({ bills }: { bills: KtBill[] }) {
  if (!bills.length) return null;
  return (
    <Card style={{ gap: 4 }}>
      <Text variant="title" color="primary" style={{ marginBottom: 6 }}>
        Өмнөх сарууд
      </Text>
      {bills.map((b, i) => {
        const look = billLook(b);
        return (
          <View key={b.id} style={[styles.row, styles.pastRow, i < bills.length - 1 && styles.divider]}>
            <View style={{ flex: 1 }}>
              <Text variant="body">{monthLabel(b.billMonth)}</Text>
              {b.state === 'withdrawn' && (
                <Text variant="small" color="textMuted">
                  Төлсөн бол KT-ийн агенттай холбогдоорой.
                </Text>
              )}
            </View>
            <Text variant="bodyStrong">{b.nothingToPay ? '-' : won(b.amountKrw)}</Text>
            <Tag label={look.label} tone={look.tone} size="sm" />
          </View>
        );
      })}
    </Card>
  );
}

/* ───────────── Offers ───────────── */

export function OffersSection({ offers, muted, showSwitch }: { offers: KtStudentOffer[]; muted: boolean; showSwitch: boolean }) {
  const [value, setValue] = useState(muted);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  const toggle = async (on: boolean) => {
    const next = !on;
    setValue(next);
    setSaving(true);
    setError('');
    try {
      const r = await setOffersMuted(next);
      setValue(r.offersMuted);
    } catch (e) {
      setValue(!next);
      setError(errorText(e));
    } finally {
      setSaving(false);
    }
  };

  if (!offers.length && !showSwitch) return null;
  return (
    <View style={{ gap: 10 }}>
      {!value &&
        offers.map((o) => (
          <Card
            key={o.id}
            variant="soft"
            tint={palette.blueSoft}
            style={{ gap: 6 }}
            onPress={o.planId ? () => router.push({ pathname: '/partners/kt/[planId]', params: { planId: o.planId as string } }) : undefined}>
            <Text variant="kicker" color="primary">
              KT-ийн санал
            </Text>
            <Text variant="title" color="primary">
              {o.title}
            </Text>
            <Text variant="caption" color="text">
              {o.body}
            </Text>
            <Text variant="small" color="textMuted">
              {dayLabel(o.showUntil)} хүртэл
            </Text>
          </Card>
        ))}
      {showSwitch && (
        <View style={[styles.row, { justifyContent: 'space-between' }]}>
          <View style={{ flex: 1 }}>
            <Text variant="bodyStrong">KT-ийн багцын санал авах</Text>
            <Text variant="small" color="textMuted">
              Төлбөр, хүсэлтийн мэдэгдэл үргэлж ирнэ.
            </Text>
          </View>
          <Switch value={!value} onValueChange={toggle} disabled={saving} accessibilityLabel="KT-ийн багцын санал авах" />
        </View>
      )}
      {!!error && (
        <Text variant="small" color="danger">
          {error}
        </Text>
      )}
    </View>
  );
}

/* ───────────── The agent's contacts ───────────── */

export function HelpCard({ help, unread }: { help: KtHelp; unread: number }) {
  const fb = help.facebook ? facebookLink(help.facebook) : null;
  return (
    <Card style={{ gap: 10 }}>
      <Text variant="title" color="primary">
        KT-ийн агент{help.agentName ? ` · ${help.agentName}` : ''}
      </Text>
      <Button
        label={unread ? `Чатаар бичих (${unread} шинэ)` : 'Чатаар бичих'}
        iconLeft={MessageCircle}
        size="sm"
        onPress={() => router.push('/partners/kt/chat')}
      />
      {!!help.phone && <Button label={help.phone} iconLeft={Phone} variant="outline" size="sm" onPress={() => callAgent(help.phone)} />}
      {!!help.facebook &&
        (fb ? (
          <Button label="Facebook-ээр бичих" iconLeft={MessageCircle} variant="outline" size="sm" onPress={() => openLink(fb)} />
        ) : (
          <KeyValueRow label="Facebook" value={help.facebook} />
        ))}
      {!!help.kakao && <KeyValueRow label="KakaoTalk" value={help.kakao} divider={false} />}
      {!!help.note && (
        <Text variant="caption" color="textMuted">
          {help.note}
        </Text>
      )}
    </Card>
  );
}

export function PayToChanged({ on }: { on: string }) {
  return (
    <View style={[styles.notice, { backgroundColor: palette.amberSoft }]}>
      <Icon icon={AlertTriangle} size={18} color={palette.amberText} />
      <Text variant="caption" color={palette.amberText} style={{ flex: 1 }}>
        Төлбөр хүлээн авах данс {dayLabel(on)}-нд солигдсон. Шилжүүлэхээсээ өмнө доорх дансыг шалгаарай.
      </Text>
    </View>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: 'row', alignItems: 'center', gap: 12 },
  notice: { flexDirection: 'row', gap: 10, alignItems: 'flex-start', borderRadius: radius.card, padding: 12 },
  numberCard: { backgroundColor: palette.navy, borderRadius: radius.lgCard, padding: 18, gap: 4 },
  payTo: { backgroundColor: palette.ground, borderRadius: radius.card, padding: 12, gap: 6 },
  pastRow: { paddingVertical: 10 },
  divider: { borderBottomWidth: 1, borderBottomColor: colors.border },
});
