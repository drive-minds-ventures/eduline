-- +goose Up
/* ───────────── Module 7: the staff dashboard's own data (moved from Cloudflare D1) ─────────────
   Student information stays in Bitrix24. These tables hold only what Bitrix24 has no field for:
   which Bitrix24 teams a staff member works in, saved list views, per-record notes the dashboard keeps,
   per-university steps, test students, the last change Bitrix24 reported, and people's Bitrix24 sign-ins. */

-- The dashboard's teams and role sit beside the app-admin role: role = what you may do in the app admin
-- (admin | consultant | editor | viewer), dashboard_role = what you may do with Bitrix24 records.
alter table app.staff_members
  add column teams          text[] not null default '{}', -- team ids from apps/admin/shared/teams.ts
  add column dashboard_role text not null default 'staff'
    check (dashboard_role in ('staff', 'accountant', 'manager', 'admin')),
  add column lang           text check (lang in ('mn', 'en', 'ko')),
  add column updated_at     timestamptz not null default now();
create trigger staff_members_touch before update on app.staff_members for each row execute function app.touch_updated_at();

create index audit_log_actor_idx on app.audit_log (actor_id, created_at desc);
create index audit_log_target_idx on app.audit_log (target, created_at desc);

-- Saved filters and columns (Advanced mode). audience: other teams a shared view is also shown to.
create table app.crm_views (
  id          bigserial primary key,
  owner_id    uuid not null references app.accounts (id) on delete cascade,
  team        text not null default '',
  name        text not null,
  config      jsonb not null,
  shared      boolean not null default false,
  audience    text[] not null default '{}',
  created_at  timestamptz not null default now()
);
create index crm_views_owner_idx on app.crm_views (owner_id);
create index crm_views_team_idx on app.crm_views (team) where shared;

-- Things the dashboard keeps about a Bitrix24 record (exam step, material ticks, admissions details, fee, later).
create table app.crm_extras (
  entity_type_id int not null,
  item_id        bigint not null,
  key            text not null,
  value          jsonb not null,
  updated_by     text not null,
  updated_at     timestamptz not null default now(),
  primary key (entity_type_id, item_id, key)
);
create index crm_extras_key_idx on app.crm_extras (key);

-- Per university: the order of its application steps and the extra documents it asks for.
create table app.crm_school_prefs (
  school_key  text primary key,
  steps       jsonb,
  materials   jsonb,
  updated_by  text not null,
  updated_at  timestamptz not null default now()
);

-- Test students made from Admin → Test students, so they can be found and removed.
create table app.crm_test_records (
  id             bigserial primary key,
  created_by     text not null,
  created_at     timestamptz not null default now(),
  entity_type_id int not null,
  item_id        bigint not null,
  contact_id     bigint,
  title          text not null,
  removed_at     timestamptz
);

-- Last time Bitrix24 told us a record changed (outbound events), so open lists can refresh.
create table app.crm_record_changes (
  entity_type_id int not null,
  item_id        bigint not null,
  event          text not null,
  at             timestamptz not null default now(),
  primary key (entity_type_id, item_id)
);

-- Each person's Bitrix24 sign-in (OAuth), sealed with CRM_TOKEN_KEY, so changes are made as them.
create table app.crm_bitrix_tokens (
  account_id     uuid primary key references app.accounts (id) on delete cascade,
  bitrix_user_id bigint not null,
  access_sealed  text not null,
  refresh_sealed text not null,
  expires_at     timestamptz not null,
  refreshed_at   timestamptz not null default now()
);

-- +goose Down
drop table app.crm_bitrix_tokens;
drop table app.crm_record_changes;
drop table app.crm_test_records;
drop table app.crm_school_prefs;
drop table app.crm_extras;
drop table app.crm_views;
drop index app.audit_log_target_idx;
drop index app.audit_log_actor_idx;
drop trigger staff_members_touch on app.staff_members;
alter table app.staff_members drop column updated_at, drop column lang, drop column dashboard_role, drop column teams;
