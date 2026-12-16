import { router } from 'expo-router';
import { FileSignature, ShieldCheck } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, StyleSheet, View } from 'react-native';

import { ContractBody, SignedCopyButton } from '@/features/contract/ContractBody';
import { formatDate, useContractOnFocus } from '@/features/contract/contract';
import { goBack } from '@/features/navigation';
import { useSession } from '@/state/session';
import { colors, palette } from '@/theme';
import { Button, Checkbox, InfoBanner, Mascot, Screen, ScreenHeader, Tag, Text } from '@/ui';

/**
 * Гэрээ — journey step 5 (Bitrix24 stage 4.1 ГЭРЭЭ). The student reads the contract, agrees, then signs on
 * /contract/sign. Once signed this screen shows the signed copy. Backend: modules/contracts.
 */
export default function ContractScreen() {
  const user = useSession((s) => s.user);
  const { data, error, refresh, refreshing } = useContractOnFocus(user);
  const [agreed, setAgreed] = useState(false);
  const [opened, setOpened] = useState(false);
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
  // pending_guardian: the student signed while under 18 and a parent hasn't co-signed yet; the contract isn't
  // complete until they do.
  const signed = (data.status === 'signed' || data.status === 'pending_guardian') && signature;
  const waitingParent = data.status === 'pending_guardian';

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
              label={contract?.documentUrl && !opened ? 'Эхлээд гэрээгээ нээж уншина уу' : 'Гарын үсэг зурах'}
              iconLeft={FileSignature}
              disabled={!agreed || (!!contract?.documentUrl && !opened)}
              onPress={() => router.push('/contract/sign')}
            />
          </View>
        )
      }>
      {signed && waitingParent ? (
        <InfoBanner
          icon={ShieldCheck}
          kicker="Эцэг эхийн гарын үсэг хүлээгдэж байна"
          title={`${formatDate(signature.signedAt)}-нд гарын үсэг зурсан`}
          body={`${signature.signerName}. Эцэг, эх эсвэл асран хамгаалагч тань гэрээг хамт баталгаажуулсны дараа гэрээ хүчин төгөлдөр болж, зөвлөх тань төлбөрийн алхмыг нээнэ.`}
          tint={palette.amberSoft}
          fg={palette.amberText}
        />
      ) : signed ? (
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
        data.guardianRequired &&
        !waitingParent && (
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

      {signed && <SignedCopyButton url={data.signedDocumentUrl} />}
      <ContractBody contract={contract} onOpen={() => setOpened(true)} />
    </Screen>
  );
}

const styles = StyleSheet.create({
  center: { flex: 1, alignItems: 'center', justifyContent: 'center', gap: 14 },
});
