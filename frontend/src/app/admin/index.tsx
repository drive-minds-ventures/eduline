import { View } from 'react-native';

import { Screen, Text } from '@/ui';

/** Admin home: one link per module. Each module owner adds their screen at src/app/admin/<module>.tsx. */
const sections = [
  { title: 'Сурагчид (Students)', owner: 'Cyber' },
  { title: 'Бүлэг ба багц (Groups & packages)', owner: 'Bel' },
  { title: 'Үе шат (Stage map)', owner: 'Bel' },
  { title: 'Сургуулиуд (Schools)', owner: 'Cyber' },
  { title: 'Мэдээ (Content)', owner: 'Murun' },
  { title: 'Мэдэгдэл (Announcements)', owner: 'Bel' },
  { title: 'Чат (Consultant chat)', owner: 'Myangaa' },
  { title: 'Сургалтын төв (Training centre)', owner: 'Tushig' },
  { title: 'Ажилтнууд (Staff & roles)', owner: 'Cyber' },
] as const;

export default function AdminHome() {
  return (
    <Screen>
      <View style={{ gap: 12, padding: 24 }}>
        <Text variant="h1">Eduline Admin</Text>
        {sections.map((s) => (
          // Turn each row into a <Link> once its screen exists (typed routes need the file first).
          <Text key={s.title}>
            {s.title} · TODO({s.owner})
          </Text>
        ))}
      </View>
    </Screen>
  );
}
