import type { TrainingMe } from '@eduline/api';

/** Validates an 8-character guardian invite code (ignoring spaces/hyphens). Returns error string or null. */
export function validateInviteCode(raw: string): string | null {
  const clean = raw.replace(/[\s-]/g, '');
  if (clean.length !== 8) {
    return '8 оронтой урилгын кодыг зөв оруулна уу (жишээ: ABCD-EFGH).';
  }
  return null;
}

export function mapTrainingErrorCode(code: string): string {
  switch (code) {
    case 'profile_required':
      return 'Эхлээд хувийн мэдээллээ бөглөнө үү.';
    case 'student_not_active':
      return 'Одоогийн сургалтын төлөвөөр шинэ ангид бүртгүүлэх боломжгүй.';
    case 'assessment_required':
      return 'Эхлээд түвшин тогтоох шалгалт өгч түвшнээ баталгаажуулна уу.';
    case 'level_not_eligible':
      return 'Та одоогоор зөвхөн өөрийн зөвшөөрөгдсөн түвшний ангид бүртгүүлэх боломжтой.';
    case 'active_enrollment_exists':
      return 'Танд идэвхтэй, хүлээгдэж буй эсвэл түр зогссон ангийн бүртгэл аль хэдийн байна.';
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
    case 'course_inactive':
      return 'Энэ түвшний сургалт одоогоор явагдахгүй байна.';
    case 'already_placed':
      return 'Таны түвшин аль хэдийн тогтоогдсон байна.';
    case 'test_unavailable':
      return 'Түвшин тогтоох шалгалт одоогоор идэвхгүй байна. Зөвлөхтэй холбогдоно уу.';
    case 'attempt_expired':
      return 'Шалгалтын хугацаа дууссан байна.';
    case 'attempt_expired_empty':
      return 'Шалгалтын хугацаа дууссан бөгөөд хадгалагдсан хариулт алга. Дахин шалгалт өгнө үү.';
    case 'retake_limit_reached':
      return 'Дахин шалгалт өгөх эрх дууссан байна. Сургалтын менежертэй холбогдоно уу.';
    case 'attempt_closed':
      return 'Энэ шалгалтын оролдлого хаагдсан байна.';
    case 'rate_limited':
      return 'Хэт олон оролдлого хийлээ. Түр хүлээгээд дахин оролдоно уу.';
    case 'forbidden':
      return 'Танд энэ үйлдлийг хийх эрх байхгүй байна.';
    case 'program_not_enrolled':
      return 'Сургалтын төвийн хөтөлбөрт бүртгэлгүй байна. Зөвлөхтэй холбогдоно уу.';
    case 'not_found':
      return 'Хайсан мэдээлэл олдсонгүй.';
    case 'bad_request':
      return 'Оруулсан мэдээлэл буруу байна. Шалгаад дахин оролдоно уу.';
    default:
      return 'Хүсэлт амжилтгүй боллоо. Дахин оролдоно уу.';
  }
}

export function mapGuardianErrorCode(code: string): string {
  switch (code) {
    case 'invalid_phone':
      return 'Утасны дугаар буруу байна (жишээ: 99112233 эсвэл +97699112233).';
    case 'invalid_email':
      return 'Имэйл хаяг буруу байна.';
    case 'too_many_guardians':
      return 'Хамгийн ихдээ 3 эцэг эх, асран хамгаалагч холбох боломжтой.';
    case 'already_linked':
      return 'Энэ холболт аль хэдийн үүссэн байна.';
    case 'profile_required':
      return 'Эхлээд сурагчийн профайлаа бүрэн бөглөнө үү.';
    case 'invalid_code':
      return 'Урилгын код буруу, ашиглагдсан эсвэл хугацаа нь дууссан байна.';
    case 'student_account':
      return 'Сурагчийн бүртгэлийг эцэг эхээр ашиглах боломжгүй.';
    case 'staff_account':
      return 'Ажилтны бүртгэлийг эцэг эхээр ашиглах боломжгүй.';
    case 'rate_limited':
      return 'Хэт олон оролдлого хийлээ. Түр хүлээгээд дахин оролдоно уу.';
    case 'not_found':
      return 'Холбогдох мэдээлэл олдсонгүй.';
    case 'forbidden':
      return 'Танд энэ үйлдлийг хийх эрх байхгүй байна.';
    case 'bad_request':
      return 'Оруулсан мэдээлэл буруу байна. Шалгаад дахин оролдоно уу.';
    default:
      return 'Хүсэлт амжилтгүй боллоо. Дахин оролдоно уу.';
  }
}

export function hasTrainingRecords(t: TrainingMe | null | undefined): boolean {
  if (!t) return false;
  return (
    t.enrollments.length > 0 ||
    t.progress.length > 0 ||
    t.upcomingSessions.length > 0 ||
    t.attendanceSummary.total > 0 ||
    t.latestAssessment !== null ||
    t.eligibility.eligibleCourseId !== null
  );
}

/** One-line training summary for Guardian Home, with clear precedence for active, graduated, eligible, and open assessment states. */
export function trainingSummaryLine(t: TrainingMe): string {
  const active = t.enrollments.find((e) => e.enrollmentStatus === 'active');
  const att = t.attendanceSummary;
  const rate = att.total > 0 ? Math.round(((att.present + att.late) / att.total) * 100) : null;
  if (active) {
    return `${active.levelCode ?? active.courseTitle} · ${active.className}${rate !== null ? ` · Ирц ${rate}%` : ''}`;
  }
  const pending = t.enrollments.find((e) => e.enrollmentStatus === 'pending');
  if (pending) {
    return `${pending.levelCode ?? pending.courseTitle} · ${pending.className} · Бүртгэл хүлээгдэж байна`;
  }
  const paused = t.enrollments.find((e) => e.enrollmentStatus === 'paused');
  if (paused) {
    return `${paused.levelCode ?? paused.courseTitle} · ${paused.className} · Түр зогссон`;
  }
  if (t.eligibility.source === 'exam_passed' && !t.eligibility.eligibleCourseId) {
    return 'Бүх түвшин амжилттай дууссан';
  }
  if (t.eligibility.eligibleLevelCode) {
    return `${t.eligibility.eligibleLevelCode} түвшин нээлттэй`;
  }
  if (t.latestAssessment?.status === 'requested' || t.latestAssessment?.status === 'scheduled') {
    return 'Түвшин тогтоох шалгалтын шатанд';
  }
  return 'Сургалтын бүртгэл хүлээгдэж байна';
}

/* ───────────── Dates in Mongolian (device time) ───────────── */

const WEEKDAYS = ['Ня', 'Да', 'Мя', 'Лх', 'Пү', 'Ба', 'Бя'];
const pad2 = (n: number) => String(n).padStart(2, '0');
const hm = (d: Date) => `${pad2(d.getHours())}:${pad2(d.getMinutes())}`;

/** "12-р сарын 18, Пү". Written out, because a phone's Intl may not know Mongolian. */
export function formatSessionDate(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return `${d.getMonth() + 1}-р сарын ${d.getDate()}, ${WEEKDAYS[d.getDay()]}`;
}

/** "12-р сарын 18, 18:30". */
export function formatDateTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return `${d.getMonth() + 1}-р сарын ${d.getDate()}, ${hm(d)}`;
}

/** A date without a time, "2026-12-10" → "12-р сарын 10". */
export function formatDay(date: string): string {
  const [y, m, d] = date.split('-').map(Number);
  return y && m && d ? `${m}-р сарын ${d}` : date;
}

/** "18:30–20:30". */
export function formatSessionTimeRange(startsAt: string, endsAt: string): string {
  const s = new Date(startsAt);
  const e = new Date(endsAt);
  if (Number.isNaN(s.getTime()) || Number.isNaN(e.getTime())) return '';
  return `${hm(s)}–${hm(e)}`;
}

/** Times show in the phone's own time. Say so only when that isn't Ulaanbaatar time (UTC+8), eg. a student in Korea. */
export function timeZoneNote(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime()) || d.getTimezoneOffset() === -480) return '';
  return 'таны утасны цагаар';
}
