-- +goose Up
-- The columns the teams kept in their spreadsheets that a deal has no field for: admission round and exam fee per
-- school, new or transfer, the parent's phone, the payments received (crm/own_values.go; the list is
-- apps/admin/shared/ownFields.ts). They are kept here only and never sent to Bitrix24. One row per filled cell.
create table app.crm_own_values (
  deal_id    bigint not null,
  field      text not null,
  value      text not null check (value <> ''),
  updated_by uuid references app.accounts (id) on delete set null,
  updated_at timestamptz not null default now(),
  primary key (deal_id, field)
);

-- +goose Down
drop table app.crm_own_values;
