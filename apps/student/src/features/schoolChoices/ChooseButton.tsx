import { router } from 'expo-router';
import { Check, Plus } from 'lucide-react-native';
import { useState } from 'react';
import { View } from 'react-native';

import { useSession } from '@/state/session';
import { palette } from '@/theme';
import { Button, Text } from '@/ui';

import { addChoice, useChoiceFor, useSchoolChoices, useSchoolChoicesOnFocus, type ChoicePick } from './store';

/**
 * "Сонгох" on a university or programme page: adds it to the student's universities (one entry per
 * university), which their consultant then approves. A programme of a university already in the list becomes that
 * entry's programme. Once chosen it shows the entry's place in the list and opens the list.
 */
export function ChooseButton({ pick, label, size, flex }: { pick: ChoicePick; label: string; size?: 'lg' | 'md' | 'sm'; flex?: boolean }) {
  const user = useSession((s) => s.user);
  const choose = useSession((s) => s.choose);
  useSchoolChoicesOnFocus(user);
  const choice = useChoiceFor(pick.pageId);
  // On a university page any choice of it counts; on a programme page only this programme (choosing it changes the
  // university's entry, in its place).
  const chosen = choice && (pick.programIndex == null || choice.programIndex === pick.programIndex);
  const count = useSchoolChoices((s) => s.choices.length);
  const max = useSchoolChoices((s) => s.max);
  const loaded = useSchoolChoices((s) => s.loaded);
  const saving = useSchoolChoices((s) => s.saving);
  const [error, setError] = useState<string | null>(null);

  if (chosen) {
    return (
      <Button
        label={`Сонгосон · ${choice.rank}-р сонголт`}
        variant="accent"
        iconLeft={Check}
        size={size}
        flex={flex}
        onPress={() => router.navigate('/my-schools')}
      />
    );
  }
  if (!choice && count >= max) {
    return <Button label={`${max} сургууль сонгосон`} variant="outline" size={size} flex={flex} onPress={() => router.navigate('/my-schools')} />;
  }
  const add = async () => {
    setError(null);
    const why = await addChoice(pick);
    if (why) {
      setError(why);
      return;
    }
    // The first choice finishes the journey's step 2, a university without a programme too.
    if (user && !user.choice) {
      choose({
        kind: 'program',
        universityId: pick.pageId,
        programId: pick.programIndex == null ? undefined : `${pick.pageId}~${pick.programIndex}`,
      });
    }
    router.navigate('/my-schools');
  };
  return (
    <View style={flex ? { flex: 1, gap: 4 } : { gap: 4 }}>
      <Button label={label} iconLeft={Plus} size={size} loading={saving} disabled={!loaded || saving} onPress={add} />
      {error && (
        <Text variant="small" color={palette.redDeep}>
          {error}
        </Text>
      )}
    </View>
  );
}
