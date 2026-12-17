-- +goose Up
-- Our own copy of the Bitrix24 CRM without the Customer Center, kept current by internal/crmsync (CRM_MIRROR=1). Nothing reads it yet: the
-- dashboard still reads Bitrix24 until the copy has proved itself (docs/ARCHITECTURE.md, "CRM copy").
create table app.crm_records (
  entity_type_id int not null,                   -- 2 deal, 3 contact, else the smart process
  id             bigint not null,                -- Bitrix24's id
  fields         jsonb not null,                 -- as crm.item.list (contacts: crm.contact.list) returns them, without the Never fields
  comments       jsonb not null default '[]',    -- the newest 50 timeline comments, newest first
  updated_at     timestamptz not null,           -- Bitrix24's update time: an older copy never replaces a newer one
  deleted_at     timestamptz,                    -- when we saw it was gone from Bitrix24
  synced_at      timestamptz not null default now(),
  primary key (entity_type_id, id)
);

-- Stages, field definitions, staff and list options, as Bitrix24 returns them.
create table app.crm_reference (
  key       text primary key, -- stages:<ENTITY_ID> | fields:<entityTypeId> | users | list:<iblockId>
  data      jsonb not null,
  synced_at timestamptz not null default now()
);

create table app.crm_sync_state (
  entity_type_id int primary key, -- 0 = app.crm_reference
  checked_at     timestamptz,     -- every change before this is in our copy
  full_at        timestamptz,     -- the last comparison of every record; null = the first import hasn't finished
  differences    int,             -- records that comparison found wrong: what the webhook and the 15-minute check missed
  error          text
);

-- Records Bitrix24 says changed that our copy hasn't read again yet.
alter table app.crm_record_changes add column pending boolean not null default false;
create index crm_record_changes_pending_idx on app.crm_record_changes (at) where pending;

-- +goose Down
drop index app.crm_record_changes_pending_idx;
alter table app.crm_record_changes drop column pending;
drop table app.crm_sync_state;
drop table app.crm_reference;
drop table app.crm_records;
