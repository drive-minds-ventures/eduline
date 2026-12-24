-- +goose Up
create table app.transfer_proofs (
 id uuid primary key,
 student_id uuid not null references app.accounts(id) on delete cascade,
 purpose text not null check(purpose in ('tuition','dorm')),
 amount bigint not null check(amount between 1 and 999999999999),
 file_key text unique not null,
 created_at timestamptz not null default now(),
 status text not null default 'pending' check(status in ('pending','approved','rejected')),
 reviewer uuid references app.accounts(id),
 reviewed_at timestamptz
);
create index transfer_proofs_student on app.transfer_proofs(student_id,created_at desc);
-- +goose Down
drop table app.transfer_proofs;
