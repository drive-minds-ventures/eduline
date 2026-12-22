-- +goose Up
-- The numbers of the contracts Bitrix24 made (crm/contract_numbers.go), copied from its document generator: one row per
-- generated contract. The contract itself prints the year and the deal's number; "number" is Bitrix24's own running
-- number for the document (2026/1305). Only these are copied, nothing of what the contract says about the student.
create table app.contract_bitrix_numbers (
  id          bigint primary key, -- the document's id in Bitrix24
  deal_id     bigint not null,    -- Bitrix24's number of the deal
  template_id text not null,
  number      text not null,
  made_at     timestamptz not null
);
create index contract_bitrix_numbers_deal_idx on app.contract_bitrix_numbers (deal_id, id desc);

-- +goose Down
drop table app.contract_bitrix_numbers;
