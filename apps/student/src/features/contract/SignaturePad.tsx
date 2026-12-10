import { useRef, useState } from 'react';
import { StyleSheet, View, type GestureResponderEvent, type LayoutChangeEvent } from 'react-native';
import Svg, { Path } from 'react-native-svg';

import { colors, palette, radius } from '@/theme';
import { Text } from '@/ui';

export type Signature = { path: string; width: number; height: number };

const r1 = (n: number) => Math.round(n * 10) / 10;

/**
 * A box to draw a signature with a finger. Reports one SVG path (absolute M/L commands only, which is what
 * POST /v1/contract/sign accepts) and the box size, or null when empty. Keep it off a ScrollView: the scroll
 * would take the strokes. To clear it, remount it (change its `key`).
 */
export function SignaturePad({ onChange, height = 180 }: { onChange: (s: Signature | null) => void; height?: number }) {
  const [width, setWidth] = useState(0);
  const [live, setLive] = useState('');
  const path = useRef('');
  const points = useRef(0);

  // The View's own responder props (not PanResponder): the pad keeps the touch until the finger lifts.
  const begin = (e: GestureResponderEvent) => {
    // Each stroke starts with a tiny segment, so a tap still leaves a dot.
    const { locationX: x, locationY: y } = e.nativeEvent;
    path.current += `${path.current ? ' ' : ''}M${r1(x)} ${r1(y)} L${r1(x + 0.5)} ${r1(y + 0.5)}`;
    points.current += 1;
    setLive(path.current);
  };
  const move = (e: GestureResponderEvent) => {
    const x = Math.min(Math.max(e.nativeEvent.locationX, 0), width);
    const y = Math.min(Math.max(e.nativeEvent.locationY, 0), height);
    path.current += ` L${r1(x)} ${r1(y)}`;
    points.current += 1;
    setLive(path.current);
  };
  const end = () => {
    // The API takes up to 60 000 characters; a real signature is far below that.
    const ok = points.current > 3 && width > 0 && path.current.length <= 60_000;
    onChange(ok ? { path: path.current, width: Math.round(width), height: Math.round(height) } : null);
  };

  const onLayout = (e: LayoutChangeEvent) => setWidth(e.nativeEvent.layout.width);

  return (
    <View
      style={[styles.pad, { height }]}
      onLayout={onLayout}
      accessibilityLabel="Гарын үсэг зурах талбар"
      onStartShouldSetResponder={() => true}
      onMoveShouldSetResponder={() => true}
      onResponderTerminationRequest={() => false}
      onResponderGrant={begin}
      onResponderMove={move}
      onResponderRelease={end}
      onResponderTerminate={end}>
      {live === '' && (
        <View pointerEvents="none" style={StyleSheet.absoluteFill}>
          <Text variant="body" color="textPlaceholder" align="center" style={{ marginTop: height / 2 - 12 }}>
            Энд хуруугаараа гарын үсгээ зурна уу
          </Text>
        </View>
      )}
      <View pointerEvents="none" style={[styles.line, { top: height - 40 }]} />
      {width > 0 && (
        <Svg width={width} height={height} pointerEvents="none">
          <Path d={live || 'M0 0'} stroke={palette.navy} strokeWidth={2.5} strokeLinecap="round" strokeLinejoin="round" fill="none" />
        </Svg>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  pad: {
    borderWidth: 1.5,
    borderStyle: 'dashed',
    borderColor: colors.borderStrong,
    borderRadius: radius.lg,
    backgroundColor: palette.white,
    overflow: 'hidden',
  },
  line: { position: 'absolute', left: 24, right: 24, height: 1, backgroundColor: palette.line },
});
