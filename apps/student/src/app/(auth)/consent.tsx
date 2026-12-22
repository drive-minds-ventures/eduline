import { router } from 'expo-router';
import { Eye, Lock, ShieldCheck, Trash2 } from 'lucide-react-native';
import { useState } from 'react';
import { StyleSheet, View } from 'react-native';

import { openPrivacyPolicy } from '@/features/privacy';
import { useSession } from '@/state/session';
import { palette } from '@/theme';
import { Button, Card, Checkbox, IconTile, Screen, Text } from '@/ui';

const points = [
  { icon: Eye, title: 'Зөвхөн таны зөвлөх харна.', body: 'Профайл, бичиг баримтыг танд хуваарилсан Eduline-ийн зөвлөх л үзнэ.' },
  { icon: Lock, title: 'Шифрлэгдэж хадгалагдана.', body: 'Паспорт, бичиг баримт шифрлэгдсэн байдлаар хадгалагдана.' },
  { icon: Trash2, title: 'Хүссэн үедээ устгана.', body: 'Профайл хэсгээс бүртгэл, мэдээллээ хүссэн үедээ устгах боломжтой.' },
];

/** M06 — Мэдээллийн зөвшөөрөл */
export default function ConsentScreen() {
  const [privacy, setPrivacy] = useState(false);
  const [marketing, setMarketing] = useState(false);
  const draft = useSession((s) => s.draft);

  // The answers ride in the sign-up draft; they are recorded once the account exists (choose-group).
  const accept = () => {
    if (!draft) return router.replace('/sign-up');
    useSession.getState().startSignUp({ ...draft, consents: { privacy, marketing } });
    router.replace('/choose-group');
  };

  return (
    <Screen
      padding="form"
      gap={20}
      footer={<Button label="Зөвшөөрөөд үргэлжлүүлэх" disabled={!privacy} onPress={accept} />}>
      <View style={{ paddingTop: 24 }}>
        <IconTile icon={ShieldCheck} size={64} radius={18} bg={palette.navy} fg={palette.white} iconSize={30} />
      </View>
      <View style={{ gap: 8 }}>
        <Text variant="h1">Таны мэдээлэл хамгаалагдана</Text>
        <Text variant="bodyLg" color="textMuted">
          Эхлэхээсээ өмнө бид мэдээллийг тань хэрхэн ашиглахыг товч танилцуулъя.
        </Text>
      </View>

      <Card padding={18} style={{ gap: 16 }}>
        {points.map((p) => (
          <View key={p.title} style={styles.row}>
            <IconTile icon={p.icon} size={36} iconSize={18} />
            <Text variant="body" style={{ flex: 1 }}>
              <Text variant="bodyBold">{p.title}</Text> {p.body}
            </Text>
          </View>
        ))}
      </Card>

      <View style={{ gap: 14 }}>
        <Checkbox
          checked={privacy}
          onChange={setPrivacy}
          label={
            <Text variant="body">
              Хувийн мэдээллээ Eduline-д боловсруулуулахыг зөвшөөрч,{' '}
              <Text variant="bodyStrong" color="link" accessibilityRole="link" onPress={openPrivacyPolicy}>
                нууцлалын бодлого
              </Text>
              -той танилцсан.{' '}
              <Text variant="bodyStrong" color={palette.redDeep}>
                *
              </Text>
            </Text>
          }
        />
        <Checkbox
          checked={marketing}
          onChange={setMarketing}
          label={
            <Text variant="body">
              Элсэлтийн хугацаа, тэтгэлэг, арга хэмжээний мэдэгдэл авах <Text color="textMuted">(заавал биш)</Text>
            </Text>
          }
        />
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: 'row', gap: 12, alignItems: 'flex-start' },
});
