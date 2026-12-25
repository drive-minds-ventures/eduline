-- +goose Up
-- Customer centre (crm/customers.go), complaints and thanks (crm/feedback.go), and two settings per staff member.

-- Which customer centre list a person works: '' = by their teams (Seoul for D2 Korea, else Mongolia).
-- What a director sees: only what waits for their approval, or every team's overview and lists too.
alter table app.staff_members
  add column cc_side text not null default '' check (cc_side in ('', 'mn', 'kr', 'both')),
  add column director_access text not null default 'approvals' check (director_access in ('approvals', 'overview'));

-- What we know about someone who wrote, called or walked in and Bitrix24 has no field for: who picked them up, the first
-- contact's answers, and how it ended. The chat or call itself is a deal in Bitrix24's CUSTOMER CENTER pipeline
-- (deal_id); a person registered by hand has none.
create table app.customer_intakes (
  id              uuid primary key default gen_random_uuid(),
  deal_id         bigint unique,
  side            text not null check (side in ('mn', 'kr')),
  channel         text not null default 'chat' check (channel in ('chat', 'call', 'walk_in')),
  name            text not null default '',
  phone           text not null default '',
  waiting_since   timestamptz not null default now(),       -- when they wrote or called
  taken_by        uuid references app.accounts (id) on delete set null,
  taken_at        timestamptz,
  service         text not null default '',                 -- d2mn, d4mn, surgalt; Seoul: college, bachelor, master
  goal            text not null default '',
  by_when         text not null default '',
  note            text not null default '',
  outcome         text not null default '' check (outcome in ('', 'consult', 'question')),
  reason          text not null default '',                 -- why it ended without a consultation
  team            text not null default '',
  consultant_id   bigint,                                   -- Bitrix24 user
  result_deal_id  bigint,                                   -- the deal made in the team's pipeline, when we made it
  closed_by       uuid references app.accounts (id) on delete set null,
  closed_at       timestamptz,
  created_at      timestamptz not null default now(),
  updated_at      timestamptz not null default now(),
  check ((outcome = '') = (closed_at is null))
);
create trigger customer_intakes_touch before update on app.customer_intakes for each row execute function app.touch_updated_at();
create index customer_intakes_closed on app.customer_intakes (side, closed_at desc) where closed_at is not null;

-- Complaints and thanks reception writes down, counted per consultant and month.
create table app.customer_feedback (
  id              uuid primary key default gen_random_uuid(),
  kind            text not null check (kind in ('complaint', 'thanks')),
  body            text not null check (body <> ''),
  student         text not null default '',                 -- as it was said; a complaint may be nameless
  deal_id         bigint,                                   -- the student's deal, when they were found
  consultant_id   bigint,                                   -- Bitrix24 user it is about; null = the company
  consultant_name text not null default '',
  team            text not null default '',                 -- the consultant's team: its manager sees the complaint
  created_by      uuid references app.accounts (id) on delete set null,
  created_at      timestamptz not null default now(),
  handled_by      uuid references app.accounts (id) on delete set null,
  handled_at      timestamptz,
  handled_note    text not null default ''
);
create index customer_feedback_consultant on app.customer_feedback (consultant_id, created_at desc);
create index customer_feedback_new on app.customer_feedback (created_at desc);

-- +goose Down
drop table app.customer_feedback;
drop table app.customer_intakes;
alter table app.staff_members drop column director_access, drop column cc_side;
