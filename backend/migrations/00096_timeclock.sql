-- +goose Up
/* Clock in and clock out on the staff dashboard (finance/clock.go). The hours fill the payroll's hours
   (fin_timesheets) when the accountant asks for them; nothing here changes an approved payroll. */

-- Where people may clock in and out. Only admins add or change places.
create table app.clock_places (
  id         uuid primary key default gen_random_uuid(),
  name       text not null,
  lat        double precision not null check (lat between -90 and 90),
  lng        double precision not null check (lng between -180 and 180),
  radius_m   int not null check (radius_m between 20 and 5000),
  active     boolean not null default true,
  updated_by uuid references app.accounts (id),
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now()
);
create trigger clock_places_touch before update on app.clock_places for each row execute function app.touch_updated_at();

-- One stretch of work. The person's coordinates are never stored: only which place was nearest, how far they were
-- from it and how exact the browser said that was.
create table app.clock_shifts (
  id               bigserial primary key,
  account_id       uuid not null references app.accounts (id) on delete cascade,
  branch           text not null check (branch in ('mn', 'kr')),   -- whose clock and payroll it follows
  work_date        date not null,                                  -- the day it started, in the branch's time
  started_at       timestamptz not null,
  ended_at         timestamptz check (ended_at > started_at),
  start_status     text not null check (start_status in ('ok', 'outside', 'unsure', 'no_location', 'manual')),
  start_place_id   uuid references app.clock_places (id),
  start_distance_m int,
  start_accuracy_m int,
  start_reason     text not null default '',
  end_status       text check (end_status in ('ok', 'outside', 'unsure', 'no_location', 'manual')),
  end_place_id     uuid references app.clock_places (id),
  end_distance_m   int,
  end_accuracy_m   int,
  end_reason       text not null default '',
  needs_check      boolean not null default false,                 -- not counted until someone else has looked at it
  removed_at       timestamptz,
  created_at       timestamptz not null default now()
);
create unique index clock_shifts_one_open on app.clock_shifts (account_id) where ended_at is null and removed_at is null;
create index clock_shifts_person on app.clock_shifts (account_id, work_date);
create index clock_shifts_date on app.clock_shifts (work_date);
create index clock_shifts_check on app.clock_shifts (branch) where needs_check and removed_at is null;

-- Who corrected, confirmed, added or removed a shift, why, and the times it had before.
create table app.clock_changes (
  id          bigserial primary key,
  shift_id    bigint not null references app.clock_shifts (id) on delete cascade,
  action      text not null check (action in ('add', 'edit', 'confirm', 'remove', 'forgotten')),
  by_account  uuid references app.accounts (id) on delete set null,
  at          timestamptz not null default now(),
  reason      text not null default '',
  old_started timestamptz,
  old_ended   timestamptz
);
create index clock_changes_shift on app.clock_changes (shift_id, id);

-- +goose Down
drop table app.clock_changes;
drop table app.clock_shifts;
drop table app.clock_places;
