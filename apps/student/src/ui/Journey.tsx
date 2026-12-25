import { ArrowRight, Check, Lock, type LucideIcon } from 'lucide-react-native';
import type { ReactNode } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import Svg, { Circle } from 'react-native-svg';

import { palette, radius } from '@/theme';

import { Card, IconTile, ProgressBar, Tag, type TagTone } from './Display';
import { Icon } from './Icon';
import { Text } from './Text';

export type StepState = 'done' | 'now' | 'next' | 'locked';

const stepTag: Record<StepState, { label: string; tone: TagTone }> = {
  done: { label: 'Дууссан', tone: 'success' },
  now: { label: 'Одоо хийж байна', tone: 'primary' },
  next: { label: 'Дараагийнх', tone: 'warning' },
  locked: { label: 'Түгжээтэй', tone: 'neutral' },
};

/** "Дууссан · Done" / "Одоо хийж байна · Now" / "Дараагийнх · Next" / "Түгжээтэй · Locked" */
export function StepStateTag({ state }: { state: StepState }) {
  return <Tag label={stepTag[state].label} tone={stepTag[state].tone} />;
}

/* ───────────── NextStepCard: white card inside the navy home hero ───────────── */

export function NextStepCard({ step, total = 5, title, icon, onPress }: { step: number; total?: number; title: string; icon: LucideIcon; onPress?: () => void }) {
  return (
    <Pressable accessibilityRole="button" onPress={onPress} style={({ pressed }) => [styles.next, pressed && { opacity: 0.9 }]}>
      <IconTile icon={icon} size={44} bg={palette.greenSoft} fg={palette.greenText} iconSize={22} />
      <View style={{ flex: 1, gap: 2 }}>
        <Text variant="kicker" color="success" style={{ letterSpacing: 0.66 }}>
          Дараагийн алхам · {step}/{total}
        </Text>
        <Text variant="title" color="primary">
          {title}
        </Text>
      </View>
      <IconTile icon={ArrowRight} size={44} bg={palette.lime} fg={palette.navy} iconSize={20} />
    </Pressable>
  );
}

/* ───────────── JourneyStepper: horizontal dot tracker (home "Таны аялал") ───────────── */

export function JourneyStepper({ labels, current }: { labels: string[]; /** 1-based index of the step in progress */ current: number }) {
  const n = labels.length;
  // The line runs between the centres of the first and last dot.
  const edge = `${50 / n}%` as const;
  const donePct = (Math.min(current - 1, n - 1) / n) * 100;
  return (
    <View style={styles.stepper} accessibilityLabel={`${n} алхмаас ${current - 1} дууссан`}>
      <View style={[styles.stepLine, { left: edge, right: edge, backgroundColor: palette.line }]} />
      <View style={[styles.stepLine, { left: edge, width: `${donePct}%`, backgroundColor: palette.forest }]} />
      {labels.map((label, i) => {
        const idx = i + 1;
        const state = idx < current ? 'done' : idx === current ? 'now' : 'todo';
        return (
          <View key={label + i} style={styles.stepItem}>
            <View
              style={[
                styles.stepDot,
                state === 'done' && { backgroundColor: palette.lime },
                state === 'now' && { backgroundColor: palette.navy },
                state === 'todo' && { backgroundColor: palette.white, borderWidth: 2, borderColor: palette.dotIdle },
              ]}>
              {state === 'done' ? (
                <Icon icon={Check} size={14} color={palette.navy} strokeWidth={3} />
              ) : (
                <Text variant="captionStrong" color={state === 'now' ? palette.white : palette.slate} style={{ fontFamily: 'Inter_700Bold' }}>
                  {idx}
                </Text>
              )}
            </View>
            <Text variant={state === 'now' ? 'tabActive' : 'tab'} color={state === 'now' ? 'primary' : 'textMuted'} align="center" numberOfLines={1}>
              {label}
            </Text>
          </View>
        );
      })}
    </View>
  );
}

/* ───────────── JourneyTimeline: vertical list (M24) ───────────── */

export type TimelineStep = {
  n: number;
  title: string;
  description: string;
  state: StepState;
  /** Right side of the tag row: date ("10.18"), estimate ("≈ 10 мин") or condition. */
  meta?: string;
  /** For `now`: 0..1 and label like "2/4 хэсэг". */
  progress?: { value: number; label: string };
  action?: { label: string; onPress: () => void };
  /** Extra rows under the description (the per-school applications of a milestone). */
  children?: ReactNode;
};

export function JourneyTimeline({ steps }: { steps: TimelineStep[] }) {
  return (
    <View>
      {steps.map((s, i) => {
        const last = i === steps.length - 1;
        const nextState = steps[i + 1]?.state;
        const lineColor = s.state === 'done' ? (nextState === 'done' ? palette.forest : palette.navy) : palette.line;
        return (
          <View key={s.n} style={styles.tlRow}>
            <View style={styles.rail}>
              <TimelineDot n={s.n} state={s.state} />
              {!last && <View style={[styles.railLine, { backgroundColor: lineColor }]} />}
            </View>
            <TimelineCard step={s} last={last} />
          </View>
        );
      })}
    </View>
  );
}

function TimelineDot({ n, state }: { n: number; state: StepState }) {
  const base = styles.tlDot;
  if (state === 'done')
    return (
      <View style={[base, { backgroundColor: palette.lime }]}>
        <Icon icon={Check} size={16} color={palette.navy} strokeWidth={3} />
      </View>
    );
  if (state === 'now')
    return (
      <View style={[base, { backgroundColor: palette.navy, borderWidth: 5, borderColor: palette.blueRing, width: 42, height: 42, borderRadius: 21, margin: -5 }]}>
        <Text variant="bodyBold" color={palette.white}>
          {n}
        </Text>
      </View>
    );
  if (state === 'locked')
    return (
      <View style={[base, { backgroundColor: palette.divider }]}>
        <Icon icon={Lock} size={14} color="textMuted" />
      </View>
    );
  return (
    <View style={[base, { backgroundColor: palette.white, borderWidth: 2, borderColor: palette.dotIdle }]}>
      <Text variant="bodyBold" color="textMuted">
        {n}
      </Text>
    </View>
  );
}

function TimelineCard({ step: s, last }: { step: TimelineStep; last: boolean }) {
  const muted = s.state === 'locked';
  return (
    <Card variant={s.state === 'now' ? 'highlight' : muted ? 'dashed' : 'default'} padding={14} style={{ flex: 1, marginBottom: last ? 0 : 12, gap: 6 }}>
      <View style={styles.tlHead}>
        <StepStateTag state={s.state} />
        {s.meta && (
          <Text variant="small" color="textMuted">
            {s.meta}
          </Text>
        )}
      </View>
      <Text variant="title" color={muted ? 'textMuted' : 'primary'}>
        {s.title}
      </Text>
      {!!s.description && (
        <Text variant="caption" color="textMuted">
          {s.description}
        </Text>
      )}
      {s.progress && (
        <View style={styles.tlProgress}>
          <View style={{ flex: 1 }}>
            <ProgressBar value={s.progress.value} />
          </View>
          <Text variant="small" color="success" style={{ fontFamily: 'Inter_600SemiBold' }}>
            {s.progress.label}
          </Text>
        </View>
      )}
      {s.children}
      {s.action && (
        <Pressable accessibilityRole="button" onPress={s.action.onPress} style={({ pressed }) => [styles.mini, pressed && { opacity: 0.85 }]}>
          <Text variant="buttonSm" color={palette.navy}>
            {s.action.label} ›
          </Text>
        </Pressable>
      )}
    </Card>
  );
}

/* ───────────── ProgressRing: "2/5 алхам" donut: the number is the step the student is at, the ring what is done on navy (M24) ───────────── */

export function ProgressRing({ step, done, total, size: d = 84, caption = 'алхам' }: { step: number; done: number; total: number; size?: number; caption?: string }) {
  const stroke = 9;
  const r = (d - stroke) / 2;
  const c = 2 * Math.PI * r;
  return (
    <View style={{ width: d, height: d, alignItems: 'center', justifyContent: 'center' }} accessibilityRole="image" accessibilityLabel={`${total} алхмаас ${step}-р алхам, ${done} дууссан`}>
      <Svg width={d} height={d} style={StyleSheet.absoluteFill}>
        <Circle cx={d / 2} cy={d / 2} r={r} stroke="rgba(255,255,255,0.18)" strokeWidth={stroke} fill="none" />
        <Circle
          cx={d / 2}
          cy={d / 2}
          r={r}
          stroke={palette.forest}
          strokeWidth={stroke}
          fill="none"
          strokeDasharray={`${(c * done) / total} ${c}`}
          transform={`rotate(-90 ${d / 2} ${d / 2})`}
        />
      </Svg>
      <Text variant="h2" color={palette.white} style={{ lineHeight: 24 }}>
        {step}/{total}
      </Text>
      <Text variant="small" color="onPrimaryMuted" style={{ fontSize: 10, lineHeight: 12 }}>
        {caption}
      </Text>
    </View>
  );
}

/* ───────────── QuickActionTile: 56px icon tile + label (home shortcuts) ───────────── */

export function QuickActionTile({ icon, label, bg = palette.blueSoft, fg = palette.navy, onPress }: { icon: LucideIcon; label: string; bg?: string; fg?: string; onPress?: () => void }) {
  return (
    <Pressable accessibilityRole="button" onPress={onPress} style={({ pressed }) => [styles.qa, pressed && { opacity: 0.7 }]}>
      <IconTile icon={icon} size={56} bg={bg} fg={fg} iconSize={24} />
      <Text variant="smallStrong" align="center" style={{ fontFamily: 'Inter_600SemiBold', lineHeight: 15 }} numberOfLines={2}>
        {label}
      </Text>
    </Pressable>
  );
}

/** Row of QuickActionTiles with equal widths. */
export function QuickActions({ children }: { children: ReactNode }) {
  return <View style={{ flexDirection: 'row', gap: 8 }}>{children}</View>;
}

const styles = StyleSheet.create({
  next: { backgroundColor: palette.white, borderRadius: radius.card, padding: 14, flexDirection: 'row', alignItems: 'center', gap: 12 },
  stepper: { flexDirection: 'row', alignItems: 'flex-start' },
  stepLine: { position: 'absolute', top: 15, height: 2 },
  stepItem: { flex: 1, alignItems: 'center', gap: 6 },
  stepDot: { width: 30, height: 30, borderRadius: 15, alignItems: 'center', justifyContent: 'center' },
  tlRow: { flexDirection: 'row', gap: 14, alignItems: 'stretch' },
  rail: { width: 32, alignItems: 'center' },
  railLine: { flex: 1, width: 2, marginVertical: 4 },
  tlDot: { width: 32, height: 32, borderRadius: 16, alignItems: 'center', justifyContent: 'center' },
  tlHead: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' },
  tlProgress: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  mini: { alignSelf: 'flex-start', height: 40, paddingHorizontal: 16, borderRadius: radius.lg, backgroundColor: palette.lime, justifyContent: 'center' },
  qa: { flex: 1, alignItems: 'center', gap: 8 },
});
