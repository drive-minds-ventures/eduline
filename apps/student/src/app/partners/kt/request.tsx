import { router, useLocalSearchParams } from 'expo-router';
import { Info, ShieldCheck } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, StyleSheet, View } from 'react-native';

import { goBack } from '@/features/navigation';
import { errorText, ktKind, planName, planSummary, requestNumber, requestReason, useKtHome } from '@/features/partners/kt';
import { colors, palette, radius } from '@/theme';
import { Button, Card, Checkbox, Chip, Icon, OptionCard, Screen, ScreenHeader, Text, TextField } from '@/ui';
import { metaFor } from '@/lib/known';

/**
 * The request form: plan (preselected, changeable), SIM or eSIM where the plan leaves it open, a note for the
 * agent, and the student's own consent to what Eduline passes to KT. The server saves the plan and its price
 * at this moment.
 */
export default function KtRequestScreen() {
  const params = useLocalSearchParams<{ planId?: string }>();
  const home = useKtHome();
  const [planId, setPlanId] = useState(params.planId ?? '');
  const [simType, setSimType] = useState<'sim' | 'esim' | ''>('');
  const [note, setNote] = useState('');
  const [consent, setConsent] = useState(false);
  const [sending, setSending] = useState(false);
  const [error, setError] = useState('');

  const header = <ScreenHeader title="KT дугаар авах хүсэлт" onBack={() => goBack('/partners/kt')} />;
  const data = home.data;

  if (!data) {
    return (
      <Screen header={header}>
        {home.error ? (
          <Text variant="body" color="textMuted">
            {home.error}
          </Text>
        ) : (
          <ActivityIndicator color={colors.primary} style={{ marginTop: 32 }} />
        )}
      </Screen>
    );
  }

  if (!data.request.canRequest) {
    return (
      <Screen header={header}>
        <Text variant="body">{requestReason(data.request) || 'Одоогоор хүсэлт илгээх боломжгүй байна.'}</Text>
        <Button label="KT хэсэг рүү буцах" variant="outline" onPress={() => router.navigate('/partners/kt')} />
      </Screen>
    );
  }

  const plan = data.plans.find((p) => p.id === planId) ?? null;
  // SIM and eSIM plans say which; rentals and purchases leave it to the student.
  const pickSim = !!plan && (plan.kind === 'rental' || plan.kind === 'purchase');
  const ready = !!plan && consent && (!pickSim || !!simType) && !sending;

  const send = async () => {
    if (!plan) return;
    setSending(true);
    setError('');
    try {
      await requestNumber({
        planId: plan.id,
        simType: pickSim && simType ? simType : undefined,
        note: note.trim() || undefined,
        consent,
      });
      router.dismissTo('/partners/kt');
    } catch (e) {
      setError(errorText(e));
      home.reload();
    } finally {
      setSending(false);
    }
  };

  return (
    <Screen
      header={header}
      keyboard
      gap={18}
      footer={
        <View style={{ gap: 6 }}>
          <Button label="Хүсэлт илгээх" disabled={!ready} loading={sending} onPress={send} />
          {!!error && (
            <Text variant="small" color="danger" align="center">
              {error}
            </Text>
          )}
        </View>
      }>
      <View style={{ gap: 10 }}>
        <Text variant="title" color="primary">
          Багц
        </Text>
        <View style={styles.chips}>
          {data.plans.map((p) => (
            <Chip key={p.id} label={planName(p)} selected={p.id === planId} onPress={() => setPlanId(p.id)} />
          ))}
        </View>
        {plan ? (
          <Card variant="soft" tint={metaFor(ktKind, plan.kind, ktKind.sim).bg} style={{ gap: 4 }}>
            <Text variant="bodyStrong" color="primary">
              {planName(plan)}
            </Text>
            <Text variant="caption" color="text">
              {planSummary(plan)}
            </Text>
          </Card>
        ) : (
          <Text variant="caption" color="textMuted">
            {data.plans.length ? 'Багцаа сонгоно уу.' : 'Одоогоор худалдаанд гарсан багц алга.'}
          </Text>
        )}
      </View>

      {pickSim && (
        <View style={{ gap: 10 }}>
          <Text variant="title" color="primary">
            SIM-ийн төрөл
          </Text>
          <View style={styles.options}>
            <OptionCard title="SIM карт" subtitle="Биет карт" selected={simType === 'sim'} onPress={() => setSimType('sim')} />
            <OptionCard title="eSIM" subtitle="Утсанд суулгана" selected={simType === 'esim'} onPress={() => setSimType('esim')} />
          </View>
          <Text variant="small" color="textMuted">
            Утас тань eSIM дэмждэг эсэхийг утасныхаа тохиргооны үүрэн холбооны хэсгээс шалгаарай.
          </Text>
        </View>
      )}

      <TextField label="KT-ийн агентад тэмдэглэл" optional value={note} onChangeText={setNote} maxLength={500} multiline placeholder="Жишээ нь: нислэгийн өдөр, холбогдох цаг" />

      <View style={styles.consentBox}>
        <View style={styles.row}>
          <Icon icon={ShieldCheck} size={18} color={palette.navy} />
          <Text variant="bodyStrong" color="primary">
            KT-д дамжих мэдээлэл
          </Text>
        </View>
        <Text variant="caption" color="text">
          Таны нэр, паспортын мэдээлэл, утасны дугаар KT-ийн агентад очно.
        </Text>
        {!!data.request.consentText && (
          <Text variant="caption" color="textMuted">
            {data.request.consentText}
          </Text>
        )}
        <Checkbox checked={consent} onChange={setConsent} label="Дээрх мэдээллээ KT-д дамжуулахыг зөвшөөрч байна" required />
      </View>

      <View style={styles.row}>
        <Icon icon={Info} size={18} color="textMuted" />
        <Text variant="caption" color="textMuted" style={{ flex: 1 }}>
          Агент уулзалтын цаг товлоход танд мэдэгдэл очно. Уулзалт товлогдохоос өмнө хүсэлтээ цуцалж болно.
        </Text>
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  chips: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  options: { flexDirection: 'row', gap: 10 },
  row: { flexDirection: 'row', alignItems: 'center', gap: 10 },
  consentBox: { backgroundColor: palette.ground, borderRadius: radius.card, padding: 14, gap: 10 },
});

export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';
