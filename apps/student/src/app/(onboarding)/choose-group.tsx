import { router } from 'expo-router';
import { ArrowRight } from 'lucide-react-native';
import { useState } from 'react';
import { View } from 'react-native';

import type { ApplyFrom, Degree } from '@/data/types';
import { SignupSheet } from '@/features/SignupSheet';
import { useSession } from '@/state/session';
import { palette, radius, type Group } from '@/theme';
import { Button, Chip, GroupRadioCard, OptionCard, Text } from '@/ui';

const groups: Group[] = ['academy', 'language', 'higher'];
const degrees: { value: Degree; label: string }[] = [
  { value: 'ba', label: 'Бакалавр' },
  { value: 'ma', label: 'Магистр' },
  { value: 'phd', label: 'Доктор' },
];

/**
 * M07 — Бүлгээ сонгох. The choice drives home, schools, journey steps and forms.
 * M08 (Танилцъя) is skipped for now, so this completes registration: it creates the Eduline account
 * and the `bitrix-link` edge function links it to a Bitrix24 contact and a new deal.
 */
export default function ChooseGroupScreen() {
  const completeSignUp = useSession((s) => s.completeSignUp);
  const [page, setPage] = useState(0);
  const [group, setGroup] = useState<Group>('higher');
  const [applyFrom, setApplyFrom] = useState<ApplyFrom>('mn');
  const [degree, setDegree] = useState<Degree>('ba');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  const final = group !== 'higher' || page === 2;
  const submit = async () => {
    if (busy) return;
    if (!final) return setPage(page + 1);
    setBusy(true);
    setError(undefined);
    const message = await completeSignUp({ group, applyFrom, degree });
    // On success the layout redirects home and this screen unmounts.
    if (message) {
      setBusy(false);
      setError(message);
    }
  };

  const back = () => {
    if (busy) return;
    setError(undefined);
    if (page === 0) router.replace('/consent');
    else setPage(page - 1);
  };

  return (
    <SignupSheet key={page} step={12 + page} total={group === 'higher' ? 14 : 12}
      title={['Та аль бүлэгт хамаарах вэ?', 'Хаанаас өргөдөл гаргах вэ?', 'Ямар түвшинд сурах вэ?'][page]} back={back}
      actions={<Button variant="primary" label={final ? 'Бүртгүүлэх' : 'Үргэлжлүүлэх'} iconRight={ArrowRight}
        style={{ borderRadius: radius.card }} loading={busy} onPress={submit} />}>
      {page === 0 && (
        <View style={{ gap: 10 }} accessibilityRole="radiogroup" accessibilityLabel="Бүлэг">
          {groups.map(g => (
            <GroupRadioCard key={g} group={g} selected={group === g} onPress={() => { setGroup(g); setError(undefined); }} />
          ))}
        </View>
      )}
      {page === 1 && (
        <View style={{ flexDirection: 'row', gap: 10 }} accessibilityRole="radiogroup">
          <OptionCard title="Монголоос" subtitle="Виз мэдүүлнэ" selected={applyFrom === 'mn'} onPress={() => setApplyFrom('mn')} />
          <OptionCard title="Солонгосоос" subtitle="Солонгост суралцаж байгаа" selected={applyFrom === 'kr'} onPress={() => setApplyFrom('kr')} />
        </View>
      )}
      {page === 2 && degrees.map(d => (
        <Chip key={d.value} label={d.label} size="lg" selected={degree === d.value} onPress={() => setDegree(d.value)} />
      ))}
      {error && (
        <Text variant="body" color={palette.redDeep} align="center" accessibilityLiveRegion="polite">
          {error}
        </Text>
      )}
    </SignupSheet>
  );
}
