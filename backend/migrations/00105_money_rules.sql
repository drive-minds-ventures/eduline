-- +goose Up
-- How a refund's amount was worked out (crm/refunds.go): the case, the answers, the steps and what the person decided.
-- Bitrix24's refund item (smart process 1080) only has a field for the amount.
create table app.refund_workings (
  item_id     bigint primary key,                 -- the 1080 item
  rule        jsonb not null,                     -- the rule as it was then, so a later change doesn't touch this refund
  answers     jsonb not null,
  working     jsonb not null,
  suggested   numeric(14,2) not null,
  amount      numeric(14,2) not null check (amount >= 0),
  currency    text not null check (currency in ('MNT', 'KRW')),
  reason      text not null default '',           -- why another amount than the suggested one
  worked_by   uuid references app.accounts (id) on delete set null,
  worked_at   timestamptz not null default now(),
  check (amount = suggested or reason <> '')
);

-- When a contract's bonus is earned is now a setting per team (finance/bonus_rules.go), and 'paid' (the day the fee was
-- received) is one more choice. bonus_on_cancel: whether cancelling the contract takes the bonus back, as the setting
-- said when it was cancelled.
alter table app.fin_contracts drop constraint fin_contracts_bonus_basis_check;
alter table app.fin_contracts add constraint fin_contracts_bonus_basis_check check (bonus_basis in ('signed', 'paid', 'visa'));
alter table app.fin_contracts add column bonus_on_cancel boolean not null default true;
-- D4's bonus waits for the visa too, like D2 Mongolia's (Cyberio, 25 Dec 2026), unless the month it was signed in is
-- already paid out or closed.
update app.fin_contracts c set bonus_basis = 'visa'
where c.source = 'bitrix' and c.team = 'd4mn' and c.cancelled_at is null and c.bonus_basis = 'signed'
  and not exists (select 1 from app.fin_payroll_runs r where r.branch = 'mn' and r.status in ('approved', 'paid')
                  and r.month >= date_trunc('month', c.signed_at at time zone 'Asia/Ulaanbaatar')::date)
  and not exists (select 1 from app.fin_month_closes m where m.branch = 'mn'
                  and m.month >= date_trunc('month', c.signed_at at time zone 'Asia/Ulaanbaatar')::date);
-- Seoul's bonus is taken back in one case only, and a cancelled contract isn't it. What an approved payroll has already
-- taken back stays.
update app.fin_contracts c set bonus_on_cancel = false
where c.team = 'd2kr' and c.cancelled_at is not null
  and not exists (select 1 from app.fin_payroll_runs r where r.branch = 'kr' and r.status in ('approved', 'paid')
                  and r.month >= date_trunc('month', c.cancelled_at at time zone 'Asia/Seoul')::date)
  and not exists (select 1 from app.fin_month_closes m where m.branch = 'kr'
                  and m.month >= date_trunc('month', c.cancelled_at at time zone 'Asia/Seoul')::date);

-- Pay days: a payroll can leave the bank in parts (Mongolia: the 5th and the 20th). payouts is set when the payroll is
-- approved; null = one payment, as before. payout: which part a payment covered, null = the whole.
alter table app.fin_payroll_runs add column payouts jsonb;
alter table app.fin_payments add column payout smallint;

-- The overtime rate is one company setting now (finance/policy.go). 1.5 is what the pay rule form filled in, so those
-- follow the setting (0); another number somebody typed stays that person's own. No number paid the plain wage: 1.
update app.fin_pay_rules set rule = jsonb_set(rule, '{overtimeMultiplier}', '1') where coalesce((rule ->> 'overtimeMultiplier')::numeric, 0) = 0;
update app.fin_pay_rules set rule = jsonb_set(rule, '{overtimeMultiplier}', '0') where (rule ->> 'overtimeMultiplier')::numeric = 1.5;

-- Mongolia's mediation fees as the visa records in Bitrix24 show them (finance/mediation.go): their own lines in the
-- income report, on the day they became due and on the day they were paid. Amounts include VAT.
create table app.fin_mediation_fees (
  deal_id     bigint primary key,
  item_id     bigint not null,
  team        text not null,
  currency    text not null default 'MNT',
  agreed_on   date not null,
  amount      numeric(14,2) not null check (amount > 0),
  paid_on     date,
  paid_amount numeric(14,2),
  gone_on     date,                               -- taken back in Bitrix24, unpaid, after its month was closed
  synced_at   timestamptz not null default now(),
  check ((paid_on is null) = (paid_amount is null))
);

-- +goose Down
update app.fin_pay_rules set rule = jsonb_set(rule, '{overtimeMultiplier}', '1.5') where rule ->> 'overtimeMultiplier' = '0';
drop table app.fin_mediation_fees;
alter table app.fin_payments drop column payout;
alter table app.fin_payroll_runs drop column payouts;
update app.fin_contracts set bonus_basis = 'signed' where bonus_basis = 'paid';
alter table app.fin_contracts drop column bonus_on_cancel;
alter table app.fin_contracts drop constraint fin_contracts_bonus_basis_check;
alter table app.fin_contracts add constraint fin_contracts_bonus_basis_check check (bonus_basis in ('signed', 'visa'));
drop table app.refund_workings;
