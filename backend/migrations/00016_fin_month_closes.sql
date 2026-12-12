-- +goose Up
-- Month close: the branch's accountant closes a month once it is checked against the bank, and only an admin reopens
-- it (with a reason, in the audit log). Closing a month closes every month before it. Anything dated in a closed month
-- that arrives later (a ledger line, a payment, a budget paid, a contract signed or cancelled) is dated the first day
-- of the first open month instead, so reports for closed months stop changing.
create table app.fin_month_closes (
  branch    text not null check (branch in ('mn', 'kr')),
  month     date not null check (extract(day from month) = 1),
  closed_by uuid references app.accounts (id),
  closed_at timestamptz not null default now(),
  primary key (branch, month)
);

-- fin_open_day: the day itself when its month is open; otherwise the first day of the branch's first open month.
-- +goose StatementBegin
create function app.fin_open_day(p_branch text, p_day date) returns date language sql stable as $$
  select case when t.first_open is not null and p_day < t.first_open then t.first_open else p_day end
  from (select (max(month) + interval '1 month')::date as first_open from app.fin_month_closes where branch = p_branch) t
$$;
-- +goose StatementEnd

-- +goose Down
drop function app.fin_open_day(text, date);
drop table app.fin_month_closes;
