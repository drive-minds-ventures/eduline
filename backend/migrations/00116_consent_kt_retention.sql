-- +goose Up
-- A parent's agreement that staff wrote down (on paper, at the office, by phone) for a student under 18, who may then
-- send identity documents (modules/consent). A parent who joined in the app needs no row: guardian_links says so.
create table app.parent_consents (
    id           uuid primary key default gen_random_uuid(),
    student_id   uuid not null references app.students (account_id) on delete cascade,
    parent_name  text not null,
    relation     text not null check (relation in ('mother', 'father', 'other')),
    how          text not null check (how in ('paper', 'office', 'phone')),
    note         text not null default '',
    recorded_by  uuid references app.accounts (id) on delete set null,
    recorded_at  timestamptz not null default now(),
    withdrawn_at timestamptz,
    withdrawn_by uuid references app.accounts (id) on delete set null
);
create unique index parent_consents_live on app.parent_consents (student_id) where withdrawn_at is null;

-- An identity document the app didn't take because a parent hasn't agreed: who waits, since when, and when the student
-- was last told.
create table app.parent_consent_waits (
    student_id uuid primary key references app.students (account_id) on delete cascade,
    first_at   timestamptz not null default now(),
    last_at    timestamptz not null default now(),
    told_at    timestamptz
);
-- Students under 18 who had sent one before this rule may go on (consent.go).
insert into app.since (name) values ('parent_consent') on conflict do nothing;

-- KT numbers go two ways: for students who arrive (their request is made before the flight) and for those already
-- living in Korea, who are past 6 months and take an ordinary contract number.
alter table app.kt_deals add column process text not null default 'arrival' check (process in ('arrival', 'resident'));
update app.kt_deals d set process = 'resident' from app.students s
where s.account_id = d.student_id and s.apply_from = 'kr' and d.status not in ('cancelled', 'ended');
-- Students in Korea may ask too (Eduline's answer of 25 Dec 2026): saved settings had it off because that was the default.
update app.kt_settings set value = jsonb_set(value, '{fromKorea}', 'true') where key = 'requests';

-- Deleting students' documents some years after their service ended (crm/doc_retention.go; off until an admin turns it
-- on). A row is a student whose documents are to go: listed_at starts the wait before anything is deleted; keep = an
-- admin said not to.
create table app.document_retention (
    contact_id  bigint primary key,
    ended_on    date not null,
    listed_at   timestamptz not null default now(),
    keep        boolean not null default false,
    keep_reason text not null default '',
    keep_by     uuid references app.accounts (id) on delete set null
);
-- What was deleted: no file name and no content, only what it was.
create table app.documents_deleted (
    id          bigserial primary key,
    contact_id  bigint not null,
    student_id  uuid,
    source      text not null check (source in ('app', 'card')),
    label       text not null,
    uploaded_at timestamptz,
    ended_on    date not null,
    deleted_at  timestamptz not null default now()
);
create index documents_deleted_at on app.documents_deleted (deleted_at desc);

-- +goose Down
drop table if exists app.documents_deleted;
drop table if exists app.document_retention;
alter table app.kt_deals drop column if exists process;
delete from app.since where name = 'parent_consent';
drop table if exists app.parent_consent_waits;
drop table if exists app.parent_consents;
