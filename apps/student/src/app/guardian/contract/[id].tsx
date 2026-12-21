import { router, useLocalSearchParams } from 'expo-router';
import { FileSignature, ShieldCheck } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, StyleSheet, View } from 'react-native';

import { ContractBody, SignedCopyButton } from '@/features/contract/ContractBody';
import { formatDate, type ContractScope } from '@/features/contract/contract';
import { relationLabel } from '@/features/guardian/api';
import { childName } from '@/features/guardian/components';
import { useChildContract } from '@/features/guardian/contract';
import { useReloadOnFocus } from '@/lib/useGet';
import { goBack } from '@/features/navigation';
import { useSession } from '@/state/session';
import { colors, palette } from '@/theme';
import { Button, Checkbox, InfoBanner, Screen, ScreenHeader, Text } from '@/ui';
import { metaFor } from '@/lib/known';

/**
 * The child's contract, for the parent (no artboard; built like the child's /contract). The parent reads the
 * copy the child signed and, for a child under 18, co-signs it on /guardian/contract/sign.
 */
export default function GuardianContractScreen() {
  const { id, classId, scope } = useLocalSearchParams<{ id: string; classId?: string; scope?: ContractScope }>();
  const child = useSession((s) => s.guardian?.children.find((c) => c.studentId === id));
  const { data, error, loading, refreshing, reload } = useChildContract(id, classId, scope);
  const [agreed, setAgreed] = useState(false);
  const [opened, setOpened] = useState(false);
  useReloadOnFocus(reload);

  const header = (
    <ScreenHeader title="Гэрээ" subtitle={child ? childName(child) : undefined} onBack={() => goBack('/guardian/progress')} />
  );

  if (!data) {
    return (
      <Screen header={header} scroll={false}>
        <View style={styles.center}>
          {loading ? (
            <ActivityIndicator color={colors.primary} />
          ) : (
            <>
              <Text variant="bodyLg" color="textMuted" align="center">
                {error ?? 'Гэрээг ачаалж чадсангүй.'}
              </Text>
              <Button label="Дахин оролдох" variant="outline" inline onPress={reload} />
            </>
          )}
        </View>
      </Screen>
    );
  }

  const { contract, studentSignature, guardianSignature } = data;
  const resolvedClassId = classId ?? data.classId ?? undefined;
  const canSign = data.status === 'ready' && data.guardianRequired;

  return (
    <Screen
      header={header}
      gap={16}
      onRefresh={reload}
      refreshing={refreshing}
      footer={
        canSign ? (
          <View style={{ gap: 12 }}>
            <Checkbox
              checked={agreed}
              onChange={setAgreed}
              label="Гэрээний нөхцөлтэй бүрэн танилцсан бөгөөд хүүхдийнхээ өмнөөс хамт зөвшөөрч байна."
            />
            <Button
              label={contract?.documentUrl && !opened ? 'Эхлээд гэрээгээ нээж уншина уу' : 'Гарын үсэг зурах'}
              iconLeft={FileSignature}
              disabled={!agreed || (!!contract?.documentUrl && !opened)}
              onPress={() =>
                router.push({
                  pathname: '/guardian/contract/sign',
                  params: {
                    id,
                    version: contract?.version ?? '',
                    hash: contract?.hash ?? '',
                    ...(resolvedClassId ? { classId: resolvedClassId } : {}),
                    ...(scope ? { scope } : {}),
                  },
                })
              }
            />
          </View>
        ) : undefined
      }>
      {data.status === 'waiting_child' || !contract ? (
        <InfoBanner
          kicker="Хүлээж байна"
          title="Хүүхэд тань гэрээнд гарын үсэг зураагүй байна"
          body="Хүүхэд тань гарын үсгээ зурмагц гэрээ энд гарч, та хамт баталгаажуулна."
          tint={palette.amberSoft}
          fg={palette.amberText}
        />
      ) : (
        <>
          {studentSignature && (
            <InfoBanner
              icon={ShieldCheck}
              kicker="Хүүхэд"
              title={`${formatDate(studentSignature.signedAt)}-нд гарын үсэг зурсан`}
              body={studentSignature.signerName}
              tint={palette.greenSoft}
            />
          )}
          {guardianSignature ? (
            <InfoBanner
              icon={ShieldCheck}
              kicker={`Эцэг эх · ${metaFor(relationLabel, guardianSignature.relation, relationLabel.other)}`}
              title={`${formatDate(guardianSignature.signedAt)}-нд хамт баталгаажуулсан`}
              body={guardianSignature.signerName}
              tint={palette.greenSoft}
            />
          ) : canSign ? (
            <Text variant="bodyLg" color="textMuted">
              Хүүхэд тань 18 нас хүрээгүй тул гэрээг таны гарын үсгээр хамт баталгаажуулна. Анхааралтай уншина уу.
            </Text>
          ) : !data.guardianRequired ? (
            <Text variant="bodyLg" color="textMuted">
              Хүүхэд тань 18 нас хүрсэн тул гэрээнд таны гарын үсэг шаардлагагүй.
            </Text>
          ) : null}

          <SignedCopyButton url={data.signedDocumentUrl} />
          <ContractBody contract={contract} onOpen={() => setOpened(true)} />
        </>
      )}
    </Screen>
  );
}

const styles = StyleSheet.create({
  center: { flex: 1, alignItems: 'center', justifyContent: 'center', gap: 14 },
});
