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

export function useTrainingAttendance(
  status: AttendanceStatusFilter,
  basePath: string | null = '/v1/training/me/attendance',
) {
  const [entry, setEntry] = useState<{ url: string; res: TrainingAttendanceHistory } | null>(null);
  const [errState, setErrState] = useState<{ url: string; message: string } | null>(null);
  const [loadingMore, setLoadingMore] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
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
    const gen = ++genRef.current;
    if (!activeUrl) return;
    api<TrainingAttendanceHistory>(activeUrl)
      .then((res) => {
        if (gen !== genRef.current) return;
        setEntry({ url: activeUrl, res });
        setErrState(null);
      })
      .catch((e) => {
        if (gen !== genRef.current) return;
        setErrState({ url: activeUrl, message: errorText(e) });
      })
      .finally(() => {
        if (gen === genRef.current) {
          setLoadingMore(false);
          setRefreshing(false);
        }
      });
  }, [activeUrl]);

  const refresh = useCallback(() => {
    if (!activeUrl) return;
    const gen = ++genRef.current;
    setRefreshing(true);
    setLoadingMore(false);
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
          setRefreshing(false);
        }
      });
  }, [activeUrl]);

  const data = activeUrl && entry?.url === activeUrl ? entry.res : null;
  const error = activeUrl && errState?.url === activeUrl ? errState.message : null;
  const loading = Boolean(activeUrl) && !data && !error;

  const nextCursor = data?.nextCursor;
  const loadMore = useCallback(() => {
    const url = nextCursor ? buildUrl(nextCursor) : null;
    if (!url || !activeUrl || loadingMore) return;
    const gen = genRef.current;
    setLoadingMore(true);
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
        if (gen === genRef.current) setLoadingMore(false);
      });
  }, [activeUrl, buildUrl, nextCursor, loadingMore]);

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
