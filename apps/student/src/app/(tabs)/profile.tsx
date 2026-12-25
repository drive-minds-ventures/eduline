import { useCallback, useState } from "react";
import type { QPayList } from "@eduline/api";
import { api } from "@/lib/api";
import { router, useFocusEffect } from "expo-router";
import { Wallet, ClipboardList, FileText, LogOut, Repeat, ShieldCheck, Users } from "lucide-react-native";
import { View } from "react-native";

import { demoAccounts, demoGuardian } from "@/data/mock/users";
import { DeleteAccountRow } from "@/features/DeleteAccountRow";
import { DiagnosticsPreference } from "@/features/diagnostics/DiagnosticsPreference";
import { openPrivacyPolicy, openTerms } from "@/features/legal";
import { ProgramSwitcher } from "@/features/ProgramSwitcher";
import { IS_PRODUCTION } from "@/lib/auth";
import { useSession } from "@/state/session";
import { groupThemes } from "@/theme";
import { Avatar, Card, ListRow, Screen, Tag, Text } from "@/ui";

/**
 * M45 — Профайл (full version in Phase 7).
 * For now: who is signed in, a demo-profile switcher (for testing; remove before the public release), sign out
 * and account deletion.
 */
export default function ProfileScreen() {
  const user = useSession((s) => s.user);
  const signInDemo = useSession((s) => s.signInDemo);
  const signInDemoGuardian = useSession((s) => s.signInDemoGuardian);
  const signOut = useSession((s) => s.signOut);
  const owner = user?.id;
  const [paymentOwner, setPaymentOwner] = useState<string>();
  useFocusEffect(useCallback(() => {
    let active = true;
    setPaymentOwner(undefined);
    if (owner) {
      void api<QPayList>("/v1/payments?summary=1").then(list => {
        if (active && list.mode !== "off") setPaymentOwner(owner);
      }).catch(() => { /* Hide unavailable payments. */ });
    }
    return () => { active = false; };
  }, [owner]));
  if (!user) return null;
  const theme = groupThemes[user.group];

  return (
    <Screen inTabs>
      <Text variant="h1">Профайл</Text>

      <Card style={{ flexDirection: "row", alignItems: "center", gap: 14 }}>
        <Avatar group={user.group} size={64} ring />
        <View style={{ flex: 1, gap: 4 }}>
          <Text variant="h4">{user.firstName || "Шинэ хэрэглэгч"}</Text>
          <Text variant="caption" color="textMuted">
            {user.phone || user.email}
          </Text>
          <Tag label={theme.title} tone="success" />
        </View>
      </Card>

      <DiagnosticsPreference />
      {(user.programs?.length ?? 0) > 1 && (
        <View style={{ gap: 10 }}>
          <Text variant="kicker" color="textMuted">
            Хөтөлбөр солих
          </Text>
          <ProgramSwitcher />
        </View>
      )}
      <Card padding={0}>
        <ListRow icon={ClipboardList} title="Материал ба анкет" subtitle="Бөглөх анкет, илгээх бичиг баримт"
          onPress={() => router.push("/documents")} divider={false} />
      </Card>
      <Card padding={0}>
        {paymentOwner === user.id && <ListRow
          icon={Wallet}
          title="Төлбөр"
          subtitle="Нэхэмжлэх, төлбөрийн түүх"
          onPress={() => router.push("/payments")}
          divider
        />}
        <ListRow
          icon={Users}
          title="Эцэг эх, асран хамгаалагч"
          subtitle="Урилгын код үүсгэж ирц, хичээлийн явцаа хуваалцах"
          onPress={() => router.push("/guardians")}
          divider={false}
        />
      </Card>

      {!IS_PRODUCTION && (
      <View style={{ gap: 10 }}>
        <Text variant="kicker" color="textMuted">
          Демо профайл солих
        </Text>
        <Card padding={0}>
          {demoAccounts.map((a) => {
            const current = a.email === user.email;
            return (
              <ListRow
                key={a.user.id}
                icon={Repeat}
                title={`${a.label} · ${a.user.firstName}`}
                subtitle={groupThemes[a.user.group].description}
                right={
                  current ? <Tag label="Одоогийн" tone="primary" /> : undefined
                }
                chevron={!current}
                onPress={current ? undefined : () => void signInDemo(a.user.id)}
                divider
              />
            );
          })}
          <ListRow
            icon={Users}
            title={`${demoGuardian.label} · ${demoGuardian.name}`}
            subtitle="Хүүхдийнхээ явцыг харах (зөвхөн унших)"
            onPress={() => void signInDemoGuardian()}
            divider={false}
          />
        </Card>
      </View>
      )}

      <Card padding={0}>
        <ListRow icon={ShieldCheck} title="Нууцлалын бодлого" onPress={openPrivacyPolicy} divider />
        <ListRow icon={FileText} title="Үйлчилгээний нөхцөл" onPress={openTerms} divider />
        <ListRow
          icon={LogOut}
          title="Гарах"
          destructive
          chevron={false}
          onPress={signOut}
        />
        <DeleteAccountRow />
      </Card>
    </Screen>
  );
}

// A crash here shows "try again" instead of a blank screen (features/appUpdate/ScreenError).
export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';
