-- +goose Up
-- Module 9 (training / academy): automated placement tests with draft/published immutable versions,
-- media keys (images & audio), score bands, student attempts, and complete-beginner placement.

/* ───────────── Singleton placement test configuration + draft ───────────── */

create table app.placement_tests (
  id                 uuid primary key default gen_random_uuid(),
  slug               text not null unique default 'default',
  active             boolean not null default false,
  beginner_course_id uuid references app.courses (id) on delete set null,
  published_version  int check (published_version is null or published_version > 0),
  draft              jsonb not null default '{}'::jsonb,
  updated_by         uuid references app.accounts (id) on delete restrict,
  created_at         timestamptz not null default now(),
  updated_at         timestamptz not null default now()
);

create trigger placement_tests_touch
  before update on app.placement_tests
  for each row execute function app.touch_updated_at();

/* ───────────── Immutable published versions ───────────── */

create table app.placement_test_versions (
  id                 uuid primary key default gen_random_uuid(),
  test_id            uuid not null references app.placement_tests (id) on delete restrict,
  version            int not null check (version > 0),
  title              text not null,
  description        text not null default '',
  time_limit_minutes int check (time_limit_minutes is null or time_limit_minutes between 1 and 180),
  scoring_mode       text not null default 'score_bands' check (scoring_mode in ('score_bands')),
  questions          jsonb not null,
  bands              jsonb not null,
  max_score          int not null check (max_score > 0),
  published_by       uuid references app.accounts (id) on delete restrict,
  published_at       timestamptz not null default now(),
  unique (test_id, version)
);

/* ───────────── Student attempts pinned to a published version ───────────── */

create table app.placement_test_attempts (
  id               uuid primary key default gen_random_uuid(),
  student_id       uuid not null references app.students (account_id) on delete restrict,
  version_id       uuid not null references app.placement_test_versions (id) on delete restrict,
  status           text not null default 'in_progress'
    check (status in ('in_progress', 'submitted', 'expired')),
  answers          jsonb not null default '{}'::jsonb,
  audio_plays      jsonb not null default '{}'::jsonb,
  score            int,
  max_score        int not null check (max_score > 0),
  placed_course_id uuid references app.courses (id) on delete restrict,
  started_at       timestamptz not null default now(),
  expires_at       timestamptz,
  submitted_at     timestamptz,
  cleared_at       timestamptz,
  updated_at       timestamptz not null default now()
);

create unique index placement_test_attempts_one_open_idx
  on app.placement_test_attempts (student_id)
  where status = 'in_progress';

create index placement_test_attempts_student_idx
  on app.placement_test_attempts (student_id, started_at desc);

create trigger placement_test_attempts_touch
  before update on app.placement_test_attempts
  for each row execute function app.touch_updated_at();

/* ───────────── Link placement_assessments to automated attempts ───────────── */

alter table app.placement_assessments
  add column attempt_id uuid unique references app.placement_test_attempts (id) on delete restrict,
  add column method text not null default 'manual'
    check (method in ('manual', 'auto_test', 'self_beginner'));

-- +goose Down

alter table app.placement_assessments
  drop column if exists method,
  drop column if exists attempt_id;

drop trigger if exists placement_test_attempts_touch on app.placement_test_attempts;
drop index if exists app.placement_test_attempts_student_idx;
drop index if exists app.placement_test_attempts_one_open_idx;
drop table if exists app.placement_test_attempts;

drop table if exists app.placement_test_versions;

drop trigger if exists placement_tests_touch on app.placement_tests;
drop table if exists app.placement_tests;
