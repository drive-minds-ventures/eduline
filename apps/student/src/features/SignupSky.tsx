import { Image } from 'expo-image';
import { Sparkle } from 'lucide-react-native';
import { useEffect, useState } from 'react';
import { AccessibilityInfo, Animated, Easing, Platform, Pressable, StyleSheet, View } from 'react-native';

import Svg, { Defs, LinearGradient, Rect, Stop } from 'react-native-svg';

import { mascots, palette } from '@/theme';
import { Icon } from '@/ui';

/** A short drift on each question. Stop at rest so the fields stay easy to read. */
export function SignupSky({ step }: { step: number }) {
  const [drift] = useState(() => new Animated.Value(0));
  useEffect(() => {
    let active = true;
    const stop = () => {
      active = false;
      drift.stopAnimation();
      drift.setValue(0);
    };
    const sub = AccessibilityInfo.addEventListener('reduceMotionChanged', stop);
    void AccessibilityInfo.isReduceMotionEnabled().then(reduced => {
      if (!active || reduced) return;
      Animated.timing(drift, {
        toValue: 1, duration: 4600, easing: Easing.inOut(Easing.sin), useNativeDriver: Platform.OS !== 'web',
      }).start();
    }).catch(stop);
    return () => { sub.remove(); stop(); };
  }, [drift, step]);

  return (
    <View pointerEvents="none" aria-hidden style={StyleSheet.absoluteFill}>
      <Animated.View style={[styles.gradient, {
        transform: [{ translateY: drift.interpolate({ inputRange: [0, 1], outputRange: [0, -48] }) }],
      }]}>
        <Svg width="100%" height="100%">
          <Defs>
            <LinearGradient id="sky" x1="40%" y1="0%" x2="60%" y2="100%">
              <Stop offset="30%" stopColor={palette.white} />
              <Stop offset="75%" stopColor={palette.blueSoft} />
              <Stop offset="100%" stopColor={palette.blueRing} />
            </LinearGradient>
          </Defs>
          <Rect width="100%" height="100%" fill="url(#sky)" />
        </Svg>
      </Animated.View>
    </View>
  );
}

const characters = [
  { source: mascots.academy, label: 'Өндөгнөөс гарч буй үлэг гүрвэл' },
  { source: require('@/assets/images/mascots/signup-wave.webp'), label: 'Мэндэлж буй бяцхан үлэг гүрвэл' },
  { source: mascots.higher, label: 'Төгсөгч үлэг гүрвэл' },
];

export function SignupDino({ step }: { step: number }) {
  const stage = step <= 2 ? 0 : step <= 9 ? 1 : 2;
  const character = characters[stage];
  const [bob] = useState(() => new Animated.Value(0));
  const [hop] = useState(() => new Animated.Value(0));
  const [height, setHeight] = useState(0);
  const [motion, setMotion] = useState(false);

  useEffect(() => {
    let active = true;
    const update = (reduced: boolean) => { if (active) setMotion(!reduced); };
    const sub = AccessibilityInfo.addEventListener('reduceMotionChanged', update);
    void AccessibilityInfo.isReduceMotionEnabled().then(update).catch(() => update(true));
    return () => { active = false; sub.remove(); };
  }, []);

  useEffect(() => {
    if (!motion) return;
    const move = (toValue: number) => Animated.timing(bob, {
      toValue, duration: 1600, easing: Easing.inOut(Easing.sin),
      useNativeDriver: Platform.OS !== 'web', isInteraction: false,
    });
    const idle = Animated.loop(Animated.sequence([move(1), move(0)]), { iterations: 3 });
    idle.start();
    return () => { idle.stop(); bob.setValue(0); hop.stopAnimation(); hop.setValue(0); };
  }, [bob, hop, motion]);

  const bounce = () => {
    if (!motion) return;
    hop.setValue(0);
    Animated.sequence([Animated.timing(hop, {
      toValue: 1, duration: 220, easing: Easing.out(Easing.quad), useNativeDriver: Platform.OS !== 'web',
    }), Animated.spring(hop, {
      toValue: 0, speed: 22, bounciness: 8, useNativeDriver: Platform.OS !== 'web',
    })]).start();
  };

  const size = Math.min(step === 0 ? 294 : 242, height - 34);
  return (
    <View style={styles.space} onLayout={e => setHeight(e.nativeEvent.layout.height)}>
      {size >= 64 && (
        <Pressable disabled={!motion} onPress={bounce} accessibilityRole="button"
          accessibilityLabel={character.label} accessibilityHint="Дарвал үсэрнэ">
          <Animated.View style={{ transform: [
            { translateY: Animated.add(Animated.multiply(bob, -5), Animated.multiply(hop, -24)) },
            { rotate: Animated.add(bob, Animated.multiply(hop, -2)).interpolate({
              inputRange: [0, 1], outputRange: ['0deg', stage === 0 ? '4deg' : '2.5deg'],
            }) },
          ] }}>
            <Image source={character.source} contentFit="contain" style={{ height: size, width: size * 0.88 }} />
          </Animated.View>
          <Animated.View pointerEvents="none" style={[styles.spark, {
            transform: [{ scale: Animated.add(1, hop) }, { rotate: hop.interpolate({ inputRange: [0, 1], outputRange: ['0deg', '90deg'] }) }],
          }]}>
            <Icon icon={Sparkle} size={22} color={palette.navy} />
          </Animated.View>
        </Pressable>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  gradient: { ...StyleSheet.absoluteFill, bottom: -48 },
  space: { flex: 1, justifyContent: 'flex-end', alignItems: 'flex-end' },
  spark: { position: 'absolute', left: 0, top: '17%' },
});
