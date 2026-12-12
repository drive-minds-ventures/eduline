-- +goose Up
-- When an admin reopens an approved payroll, the version that was approved is kept here before it can be recalculated,
-- so what was signed off (and by whom) is never lost.
create table app.fin_payroll_history (
  id           bigserial primary key,
  run_id       bigint not null references app.fin_payroll_runs (id) on delete cascade,
  branch       text not null,
  month        date not null,
  lines        jsonb not null,
  totals       jsonb not null,
  calculated_by uuid references app.accounts (id),
  calculated_at timestamptz not null,
  approved_by  uuid references app.accounts (id),
  approved_at  timestamptz,
  reopened_by  uuid references app.accounts (id),
  reopened_at  timestamptz not null default now(),
  reason       text not null default ''
);
create index fin_payroll_history_run_idx on app.fin_payroll_history (run_id, reopened_at);

-- +goose Down
drop table app.fin_payroll_history;
