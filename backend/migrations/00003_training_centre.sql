-- +goose Up
-- Module 9 (training / academy) Milestone 1 schema.
-- Extends app.students, app.courses, app.course_classes, and app.enrollments from 00001_init.sql,
-- and adds teachers, curriculum_steps, class_sessions, attendance_records, and student_progress.
-- All historical references use ON DELETE RESTRICT so past enrollments, attendance, and progress cannot be wiped.

/* ───────────── Extend app.students ───────────── */

alter table app.students
  add column training_status text not null default 'active'
    check (training_status in ('active', 'paused', 'completed', 'withdrawn')),
  add column deleted_at timestamptz;

/* ───────────── Teachers ───────────── */

create table app.teachers (
  id          uuid primary key default gen_random_uuid(),
  account_id  uuid unique references app.accounts (id) on delete restrict,
  full_name   text not null,
  bio         text not null default '',
  status      text not null default 'active' check (status in ('active', 'inactive')),
  created_at  timestamptz not null default now(),
  updated_at  timestamptz not null default now(),
  deleted_at  timestamptz
);
create trigger teachers_touch before update on app.teachers for each row execute function app.touch_updated_at();

/* ───────────── Extend app.courses + add app.curriculum_steps ───────────── */

alter table app.courses
  add column level_code text,
  add column updated_at timestamptz not null default now(),
  add column deleted_at timestamptz;

create unique index courses_level_code_key
  on app.courses (level_code)
  where level_code is not null and deleted_at is null;

create trigger courses_touch before update on app.courses for each row execute function app.touch_updated_at();

create table app.curriculum_steps (
  id          uuid primary key default gen_random_uuid(),
  course_id   uuid not null references app.courses (id) on delete restrict,
  step_order  int not null check (step_order > 0),
  title       text not null,
  description text not null default '',
  created_at  timestamptz not null default now(),
  updated_at  timestamptz not null default now(),
  unique (course_id, step_order),
  unique (course_id, id)
);
create trigger curriculum_steps_touch before update on app.curriculum_steps for each row execute function app.touch_updated_at();

/* ───────────── Extend app.course_classes ───────────── */

alter table app.course_classes
  add column teacher_id uuid references app.teachers (id) on delete restrict,
  add column status text not null default 'open'
    check (status in ('open', 'full', 'in_progress', 'completed', 'cancelled')),
  add column created_at timestamptz not null default now(),
  add column updated_at timestamptz not null default now(),
  add column deleted_at timestamptz;

alter table app.course_classes
  drop constraint course_classes_course_id_fkey,
  add constraint course_classes_course_id_fkey
    foreign key (course_id) references app.courses (id) on delete restrict;

create index course_classes_course_idx on app.course_classes (course_id);
create trigger course_classes_touch before update on app.course_classes for each row execute function app.touch_updated_at();

/* ───────────── Extend app.enrollments (class-level membership & registration) ───────────── */

alter table app.enrollments
  add column note text not null default '',
  add column updated_at timestamptz not null default now();

alter table app.enrollments
  add constraint enrollments_status_check
    check (status in ('pending', 'active', 'paused', 'completed', 'withdrawn', 'rejected', 'cancelled'));

alter table app.enrollments
  drop constraint enrollments_class_id_fkey,
  add constraint enrollments_class_id_fkey
    foreign key (class_id) references app.course_classes (id) on delete restrict,
  drop constraint enrollments_student_id_fkey,
  add constraint enrollments_student_id_fkey
    foreign key (student_id) references app.students (account_id) on delete restrict;

create index enrollments_student_idx on app.enrollments (student_id, status);
create trigger enrollments_touch before update on app.enrollments for each row execute function app.touch_updated_at();

/* ───────────── Class sessions (individual scheduled meetings) ───────────── */

create table app.class_sessions (
  id               uuid primary key default gen_random_uuid(),
  class_id         uuid not null references app.course_classes (id) on delete restrict,
  teacher_id       uuid not null references app.teachers (id) on delete restrict,
  title            text not null default '',
  starts_at        timestamptz not null,
  ends_at          timestamptz not null,
  location_or_link text not null default '',
  status           text not null default 'scheduled'
    check (status in ('scheduled', 'in_progress', 'completed', 'cancelled')),
  created_at       timestamptz not null default now(),
  updated_at       timestamptz not null default now(),
  check (ends_at > starts_at)
);
create index class_sessions_class_starts_idx on app.class_sessions (class_id, starts_at);
create index class_sessions_teacher_starts_idx on app.class_sessions (teacher_id, starts_at);
create trigger class_sessions_touch before update on app.class_sessions for each row execute function app.touch_updated_at();

/* ───────────── Attendance records ───────────── */

create table app.attendance_records (
  id          uuid primary key default gen_random_uuid(),
  session_id  uuid not null references app.class_sessions (id) on delete restrict,
  student_id  uuid not null references app.students (account_id) on delete restrict,
  status      text not null check (status in ('present', 'absent', 'late', 'excused')),
  note        text not null default '',
  recorded_by uuid not null references app.accounts (id) on delete restrict,
  created_at  timestamptz not null default now(),
  updated_at  timestamptz not null default now(),
  unique (session_id, student_id)
);
create index attendance_records_student_session_idx on app.attendance_records (student_id, session_id);
create trigger attendance_records_touch before update on app.attendance_records for each row execute function app.touch_updated_at();

/* ───────────── Student progression per course ───────────── */

create table app.student_progress (
  id                     uuid primary key default gen_random_uuid(),
  student_id             uuid not null references app.students (account_id) on delete restrict,
  course_id              uuid not null references app.courses (id) on delete restrict,
  last_completed_step_id uuid,
  status                 text not null default 'not_started'
    check (status in ('not_started', 'in_progress', 'completed', 'dropped')),
  updated_by             uuid references app.accounts (id) on delete restrict,
  created_at             timestamptz not null default now(),
  updated_at             timestamptz not null default now(),
  unique (student_id, course_id),
  foreign key (course_id, last_completed_step_id)
    references app.curriculum_steps (course_id, id) on delete restrict
);
create index student_progress_student_idx on app.student_progress (student_id);
create trigger student_progress_touch before update on app.student_progress for each row execute function app.touch_updated_at();

-- +goose Down

drop table if exists app.student_progress;
drop table if exists app.attendance_records;
drop table if exists app.class_sessions;

drop trigger if exists enrollments_touch on app.enrollments;
drop index if exists app.enrollments_student_idx;
alter table app.enrollments
  drop constraint if exists enrollments_status_check,
  drop constraint if exists enrollments_class_id_fkey,
  add constraint enrollments_class_id_fkey
    foreign key (class_id) references app.course_classes (id) on delete cascade,
  drop constraint if exists enrollments_student_id_fkey,
  add constraint enrollments_student_id_fkey
    foreign key (student_id) references app.students (account_id) on delete cascade,
  drop column if exists updated_at,
  drop column if exists note;

drop trigger if exists course_classes_touch on app.course_classes;
drop index if exists app.course_classes_course_idx;
alter table app.course_classes
  drop constraint if exists course_classes_course_id_fkey,
  add constraint course_classes_course_id_fkey
    foreign key (course_id) references app.courses (id) on delete cascade,
  drop column if exists deleted_at,
  drop column if exists updated_at,
  drop column if exists created_at,
  drop column if exists status,
  drop column if exists teacher_id;

drop table if exists app.curriculum_steps;

drop trigger if exists courses_touch on app.courses;
drop index if exists app.courses_level_code_key;
alter table app.courses
  drop column if exists deleted_at,
  drop column if exists updated_at,
  drop column if exists level_code;

drop table if exists app.teachers;

alter table app.students
  drop column if exists deleted_at,
  drop column if exists training_status;
