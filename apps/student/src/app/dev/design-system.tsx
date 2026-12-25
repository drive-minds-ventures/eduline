import {
  ArrowRight,
  Bell,
  BookOpen,
  Calendar,
  ChartColumn,
  CircleHelp,
  FileText,
  Heart,
  Info,
  MessageSquare,
  Settings,
  ShieldCheck,
  Upload,
} from 'lucide-react-native';
import { Redirect } from 'expo-router';
import { useState, type ReactNode } from 'react';
import { StyleSheet, View } from 'react-native';

import { IS_PRODUCTION } from '@/lib/auth';
import { colors, groupThemes, palette, radius, typography, type Group, type TypographyVariant } from '@/theme';
import {
  Avatar,
  Button,
  Card,
  CheckItem,
  Checkbox,
  Chip,
  Collapsible,
  CountBadge,
  FactTile,
  GroupRadioCard,
  IconButton,
  ImagePlaceholder,
  InfoBanner,
  JourneyStepper,
  JourneyTimeline,
  KeyValueRow,
  ListRow,
  Logo,
  Mascot,
  NextStepCard,
  NumberBadge,
  OptionCard,
  OptionRow,
  OtpInput,
  PasswordStrength,
  ProgressBar,
  ProgressRing,
  ProgressSegments,
  QuickActionTile,
  QuickActions,
  Screen,
  ScreenHeader,
  SectionHeader,
  SegmentedControl,
  StepStateTag,
  Switch,
  TabBar,
  Tag,
  Text,
  TextField,
  UnderlineTabs,
  type TabKey,
} from '@/ui';

/** Dev-only gallery of every design-system component. Open at /dev/design-system; a store build goes home instead. */
export default function DesignSystemScreen() {
  return IS_PRODUCTION ? <Redirect href="/" /> : <Gallery />;
}

function Gallery() {
  const [seg, setSeg] = useState<'mn' | 'kr'>('mn');
  const [chips, setChips] = useState<string[]>(['Сөүл']);
  const [solid, setSolid] = useState('Бүгд');
  const [otp, setOtp] = useState('4820');
  const [sw, setSw] = useState(true);
  const [cb, setCb] = useState(true);
  const [group, setGroup] = useState<Group>('higher');
  const [opt, setOpt] = useState('mn');
  const [ans, setAns] = useState(0);
  const [tab, setTab] = useState<TabKey>('home');
  const [utab, setUtab] = useState('programs');

  return (
    <View style={{ flex: 1 }}>
      <Screen header={<ScreenHeader title="Design system" subtitle="Eduline · src/ui" />}>
        <Section title="Colours">
          <View style={styles.swatches}>
            {Object.entries(palette).map(([name, hex]) => (
              <View key={name} style={styles.swatch}>
                <View style={[styles.swatchBox, { backgroundColor: hex }]} />
                <Text variant="small" numberOfLines={1}>
                  {name}
                </Text>
                <Text variant="small" color="textMuted" style={{ fontSize: 10 }}>
                  {hex}
                </Text>
              </View>
            ))}
          </View>
        </Section>

        <Section title="Typography">
          {(Object.keys(typography) as TypographyVariant[]).map((v) => (
            <View key={v} style={styles.typeRow}>
              <Text variant="small" color="textMuted" style={{ width: 92 }}>
                {v} · {typography[v].fontSize}
              </Text>
              <Text variant={v} style={{ flex: 1 }} numberOfLines={1}>
                Солонгост суралцах Өө Үү
              </Text>
            </View>
          ))}
        </Section>

        <Section title="Buttons">
          <Button label="Бүртгүүлэх" iconRight={ArrowRight} />
          <Button label="Нэвтрэх" variant="secondary" />
          <View style={styles.row}>
            <Button label="Хуваарь харах" variant="outline" size="md" flex />
            <Button label="Бүртгүүлэх ›" size="md" flex />
          </View>
          <View style={styles.row}>
            <Button label="Үргэлжлүүлэх ›" variant="accent" size="sm" inline />
            <Button label="Оруулах" iconLeft={Upload} size="xs" inline />
            <Button label="Soft" variant="soft" size="sm" inline />
          </View>
          <Button label="Уулзалт цуцлах" variant="danger" size="md" />
          <Button label="Disabled" disabled />
          <Button label="Loading" loading />
        </Section>

        <Section title="Icon buttons & badges">
          <View style={styles.row}>
            <IconButton icon={Bell} accessibilityLabel="Мэдэгдэл" dot />
            <IconButton icon={CircleHelp} accessibilityLabel="Тусламж" variant="plain" />
            <IconButton icon={Heart} accessibilityLabel="Хадгалах" variant="ghost" />
            <View style={{ backgroundColor: palette.navy, padding: 6, borderRadius: 14 }}>
              <IconButton icon={Settings} accessibilityLabel="Тохиргоо" variant="onPrimary" />
            </View>
            <CountBadge count={1} />
            <CountBadge count="2" tone="primary" />
            <Avatar initial="С" />
            <Avatar group="academy" ring />
          </View>
        </Section>

        <Section title="Tags">
          <View style={styles.wrap}>
            <Tag label="Дууссан" tone="success" />
            <Tag label="Элсэлт явагдаж байна" tone="accent" />
            <Tag label="Танд тохирно" tone="primary" />
            <Tag label="D-4" tone="info" />
            <Tag label="Шалгаж байна" tone="warning" />
            <Tag label="Хүлээгдэж буй" tone="neutral" />
            <Tag label="Дутуу" tone="danger" />
            <Tag label="Phase 2" tone="purple" />
            <Tag label="Баталгаажсан" tone="success" icon={ShieldCheck} size="sm" />
          </View>
          <View style={styles.wrap}>
            <StepStateTag state="done" />
            <StepStateTag state="now" />
            <StepStateTag state="next" />
            <StepStateTag state="locked" />
          </View>
        </Section>

        <Section title="Inputs">
          <SegmentedControl
            options={[
              { value: 'mn', label: 'Монголд · +976' },
              { value: 'kr', label: 'Солонгост · +82' },
            ]}
            value={seg}
            onChange={setSeg}
            height={40}
          />
          <TextField label="Утасны дугаар" prefix={seg === 'mn' ? '+976' : '+82'} placeholder="9911 2233" keyboardType="phone-pad" />
          <TextField label="Имэйл" optional placeholder="ner@gmail.com" />
          <TextField label="Нууц үг" password placeholder="8-аас дээш тэмдэгт" />
          <PasswordStrength score={2} />
          <TextField label="Error" error="Утасны дугаар буруу байна" defaultValue="99" />
          <OtpInput value={otp} onChange={setOtp} autoFocus={false} />
        </Section>

        <Section title="Chips">
          <View style={styles.wrap}>
            {['Сөүл', 'Пусан', 'Дотуур байртай', 'Хуваан төлөх'].map((c) => (
              <Chip key={c} label={c} selected={chips.includes(c)} onPress={() => setChips((s) => (s.includes(c) ? s.filter((x) => x !== c) : [...s, c]))} />
            ))}
          </View>
          <View style={styles.wrap}>
            {['Бүгд', 'Элсэлт', 'Тэтгэлэг', 'Виз'].map((c) => (
              <Chip key={c} label={c} variant="solid" selected={solid === c} onPress={() => setSolid(c)} />
            ))}
          </View>
        </Section>

        <Section title="Toggles">
          <Card padding={0}>
            <ListRow title="Зөвлөхийн мессеж" right={<Switch value={sw} onValueChange={setSw} accessibilityLabel="Зөвлөхийн мессеж" />} />
            <ListRow title="Хэл" value="Монгол" onPress={() => {}} />
            <ListRow title="Хадгалсан сургуулиуд" icon={Heart} right={<CountBadge count={2} tone="primary" />} onPress={() => {}} />
            <ListRow title="Ажлын байр" icon={FileText} right={<Tag label="Удахгүй" tone="neutral" />} onPress={() => {}} />
            <ListRow title="Бүртгэлээ устгах" destructive divider={false} onPress={() => {}} />
          </Card>
          <Checkbox checked={cb} onChange={setCb} label="Хувийн мэдээллээ Eduline-д боловсруулуулахыг зөвшөөрч байна." required />
        </Section>

        <Section title="Selectable cards">
          {(Object.keys(groupThemes) as Group[]).map((g) => (
            <GroupRadioCard key={g} group={g} selected={group === g} onPress={() => setGroup(g)} />
          ))}
          <View style={styles.row}>
            <OptionCard title="Монголоос" subtitle="Виз мэдүүлнэ" selected={opt === 'mn'} onPress={() => setOpt('mn')} />
            <OptionCard title="Солонгосоос" subtitle="Солонгост суралцаж байгаа" selected={opt === 'kr'} onPress={() => setOpt('kr')} />
          </View>
          {['Найзуудтайгаа төсөл зохион байгуулах', 'Код бичих, апп хийх'].map((l, i) => (
            <OptionRow key={l} letter={'AB'[i]} label={l} selected={ans === i} onPress={() => setAns(i)} />
          ))}
        </Section>

        <Section title="Cards & content">
          <Card style={{ gap: 12 }}>
            <SectionHeader title="Таны аялал" action="Дэлгэрэнгүй ›" variant="card" />
            <JourneyStepper labels={groupThemes[group].steps} current={2} />
          </Card>
          <View style={styles.hero}>
            <Tag label="Үндсэн анги · Монголоос" tone="onPrimary" />
            <Text variant="h1" color={palette.white}>
              Сайн уу, Анужин!
            </Text>
            <NextStepCard step={2} title="Их сургууль сонгох" icon={BookOpen} />
          </View>
          <QuickActions>
            <QuickActionTile icon={BookOpen} label="Хөтөлбөр" />
            <QuickActionTile icon={Calendar} label="Хичээлийн хуваарь" bg={palette.greenSoft} />
            <QuickActionTile icon={ChartColumn} label="Түвшин шалгах" bg={palette.purpleSoft} fg={palette.purple} />
            <QuickActionTile icon={MessageSquare} label="Зөвлөхөөс асуух" bg={palette.eggshell} fg={palette.eggshellText} />
          </QuickActions>
          <SectionHeader title="Танд тохирох их сургуулиуд" subtitle="TOPIK 3–4 · Бакалавр" action="Бүгд" />
          <View style={styles.row}>
            <FactTile label="Хэлний шаардлага" value="TOPIK 3+" tone="soft" />
            <FactTile label="Тэтгэлэг" value="Бий" />
            <FactTile label="Дотуур байр" value="Бий" tone="ground" />
          </View>
          <Card padding={14}>
            <KeyValueRow label="Бүртгэлийн хураамж" value="₩ [дүн]" />
            <KeyValueRow label="Сургалтын төлбөр / улирал" value="₩ [дүн]" strong divider={false} />
          </Card>
          <CheckItem>Хэлний хичээл, сурах бичиг</CheckItem>
          <CheckItem done={false}>Батлан даагчийн ажлын тодорхойлолт</CheckItem>
          <InfoBanner icon={Info} kicker="Визийн мэдээлэл · D-2" title="Шилдэг магадлан итгэмжлэгдсэн сургуулийг сонгоорой" body="Ийм сургуульд визийн материал бүрдүүлэхэд давуу талтай." />
          <ImagePlaceholder label="Кампусын зураг" height={140} radius={radius.card} />
          <Card padding={0}>
            <Collapsible title="TOPIK-гүйгээр элсэх боломжтой юу?">
              <Text variant="body" color="textMuted">
                Зарим сургууль англи хэлний оноогоор элсүүлдэг.
              </Text>
            </Collapsible>
          </Card>
        </Section>

        <Section title="Underline tabs">
          <UnderlineTabs
            paddingX={0}
            value={utab}
            onChange={setUtab}
            tabs={[
              { value: 'programs', label: 'Хөтөлбөр' },
              { value: 'scholarship', label: 'Тэтгэлэг' },
              { value: 'admission', label: 'Элсэлт' },
              { value: 'dorm', label: 'Байр' },
            ]}
          />
          <View style={styles.row}>
            <FactTile size="sm" tint={palette.blueSoft} label="Хэлний шаардлага" value="TOPIK 3+" />
            <FactTile size="sm" tint={palette.greenSoft} label="Тэтгэлэг" value="Бий" />
            <FactTile size="sm" tint={palette.eggshell} label="Дотуур байр" value="Бий" />
          </View>
        </Section>

        <Section title="Progress">
          <ProgressSegments total={2} current={1} />
          <ProgressBar value={0.68} />
          <View style={styles.row}>
            <NumberBadge n={1} state="done" />
            <NumberBadge n={2} state="active" />
            <NumberBadge n={3} />
            <NumberBadge n={4} state="soft" size={28} />
          </View>
          <View style={[styles.hero, { flexDirection: 'row', alignItems: 'center' }]}>
            <ProgressRing step={3} done={2} total={5} />
            <View style={{ flex: 1, gap: 4 }}>
              <Text variant="h3" color={palette.white}>
                Сайн явж байна!
              </Text>
              <Text variant="caption" color="onPrimaryMuted">
                Мэдээллээ бөглөөд зөвлөхтэйгөө уулзаарай.
              </Text>
            </View>
          </View>
          <JourneyTimeline
            steps={[
              { n: 1, title: 'Бүртгэл', description: 'Бүлэг, түвшин сонгосон', state: 'done', meta: '10.18' },
              { n: 2, title: 'Их сургууль сонгох', description: 'Ёнсэй · Бизнесийн удирдлага', state: 'done', meta: '11.02' },
              { n: 3, title: 'Мэдээлэл ба бичиг баримт', description: 'Боловсрол, TOPIK, батлан даагч', state: 'now', meta: '≈ 10 мин', progress: { value: 0.5, label: '2/4 хэсэг' }, action: { label: 'Үргэлжлүүлэх', onPress: () => {} } },
              { n: 4, title: 'Зөвлөгөө авах', description: 'Сургууль, тэтгэлэг, D-2 виз', state: 'next' },
              { n: 5, title: 'Гэрээ ба төлбөр', description: 'Элсэлтийн үйлчилгээний гэрээ', state: 'locked', meta: '4-р алхмын дараа' },
            ]}
          />
        </Section>

        <Section title="Brand">
          <Logo />
          <View style={[styles.row, { alignItems: 'flex-end' }]}>
            <Mascot group="academy" height={90} />
            <Mascot group="language" height={110} />
            <Mascot group="higher" height={130} />
          </View>
        </Section>
      </Screen>
      <TabBar active={tab} onPress={setTab} chooseLabel={groupThemes[group].chooseLabel} chatBadge={1} />
    </View>
  );
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <View style={{ gap: 12 }}>
      <Text variant="kicker" color="textMuted">
        {title}
      </Text>
      {children}
    </View>
  );
}

const styles = StyleSheet.create({
  swatches: { flexDirection: 'row', flexWrap: 'wrap', gap: 10 },
  swatch: { width: 76, gap: 2 },
  swatchBox: { height: 40, borderRadius: radius.md, borderWidth: 1, borderColor: colors.border },
  typeRow: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  row: { flexDirection: 'row', gap: 8, alignItems: 'center', flexWrap: 'wrap' },
  wrap: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  hero: { backgroundColor: palette.navy, borderRadius: radius.hero, padding: 20, gap: 14 },
});
