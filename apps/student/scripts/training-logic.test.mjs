import assert from 'node:assert/strict';
import test from 'node:test';

import {
  formatDateTime,
  formatSessionDate,
  formatSessionTimeRange,
  hasTrainingRecords,
  mapGuardianErrorCode,
  mapTrainingErrorCode,
  trainingSummaryLine,
  validateInviteCode,
} from '../src/features/training/logic.ts';

function baseTrainingMe(overrides = {}) {
  return {
    profile: { fullName: 'Бат', trainingStatus: 'active' },
    eligibility: {
      source: 'none',
      eligibleCourseId: null,
      eligibleLevelCode: null,
      eligibleCourseTitle: null,
    },
    latestAssessment: null,
    enrollments: [],
    upcomingSessions: [],
    progress: [],
    attendanceSummary: { total: 0, present: 0, absent: 0, late: 0, excused: 0 },
    ...overrides,
  };
}

test('validateInviteCode accepts 8 alphanumeric chars with optional spaces/hyphens', () => {
  assert.equal(validateInviteCode('ABCD-EFGH'), null);
  assert.equal(validateInviteCode(' abcd efgh '), null);
  assert.equal(validateInviteCode('ABCDEFGH'), null);
  assert.ok(validateInviteCode('ABC-DEF'));
  assert.ok(validateInviteCode('ABCD-EFGH-I'));
  assert.ok(validateInviteCode('   '));
});

test('mapTrainingErrorCode maps known codes and hides unknown raw errors', () => {
  assert.match(mapTrainingErrorCode('class_full'), /суудал дүүрсэн/i);
  assert.match(mapTrainingErrorCode('rate_limited'), /Хэт олон/);
  assert.match(mapTrainingErrorCode('forbidden'), /эрх байхгүй/);
  assert.match(mapTrainingErrorCode('program_not_enrolled'), /бүртгэлгүй/);
  assert.match(mapTrainingErrorCode('not_found'), /олдсонгүй/);
  assert.match(mapTrainingErrorCode('bad_request'), /буруу байна/);
  const fallback = mapTrainingErrorCode('unexpected_internal_code');
  assert.ok(!fallback.includes('unexpected_internal_code'));
});

test('mapGuardianErrorCode maps known codes and hides unknown raw errors', () => {
  assert.match(mapGuardianErrorCode('invalid_code'), /Урилгын код буруу/);
  assert.match(mapGuardianErrorCode('student_account'), /Сурагчийн бүртгэл/);
  assert.match(mapGuardianErrorCode('rate_limited'), /Хэт олон/);
  const fallback = mapGuardianErrorCode('sql_error_xyz');
  assert.ok(!fallback.includes('sql_error_xyz'));
});

test('hasTrainingRecords detects any training activity', () => {
  assert.equal(hasTrainingRecords(null), false);
  assert.equal(hasTrainingRecords(baseTrainingMe()), false);
  assert.equal(
    hasTrainingRecords(baseTrainingMe({ eligibility: { source: 'placement', eligibleCourseId: 'c1', eligibleLevelCode: 'L1', eligibleCourseTitle: 'Анхан' } })),
    true,
  );
  assert.equal(
    hasTrainingRecords(baseTrainingMe({ attendanceSummary: { total: 1, present: 1, absent: 0, late: 0, excused: 0 } })),
    true,
  );
});

test('trainingSummaryLine enforces precedence: active > graduated > eligible > open assessment > waiting', () => {
  const active = baseTrainingMe({
    enrollments: [{ classId: '1', className: 'Өглөөний анги', courseTitle: 'Анхан 1', levelCode: 'L1', enrollmentStatus: 'active' }],
    attendanceSummary: { total: 4, present: 2, late: 1, absent: 1, excused: 0 },
  });
  assert.equal(trainingSummaryLine(active), 'L1 · Өглөөний анги · Ирц 75%');

  const graduated = baseTrainingMe({
    eligibility: { source: 'exam_passed', eligibleCourseId: null, eligibleLevelCode: null, eligibleCourseTitle: null },
    latestAssessment: { id: 'a1', status: 'completed', format: 'online' },
  });
  assert.equal(trainingSummaryLine(graduated), 'Бүх түвшин амжилттай дууссан');

  const eligibleWithCompletedAssessment = baseTrainingMe({
    eligibility: { source: 'placement', eligibleCourseId: 'c2', eligibleLevelCode: 'L2', eligibleCourseTitle: 'Дунд' },
    latestAssessment: { id: 'a1', status: 'completed', format: 'in_person' },
  });
  assert.equal(trainingSummaryLine(eligibleWithCompletedAssessment), 'L2 түвшин нээлттэй');

  const openAssessment = baseTrainingMe({
    latestAssessment: { id: 'a2', status: 'scheduled', format: 'online' },
  });
  assert.equal(trainingSummaryLine(openAssessment), 'Түвшин тогтоох шалгалтын шатанд');

  const cancelledAssessment = baseTrainingMe({
    latestAssessment: { id: 'a3', status: 'cancelled', format: 'online' },
  });
  assert.equal(trainingSummaryLine(cancelledAssessment), 'Сургалтын бүртгэл хүлээгдэж байна');
});

test('training dates read in Mongolian, in the phone time', () => {
  const iso = new Date(2026, 11, 17, 18, 30).toISOString(); // Thursday 17 Dec, 18:30 device time
  assert.equal(formatSessionDate(iso), '12-р сарын 17, Пү');
  assert.equal(formatDateTime(iso), '12-р сарын 17, 18:30');
  assert.equal(formatSessionTimeRange(iso, new Date(2026, 11, 17, 20, 5).toISOString()), '18:30–20:05');
  assert.equal(formatSessionDate('not a date'), 'not a date');
});

test('mapTrainingErrorCode words the new server codes', () => {
  assert.match(mapTrainingErrorCode('course_inactive'), /түвшний сургалт/);
  assert.match(mapTrainingErrorCode('already_placed'), /түвшин/);
  assert.match(mapTrainingErrorCode('test_unavailable'), /идэвхгүй/);
  assert.match(mapTrainingErrorCode('attempt_expired'), /хугацаа/);
  assert.match(mapTrainingErrorCode('attempt_expired_empty'), /хадгалагдсан хариулт алга/);
  assert.match(mapTrainingErrorCode('retake_limit_reached'), /менежертэй/);
  assert.match(mapTrainingErrorCode('attempt_closed'), /хаагдсан/);
});
