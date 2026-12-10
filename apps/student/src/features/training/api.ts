import type {
  EnrolledClass,
  PlacementAssessment,
  TrainingAttendanceHistory,
  TrainingCourse,
  TrainingCourseDetail,
  TrainingMe,
  TrainingScheduleType,
} from '@eduline/api';
import { useCallback, useEffect, useRef, useState } from 'react';

import { api, ApiError } from '@/lib/api';

export type AttendanceStatusFilter = '' | 'present' | 'absent' | 'late' | 'excused';
export type AssessmentFormat = PlacementAssessment['format'];

export function errorText(e: unknown): string {
  if (e instanceof ApiError) {
    switch (e.code) {
      case 'profile_required':
        return 'Эхлээд хувийн мэдээллээ бөглөнө үү.';
      case 'student_not_active':
        return 'Одоогийн сургалтын төлөвөөр шинэ ангид бүртгүүлэх боломжгүй.';
      case 'assessment_required':
        return 'Эхлээд түвшин тогтоох шалгалт өгч түвшнээ баталгаажуулна уу.';
      case 'level_not_eligible':
        return 'Та одоогоор зөвхөн өөрийн зөвшөөрөгдсөн түвшний ангид бүртгүүлэх боломжтой.';
      case 'active_enrollment_exists':
        return 'Танд идэвхтэй эсвэл хүлээгдэж буй ангийн бүртгэл аль хэдийн байна.';
      case 'assessment_already_open':
        return 'Танд хүлээгдэж буй түвшин тогтоох шалгалтын хүсэлт аль хэдийн байна.';
      case 'already_enrolled':
        return 'Та энэ ангид аль хэдийн бүртгүүлсэн байна.';
      case 'class_full':
        return 'Энэ ангийн суудал дүүрсэн байна.';
      case 'class_not_open':
        return 'Энэ ангийн элсэлт хаагдсан байна.';
      case 'cannot_cancel':
        return 'Зөвхөн хүлээгдэж буй хүсэлтийг цуцлах боломжтой.';
      default:
        return e.message || 'Хүсэлт амжилтгүй боллоо.';
    }
  }
  return 'Сервертэй холбогдож чадсангүй. Дахин оролдоно уу.';
}

function useApiResource<T>(path: string | null, externalTick = 0) {
  const [entry, setEntry] = useState<{ path: string; data: T } | null>(null);
  const [loadedPath, setLoadedPath] = useState<string | null>(null);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [tick, setTick] = useState(0);

  useEffect(() => {
    if (!path) return;
    let active = true;
    api<T>(path)
      .then((res) => {
        if (!active) return;
        setEntry({ path, data: res });
        setLoadedPath(path);
        setError(null);
      })
      .catch((e) => {
        if (!active) return;
        setError(errorText(e));
        setLoadedPath(path);
      })
      .finally(() => {
        if (active) setRefreshing(false);
      });
    return () => {
      active = false;
    };
  }, [path, tick, externalTick]);

  const reload = useCallback(() => {
    setTick((t) => t + 1);
  }, []);

  const refresh = useCallback(() => {
    setRefreshing(true);
    setTick((t) => t + 1);
  }, []);

  const data = path && entry?.path === path ? entry.data : null;
  const loading = Boolean(path && loadedPath !== path);
  return { data, loading, refreshing, error, reload, refresh };
}

export function useTrainingMe(enabled = true) {
  return useApiResource<TrainingMe>(enabled ? '/v1/training/me' : null);
}

export function useTrainingCourses(externalTick = 0) {
  const { data, loading, error, reload } = useApiResource<{ items: TrainingCourse[] }>(
    '/v1/training/courses',
    externalTick,
  );
  return { courses: data?.items ?? [], loading, error, reload };
}

export function useTrainingScheduleTypes(externalTick = 0) {
  const { data, loading, error, reload } = useApiResource<{ items: TrainingScheduleType[] }>(
    '/v1/training/schedule-types',
    externalTick,
  );
  return { scheduleTypes: data?.items ?? [], loading, error, reload };
}

export function useTrainingCourse(courseId: string | null, externalTick = 0) {
  const { data, loading, error, reload } = useApiResource<TrainingCourseDetail>(
    courseId ? `/v1/training/courses/${courseId}` : null,
    externalTick,
  );
  return { detail: data, loading, error, reload };
}

export function useTrainingAttendance(status: AttendanceStatusFilter) {
  const [data, setData] = useState<TrainingAttendanceHistory | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadingMore, setLoadingMore] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const genRef = useRef(0);

  const buildUrl = useCallback(
    (cursor?: string) => {
      const params = new URLSearchParams({ limit: '20' });
      if (status) params.set('status', status);
      if (cursor) params.set('cursor', cursor);
      return `/v1/training/me/attendance?${params.toString()}`;
    },
    [status],
  );

  useEffect(() => {
    const gen = ++genRef.current;
    api<TrainingAttendanceHistory>(buildUrl())
      .then((res) => {
        if (gen !== genRef.current) return;
        setData(res);
        setError(null);
      })
      .catch((e) => {
        if (gen !== genRef.current) return;
        setError(errorText(e));
      })
      .finally(() => {
        if (gen === genRef.current) {
          setLoading(false);
          setLoadingMore(false);
        }
      });
  }, [buildUrl]);

  const refresh = useCallback(() => {
    const gen = ++genRef.current;
    setRefreshing(true);
    setLoadingMore(false);
    setError(null);
    api<TrainingAttendanceHistory>(buildUrl())
      .then((res) => {
        if (gen !== genRef.current) return;
        setData(res);
      })
      .catch((e) => {
        if (gen !== genRef.current) return;
        setError(errorText(e));
      })
      .finally(() => {
        if (gen === genRef.current) {
          setLoading(false);
          setRefreshing(false);
        }
      });
  }, [buildUrl]);

  const nextCursor = data?.nextCursor;
  const loadMore = useCallback(() => {
    if (!nextCursor || loadingMore) return;
    const gen = genRef.current;
    setLoadingMore(true);
    setError(null);
    api<TrainingAttendanceHistory>(buildUrl(nextCursor))
      .then((res) => {
        if (gen !== genRef.current) return;
        setData((prev) => (prev ? { ...res, items: [...prev.items, ...res.items] } : res));
      })
      .catch((e) => {
        if (gen !== genRef.current) return;
        setError(errorText(e));
      })
      .finally(() => {
        if (gen === genRef.current) setLoadingMore(false);
      });
  }, [buildUrl, nextCursor, loadingMore]);

  return { data, loading, loadingMore, refreshing, error, refresh, loadMore };
}

export function requestPlacementAssessment(format: AssessmentFormat, note?: string): Promise<PlacementAssessment> {
  return api<PlacementAssessment>('/v1/training/assessments', {
    method: 'POST',
    body: note?.trim() ? { format, note: note.trim() } : { format },
  });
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

/* ───────────── Local timezone formatting (UTC -> device timezone) ───────────── */

export function formatSessionDate(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric', weekday: 'short' }).format(d);
}

export function formatDateTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return new Intl.DateTimeFormat(undefined, {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  }).format(d);
}

export function formatSessionTimeRange(startsAt: string, endsAt: string): string {
  const s = new Date(startsAt);
  const e = new Date(endsAt);
  if (Number.isNaN(s.getTime()) || Number.isNaN(e.getTime())) return '';
  const fmt = new Intl.DateTimeFormat(undefined, { hour: '2-digit', minute: '2-digit', hour12: false });
  return `${fmt.format(s)}–${fmt.format(e)}`;
}

export function localTimezoneLabel(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || 'Local';
  } catch {
    return 'Local';
  }
}
