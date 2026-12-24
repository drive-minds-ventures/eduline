import { Trash2 } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, Alert, Platform } from 'react-native';

import { useSession } from '@/state/session';
import { palette } from '@/theme';
import { ListRow } from '@/ui';

/**
 * 'Delete account' for the profile screens (student and parent). Apple and Google require that deletion can start in
 * the app. Asks once, then the API disables the account and removes its data after 30 days.
 */
export function DeleteAccountRow() {
  const deleteAccount = useSession((s) => s.deleteAccount);
  const [busy, setBusy] = useState(false);

  const run = async () => {
    setBusy(true);
    try {
      await deleteAccount(); // the session clears: the app goes back to the welcome screen
    } catch {
      setBusy(false);
      const title = 'Устгаж чадсангүй';
      const body = 'Интернэтээ шалгаад дахин оролдоно уу. Болохгүй бол бидэнд хандана уу.';
      if (Platform.OS === 'web') window.alert(`${title}\n${body}`);
      else Alert.alert(title, body);
    }
  };

  const confirm = () => {
    const title = 'Бүртгэлээ устгах уу?';
    const body =
      'Таны бүртгэл шууд хаагдаж, профайл, бичиг баримт, зөвлөхтэй бичсэн чат 30 хоногийн дотор устгагдана. Үүнийг буцаах боломжгүй.';
    if (Platform.OS === 'web') {
      // Alert shows nothing in a browser
      if (window.confirm(`${title}\n${body}`)) void run();
      return;
    }
    Alert.alert(title, body, [
      { text: 'Болих', style: 'cancel' },
      { text: 'Устгах', style: 'destructive', onPress: () => void run() },
    ]);
  };

  return (
    <ListRow
      icon={Trash2}
      title='Бүртгэлээ устгах'
      subtitle='Бүртгэл болон мэдээллээ бүрмөсөн устгах'
      destructive
      divider={false}
      chevron={false}
      right={busy ? <ActivityIndicator color={palette.redDeep} /> : undefined}
      onPress={busy ? undefined : confirm}
    />
  );
}
