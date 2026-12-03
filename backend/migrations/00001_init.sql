-- +goose Up
-- Everything lives in schema "app" so it can share a database with Supabase (auth.*, storage.*) or run alone.
-- accounts.id = the identity provider's user id (Supabase auth.users.id). No FK to auth.users on purpose,
-- so the same schema runs on plain Postgres locally.
create schema if not exists app;

-- +goose StatementBegin
create or replace function app.touch_updated_at() returns trigger language plpgsql as $$
begin new.updated_at := now(); return new; end $$;
-- +goose StatementEnd

/* ───────────── Module 0/1: accounts, consent, staff ───────────── */

create table app.accounts (
  id          uuid primary key,
  kind        text not null check (kind in ('student', 'guardian', 'staff')),
  email       text,
  phone       text check (phone is null or phone ~ '^\+[0-9]{8,15}$'),
  created_at  timestamptz not null default now(),
  updated_at  timestamptz not null default now(),
  deleted_at  timestamptz -- deletion requested; purge job anonymises after the grace period
);
create index accounts_phone_idx on app.accounts (phone);
create index accounts_email_idx on app.accounts (lower(email));
create trigger accounts_touch before update on app.accounts for each row execute function app.touch_updated_at();

create table app.staff_members (
  account_id  uuid primary key references app.accounts (id) on delete cascade,
  role        text not null check (role in ('admin', 'consultant', 'editor', 'viewer')),
  display_name text not null default '',
  bitrix_user_id bigint, -- the same person in Bitrix24 (consultant field)
  active      boolean not null default true,
  created_at  timestamptz not null default now()
);

create table app.consents (
  id          bigserial primary key,
  account_id  uuid not null references app.accounts (id) on delete cascade,
  kind        text not null, -- 'terms', 'privacy', 'marketing', 'guardian_data' …
  version     text not null,
  granted     boolean not null,
  created_at  timestamptz not null default now()
);
create index consents_account_idx on app.consents (account_id, kind, created_at desc);

/* ───────────── Module 3: groups & packages (admin-editable names) ───────────── */

create table app.groups (
  id          text primary key, -- 'academy' | 'language' | 'higher'
  name        text not null,
  mascot      text,
  sort        int not null default 0,
  active      boolean not null default true,
  updated_at  timestamptz not null default now()
);
create trigger groups_touch before update on app.groups for each row execute function app.touch_updated_at();

insert into app.groups (id, name, sort) values
  ('academy', 'Хэлний бэлтгэл академи', 1),
  ('language', 'Хэлний сургууль', 2),
  ('higher', 'Үндсэн хөтөлбөр', 3);

create table app.packages (
  id          uuid primary key default gen_random_uuid(),
  group_id    text not null references app.groups (id),
  name        text not null, -- placeholders until the real names arrive (16 Jan)
  description text not null default '',
  bitrix_product_id bigint,
  sort        int not null default 0,
  active      boolean not null default true,
  updated_at  timestamptz not null default now()
);
create trigger packages_touch before update on app.packages for each row execute function app.touch_updated_at();

/* ───────────── Module 1: students (+ Bitrix link) ───────────── */

create table app.students (
  account_id  uuid primary key references app.accounts (id) on delete cascade,
  first_name  text not null default '',
  last_name   text not null default '',
  birth_date  date, -- required for the under-18 rule (Module 2)
  group_id    text references app.groups (id),
  package_id  uuid references app.packages (id),
  apply_from  text not null default 'mn' check (apply_from in ('mn', 'kr')),
  degree      text not null default 'ba' check (degree in ('ba', 'ma', 'phd')),
  study_mode  text check (study_mode in ('online', 'offline')), -- open question in Module 3

  bitrix_contact_id bigint unique,
  bitrix_deal_id    bigint,
  bitrix_status     text not null default 'pending'
    check (bitrix_status in ('pending', 'matched', 'created', 'skipped', 'error')),
  bitrix_error      text,
  bitrix_linked_at  timestamptz,
  contract_signed_at timestamptz, -- set from the Bitrix webhook (deal WON); gates KT content

  created_at  timestamptz not null default now(),
  updated_at  timestamptz not null default now()
);
create index students_group_idx on app.students (group_id);
create index students_deal_idx on app.students (bitrix_deal_id);
create trigger students_touch before update on app.students for each row execute function app.touch_updated_at();

/* ───────────── Module 2: guardians ───────────── */

create table app.guardian_links (
  id            uuid primary key default gen_random_uuid(),
  student_id    uuid not null references app.students (account_id) on delete cascade,
  guardian_id   uuid references app.accounts (id) on delete set null, -- null until the guardian signs up
  relation      text not null check (relation in ('mother', 'father', 'other')),
  full_name     text not null,
  phone         text not null,
  email         text,
  status        text not null default 'invited' check (status in ('invited', 'active', 'revoked')),
  bitrix_company_id bigint, -- contracts print the deal's company as the guardian
  created_at    timestamptz not null default now(),
  unique (student_id, phone)
);
create index guardian_links_guardian_idx on app.guardian_links (guardian_id);

/* ───────────── Module 5: journey stage map ───────────── */

-- Maps a Bitrix stage to one of the 5 journey steps for a group. Edited in admin (stage order settings).
create table app.stage_maps (
  group_id         text not null references app.groups (id),
  bitrix_stage_id  text not null, -- 'C7:NEW', 'DT1046_25:UC_…'
  step             smallint not null check (step between 1 and 5),
  sort             int not null default 0,
  hidden           boolean not null default false,
  primary key (group_id, bitrix_stage_id)
);

create table app.journey_steps (
  group_id  text not null references app.groups (id),
  step      smallint not null check (step between 1 and 5),
  title     text not null,
  description text not null default '',
  primary key (group_id, step)
);

/* ───────────── Schools ───────────── */

create table app.schools (
  id           uuid primary key default gen_random_uuid(),
  slug         text not null unique,
  name         text not null,
  name_ko      text,
  city         text not null default '',
  kind         text not null default 'university' check (kind in ('university', 'college', 'language_school', 'academy')),
  degrees      text[] not null default '{}', -- ba, ma, phd, d4
  languages    text[] not null default '{}', -- ko, en
  has_scholarship boolean not null default false,
  has_dorm     boolean not null default false,
  tuition      jsonb not null default '{}',
  requirements jsonb not null default '{}',
  scholarships jsonb not null default '[]',
  majors       jsonb not null default '[]',
  details      jsonb not null default '{}', -- anything else from the import
  logo_key     text,
  bitrix_list_ids jsonb not null default '{}', -- per-slot list element ids (slot1: 147 …)
  published    boolean not null default false,
  sort         int not null default 0,
  updated_at   timestamptz not null default now()
);
create index schools_city_idx on app.schools (city);
create index schools_degrees_idx on app.schools using gin (degrees);
create index schools_name_idx on app.schools (lower(name));
create trigger schools_touch before update on app.schools for each row execute function app.touch_updated_at();

create table app.school_media (
  id         uuid primary key default gen_random_uuid(),
  school_id  uuid not null references app.schools (id) on delete cascade,
  kind       text not null check (kind in ('photo', 'story')),
  object_key text not null,
  caption    text not null default '',
  sort       int not null default 0
);

/* ───────────── Module 6: content ───────────── */

create table app.posts (
  id            uuid primary key default gen_random_uuid(),
  kind          text not null check (kind in ('blog', 'news', 'kt')),
  title         text not null,
  summary       text not null default '',
  body          text not null default '', -- markdown
  cover_key     text,
  group_ids     text[] not null default '{}', -- empty = every group
  requires_contract boolean not null default false, -- KT content: contract-signed students only
  status        text not null default 'draft' check (status in ('draft', 'published', 'archived')),
  published_at  timestamptz,
  author_id     uuid references app.accounts (id),
  created_at    timestamptz not null default now(),
  updated_at    timestamptz not null default now()
);
create index posts_feed_idx on app.posts (status, published_at desc);
create trigger posts_touch before update on app.posts for each row execute function app.touch_updated_at();

/* ───────────── Module 8: notifications ───────────── */

create table app.devices (
  token       text primary key, -- Expo push token
  account_id  uuid not null references app.accounts (id) on delete cascade,
  platform    text not null check (platform in ('ios', 'android', 'web')),
  updated_at  timestamptz not null default now()
);
create index devices_account_idx on app.devices (account_id);

-- One row per recipient: the in-app inbox and the send log in one place.
create table app.notifications (
  id          bigserial primary key,
  account_id  uuid not null references app.accounts (id) on delete cascade,
  source      text not null check (source in ('app', 'bitrix', 'admin', 'chat')),
  title       text not null,
  body        text not null default '',
  data        jsonb not null default '{}', -- {"route": "/journey"}
  push_status text not null default 'pending' check (push_status in ('pending', 'sent', 'failed', 'skipped')),
  push_error  text,
  read_at     timestamptz,
  created_at  timestamptz not null default now()
);
create index notifications_inbox_idx on app.notifications (account_id, id desc);

create table app.announcements (
  id          uuid primary key default gen_random_uuid(),
  title       text not null,
  body        text not null,
  group_ids   text[] not null default '{}',
  data        jsonb not null default '{}',
  sent_by     uuid references app.accounts (id),
  recipients  int not null default 0,
  created_at  timestamptz not null default now()
);

/* ───────────── Module 10: consultant chat ───────────── */

create table app.conversations (
  id             uuid primary key default gen_random_uuid(),
  student_id     uuid not null unique references app.students (account_id) on delete cascade,
  consultant_id  uuid references app.accounts (id),
  last_message_at timestamptz,
  created_at     timestamptz not null default now()
);
create index conversations_consultant_idx on app.conversations (consultant_id, last_message_at desc);

create table app.messages (
  id              bigserial primary key,
  conversation_id uuid not null references app.conversations (id) on delete cascade,
  sender_id       uuid references app.accounts (id),
  body            text not null default '',
  attachments     jsonb not null default '[]', -- [{key, name, size, mime}]
  created_at      timestamptz not null default now()
);
create index messages_conv_idx on app.messages (conversation_id, id desc);

create table app.conversation_reads (
  conversation_id uuid not null references app.conversations (id) on delete cascade,
  account_id      uuid not null references app.accounts (id) on delete cascade,
  last_read_id    bigint not null default 0,
  primary key (conversation_id, account_id)
);

/* ───────────── Module 9: training centre (Сургалтын төв) ───────────── */

create table app.courses (
  id          uuid primary key default gen_random_uuid(),
  title       text not null,
  level       smallint check (level between 1 and 6),
  description text not null default '',
  mode        text check (mode in ('online', 'offline', 'hybrid')),
  active      boolean not null default true,
  created_at  timestamptz not null default now()
);

create table app.course_classes (
  id          uuid primary key default gen_random_uuid(),
  course_id   uuid not null references app.courses (id) on delete cascade,
  name        text not null,
  starts_on   date,
  schedule    jsonb not null default '{}',
  seats       int,
  bitrix_item_id bigint -- SPA 1062
);

create table app.enrollments (
  class_id    uuid not null references app.course_classes (id) on delete cascade,
  student_id  uuid not null references app.students (account_id) on delete cascade,
  status      text not null default 'active',
  created_at  timestamptz not null default now(),
  primary key (class_id, student_id)
);

/* ───────────── Platform: jobs, audit ───────────── */

create table app.jobs (
  id         bigserial primary key,
  kind       text not null,
  payload    jsonb not null default '{}',
  run_at     timestamptz not null default now(),
  attempts   int not null default 0,
  last_error text,
  done_at    timestamptz,
  failed_at  timestamptz,
  created_at timestamptz not null default now()
);
create index jobs_ready_idx on app.jobs (run_at) where done_at is null and failed_at is null;

create table app.audit_log (
  id         bigserial primary key,
  actor_id   uuid,
  action     text not null, -- 'post.publish', 'staff.role_change', 'student.view' …
  target     text,
  data       jsonb not null default '{}',
  created_at timestamptz not null default now()
);

-- +goose Down
-- Drops every app table but keeps the schema (goose's version table lives there).
-- +goose StatementBegin
do $$ declare r record; begin
  for r in select tablename from pg_tables where schemaname = 'app' and tablename <> 'goose_db_version' loop
    execute format('drop table if exists app.%I cascade', r.tablename);
  end loop;
end $$;
-- +goose StatementEnd
drop function if exists app.touch_updated_at();
