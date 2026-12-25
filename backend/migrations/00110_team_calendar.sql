-- +goose Up
-- Dates a consultant puts on their team's calendar: an interview, an exam, a result, a tuition deadline, for one student
-- or for a whole school (calendar/teamdates.go). Bitrix24 has no such fields for Seoul. Students never see them.
create table app.team_dates (
  id             uuid primary key default gen_random_uuid(),
  team           text not null check (team <> ''),
  kind           text not null check (kind in ('interview', 'exam', 'result', 'tuition', 'other')),
  day            date not null,
  at_min         int check (at_min between 0 and 1439),   -- minutes after midnight on the team's clock; null = all day
  school         text not null default '',
  title          text not null default '',
  note           text not null default '',
  entity_type_id int,                                     -- the student's card, when it is about one student
  item_id        bigint,
  student        text not null default '',
  created_by     uuid references app.accounts (id) on delete set null,
  created_at     timestamptz not null default now(),
  updated_at     timestamptz not null default now(),
  removed_at     timestamptz,
  check ((entity_type_id is null) = (item_id is null)),
  check (school <> '' or item_id is not null or title <> '')
);
create trigger team_dates_touch before update on app.team_dates for each row execute function app.touch_updated_at();
create index team_dates_day on app.team_dates (team, day) where removed_at is null;
create index team_dates_item on app.team_dates (entity_type_id, item_id) where removed_at is null;

-- A changed working day is in the clock of the person who changed it. Every row so far was typed in Ulaanbaatar's.
alter table app.staff_days add column tz text not null default 'Asia/Ulaanbaatar';

-- +goose Down
alter table app.staff_days drop column tz;
drop table app.team_dates;
