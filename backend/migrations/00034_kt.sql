-- +goose Up
-- KT, the phone partner (docs: the "Eduline KT section: design" doc). Bitrix24 keeps the KT items (D4 pipeline 47,
-- D2 Mongolia pipeline 37) as the record of what was sold; the app keeps its own copy linked by item id, plus what
-- Bitrix24 has no place for: KT's monthly bill sheets, each student's bill, the "I paid" mark, reminders sent and
-- the account students pay KT into.

-- Plans KT sells. A plan that a deal used is never deleted (deals keep a snapshot of it anyway): it is switched off.
create table app.kt_plans (
  id                      uuid primary key default gen_random_uuid(),
  name_mn                 text not null,
  name_original           text not null default '',  -- KT's own name for it, as on KT's sheet or price list
  kind                    text not null check (kind in ('sim', 'esim', 'rental', 'purchase')),
  monthly_krw             integer check (monthly_krw >= 0),
  connection_fee          numeric(12, 2) check (connection_fee >= 0),
  connection_fee_currency text not null default 'KRW' check (connection_fee_currency in ('KRW', 'MNT')),
  includes_mn             text not null default '',  -- data, calls, texts, in the student's words
  contract_months         integer check (contract_months between 1 and 60),
  docs_mn                 text not null default '',  -- what to bring to the office
  steps_mn                text not null default '',  -- how getting it works
  active                  boolean not null default true,
  available_until         date,
  sort                    integer not null default 0,
  updated_by              uuid references app.accounts (id),
  created_at              timestamptz not null default now(),
  updated_at              timestamptz not null default now()
);
create trigger kt_plans_touch before update on app.kt_plans for each row execute function app.touch_updated_at();

-- One student's KT number: requested in the app, entered by the KT agent, or copied from a Bitrix24 KT item.
create table app.kt_deals (
  id                      uuid primary key default gen_random_uuid(),
  student_id              uuid not null references app.students (account_id) on delete cascade,
  plan_id                 uuid references app.kt_plans (id),
  plan_snapshot           jsonb,                      -- the plan as the student chose it
  status                  text not null default 'requested'
    check (status in ('requested', 'visit_booked', 'signed', 'sim_handed', 'cancelled', 'ended')),
  sim_type                text check (sim_type in ('sim', 'esim')),
  visit_at                timestamptz,
  visit_place             text not null default '',
  korean_number           text check (korean_number ~ '^\+8210[0-9]{8}$'),
  connection_fee          numeric(12, 2) check (connection_fee >= 0),
  connection_fee_currency text check (connection_fee_currency in ('KRW', 'MNT')),
  fee_waived              boolean not null default false,
  signed_on               date,
  sim_handed_on           date,
  esim_sent_on            date,
  contract_months         integer check (contract_months between 1 and 60),
  contract_ends_on        date,
  commission_amount       numeric(12, 2),             -- admin and accounting only
  commission_currency     text check (commission_currency in ('KRW', 'MNT', 'USD')),
  bitrix_entity_type      integer check (bitrix_entity_type in (1042, 1046)),
  bitrix_item_id          bigint,
  source                  text not null default 'app' check (source in ('app', 'consultant', 'backfill')),
  note                    text not null default '',   -- staff's note
  request_note            text not null default '',   -- the student's note to the agent
  consent_at              timestamptz,                -- when the student agreed to their details going to KT
  consent_text            text not null default '',   -- the words they agreed to, as shown
  cancel_reason           text not null default '',
  cancelled_by            text check (cancelled_by in ('student', 'staff', 'system')),
  -- The flight date from the student's D4 travel item in Bitrix24 (read, never written): the queue's deadline.
  flight_at               timestamptz,
  flight_checked_at       timestamptz,
  -- Writing the request and the number to Bitrix24 (a job; off until an admin turns it on in settings).
  bitrix_sync             text not null default 'none' check (bitrix_sync in ('none', 'pending', 'done', 'failed')),
  bitrix_error            text not null default '',
  version                 integer not null default 1,
  created_by              uuid references app.accounts (id),
  created_at              timestamptz not null default now(),
  updated_at              timestamptz not null default now(),
  check ((bitrix_entity_type is null) = (bitrix_item_id is null))
);
create trigger kt_deals_touch before update on app.kt_deals for each row execute function app.touch_updated_at();
-- One open deal per student, one open deal per number, one deal per Bitrix24 item.
create unique index kt_deals_open_student on app.kt_deals (student_id) where status not in ('cancelled', 'ended');
create unique index kt_deals_open_number on app.kt_deals (korean_number)
  where korean_number is not null and status not in ('cancelled', 'ended');
create unique index kt_deals_bitrix_item on app.kt_deals (bitrix_entity_type, bitrix_item_id) where bitrix_item_id is not null;
create index kt_deals_status on app.kt_deals (status, updated_at desc);

-- Numbers a deal had before its current one, so an old number on a sheet still finds its student.
create table app.kt_numbers (
  id         bigserial primary key,
  deal_id    uuid not null references app.kt_deals (id) on delete cascade,
  number     text not null check (number ~ '^\+8210[0-9]{8}$'),
  from_on    date,
  to_on      date,
  added_by   uuid references app.accounts (id),
  created_at timestamptz not null default now()
);
create index kt_numbers_number on app.kt_numbers (number);
create unique index kt_numbers_deal_number on app.kt_numbers (deal_id, number);

-- One upload of KT's monthly sheet. Only one published sheet per month; a new upload for the month is a draft
-- until it is published, and then replaces the old one.
create table app.kt_imports (
  id           uuid primary key default gen_random_uuid(),
  bill_month   date not null check (extract(day from bill_month) = 1),
  file_key     text not null,
  file_name    text not null,
  file_sha256  text not null,
  file_size    bigint not null,
  sheet_name   text not null default '',
  column_map   jsonb not null default '{}',
  status       text not null default 'draft' check (status in ('draft', 'published', 'withdrawn', 'replaced')),
  rows_total   integer not null default 0,
  rows_matched integer not null default 0,
  uploaded_by  uuid references app.accounts (id),
  uploaded_at  timestamptz not null default now(),
  published_by uuid references app.accounts (id),
  published_at timestamptz,
  withdrawn_by uuid references app.accounts (id),
  withdrawn_at timestamptz,
  withdraw_reason text not null default '',
  replaces_id  uuid references app.kt_imports (id),
  file_deleted_at timestamptz                        -- the original is deleted 13 months after upload
);
create unique index kt_imports_one_published on app.kt_imports (bill_month) where status = 'published';
create index kt_imports_month on app.kt_imports (bill_month desc, uploaded_at desc);

-- Every row of the sheet as read, and what it matched. raw is the row's cells, so a new column map re-reads it.
create table app.kt_import_rows (
  import_id    uuid not null references app.kt_imports (id) on delete cascade,
  row_no       integer not null,                     -- the sheet's own row number, 1-based
  raw          jsonb not null,
  phone_raw    text not null default '',
  phone        text,
  amount_krw   bigint,
  due_on       date,
  name_raw     text not null default '',
  match        text not null default 'unmatched'
    check (match in ('header', 'matched', 'unmatched', 'duplicate', 'ignored', 'skipped')),
  deal_id      uuid references app.kt_deals (id) on delete set null,
  warnings     text[] not null default '{}',
  -- What the KT agent decided for this row; kept when the column map changes.
  linked_deal_id uuid references app.kt_deals (id) on delete set null,
  ignored        boolean not null default false,
  decided_by     uuid references app.accounts (id),
  decided_note   text not null default '',
  primary key (import_id, row_no)
);

-- One student's bill for one month, from a published sheet or added by hand.
create table app.kt_bills (
  id               uuid primary key default gen_random_uuid(),
  deal_id          uuid references app.kt_deals (id) on delete set null,
  student_id       uuid not null references app.students (account_id) on delete cascade,
  bill_month       date not null check (extract(day from bill_month) = 1),
  amount_krw       bigint not null,
  due_on           date,
  phone            text,
  import_id        uuid references app.kt_imports (id),
  import_row_no    integer,
  state            text not null default 'due' check (state in ('due', 'marked_paid', 'withdrawn')),
  marked_paid_at   timestamptz,
  receipt_key      text,
  receipt_at       timestamptz,
  ready_notified_at timestamptz,
  edited_by        uuid references app.accounts (id),
  edit_reason      text not null default '',
  created_at       timestamptz not null default now(),
  updated_at       timestamptz not null default now(),
  unique (student_id, bill_month)
);
create trigger kt_bills_touch before update on app.kt_bills for each row execute function app.touch_updated_at();
create index kt_bills_month on app.kt_bills (bill_month desc, state);
create index kt_bills_due on app.kt_bills (due_on) where state = 'due';

-- KT settings: pay_to (the account students pay KT into), help_contacts, reminders, bills, sheet.
create table app.kt_settings (
  key        text primary key,
  value      jsonb not null,
  updated_by uuid references app.accounts (id),
  updated_at timestamptz not null default now()
);

-- A change to the pay-to account: an admin asks, it goes live no sooner than 24 hours later, and with two or more
-- admins another admin has to approve it first. Any admin or the KT agent can cancel it while it waits.
create table app.kt_pay_to_changes (
  id            uuid primary key default gen_random_uuid(),
  old_value     jsonb,
  new_value     jsonb not null,
  reason        text not null default '',
  status        text not null default 'pending' check (status in ('pending', 'live', 'cancelled')),
  needs_approval boolean not null,
  requested_by  uuid not null references app.accounts (id),
  requested_at  timestamptz not null default now(),
  approved_by   uuid references app.accounts (id),
  approved_at   timestamptz,
  effective_at  timestamptz not null,
  live_at       timestamptz,
  cancelled_by  uuid references app.accounts (id),
  cancelled_at  timestamptz,
  check (approved_by is null or approved_by <> requested_by)
);
create unique index kt_pay_to_one_pending on app.kt_pay_to_changes ((true)) where status = 'pending';

-- Messages already sent, by key (e.g. "bill:<id>:due-3"), so a job that runs twice sends once.
create table app.kt_sent (
  key        text primary key,
  account_id uuid references app.accounts (id) on delete cascade,
  sent_at    timestamptz not null default now()
);

-- Plan offers are announcements (dashboard → Mobile app → Announcements) with a KT audience: every student with a
-- KT number (empty list) or those on the listed plans. Null = an ordinary announcement. The send picks the students
-- at that moment, as other announcements do; data holds the offer's plan link and its "show until" day.
alter table app.announcements add column kt_plan_ids uuid[];

-- Students who turned plan offers off (the KT screen's settings). Bills and request messages can't be turned off.
create table app.kt_offer_mutes (
  student_id uuid primary key references app.students (account_id) on delete cascade,
  muted_at   timestamptz not null default now()
);

-- +goose Down
drop table app.kt_offer_mutes;
alter table app.announcements drop column kt_plan_ids;
drop table app.kt_sent;
drop table app.kt_pay_to_changes;
drop table app.kt_settings;
drop table app.kt_bills;
drop table app.kt_import_rows;
drop table app.kt_imports;
drop table app.kt_numbers;
drop table app.kt_deals;
drop table app.kt_plans;
