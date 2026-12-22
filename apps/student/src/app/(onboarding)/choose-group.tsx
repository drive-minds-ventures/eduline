import { ArrowLeft, ArrowRight, RefreshCw } from 'lucide-react-native';
import { useState } from 'react';
import { StyleSheet, View } from 'react-native';

import type { ApplyFrom, Degree } from '@/data/types';
import { SignupCode, useSignupCode } from '@/features/SignupCode';
import { useSession } from '@/state/session';
import { palette, radius, type Group } from '@/theme';
import { Button, Chip, GroupRadioCard, Icon, IconButton, Logo, OptionCard, Screen, Text } from '@/ui';

const groups: Group[] = ['academy', 'language', 'higher'];
const degrees: { value: Degree; label: string }[] = [
  { value: 'ba', label: 'Бакалавр' },
  { value: 'ma', label: 'Магистр' },
  { value: 'phd', label: 'Доктор' },
];

/**
 * M07 — Бүлгээ сонгох. The choice drives home, schools, journey steps and forms.
 * M08 (Танилцъя) is skipped for now, so this completes registration: it creates the Eduline account
 * and the `bitrix-link` edge function links it to a Bitrix24 contact and a new deal.
 */
export default function ChooseGroupScreen() {
  const email = useSession((s) => s.draft?.email ?? '');
  const otp = useSignupCode(email);
  const completeSignUp = useSession((s) => s.completeSignUp);
  const signOut = useSession((s) => s.signOut);
  const [group, setGroup] = useState<Group>('higher');
  const [applyFrom, setApplyFrom] = useState<ApplyFrom>('mn');
  const [degree, setDegree] = useState<Degree>('ba');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  const submit = async () => {
    if (busy || otp.sending) return;
    if (!otp.sent) return otp.send();
    setBusy(true);
    setError(undefined);
    const message = await completeSignUp({ group, applyFrom, degree, emailCode: otp.code });
    // On success the layout redirects home and this screen unmounts.
    if (message) {
      setBusy(false);
      setError(message);
    }
  };

  // Clears the sign-up draft; the (onboarding) layout then redirects to welcome.
  const cancel = () => {
    if (busy || otp.sending) return;
    if (!otp.sent) return signOut();
    setError(undefined);
    otp.reset();
  };

  return (
    <Screen
      keyboard
      gap={16}
      header={
        <View style={styles.header}>
          <IconButton icon={ArrowLeft} accessibilityLabel={otp.sent ? 'Буцах' : 'Бүртгэлээ цуцлах'} onPress={cancel} />
          <Logo size="sm" />
          <View style={{ width: 44 }} />
        </View>
      }
      footer={
        <>
          {!otp.sent && <View style={styles.hint}>
            <Icon icon={RefreshCw} size={14} color="textMuted" />
            <Text variant="caption" color="textMuted">
              Дараа нь Профайл хэсгээс сольж болно
            </Text>
          </View>}
          {error && (
            <Text variant="body" color={palette.redDeep} align="center" accessibilityLiveRegion="polite">
              {error}
            </Text>
          )}
          <Button label={otp.sent ? 'Баталгаажуулж бүртгүүлэх' : 'Имэйлээр код авах'} iconRight={ArrowRight}
            disabled={otp.sent && otp.code.length !== 6} loading={busy || otp.sending} onPress={submit} />
        </>
      }>
      <SignupCode otp={otp} busy={busy} />
      {!otp.sent && <>
        <View style={{ gap: 6 }}>
          <Text variant="h1" style={{ fontSize: 25, lineHeight: 30 }}>
            Та аль бүлэгт хамаарах вэ?
          </Text>
          <Text variant="body" color="textMuted">
            Нүүр хуудас, сургуулиуд, алхмууд таны бүлэгт тохирно.
          </Text>
        </View>

        <View style={{ gap: 10 }} accessibilityRole="radiogroup" accessibilityLabel="Бүлэг">
          {groups.map((g) => (
            <GroupRadioCard key={g} group={g} selected={group === g} onPress={() => setGroup(g)} />
          ))}
        </View>

        {group === 'higher' && (
          <View style={styles.higher}>
            <Text variant="bodyBold" color="primary">
              Хаанаас өргөдөл гаргах вэ?
            </Text>
            <View style={styles.row} accessibilityRole="radiogroup">
              <OptionCard title="Монголоос" subtitle="Виз мэдүүлнэ" selected={applyFrom === 'mn'} onPress={() => setApplyFrom('mn')} />
              <OptionCard title="Солонгосоос" subtitle="Солонгост суралцаж байгаа" selected={applyFrom === 'kr'} onPress={() => setApplyFrom('kr')} />
            </View>
            <View style={styles.row}>
              {degrees.map((d) => (
                <Chip key={d.value} label={d.label} size="lg" flex selected={degree === d.value} onPress={() => setDegree(d.value)} />
              ))}
            </View>
          </View>
        )}
      </>}
    </Screen>
  );
}

const styles = StyleSheet.create({
  header: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', paddingHorizontal: 20, paddingTop: 8 },
  hint: { flexDirection: 'row', gap: 8, alignItems: 'center', justifyContent: 'center' },
  higher: { backgroundColor: palette.blueSoft, borderRadius: radius.lgCard, padding: 14, gap: 12 },
  row: { flexDirection: 'row', gap: 8 },
});
