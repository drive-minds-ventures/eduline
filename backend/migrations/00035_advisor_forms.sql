-- +goose Up
create table app.advisor_forms (
 student_id uuid not null references app.students(account_id) on delete cascade,
 form_key text not null references app.application_forms(key),
 status text not null check (status in ('requested','draft','submitted','correction','approved')),
 answers jsonb not null default '{}' check (jsonb_typeof(answers)='object'),
 feedback text not null default '',
 revision integer not null default 1,
 requested_by uuid references app.accounts(id) on delete set null,
 reviewed_by uuid references app.accounts(id) on delete set null,
 updated_at timestamptz not null default now(),
 primary key(student_id,form_key)
);
-- +goose Down
drop table app.advisor_forms;
