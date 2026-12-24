import type { PlacementTestAttempt, PlacementTestResult } from '@eduline/api';
import { setAudioModeAsync } from 'expo-audio';
import { Image } from 'expo-image';
import { router, useNavigation, usePreventRemove } from 'expo-router';
import {
  CheckCircle2,
  ChevronLeft,
  ChevronRight,
  Clock,
  Headphones,
  Maximize2,
  Sparkles,
  X,
} from 'lucide-react-native';
import { useCallback, useEffect, useRef, useState } from 'react';
import {
  ActivityIndicator,
  Alert,
  AppState,
  Modal,
  Platform,
  Pressable,
  ScrollView,
  StyleSheet,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { goBack } from '@/features/navigation';
import {
  errorText,
  savePlacementTestAnswers,
  startPlacementTestAttempt,
  submitPlacementTestAttempt,
  usePlacementTest,
  useTrainingMe,
} from '@/features/training/api';
import { AudioQuestionPlayer } from '@/features/training/AudioQuestionPlayer';
import { ApiError } from '@/lib/api';
import { useReloadOnFocus } from '@/lib/useGet';
import { colors, palette, radius } from '@/theme';
import { Button, Card, Icon, InfoBanner, ProgressBar, Screen, ScreenHeader, Tag, Text } from '@/ui';

function fmtCountdown(msLeft: number): string {
  const totalSec = Math.max(0, Math.floor(msLeft / 1000));
  const m = Math.floor(totalSec / 60);
  const s = totalSec % 60;
  return `${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`;
}

function isPastDeadline(expiresAt: string | null | undefined, clockOffsetMs = 0): boolean {
  if (!expiresAt) return false;
  const ms = Date.parse(expiresAt);
  return !Number.isNaN(ms) && Date.now() + clockOffsetMs >= ms;
}

function confirmAction(
  title: string,
  body: string,
  okText: string,
  cancelText: string,
  onOk: () => void,
  destructive = false,
): void {
  if (Platform.OS === 'web') {
    if (typeof window === 'undefined' || window.confirm(`${title}\n${body}`)) onOk();
    return;
  }
  Alert.alert(title, body, [
    { text: cancelText, style: 'cancel' },
    { text: okText, style: destructive ? 'destructive' : 'default', onPress: onOk },
  ]);
}

export default function PlacementTestScreen() {
  const insets = useSafeAreaInsets();
  const navigation = useNavigation();
  const infoQ = usePlacementTest();
  const meQ = useTrainingMe();
  const [attempt, setAttempt] = useState<PlacementTestAttempt | null>(null);
  const [answers, setAnswers] = useState<Record<string, string>>({});
  const [index, setIndex] = useState(0);
  const [audioPlays, setAudioPlays] = useState<Record<string, number>>({});
  const [result, setResult] = useState<PlacementTestResult | null>(null);
  const [busy, setBusy] = useState<'start' | 'submit' | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const [zoomUri, setZoomUri] = useState<string | null>(null);
  const [nowMs, setNowMs] = useState(() => Date.now());
  const [clockOffsetMs, setClockOffsetMs] = useState(0);
  const [serverExpired, setServerExpired] = useState(false);
  const [saveFailed, setSaveFailed] = useState(false);
  const [allowLeave, setAllowLeave] = useState(false);

  const { reload: reloadInfo } = infoQ;
  const { reload: reloadMe } = meQ;
  const reloadAll = useCallback(() => {
    reloadInfo();
    reloadMe();
  }, [reloadInfo, reloadMe]);

  const reloadOnFocus = useCallback(() => {
    if (!attempt) reloadAll();
  }, [attempt, reloadAll]);
  useReloadOnFocus(reloadOnFocus);

  const saveTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const saveInFlightRef = useRef(false);
  const pendingSaveRef = useRef<{
    attemptId: string;
    answers: Record<string, string>;
    audioPlays: Record<string, number>;
  } | null>(null);
  const dirtySaveRef = useRef(false);
  const submittingRef = useRef(false);
  const autoSubmittedRef = useRef(false);
  const answersRef = useRef(answers);
  const audioPlaysRef = useRef(audioPlays);
  const clockOffsetRef = useRef(0);
  const attemptRef = useRef<PlacementTestAttempt | null>(null);
  const resultRef = useRef<PlacementTestResult | null>(null);

  useEffect(() => {
    attemptRef.current = attempt;
  }, [attempt]);
  useEffect(() => {
    resultRef.current = result;
  }, [result]);

  useEffect(() => {
    void setAudioModeAsync({ playsInSilentMode: true }).catch(() => {});
  }, []);

  const openRegister = useCallback(
    (courseId?: string) => {
      const target = {
        pathname: '/training/register' as const,
        params: courseId ? { courseId } : {},
      };
      const hasRegisterInStack = navigation.getState()?.routes.some((r) => r.name === 'register') ?? false;
      if (hasRegisterInStack) router.navigate(target);
      else router.replace(target);
    },
    [navigation],
  );

  const drainSaveQueue = useCallback(async () => {
    if (saveInFlightRef.current) return;
    while (pendingSaveRef.current) {
      if (submittingRef.current || resultRef.current) {
        pendingSaveRef.current = null;
        break;
      }
      const job = pendingSaveRef.current;
      pendingSaveRef.current = null;
      if (attemptRef.current?.id !== job.attemptId) continue;
      if (Object.keys(job.answers).length === 0 && Object.keys(job.audioPlays).length === 0) continue;
      saveInFlightRef.current = true;
      try {
        await savePlacementTestAnswers(job.attemptId, job.answers, job.audioPlays);
        if (pendingSaveRef.current === null && attemptRef.current?.id === job.attemptId) {
          dirtySaveRef.current = false;
          setSaveFailed(false);
        }
      } catch (e) {
        if (submittingRef.current || resultRef.current || attemptRef.current?.id !== job.attemptId) {
          pendingSaveRef.current = null;
          break;
        }
        if (e instanceof ApiError && (e.code === 'attempt_expired' || e.code === 'attempt_closed')) {
          pendingSaveRef.current = null;
          dirtySaveRef.current = false;
          setSaveFailed(false);
          setErr(errorText(e));
          if (e.code === 'attempt_closed') {
            setAttempt(null);
            reloadAll();
          } else {
            setServerExpired(true);
            setNowMs(Date.now());
          }
          break;
        }
        dirtySaveRef.current = true;
        setSaveFailed(true);
      } finally {
        saveInFlightRef.current = false;
      }
    }
  }, [reloadAll]);

  const flushSave = useCallback(
    (attemptId: string, nextAnswers: Record<string, string>, nextPlays: Record<string, number> = audioPlaysRef.current) => {
      if (saveTimerRef.current) {
        clearTimeout(saveTimerRef.current);
        saveTimerRef.current = null;
      }
      if (Object.keys(nextAnswers).length === 0 && Object.keys(nextPlays).length === 0) return;
      if (submittingRef.current || resultRef.current) return;
      pendingSaveRef.current = { attemptId, answers: nextAnswers, audioPlays: nextPlays };
      void drainSaveQueue();
    },
    [drainSaveQueue],
  );

  // Flush any pending unsaved answer on unmount so nothing typed/picked right before closing is dropped.
  useEffect(() => {
    return () => {
      if (saveTimerRef.current) {
        clearTimeout(saveTimerRef.current);
        saveTimerRef.current = null;
      }
      const active = attemptRef.current;
      const hasData = Object.keys(answersRef.current).length > 0 || Object.keys(audioPlaysRef.current).length > 0;
      if (active && !resultRef.current && dirtySaveRef.current && hasData) {
        void savePlacementTestAnswers(active.id, answersRef.current, audioPlaysRef.current).catch(() => {});
      }
    };
  }, []);

  const doSubmit = useCallback(
    async (attemptId: string, finalAnswers: Record<string, string>) => {
      if (submittingRef.current) return;
      submittingRef.current = true;
      const hadUnsaved =
        dirtySaveRef.current || pendingSaveRef.current !== null || saveTimerRef.current !== null;
      if (saveTimerRef.current) {
        clearTimeout(saveTimerRef.current);
        saveTimerRef.current = null;
      }
      pendingSaveRef.current = null;
      dirtySaveRef.current = false;
      setBusy('submit');
      setErr(null);
      try {
        const res = await submitPlacementTestAttempt(attemptId, finalAnswers);
        setResult(res);
        reloadMe();
        reloadInfo();
      } catch (e) {
        if (e instanceof ApiError && e.code === 'attempt_expired_empty') {
          setAttempt(null);
          setServerExpired(false);
          setSaveFailed(false);
          setErr(errorText(e));
          reloadAll();
          return;
        }
        if (e instanceof ApiError && (e.code === 'already_placed' || e.code === 'attempt_closed')) {
          setAttempt(null);
          reloadAll();
        } else if (hadUnsaved) {
          dirtySaveRef.current = true;
        }
        setErr(errorText(e));
      } finally {
        submittingRef.current = false;
        setBusy(null);
      }
    },
    [reloadAll, reloadInfo, reloadMe],
  );

  // Confirm leaving mid-quiz (covers header Back, iOS swipe-back, Android hardware Back, and web unload).
  usePreventRemove(Boolean(attempt && !result && !allowLeave), ({ repeat }) => {
    confirmAction(
      'Шалгалтаас гарах уу?',
      'Таны хариултууд хадгалагдана, харин шалгалтын цаг үргэлжлэн гүйнэ.',
      'Гарах',
      'Үргэлжлүүлэх',
      () => {
        const active = attemptRef.current;
        if (active && !resultRef.current && !submittingRef.current && dirtySaveRef.current) {
          flushSave(active.id, answersRef.current);
        }
        setAllowLeave(true);
        repeat();
      },
      true,
    );
  });

  // Countdown tick synced to serverTime offset + AppState foreground resync.
  // Auto-submit only when at least one answer is saved; on 0-answer timeout return to intro for retake (Option A).
  useEffect(() => {
    if (!attempt || !attempt.expiresAt || result) return;
    const deadline = Date.parse(attempt.expiresAt);
    if (Number.isNaN(deadline)) return;

    const syncClock = () => {
      const now = Date.now();
      setNowMs(now);
      if (now + clockOffsetRef.current >= deadline && !autoSubmittedRef.current) {
        autoSubmittedRef.current = true;
        if (Object.keys(answersRef.current).length === 0) {
          setAttempt(null);
          setErr(errorText(new ApiError(409, 'attempt_expired_empty', 'time expired with no saved answers')));
          reloadAll();
        } else {
          void doSubmit(attempt.id, answersRef.current);
        }
      }
    };

    syncClock();
    const id = setInterval(syncClock, 1000);
    const appSub = AppState.addEventListener('change', (state) => {
      if (state === 'active') syncClock();
    });
    return () => {
      clearInterval(id);
      appSub.remove();
    };
  }, [attempt, result, doSubmit, reloadAll]);

  const handleStart = async () => {
    setBusy('start');
    setErr(null);
    autoSubmittedRef.current = false;
    setAllowLeave(false);
    setServerExpired(false);
    setSaveFailed(false);
    try {
      const started = await startPlacementTestAttempt();
      const restored = started.answers ?? {};
      const restoredPlays = started.audioPlays ?? {};
      const serverMs = started.serverTime ? Date.parse(started.serverTime) : NaN;
      const offset = Number.isNaN(serverMs) ? 0 : serverMs - Date.now();
      clockOffsetRef.current = offset;
      setClockOffsetMs(offset);
      answersRef.current = restored;
      audioPlaysRef.current = restoredPlays;
      dirtySaveRef.current = false;
      setNowMs(Date.now());
      setAttempt(started);
      setAnswers(restored);
      setAudioPlays(restoredPlays);
      setIndex(0);
    } catch (e) {
      setErr(errorText(e));
      reloadAll();
    } finally {
      setBusy(null);
    }
  };

  const handlePick = (questionId: string, optionId: string) => {
    if (!attempt || busy === 'submit' || submittingRef.current || serverExpired) return;
    if (isPastDeadline(attempt.expiresAt, clockOffsetRef.current)) return;
    const next = { ...answersRef.current, [questionId]: optionId };
    answersRef.current = next;
    dirtySaveRef.current = true;
    setAnswers(next);
    if (saveTimerRef.current) clearTimeout(saveTimerRef.current);
    saveTimerRef.current = setTimeout(() => {
      flushSave(attempt.id, answersRef.current, audioPlaysRef.current);
    }, 500);
  };

  const handleAudioPlayStarted = (questionId: string) => {
    if (!attempt || busy === 'submit' || submittingRef.current) return;
    const nextPlays = {
      ...audioPlaysRef.current,
      [questionId]: (audioPlaysRef.current[questionId] ?? 0) + 1,
    };
    audioPlaysRef.current = nextPlays;
    dirtySaveRef.current = true;
    setAudioPlays(nextPlays);
    flushSave(attempt.id, answersRef.current, nextPlays);
  };

  const goIndex = (nextIdx: number) => {
    if (!attempt || busy === 'submit' || submittingRef.current) return;
    if (nextIdx < 0 || nextIdx >= attempt.questions.length) return;
    if (dirtySaveRef.current && !serverExpired && !isPastDeadline(attempt.expiresAt, clockOffsetRef.current)) {
      flushSave(attempt.id, answersRef.current, audioPlaysRef.current);
    }
    setIndex(nextIdx);
  };

  const confirmSubmit = () => {
    if (!attempt || busy || submittingRef.current) return;
    const unanswered = attempt.questions.filter((q) => !answersRef.current[q.id]).length;
    const body =
      unanswered > 0
        ? `Танд хариулаагүй ${unanswered} асуулт байна. Илгээсэн тохиолдолд өөрчлөх боломжгүй.`
        : 'Таны хариултыг автоматаар дүгнэж тохирох түвшинг тогтооно.';
    confirmAction('Шалгалтаа илгээх үү?', body, 'Илгээх', 'Буцах', () => {
      void doSubmit(attempt.id, answersRef.current);
    });
  };

  const headerTitle = attempt ? attempt.title : infoQ.data?.title || 'Түвшин тогтоох шалгалт';
  const eligibleCourseId = meQ.data?.eligibility.eligibleCourseId ?? null;
  const eligibleLevelCode = meQ.data?.eligibility.eligibleLevelCode ?? null;
  const eligibleCourseTitle = meQ.data?.eligibility.eligibleCourseTitle ?? null;
  const hasOpenEnrollment = Boolean(
    meQ.data?.enrollments.some(
      (en) => en.enrollmentStatus === 'active' || en.enrollmentStatus === 'pending' || en.enrollmentStatus === 'paused',
    ),
  );
  const graduated = meQ.data?.eligibility.source === 'exam_passed' && !eligibleCourseId;
  const alreadyPlaced = Boolean(eligibleCourseId || hasOpenEnrollment || graduated);
  const latestResult = infoQ.data?.latestResult ?? null;
  const displayResult =
    result ??
    (alreadyPlaced && latestResult && (!eligibleCourseId || latestResult.placedCourseId === eligibleCourseId)
      ? latestResult
      : null);
  const isRefreshing = infoQ.refreshing || meQ.refreshing;

  /* ───────────── Result View ───────────── */
  if (displayResult) {
    const levelLabel = displayResult.placedLevelCode || displayResult.placedCourseTitle;
    return (
      <Screen
        onRefresh={reloadAll}
        refreshing={isRefreshing}
        header={<ScreenHeader title="Шалгалтын хариу" onBack={() => goBack('/training/register')} />}>
        <Card variant="soft" tint={palette.greenSoft} style={styles.resultCard}>
          <View style={styles.resultIcon}>
            <Icon icon={CheckCircle2} size={36} color={palette.greenText} />
          </View>
          <Text variant="h2" color={palette.greenText} style={{ textAlign: 'center' }}>
            Түвшин тогтоогдлоо!
          </Text>
          <Text variant="body" color={palette.greenText} style={{ textAlign: 'center' }}>
            Та {displayResult.score} / {displayResult.maxScore} оноо авлаа.
          </Text>
          <View style={styles.levelBadgeBox}>
            {displayResult.placedLevelCode && <Tag label={displayResult.placedLevelCode} tone="success" />}
            <Text variant="title" color="primary" style={{ textAlign: 'center' }}>
              {displayResult.placedCourseTitle}
            </Text>
          </View>
          <Text variant="caption" color="textMuted" style={{ textAlign: 'center' }}>
            {hasOpenEnrollment || graduated
              ? 'Та өөрийн сургалтын явц, ангийн мэдээллийг Хөтөлбөр хэсгээс харна уу.'
              : `Одоо ${levelLabel} түвшний нээлттэй ангиудаас өөрт тохирох хуваариа сонгож бүртгүүлээрэй.`}
          </Text>
          <Button
            label={hasOpenEnrollment || graduated ? 'Миний сургалт руу очих' : `${levelLabel} ангийн хуваарь сонгох`}
            iconLeft={Sparkles}
            onPress={() =>
              hasOpenEnrollment || graduated
                ? router.navigate('/choose')
                : openRegister(displayResult.placedCourseId)
            }
          />
        </Card>
      </Screen>
    );
  }

  /* ───────────── Active Quiz View ───────────── */
  if (attempt) {
    const total = attempt.questions.length;
    const safeIndex = total > 0 ? Math.max(0, Math.min(index, total - 1)) : 0;
    const q = attempt.questions[safeIndex];
    const answeredCount = attempt.questions.filter((it) => Boolean(answers[it.id])).length;
    const msLeft = attempt.expiresAt ? Date.parse(attempt.expiresAt) - (nowMs + clockOffsetMs) : null;
    const isExpired = serverExpired || (msLeft !== null && msLeft <= 0);
    const isUrgent = msLeft !== null && msLeft <= 120_000;

    if (!q) {
      return (
        <Screen header={<ScreenHeader title={headerTitle} onBack={() => goBack('/training/register')} />}>
          <Card style={{ gap: 10 }}>
            <Text variant="body" color="textMuted">
              Энэ шалгалтад асуулт олдсонгүй.
            </Text>
            <Button label="Буцах" variant="outline" size="sm" onPress={() => goBack('/training/register')} />
          </Card>
        </Screen>
      );
    }

    return (
      <Screen
        header={
          <ScreenHeader
            title={headerTitle}
            subtitle={`${safeIndex + 1} / ${total} · ${answeredCount} хариулсан`}
            onBack={() => goBack('/training/register')}
          />
        }>
        <View style={styles.quizTop}>
          <View style={{ flex: 1 }}>
            <ProgressBar value={total > 0 ? (safeIndex + 1) / total : 0} height={8} />
          </View>
          {msLeft !== null && (
            <View style={[styles.timerPill, isUrgent && styles.timerUrgent]}>
              <Icon icon={Clock} size={14} color={isUrgent ? palette.redDeep : palette.navy} />
              <Text variant="captionStrong" color={isUrgent ? palette.redDeep : 'primary'}>
                {fmtCountdown(msLeft)}
              </Text>
            </View>
          )}
        </View>

        <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.pillStrip}>
          {attempt.questions.map((item, i) => {
            const done = Boolean(answers[item.id]);
            const cur = i === safeIndex;
            return (
              <Pressable
                key={item.id}
                accessibilityRole="button"
                accessibilityLabel={`Асуулт ${i + 1}`}
                accessibilityState={{ selected: cur, disabled: busy === 'submit' }}
                disabled={busy === 'submit'}
                onPress={() => goIndex(i)}
                style={[styles.numPill, done && styles.numPillDone, cur && styles.numPillCurrent]}>
                <Text
                  variant="captionStrong"
                  color={cur ? palette.white : done ? palette.greenText : 'textMuted'}>
                  {i + 1}
                </Text>
              </Pressable>
            );
          })}
        </ScrollView>

        {saveFailed && (
          <View style={styles.saveWarnRow}>
            <Text variant="caption" color={palette.amberText} style={{ flex: 1 }}>
              Хариулт хадгалагдаагүй байна. Интернэт холболтоо шалгана уу.
            </Text>
            <Button
              label="Дахин хадгалах"
              variant="outline"
              size="xs"
              onPress={() => flushSave(attempt.id, answersRef.current, audioPlaysRef.current)}
            />
          </View>
        )}

        {err && <InfoBanner title="Анхаар" body={err} tint={palette.redSoft} fg={palette.redDeep} />}

        <Card style={styles.questionCard}>
          <View style={styles.qHead}>
            <Tag label={`Асуулт ${safeIndex + 1}`} tone="primary" size="sm" />
            <Tag label={`${q.points} оноо`} tone="neutral" size="sm" />
          </View>

          {q.passage ? (
            <View style={styles.passageBox}>
              <Text variant="body" color="text">
                {q.passage}
              </Text>
            </View>
          ) : null}

          {q.imageUrl ? (
            <Pressable
              accessibilityRole="button"
              accessibilityLabel={q.imageAlt || 'Зураг томруулах'}
              onPress={() => setZoomUri(q.imageUrl!)}
              style={styles.imageWrap}>
              <Image source={{ uri: q.imageUrl }} contentFit="contain" style={styles.qImage} />
              <View style={styles.zoomHint}>
                <Icon icon={Maximize2} size={13} color={palette.white} />
                <Text variant="small" color={palette.white}>
                  Томруулах
                </Text>
              </View>
            </Pressable>
          ) : null}

          {q.audioUrl ? (
            <AudioQuestionPlayer
              key={q.id}
              uri={q.audioUrl}
              maxPlays={q.maxAudioPlays}
              playsUsed={audioPlays[q.id] ?? 0}
              onPlayStarted={() => handleAudioPlayStarted(q.id)}
            />
          ) : null}

          {q.prompt ? (
            <Text variant="h3" color="primary">
              {q.prompt}
            </Text>
          ) : null}

          <View accessibilityRole="radiogroup" style={styles.optionsList}>
            {q.options.map((opt, oi) => {
              const selected = answers[q.id] === opt.id;
              return (
                <Pressable
                  key={opt.id}
                  accessibilityRole="radio"
                  accessibilityState={{ checked: selected, disabled: isExpired || busy === 'submit' }}
                  disabled={isExpired || busy === 'submit'}
                  onPress={() => handlePick(q.id, opt.id)}
                  style={({ pressed }) => [
                    styles.optionCard,
                    selected && styles.optionCardSelected,
                    pressed && !isExpired && { opacity: 0.88 },
                  ]}>
                  <View style={[styles.radioDot, selected && styles.radioDotSelected]}>
                    {selected && <View style={styles.radioInner} />}
                  </View>
                  <View style={{ flex: 1, gap: 6 }}>
                    {opt.imageUrl ? (
                      <View style={styles.optImageWrap}>
                        <Image source={{ uri: opt.imageUrl }} contentFit="contain" style={styles.optImage} />
                        <Pressable
                          accessibilityRole="button"
                          accessibilityLabel="Зураг томруулах"
                          hitSlop={8}
                          onPress={(e) => {
                            e.stopPropagation();
                            setZoomUri(opt.imageUrl!);
                          }}
                          style={styles.optZoomBtn}>
                          <Icon icon={Maximize2} size={13} color={palette.white} />
                        </Pressable>
                      </View>
                    ) : null}
                    <Text variant={selected ? 'bodyBold' : 'body'} color={selected ? 'primary' : 'text'}>
                      {opt.text || `${oi + 1}`}
                    </Text>
                  </View>
                </Pressable>
              );
            })}
          </View>
        </Card>

        <View style={styles.navRow}>
          <Button
            label="Өмнөх"
            iconLeft={ChevronLeft}
            variant="outline"
            size="sm"
            disabled={safeIndex === 0 || busy === 'submit'}
            onPress={() => goIndex(safeIndex - 1)}
            style={{ flex: 1 }}
          />
          {safeIndex < total - 1 ? (
            <Button
              label="Дараах"
              iconRight={ChevronRight}
              size="sm"
              disabled={busy === 'submit'}
              onPress={() => goIndex(safeIndex + 1)}
              style={{ flex: 1 }}
            />
          ) : (
            <Button
              label="Шалгалт илгээх"
              size="sm"
              loading={busy === 'submit'}
              disabled={busy === 'submit'}
              onPress={confirmSubmit}
              style={{ flex: 1 }}
            />
          )}
        </View>

        {isExpired ? (
          <Button
            label="Хугацаа дууссан · Шалгалт илгээх"
            size="sm"
            loading={busy === 'submit'}
            disabled={busy === 'submit'}
            onPress={() => void doSubmit(attempt.id, answersRef.current)}
          />
        ) : safeIndex < total - 1 && answeredCount === total ? (
          <Button
            label="Бүх асуултад хариулсан · Илгээх"
            variant="outline"
            size="sm"
            loading={busy === 'submit'}
            onPress={confirmSubmit}
          />
        ) : null}

        <Modal visible={Boolean(zoomUri)} transparent animationType="fade" onRequestClose={() => setZoomUri(null)}>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel="Зураг хаах"
            onPress={() => setZoomUri(null)}
            style={styles.zoomOverlay}>
            <Pressable
              accessibilityRole="button"
              accessibilityLabel="Хаах"
              onPress={() => setZoomUri(null)}
              style={[styles.zoomClose, { top: Math.max(insets.top, 16) + 12 }]}>
              <Icon icon={X} size={22} color={palette.white} />
            </Pressable>
            {zoomUri && <Image source={{ uri: zoomUri }} contentFit="contain" style={styles.zoomImg} />}
          </Pressable>
        </Modal>
      </Screen>
    );
  }

  /* ───────────── Initial Loading View ───────────── */
  if ((infoQ.loading && !infoQ.data) || (meQ.loading && !meQ.data)) {
    return (
      <Screen
        onRefresh={reloadAll}
        refreshing={isRefreshing}
        header={<ScreenHeader title={headerTitle} onBack={() => goBack('/training/register')} />}>
        <View style={styles.center}>
          <ActivityIndicator color={palette.navy} />
        </View>
      </Screen>
    );
  }

  /* ───────────── Already Placed View ───────────── */
  if (alreadyPlaced) {
    const levelLabel = eligibleLevelCode || eligibleCourseTitle || '';
    return (
      <Screen
        onRefresh={reloadAll}
        refreshing={isRefreshing}
        header={<ScreenHeader title={headerTitle} onBack={() => goBack('/training/register')} />}>
        <Card variant="soft" tint={palette.greenSoft} style={styles.resultCard}>
          <View style={styles.resultIcon}>
            <Icon icon={CheckCircle2} size={36} color={palette.greenText} />
          </View>
          <Text variant="h2" color={palette.greenText} style={{ textAlign: 'center' }}>
            Таны түвшин тогтоогдсон байна
          </Text>
          {eligibleCourseId ? (
            <View style={styles.levelBadgeBox}>
              {eligibleLevelCode && <Tag label={eligibleLevelCode} tone="success" />}
              <Text variant="title" color="primary" style={{ textAlign: 'center' }}>
                {eligibleCourseTitle || eligibleLevelCode}
              </Text>
            </View>
          ) : null}
          <Text variant="caption" color="textMuted" style={{ textAlign: 'center' }}>
            {graduated
              ? 'Та хөтөлбөрийн бүх түвшинг амжилттай дүүргэсэн байна.'
              : hasOpenEnrollment
                ? 'Та аль хэдийн ангид бүртгэгдсэн тул Хөтөлбөр хэсгээс мэдээллээ харна уу.'
                : `Одоо ${levelLabel} түвшний нээлттэй ангиудаас өөрт тохирох хуваариа сонгож бүртгүүлээрэй.`}
          </Text>
          <Button
            label={
              hasOpenEnrollment || graduated
                ? 'Миний сургалт руу очих'
                : levelLabel
                  ? `${levelLabel} ангийн хуваарь сонгох`
                  : 'Ангийн хуваарь сонгох'
            }
            iconLeft={Sparkles}
            onPress={() =>
              hasOpenEnrollment || graduated
                ? router.navigate('/choose')
                : openRegister(eligibleCourseId ?? undefined)
            }
          />
        </Card>
      </Screen>
    );
  }

  /* ───────────── Intro View ───────────── */
  const info = infoQ.data;
  return (
    <Screen
      onRefresh={reloadAll}
      refreshing={isRefreshing}
      header={<ScreenHeader title={headerTitle} onBack={() => goBack('/training/register')} />}>
      {infoQ.error && !info ? (
        <Card style={{ gap: 10 }}>
          <Text variant="body" color={palette.redDeep}>
            {infoQ.error}
          </Text>
          <Button label="Дахин ачаалах" variant="outline" size="sm" onPress={reloadAll} />
        </Card>
      ) : meQ.error && !meQ.data ? (
        <Card style={{ gap: 10 }}>
          <Text variant="body" color={palette.redDeep}>
            {meQ.error}
          </Text>
          <Button label="Дахин ачаалах" variant="outline" size="sm" onPress={reloadAll} />
        </Card>
      ) : info && !info.available && !info.activeAttemptId && !info.expiredAttempt && !info.retakeBlocked ? (
        <InfoBanner
          title="Шалгалт одоогоор хаалттай"
          body="Түвшин тогтоох шалгалт түр идэвхгүй байна. Зөвлөхтэй холбогдоно уу эсвэл анхан шатнаас эхлэх сонголтыг ашиглаарай."
          tint={palette.amberSoft}
          fg={palette.amberText}
        />
      ) : info ? (
        <Card style={styles.introCard}>
          <Text variant="h2" color="primary">
            {info.title || 'Солонгос хэлний түвшин тогтоох тест'}
          </Text>
          {info.description ? (
            <Text variant="body" color="textMuted">
              {info.description}
            </Text>
          ) : null}

          <View style={styles.metaList}>
            <Tag label={`${info.questionCount} асуулт`} tone="info" />
            <Tag
              label={info.timeLimitMinutes ? `${info.timeLimitMinutes} минут` : 'Хугацаагүй'}
              tone="neutral"
            />
          </View>

          <InfoBanner
            icon={Clock}
            title="Шалгалтын дүрэм"
            body="Энэ шалгалтыг нэг удаа өгнө. Эхлүүлсний дараа хугацаа зогсохгүй бөгөөд илгээсний дараа түвшинг зөвхөн сургалтын менежер өөрчилж чадна. Таны хариултууд автоматаар хадгалагдана."
            tint={palette.blueSoft}
            fg={palette.navy}
          />

          {info.hasAudio && (
            <InfoBanner
              icon={Headphones}
              title="Сонсголын даалгавар"
              body="Чихэвч зүүх эсвэл утасныхаа дууг нээж бэлдээрэй. Зарим бичлэг тоглуулах тооны хязгаартай байж болно."
              tint={palette.blueSoft}
              fg={palette.navy}
            />
          )}

          {info.retakeBlocked ? (
            <InfoBanner
              title="Дахин шалгалт өгөх эрх дууссан"
              body="Өмнөх оролдлогууд хугацаандаа илгээгдээгүй байна. Сургалтын менежертэй холбогдож дахин өгөх эрх нээлгэнэ үү."
              tint={palette.amberSoft}
              fg={palette.amberText}
            />
          ) : info.expiredAttempt?.canRetake ? (
            <InfoBanner
              title="Өмнөх оролдлогын хугацаа дууссан"
              body={
                info.expiredAttempt.answeredCount > 0
                  ? `Өмнөх оролдлогоос ${info.expiredAttempt.answeredCount}/${info.expiredAttempt.questionCount} хариулт хадгалагдсан байна. Та нэг удаа дахин өгөх эсвэл хадгалагдсан хариултаараа дүгнүүлэх боломжтой.`
                  : 'Өмнөх оролдлогод хадгалагдсан хариулт байхгүй тул түвшин тогтоогдоогүй. Та нэг удаа дахин өгөх боломжтой.'
              }
              tint={palette.amberSoft}
              fg={palette.amberText}
            />
          ) : null}

          {err && <InfoBanner title="Анхаар" body={err} tint={palette.redSoft} fg={palette.redDeep} />}

          {!info.retakeBlocked && (info.available || info.activeAttemptId) && (
            <Button
              label={
                info.activeAttemptId
                  ? 'Шалгалт үргэлжлүүлэх'
                  : info.expiredAttempt?.canRetake
                    ? 'Дахин шалгалт өгөх (1 удаа)'
                    : 'Шалгалт эхлүүлэх'
              }
              loading={busy === 'start'}
              disabled={busy !== null}
              onPress={() => void handleStart()}
            />
          )}

          {info.expiredAttempt && info.expiredAttempt.answeredCount > 0 && (
            <Button
              label={`Хадгалагдсан ${info.expiredAttempt.answeredCount} хариултаар дүгнүүлэх`}
              variant="outline"
              size="sm"
              loading={busy === 'submit'}
              disabled={busy !== null}
              onPress={() => {
                const expId = info.expiredAttempt!.attemptId;
                confirmAction(
                  'Хадгалагдсан хариултаар дүгнүүлэх үү?',
                  `${info.expiredAttempt!.answeredCount}/${info.expiredAttempt!.questionCount} хариултаар таны түвшинг тогтооно. Илгээсний дараа өөрчлөх боломжгүй.`,
                  'Дүгнүүлэх',
                  'Буцах',
                  () => void doSubmit(expId, {}),
                );
              }}
            />
          )}
        </Card>
      ) : null}
    </Screen>
  );
}

export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';

const styles = StyleSheet.create({
  center: { paddingVertical: 48, alignItems: 'center' },
  introCard: { gap: 14 },
  metaList: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  quizTop: { flexDirection: 'row', alignItems: 'center', gap: 10 },
  timerPill: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
    paddingHorizontal: 10,
    paddingVertical: 5,
    borderRadius: radius.pill,
    backgroundColor: palette.blueSoft,
  },
  timerUrgent: {
    backgroundColor: palette.redSoft,
  },
  saveWarnRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
    paddingHorizontal: 12,
    paddingVertical: 8,
    borderRadius: radius.md,
    backgroundColor: palette.amberSoft,
  },
  pillStrip: {
    gap: 6,
    paddingVertical: 2,
  },
  numPill: {
    minWidth: 34,
    height: 34,
    borderRadius: 17,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: palette.ground,
    borderWidth: 1,
    borderColor: colors.divider,
    paddingHorizontal: 8,
  },
  numPillDone: {
    backgroundColor: palette.greenSoft,
    borderColor: palette.forest,
  },
  numPillCurrent: {
    backgroundColor: palette.navy,
    borderColor: palette.navy,
  },
  questionCard: { gap: 14 },
  qHead: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' },
  passageBox: {
    padding: 12,
    borderRadius: radius.md,
    backgroundColor: palette.ground,
    borderLeftWidth: 3,
    borderLeftColor: palette.navy,
  },
  imageWrap: {
    position: 'relative',
    borderRadius: radius.md,
    overflow: 'hidden',
    backgroundColor: palette.ground,
  },
  qImage: {
    width: '100%',
    height: 200,
  },
  zoomHint: {
    position: 'absolute',
    right: 8,
    bottom: 8,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4,
    paddingHorizontal: 8,
    paddingVertical: 4,
    borderRadius: radius.pill,
    backgroundColor: 'rgba(6, 40, 75, 0.72)',
  },
  optionsList: { gap: 10 },
  optionCard: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    padding: 12,
    borderRadius: radius.lg,
    borderWidth: 1.5,
    borderColor: colors.borderStrong,
    backgroundColor: palette.white,
  },
  optionCardSelected: {
    borderColor: palette.navy,
    backgroundColor: palette.blueSoft,
  },
  radioDot: {
    width: 22,
    height: 22,
    borderRadius: 11,
    borderWidth: 2,
    borderColor: colors.borderStrong,
    alignItems: 'center',
    justifyContent: 'center',
  },
  radioDotSelected: {
    borderColor: palette.navy,
  },
  radioInner: {
    width: 10,
    height: 10,
    borderRadius: 5,
    backgroundColor: palette.navy,
  },
  optImageWrap: {
    position: 'relative',
  },
  optImage: {
    width: '100%',
    height: 120,
    borderRadius: radius.sm,
    backgroundColor: palette.ground,
  },
  optZoomBtn: {
    position: 'absolute',
    right: 6,
    bottom: 6,
    width: 28,
    height: 28,
    borderRadius: 14,
    backgroundColor: 'rgba(6, 40, 75, 0.72)',
    alignItems: 'center',
    justifyContent: 'center',
  },
  navRow: {
    flexDirection: 'row',
    gap: 10,
  },
  resultCard: {
    alignItems: 'stretch',
    gap: 14,
    paddingVertical: 24,
  },
  resultIcon: {
    alignItems: 'center',
  },
  levelBadgeBox: {
    alignItems: 'center',
    gap: 6,
    padding: 14,
    borderRadius: radius.lg,
    backgroundColor: palette.white,
  },
  zoomOverlay: {
    flex: 1,
    backgroundColor: 'rgba(0,0,0,0.92)',
    justifyContent: 'center',
    alignItems: 'center',
    padding: 16,
  },
  zoomClose: {
    position: 'absolute',
    top: 52,
    right: 20,
    width: 40,
    height: 40,
    borderRadius: 20,
    backgroundColor: 'rgba(255,255,255,0.2)',
    alignItems: 'center',
    justifyContent: 'center',
    zIndex: 10,
  },
  zoomImg: {
    width: '100%',
    height: '80%',
  },
});
