-- +goose Up
create table app.qpay_invoices (
 id uuid primary key,
 mode text not null check(mode in ('mock','sandbox','live')),
 student_id uuid not null references app.accounts(id),
 issued_by uuid not null references app.accounts(id),
 reference text not null,
 amount bigint not null check(amount between 1 and 999999999999),
 description text not null,
 provider_id text not null,
 callback_key uuid not null unique,
 qr text not null,
 links jsonb not null,
 created_at timestamptz not null default now(),
 paid_at timestamptz,
 provider_payment text,
 ledger_id bigint unique references app.fin_payments(id),
 unique(mode,reference), unique(mode,provider_id), unique(mode,provider_payment),
 check ((paid_at is null) = (ledger_id is null) and (paid_at is null) = (provider_payment is null))
);
create index qpay_student on app.qpay_invoices(student_id, mode, created_at desc);
-- NULL is a QPay invoice. Keep the original destination on each bank invoice.
alter table app.qpay_invoices add column transfer jsonb;
-- Only demo portal invoices carry a journey snapshot. Never replay demo transitions in a live stack.
alter table app.qpay_invoices add column journey jsonb check (journey is null or mode='mock');
alter table app.qpay_invoices add column currency text not null default 'MNT'
 check(currency='MNT' or (currency='KRW' and mode='mock' and transfer is not null and journey is not null));
-- +goose Down
drop table app.qpay_invoices;
