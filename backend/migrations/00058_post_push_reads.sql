-- +goose Up
-- Posts: an optional push when a post goes live (now or at a planned time), who opened it, and who it is for.
alter table app.posts
  add column show_to     text not null default 'all'      -- who sees it: students, their guardians, or both
    check (show_to in ('all', 'students', 'guardians')),
  add column notify      boolean not null default false, -- push the post to its readers when it goes live
  add column notified_at timestamptz;                    -- when that push went out; null until then

-- One row per reader and post: the first time they opened it. Only for students and guardians (staff previews don't
-- count). The dashboard shows how many opened each post.
create table app.post_reads (
  post_id    uuid not null references app.posts (id) on delete cascade,
  account_id uuid not null references app.accounts (id) on delete cascade,
  read_at    timestamptz not null default now(),
  primary key (post_id, account_id)
);
create index post_reads_account_idx on app.post_reads (account_id);

-- +goose Down
drop table app.post_reads;
alter table app.posts drop column notified_at, drop column notify, drop column show_to;
