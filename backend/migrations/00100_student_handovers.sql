-- +goose Up
-- A student who ended up with the wrong consultant is handed over between the two consultants, without a manager
-- (crm/handovers.go). offer: the one responsible gives the student to a colleague, who accepts. request: a colleague asks
-- for the student, and the one responsible accepts. direct: a manager changed it at once. from_user and to_user are
-- Bitrix24 users, as everywhere a responsible person is kept.
create table app.student_handovers (
  id             uuid primary key default gen_random_uuid(),
  kind           text not null check (kind in ('offer', 'request', 'direct')),
  deal_id        bigint not null,
  category_id    int not null,
  student_name   text not null default '',
  from_user      bigint not null,
  to_user        bigint not null check (to_user <> from_user),
  note           text not null default '',
  -- outdated: someone else changed the responsible person first
  status         text not null default 'pending' check (status in ('pending', 'accepted', 'declined', 'cancelled', 'outdated')),
  reply          text not null default '',
  -- The contract was already signed when the student moved: the bonus stays with from_user (finance_feed.go)
  signed         boolean not null default false,
  created_by     uuid references app.accounts (id) on delete set null,
  created_at     timestamptz not null default now(),
  decided_by     uuid references app.accounts (id) on delete set null,
  decided_at     timestamptz,
  answer_seen_at timestamptz -- the one who asked has read the answer
);
create unique index student_handovers_one_pending on app.student_handovers (deal_id) where status = 'pending';
create index student_handovers_deal on app.student_handovers (deal_id, decided_at);
create index student_handovers_recent on app.student_handovers (created_at desc);

-- +goose Down
drop table app.student_handovers;
