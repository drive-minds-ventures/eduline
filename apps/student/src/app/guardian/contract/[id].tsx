import { router, useLocalSearchParams } from 'expo-router';
import { FileSignature, ShieldCheck } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, StyleSheet, View } from 'react-native';

import { formatDate } from '@/features/contract/contract';
import { relationLabel } from '@/features/guardian/api';
import { childName } from '@/features/guardian/components';
import { useChildContract } from '@/features/guardian/contract';
import { useReloadOnFocus } from '@/lib/useGet';
import { goBack } from '@/features/navigation';
import { useSession } from '@/state/session';
import { colors, palette } from '@/theme';
import { Button, Card, Checkbox, InfoBanner, Screen, ScreenHeader, Tag, Text } from '@/ui';

/**
 * The child's contract, for the parent (no artboard; built like the child's /contract). The parent reads the
 * copy the child signed and, for a child under 18, co-signs it on /guardian/contract/sign.
 */
export default function GuardianContractScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const child = useSession((s) => s.guardian?.children.find((c) => c.studentId === id));
  const { data, error, loading, refreshing, reload } = useChildContract(id);
  const [agreed, setAgreed] = useState(false);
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
              label="Гарын үсэг зурах"
              iconLeft={FileSignature}
              disabled={!agreed}
              onPress={() => router.push({ pathname: '/guardian/contract/sign', params: { id, version: contract?.version ?? '', hash: contract?.hash ?? '' } })}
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
              kicker={`Эцэг эх · ${relationLabel[guardianSignature.relation]}`}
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
        </>
      )}
    </Screen>
  );
}

const styles = StyleSheet.create({
  center: { flex: 1, alignItems: 'center', justifyContent: 'center', gap: 14 },
  titleRow: { flexDirection: 'row', alignItems: 'flex-start', gap: 10 },
});
