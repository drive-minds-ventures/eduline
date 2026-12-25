-- +goose Up
-- Register and passport numbers typed on our side stay here (crm/secret_writes.go): what Bitrix24 still has never
-- replaces them.
alter table app.crm_secrets add column if not exists ours boolean not null default false;

-- When an alert may go out (platform/alerts). Null in rows from before: they go by their source and route.
alter table app.notifications
    add column alert_kind text,            -- alerts.Kinds; null = worked out from source and data
    add column about      jsonb,           -- {"et":1042,"id":7,"stage":"…"}: dropped once the record is elsewhere
    add column expires_at timestamptz,     -- no use after this (a reminder of a date that has passed)
    add column send_after timestamptz,     -- waiting for working hours until then
    add column claimed_at timestamptz;     -- a worker is sending it now
create index notifications_waiting_idx on app.notifications (send_after) where push_status = 'pending' and send_after is not null;

-- A visa refused or a school's no: the student sees "your consultant would like to talk with you" until the
-- consultant has (crm/result_talks.go).
create table app.result_talks (
    entity_type_id integer not null,
    item_id        bigint not null,             -- our number for the record
    stage_id       text not null,
    created_at     timestamptz not null default now(),
    talked_at      timestamptz,
    talked_by      uuid references app.accounts (id) on delete set null,
    emails         jsonb not null default '[]', -- crm.email jobs about it, sent once talked
    primary key (entity_type_id, item_id, stage_id)
);

-- When something began, for rules that must leave what happened before them alone.
create table app.since (name text primary key, at timestamptz not null default now());
insert into app.since (name) values ('result_talks');

-- Reminders of payments and key dates that went out: one per person, thing and date (crm/reminders.go).
create table app.reminders_sent (
    account_id uuid not null references app.accounts (id) on delete cascade,
    key        text not null,
    due_on     date not null,
    sent_at    timestamptz not null default now(),
    primary key (account_id, key, due_on)
);

-- +goose Down
drop table if exists app.reminders_sent;
drop table if exists app.since;
drop table if exists app.result_talks;
drop index if exists app.notifications_waiting_idx;
alter table app.notifications drop column if exists alert_kind, drop column if exists about, drop column if exists expires_at,
    drop column if exists send_after, drop column if exists claimed_at;
alter table app.crm_secrets drop column if exists ours;
