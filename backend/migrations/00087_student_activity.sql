-- +goose Up
-- What students do in the app, for staff: the bell in the dashboard and the history on the student's card
-- (crm/activity.go). data holds only what the line says (names of universities, papers and forms, a meeting's time),
-- never answers or files. staff: the Bitrix24 users who hear of it, decided when it happened; empty = history only.
-- at moves when a later action joins the row (ten papers sent in a row are one line); started_at doesn't.
create table app.student_activity (
  id         bigint generated always as identity primary key,
  student_id uuid not null references app.accounts (id) on delete cascade,
  kind       text not null,
  data       jsonb not null default '{}',
  deal_id    bigint,
  staff      bigint[] not null default '{}',
  started_at timestamptz not null default now(),
  at         timestamptz not null default now()
);
create index student_activity_student on app.student_activity (student_id, at desc);
create index student_activity_staff on app.student_activity using gin (staff);

-- When each person last opened the bell: what is newer is unread.
create table app.staff_activity_seen (
  bitrix_user_id bigint primary key,
  seen_at        timestamptz not null
);

-- +goose Down
drop table app.staff_activity_seen;
drop table app.student_activity;
