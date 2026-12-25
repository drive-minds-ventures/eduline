import { router, Stack, useLocalSearchParams } from 'expo-router';
import { RotateCcw, TriangleAlert } from 'lucide-react-native';
import { useState } from 'react';
import { View } from 'react-native';

import { contractScopeKey, resolveContractScope, signContract, useContract } from '@/features/contract/contract';
import { sameName } from '@/features/contract/name';
import { SignaturePad, type Signature } from '@/features/contract/SignaturePad';
import { goBack } from '@/features/navigation';
import { useSession } from '@/state/session';
import { palette } from '@/theme';
import { Button, InfoBanner, Screen, ScreenHeader, Text, TextField } from '@/ui';

/**
 * Гарын үсэг — the student types their full name and draws a signature, then POST /v1/contract/sign with the
 * version and hash of the text they just read on /contract. Not a scroll view: the pad needs the touches.
 */
export default function ContractSignScreen() {
  const user = useSession((s) => s.user);
  const { classId, scope: rawScope } = useLocalSearchParams<{ classId?: string; scope?: string }>();
  const scope = resolveContractScope(rawScope, classId, user?.group);
  const scopeKey = user ? contractScopeKey(user.id, classId, scope) : null;
  const contract = useContract((s) => (scopeKey && s.scopeKey === scopeKey && s.data?.status === 'ready' ? s.data.contract : null));
  const [name, setName] = useState(() => [user?.lastName, user?.firstName].filter(Boolean).join(' '));
  const [signature, setSignature] = useState<Signature | null>(null);
  const [padKey, setPadKey] = useState(0);
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const back = () => goBack('/contract');
  const nameOk = name.trim().length >= 3;
  // Only a warning: the contract may be the one with the wrong name. Staff see the difference too.
  const partyName = contract?.partyName;
  const otherName = nameOk && !!partyName && !sameName(name, partyName);

  const submit = async () => {
    if (!contract || !signature || !nameOk) return;
    setSending(true);
    setError(null);
    const res = await signContract(
      { version: contract.version, hash: contract.hash, signerName: name.trim(), agreed: true, signature },
      classId,
      scope,
    );
    setSending(false);
    if (res.ok) router.dismissTo({ pathname: '/contract', params: { scope, ...(classId ? { classId } : {}) } });
    else setError(res.message);
  };

  return (
    <>
      {/* iOS 26 goes back on a swipe anywhere on the screen, which drawing a signature is. */}
      <Stack.Screen options={{ gestureEnabled: false }} />
      <Screen
        header={<ScreenHeader title="Гарын үсэг" subtitle={contract?.title} onBack={back} />}
        scroll={false}
        keyboard
        padding="form"
        gap={18}
        footer={
          <Button
            label="Гэрээ байгуулах"
            disabled={!contract || !signature || !nameOk}
            loading={sending}
            onPress={submit}
          />
        }>
        <TextField
          label="Овог нэр"
          value={name}
          onChangeText={setName}
          placeholder="Бат Болд"
          autoCapitalize="words"
          hint="Бичиг баримт дээрх шигээ бүтэн бичнэ үү."
        />
        {otherName && (
          <InfoBanner
            icon={TriangleAlert}
            kicker="Нэр зөрж байна"
            body={`Гэрээнд «${partyName}» гэж бичигдсэн байна. Гэрээн дээрх нэр буруу бол гарын үсэг зурахаасаа өмнө зөвлөхдөө хэлнэ үү.`}
            tint={palette.amberSoft}
            fg={palette.amberText}
          />
        )}
        <View style={{ gap: 8 }}>
          <View style={{ flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' }}>
            <Text variant="label">Гарын үсэг</Text>
            <Button
              label="Арилгах"
              variant="ghost"
              size="xs"
              inline
              iconLeft={RotateCcw}
              disabled={!signature}
              onPress={() => {
                setSignature(null);
                setPadKey((k) => k + 1);
              }}
            />
          </View>
          <SignaturePad key={padKey} onChange={setSignature} />
        </View>
        <Text variant="small" color="textMuted">
          «Гэрээ байгуулах» дарснаар та гэрээг уншиж, зөвшөөрснөө цахимаар баталгаажуулна. Энэ нь цаасан гэрээнд гарын
          үсэг зурахтай адил хүчинтэй.
        </Text>
        {error && (
          <Text variant="body" color="danger">
            {error}
          </Text>
        )}
      </Screen>
    </>
  );
}
