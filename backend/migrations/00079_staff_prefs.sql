-- +goose Up
-- Each staff member's own dashboard: how it looks, their home page, sidebar, alerts and private stars and notes.
-- prefs is one JSON object with a key per area (look, home, nav, ...); only the dashboard reads what is inside.
create table app.staff_prefs (
  account_id uuid primary key references app.accounts (id) on delete cascade,
  prefs      jsonb not null default '{}'::jsonb check (jsonb_typeof(prefs) = 'object'),
  updated_at timestamptz not null default now()
);

-- Pictures for a person's own dashboard. A background is only theirs; an avatar is shown to the other staff.
-- Small (the browser shrinks them first) and few, so they live here and work without the object storage.
create table app.staff_photos (
  id           uuid primary key default gen_random_uuid(),
  account_id   uuid not null references app.accounts (id) on delete cascade,
  kind         text not null check (kind in ('background', 'avatar')),
  content_type text not null,
  data         bytea not null check (octet_length(data) <= 3145728),
  created_at   timestamptz not null default now()
);
create index staff_photos_account_idx on app.staff_photos (account_id);

-- A look sent to a colleague (to_id), or a team's starting look (team), set by its manager.
create table app.staff_looks (
  id         uuid primary key default gen_random_uuid(),
  from_id    uuid not null references app.accounts (id) on delete cascade,
  to_id      uuid references app.accounts (id) on delete cascade,
  team       text,
  name       text not null,
  look       jsonb not null check (jsonb_typeof(look) = 'object'),
  created_at timestamptz not null default now(),
  check ((to_id is null) <> (team is null))
);
create index staff_looks_to_idx on app.staff_looks (to_id) where to_id is not null;
create unique index staff_looks_team_idx on app.staff_looks (team) where team is not null;

-- +goose Down
drop table app.staff_looks;
drop table app.staff_photos;
drop table app.staff_prefs;
