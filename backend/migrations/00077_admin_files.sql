-- +goose Up
create table app.fs_nodes (
  id uuid primary key default gen_random_uuid(),
  parent_id uuid references app.fs_nodes (id) on delete restrict,
  kind text not null check (kind in ('folder', 'file')),
  owner_id uuid not null references app.accounts (id),
  created_by uuid not null references app.accounts (id),
  name text not null check (length(btrim(name)) > 0),
  object_key text unique,
  content_type text,
  size_bytes bigint,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  deleted_at timestamptz,
  check (parent_id <> id),
  check (
    (kind = 'folder' and object_key is null and content_type is null and size_bytes is null)
    or (kind = 'file' and object_key is not null and content_type is not null and size_bytes is not null and size_bytes >= 0)
  )
);

create unique index fs_nodes_root_name_idx
  on app.fs_nodes (owner_id, lower(name))
  where deleted_at is null and parent_id is null;

create unique index fs_nodes_child_name_idx
  on app.fs_nodes (parent_id, lower(name))
  where deleted_at is null and parent_id is not null;

create index fs_nodes_parent_live_idx
  on app.fs_nodes (parent_id)
  where deleted_at is null;

create index fs_nodes_owner_root_live_idx
  on app.fs_nodes (owner_id)
  where deleted_at is null and parent_id is null;

create trigger fs_nodes_touch
  before update on app.fs_nodes
  for each row execute function app.touch_updated_at();

-- +goose StatementBegin
create or replace function app.fs_check_parent_folder() returns trigger language plpgsql as $$
begin
  if new.parent_id is not null then
    if not exists (
      select 1 from app.fs_nodes where id = new.parent_id and kind = 'folder'
    ) then
      raise exception 'parent_id must reference a folder' using errcode = 'check_violation';
    end if;
  end if;
  return new;
end;
$$;
-- +goose StatementEnd

create trigger fs_nodes_parent_folder
  before insert or update of parent_id on app.fs_nodes
  for each row execute function app.fs_check_parent_folder();

create table app.fs_shares (
  node_id uuid not null references app.fs_nodes (id) on delete cascade,
  target_kind text not null check (target_kind in ('team', 'user', 'all')),
  target_id text not null,
  access text not null check (access in ('view', 'edit')),
  granted_by uuid not null references app.accounts (id),
  created_at timestamptz not null default now(),
  primary key (node_id, target_kind, target_id),
  check (target_kind <> 'all' or target_id = '*')
);

create index fs_shares_target_idx on app.fs_shares (target_kind, target_id);

-- +goose Down
drop table if exists app.fs_shares;
drop trigger if exists fs_nodes_parent_folder on app.fs_nodes;
drop function if exists app.fs_check_parent_folder();
drop trigger if exists fs_nodes_touch on app.fs_nodes;
drop table if exists app.fs_nodes;
