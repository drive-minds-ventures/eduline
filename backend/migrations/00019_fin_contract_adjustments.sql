-- +goose Up
-- A Bitrix24 amount change to a contract signed in a closed month: the closed month keeps the income it showed, and
-- the difference is booked on the first open day instead (a currency change is the old amount out, the new one in).
create table app.fin_contract_adjustments (
  id          bigserial primary key,
  contract_id bigint not null references app.fin_contracts (id) on delete cascade,
  on_date     date not null,
  amount      numeric(14, 2) not null,
  currency    text not null,
  created_at  timestamptz not null default now()
);
create index fin_contract_adjustments_contract_idx on app.fin_contract_adjustments (contract_id);
create index fin_contract_adjustments_day_idx on app.fin_contract_adjustments (on_date);

-- +goose Down
drop table app.fin_contract_adjustments;
