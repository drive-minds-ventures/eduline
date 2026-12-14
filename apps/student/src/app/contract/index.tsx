import { router } from 'expo-router';
import { FileSignature, ShieldCheck } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, StyleSheet, View } from 'react-native';

import { formatDate, useContractOnFocus } from '@/features/contract/contract';
import { goBack } from '@/features/navigation';
import { useSession } from '@/state/session';
import { colors, palette } from '@/theme';
import { Button, Card, Checkbox, InfoBanner, Mascot, Screen, ScreenHeader, Tag, Text } from '@/ui';

/**
 * Гэрээ — journey step 5 (Bitrix24 stage 4.1 ГЭРЭЭ). The student reads the contract, agrees, then signs on
 * /contract/sign. Once signed this screen shows the signed copy. Backend: modules/contracts.
 */
export default function ContractScreen() {
  const user = useSession((s) => s.user);
  const { data, error, refresh, refreshing } = useContractOnFocus(user);
  const [agreed, setAgreed] = useState(false);
  if (!user) return null;

  const back = () => goBack('/journey');
  const header = <ScreenHeader title="Гэрээ" subtitle="5-р алхам · Гэрээ ба төлбөр" onBack={back} />;

  if (!data) {
    return (
      <Screen header={header} scroll={false}>
        <View style={styles.center}>
          {error ? (
            <>
              <Text variant="bodyLg" color="textMuted" align="center">
                Гэрээг одоохондоо ачаалж чадсангүй.
              </Text>
              <Button label="Дахин оролдох" variant="outline" inline onPress={refresh} />
            </>
          ) : (
            <ActivityIndicator color={colors.primary} />
          )}
        </View>
      </Screen>
    );
  }

  if (data.status === 'not_ready' || !data.contract) {
    return (
      <Screen header={header} onRefresh={refresh} refreshing={refreshing} gap={16}>
        <View style={{ alignItems: 'center', gap: 14, paddingTop: 24 }}>
          <Mascot group={user.group} height={150} />
          <Tag label="Бэлтгэж байна" tone="warning" />
          <Text variant="h2" align="center">
            Гэрээ тань удахгүй бэлэн болно
          </Text>
          <Text variant="bodyLg" color="textMuted" align="center" style={{ maxWidth: 300 }}>
            Зөвлөх тань зөвлөгөөний дараа гэрээг бэлтгэнэ. Бэлэн болмогц энд гарч, мэдэгдэл ирнэ.
          </Text>
        </View>
      </Screen>
    );
  }

  const { contract, signature } = data;
  const signed = data.status === 'signed' && signature;

  return (
    <Screen
      header={header}
      gap={16}
      onRefresh={refresh}
      refreshing={refreshing}
      footer={
        signed ? undefined : (
          <View style={{ gap: 12 }}>
            <Checkbox
              checked={agreed}
              onChange={setAgreed}
              label="Гэрээний нөхцөлтэй бүрэн танилцсан бөгөөд зөвшөөрч байна."
            />
            <Button
              label="Гарын үсэг зурах"
              iconLeft={FileSignature}
              disabled={!agreed}
              onPress={() => router.push('/contract/sign')}
            />
          </View>
        )
      }>
      {signed ? (
        <InfoBanner
          icon={ShieldCheck}
          kicker="Баталгаажсан"
          title={`${formatDate(signature.signedAt)}-нд гарын үсэг зурсан`}
          body={`${signature.signerName}. Төлбөрийн алхмыг зөвлөх тань удахгүй нээнэ.`}
          tint={palette.greenSoft}
        />
      ) : (
        <Text variant="bodyLg" color="textMuted">
          Гэрээгээ анхааралтай уншаад, зөвшөөрч байвал гарын үсгээ зурна уу.
        </Text>
      )}
      {data.guardianSignature ? (
        <InfoBanner
          icon={ShieldCheck}
          kicker="Эцэг эх"
          title={`${formatDate(data.guardianSignature.signedAt)}-нд хамт баталгаажуулсан`}
          body={data.guardianSignature.signerName}
          tint={palette.greenSoft}
        />
      ) : (
        data.guardianRequired && (
          <InfoBanner
            kicker="18 нас хүрээгүй"
            body={
              signed
                ? 'Таны эцэг, эх эсвэл асран хамгаалагч Eduline аппаараа гэрээг хамт баталгаажуулна.'
                : 'Таныг гарын үсэг зурсны дараа эцэг, эх эсвэл асран хамгаалагч тань Eduline аппаараа гэрээг хамт баталгаажуулна.'
            }
            tint={palette.amberSoft}
            fg={palette.amberText}
          />
        )
      )}

      <Card padding={18} style={{ gap: 14 }}>
        <View style={styles.titleRow}>
          <Text variant="h3" style={{ flex: 1 }}>
            {contract.title}
          </Text>
          {contract.draft && <Tag label="Төсөл" tone="warning" size="sm" />}
        </View>
        {contract.sections.map((s) => (
          <View key={s.heading} style={{ gap: 6 }}>
            <Text variant="bodyBold">{s.heading}</Text>
            {s.paragraphs.map((p, i) => (
              <Text key={i} variant="body" color="text">
                {p}
              </Text>
            ))}
          </View>
        ))}
        <Text variant="small" color="textMuted">
          Хувилбар {contract.version}
        </Text>
      </Card>
    </Screen>
  );
}

const styles = StyleSheet.create({
  center: { flex: 1, alignItems: 'center', justifyContent: 'center', gap: 14 },
  titleRow: { flexDirection: 'row', alignItems: 'flex-start', gap: 10 },
});
