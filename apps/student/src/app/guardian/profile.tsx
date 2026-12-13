import { LogOut, Repeat, Users } from 'lucide-react-native';
import { View } from 'react-native';

import { demoAccounts, demoGuardian } from '@/data/mock/users';
import { DeleteAccountRow } from '@/features/DeleteAccountRow';
import { relationLabel } from '@/features/guardian/api';
import { childName } from '@/features/guardian/components';
import { useSession } from '@/state/session';
import { groupThemes, palette } from '@/theme';
import { Card, IconTile, ListRow, Screen, Tag, Text } from '@/ui';

/** Parent profile: who is signed in, their children, sign out and account deletion (plus a demo-profile switcher in development). */
export default function GuardianProfileScreen() {
  const guardian = useSession((s) => s.guardian);
  const signInDemo = useSession((s) => s.signInDemo);
  const signInDemoGuardian = useSession((s) => s.signInDemoGuardian);
  const signOut = useSession((s) => s.signOut);
  if (!guardian) return null;
  const isDemo = guardian.email === demoGuardian.email;

  return (
    <Screen inTabs>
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
                subtitle={`Та: ${relationLabel[c.relation]}`}
                chevron={false}
                divider={i < guardian.children.length - 1}
              />
            ))}
          </Card>
        </View>
      )}

      {__DEV__ && (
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

      <Card padding={0}>
        <ListRow icon={LogOut} title="Гарах" destructive chevron={false} onPress={signOut} />
        <DeleteAccountRow />
      </Card>
    </Screen>
  );
}
