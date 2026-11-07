import { router } from 'expo-router';
import { ArrowRight } from 'lucide-react-native';
import { StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { palette, radius, screen } from '@/theme';
import { Button, Logo, Mascot, Tag, Text } from '@/ui';

/** M01 — Тавтай морил */
export default function WelcomeScreen() {
  const insets = useSafeAreaInsets();

  return (
    <View style={styles.root}>
      <View style={[styles.hero, { paddingTop: insets.top + 24 }]}>
        <Logo size="lg" inverse />
        <Tag label="Монгол оюутны Солонгос аялал" tone="accent" />
        <View style={styles.mascots}>
          <View style={{ marginRight: -14 }}>
            <Mascot group="academy" height={150} />
          </View>
          <View style={{ marginRight: -10 }}>
            <Mascot group="language" height={190} />
          </View>
          <Mascot group="higher" height={225} />
        </View>
      </View>

      <View style={[styles.body, { paddingBottom: Math.max(insets.bottom, 16) + 20 }]}>
        <Text variant="display">Солонгост суралцах аяллаа алхам алхмаар</Text>
        <Text variant="bodyLg" color="textMuted">
          Хэлний академи, хэлний сургууль, их сургууль — танд хамаатай мэдээлэл, дараагийн алхам үргэлж нэг дор.
        </Text>
        <View style={{ flex: 1, minHeight: 16 }} />
        <Button label="Бүртгүүлэх" iconRight={ArrowRight} onPress={() => router.push('/sign-up')} />
        <Button label="Нэвтрэх" variant="secondary" onPress={() => router.push('/login')} />
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  root: { flex: 1, backgroundColor: palette.ground },
  hero: {
    backgroundColor: palette.navy,
    borderBottomLeftRadius: radius.sheet,
    borderBottomRightRadius: radius.sheet,
    paddingHorizontal: screen.paddingXForm,
    gap: 20,
    flex: 1,
    maxHeight: 520,
    minHeight: 380,
    overflow: 'hidden',
  },
  mascots: {
    position: 'absolute',
    left: 0,
    right: 0,
    bottom: -4,
    flexDirection: 'row',
    alignItems: 'flex-end',
    justifyContent: 'center',
  },
  body: { paddingHorizontal: screen.paddingXForm, paddingTop: 28, gap: 14, flexShrink: 0, minHeight: 330 },
});
