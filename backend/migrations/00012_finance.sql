-- +goose Up
/* ───────────── Module: finance (the staff dashboard's accounting side) ─────────────
   Internal to the website: nothing here is written to Bitrix24. Bitrix24 is only read, to learn which contracts
   were signed and cancelled (fin_contracts). Every change is also written to app.audit_log with who made it.

   Rules are versioned, never edited: a change adds a row that applies from a month on. A month's payroll uses
   the newest row whose effective month is on or before it, and an approved payroll keeps a full snapshot of the
   rules and contracts it used, so a past month always reads back exactly as it was paid. */

-- Everyone the company pays. Linked to a dashboard account when the person has one (the Seoul accountant, the
-- consultants) and to their Bitrix24 user, which is how signed contracts are credited to them.
create table app.fin_employees (
  id             uuid primary key default gen_random_uuid(),
  account_id     uuid unique references app.accounts (id) on delete set null,
  name           text not null,
  branch         text not null check (branch in ('mn', 'kr')),
  position       text not null default '',
  teams          text[] not null default '{}',   -- team ids from apps/admin/shared/teams.ts
  bitrix_user_id bigint,
  active         boolean not null default true,
  created_at     timestamptz not null default now(),
  updated_at     timestamptz not null default now()
);
create unique index fin_employees_bitrix_idx on app.fin_employees (bitrix_user_id) where bitrix_user_id is not null;
create trigger fin_employees_touch before update on app.fin_employees for each row execute function app.touch_updated_at();

-- Wage, overtime, lateness and deduction rules (rule: see finance/engine.go PayRule).
create table app.fin_pay_rules (
  id              bigserial primary key,
  employee_id     uuid not null references app.fin_employees (id) on delete cascade,
  effective_month date not null check (extract(day from effective_month) = 1),
  rule            jsonb not null,
  note            text not null default '',
  created_by      uuid references app.accounts (id),
  created_at      timestamptz not null default now()
);
create index fin_pay_rules_idx on app.fin_pay_rules (employee_id, effective_month desc, id desc);

-- Bonus plans: tiers per student signed, by the person or by their teams (plan: finance/engine.go BonusPlan).
create table app.fin_bonus_plans (
  id              bigserial primary key,
  employee_id     uuid not null references app.fin_employees (id) on delete cascade,
  effective_month date not null check (extract(day from effective_month) = 1),
  plan            jsonb not null,
  note            text not null default '',
  created_by      uuid references app.accounts (id),
  created_at      timestamptz not null default now()
);
create index fin_bonus_plans_idx on app.fin_bonus_plans (employee_id, effective_month desc, id desc);

-- A month's quota for one part of someone's plan, when it differs from the plan's own quota.
create table app.fin_quotas (
  employee_id uuid not null references app.fin_employees (id) on delete cascade,
  month       date not null check (extract(day from month) = 1),
  part_id     text not null,
  quota       int not null check (quota >= 0),
  updated_by  uuid references app.accounts (id),
  updated_at  timestamptz not null default now(),
  primary key (employee_id, month, part_id)
);

-- Hours and lateness per person and month (typed in or imported from the attendance export).
create table app.fin_timesheets (
  employee_id      uuid not null references app.fin_employees (id) on delete cascade,
  month            date not null check (extract(day from month) = 1),
  regular_hours    numeric(7, 2) not null default 0 check (regular_hours >= 0),
  overtime_hours   numeric(7, 2) not null default 0 check (overtime_hours >= 0),
  late_minutes     int not null default 0 check (late_minutes >= 0),
  late_count       int not null default 0 check (late_count >= 0),
  absent_days      numeric(5, 2) not null default 0 check (absent_days >= 0),
  other_additions  bigint not null default 0 check (other_additions >= 0),
  other_deductions bigint not null default 0 check (other_deductions >= 0),
  note             text not null default '',
  updated_by       uuid references app.accounts (id),
  updated_at       timestamptz not null default now(),
  primary key (employee_id, month)
);

-- Signed contracts, read from Bitrix24 (the deal reached its pipeline's success stage) or added by hand.
-- cancelled_at: the deal later dropped to a failure stage (or the accountant marked it). A cancellation reverses
-- the bonus in the month it happens (finance/engine.go Reversal).
create table app.fin_contracts (
  id             bigserial primary key,
  source         text not null check (source in ('bitrix', 'manual')),
  bitrix_deal_id bigint unique,
  category_id    int,
  team           text not null,
  title          text not null default '',
  bitrix_user_id bigint,                      -- who signed it (the deal's responsible person)
  employee_id    uuid references app.fin_employees (id) on delete set null, -- overrides bitrix_user_id
  amount         numeric(14, 2) not null default 0,
  currency       text not null default '',
  signed_at      timestamptz not null,
  cancelled_at   timestamptz,
  cancel_reason  text not null default '',
  excluded       boolean not null default false, -- the accountant left it out of bonuses (with a note)
  note           text not null default '',
  synced_at      timestamptz,
  created_at     timestamptz not null default now(),
  updated_at     timestamptz not null default now()
);
create index fin_contracts_signed_idx on app.fin_contracts (signed_at);
create index fin_contracts_cancelled_idx on app.fin_contracts (cancelled_at) where cancelled_at is not null;
create trigger fin_contracts_touch before update on app.fin_contracts for each row execute function app.touch_updated_at();

-- One payroll per branch and month: draft (recalculated freely) → approved (locked) → paid.
create table app.fin_payroll_runs (
  id            bigserial primary key,
  branch        text not null check (branch in ('mn', 'kr')),
  month         date not null check (extract(day from month) = 1),
  status        text not null check (status in ('draft', 'approved', 'paid')),
  lines         jsonb not null,          -- []PayLine, with the rules and contract ids each used
  totals        jsonb not null,          -- per currency
  calculated_by uuid references app.accounts (id),
  calculated_at timestamptz not null default now(),
  approved_by   uuid references app.accounts (id),
  approved_at   timestamptz,
  paid_by       uuid references app.accounts (id),
  paid_at       timestamptz,
  unique (branch, month)
);

-- Budget requests: a team manager asks → the branch manager approves → the accountant pays.
create table app.fin_budget_requests (
  id           bigserial primary key,
  branch       text not null check (branch in ('mn', 'kr')),
  team         text not null default '',
  category     text not null,
  title        text not null,
  description  text not null default '',
  vendor       text not null default '',
  amount       numeric(14, 2) not null check (amount > 0),
  currency     text not null,
  needed_by    date,
  status       text not null check (status in ('pending', 'approved', 'paid', 'rejected', 'withdrawn')),
  requested_by uuid not null references app.accounts (id),
  paid_amount  numeric(14, 2),
  paid_on      date,
  created_at   timestamptz not null default now(),
  updated_at   timestamptz not null default now()
);
create index fin_budget_requests_status_idx on app.fin_budget_requests (status, branch);
create trigger fin_budget_requests_touch before update on app.fin_budget_requests for each row execute function app.touch_updated_at();

-- Every step a budget request took (who, what, a note). Never edited.
create table app.fin_budget_events (
  id         bigserial primary key,
  request_id bigint not null references app.fin_budget_requests (id) on delete cascade,
  actor_id   uuid references app.accounts (id),
  action     text not null,   -- submitted | approved | rejected | paid | withdrawn | comment
  note       text not null default '',
  at         timestamptz not null default now()
);
create index fin_budget_events_idx on app.fin_budget_events (request_id, at);

-- Income and expenses the accountant enters by hand (anything not already a budget request, payroll or contract).
create table app.fin_ledger (
  id          bigserial primary key,
  branch      text not null check (branch in ('mn', 'kr')),
  team        text not null default '',
  on_date     date not null,
  direction   text not null check (direction in ('income', 'expense')),
  category    text not null,
  amount      numeric(14, 2) not null check (amount > 0),
  currency    text not null,
  description text not null default '',
  created_by  uuid references app.accounts (id),
  created_at  timestamptz not null default now(),
  voided_at   timestamptz,
  voided_by   uuid references app.accounts (id)
);
create index fin_ledger_date_idx on app.fin_ledger (on_date);

-- Who approves what, the categories offered, and so on: key → JSON (finance/settings.go).
create table app.fin_settings (
  key        text primary key,
  value      jsonb not null,
  updated_by uuid references app.accounts (id),
  updated_at timestamptz not null default now()
);

-- +goose Down
drop table app.fin_settings;
drop table app.fin_ledger;
drop table app.fin_budget_events;
drop table app.fin_budget_requests;
drop table app.fin_payroll_runs;
drop table app.fin_contracts;
drop table app.fin_timesheets;
drop table app.fin_quotas;
drop table app.fin_bonus_plans;
drop table app.fin_pay_rules;
drop table app.fin_employees;
