import type { GuardianInvite, GuardianLink } from '@eduline/api';
import { Redirect } from 'expo-router';
import { Copy, Share2, Trash2, UserPlus } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, Alert, Platform, Share, StyleSheet, View } from 'react-native';

import {
  guardianErrorText,
  inviteGuardian,
  relationLabel,
  removeGuardian,
  useMyGuardians,
} from '@/features/guardian/api';
import { goBack } from '@/features/navigation';
import { useSession } from '@/state/session';
import { palette } from '@/theme';
import { Button, Card, Chip, InfoBanner, Screen, ScreenHeader, SectionHeader, Tag, Text, TextField } from '@/ui';
import { metaFor } from '@/lib/known';

const RELATIONS: GuardianLink['relation'][] = ['mother', 'father', 'other'];

/** Student screen to invite parents/guardians via a one-time XXXX-XXXX code and manage existing links. */
export default function StudentGuardiansScreen() {
  const user = useSession((s) => s.user);
  const guardian = useSession((s) => s.guardian);
  const list = useMyGuardians(Boolean(user));

  const [relation, setRelation] = useState<GuardianLink['relation']>('mother');
  const [fullName, setFullName] = useState('');
  const [phone, setPhone] = useState('');
  const [email, setEmail] = useState('');
  const [busy, setBusy] = useState(false);
  const [removingId, setRemovingId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [createdInvite, setCreatedInvite] = useState<GuardianInvite | null>(null);
  const [copied, setCopied] = useState(false);

  if (!user) return <Redirect href={guardian ? '/guardian' : '/welcome'} />;

  const handleInvite = async () => {
    if (!fullName.trim() || !phone.trim() || busy) return;
    setBusy(true);
    setError(null);
    setCopied(false);
    try {
      const inv = await inviteGuardian({
        relation,
        fullName: fullName.trim(),
        phone: phone.trim(),
        ...(email.trim() ? { email: email.trim() } : {}),
      });
      setCreatedInvite(inv);
      setFullName('');
      setPhone('');
      setEmail('');
      list.reload();
    } catch (e) {
      setError(guardianErrorText(e));
    } finally {
      setBusy(false);
    }
  };

  const performRemove = async (id: string) => {
    setRemovingId(id);
    setError(null);
    try {
      await removeGuardian(id);
      if (createdInvite?.id === id) setCreatedInvite(null);
      list.reload();
    } catch (e) {
      setError(guardianErrorText(e));
    } finally {
      setRemovingId(null);
    }
  };

  const handleRemove = (g: GuardianLink) => {
    if (g.status !== 'active') {
      void performRemove(g.id);
      return;
    }
    const msg = `${g.fullName} таны сургалт болон бүртгэлийн мэдээллийг харах эрхгүй болно. Холболт салгах уу?`;
    if (Platform.OS === 'web') {
      if (typeof window === 'undefined' || window.confirm(msg)) void performRemove(g.id);
      return;
    }
    Alert.alert('Холболт салгах уу?', msg, [
      { text: 'Болих', style: 'cancel' },
      { text: 'Салгах', style: 'destructive', onPress: () => void performRemove(g.id) },
    ]);
  };

  const handleShareCode = async (code: string) => {
    const message = `Eduline эцэг эхийн урилгын код: ${code}. Аппын нэвтрэх хэсгийн "Эцэг эх үү? Урилгын кодоор нэгдэх" холбоосоор орж холбогдоно уу.`;
    if (Platform.OS === 'web' && typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
      await navigator.clipboard
        .writeText(code)
        .then(() => setCopied(true))
        .catch(() => undefined);
      return;
    }
    await Share.share({ message }).catch(() => undefined);
  };

  return (
    <Screen
      keyboard
      gap={16}
      header={<ScreenHeader title="Эцэг эх, асран хамгаалагч" onBack={() => goBack('/profile')} />}
      onRefresh={list.reload}
      refreshing={list.refreshing}>
      <Text variant="body" color="textMuted">
        Эцэг эхээ урьж холбосноор тэд таны сургалтын анги, хичээлийн хуваарь, ирц болон явцыг зөвхөн унших эрхтэйгээр харах боломжтой.
      </Text>

      {createdInvite && (
        <Card style={styles.codeCard}>
          <Tag label="Нэг удаагийн урилгын код · 7 хоног хүчинтэй" tone="success" />
          <Text variant="display" color="primary" style={styles.codeText}>
            {createdInvite.inviteCode}
          </Text>
          <Text variant="caption" color="textMuted">
            Энэ кодыг {createdInvite.fullName} ({metaFor(relationLabel, createdInvite.relation, relationLabel.other)})-д дамжуулна уу. Код зөвхөн одоо харагдана.
          </Text>
          <Button
            label={copied ? 'Хууллаа!' : Platform.OS === 'web' ? 'Код хуулах' : 'Код хуваалцах'}
            iconLeft={Platform.OS === 'web' ? Copy : Share2}
            variant="secondary"
            size="sm"
            onPress={() => void handleShareCode(createdInvite.inviteCode)}
          />
        </Card>
      )}

      {(error || list.error) && <InfoBanner title="Алдаа" body={error ?? list.error ?? ''} tint={palette.redSoft} fg={palette.redDeep} />}

      <View style={styles.section}>
        <SectionHeader title="Холбогдсон болон уригдсан" />
        {list.loading && list.items.length === 0 ? (
          <ActivityIndicator color={palette.navy} />
        ) : list.items.length === 0 ? (
          !list.error && (
            <Card variant="dashed">
              <Text variant="caption" color="textMuted">
                Одоогоор холбогдсон эцэг эх алга. Доорх хэсгээс урилгын код үүсгэнэ үү.
              </Text>
            </Card>
          )
        ) : (
          list.items.map((g) => (
            <Card key={g.id} style={styles.linkCard}>
              <View style={styles.rowBetween}>
                <View style={{ flex: 1, gap: 2 }}>
                  <Text variant="title" color="primary">
                    {g.fullName}
                  </Text>
                  <Text variant="caption" color="textMuted">
                    {metaFor(relationLabel, g.relation, relationLabel.other)} · {g.phone}
                  </Text>
                </View>
                <Tag label={g.status === 'active' ? 'Холбогдсон' : 'Уригдсан'} tone={g.status === 'active' ? 'success' : 'warning'} size="sm" />
              </View>
              <Button
                label={g.status === 'active' ? 'Холболт салгах' : 'Урилга цуцлах'}
                iconLeft={Trash2}
                variant="outline"
                size="xs"
                loading={removingId === g.id}
                disabled={removingId !== null && removingId !== g.id}
                onPress={() => handleRemove(g)}
              />
            </Card>
          ))
        )}
      </View>

      {list.items.length < 3 && (
        <View style={styles.section}>
          <SectionHeader title="Шинэ урилга үүсгэх" />
          <Card style={{ gap: 12 }}>
            <View style={{ gap: 6 }}>
              <Text variant="captionStrong" color="textMuted">
                Таны хэн болох
              </Text>
              <View style={styles.chipRow}>
                {RELATIONS.map((rel) => (
                  <Chip key={rel} label={relationLabel[rel]} selected={relation === rel} onPress={() => setRelation(rel)} />
                ))}
              </View>
            </View>
            <TextField
              label="Овог нэр *"
              placeholder="Жишээ: Бат-Эрдэнэ Саран"
              value={fullName}
              onChangeText={setFullName}
            />
            <TextField
              label="Утасны дугаар *"
              placeholder="99112233"
              keyboardType="phone-pad"
              value={phone}
              onChangeText={setPhone}
            />
            <TextField
              label="Имэйл (заавал биш)"
              placeholder="parent@example.com"
              keyboardType="email-address"
              autoCapitalize="none"
              value={email}
              onChangeText={setEmail}
            />
            <Button
              label="Урилгын код үүсгэх"
              iconLeft={UserPlus}
              loading={busy}
              disabled={!fullName.trim() || !phone.trim()}
              onPress={() => void handleInvite()}
            />
          </Card>
        </View>
      )}
    </Screen>
  );
}

const styles = StyleSheet.create({
  section: { gap: 10 },
  codeCard: { gap: 10, backgroundColor: palette.greenSoft },
  codeText: { letterSpacing: 3, textAlign: 'center', paddingVertical: 4 },
  linkCard: { gap: 10 },
  rowBetween: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 8 },
  chipRow: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
});
