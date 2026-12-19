-- +goose Up
-- The staff calendar (internal/modules/calendar): a consultant's changed working days, their own events, and meetings students book.
-- Bitrix24 dates (deadlines, interviews, flights) are not copied here: the dashboard reads them from the CRM.
create extension if not exists btree_gist; -- trusted since Postgres 13: the database owner may create it

-- Everyone works Mon–Fri 09:00–17:00 Mongolian time (calendar.defaultDay); a row changes one date only
create table app.staff_days (
  staff_id   uuid not null references app.accounts (id) on delete cascade,
  day        date not null,
  start_min  int not null check (start_min between 0 and 1440), -- minutes after midnight, Asia/Ulaanbaatar
  end_min    int not null check (end_min <= 1440),
  check ((start_min = 0 and end_min = 0) or end_min > start_min), -- 0, 0 = a day off
  primary key (staff_id, day)
);

create table app.calendar_events (
  id          uuid primary key default gen_random_uuid(),
  staff_id    uuid not null references app.accounts (id) on delete cascade,
  kind        text not null check (kind in ('meeting', 'busy', 'note')), -- meeting and busy block booking; a note doesn't
  title       text not null default '',
  note        text not null default '',
  location    text not null default '',
  starts_at   timestamptz not null,
  ends_at     timestamptz not null,
  all_day     boolean not null default false,
  student_id  uuid references app.students (account_id) on delete cascade, -- the student who booked a meeting
  status      text not null default 'active' check (status in ('active', 'cancelled')),
  created_by  uuid references app.accounts (id) on delete set null,
  created_at  timestamptz not null default now(),
  check (ends_at > starts_at),
  -- Two students can't book the same time, even at the same moment
  exclude using gist (staff_id with =, tstzrange(starts_at, ends_at) with &&) where (status = 'active' and kind <> 'note')
);
create index calendar_events_student_idx on app.calendar_events (student_id, starts_at) where student_id is not null;

-- +goose Down
drop table app.calendar_events;
drop table app.staff_days;
