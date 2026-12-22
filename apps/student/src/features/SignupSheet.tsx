import { ArrowLeft } from 'lucide-react-native';
import { useEffect, useState } from 'react';
import { AccessibilityInfo, Animated, Easing, Platform, ScrollView, StyleSheet, View } from 'react-native';

import { SignupSky, SignupDino } from '@/features/SignupSky';
import { palette } from '@/theme';
import { IconButton, Screen, Text } from '@/ui';

function Rise({ children }: { children: React.ReactNode }) {
  const [progress] = useState(() => new Animated.Value(1));
  useEffect(() => {
    let active = true;
    const finish = () => {
      active = false;
      progress.stopAnimation();
      progress.setValue(1);
    };
    const sub = AccessibilityInfo.addEventListener('reduceMotionChanged', finish);
    void AccessibilityInfo.isReduceMotionEnabled().then(reduced => {
      if (!active || reduced) return;
      progress.setValue(0);
      Animated.timing(progress, {
        toValue: 1, duration: 340,
        easing: Easing.out(Easing.cubic), useNativeDriver: Platform.OS !== 'web',
      }).start();
    }).catch(finish);
    return () => { sub.remove(); finish(); };
  }, [progress]);
  const translateY = progress.interpolate({ inputRange: [0, 1], outputRange: [20, 0] });
  return <Animated.View style={{ opacity: progress, transform: [{ translateY }] }}>{children}</Animated.View>;
}

type Props = {
  step: number;
  total?: number;
  title: string;
  back?: () => void;
  backLabel?: string;
  actions: React.ReactNode;
  children: React.ReactNode;
};

export function SignupSheet({ step, total = 14, title, back, backLabel = 'Буцах', actions, children }: Props) {
  const [height, setHeight] = useState(0);
  const [inset, setInset] = useState(0);
  useEffect(() => {
    if (Platform.OS !== 'web') return;
    const viewport = window.visualViewport;
    if (!viewport) return;
    const resize = () => setInset(Math.max(0, window.innerHeight - viewport.height - viewport.offsetTop));
    resize();
    viewport.addEventListener('resize', resize);
    viewport.addEventListener('scroll', resize);
    return () => {
      viewport.removeEventListener('resize', resize);
      viewport.removeEventListener('scroll', resize);
    };
  }, []);
  const compact = height > 0 && height < 560;
  return (
    <Screen keyboard scroll={false} padding="none" background={palette.white} contentStyle={styles.page}>
      <View style={[styles.frame, { marginBottom: inset }]} onLayout={event => setHeight(event.nativeEvent.layout.height)}>
        <SignupSky step={step} />
        <View style={[styles.wrap, compact && styles.tight]}>
          <View style={styles.heading}>
            {back && <IconButton icon={ArrowLeft} variant="ghost" accessibilityLabel={backLabel} onPress={back} />}
            <View style={styles.progress} accessibilityRole="progressbar" accessibilityLabel="Бүртгэлийн явц"
              accessibilityValue={{ min: 0, max: total, now: step }}>
              <View style={[styles.fill, { width: `${100 * step / total}%` }]} />
            </View>
            <Text variant="h3" color="primary">Eduline</Text>
          </View>
          <ScrollView style={[styles.scroll, compact && { flexGrow: 1 }]} contentContainerStyle={[styles.fields, compact && styles.shortFields]}
            keyboardShouldPersistTaps="handled" key={step}>
            <Rise>
              <View style={styles.question}>
                <Text accessibilityRole="header" variant={compact ? 'h2' : 'display'} color="primary">{title}</Text>
                {children}
              </View>
            </Rise>
          </ScrollView>
          {!compact && <SignupDino key={step} step={step} />}
          {actions}
        </View>
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  page: { paddingTop: 0, paddingBottom: 0 },
  frame: { flex: 1, alignItems: 'center', overflow: 'hidden' },
  wrap: { flex: 1, width: '100%', maxWidth: 500, paddingHorizontal: 24, paddingTop: 12, paddingBottom: 26, gap: 10 },
  tight: { paddingVertical: 8, gap: 6 },
  scroll: { flexGrow: 0, flexShrink: 1 },
  fields: { paddingTop: 32, paddingBottom: 16 },
  shortFields: { paddingTop: 8, paddingBottom: 8 },
  question: { gap: 18 },
  progress: { flex: 1, height: 6, borderRadius: 3, backgroundColor: palette.line },
  fill: { height: 6, borderRadius: 3, backgroundColor: palette.navy },
  heading: { flexDirection: 'row', alignItems: 'center', gap: 14, marginLeft: -12 },
});
