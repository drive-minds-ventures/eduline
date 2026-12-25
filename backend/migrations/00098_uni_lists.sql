-- +goose Up
-- University lists: every application of an intake per university, as management kept them in a spreadsheet
-- (crm/unilists.go). Students in Bitrix24 come from their smart-process items; what Bitrix24 has no field for, and
-- the students who aren't in Bitrix24 at all (Vietnam, Myanmar), are kept here only.
create table app.uni_students (
  id              bigserial primary key,
  name            text not null check (name <> ''),     -- as in the passport
  name_ko         text not null default '',
  gender          text not null default '' check (gender in ('', 'm', 'f')),
  birth_date      date,
  nationality     text not null default '',             -- ISO 3166 code: VN, MM, …
  passport_sealed bytea,                                -- sealed with CRM_TOKEN_KEY
  phone           text not null default '',
  assigned_to     uuid references app.accounts (id) on delete set null,
  consultant_name text not null default '',             -- from the spreadsheet, while nobody here is matched to it
  created_by      uuid references app.accounts (id) on delete set null,
  created_at      timestamptz not null default now(),
  updated_at      timestamptz not null default now(),
  deleted_at      timestamptz
);
create trigger uni_students_touch before update on app.uni_students for each row execute function app.touch_updated_at();

create table app.uni_applications (
  id         bigserial primary key,
  student_id bigint not null references app.uni_students (id) on delete cascade,
  school     text not null check (school <> ''),
  intake     text not null check (intake ~ '^\d{4}-(spring|fall)$'),
  created_at timestamptz not null default now(),
  deleted_at timestamptz
);
create unique index uni_applications_once on app.uni_applications (student_id, lower(school), intake) where deleted_at is null;

-- One row per filled cell. subject: crm:<entity type>:<item id> or own:<uni_applications.id>.
create table app.uni_answers (
  subject    text not null,
  field      text not null,
  value      text not null check (value <> ''),
  over       boolean not null default false, -- a manager's correction: it goes before what the student's card says
  updated_by uuid references app.accounts (id) on delete set null,
  updated_at timestamptz not null default now(),
  primary key (subject, field)
);

-- Each list prepared for a university: who made it, when, and how many students were on it.
create table app.uni_sheets (
  id         bigserial primary key,
  intake     text not null,
  school     text not null,
  students   int not null,
  created_by uuid references app.accounts (id) on delete set null,
  created_at timestamptz not null default now()
);
create index uni_sheets_intake_idx on app.uni_sheets (intake, created_at desc);

-- When a contract earns its bonus. 'signed': in the month it was signed (as before). 'visa': only once the student's
-- visa is approved after a university accepted them (D2 Mongolia), in that month (bonus_at).
-- bonus_lost_at: a university accepted the student and they decided to enrol in none (D2 Korea): the bonus is taken
-- back then, though the contract still counts as income. bonus_kept: the accountant decided it stays.
alter table app.fin_contracts
  add column bonus_basis       text not null default 'signed' check (bonus_basis in ('signed', 'visa')),
  add column bonus_at          timestamptz,
  add column bonus_lost_at     timestamptz,
  add column bonus_lost_reason text not null default '',
  add column bonus_kept        boolean not null default false;
-- D2 Mongolia's contracts whose signing month isn't paid out yet wait for the visa from now on.
update app.fin_contracts c set bonus_basis = 'visa'
where c.source = 'bitrix' and c.team = 'd2mn' and c.cancelled_at is null
  and not exists (select 1 from app.fin_payroll_runs r where r.branch = 'mn' and r.status in ('approved', 'paid')
                  and r.month >= date_trunc('month', c.signed_at at time zone 'Asia/Ulaanbaatar')::date);

-- +goose Down
alter table app.fin_contracts drop column bonus_basis, drop column bonus_at, drop column bonus_lost_at,
  drop column bonus_lost_reason, drop column bonus_kept;
drop table app.uni_sheets;
drop table app.uni_answers;
drop table app.uni_applications;
drop table app.uni_students;
