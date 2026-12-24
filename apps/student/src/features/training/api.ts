import type {
  BeginnerPlacementResult,
  EnrolledClass,
  PlacementTestAttempt,
  PlacementTestResult,
  PlacementTestStudentInfo,
  TrainingAttendanceHistory,
  TrainingCourse,
  TrainingCourseDetail,
  TrainingMe,
  TrainingScheduleType,
} from '@eduline/api';
import { useCallback, useEffect, useRef, useState } from 'react';

import { api, ApiError } from '@/lib/api';
import { useGet } from '@/lib/useGet';

import { mapTrainingErrorCode } from './logic';

export type AttendanceStatusFilter = '' | 'present' | 'absent' | 'late' | 'excused';

export function errorText(e: unknown): string {
  if (e instanceof ApiError) return mapTrainingErrorCode(e.code);
  return 'Сервертэй холбогдож чадсангүй. Дахин оролдоно уу.';
}

export function useTrainingMe(enabled = true) {
  const res = useGet<TrainingMe>(enabled ? '/v1/training/me' : null, { formatError: errorText });
  return { ...res, refresh: res.reload };
}

export function useTrainingCourses(externalTick = 0, enabled = true) {
  const { data, loading, refreshing, error, reload } = useGet<{ items: TrainingCourse[] }>(
    enabled ? '/v1/training/courses' : null,
    { externalTick, formatError: errorText },
  );
  return { courses: data?.items ?? [], loading, refreshing, error, reload };
}

export function useTrainingScheduleTypes(externalTick = 0) {
  const { data, loading, refreshing, error, reload } = useGet<{ items: TrainingScheduleType[] }>(
    '/v1/training/schedule-types',
    { externalTick, formatError: errorText },
  );
  return { scheduleTypes: data?.items ?? [], loading, refreshing, error, reload };
}

export function useTrainingCourse(courseId: string | null, externalTick = 0) {
  const { data, loading, refreshing, error, reload } = useGet<TrainingCourseDetail>(
    courseId ? `/v1/training/courses/${courseId}` : null,
    { externalTick, formatError: errorText },
  );
  return { detail: data, loading, refreshing, error, reload };
}

export function useTrainingAttendance(
  status: AttendanceStatusFilter,
  basePath: string | null = '/v1/training/me/attendance',
) {
  const [entry, setEntry] = useState<{ url: string; res: TrainingAttendanceHistory } | null>(null);
  const [errState, setErrState] = useState<{ url: string; message: string } | null>(null);
  const [loadingMoreUrl, setLoadingMoreUrl] = useState<string | null>(null);
  const [refreshingUrl, setRefreshingUrl] = useState<string | null>(null);
  const genRef = useRef(0);

  const buildUrl = useCallback(
    (cursor?: string) => {
      if (!basePath) return null;
      const params = new URLSearchParams({ limit: '20' });
      if (status) params.set('status', status);
      if (cursor) params.set('cursor', cursor);
      return `${basePath}?${params.toString()}`;
    },
    [basePath, status],
  );

  const activeUrl = buildUrl();

  useEffect(() => {
    const ref = genRef;
    const gen = ++ref.current;
    if (!activeUrl) {
      return () => {
        ref.current++;
      };
    }
    api<TrainingAttendanceHistory>(activeUrl)
      .then((res) => {
        if (gen !== ref.current) return;
        setEntry({ url: activeUrl, res });
        setErrState(null);
      })
      .catch((e) => {
        if (gen !== ref.current) return;
        setErrState({ url: activeUrl, message: errorText(e) });
      })
      .finally(() => {
        if (gen === ref.current) {
          setLoadingMoreUrl((u) => (u === activeUrl ? null : u));
          setRefreshingUrl((u) => (u === activeUrl ? null : u));
        }
      });
    return () => {
      ref.current++;
    };
  }, [activeUrl]);

  const refresh = useCallback(() => {
    if (!activeUrl) return;
    const gen = ++genRef.current;
    setRefreshingUrl(activeUrl);
    setLoadingMoreUrl(null);
    setErrState(null);
    api<TrainingAttendanceHistory>(activeUrl)
      .then((res) => {
        if (gen !== genRef.current) return;
        setEntry({ url: activeUrl, res });
      })
      .catch((e) => {
        if (gen !== genRef.current) return;
        setErrState({ url: activeUrl, message: errorText(e) });
      })
      .finally(() => {
        if (gen === genRef.current) {
          setRefreshingUrl((u) => (u === activeUrl ? null : u));
        }
      });
  }, [activeUrl]);

  const data = activeUrl && entry?.url === activeUrl ? entry.res : null;
  const error = activeUrl && errState?.url === activeUrl ? errState.message : null;
  const loading = Boolean(activeUrl) && !data && !error;
  const loadingMore = Boolean(activeUrl) && loadingMoreUrl === activeUrl;
  const refreshing = Boolean(activeUrl) && refreshingUrl === activeUrl;

  const nextCursor = data?.nextCursor;
  const loadMore = useCallback(() => {
    const url = nextCursor ? buildUrl(nextCursor) : null;
    if (!url || !activeUrl || loadingMore) return;
    const gen = genRef.current;
    setLoadingMoreUrl(activeUrl);
    setErrState(null);
    api<TrainingAttendanceHistory>(url)
      .then((res) => {
        if (gen !== genRef.current) return;
        setEntry((prev) =>
          prev && prev.url === activeUrl
            ? { url: activeUrl, res: { ...res, items: [...prev.res.items, ...res.items] } }
            : { url: activeUrl, res },
        );
      })
      .catch((e) => {
        if (gen !== genRef.current) return;
        setErrState({ url: activeUrl, message: errorText(e) });
      })
      .finally(() => {
        if (gen === genRef.current) setLoadingMoreUrl((u) => (u === activeUrl ? null : u));
      });
  }, [activeUrl, buildUrl, nextCursor, loadingMore]);

  return { data, loading, loadingMore, refreshing, error, refresh, loadMore };
}

export function cancelPlacementAssessment(assessmentId: string): Promise<void> {
  return api<void>(`/v1/training/assessments/${assessmentId}`, { method: 'DELETE' });
}

export function enrollInClass(classId: string, note?: string): Promise<EnrolledClass> {
  return api<EnrolledClass>(`/v1/training/classes/${classId}/enroll`, {
    method: 'POST',
    body: note?.trim() ? { note: note.trim() } : {},
  });
}

export function cancelClassEnrollment(classId: string): Promise<void> {
  return api<void>(`/v1/training/classes/${classId}/enroll`, { method: 'DELETE' });
}

export function usePlacementTest(externalTick = 0, enabled = true) {
  return useGet<PlacementTestStudentInfo>(enabled ? '/v1/training/placement-test' : null, {
    externalTick,
    formatError: errorText,
  });
}

export function startPlacementTestAttempt(): Promise<PlacementTestAttempt> {
  return api<PlacementTestAttempt>('/v1/training/placement-test/attempts', { method: 'POST' });
}

export function savePlacementTestAnswers(
  attemptId: string,
  answers: Record<string, string>,
  audioPlays?: Record<string, number>,
): Promise<{ savedCount: number; audioPlays?: Record<string, number> }> {
  return api<{ savedCount: number; audioPlays?: Record<string, number> }>(
    `/v1/training/placement-test/attempts/${attemptId}/answers`,
    {
      method: 'PATCH',
      body: audioPlays ? { answers, audioPlays } : { answers },
    },
  );
}

export function submitPlacementTestAttempt(
  attemptId: string,
  answers: Record<string, string>,
): Promise<PlacementTestResult> {
  return api<PlacementTestResult>(`/v1/training/placement-test/attempts/${attemptId}/submit`, {
    method: 'POST',
    body: { answers },
  });
}

export function selectBeginnerPlacement(): Promise<BeginnerPlacementResult> {
  return api<BeginnerPlacementResult>('/v1/training/placement-test/beginner', { method: 'POST' });
}

export { formatDateTime, formatSessionDate, formatSessionTimeRange, timeZoneNote } from './logic';
