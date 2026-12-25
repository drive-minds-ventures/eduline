-- +goose Up
-- Papers go from Ulaanbaatar to the Seoul office in one parcel; Seoul marks it received and sends each university its own.
create table app.paper_batches (
  id          uuid primary key default gen_random_uuid(),
  carrier     text not null default '',
  tracking    text not null default '',
  sent_on     date not null,
  note        text not null default '',
  created_by  uuid references app.accounts (id) on delete set null,
  created_at  timestamptz not null default now(),
  received_on date,
  received_by uuid references app.accounts (id) on delete set null
);

create table app.paper_batch_items (
  batch_id       uuid not null references app.paper_batches (id) on delete cascade,
  entity_type_id integer not null,
  item_id        bigint not null,
  contact_id     bigint,
  student        text not null,
  school         text not null,
  school_korean  text not null default '',
  address        text not null default '',  -- where Seoul sends it, as it was when the parcel left
  phone          text not null default '',
  forwarded_on   date,                      -- Seoul sent it on to the university
  forwarded_by   uuid references app.accounts (id) on delete set null,
  forward_note   text not null default '',
  primary key (batch_id, entity_type_id, item_id)
);
create unique index paper_batch_items_once on app.paper_batch_items (entity_type_id, item_id);

-- +goose Down
drop table app.paper_batch_items;
drop table app.paper_batches;
