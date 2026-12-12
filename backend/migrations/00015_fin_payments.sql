-- +goose Up
-- Money that actually moved: a fee received, a budget item or a payroll paid out, or anything else staff record.
-- The cash report reads this table, so its totals can be matched line by line to the bank statement. A mistake is
-- voided with a reason, never deleted.
create table app.fin_payments (
  id                bigserial primary key,
  branch            text not null check (branch in ('mn', 'kr')),
  direction         text not null check (direction in ('in', 'out')),
  kind              text not null check (kind in ('fee', 'refund', 'budget', 'payroll', 'other')),
  amount            numeric(14, 2) not null check (amount > 0),
  currency          text not null,
  paid_on           date not null,
  method            text not null default '' check (method in ('', 'bank', 'cash', 'card', 'qpay', 'other')),
  reference         text not null default '',
  description       text not null default '',
  bitrix_deal_id    bigint,
  budget_request_id bigint references app.fin_budget_requests (id),
  payroll_run_id    bigint references app.fin_payroll_runs (id),
  note              text not null default '',
  created_by        uuid references app.accounts (id),
  created_at        timestamptz not null default now(),
  voided_at         timestamptz,
  voided_by         uuid references app.accounts (id),
  void_reason       text not null default ''
);
create index fin_payments_day_idx on app.fin_payments (branch, paid_on) where voided_at is null;
create index fin_payments_deal_idx on app.fin_payments (bitrix_deal_id) where bitrix_deal_id is not null;

-- +goose Down
drop table app.fin_payments;
