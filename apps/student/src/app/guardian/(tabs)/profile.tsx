import { FileText, LogOut, Plus, Repeat, ShieldCheck, Users } from 'lucide-react-native';
import { useState } from 'react';
import { View } from 'react-native';

import { demoAccounts, demoGuardian } from '@/data/mock/users';
import { DeleteAccountRow } from '@/features/DeleteAccountRow';
import { DiagnosticsPreference } from '@/features/diagnostics/DiagnosticsPreference';
import { acceptGuardianInvite, guardianErrorText, relationLabel, validateInviteCode } from '@/features/guardian/api';
import { childName } from '@/features/guardian/components';
import { openPrivacyPolicy, openTerms } from '@/features/legal';
import { IS_PRODUCTION } from '@/lib/auth';
import { useSession } from '@/state/session';
import { groupThemes, palette } from '@/theme';
import { Button, Card, IconTile, InfoBanner, ListRow, Screen, Tag, Text, TextField } from '@/ui';
import { metaFor } from '@/lib/known';

/** Parent profile: who is signed in, linked children, link another child by code, demo switcher, sign out and account deletion. */
export default function GuardianProfileScreen() {
  const guardian = useSession((s) => s.guardian);
  const reloadGuardian = useSession((s) => s.reloadGuardian);
  const signInDemo = useSession((s) => s.signInDemo);
  const signInDemoGuardian = useSession((s) => s.signInDemoGuardian);
  const signOut = useSession((s) => s.signOut);

  const [code, setCode] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [linkedMsg, setLinkedMsg] = useState<string | null>(null);

  if (!guardian) return null;
  const isDemo = guardian.email === demoGuardian.email;

  const handleLinkChild = async () => {
    if (busy) return;
    const codeErr = validateInviteCode(code);
    if (codeErr) {
      setError(codeErr);
      return;
    }
    setBusy(true);
    setError(null);
    setLinkedMsg(null);
    try {
      const child = await acceptGuardianInvite(code);
      setCode('');
      setLinkedMsg(`${childName(child)} амжилттай холбогдлоо.`);
      await reloadGuardian();
    } catch (e) {
      setError(guardianErrorText(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Screen inTabs keyboard>
      <Text variant="h1">Профайл</Text>

      <Card style={{ flexDirection: 'row', alignItems: 'center', gap: 14 }}>
        <IconTile icon={Users} size={64} radius={32} bg={palette.blueSoft} fg={palette.navy} iconSize={28} />
        <View style={{ flex: 1, gap: 4 }}>
          <Text variant="h4">{isDemo ? demoGuardian.name : 'Эцэг эх'}</Text>
          <Text variant="caption" color="textMuted">
            {guardian.email}
          </Text>
          <Tag label="Эцэг эх · зөвхөн харах" tone="primary" />
        </View>
      </Card>

      {guardian.children.length > 0 && (
        <View style={{ gap: 10 }}>
          <Text variant="kicker" color="textMuted">
            Холбогдсон хүүхэд
          </Text>
          <Card padding={0}>
            {guardian.children.map((c, i) => (
              <ListRow
                key={c.studentId}
                icon={Users}
                title={childName(c)}
                subtitle={`Та: ${metaFor(relationLabel, c.relation, relationLabel.other)}`}
                chevron={false}
                divider={i < guardian.children.length - 1}
              />
            ))}
          </Card>
        </View>
      )}

      <View style={{ gap: 10 }}>
        <Text variant="kicker" color="textMuted">
          Хүүхэд нэмж холбох
        </Text>
        <Card style={{ gap: 12 }}>
          <Text variant="caption" color="textMuted">
            Хүүхдийнхээ апп-аас авсан 8 оронтой урилгын кодыг оруулж холбоно уу.
          </Text>
          <TextField
            label="Урилгын код"
            placeholder="ABCD-EFGH"
            autoCapitalize="characters"
            autoCorrect={false}
            value={code}
            onChangeText={(t) => {
              setCode(t);
              setError(null);
            }}
            error={error ?? undefined}
          />
          {linkedMsg && <InfoBanner body={linkedMsg} tint={palette.greenSoft} fg={palette.greenText} />}
          <Button
            label="Хүүхэд холбох"
            iconLeft={Plus}
            loading={busy}
            disabled={!code.trim()}
            onPress={() => void handleLinkChild()}
          />
        </Card>
      </View>

      {!IS_PRODUCTION && (
      <View style={{ gap: 10 }}>
        <Text variant="kicker" color="textMuted">
          Демо профайл солих
        </Text>
        <Card padding={0}>
          {demoAccounts.map((a) => (
            <ListRow
              key={a.user.id}
              icon={Repeat}
              title={`${a.label} · ${a.user.firstName}`}
              subtitle={groupThemes[a.user.group].description}
              onPress={() => void signInDemo(a.user.id)}
            />
          ))}
          <ListRow
            icon={Users}
            title={`${demoGuardian.label} · ${demoGuardian.name}`}
            subtitle="Хүүхдийнхээ явцыг харах (зөвхөн унших)"
            right={isDemo ? <Tag label="Одоогийн" tone="primary" /> : undefined}
            chevron={!isDemo}
            onPress={isDemo ? undefined : () => void signInDemoGuardian()}
            divider={false}
          />
        </Card>
      </View>
      )}

      <DiagnosticsPreference />
      <Card padding={0}>
        <ListRow icon={ShieldCheck} title="Нууцлалын бодлого" onPress={openPrivacyPolicy} divider />
        <ListRow icon={FileText} title="Үйлчилгээний нөхцөл" onPress={openTerms} divider />
        <ListRow icon={LogOut} title="Гарах" destructive chevron={false} onPress={signOut} />
        <DeleteAccountRow />
      </Card>
    </Screen>
  );
}

// A crash here shows "try again" instead of a blank screen (features/appUpdate/ScreenError).
export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';
