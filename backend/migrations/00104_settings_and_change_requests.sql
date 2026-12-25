-- +goose Up
-- What the company decides and changes in the dashboard (Settings → Rules): amounts, days, switches. A key without a row
-- goes by the default in the code (platform/orgset). Every change is in app.audit_log ("settings.set").
create table app.org_settings (
  key        text primary key,
  value      jsonb not null,
  updated_by uuid references app.accounts (id) on delete set null,
  updated_at timestamptz not null default now()
);

-- Changes a consultant suggests and a manager or an admin approves (platform/changereq). before and after are what the
-- kind says they are; after is applied when it is approved.
create table app.change_requests (
  id            uuid primary key default gen_random_uuid(),
  kind          text not null check (kind <> ''),
  target        text not null,              -- what it is about, e.g. a school's key
  title         text not null check (title <> ''),
  team          text not null default '',   -- whose managers decide; '' = any consultant team's manager
  before        jsonb not null default '{}',
  after         jsonb not null,
  note          text not null default '',
  status        text not null default 'pending' check (status in ('pending', 'approved', 'declined', 'withdrawn')),
  requested_by  uuid references app.accounts (id) on delete set null,
  created_at    timestamptz not null default now(),
  decided_by    uuid references app.accounts (id) on delete set null,
  decided_at    timestamptz,
  decision_note text not null default ''
);
create index change_requests_pending on app.change_requests (created_at) where status = 'pending';
create index change_requests_mine on app.change_requests (requested_by, created_at desc);

-- +goose Down
drop table app.change_requests;
drop table app.org_settings;
