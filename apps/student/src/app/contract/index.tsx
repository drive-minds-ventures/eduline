import { router, useLocalSearchParams } from 'expo-router';
import { CalendarDays, FileSignature, ShieldCheck, UserPlus } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, StyleSheet, View } from 'react-native';

import { saveBirthDate } from '@/features/account';
import { PaymentCard } from '@/features/contract/PaymentCard';
import { ContractBody, SignedCopyButton } from '@/features/contract/ContractBody';
import { TrainingDetailsCard } from '@/features/contract/TrainingDetailsCard';
import { formatDate, reportPayment, resolveContractScope, useContractOnFocus } from '@/features/contract/contract';
import { goBack } from '@/features/navigation';
import { useSession } from '@/state/session';
import { colors, palette } from '@/theme';
import { BirthDateField, Button, Checkbox, InfoBanner, Mascot, Screen, ScreenHeader, Tag, Text } from '@/ui';

/**
 * Гэрээ — journey step 5 (Bitrix24 stage 4.1 ГЭРЭЭ). The student reads the contract, agrees, then signs on
 * /contract/sign. Once signed this screen shows the signed copy. Backend: modules/contracts.
 */
export default function ContractScreen() {
  const user = useSession((s) => s.user);
  const refreshProfile = useSession((s) => s.refreshProfile);
  const { classId, scope: rawScope } = useLocalSearchParams<{ classId?: string; scope?: string }>();
  const scope = resolveContractScope(rawScope, classId, user?.group);
  const isTraining = scope === 'training';
  const { data, error, refresh, refreshing } = useContractOnFocus(user, classId, scope);
  const [agreed, setAgreed] = useState(false);
  const [opened, setOpened] = useState(false);
  const [birth, setBirth] = useState('');
  const [birthError, setBirthError] = useState<string | null>(null);
  const [savingBirth, setSavingBirth] = useState(false);
  if (!user) return null;

  const submitBirth = async () => {
    setSavingBirth(true);
    setBirthError(null);
    const err = await saveBirthDate(user.group, birth);
    setSavingBirth(false);
    if (err) return setBirthError(err);
    refresh?.();
    void refreshProfile();
  };

  const back = () => goBack('/journey');
  const header = (
    <ScreenHeader
      title="Гэрээ"
      subtitle={isTraining ? '4-р алхам · Гэрээ ба төлбөр' : '5-р алхам · Гэрээ ба төлбөр'}
      onBack={back}
    />
  );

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
          <Tag label={isTraining ? 'Анги сонгоогүй' : 'Бэлтгэж байна'} tone="warning" />
          <Text variant="h2" align="center">
            {isTraining ? 'Эхлээд ангиа сонгоно уу' : 'Гэрээ тань удахгүй бэлэн болно'}
          </Text>
          <Text variant="bodyLg" color="textMuted" align="center" style={{ maxWidth: 300 }}>
            {isTraining
              ? 'Түвшин тогтоосны дараа хүссэн ангидаа бүртгүүлснээр сургалтын гэрээ энд автоматаар нээгдэнэ.'
              : 'Зөвлөх тань зөвлөгөөний дараа гэрээг бэлтгэнэ. Бэлэн болмогц энд гарч, мэдэгдэл ирнэ.'}
          </Text>
          {isTraining && (
            <Button label="Анги сонгох" inline onPress={() => router.push('/training/register')} />
          )}
        </View>
      </Screen>
    );
  }

  const { contract, signature } = data;
  // pending_guardian: the student signed while under 18 and a parent hasn't co-signed yet; the contract isn't
  // complete until they do.
  const signed = (data.status === 'signed' || data.status === 'pending_guardian') && signature;
  const waitingParent = data.status === 'pending_guardian';
  // A signed contract takes effect once Eduline has confirmed the payment (the contract's own clause), so until then
  // this screen says "signed", not "confirmed".
  const confirmed = !!data.confirmed;
  // Under 18, the contracts made in Mongolia (D-2 and D-4) want the payment made from the parent's account. The Seoul
  // and training ones don't say so.
  const seoul = user.group === 'higher' && user.applyFrom === 'kr';
  const parentPays = !!signed && !confirmed && data.guardianRequired && !isTraining && !seoul;
  // The under-18 rule (MU-1): the server says what is missing before the student may sign. Older servers leave it
  // out, and the student signs as before.
  const needs = signed ? undefined : data.needs;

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
              disabled={!agreed || !!needs || (!!contract?.documentUrl && !opened)}
              onPress={() => router.push({ pathname: '/contract/sign', params: { scope, ...(classId ? { classId } : {}) } })}
            />
          </View>
        )
      }>
      {signed && waitingParent ? (
        <InfoBanner
          icon={ShieldCheck}
          kicker="Эцэг эхийн гарын үсэг хүлээгдэж байна"
          title={`${formatDate(signature.signedAt)}-нд гарын үсэг зурсан`}
          body={
            data.invoiceRef ? `${signature.signerName}. Төлбөрийн төлөв болон баримтаа Төлбөр хэсгээс харна уу.` : isTraining
              ? `${signature.signerName}. Эцэг, эх эсвэл асран хамгаалагч тань гарын үсэг зурж, төлбөр баталгаажсаны дараа гэрээ хүчин төгөлдөр болж, таны анги идэвхжинэ.`
              : `${signature.signerName}. Эцэг, эх эсвэл асран хамгаалагч тань гарын үсэг зурсны дараа төлбөрийн алхам нээгдэнэ. Төлбөр баталгаажмагц гэрээ хүчин төгөлдөр болно.`
          }
          tint={palette.amberSoft}
          fg={palette.amberText}
        />
      ) : signed ? (
        <InfoBanner
          icon={ShieldCheck}
          kicker={confirmed ? 'Баталгаажсан' : 'Гарын үсэг зурсан'}
          title={`${formatDate(signature.signedAt)}-нд гарын үсэг зурсан`}
          body={
            confirmed
              ? `${signature.signerName}. Eduline баталгаажуулсан, гэрээ хүчин төгөлдөр болсон.`
              : isTraining
                ? `${signature.signerName}. Сургалтын төлбөр баталгаажмагц гэрээ хүчин төгөлдөр болж, таны анги автоматаар идэвхжинэ.`
                : data.payment
                  ? `${signature.signerName}. Одоо төлбөрөө төлнө үү. Төлбөр баталгаажмагц гэрээ хүчин төгөлдөр болно.`
                  : `${signature.signerName}. Төлбөрөө гэрээнд бичсэн дансаар шилжүүлнэ. Дүнгээ зөвлөхөөсөө тодруулаарай. Төлбөр баталгаажмагц гэрээ хүчин төгөлдөр болно.`
          }
          tint={palette.greenSoft}
        />
      ) : (
        <Text variant="bodyLg" color="textMuted">
          Гэрээгээ анхааралтай уншаад, зөвшөөрч байвал гарын үсгээ зурна уу.
        </Text>
      )}
      {needs === 'birth_date' && (
        <View style={styles.needs}>
          <InfoBanner
            icon={CalendarDays}
            kicker="Төрсөн огноо"
            body="Гэрээ байгуулахын өмнө төрсөн огноогоо оруулна уу. 18 нас хүрээгүй бол эцэг, эх эсвэл асран хамгаалагч тань гэрээг хамт баталгаажуулна."
            tint={palette.amberSoft}
            fg={palette.amberText}
          />
          <BirthDateField value={birth} onChange={setBirth} error={birthError ?? undefined} />
          <Button label="Хадгалах" inline loading={savingBirth} disabled={!birth} onPress={submitBirth} />
        </View>
      )}
      {needs === 'guardian' && (
        <View style={styles.needs}>
          <InfoBanner
            icon={UserPlus}
            kicker="18 нас хүрээгүй"
            title="Эхлээд эцэг эхээ урина уу"
            body="18 нас хүрээгүй тул эцэг, эх эсвэл асран хамгаалагчаа Eduline аппад урина уу. Таныг гарын үсэг зурсны дараа тэд гэрээг тань хамт баталгаажуулна."
            tint={palette.amberSoft}
            fg={palette.amberText}
          />
          <Button label="Эцэг эхээ урих" iconLeft={UserPlus} inline onPress={() => router.push('/guardians')} />
        </View>
      )}
      {!signed && data.trainingDetails && (
        <TrainingDetailsCard
          details={data.trainingDetails}
          missing={needs === 'training_details'}
          classId={classId}
          onSaved={() => refresh?.()}
        />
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
        !waitingParent &&
        needs !== 'guardian' && (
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

      {parentPays && (
        <InfoBanner
          kicker="18 нас хүрээгүй"
          body="Төлбөрийг эцэг, эх эсвэл асран хамгаалагчийн данснаас шилжүүлнэ үү."
          tint={palette.amberSoft}
          fg={palette.amberText}
        />
      )}
      {signed && data.invoiceRef && <Button label="Төлбөр харах" onPress={() => router.push('/payments')} />}
      {signed && data.payment && <PaymentCard payment={data.payment} onReport={() => reportPayment(classId, scope)} />}
      {signed && <SignedCopyButton url={data.signedDocumentUrl} />}
      <ContractBody contract={contract} onOpen={() => setOpened(true)} />
    </Screen>
  );
}

const styles = StyleSheet.create({
  center: { flex: 1, alignItems: 'center', justifyContent: 'center', gap: 14 },
  needs: { gap: 12 },
});

// A crash here shows "try again" instead of a blank screen (features/appUpdate/ScreenError).
export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';
