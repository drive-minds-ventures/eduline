// Pure helpers shared by the /training screens (tested directly in test/training.test.ts).
import type { AttendanceMark } from '../../shared/appapi';
import type { Lang } from '../i18n';

export type AttendanceDraft = Record<string, { mark: AttendanceMark; reason: string }>;

/** Strict integer parser for optional numeric form inputs: empty string = valid null, invalid/decimal/out-of-bounds = false. */
export function parseOptionalInt(raw: string, min: number, max = Number.MAX_SAFE_INTEGER): { ok: true; value: number | null } | { ok: false } {
  const s = raw.trim();
  if (!s) return { ok: true, value: null };
  const n = Number(s);
  if (!Number.isInteger(n) || n < min || n > max) return { ok: false };
  return { ok: true, value: n };
}

/** Build the PUT /sessions/{id}/attendance marks payload, always stripping reason when mark is 'present'. */
export function buildAttendanceMarksPayload(draft: AttendanceDraft) {
  return Object.entries(draft).map(([accountId, x]) => ({
    accountId,
    mark: x.mark,
    reason: x.mark === 'present' ? null : x.reason || null,
  }));
}

/** Merge days/time/location edits into a class schedule object while preserving unknown keys. */
export function mergeClassSchedule(
  prev: Record<string, unknown> | undefined,
  fields: { days: string; time: string; location: string },
): Record<string, unknown> {
  const next: Record<string, unknown> = { ...(prev || {}) };
  for (const [k, v] of Object.entries(fields)) {
    const trimmed = v.trim();
    if (trimmed) next[k] = trimmed;
    else delete next[k];
  }
  return next;
}

/** Validate recurring session generation inputs (mirrors backend adminGenerateClassSessions). */
export function validateGenerateSessions(input: {
  startDate: string;
  weekdays: number[];
  startTime: string;
  endTime: string;
  count: string;
}): boolean {
  const n = Number(input.count);
  return Boolean(
    input.startDate
    && input.weekdays.length > 0
    && input.startTime
    && input.endTime
    && input.endTime > input.startTime
    && Number.isInteger(n)
    && n >= 1
    && n <= 60,
  );
}

export function localeFor(lang: Lang): string {
  return lang === 'ko' ? 'ko-KR' : lang === 'en' ? 'en-GB' : 'mn-MN';
}
