import { useAudioPlayer, useAudioPlayerStatus } from 'expo-audio';
import { useFocusEffect } from 'expo-router';
import { Pause, Play, RotateCcw, Volume2 } from 'lucide-react-native';
import { useCallback, useEffect, useRef, useState } from 'react';
import { ActivityIndicator, Pressable, StyleSheet, View } from 'react-native';

import { colors, palette, radius } from '@/theme';
import { Icon, ProgressBar, Tag, Text } from '@/ui';

function fmtSec(sec: number): string {
  const s = Math.max(0, Math.floor(sec || 0));
  const m = Math.floor(s / 60);
  const r = s % 60;
  return `${String(m).padStart(2, '0')}:${String(r).padStart(2, '0')}`;
}

export function AudioQuestionPlayer({
  uri,
  maxPlays,
  playsUsed,
  onPlayStarted,
}: {
  uri: string;
  maxPlays?: number | null;
  playsUsed: number;
  onPlayStarted: () => void;
}) {
  const player = useAudioPlayer(uri);
  const status = useAudioPlayerStatus(player);
  const [playError, setPlayError] = useState(false);
  const [cycleActive, setCycleActive] = useState(false);
  const hasStartedCycleRef = useRef(false);
  const seekingRef = useRef(false);
  const focusedRef = useRef(true);

  useEffect(() => {
    if (status.didJustFinish) {
      hasStartedCycleRef.current = false;
    }
  }, [status.didJustFinish]);

  useFocusEffect(
    useCallback(() => {
      focusedRef.current = true;
      return () => {
        focusedRef.current = false;
        try {
          player.pause();
        } catch {
          // Player may already be released on unmount.
        }
      };
    }, [player]),
  );

  const hasError = playError || Boolean(status.error);
  const inActiveCycle = cycleActive && !status.didJustFinish;
  const limitReached = maxPlays != null && maxPlays > 0 && playsUsed >= maxPlays && !status.playing && !inActiveCycle;
  const duration = status.duration ?? 0;
  const current = status.currentTime ?? 0;
  const ratio = duration > 0 ? Math.min(1, current / duration) : 0;

  const toggle = async () => {
    if (limitReached || seekingRef.current) return;
    setPlayError(false);
    try {
      if (status.playing) {
        player.pause();
      } else {
        const atEnd = status.didJustFinish || (duration > 0 && current >= duration - 0.25);
        if (atEnd) {
          seekingRef.current = true;
          try {
            await player.seekTo(0);
          } finally {
            seekingRef.current = false;
          }
          if (!focusedRef.current) return;
          hasStartedCycleRef.current = false;
          setCycleActive(false);
        }
        if (!hasStartedCycleRef.current) {
          hasStartedCycleRef.current = true;
          setCycleActive(true);
          onPlayStarted();
        }
        player.play();
      }
    } catch {
      setPlayError(true);
    }
  };

  const retry = () => {
    if (maxPlays != null && maxPlays > 0 && playsUsed >= maxPlays && !hasStartedCycleRef.current) return;
    setPlayError(false);
    try {
      player.replace(uri);
      if (!hasStartedCycleRef.current) {
        hasStartedCycleRef.current = true;
        setCycleActive(true);
        onPlayStarted();
      }
      player.play();
    } catch {
      setPlayError(true);
    }
  };

  return (
    <View style={styles.box}>
      <View style={styles.head}>
        <View style={styles.titleRow}>
          <Icon icon={Volume2} size={16} color="primary" />
          <Text variant="captionStrong" color="primary">
            Сонсголын бичлэг
          </Text>
        </View>
        {maxPlays != null && maxPlays > 0 && (
          <Tag
            label={`${Math.min(playsUsed, maxPlays)}/${maxPlays} удаа`}
            tone={limitReached ? 'warning' : 'info'}
            size="sm"
          />
        )}
      </View>

      <View style={styles.controls}>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={status.playing ? 'Бичлэг түр зогсоох' : 'Бичлэг тоглуулах'}
          accessibilityState={{ disabled: limitReached }}
          disabled={limitReached}
          onPress={() => void toggle()}
          style={({ pressed }) => [
            styles.playBtn,
            limitReached && styles.playBtnDisabled,
            pressed && !limitReached && { opacity: 0.85 },
          ]}>
          {status.isBuffering ? (
            <ActivityIndicator color={palette.white} size="small" />
          ) : (
            <Icon icon={status.playing ? Pause : Play} size={18} color={palette.white} />
          )}
        </Pressable>

        <View style={styles.progressCol}>
          <ProgressBar value={ratio} height={6} />
          <View style={styles.timeRow}>
            <Text variant="small" color="textMuted">
              {fmtSec(current)}
            </Text>
            <Text variant="small" color="textMuted">
              {duration > 0 ? fmtSec(duration) : '--:--'}
            </Text>
          </View>
        </View>
      </View>

      {hasError && !limitReached && (
        <Pressable accessibilityRole="button" onPress={retry} style={styles.retryRow}>
          <Icon icon={RotateCcw} size={14} color={palette.redDeep} />
          <Text variant="captionStrong" color={palette.redDeep}>
            Аудио тоглуулахад алдаа гарлаа. Дахин оролдох
          </Text>
        </Pressable>
      )}
      {limitReached && (
        <Text variant="small" color={palette.amberText}>
          Энэ бичлэгийг сонсох дээд тоонд хүрсэн байна.
        </Text>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  box: {
    gap: 10,
    padding: 12,
    borderRadius: radius.lg,
    backgroundColor: palette.blueSoft,
    borderWidth: 1,
    borderColor: colors.borderStrong,
  },
  head: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 8,
  },
  titleRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
  },
  controls: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
  },
  playBtn: {
    width: 42,
    height: 42,
    borderRadius: 21,
    backgroundColor: palette.navy,
    alignItems: 'center',
    justifyContent: 'center',
  },
  playBtnDisabled: {
    backgroundColor: palette.slateLight,
    opacity: 0.6,
  },
  progressCol: {
    flex: 1,
    gap: 6,
  },
  timeRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
  },
  retryRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
  },
});
