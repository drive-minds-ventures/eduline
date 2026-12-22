import { router } from 'expo-router';
import { Eye, Lock, Trash2 } from 'lucide-react-native';
import { useState } from 'react';
import { StyleSheet, View } from 'react-native';

import { LegalConsentLabel } from '@/features/legal';
import { useSession } from '@/state/session';
import { SignupSheet } from '@/features/SignupSheet';
import { radius } from '@/theme';
import { Button, Card, Checkbox, IconTile, Text } from '@/ui';

const points = [
  { icon: Eye, title: 'Хэрэгтэй хүн л харна.', body: 'Профайл, бичиг баримтыг таны зөвлөх болон ажлын хэрэгцээтэй ажилтан л үзнэ. Сургуульд зөвхөн таны хүсэлтээр илгээнэ.' },
  { icon: Lock, title: 'Шифрлэгдэж хадгалагдана.', body: 'Паспорт, бичиг баримт шифрлэгдсэн байдлаар хадгалагдана.' },
  { icon: Trash2, title: 'Хүссэн үедээ устгана.', body: 'Профайл хэсгээс бүртгэл, мэдээллээ хүссэн үедээ устгах боломжтой.' },
];

/** M06 — Мэдээллийн зөвшөөрөл */
export default function ConsentScreen() {
  const draft = useSession((s) => s.draft);
  const [accepted, setAccepted] = useState(draft?.consents?.accepted ?? false);
  const [marketing, setMarketing] = useState(draft?.consents?.marketing ?? false);
  const [offers, setOffers] = useState(false);

  // The answers ride in the sign-up draft; they are recorded once the account exists (choose-group).
  const accept = () => {
    if (!offers) return setOffers(true);
    if (!draft) return router.replace('/sign-up');
    useSession.getState().startSignUp({ ...draft, consents: { accepted, marketing } });
    router.replace('/choose-group');
  };

  return (
    <SignupSheet key={Number(offers)} step={offers ? 11 : 10}
      title={offers ? 'Мэдэгдэл авах уу?' : 'Мэдээллийн зөвшөөрөл'}
      back={() => offers ? setOffers(false) : router.back()}
      actions={<>
        <Button variant="primary" label={offers ? 'Үргэлжлүүлэх' : 'Зөвшөөрөөд үргэлжлүүлэх'} style={{ borderRadius: radius.card }} disabled={!accepted} onPress={accept} />
      </>}>
      {offers ? (
        <Checkbox checked={marketing} onChange={setMarketing}
          label="Элсэлтийн хугацаа, тэтгэлэг, арга хэмжээний мэдэгдэл авах (заавал биш)" />
      ) : <>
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

        <Checkbox checked={accepted} onChange={setAccepted} label={<LegalConsentLabel />} />
      </>}
    </SignupSheet>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: 'row', gap: 12, alignItems: 'flex-start' },
});
