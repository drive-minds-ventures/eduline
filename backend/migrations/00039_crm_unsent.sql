-- +goose Up
-- Changes staff saved in the dashboard that Bitrix24 doesn't have yet (CRM_SAVE_FIRST, internal/crmsync/save.go).
-- A row goes once Bitrix24 has the change; app.audit_log keeps the history.
create table app.crm_unsent (
  id             bigserial primary key,          -- a record's changes are sent in this order
  entity_type_id int not null,
  item_id        bigint not null,
  contact_id     bigint,                         -- the student, to send everything of theirs at once
  fields         jsonb not null default '{}',    -- as crm.item.update / crm.contact.update takes them
  comment        text not null default '',       -- or a timeline comment
  stage_before   text,                           -- where the record was when this change was saved
  account_id     uuid references app.accounts (id) on delete set null,
  via            text not null check (via in ('person', 'webhook')),
  action         text not null,                  -- as in app.audit_log
  log            jsonb not null,                 -- crm.LogData
  status         text not null default 'waiting' check (status in ('waiting', 'refused')),
  error          text not null default '',       -- why Bitrix24 refused it, or the last failed try
  attempts       int not null default 0,
  next_try       timestamptz not null default now(),
  claimed_until  timestamptz,                    -- a worker is sending it
  created_at     timestamptz not null default now()
);
create index crm_unsent_record_idx on app.crm_unsent (entity_type_id, item_id, id);
create index crm_unsent_contact_idx on app.crm_unsent (contact_id);

-- +goose Down
drop table app.crm_unsent;
