-- +goose Up
-- What a student gets or pays besides the contract fee: the online course, a flight, a pick-up, a tuition refund, the visa
-- through the Seoul office, a university's application fee. Kept here only; the contract fees stay with finance.
create table app.pickup_runs (
  id           uuid primary key default gen_random_uuid(),
  going        boolean not null,            -- машин явна / явахгүй
  driver       text not null default '',
  driver_phone text not null default '',
  cost         numeric(14, 2),              -- what the driver costs us
  currency     text not null default 'KRW' check (currency in ('KRW', 'MNT')),
  note         text not null default '',
  decided_by   uuid references app.accounts (id) on delete set null,
  decided_at   timestamptz not null default now()
);

create table app.student_services (
  id             uuid primary key default gen_random_uuid(),
  entity_type_id integer not null,          -- the card it was added on: a deal or an item after the contract
  item_id        bigint not null,
  category_id    integer not null default 0,
  contact_id     bigint not null,
  kind           text not null check (kind in ('course', 'flight', 'pickup', 'refund', 'visa_seoul', 'app_fee', 'other')),
  status         text not null default 'wanted' check (status in ('wanted', 'doing', 'done', 'cancelled')),
  amount         numeric(14, 2) check (amount >= 0),
  currency       text not null default 'MNT' check (currency in ('KRW', 'MNT')),
  on_date        date,                      -- the course's start, the flight's day; for visa_seoul the separate contract's date
  note           text not null default '',
  receipt_key    text,
  receipt_name   text,
  receipt_type   text,
  confirmed_at   timestamptz,               -- accounting: the money came in (a refund: went out)
  confirmed_by   uuid references app.accounts (id) on delete set null,
  paid_out_on    date,                      -- app_fee: the general director paid the university
  paid_out_by    uuid references app.accounts (id) on delete set null,
  flight_no      text not null default '',
  arrives_at     timestamptz,
  airport        text not null default '',
  area           text not null default '' check (area in ('', 'seoul', 'gyeonggi', 'other')),
  run_id         uuid references app.pickup_runs (id) on delete set null,
  created_by     uuid references app.accounts (id) on delete set null,
  created_at     timestamptz not null default now(),
  updated_at     timestamptz not null default now()
);
create index student_services_contact on app.student_services (contact_id);
create index student_services_unconfirmed on app.student_services (created_at) where amount is not null and confirmed_at is null and status <> 'cancelled';
create index student_services_arrivals on app.student_services (arrives_at) where kind = 'pickup';
-- One application fee and one Seoul visa contract per application, one pick-up per student.
create unique index student_services_one_per_item on app.student_services (entity_type_id, item_id, kind)
  where kind in ('app_fee', 'visa_seoul') and status <> 'cancelled';
create unique index student_services_one_pickup on app.student_services (contact_id) where kind = 'pickup' and status in ('wanted', 'doing');

-- D4 students in Korea, term by term (1-8). Bitrix24 has fields for terms 1-4 only; those are written there too.
create table app.korea_terms (
  item_id      bigint not null,             -- 1042, pipeline 43
  term         smallint not null check (term between 1 and 8),
  attendance   numeric(5, 2) check (attendance between 0 and 100),
  passed       boolean,
  grade        text not null default '',
  note         text not null default '',
  contacted_at timestamptz,                 -- the student and the family were told about this attendance
  contacted_by uuid references app.accounts (id) on delete set null,
  updated_by   uuid references app.accounts (id) on delete set null,
  updated_at   timestamptz not null default now(),
  primary key (item_id, term)
);

-- +goose Down
drop table app.korea_terms;
drop table app.student_services;
drop table app.pickup_runs;
