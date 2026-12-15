-- +goose Up
-- Module 9 (training / academy): dynamic textbook level chain, dynamic schedule types,
-- mandatory placement assessments, level eligibility gating, and final exam pass/fail outcomes.

/* ───────────── Dynamic schedule types (3-day, 5-day, evening, online, ...) ───────────── */

create table app.training_schedule_types (
  id               uuid primary key default gen_random_uuid(),
  code             text not null,
  label            text not null,
  description      text not null default '',
  sort_order       int not null default 0,
  active           boolean not null default true,
  coming_soon      boolean not null default false,
  bitrix_option_id bigint,
  created_at       timestamptz not null default now(),
  updated_at       timestamptz not null default now(),
  deleted_at       timestamptz
);

create unique index training_schedule_types_code_key
  on app.training_schedule_types (code)
  where deleted_at is null;

create unique index training_schedule_types_bitrix_option_key
  on app.training_schedule_types (bitrix_option_id)
  where bitrix_option_id is not null and deleted_at is null;

create trigger training_schedule_types_touch
  before update on app.training_schedule_types
  for each row execute function app.touch_updated_at();

/* ───────────── Dynamic level chain & Bitrix mapping on app.courses ───────────── */

alter table app.courses
  add column sort_order       int not null default 0,
  add column next_course_id   uuid references app.courses (id) on delete set null,
  add column bitrix_option_id bigint,
  add constraint courses_next_not_self check (next_course_id is null or next_course_id <> id);

create unique index courses_bitrix_option_key
  on app.courses (bitrix_option_id)
  where bitrix_option_id is not null and deleted_at is null;

/* ───────────── Link classes to dynamic schedule types ───────────── */

alter table app.course_classes
  add column schedule_type_id uuid references app.training_schedule_types (id) on delete restrict;

create index course_classes_course_schedule_idx
  on app.course_classes (course_id, schedule_type_id)
  where deleted_at is null;

/* ───────────── Student level eligibility on app.students ───────────── */

alter table app.students
  add column eligible_course_id     uuid references app.courses (id) on delete restrict,
  add column eligibility_source     text
    check (eligibility_source is null or eligibility_source in ('assessment', 'exam_passed', 'repeat_required', 'staff_override')),
  add column eligibility_updated_at timestamptz;

/* ───────────── Exam outcomes & payment/contract timestamps on app.enrollments ───────────── */

alter table app.enrollments
  drop constraint enrollments_status_check,
  add constraint enrollments_status_check
    check (status in ('pending', 'active', 'paused', 'completed', 'failed', 'withdrawn', 'rejected', 'cancelled')),
  add column exam_result        text check (exam_result is null or exam_result in ('passed', 'failed')),
  add column exam_graded_at     timestamptz,
  add column exam_graded_by     uuid references app.accounts (id) on delete restrict,
  add column contract_signed_at timestamptz,
  add column paid_at            timestamptz;

/* ───────────── Placement assessments (in-person meeting or online test) ───────────── */

create table app.placement_assessments (
  id               uuid primary key default gen_random_uuid(),
  student_id       uuid not null references app.students (account_id) on delete restrict,
  format           text not null check (format in ('in_person', 'online')),
  status           text not null default 'requested'
    check (status in ('requested', 'scheduled', 'completed', 'cancelled')),
  scheduled_at     timestamptz,
  test_url         text not null default '',
  placed_course_id uuid references app.courses (id) on delete restrict,
  evaluated_by     uuid references app.accounts (id) on delete restrict,
  evaluated_at     timestamptz,
  note             text not null default '',
  created_at       timestamptz not null default now(),
  updated_at       timestamptz not null default now(),
  check (status <> 'completed' or placed_course_id is not null)
);

create unique index placement_assessments_one_open_idx
  on app.placement_assessments (student_id)
  where status in ('requested', 'scheduled');

create index placement_assessments_student_idx
  on app.placement_assessments (student_id, created_at desc);

create trigger placement_assessments_touch
  before update on app.placement_assessments
  for each row execute function app.touch_updated_at();

-- +goose Down

drop trigger if exists placement_assessments_touch on app.placement_assessments;
drop index if exists app.placement_assessments_student_idx;
drop index if exists app.placement_assessments_one_open_idx;
drop table if exists app.placement_assessments;

update app.enrollments set status = 'withdrawn' where status = 'failed';
alter table app.enrollments
  drop column if exists paid_at,
  drop column if exists contract_signed_at,
  drop column if exists exam_graded_by,
  drop column if exists exam_graded_at,
  drop column if exists exam_result,
  drop constraint if exists enrollments_status_check,
  add constraint enrollments_status_check
    check (status in ('pending', 'active', 'paused', 'completed', 'withdrawn', 'rejected', 'cancelled'));

alter table app.students
  drop column if exists eligibility_updated_at,
  drop column if exists eligibility_source,
  drop column if exists eligible_course_id;

drop index if exists app.course_classes_course_schedule_idx;
alter table app.course_classes
  drop column if exists schedule_type_id;

drop index if exists app.courses_bitrix_option_key;
alter table app.courses
  drop constraint if exists courses_next_not_self,
  drop column if exists bitrix_option_id,
  drop column if exists next_course_id,
  drop column if exists sort_order;

drop trigger if exists training_schedule_types_touch on app.training_schedule_types;
drop index if exists app.training_schedule_types_bitrix_option_key;
drop index if exists app.training_schedule_types_code_key;
drop table if exists app.training_schedule_types;
