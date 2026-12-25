-- +goose Up
-- The training centre is paid one class at a time: a class is 28 days (or a month, a setting), and each is paid before
-- it starts (Cyberio, 25 Dec 2026). A row is one student's one paid stretch of a class in the dashboard; the next one is made
-- 21 days into the current one (training/periods.go). An unpaid student is stopped (enrollment paused, stopped_at)
-- until the teacher decides.
create table app.training_periods (
  id           bigserial primary key,
  class_id     uuid not null references app.course_classes (id) on delete cascade,
  student_id   uuid not null references app.students (account_id) on delete cascade,
  starts_on    date not null,
  ends_on      date not null,
  due_on       date not null,                      -- the last day to pay
  amount       integer,                            -- tögrög, as the class cost then; null while the class has no fee
  invoice_id   uuid references app.qpay_invoices (id) on delete set null,
  paid_at      timestamptz,
  paid_by      uuid references app.accounts (id) on delete set null,
  paid_how     text not null default '' check (paid_how in ('', 'staff', 'invoice', 'first', 'before')),
  stopped_at   timestamptz,
  decision     text check (decision in ('continue', 'stop')),
  decided_by   uuid references app.accounts (id) on delete set null,
  decided_at   timestamptz,
  reason       text not null default '',
  dropped_at   timestamptz,                        -- never needed: the student left before it started
  created_at   timestamptz not null default now(),
  check (ends_on >= starts_on),
  check ((decision is null) = (decided_at is null)),
  check (decision is null or reason <> '')
);
create unique index training_periods_one_idx on app.training_periods (class_id, student_id, starts_on) where dropped_at is null;
create index training_periods_student_idx on app.training_periods (student_id);
create index training_periods_open_idx on app.training_periods (class_id) where paid_at is null and dropped_at is null;

-- Students already in a class that has started: what they are in now counts as paid ('before'), so nobody is stopped for the time
-- before this existed. Their next one is asked for as usual.
insert into app.training_periods (class_id, student_id, starts_on, ends_on, due_on, amount, paid_at, paid_how)
select e.class_id, e.student_id, d.s, d.s + 27, d.s - 1, cc.monthly_fee, coalesce(e.paid_at, now()), 'before'
from app.enrollments e
join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null and cc.starts_on is not null
cross join lateral (select cc.starts_on + 28 * ((((now() at time zone 'Asia/Ulaanbaatar')::date - cc.starts_on)) / 28) as s) d
where e.status in ('active', 'paused') and cc.status in ('open', 'full', 'in_progress')
  and cc.starts_on <= (now() at time zone 'Asia/Ulaanbaatar')::date;

-- +goose Down
drop table app.training_periods;
