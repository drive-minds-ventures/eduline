import type { AdvisorFormSummary } from '@eduline/api';
import { router } from 'expo-router';
import { useEffect, useState } from 'react';
import { View } from 'react-native';

import { DocumentBoxBody } from '@/features/documents/DocumentBoxBody';
import { useDocumentBox, useDocumentBoxOnFocus } from '@/features/documents/box';
import { studentTasks } from '@/features/documents/tasks';
import { goBack } from '@/features/navigation';
import { splitsVisa } from '@/features/step3/definitions';
import { useGet, useReloadOnFocus } from '@/lib/useGet';
import { useSession } from '@/state/session';
import { useStep3 } from '@/state/step3';
import { Button, Screen, ScreenHeader, Text } from '@/ui';

/**
 * Материал ба анкет — the one place for every form and document the student is asked for. Steps 3 and 4 of the
 * journey open it, and are sent to the consultant from here. Backend: modules/documents, crm/advisor_forms.go.
 */
export default function DocumentBoxScreen() {
  const user = useSession((s) => s.user);
  const completeStep3 = useSession((s) => s.completeStep3);
  const { refresh, refreshing } = useDocumentBoxOnFocus(user);
  const box = useDocumentBox((s) => s.data);
  const boxError = useDocumentBox((s) => s.error);
  const uploading = useDocumentBox((s) => Object.keys(s.sending).length > 0);
  const forms = useGet<AdvisorFormSummary[]>(user?.account ? '/v1/advisor-forms' : null);
  useReloadOnFocus(forms.reload);
  const { visaSent, save, load } = useStep3();
  const [sending, setSending] = useState(false);
  const [sendError, setSendError] = useState<string | null>(null);
  const step = user?.journeyStep;
  useEffect(() => {
    if (user && step === 4) void load(user);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [user?.id, step, load]);
  if (!user) return null;

  const { now, groups } = studentTasks(user, forms.data ?? [], box);
  const part = user.group === 'academy' ? null : step === 3 ? 'info' : step === 4 && splitsVisa(user) && !visaSent ? 'visa' : null;
  // Test accounts (@example.com, as seed-demo makes them) may send without the papers, as on the server (forms.go).
  const test = !!user.email?.toLowerCase().endsWith('@example.com');
  const ready = !!box && !!forms.data;
  const failed = boxError || !!forms.error;

  const send = async () => {
    if (!part) return;
    setSending(true);
    setSendError(null);
    const err = await save(user, part);
    setSending(false);
    if (err) return setSendError(err);
    if (part === 'info') completeStep3();
    router.replace({ pathname: '/step3/submitted', params: part === 'visa' ? { part } : {} });
  };

  return (
    <Screen
      gap={16}
      onRefresh={refresh ? () => { refresh(); forms.reload(); } : undefined}
      refreshing={refreshing || forms.refreshing}
      header={<ScreenHeader title="Материал ба анкет" onBack={() => goBack('/')} />}
      footer={part && ready ? (
        <View style={{ gap: 8 }}>
          {(sendError || now.length > 0) && (
            <Text variant="caption" color={sendError ? 'danger' : 'textMuted'} align="center">
              {sendError ?? `Одоо хэрэгтэй ${now.length} зүйлийг дуусгаад илгээнэ үү.`}
            </Text>
          )}
          <Button label="Зөвлөхөд илгээх" loading={sending} disabled={uploading || (now.length > 0 && !test)} onPress={send} />
        </View>
      ) : undefined}>
      <DocumentBoxBody now={now} groups={groups} loading={!ready && !failed} error={failed} />
    </Screen>
  );
}

// A crash here shows "try again" instead of a blank screen (features/appUpdate/ScreenError).
export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';
