import { ArrowLeft } from 'lucide-react-native';
import { useEffect, useState } from 'react';
import { AccessibilityInfo, Animated, Easing, Platform, ScrollView, StyleSheet, View } from 'react-native';

import { SignupSky, SignupDino } from '@/features/SignupSky';
import { palette } from '@/theme';
import { IconButton, Screen, Text } from '@/ui';

function Rise({ children, motion }: { children: React.ReactNode; motion: boolean }) {
  // Never hide a question already painted while the system preference was loading.
  const [progress] = useState(() => new Animated.Value(motion ? 0 : 1));
  useEffect(() => {
    if (!motion) {
      progress.setValue(1);
      return;
    }
    const animation = Animated.timing(progress, {
      toValue: 1, duration: 175, easing: Easing.out(Easing.cubic),
      useNativeDriver: Platform.OS !== 'web', isInteraction: false,
    });
    animation.start();
    return () => animation.stop();
  }, [motion, progress]);
  const translateY = progress.interpolate({ inputRange: [0, 1], outputRange: [8, 0] });
  const opacity = progress.interpolate({ inputRange: [0, 1], outputRange: [0.65, 1] });
  return <Animated.View style={{ opacity, transform: [{ translateY }] }}>{children}</Animated.View>;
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
  const [motion, setMotion] = useState(false);

  useEffect(() => {
    let active = true;
    const update = (reduced: boolean) => { if (active) setMotion(!reduced); };
    const sub = AccessibilityInfo.addEventListener('reduceMotionChanged', update);
    void AccessibilityInfo.isReduceMotionEnabled().then(update).catch(() => update(true));
    return () => { active = false; sub.remove(); };
  }, []);

  const [compact, setCompact] = useState(false);
  const [inset] = useState(() => new Animated.Value(0));
  useEffect(() => {
    if (Platform.OS !== 'web') return;
    const viewport = window.visualViewport;
    if (!viewport) return;
    // Mobile browsers fire both scroll and resize as the keyboard slides in.
    // Update the frame directly without rendering the form for each pixel.
    let frame: number | undefined;
    const sync = () => {
      frame = undefined;
      inset.setValue(Math.max(0, window.innerHeight - viewport.height - viewport.offsetTop));
    };
    const resize = () => {
      if (frame === undefined) frame = requestAnimationFrame(sync);
    };
    sync();
    viewport.addEventListener('resize', resize);
    viewport.addEventListener('scroll', resize);
    return () => {
      if (frame !== undefined) cancelAnimationFrame(frame);
      viewport.removeEventListener('resize', resize);
      viewport.removeEventListener('scroll', resize);
    };
  }, [inset]);
  return (
    <Screen keyboard scroll={false} padding="none" background={palette.white} contentStyle={styles.page}>
      <Animated.View style={[styles.frame, { marginBottom: inset }]} onLayout={event => {
        const { height } = event.nativeEvent.layout;
        setCompact(height > 0 && height < 560);
      }}>
        <SignupSky motion={motion} step={step} />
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
            <Rise motion={motion}>
              <View style={styles.question}>
                <Text accessibilityRole="header" variant={compact ? 'h2' : 'display'} color="primary">{title}</Text>
                {children}
              </View>
            </Rise>
          </ScrollView>
          {!compact && <SignupDino motion={motion} step={step} />}
          {actions}
        </View>
      </Animated.View>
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
