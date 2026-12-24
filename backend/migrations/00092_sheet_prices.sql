-- +goose Up
-- The price list of the Seoul team's spreadsheet (its page 전형료): what each university's exam and our service cost, by
-- degree. The table's payments tab works out the fees from it (apps/admin/shared/sheetMoney.ts), and what someone types
-- in a cell wins. Managers fill it in from the spreadsheet in the dashboard; nothing here goes to Bitrix24, and the fee
-- on a contract still comes from app.contract_prices.
create table app.crm_sheet_prices (
  school_key    text primary key,          -- the university's name without spaces and signs (universityKey in web/university.ts)
  name          text not null,
  name_ko       text not null default '',  -- its name in the spreadsheet
  exam_ug       numeric(12, 2),            -- null: the list doesn't say
  exam_grad     numeric(12, 2),
  service_ug    numeric(12, 2),
  service_grad  numeric(12, 2),
  updated_by    uuid references app.accounts (id) on delete set null,
  updated_at    timestamptz not null default now()
);
-- The rules beside the list: second and later universities, a cancelled contract. One row.
create table app.crm_sheet_rules (
  id         boolean primary key default true check (id),
  value      jsonb not null,
  updated_by uuid references app.accounts (id) on delete set null,
  updated_at timestamptz not null default now()
);

-- A manager's correction of an answer the student's card gives (university lists): it goes before the card's.
alter table app.uni_answers add column over boolean not null default false;

-- +goose Down
alter table app.uni_answers drop column over;
drop table app.crm_sheet_rules;
drop table app.crm_sheet_prices;
